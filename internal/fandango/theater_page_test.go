package fandango

import (
	"math"
	"os"
	"testing"
)

func TestParseTheaterPage(t *testing.T) {
	data, err := os.ReadFile("testdata/theater_page.html")
	if err != nil {
		t.Fatal(err)
	}

	got, err := ParseTheaterPage(data)
	if err != nil {
		t.Fatal(err)
	}

	if got.Name != "The Grand Cinema" {
		t.Errorf("Name = %q, want %q", got.Name, "The Grand Cinema")
	}
	if got.Address != "606 S. Fawcett Ave." {
		t.Errorf("Address = %q, want %q", got.Address, "606 S. Fawcett Ave.")
	}
	if got.City != "Tacoma" {
		t.Errorf("City = %q, want %q", got.City, "Tacoma")
	}
	if got.State != "WA" {
		t.Errorf("State = %q, want %q", got.State, "WA")
	}
	if got.ZipCode != "98402" {
		t.Errorf("ZipCode = %q, want %q", got.ZipCode, "98402")
	}
	if math.Abs(got.Latitude-47.2583) > 0.0001 {
		t.Errorf("Latitude = %f, want ~47.2583", got.Latitude)
	}
	if math.Abs(got.Longitude-(-122.4435)) > 0.0001 {
		t.Errorf("Longitude = %f, want ~-122.4435", got.Longitude)
	}
}

func TestParseTheaterPage_NoJSONLD(t *testing.T) {
	_, err := ParseTheaterPage([]byte("<html><body></body></html>"))
	if err == nil {
		t.Fatal("expected error for missing JSON-LD")
	}
}
