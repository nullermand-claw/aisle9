package model

import "time"

type Theater struct {
	ID         string
	FandangoID string
	Name       string
	ChainCode  string
	ChainName  string
	Address    string
	City       string
	State      string
	ZipCode    string
	Latitude   float64
	Longitude  float64
	IsOpen     bool
	URL        string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

type Movie struct {
	ID          string
	FandangoID  string
	Title       string
	RuntimeMins *int
	ReleaseDate string
	Rating      string
	URL         string
	Genres      string // JSON array as text
	HasReserved bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type Showtime struct {
	ID               string
	TheaterID        string
	MovieID          string
	RunID            string
	TicketingDate    string
	Expired          bool
	HasMatineeMsg    bool
	ShowtimeHashCode string
	ShowtimeType     string
	FilmFormat       string
	FilmFormatHeader string
	ObservedAt       time.Time
	CreatedAt        time.Time
}

type Run struct {
	ID         string
	Command    string
	Args       string
	Status     string // running, completed, failed
	StartedAt  time.Time
	FinishedAt *time.Time
	ItemsTotal int
	ItemsDone  int
	Errors     int
}
