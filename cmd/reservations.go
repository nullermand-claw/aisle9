package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/nano-claw/aisle9/internal/config"
	"github.com/nano-claw/aisle9/internal/fandango"
	"github.com/nano-claw/aisle9/internal/logging"
	"github.com/nano-claw/aisle9/internal/model"
	"github.com/nano-claw/aisle9/internal/store"
	"github.com/spf13/cobra"
)

// queueResult is sent from a worker to the collector goroutine.
type queueResult struct {
	Item    model.QueueItem
	SeatMap *fandango.SeatMapResponse
	ETag    string
	Err     error
}

func ReservationsCmd() *cobra.Command {
	var filePath string
	var baseURL string
	var workersOverride int
	var resume bool
	var showtimeHash string

	cmd := &cobra.Command{
		Use:   "reservations",
		Short: "Scan seatmaps to track reservation data",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfgPath, _ := cmd.Root().PersistentFlags().GetString("config")
			return runReservations(cmd.Context(), cfgPath, filePath, baseURL, workersOverride, resume, showtimeHash)
		},
	}

	cmd.Flags().StringVar(&filePath, "file", "", "path to local seatmap JSON file (skips HTTP)")
	cmd.Flags().StringVar(&baseURL, "base-url", "", "override base URL (e.g. http://localhost:8080)")
	cmd.Flags().IntVar(&workersOverride, "workers", 0, "number of concurrent workers (overrides config)")
	cmd.Flags().BoolVar(&resume, "resume", false, "resume an incomplete run")
	cmd.Flags().StringVar(&showtimeHash, "showtime", "", "process a single showtime by hash code")

	return cmd
}

