package fandango

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
)

// --- Fandango API response types ---

type ShowtimesResponse struct {
	Theaters []APITheater `json:"theaters"`
}

type APITheater struct {
	ID                  string     `json:"id"`
	Name                string     `json:"name"`
	ChainCode           string     `json:"chainCode"`
	ChainName           string     `json:"chainName"`
	Address1            string     `json:"address1"`
	City                string     `json:"city"`
	State               string     `json:"state"`
	Zip                 string     `json:"zip"`
	Geo                 GeoPoint   `json:"geo"`
	HasShowtimes        bool       `json:"hasShowtimes"`
	IsTemporarilyClosed bool       `json:"isTemporarilyClosed"`
	SluggedName         string     `json:"sluggedName"`
	TheaterPageURL      string     `json:"theaterPageUrl"`
	Movies              []APIMovie `json:"movies"`
}

type GeoPoint struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

type APIMovie struct {
	ID          int          `json:"id"`
	Title       string       `json:"title"`
	Runtime     json.Number  `json:"runtime"`
	ReleaseDate string       `json:"releaseDate"`
	Rating      string       `json:"rating"`
	MopURI      string       `json:"mopURI"`
	Genres      []string     `json:"genres"`
	Variants    []APIVariant `json:"variants"`
}

type APIVariant struct {
	AmenityGroups []APIAmenityGroup `json:"amenityGroups"`
}

type APIAmenityGroup struct {
	HasReservedSeating bool          `json:"hasReservedSeating"`
	AmenityString      string        `json:"amenityString"`
	Showtimes          []APIShowtime `json:"showtimes"`
}

type APIShowtime struct {
	Date             string          `json:"date"`
	TicketingDate    string          `json:"ticketingDate"`
	Expired          bool            `json:"expired"`
	HasMatineeMsg    bool            `json:"hasMatineeMessage"`
	ShowtimeHashCode string          `json:"showtimeHashCode"`
	Type             string          `json:"type"`
	FilmFormat       []APIFilmFormat `json:"filmFormat"`
}

type APIFilmFormat struct {
	FilterName string `json:"filterName"`
	Order      int    `json:"order"`
}

// --- Extracted domain types (flat, ready for DB insertion) ---

type ExtractedTheater struct {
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
}

type ExtractedMovie struct {
	FandangoID  string
	Title       string
	RuntimeMins *int
	ReleaseDate string
	Rating      string
	URL         string
	Genres      string // JSON array as text
	HasReserved bool
}

type ExtractedShowtime struct {
	TheaterFandangoID string
	MovieFandangoID   string
	TicketingDate     string
	Expired           bool
	HasMatineeMsg     bool
	ShowtimeHashCode  string
	ShowtimeType      string
	FilmFormat        string
	FilmFormatHeader  string
}

// ParseShowtimesResponse unmarshals raw JSON into the API response struct.
func ParseShowtimesResponse(data []byte) (*ShowtimesResponse, error) {
	var resp ShowtimesResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("parsing showtimes response: %w", err)
	}
	return &resp, nil
}

// ExtractTheaters returns flat theater records from the API response.
func ExtractTheaters(resp *ShowtimesResponse) []ExtractedTheater {
	theaters := make([]ExtractedTheater, 0, len(resp.Theaters))
	for _, t := range resp.Theaters {
		url := t.TheaterPageURL
		if url == "" && t.SluggedName != "" && t.ID != "" {
			url = "/" + t.SluggedName + "/" + t.ID + "/theater-page"
		}
		theaters = append(theaters, ExtractedTheater{
			FandangoID: t.ID,
			Name:       strings.TrimSpace(t.Name),
			ChainCode:  t.ChainCode,
			ChainName:  t.ChainName,
			Address:    t.Address1,
			City:       t.City,
			State:      t.State,
			ZipCode:    t.Zip,
			Latitude:   t.Geo.Latitude,
			Longitude:  t.Geo.Longitude,
			IsOpen:     !t.IsTemporarilyClosed,
			URL:        url,
		})
	}
	return theaters
}

