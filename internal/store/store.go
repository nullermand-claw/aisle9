package store

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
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