func runReservations(ctx context.Context, cfgPath, filePath, baseURLOverride string, workersOverride int, resume bool, showtimeHash string) error {
	logger := logging.FromContext(ctx)
	runStart := time.Now()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	cfg, err := config.Load(cfgPath)
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	rcfg := cfg.Reservations
	if baseURLOverride != "" {
		rcfg.BaseURL = baseURLOverride
	}

	workers := rcfg.Workers
	if workers < 1 {
		workers = 1
	}
	if workersOverride > 0 {
		workers = workersOverride
	}

	logger.Info("run_config",
		"command", "reservations",
		"database", cfg.Database,
		"base_url", rcfg.BaseURL,
		"delay_min_ms", rcfg.DelayMinMs,
		"delay_max_ms", rcfg.DelayMaxMs,
		"workers", workers,
		"file", filePath,
		"resume", resume,
	)

	st, err := store.Open(cfg.Database)
	if err != nil {
		return fmt.Errorf("opening store: %w", err)
	}
	defer st.Close()

	var runID string

	if resume {
		incomplete, err := st.FindIncompleteRun(ctx, "reservations")
		if err != nil {
			return fmt.Errorf("finding incomplete run: %w", err)
		}
		if incomplete != nil {
			runID = incomplete.ID
			logger.Info("resuming_run", "run_id", runID)
			if err := st.ResetWorkingToPending(ctx, runID); err != nil {
				return fmt.Errorf("resetting working items: %w", err)
			}
		} else {
			logger.Warn("no_incomplete_run_found", "msg", "starting fresh run")
			resume = false // fall through to fresh run
		}
	}

	if !resume {
		argsJSON, _ := json.Marshal(map[string]string{"file": filePath, "showtime": showtimeHash})
		runID, err = st.StartRun(ctx, "reservations", string(argsJSON))
		if err != nil {
			return fmt.Errorf("starting run: %w", err)
		}

		if showtimeHash != "" {
			// Single showtime mode: queue just one item
			hc, err := st.GetShowtimeByHashCode(ctx, showtimeHash)
			if err != nil {
				st.FailRun(ctx, runID, 0, 1)
				return fmt.Errorf("looking up showtime %s: %w", showtimeHash, err)
			}
			etag, _ := st.LatestETagByHashCode(ctx, showtimeHash)
			if err := st.InsertQueueItem(ctx, model.QueueItem{
				ID:               newUUID(),
				RunID:            runID,
				ShowtimeHashCode: hc.ShowtimeHashCode,
				TheaterID:        hc.TheaterID,
				MovieID:          hc.MovieID,
				TicketingDate:    hc.TicketingDate,
				ShowtimeType:     hc.ShowtimeType,
				ETag:             etag,
			}); err != nil {
				st.FailRun(ctx, runID, 0, 1)
				return fmt.Errorf("inserting queue item: %w", err)
			}
			logger.Info("queue_populated", "count", 1, "showtime", showtimeHash)
			if err := st.UpdateRunTotals(ctx, runID, 1, 0, 0); err != nil {
				logger.Error("update_run_totals_failed", "err", err)
			}
		} else {
			// Normal mode: populate full queue
			queueSize, err := st.PopulateQueue(ctx, runID, logger)
			if err != nil {
				st.FailRun(ctx, runID, 0, 1)
				return fmt.Errorf("populating queue: %w", err)
			}
			logger.Info("queue_populated", "count", queueSize)

			if queueSize == 0 {
				logger.Info("no items to process")
				st.FinishRun(ctx, runID, 0, 0)
				return nil
			}

			if err := st.UpdateRunTotals(ctx, runID, queueSize, 0, 0); err != nil {
				logger.Error("update_run_totals_failed", "err", err)
			}
		}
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

	// Load pending items from the queue
	pendingItems, err := st.ListPendingQueueItems(ctx, runID)
	if err != nil {
		st.FailRun(ctx, runID, 0, 1)
		return fmt.Errorf("listing pending items: %w", err)
	}

	if len(pendingItems) == 0 {
		logger.Info("no pending items")
		st.FinishRun(ctx, runID, 0, 0)
		return nil
	}

	logger.Info("pending_items", "count", len(pendingItems))

	resultCh := make(chan queueResult, 10)

	// File mode: load all items into workCh upfront, single goroutine reads local file
	if filePath != "" {
		workCh := make(chan model.QueueItem, len(pendingItems))
		for _, item := range pendingItems {
			if err := st.UpdateQueueItemStatus(ctx, item.ID, "working"); err != nil {
				logger.Error("mark_working_failed", "id", item.ID, "err", err)
				continue
			}
			workCh <- item
		}
		close(workCh)

		go func() {
			defer close(resultCh)
			processFileItems(ctx, workCh, filePath, resultCh, logger)
		}()
	} else {
		// HTTP mode: RunState + feeder goroutine + dynamic workers
		rs := &RunState{
			Command:      "reservations",
			StartTime:    runStart,
			StopFeed:     make(chan struct{}),
			CancelFn:     cancel,
			nextWorkerID: workers,
		}
		rs.MaxWorkers.Store(int32(workers))
		rs.ItemsTotal.Store(int32(len(pendingItems)))
		rs.DelayMinMs.Store(int32(rcfg.DelayMinMs))
		rs.DelayMaxMs.Store(int32(rcfg.DelayMaxMs))
		rs.TimeoutSec.Store(int32(rcfg.TimeoutSec))

		go rs.ListenAndServeCtx(ctx, ctlSocketPath)

		// Mark all items as "working" upfront to avoid DB writes in the feeder.
		for _, item := range pendingItems {
			if err := st.UpdateQueueItemStatus(ctx, item.ID, "working"); err != nil {
				logger.Error("mark_working_failed", "id", item.ID, "err", err)
			}
		}

		// Feeder goroutine: sends items to workers (no DB writes)
		workCh := make(chan model.QueueItem, workers)
		go func() {
			defer close(workCh)
			for _, item := range pendingItems {
				select {
				case workCh <- item:
				case <-ctx.Done():
					return
				case <-rs.StopFeed:
					return
				}
			}
		}()

		var wg sync.WaitGroup

		scanWorker := func(workerID int) {
			defer wg.Done()
			rs.Active.Add(1)
			defer rs.Active.Add(-1)

			client := fandango.NewClient(
				rcfg.BaseURL,
				time.Duration(rcfg.TimeoutSec)*time.Second,
				rcfg.DelayMinMs,
				rcfg.DelayMaxMs,
				logger,
			)
			rs.RegisterClient(client)
			defer rs.DeregisterClient(client)

			for item := range workCh {
				if ctx.Err() != nil {
					return
				}
				if rs.Draining.Load() {
					return
				}
				// Check if we should self-exit (scaling down)
				if rs.Active.Load() > rs.MaxWorkers.Load() {
					return
				}

				client.RandSleep(ctx)
				if ctx.Err() != nil {
					return
				}

				resp, newETag, fetchErr := client.FetchSeatMap(ctx, item.ShowtimeHashCode, item.ETag)
				resultCh <- queueResult{
					Item:    item,
					SeatMap: resp,
					ETag:    newETag,
					Err:     fetchErr,
				}
				rs.ItemsDone.Add(1)
				if fetchErr != nil {
					rs.Errors.Add(1)
				}
			}
		}

		rs.SpawnWorkerFn = func(id int) {
			wg.Add(1)
			go scanWorker(id)
		}

		for i := 0; i < workers; i++ {
			wg.Add(1)
			go scanWorker(i)
		}

		go func() {
			wg.Wait()
			close(resultCh)
		}()
	}

	// Collector: single goroutine processes results
	var totalWritten, totalSkipped, totalErrors int
	collectStart := time.Now()

	for res := range resultCh {
		if ctx.Err() != nil {
			break
		}

		if res.Err != nil {
			logger.Error("fetch_seatmap_failed", "hash", res.Item.ShowtimeHashCode, "err", res.Err)
			totalErrors++
			st.UpdateQueueItemStatus(ctx, res.Item.ID, "failed")
			continue
		}

		if res.SeatMap == nil {
			// ETag unchanged — copy previous observation with new run_id/observed_at
			logger.LogAttrs(ctx, slog.LevelDebug, "etag_not_modified",
				slog.String("hash", res.Item.ShowtimeHashCode),
				slog.String("etag", res.ETag),
			)
			prev, err := st.LatestReservationByHashCode(ctx, res.Item.ShowtimeHashCode)
			if err != nil {
				logger.Error("lookup_previous_reservation_failed", "hash", res.Item.ShowtimeHashCode, "err", err)
				totalSkipped++
				st.UpdateQueueItemStatus(ctx, res.Item.ID, "completed")
				continue
			}
			prev.RunID = runID
			prev.ObservedAt = time.Now().UTC()
			if _, err := st.InsertReservation(ctx, *prev); err != nil {
				logger.Error("insert_reservation_copy_failed", "hash", res.Item.ShowtimeHashCode, "err", err)
				totalErrors++
				st.UpdateQueueItemStatus(ctx, res.Item.ID, "failed")
				continue
			}
			totalWritten++
			st.UpdateQueueItemStatus(ctx, res.Item.ID, "completed")
			continue
		}

		etagChanged := res.Item.ETag == "" || res.Item.ETag != res.ETag
		logger.LogAttrs(ctx, slog.LevelDebug, "etag_result",
			slog.String("hash", res.Item.ShowtimeHashCode),
			slog.String("old_etag", res.Item.ETag),
			slog.String("new_etag", res.ETag),
			slog.Bool("changed", etagChanged),
		)

		info := res.SeatMap.SeatCounts()
		priceCents := res.SeatMap.BestPriceCents()
		occupiedJSON, _ := json.Marshal(info.OccupiedSeats)

		_, err := st.InsertReservation(ctx, model.Reservation{
			TheaterID:        res.Item.TheaterID,
			MovieID:          res.Item.MovieID,
			ShowtimeHashCode: res.Item.ShowtimeHashCode,
			TicketingDate:    res.Item.TicketingDate,
			ShowtimeType:     res.Item.ShowtimeType,
			ObservedAt:       time.Now().UTC(),
			Available:        info.Available,
			Occupied:         info.Occupied,
			PriceCents:       priceCents,
			ETag:             res.ETag,
			RunID:            runID,
			OccupiedSeats:    string(occupiedJSON),
		})
		if err != nil {
			logger.Error("insert_reservation_failed", "hash", res.Item.ShowtimeHashCode, "err", err)
			totalErrors++
			st.UpdateQueueItemStatus(ctx, res.Item.ID, "failed")
			continue
		}

		totalWritten++
		st.UpdateQueueItemStatus(ctx, res.Item.ID, "completed")

		logger.LogAttrs(ctx, slog.LevelDebug, "reservation_written",
			slog.String("hash", res.Item.ShowtimeHashCode),
			slog.Int("available", info.Available),
			slog.Int("occupied", info.Occupied),
		)

		// Periodic progress update every 10 items
		processed := totalWritten + totalSkipped + totalErrors
		if processed%10 == 0 {
			st.UpdateRunTotals(ctx, runID, len(pendingItems), totalWritten, totalErrors)
		}
	}

	elapsed := time.Since(collectStart)
	logger.Info("collect_complete",
		"written", totalWritten,
		"skipped_304", totalSkipped,
		"errors", totalErrors,
		"elapsed", elapsed.String(),
	)

	if ctx.Err() != nil {
		// Interrupted — leave run as "running" for resume
		st.UpdateRunTotals(ctx, runID, len(pendingItems), totalWritten, totalErrors)
		logger.Info("run_interrupted", "run_id", runID)
		return ctx.Err()
	}

	if err := st.FinishRun(ctx, runID, totalWritten, totalErrors); err != nil {
		return fmt.Errorf("finishing run: %w", err)
	}

	logger.Info("run_complete", "run_id", runID, "total_elapsed", time.Since(runStart).String())
	return nil
}

// processFileItems reads a local seatmap file and sends results for all queue items.
func processFileItems(ctx context.Context, workCh <-chan model.QueueItem, filePath string, resultCh chan<- queueResult, logger *slog.Logger) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		logger.Error("read_seatmap_file_failed", "file", filePath, "err", err)
		return
	}

	seatmap, err := fandango.ParseSeatMapResponse(data)
	if err != nil {
		logger.Error("parse_seatmap_file_failed", "file", filePath, "err", err)
		return
	}

	logger.Info("using_local_seatmap_file",
		"file", filePath,
		"available", seatmap.AvailableCount(),
		"occupied", seatmap.OccupiedCount(),
		"best_price_cents", seatmap.BestPriceCents(),
	)

	for item := range workCh {
		if ctx.Err() != nil {
			return
		}
		resultCh <- queueResult{
			Item:    item,
			SeatMap: seatmap,
			ETag:    "",
		}
	}
}

func newUUID() string {
	return uuid.Must(uuid.NewV7()).String()
}
