package fandango

import (
	"os"
	"testing"
)

func loadFixture(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/showtimes_response.json")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestParseShowtimesResponse(t *testing.T) {
	data := loadFixture(t)
	resp, err := ParseShowtimesResponse(data)
	if err != nil {
		t.Fatalf("ParseShowtimesResponse: %v", err)
	}
	if len(resp.Theaters) != 3 {
		t.Fatalf("expected 3 theaters, got %d", len(resp.Theaters))
	}
}

func TestExtractTheaters(t *testing.T) {
	data := loadFixture(t)
	resp, err := ParseShowtimesResponse(data)
	if err != nil {
		t.Fatal(err)
	}

	theaters := ExtractTheaters(resp)
	if len(theaters) != 3 {
		t.Fatalf("expected 3 theaters, got %d", len(theaters))
	}

	// First theater: open, has movies
	th := theaters[0]
	if th.Name != "Cinema 123 by Angelika" {
		t.Errorf("theater[0].Name = %q", th.Name)
	}
	if th.FandangoID != "AADAF" {
		t.Errorf("theater[0].FandangoID = %q", th.FandangoID)
	}
	if th.ChainCode != "AFC" {
		t.Errorf("theater[0].ChainCode = %q", th.ChainCode)
	}
	if !th.IsOpen {
		t.Error("theater[0] should be open")
	}
	if th.Latitude != 40.7617 {
		t.Errorf("theater[0].Latitude = %f", th.Latitude)
	}

	// Third theater: temporarily closed
	if theaters[2].IsOpen {
		t.Error("theater[2] should be closed (isTemporarilyClosed)")
	}
}

func TestExtractMovies(t *testing.T) {
	data := loadFixture(t)
	resp, err := ParseShowtimesResponse(data)
	if err != nil {
		t.Fatal(err)
	}

	movies := ExtractMovies(resp)
	// Should have 3 unique movies across all theaters
	if len(movies) != 3 {
		t.Fatalf("expected 3 movies, got %d", len(movies))
	}

	// Find GOAT movie and check rating normalization
	var goat *ExtractedMovie
	var shorts *ExtractedMovie
	for i := range movies {
		if movies[i].Title == "GOAT" {
			goat = &movies[i]
		}
		if movies[i].Title == "Oscar Nominated Shorts" {
			shorts = &movies[i]
		}
	}

	if goat == nil {
		t.Fatal("GOAT movie not found")
	}
	if goat.Rating != "PG-13" {
		t.Errorf("GOAT rating not normalized: got %q, want %q", goat.Rating, "PG-13")
	}
	if goat.RuntimeMins == nil || *goat.RuntimeMins != 120 {
		t.Errorf("GOAT runtime: got %v", goat.RuntimeMins)
	}

	if shorts == nil {
		t.Fatal("Oscar Nominated Shorts not found")
	}
	if shorts.RuntimeMins != nil {
		t.Errorf("Shorts should have nil runtime, got %d", *shorts.RuntimeMins)
	}
}

func TestExtractShowtimes(t *testing.T) {
	data := loadFixture(t)
	resp, err := ParseShowtimesResponse(data)
	if err != nil {
		t.Fatal(err)
	}

	showtimes := ExtractShowtimes(resp, nil)
	// Theater 1 (AADAF): 3 showtimes from GOAT (2 standard + 1 IMAX) + 1 from Shorts
	// Theater 2 (BBXYZ): 0 movies, 0 showtimes
	// Theater 3 (AANJP): closed, showtimes should be SKIPPED
	// Total: 4 showtimes
	if len(showtimes) != 4 {
		t.Fatalf("expected 4 showtimes, got %d", len(showtimes))
	}

	// Check that no showtimes come from the closed theater
	for _, st := range showtimes {
		if st.TheaterFandangoID == "AANJP" {
			t.Error("should not extract showtimes from closed theater AANJP")
		}
	}

	// Check expired detection
	var foundExpired bool
	for _, st := range showtimes {
		if st.ShowtimeHashCode == "def456hash" {
			foundExpired = true
			if !st.Expired {
				t.Error("showtime def456hash should be expired (type=pastshowtime)")
			}
		}
	}
	if !foundExpired {
		t.Error("expired showtime def456hash not found")
	}

	// Check film format extraction
	var foundIMAX bool
	for _, st := range showtimes {
		if st.ShowtimeHashCode == "ghi789hash" {
			foundIMAX = true
			if st.FilmFormat != "IMAX" {
				t.Errorf("IMAX showtime film format = %q", st.FilmFormat)
			}
		}
	}
	if !foundIMAX {
		t.Error("IMAX showtime ghi789hash not found")
	}

	// Check UTC conversion: NY theater, Feb 28 (EST = UTC-5)
	// "2026-02-28+14:00" in NY -> "2026-02-28T19:00:00Z"
	for _, st := range showtimes {
		if st.ShowtimeHashCode == "abc123hash" {
			want := "2026-02-28T19:00:00Z"
			if st.TicketingDate != want {
				t.Errorf("showtime abc123hash TicketingDate = %q, want %q", st.TicketingDate, want)
			}
		}
	}
}

func TestNormalizeRating(t *testing.T) {
	tests := []struct {
		input, want string
	}{
		{"PG13", "PG-13"},
		{"PG-13", "PG-13"},
		{"R", "R"},
		{"NR", "NR"},
		{"G", "G"},
		{"PG", "PG"},
		{"NC17", "NC-17"},
		{"", ""},
	}
	for _, tt := range tests {
		got := NormalizeRating(tt.input)
		if got != tt.want {
			t.Errorf("NormalizeRating(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}
