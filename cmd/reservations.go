package cmd

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/nano-claw/aisle9/internal/config"
	"github.com/nano-claw/aisle9/internal/fandango"
	"github.com/nano-claw/aisle9/internal/model"
	"github.com/nano-claw/aisle9/internal/store"
	"github.com/spf13/cobra"
)

// reservationResult is sent from the worker to the writer goroutine.
type reservationResult struct {
	HashCodeRow model.ShowtimeHashCodeRow
	SeatMap     *fandango.SeatMapResponse
	ETag        string
}

func ReservationsCmd() *cobra.Command {
	var filePath string

	cmd := &cobra.Command{
		Use:   "reservations",
		Short: "Scan seatmaps to track reservation data",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfgPath, _ := cmd.Root().PersistentFlags().GetString("config")
			return runReservations(cmd.Context(), cfgPath, filePath)
		},
	}

	cmd.Flags().StringVar(&filePath, "file", "", "path to local seatmap JSON file (skips HTTP)")

	return cmd
}

func runReservations(ctx context.Context, cfgPath, filePath string) error {
	logger := slog.Default()

	cfg, err := config.Load(cfgPath)
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	st, err := store.Open(cfg.Database)
	if err != nil {
		return fmt.Errorf("opening store: %w", err)
	}
	defer st.Close()

	argsJSON, _ := json.Marshal(map[string]string{"file": filePath})
	runID, err := st.StartRun(ctx, "reservations", string(argsJSON))
	if err != nil {
		return fmt.Errorf("starting run: %w", err)
	}
	logger.Info("run started", "run_id", runID)

	// Get distinct hash codes from showtimes
	hashCodes, err := st.ListDistinctHashCodes(ctx)
	if err != nil {
		st.FailRun(ctx, runID, 0, 1)
		return fmt.Errorf("listing hash codes: %w", err)
	}
	logger.Info("found hash codes", "count", len(hashCodes))

	if len(hashCodes) == 0 {
		logger.Info("no hash codes to process")
		st.FinishRun(ctx, runID, 0, 0)
		return nil
	}

	// If --file is provided, parse once and use for all hash codes
	if filePath != "" {
		return runReservationsFromFile(ctx, st, runID, hashCodes, filePath, logger)
	}

	// Create HTTP client
	rcfg := cfg.Reservations
	client := fandango.NewClient(
		rcfg.BaseURL,
		time.Duration(rcfg.TimeoutSec)*time.Second,
		time.Duration(rcfg.DelayMinMs)*time.Millisecond,
		time.Duration(rcfg.DelayMaxMs)*time.Millisecond,
	)

	// Pre-load ETags for all hash codes (avoids concurrent DB reads during fetch)
	etagMap := make(map[string]string)
	seen := make(map[string]bool)
	for _, hc := range hashCodes {
		if seen[hc.ShowtimeHashCode] {
			continue
		}
		seen[hc.ShowtimeHashCode] = true
		etag, err := st.LatestETagByHashCode(ctx, hc.ShowtimeHashCode)
		if err != nil && err != sql.ErrNoRows {
			logger.Error("etag lookup failed", "hash", hc.ShowtimeHashCode, "err", err)
			continue
		}
		etagMap[hc.ShowtimeHashCode] = etag
	}

	// Writer goroutine
	resultCh := make(chan reservationResult, 10)
	errCh := make(chan error, 1)

	go func() {
		errCh <- writeReservations(ctx, st, runID, resultCh, logger)
	}()

	// Worker: fetch seatmaps
	seen = make(map[string]bool)
	var totalFetched, totalSkipped, totalErrors int

	for _, hc := range hashCodes {
		if ctx.Err() != nil {
			break
		}

		if seen[hc.ShowtimeHashCode] {
			continue
		}
		seen[hc.ShowtimeHashCode] = true

		// Rate limiting
		client.RandSleep(ctx)
		if ctx.Err() != nil {
			break
		}

		etag := etagMap[hc.ShowtimeHashCode]

		resp, newETag, err := client.FetchSeatMap(ctx, hc.ShowtimeHashCode, etag)
		if err != nil {
			logger.Error("fetch seatmap failed", "hash", hc.ShowtimeHashCode, "err", err)
			totalErrors++
			continue
		}

		if resp == nil {
			// 304 Not Modified
			logger.Info("seatmap unchanged", "hash", hc.ShowtimeHashCode)
			totalSkipped++
			continue
		}

		totalFetched++
		resultCh <- reservationResult{
			HashCodeRow: hc,
			SeatMap:     resp,
			ETag:        newETag,
		}
	}
	close(resultCh)

	logger.Info("fetch complete",
		"fetched", totalFetched,
		"skipped_304", totalSkipped,
		"errors", totalErrors,
	)

	if err := <-errCh; err != nil {
		st.FailRun(ctx, runID, totalFetched, totalErrors)
		return fmt.Errorf("writing reservations: %w", err)
	}

	return nil
}

