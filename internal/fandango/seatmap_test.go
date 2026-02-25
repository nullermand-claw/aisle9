package fandango

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func loadSeatmapFixture(t *testing.T) *SeatMapResponse {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "seatmap_response.json"))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := ParseSeatMapResponse(data)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestParseSeatMapResponse(t *testing.T) {
	resp := loadSeatmapFixture(t)
	if len(resp.Seats) != 8 {
		t.Errorf("seats = %d, want 8", len(resp.Seats))
	}
	if len(resp.Areas) != 1 {
		t.Errorf("areas = %d, want 1", len(resp.Areas))
	}
	if resp.TotalAvailableSeatCount != 6 {
		t.Errorf("TotalAvailableSeatCount = %d, want 6", resp.TotalAvailableSeatCount)
	}
}

func TestAvailableCountUsesServerTotal(t *testing.T) {
	// When TotalAvailableSeatCount is set, AvailableCount() should use it
	resp := &SeatMapResponse{
		TotalAvailableSeatCount: 42,
		Seats: []Seat{
			{Status: "A"},
		},
	}
	if got := resp.AvailableCount(); got != 42 {
		t.Errorf("AvailableCount() = %d, want 42 (server-provided)", got)
	}
}

func TestAvailableCountFallsBackToCounting(t *testing.T) {
	// When TotalAvailableSeatCount is 0, count from seats
	resp := &SeatMapResponse{
		Seats: []Seat{
			{Status: "A"},
			{Status: "O"},
			{Status: "A"},
		},
	}
	if got := resp.AvailableCount(); got != 2 {
		t.Errorf("AvailableCount() = %d, want 2 (counted)", got)
	}
}

func TestAvailableCount(t *testing.T) {
	resp := loadSeatmapFixture(t)
	if got := resp.AvailableCount(); got != 6 {
		t.Errorf("AvailableCount() = %d, want 6", got)
	}
}

func TestOccupiedCount(t *testing.T) {
	resp := loadSeatmapFixture(t)
	if got := resp.OccupiedCount(); got != 2 {
		t.Errorf("OccupiedCount() = %d, want 2", got)
	}
}

func TestOccupiedSeatPositions(t *testing.T) {
	resp := loadSeatmapFixture(t)
	seats := resp.OccupiedSeatPositions()
	if len(seats) != 2 {
		t.Fatalf("OccupiedSeatPositions() len = %d, want 2", len(seats))
	}
	// A3 is row=1,col=3; B2 is row=2,col=2
	want := map[[2]int]bool{{1, 3}: true, {2, 2}: true}
	for _, s := range seats {
		if !want[s] {
			t.Errorf("unexpected occupied seat: row=%d col=%d", s[0], s[1])
		}
	}
}

func TestBestPriceCents(t *testing.T) {
	resp := loadSeatmapFixture(t)
	if got := resp.BestPriceCents(); got != 950 {
		t.Errorf("BestPriceCents() = %d, want 950", got)
	}
}

func TestBestPriceCentsNoTickets(t *testing.T) {
	resp := &SeatMapResponse{}
	if got := resp.BestPriceCents(); got != 0 {
		t.Errorf("BestPriceCents() = %d, want 0 for empty", got)
	}
}

func TestSeatCounts(t *testing.T) {
	resp := loadSeatmapFixture(t)
	info := resp.SeatCounts()
	if info.Available != 6 {
		t.Errorf("Available = %d, want 6", info.Available)
	}
	if info.Occupied != 2 {
		t.Errorf("Occupied = %d, want 2", info.Occupied)
	}
	if len(info.OccupiedSeats) != 2 {
		t.Errorf("OccupiedSeats len = %d, want 2", len(info.OccupiedSeats))
	}
}

func TestFlexFieldsInSeatmap(t *testing.T) {
	// Ticket prices in fixture are strings like "12.99" — tests flexFloat
	resp := loadSeatmapFixture(t)
	if len(resp.Areas) == 0 || len(resp.Areas[0].TicketInfo) == 0 {
		t.Fatal("expected at least one area with ticket info")
	}
	ga := resp.Areas[0].TicketInfo[0]
	if ga.Price.Float64() != 12.99 {
		t.Errorf("General Admission price = %f, want 12.99", ga.Price.Float64())
	}
	if ga.Fee.Float64() != 2.19 {
		t.Errorf("General Admission fee = %f, want 2.19", ga.Fee.Float64())
	}
}

func TestParseSeatMapResponseInvalid(t *testing.T) {
	_, err := ParseSeatMapResponse([]byte(`{invalid`))
	if err == nil {
		t.Error("expected error for invalid JSON")
	}
}

func TestEmptySeatMap(t *testing.T) {
	data, _ := json.Marshal(SeatMapResponse{})
	resp, err := ParseSeatMapResponse(data)
	if err != nil {
		t.Fatal(err)
	}
	if resp.AvailableCount() != 0 {
		t.Errorf("AvailableCount() = %d, want 0", resp.AvailableCount())
	}
	if resp.OccupiedCount() != 0 {
		t.Errorf("OccupiedCount() = %d, want 0", resp.OccupiedCount())
	}
	if resp.BestPriceCents() != 0 {
		t.Errorf("BestPriceCents() = %d, want 0", resp.BestPriceCents())
	}
}
