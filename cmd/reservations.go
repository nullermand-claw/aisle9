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
	"github.com/nano-claw/aisle9/internal/logging"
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
	var baseURL string

	cmd := &cobra.Command{
		Use:   "reservations",
		Short: "Scan seatmaps to track reservation data",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfgPath, _ := cmd.Root().PersistentFlags().GetString("config")
			return runReservations(cmd.Context(), cfgPath, filePath, baseURL)
		},
	}

	cmd.Flags().StringVar(&filePath, "file", "", "path to local seatmap JSON file (skips HTTP)")
	cmd.Flags().StringVar(&baseURL, "base-url", "", "override base URL (e.g. http://localhost:8080)")

	return cmd
}

func runReservations(ctx context.Context, cfgPath, filePath, baseURLOverride string) error {
	logger := logging.FromContext(ctx)
	runStart := time.Now()

	cfg, err := config.Load(cfgPath)
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	rcfg := cfg.Reservations
	if baseURLOverride != "" {
		rcfg.BaseURL = baseURLOverride
	}
	logger.Info("run_config",
		"command", "reservations",
		"database", cfg.Database,
		"base_url", rcfg.BaseURL,
		"delay_min_ms", rcfg.DelayMinMs,
		"delay_max_ms", rcfg.DelayMaxMs,
		"file", filePath,
	)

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

	// Attach log file now that we have the run ID
	if tw := logging.TeeWriterFromContext(ctx); tw != nil {
		logPath, closeLog, err := logging.OpenRunLog(tw, cfg.LogDir, "reservations", runID)
		if err != nil {
			logger.Error("open_run_log_failed", "err", err)
		} else {
			defer closeLog()
			if logPath != "" {
				fmt.Fprintf(os.Stderr, "aisle9: logging to %s\n", logPath)
			}
		}
	}

	logger.Info("run_started", "run_id", runID)

	// Get distinct hash codes from showtimes
	hashCodes, err := st.ListDistinctHashCodes(ctx)
	if err != nil {
		st.FailRun(ctx, runID, 0, 1)
		return fmt.Errorf("listing hash codes: %w", err)
	}
	logger.Info("found_hash_codes", "count", len(hashCodes))

	if len(hashCodes) == 0 {
		logger.Info("no hash codes to process")
		st.FinishRun(ctx, runID, 0, 0)
		return nil
	}

	// If --file is provided, parse once and use for all hash codes
	if filePath != "" {
		return runReservationsFromFile(ctx, st, runID, hashCodes, filePath, logger, runStart)
	}

	// Create HTTP client
	client := fandango.NewClient(
		rcfg.BaseURL,
		time.Duration(rcfg.TimeoutSec)*time.Second,
		time.Duration(rcfg.DelayMinMs)*time.Millisecond,
		time.Duration(rcfg.DelayMaxMs)*time.Millisecond,
		logger,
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

	// Count unique hash codes for progress tracking
	total := len(etagMap)

	// Writer goroutine
	resultCh := make(chan reservationResult, 10)
	errCh := make(chan error, 1)

	go func() {
		errCh <- writeReservations(ctx, st, runID, resultCh, logger)
	}()

	// Worker: fetch seatmaps
	seen = make(map[string]bool)
	var totalFetched, totalSkipped, totalErrors, processed int
	loopStart := time.Now()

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
			logger.Error("fetch_seatmap_failed", "hash", hc.ShowtimeHashCode, "err", err)
			totalErrors++
		} else if resp == nil {
			// 304 Not Modified
			totalSkipped++
		} else {
			totalFetched++
			resultCh <- reservationResult{
				HashCodeRow: hc,
				SeatMap:     resp,
				ETag:        newETag,
			}
		}

		processed++
		elapsed := time.Since(loopStart)

		// Emit progress every 10 items and on last item
		if processed%10 == 0 || processed == total {
			itemsPerSec := float64(processed) / elapsed.Seconds()
			logger.Info("fetch_progress",
				"processed", processed,
				"total", total,
				"fetched", totalFetched,
				"skipped_304", totalSkipped,
				"errors", totalErrors,
				"elapsed", elapsed.String(),
				"items_per_sec", fmt.Sprintf("%.2f", itemsPerSec),
			)
		}
	}
	close(resultCh)

	totalElapsed := time.Since(loopStart)
	itemsPerSec := float64(0)
	if totalElapsed.Seconds() > 0 {
		itemsPerSec = float64(processed) / totalElapsed.Seconds()
	}
	logger.Info("fetch_complete",
		"fetched", totalFetched,
		"skipped_304", totalSkipped,
		"errors", totalErrors,
		"total_elapsed", totalElapsed.String(),
		"items_per_sec", fmt.Sprintf("%.2f", itemsPerSec),
	)

	if err := <-errCh; err != nil {
		st.FailRun(ctx, runID, totalFetched, totalErrors)
		return fmt.Errorf("writing reservations: %w", err)
	}

	logger.Info("run_complete", "run_id", runID, "total_elapsed", time.Since(runStart).String())
	return nil
}

// runReservationsFromFile uses a local seatmap JSON file for all hash codes.
func runReservationsFromFile(ctx context.Context, st *store.Store, runID string, hashCodes []model.ShowtimeHashCodeRow, filePath string, logger *slog.Logger, runStart time.Time) error {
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

	logger.Info("using_local_seatmap_file",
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

	logger.Info("run_complete", "run_id", runID, "total_elapsed", time.Since(runStart).String())
	return nil
}

func writeReservations(ctx context.Context, st *store.Store, runID string, results <-chan reservationResult, logger *slog.Logger) error {
	var totalWritten, totalErrors int
	writeStart := time.Now()

	for res := range results {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		itemStart := time.Now()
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
			logger.Error("insert_reservation_failed", "hash", res.HashCodeRow.ShowtimeHashCode, "err", err)
			totalErrors++
			continue
		}

		logger.LogAttrs(ctx, slog.LevelDebug, "reservation_written",
			slog.String("hash", res.HashCodeRow.ShowtimeHashCode),
			slog.Int("available", info.Available),
			slog.Int("occupied", info.Occupied),
			slog.Duration("item_elapsed", time.Since(itemStart)),
		)
		totalWritten++
	}

	logger.Info("write_complete",
		"reservations_written", totalWritten,
		"errors", totalErrors,
		"write_elapsed", time.Since(writeStart).String(),
	)

	if err := st.FinishRun(ctx, runID, totalWritten, totalErrors); err != nil {
		return fmt.Errorf("finishing run: %w", err)
	}

	return nil
}