// runReservationsFromFile uses a local seatmap JSON file for all hash codes.
func runReservationsFromFile(ctx context.Context, st *store.Store, runID string, hashCodes []model.ShowtimeHashCodeRow, filePath string, logger *slog.Logger) error {
	data, err := os.ReadFile(filePath)
	if err != nil {
		st.FailRun(ctx, runID, 0, 1)
		return fmt.Errorf("reading seatmap file: %w", err)
	}

	seatmap, err := fandango.ParseSeatMapResponse(data)
	if err != nil {
		st.FailRun(ctx, runID, 0, 1)
		return fmt.Errorf("parsing seatmap file: %w", err)
	}

	logger.Info("using local seatmap file",
		"file", filePath,
		"available", seatmap.AvailableCount(),
		"occupied", seatmap.OccupiedCount(),
		"best_price_cents", seatmap.BestPriceCents(),
	)

	// Writer goroutine
	resultCh := make(chan reservationResult, 10)
	errCh := make(chan error, 1)

	go func() {
		errCh <- writeReservations(ctx, st, runID, resultCh, logger)
	}()

	seen := make(map[string]bool)
	var totalSent int
	for _, hc := range hashCodes {
		if ctx.Err() != nil {
			break
		}
		if seen[hc.ShowtimeHashCode] {
			continue
		}
		seen[hc.ShowtimeHashCode] = true
		totalSent++
		resultCh <- reservationResult{
			HashCodeRow: hc,
			SeatMap:     seatmap,
			ETag:        "",
		}
	}
	close(resultCh)

	if err := <-errCh; err != nil {
		st.FailRun(ctx, runID, totalSent, 1)
		return fmt.Errorf("writing reservations: %w", err)
	}

	return nil
}

func writeReservations(ctx context.Context, st *store.Store, runID string, results <-chan reservationResult, logger *slog.Logger) error {
	var totalWritten, totalErrors int

	for res := range results {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		info := res.SeatMap.SeatCounts()
		priceCents := res.SeatMap.BestPriceCents()

		occupiedJSON, _ := json.Marshal(info.OccupiedSeats)

		_, err := st.InsertReservation(ctx, model.Reservation{
			TheaterID:        res.HashCodeRow.TheaterID,
			MovieID:          res.HashCodeRow.MovieID,
			ShowtimeHashCode: res.HashCodeRow.ShowtimeHashCode,
			TicketingDate:    res.HashCodeRow.TicketingDate,
			ShowtimeType:     res.HashCodeRow.ShowtimeType,
			ObservedAt:       time.Now().UTC(),
			Available:        info.Available,
			Occupied:         info.Occupied,
			PriceCents:       priceCents,
			ETag:             res.ETag,
			RunID:            runID,
			OccupiedSeats:    string(occupiedJSON),
		})
		if err != nil {
			logger.Error("insert reservation failed", "hash", res.HashCodeRow.ShowtimeHashCode, "err", err)
			totalErrors++
			continue
		}
		totalWritten++
	}

	logger.Info("write complete", "reservations_written", totalWritten, "errors", totalErrors)

	if err := st.FinishRun(ctx, runID, totalWritten, totalErrors); err != nil {
		return fmt.Errorf("finishing run: %w", err)
	}

	return nil
}
