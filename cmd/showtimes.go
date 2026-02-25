package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"

	"github.com/nano-claw/aisle9/internal/config"
	"github.com/nano-claw/aisle9/internal/fandango"
	"github.com/nano-claw/aisle9/internal/logging"
	"github.com/nano-claw/aisle9/internal/model"
	"github.com/nano-claw/aisle9/internal/store"
	"github.com/spf13/cobra"
)

// writeResult is sent from the main goroutine to the writer goroutine.
type writeResult struct {
	Theaters  []fandango.ExtractedTheater
	Movies    []fandango.ExtractedMovie
	Showtimes []fandango.ExtractedShowtime
}

func ShowtimesCmd() *cobra.Command {
	var filePath string
	var baseURL string

	cmd := &cobra.Command{
		Use:   "showtimes",
		Short: "Collect showtime data from Fandango",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfgPath, _ := cmd.Root().PersistentFlags().GetString("config")
			return runShowtimes(cmd.Context(), cfgPath, filePath, baseURL)
		},
	}

	cmd.Flags().StringVar(&filePath, "file", "", "path to local JSON file (skip HTTP)")
	cmd.Flags().StringVar(&baseURL, "base-url", "", "override base URL (e.g. http://localhost:8080)")

	return cmd
}

func runShowtimes(ctx context.Context, cfgPath, filePath, baseURLOverride string) error {
	logger := logging.FromContext(ctx)
	runStart := time.Now()

	// Load config
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	scfg := cfg.Showtimes
	if baseURLOverride != "" {
		scfg.BaseURL = baseURLOverride
	}

	logger.Info("run_config",
		"command", "showtimes",
		"database", cfg.Database,
		"base_url", scfg.BaseURL,
		"file", filePath,
	)

	// Open store
	st, err := store.Open(cfg.Database)
	if err != nil {
		return fmt.Errorf("opening store: %w", err)
	}
	defer st.Close()

	// Start a run
	argsJSON, _ := json.Marshal(map[string]string{"file": filePath, "base_url": scfg.BaseURL})
	runID, err := st.StartRun(ctx, "showtimes", string(argsJSON))
	if err != nil {
		return fmt.Errorf("starting run: %w", err)
	}

	// Attach log file now that we have the run ID
	if tw := logging.TeeWriterFromContext(ctx); tw != nil {
		logPath, closeLog, err := logging.OpenRunLog(tw, cfg.LogDir, "showtimes", runID)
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

	// Get showtime data from file or HTTP
	var data []byte
	if filePath != "" {
		data, err = os.ReadFile(filePath)
		if err != nil {
			st.FailRun(ctx, runID, 0, 1)
			return fmt.Errorf("reading file: %w", err)
		}
	} else {
		data, err = fetchShowtimes(ctx, scfg, logger)
		if err != nil {
			st.FailRun(ctx, runID, 0, 1)
			return fmt.Errorf("fetching showtimes: %w", err)
		}
	}

	// Parse response
	parseStart := time.Now()
	resp, err := fandango.ParseShowtimesResponse(data)
	if err != nil {
		st.FailRun(ctx, runID, 0, 1)
		return fmt.Errorf("parsing response: %w", err)
	}

	// Extract data
	theaters := fandango.ExtractTheaters(resp)
	movies := fandango.ExtractMovies(resp)
	showtimes := fandango.ExtractShowtimes(resp, logger)

	logger.Info("parsed_data",
		"theaters", len(theaters),
		"movies", len(movies),
		"showtimes", len(showtimes),
		"parse_elapsed", time.Since(parseStart).String(),
	)

	// Writer goroutine
	resultCh := make(chan writeResult, 1)
	errCh := make(chan error, 1)

	go func() {
		errCh <- writeData(ctx, st, runID, resultCh, logger)
	}()

	// Send data to writer
	resultCh <- writeResult{
		Theaters:  theaters,
		Movies:    movies,
		Showtimes: showtimes,
	}
	close(resultCh)

	// Wait for writer to finish
	if err := <-errCh; err != nil {
		st.FailRun(ctx, runID, 0, 1)
		return fmt.Errorf("writing data: %w", err)
	}

	logger.Info("run_complete", "run_id", runID, "total_elapsed", time.Since(runStart).String())
	return nil
}

// fetchShowtimes fetches showtime data via HTTP from the configured base URL.
func fetchShowtimes(ctx context.Context, scfg config.ShowtimesConfig, logger *slog.Logger) ([]byte, error) {
	u, err := url.Parse(scfg.BaseURL + "/napi/showtimes")
	if err != nil {
		return nil, fmt.Errorf("parsing URL: %w", err)
	}
	q := u.Query()
	q.Set("near", scfg.ZipCode)
	if scfg.Date != "" {
		q.Set("date", scfg.Date)
	}
	q.Set("limit", strconv.Itoa(scfg.Limit))
	u.RawQuery = q.Encode()

	logger.Info("fetching_showtimes", "url", u.String())

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}
	req.Header.Set("Accept", "application/json")

	start := time.Now()
	resp, err := http.DefaultClient.Do(req)
	elapsed := time.Since(start)
	if err != nil {
		return nil, fmt.Errorf("HTTP request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		logger.Error("showtimes_fetch_failed",
			"status", resp.StatusCode,
			"elapsed", elapsed.String(),
		)
		return nil, fmt.Errorf("unexpected status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response body: %w", err)
	}

	logger.Info("showtimes_fetched",
		"status", resp.StatusCode,
		"body_bytes", len(body),
		"elapsed", elapsed.String(),
	)

	return body, nil
}

