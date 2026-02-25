package store

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	"github.com/nano-claw/aisle9/internal/model"
	"github.com/nano-claw/aisle9/internal/store/db"
	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schemaSQL string

type Store struct {
	sqlDB   *sql.DB
	queries *db.Queries
}

func Open(dbPath string) (*Store, error) {
	if dir := filepath.Dir(dbPath); dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return nil, fmt.Errorf("creating database directory: %w", err)
		}
	}

	sqlDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("opening database: %w", err)
	}

	if _, err := sqlDB.Exec("PRAGMA journal_mode=WAL"); err != nil {
		sqlDB.Close()
		return nil, fmt.Errorf("setting WAL mode: %w", err)
	}

	if _, err := sqlDB.Exec("PRAGMA busy_timeout = 5000"); err != nil {
		sqlDB.Close()
		return nil, fmt.Errorf("setting busy timeout: %w", err)
	}

	// SQLite only supports one writer at a time. Limiting to a single
	// connection serializes all DB access and prevents SQLITE_BUSY errors
	// from concurrent goroutines.
	sqlDB.SetMaxOpenConns(1)

	if _, err := sqlDB.Exec(schemaSQL); err != nil {
		sqlDB.Close()
		return nil, fmt.Errorf("creating schema: %w", err)
	}

	return &Store{sqlDB: sqlDB, queries: db.New(sqlDB)}, nil
}

func (s *Store) Close() error {
	return s.sqlDB.Close()
}

func (s *Store) DB() *sql.DB {
	return s.sqlDB
}

// --- Theaters ---

func (s *Store) UpsertTheater(ctx context.Context, t model.Theater) (string, error) {
	var isOpen int64
	if t.IsOpen {
		isOpen = 1
	}
	id, err := s.queries.UpsertTheater(ctx, db.UpsertTheaterParams{
		ID:         uuid.Must(uuid.NewV7()).String(),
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
		IsOpen:     isOpen,
		Url:        t.URL,
	})
	if err != nil {
		return "", fmt.Errorf("upserting theater: %w", err)
	}
	return id, nil
}

// --- Zip Codes ---

func (s *Store) UpsertZipCode(ctx context.Context, zipCode, city, state string, lat, lon float64) error {
	if zipCode == "" {
		return nil
	}
	return s.queries.UpsertZipCode(ctx, db.UpsertZipCodeParams{
		ZipCode:   zipCode,
		City:      city,
		State:     state,
		Latitude:  lat,
		Longitude: lon,
	})
}

// --- Movies ---

func (s *Store) UpsertMovie(ctx context.Context, m model.Movie) (string, error) {
	var runtimeMins *int64
	if m.RuntimeMins != nil {
		r := int64(*m.RuntimeMins)
		runtimeMins = &r
	}
	var hasReserved int64
	if m.HasReserved {
		hasReserved = 1
	}
	id, err := s.queries.UpsertMovie(ctx, db.UpsertMovieParams{
		ID:          uuid.Must(uuid.NewV7()).String(),
		FandangoID:  m.FandangoID,
		Title:       m.Title,
		RuntimeMins: runtimeMins,
		ReleaseDate: m.ReleaseDate,
		Rating:      m.Rating,
		Url:         m.URL,
		Genres:      m.Genres,
		HasReserved: hasReserved,
	})
	if err != nil {
		return "", fmt.Errorf("upserting movie: %w", err)
	}
	return id, nil
}

// --- Showtimes ---

func (s *Store) InsertShowtime(ctx context.Context, st model.Showtime) (string, error) {
	var expired, hasMatinee int64
	if st.Expired {
		expired = 1
	}
	if st.HasMatineeMsg {
		hasMatinee = 1
	}
	id, err := s.queries.InsertShowtime(ctx, db.InsertShowtimeParams{
		ID:               uuid.Must(uuid.NewV7()).String(),
		TheaterID:        st.TheaterID,
		MovieID:          st.MovieID,
		RunID:            st.RunID,
		TicketingDate:    st.TicketingDate,
		Expired:          expired,
		HasMatineeMsg:    hasMatinee,
		ShowtimeHashCode: st.ShowtimeHashCode,
		ShowtimeType:     st.ShowtimeType,
		FilmFormat:       st.FilmFormat,
		FilmFormatHeader: st.FilmFormatHeader,
		Etag:             st.ETag,
		ObservedAt:       st.ObservedAt,
	})
	if err != nil {
		return "", fmt.Errorf("inserting showtime: %w", err)
	}
	return id, nil
}

