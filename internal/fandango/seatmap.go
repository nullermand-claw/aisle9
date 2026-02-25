package fandango

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

// SeatMapResponse is the top-level response from /napi/seatMap/{hashCode}.
type SeatMapResponse struct {
	TotalSeatCount          int    `json:"totalSeatCount"`
	TotalAvailableSeatCount int    `json:"totalAvailableSeatCount"`
	Seats                   []Seat `json:"seats"`
	Areas                   []Area `json:"areas"`
}

type Seat struct {
	ID     flexString `json:"id"`
	Row    int        `json:"row"`
	Column int        `json:"column"`
	Status flexString `json:"status"` // "A" = available, "O" = occupied
}

type Area struct {
	Code       string       `json:"code"`
	ID         string       `json:"id"`
	Name       string       `json:"name"`
	TicketInfo []TicketInfo `json:"ticketInfo"`
}

type TicketInfo struct {
	Price flexFloat `json:"price"`
	Fee   flexFloat `json:"fee"`
	Desc  string    `json:"desc"`
}

// SeatInfo holds computed seat counts from a seatmap response.
type SeatInfo struct {
	Available     int
	Occupied      int
	OccupiedSeats [][2]int // list of occupied seats as [row, column] pairs
}

// AvailableCount returns the number of available seats,
// using the server-provided total when present.
func (r *SeatMapResponse) AvailableCount() int {
	if r.TotalAvailableSeatCount > 0 {
		return r.TotalAvailableSeatCount
	}
	count := 0
	for _, seat := range r.Seats {
		if strings.EqualFold(seat.Status.String(), "A") {
			count++
		}
	}
	return count
}

// OccupiedCount returns the number of occupied (sold) seats.
func (r *SeatMapResponse) OccupiedCount() int {
	count := 0
	for _, seat := range r.Seats {
		if strings.EqualFold(seat.Status.String(), "O") {
			count++
		}
	}
	return count
}

// OccupiedSeatPositions returns the [row, column] pairs of all occupied seats.
func (r *SeatMapResponse) OccupiedSeatPositions() [][2]int {
	var seats [][2]int
	for _, seat := range r.Seats {
		if strings.EqualFold(seat.Status.String(), "O") {
			seats = append(seats, [2]int{seat.Row, seat.Column})
		}
	}
	return seats
}

// BestPriceCents returns the lowest ticket price in cents. Returns 0 if no pricing.
func (r *SeatMapResponse) BestPriceCents() int {
	best := math.MaxFloat64
	for _, area := range r.Areas {
		for _, ti := range area.TicketInfo {
			p := ti.Price.Float64()
			if p > 0 && p < best {
				best = p
			}
		}
	}
	if best == math.MaxFloat64 {
		return 0
	}
	return int(math.Round(best * 100))
}

// SeatCounts returns an aggregated SeatInfo in a single pass over the seats.
func (r *SeatMapResponse) SeatCounts() SeatInfo {
	var available, occupied int
	var occupiedSeats [][2]int

	for _, seat := range r.Seats {
		s := seat.Status.String()
		switch {
		case strings.EqualFold(s, "A"):
			available++
		case strings.EqualFold(s, "O"):
			occupied++
			occupiedSeats = append(occupiedSeats, [2]int{seat.Row, seat.Column})
		}
	}

	// Prefer server-provided available count when present
	if r.TotalAvailableSeatCount > 0 {
		available = r.TotalAvailableSeatCount
	}

	return SeatInfo{
		Available:     available,
		Occupied:      occupied,
		OccupiedSeats: occupiedSeats,
	}
}

// ParseSeatMapResponse unmarshals raw JSON into a SeatMapResponse.
func ParseSeatMapResponse(data []byte) (*SeatMapResponse, error) {
	var resp SeatMapResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("parsing seatmap response: %w", err)
	}
	return &resp, nil
}