func writeData(ctx context.Context, st *store.Store, runID string, results <-chan writeResult, logger *slog.Logger) error {
	var totalShowtimes, totalErrors int
	writeStart := time.Now()

	for result := range results {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		// Build fandango_id -> db_id maps for theaters and movies
		theaterIDs := make(map[string]string) // fandango_id -> db id
		movieIDs := make(map[string]string)   // fandango_id -> db id

		// Upsert theaters
		for _, t := range result.Theaters {
			id, err := st.UpsertTheater(ctx, model.Theater{
				FandangoID: t.FandangoID,
				Name:       t.Name,
				ChainCode:  t.ChainCode,
				ChainName:  t.ChainName,
				Address:    t.Address,
				City:       t.City,
				State:      t.State,
				ZipCode:    t.ZipCode,
				Latitude:   t.Latitude,
				Longitude:  t.Longitude,
				IsOpen:     t.IsOpen,
				URL:        t.URL,
			})
			if err != nil {
				logger.Error("upsert theater failed", "fandango_id", t.FandangoID, "err", err)
				totalErrors++
				continue
			}
			theaterIDs[t.FandangoID] = id
		}

		// Upsert movies
		for _, m := range result.Movies {
			id, err := st.UpsertMovie(ctx, model.Movie{
				FandangoID:  m.FandangoID,
				Title:       m.Title,
				RuntimeMins: m.RuntimeMins,
				ReleaseDate: m.ReleaseDate,
				Rating:      m.Rating,
				URL:         m.URL,
				Genres:      m.Genres,
				HasReserved: m.HasReserved,
			})
			if err != nil {
				logger.Error("upsert movie failed", "fandango_id", m.FandangoID, "err", err)
				totalErrors++
				continue
			}
			movieIDs[m.FandangoID] = id
		}

		// Insert showtimes
		now := time.Now().UTC()
		for _, s := range result.Showtimes {
			theaterDBID, ok := theaterIDs[s.TheaterFandangoID]
			if !ok {
				logger.Warn("theater not found for showtime", "theater_fandango_id", s.TheaterFandangoID)
				totalErrors++
				continue
			}
			movieDBID, ok := movieIDs[s.MovieFandangoID]
			if !ok {
				logger.Warn("movie not found for showtime", "movie_fandango_id", s.MovieFandangoID)
				totalErrors++
				continue
			}

			_, err := st.InsertShowtime(ctx, model.Showtime{
				TheaterID:        theaterDBID,
				MovieID:          movieDBID,
				RunID:            runID,
				TicketingDate:    s.TicketingDate,
				Expired:          s.Expired,
				HasMatineeMsg:    s.HasMatineeMsg,
				ShowtimeHashCode: s.ShowtimeHashCode,
				ShowtimeType:     s.ShowtimeType,
				FilmFormat:       s.FilmFormat,
				FilmFormatHeader: s.FilmFormatHeader,
				ObservedAt:       now,
			})
			if err != nil {
				logger.Error("insert showtime failed", "hash", s.ShowtimeHashCode, "err", err)
				totalErrors++
				continue
			}
			totalShowtimes++
		}
	}

	logger.Info("write_complete",
		"showtimes_written", totalShowtimes,
		"errors", totalErrors,
		"write_elapsed", time.Since(writeStart).String(),
	)

	if err := st.FinishRun(ctx, runID, totalShowtimes, totalErrors); err != nil {
		return fmt.Errorf("finishing run: %w", err)
	}

	return nil
}
