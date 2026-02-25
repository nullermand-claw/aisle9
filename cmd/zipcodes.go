package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/nano-claw/aisle9/internal/config"
	"github.com/nano-claw/aisle9/internal/fandango"
	"github.com/nano-claw/aisle9/internal/logging"
	"github.com/nano-claw/aisle9/internal/model"
	"github.com/nano-claw/aisle9/internal/store"
	"github.com/spf13/cobra"
)

type theaterResult struct {
	Entry fandango.SitemapEntry
	Data  *fandango.TheaterPageData
	Err   error
}

func ZipcodesCmd() *cobra.Command {
	var baseURL string
	var workersOverride int

	cmd := &cobra.Command{
		Use:   "zipcodes",
		Short: "Crawl Fandango sitemap to seed theater and zip code data",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfgPath, _ := cmd.Root().PersistentFlags().GetString("config")
			return runZipcodes(cmd.Context(), cfgPath, baseURL, workersOverride)
		},
	}

	cmd.Flags().StringVar(&baseURL, "base-url", "", "override base URL (e.g. http://localhost:8080)")
	cmd.Flags().IntVar(&workersOverride, "workers", 0, "number of concurrent workers (overrides config)")

	return cmd
}

func runZipcodes(ctx context.Context, cfgPath, baseURLOverride string, workersOverride int) error {
	logger := logging.FromContext(ctx)
	runStart := time.Now()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	cfg, err := config.Load(cfgPath)
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	tcfg := cfg.Theaters
	if baseURLOverride != "" {
		tcfg.BaseURL = baseURLOverride
	}

	sitemapURL := tcfg.SitemapURL
	if sitemapURL == "" {
		sitemapURL = tcfg.BaseURL + "/sitemap-theaters-01.xml"
	}

	workers := tcfg.Workers
	if workers < 1 {
		workers = 1
	}
	if workersOverride > 0 {
		workers = workersOverride
	}

	logger.Info("run_config",
		"command", "zipcodes",
		"database", cfg.Database,
		"base_url", tcfg.BaseURL,
		"sitemap_url", sitemapURL,
		"delay_min_ms", tcfg.DelayMinMs,
		"delay_max_ms", tcfg.DelayMaxMs,
		"workers", workers,
	)

	st, err := store.Open(cfg.Database)
	if err != nil {
		return fmt.Errorf("opening store: %w", err)
	}
	defer st.Close()

	argsJSON, _ := json.Marshal(map[string]string{"sitemap_url": sitemapURL})
	runID, err := st.StartRun(ctx, "zipcodes", string(argsJSON))
	if err != nil {
		return fmt.Errorf("starting run: %w", err)
	}

	// Attach log file
	if tw := logging.TeeWriterFromContext(ctx); tw != nil {
		logPath, closeLog, err := logging.OpenRunLog(tw, cfg.LogDir, "zipcodes", runID)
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

	// Fetch and parse sitemap
	sitemapClient := fandango.NewClient(
		tcfg.BaseURL,
		time.Duration(tcfg.TimeoutSec)*time.Second,
		0, 0, // no delay for sitemap fetch
		logger,
	)

	logger.Info("fetching_sitemap", "url", sitemapURL)
	sitemapData, err := sitemapClient.FetchPage(ctx, sitemapURL)
	if err != nil {
		st.FailRun(ctx, runID, 0, 1)
		return fmt.Errorf("fetching sitemap: %w", err)
	}

	entries, err := fandango.ParseSitemap(sitemapData)
	if err != nil {
		st.FailRun(ctx, runID, 0, 1)
		return fmt.Errorf("parsing sitemap: %w", err)
	}

	logger.Info("sitemap_parsed", "entries", len(entries))

	if len(entries) == 0 {
		st.FinishRun(ctx, runID, 0, 0)
		return nil
	}

	if err := st.UpdateRunTotals(ctx, runID, len(entries), 0, 0); err != nil {
		logger.Error("update_run_totals_failed", "err", err)
	}

	// Set up RunState + ctl socket
	rs := &RunState{
		Command:      "zipcodes",
		StartTime:    runStart,
		StopFeed:     make(chan struct{}),
		CancelFn:     cancel,
		nextWorkerID: workers,
	}
	rs.MaxWorkers.Store(int32(workers))
	rs.ItemsTotal.Store(int32(len(entries)))
	rs.DelayMinMs.Store(int32(tcfg.DelayMinMs))
	rs.DelayMaxMs.Store(int32(tcfg.DelayMaxMs))
	rs.TimeoutSec.Store(int32(tcfg.TimeoutSec))

	go rs.ListenAndServeCtx(ctx, ctlSocketPath)

	// Feeder goroutine
	workCh := make(chan fandango.SitemapEntry, workers)
	go func() {
		defer close(workCh)
		for _, entry := range entries {
			select {
			case workCh <- entry:
			case <-ctx.Done():
				return
			case <-rs.StopFeed:
				return
			}
		}
	}()

	resultCh := make(chan theaterResult, 10)

	var wg sync.WaitGroup

	crawlWorker := func(workerID int) {
		defer wg.Done()
		rs.Active.Add(1)
		defer rs.Active.Add(-1)

		client := fandango.NewClient(
			tcfg.BaseURL,
			time.Duration(tcfg.TimeoutSec)*time.Second,
			tcfg.DelayMinMs,
			tcfg.DelayMaxMs,
			logger,
		)
		rs.RegisterClient(client)
		defer rs.DeregisterClient(client)

		for entry := range workCh {
			if ctx.Err() != nil {
				return
			}
			if rs.Draining.Load() {
				return
			}
			if rs.Active.Load() > rs.MaxWorkers.Load() {
				return
			}

			client.RandSleep(ctx)
			if ctx.Err() != nil {
				return
			}

			html, fetchErr := client.FetchPage(ctx, entry.URL)
			if fetchErr != nil {
				resultCh <- theaterResult{Entry: entry, Err: fetchErr}
				rs.ItemsDone.Add(1)
				rs.Errors.Add(1)
				continue
			}

			data, parseErr := fandango.ParseTheaterPage(html)
			resultCh <- theaterResult{Entry: entry, Data: data, Err: parseErr}
			rs.ItemsDone.Add(1)
			if parseErr != nil {
				rs.Errors.Add(1)
			}
		}
	}

	rs.SpawnWorkerFn = func(id int) {
		wg.Add(1)
		go crawlWorker(id)
	}

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go crawlWorker(i)
	}

	go func() {
		wg.Wait()
		close(resultCh)
	}()

	// Collector
	var totalWritten, totalErrors int

	for res := range resultCh {
		if ctx.Err() != nil {
			break
		}

		if res.Err != nil {
			logger.Error("theater_crawl_failed", "code", res.Entry.Code, "url", res.Entry.URL, "err", res.Err)
			totalErrors++
			continue
		}

		_, err := st.UpsertTheater(ctx, model.Theater{
			FandangoID: res.Entry.Code,
			Name:       res.Data.Name,
			Address:    res.Data.Address,
			City:       res.Data.City,
			State:      res.Data.State,
			ZipCode:    res.Data.ZipCode,
			Latitude:   res.Data.Latitude,
			Longitude:  res.Data.Longitude,
			IsOpen:     true,
			URL:        res.Entry.URL,
		})
		if err != nil {
			logger.Error("upsert_theater_failed", "code", res.Entry.Code, "err", err)
			totalErrors++
			continue
		}

		if res.Data.ZipCode != "" {
			if err := st.UpsertZipCode(ctx, res.Data.ZipCode, res.Data.City, res.Data.State, res.Data.Latitude, res.Data.Longitude); err != nil {
				logger.Error("upsert_zip_code_failed", "zip", res.Data.ZipCode, "err", err)
			}
		}

		totalWritten++

		logger.Debug("theater_upserted",
			"code", res.Entry.Code,
			"name", res.Data.Name,
			"zip", res.Data.ZipCode,
		)

		// Periodic progress update every 50 items
		processed := totalWritten + totalErrors
		if processed%50 == 0 {
			st.UpdateRunTotals(ctx, runID, len(entries), totalWritten, totalErrors)
		}
	}

	logger.Info("collect_complete",
		"written", totalWritten,
		"errors", totalErrors,
		"elapsed", time.Since(runStart).String(),
	)

	if ctx.Err() != nil {
		st.UpdateRunTotals(ctx, runID, len(entries), totalWritten, totalErrors)
		logger.Info("run_interrupted", "run_id", runID)
		return ctx.Err()
	}

	if err := st.FinishRun(ctx, runID, totalWritten, totalErrors); err != nil {
		return fmt.Errorf("finishing run: %w", err)
	}

	logger.Info("run_complete", "run_id", runID, "total_elapsed", time.Since(runStart).String())
	return nil
}