func (s *Store) GetShowtimeByHashCode(ctx context.Context, hashCode string) (*model.ShowtimeHashCodeRow, error) {
	r, err := s.queries.GetShowtimeByHashCode(ctx, hashCode)
	if err != nil {
		return nil, err
	}
	return &model.ShowtimeHashCodeRow{
		ShowtimeHashCode: r.ShowtimeHashCode,
		TheaterID:        r.TheaterID,
		MovieID:          r.MovieID,
		TicketingDate:    r.TicketingDate,
		ShowtimeType:     r.ShowtimeType,
	}, nil
}

// --- Reservations ---

func (s *Store) ListDistinctHashCodes(ctx context.Context) ([]model.ShowtimeHashCodeRow, error) {
	rows, err := s.queries.ListDistinctHashCodes(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing distinct hash codes: %w", err)
	}
	result := make([]model.ShowtimeHashCodeRow, len(rows))
	for i, r := range rows {
		result[i] = model.ShowtimeHashCodeRow{
			ShowtimeHashCode: r.ShowtimeHashCode,
			TheaterID:        r.TheaterID,
			MovieID:          r.MovieID,
			TicketingDate:    r.TicketingDate,
			ShowtimeType:     r.ShowtimeType,
		}
	}
	return result, nil
}

func (s *Store) LatestReservationByHashCode(ctx context.Context, hashCode string) (*model.Reservation, error) {
	r, err := s.queries.LatestReservationByHashCode(ctx, hashCode)
	if err != nil {
		return nil, err
	}
	return &model.Reservation{
		TheaterID:        r.TheaterID,
		MovieID:          r.MovieID,
		ShowtimeHashCode: r.ShowtimeHashCode,
		TicketingDate:    r.TicketingDate,
		ShowtimeType:     r.ShowtimeType,
		Available:        int(r.Available),
		Occupied:         int(r.Occupied),
		PriceCents:       int(r.PriceCents),
		ETag:             r.Etag,
		OccupiedSeats:    r.OccupiedSeats,
	}, nil
}

func (s *Store) InsertReservation(ctx context.Context, r model.Reservation) (string, error) {
	id, err := s.queries.InsertReservation(ctx, db.InsertReservationParams{
		ID:               uuid.Must(uuid.NewV7()).String(),
		TheaterID:        r.TheaterID,
		MovieID:          r.MovieID,
		ShowtimeHashCode: r.ShowtimeHashCode,
		TicketingDate:    r.TicketingDate,
		ShowtimeType:     r.ShowtimeType,
		ObservedAt:       r.ObservedAt,
		Available:        int64(r.Available),
		Occupied:         int64(r.Occupied),
		PriceCents:       int64(r.PriceCents),
		Etag:             r.ETag,
		RunID:            r.RunID,
		OccupiedSeats:    r.OccupiedSeats,
	})
	if err != nil {
		return "", fmt.Errorf("inserting reservation: %w", err)
	}
	return id, nil
}

func (s *Store) LatestETagByHashCode(ctx context.Context, hashCode string) (string, error) {
	etag, err := s.queries.LatestETagByHashCode(ctx, hashCode)
	if err != nil {
		return "", err // caller checks for sql.ErrNoRows
	}
	return etag, nil
}

// --- Queue ---

func (s *Store) InsertQueueItem(ctx context.Context, item model.QueueItem) error {
	return s.queries.InsertQueueItem(ctx, db.InsertQueueItemParams{
		ID:               item.ID,
		RunID:            item.RunID,
		ShowtimeHashCode: item.ShowtimeHashCode,
		TheaterID:        item.TheaterID,
		MovieID:          item.MovieID,
		TicketingDate:    item.TicketingDate,
		ShowtimeType:     item.ShowtimeType,
		Etag:             item.ETag,
	})
}

func (s *Store) ListPendingQueueItems(ctx context.Context, runID string) ([]model.QueueItem, error) {
	rows, err := s.queries.ListPendingQueueItems(ctx, runID)
	if err != nil {
		return nil, fmt.Errorf("listing pending queue items: %w", err)
	}
	items := make([]model.QueueItem, len(rows))
	for i, r := range rows {
		items[i] = model.QueueItem{
			ID:               r.ID,
			RunID:            r.RunID,
			ShowtimeHashCode: r.ShowtimeHashCode,
			TheaterID:        r.TheaterID,
			MovieID:          r.MovieID,
			TicketingDate:    r.TicketingDate,
			ShowtimeType:     r.ShowtimeType,
			ETag:             r.Etag,
			Status:           r.Status,
		}
	}
	return items, nil
}