// ExtractMovies returns deduplicated flat movie records from the API response.
// Movies may appear in multiple theaters; dedup by fandango ID.
func ExtractMovies(resp *ShowtimesResponse) []ExtractedMovie {
	seen := make(map[string]bool)
	var movies []ExtractedMovie

	for _, t := range resp.Theaters {
		for _, m := range t.Movies {
			fid := strconv.Itoa(m.ID)
			if seen[fid] {
				continue
			}
			seen[fid] = true

			var runtimeMins *int
			if s := m.Runtime.String(); s != "" && s != "0" {
				if r, err := strconv.Atoi(s); err == nil && r > 0 {
					runtimeMins = &r
				}
			}

			genresJSON, _ := json.Marshal(m.Genres)

			// Check if any amenity group has reserved seating
			hasReserved := false
			for _, v := range m.Variants {
				for _, ag := range v.AmenityGroups {
					if ag.HasReservedSeating {
						hasReserved = true
					}
				}
			}

			movies = append(movies, ExtractedMovie{
				FandangoID:  fid,
				Title:       m.Title,
				RuntimeMins: runtimeMins,
				ReleaseDate: m.ReleaseDate,
				Rating:      NormalizeRating(m.Rating),
				URL:         m.MopURI,
				Genres:      string(genresJSON),
				HasReserved: hasReserved,
			})
		}
	}
	return movies
}

// ExtractShowtimes returns flat showtime records from the API response.
// Skips showtimes from temporarily closed theaters.
func ExtractShowtimes(resp *ShowtimesResponse, logger *slog.Logger) []ExtractedShowtime {
	if logger == nil {
		logger = slog.Default()
	}
	var showtimes []ExtractedShowtime

	for _, t := range resp.Theaters {
		if t.IsTemporarilyClosed {
			continue
		}
		for _, m := range t.Movies {
			movieFID := strconv.Itoa(m.ID)
			for _, v := range m.Variants {
				for _, ag := range v.AmenityGroups {
					for _, st := range ag.Showtimes {
						if st.ShowtimeHashCode == "" {
							continue
						}
						filmFormat := ""
						if len(st.FilmFormat) > 0 {
							filmFormat = st.FilmFormat[0].FilterName
						}
						// Use explicit expired field; fall back to type check
						expired := st.Expired || st.Type == "pastshowtime"
						// Use ticketingDate if available, fall back to date
						ticketingDate := st.TicketingDate
						if ticketingDate == "" {
							ticketingDate = st.Date
						}
						// Convert local theater time to UTC
						utcDate, err := ParseTicketingDate(ticketingDate, t.State)
						if err != nil {
							logger.Warn("skipping showtime: bad ticketing date",
								"theater", t.ID, "movie", movieFID,
								"raw", ticketingDate, "error", err)
							continue
						}
						ticketingDate = utcDate
						showtimes = append(showtimes, ExtractedShowtime{
							TheaterFandangoID: t.ID,
							MovieFandangoID:   movieFID,
							TicketingDate:     ticketingDate,
							Expired:           expired,
							HasMatineeMsg:     st.HasMatineeMsg,
							ShowtimeHashCode:  st.ShowtimeHashCode,
							ShowtimeType:      st.Type,
							FilmFormat:        filmFormat,
							FilmFormatHeader:  amenityStringToJSON(ag.AmenityString),
						})
					}
				}
			}
		}
	}
	return showtimes
}

// amenityStringToJSON converts a comma-separated amenity string to a JSON array.
// e.g. "Reserved seating, Closed caption" -> `["Reserved seating","Closed caption"]`
func amenityStringToJSON(s string) string {
	if s == "" {
		return "[]"
	}
	parts := strings.Split(s, ", ")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	j, _ := json.Marshal(parts)
	return string(j)
}

// NormalizeRating normalizes MPAA ratings (e.g. "PG13" -> "PG-13").
func NormalizeRating(rating string) string {
	replacements := map[string]string{
		"PG13": "PG-13",
		"NC17": "NC-17",
	}
	if normalized, ok := replacements[rating]; ok {
		return normalized
	}
	return rating
}