func (s *Store) UpdateQueueItemStatus(ctx context.Context, id, status string) error {
	return s.queries.UpdateQueueItemStatus(ctx, db.UpdateQueueItemStatusParams{
		Status: status,
		ID:     id,
	})
}

func (s *Store) ResetWorkingToPending(ctx context.Context, runID string) error {
	return s.queries.ResetWorkingToPending(ctx, runID)
}

func (s *Store) FindIncompleteRun(ctx context.Context, command string) (*model.Run, error) {
	r, err := s.queries.FindIncompleteRun(ctx, command)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("finding incomplete run: %w", err)
	}
	return &model.Run{
		ID:         r.ID,
		Command:    r.Command,
		Args:       r.Args,
		Status:     r.Status,
		StartedAt:  r.StartedAt,
		FinishedAt: r.FinishedAt,
		ItemsTotal: int(r.ItemsTotal),
		ItemsDone:  int(r.ItemsDone),
		Errors:     int(r.Errors),
	}, nil
}

// PopulateQueue lists distinct hash codes, looks up ETags, and inserts queue items.
// Returns the number of items inserted.
func (s *Store) PopulateQueue(ctx context.Context, runID string, logger *slog.Logger) (int, error) {
	if logger == nil {
		logger = slog.Default()
	}
	hashCodes, err := s.ListDistinctHashCodes(ctx)
	if err != nil {
		return 0, fmt.Errorf("listing hash codes: %w", err)
	}

	seen := make(map[string]bool)
	count := 0
	for _, hc := range hashCodes {
		if seen[hc.ShowtimeHashCode] {
			continue
		}
		seen[hc.ShowtimeHashCode] = true

		etag, err := s.LatestETagByHashCode(ctx, hc.ShowtimeHashCode)
		if err != nil && err != sql.ErrNoRows {
			logger.Error("etag_lookup_failed", "hash", hc.ShowtimeHashCode, "err", err)
			continue
		}

		if err := s.InsertQueueItem(ctx, model.QueueItem{
			ID:               uuid.Must(uuid.NewV7()).String(),
			RunID:            runID,
			ShowtimeHashCode: hc.ShowtimeHashCode,
			TheaterID:        hc.TheaterID,
			MovieID:          hc.MovieID,
			TicketingDate:    hc.TicketingDate,
			ShowtimeType:     hc.ShowtimeType,
			ETag:             etag,
		}); err != nil {
			return count, fmt.Errorf("inserting queue item: %w", err)
		}
		count++
	}
	return count, nil
}

// --- Runs ---

func (s *Store) StartRun(ctx context.Context, command, args string) (string, error) {
	id, err := s.queries.StartRun(ctx, db.StartRunParams{
		ID:        uuid.Must(uuid.NewV7()).String(),
		Command:   command,
		Args:      args,
		StartedAt: time.Now().UTC(),
	})
	if err != nil {
		return "", fmt.Errorf("starting run: %w", err)
	}
	return id, nil
}

func (s *Store) FinishRun(ctx context.Context, id string, itemsDone, errors int) error {
	now := time.Now().UTC()
	return s.queries.FinishRun(ctx, db.FinishRunParams{
		FinishedAt: &now,
		ItemsDone:  int64(itemsDone),
		Errors:     int64(errors),
		ID:         id,
	})
}

func (s *Store) FailRun(ctx context.Context, id string, itemsDone, errors int) error {
	now := time.Now().UTC()
	return s.queries.FailRun(ctx, db.FailRunParams{
		FinishedAt: &now,
		ItemsDone:  int64(itemsDone),
		Errors:     int64(errors),
		ID:         id,
	})
}

func (s *Store) UpdateRunTotals(ctx context.Context, id string, itemsTotal, itemsDone, errors int) error {
	return s.queries.UpdateRunTotals(ctx, db.UpdateRunTotalsParams{
		ItemsTotal: int64(itemsTotal),
		ItemsDone:  int64(itemsDone),
		Errors:     int64(errors),
		ID:         id,
	})
}

func (s *Store) GetRun(ctx context.Context, id string) (model.Run, error) {
	r, err := s.queries.GetRun(ctx, id)
	if err != nil {
		return model.Run{}, fmt.Errorf("getting run: %w", err)
	}
	return model.Run{
		ID:         r.ID,
		Command:    r.Command,
		Args:       r.Args,
		Status:     r.Status,
		StartedAt:  r.StartedAt,
		FinishedAt: r.FinishedAt,
		ItemsTotal: int(r.ItemsTotal),
		ItemsDone:  int(r.ItemsDone),
		Errors:     int(r.Errors),
	}, nil
}
