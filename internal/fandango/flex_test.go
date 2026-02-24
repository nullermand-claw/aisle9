package fandango

import (
	"encoding/json"
	"testing"
)

func TestFlexStringFromString(t *testing.T) {
	var f flexString
	if err := json.Unmarshal([]byte(`"hello"`), &f); err != nil {
		t.Fatal(err)
	}
	if f.String() != "hello" {
		t.Errorf("got %q, want %q", f.String(), "hello")
	}
}

func TestFlexStringFromNumber(t *testing.T) {
	var f flexString
	if err := json.Unmarshal([]byte(`42`), &f); err != nil {
		t.Fatal(err)
	}
	if f.String() != "42" {
		t.Errorf("got %q, want %q", f.String(), "42")
	}
}

func TestFlexStringFromFloat(t *testing.T) {
	var f flexString
	if err := json.Unmarshal([]byte(`3.14`), &f); err != nil {
		t.Fatal(err)
	}
	if f.String() != "3.14" {
		t.Errorf("got %q, want %q", f.String(), "3.14")
	}
}

func TestFlexStringInvalid(t *testing.T) {
	var f flexString
	if err := json.Unmarshal([]byte(`[1,2]`), &f); err == nil {
		t.Error("expected error for array input")
	}
}

func TestFlexFloatFromNumber(t *testing.T) {
	var f flexFloat
	if err := json.Unmarshal([]byte(`12.50`), &f); err != nil {
		t.Fatal(err)
	}
	if f.Float64() != 12.50 {
		t.Errorf("got %f, want 12.50", f.Float64())
	}
}

func TestFlexFloatFromString(t *testing.T) {
	var f flexFloat
	if err := json.Unmarshal([]byte(`"9.99"`), &f); err != nil {
		t.Fatal(err)
	}
	if f.Float64() != 9.99 {
		t.Errorf("got %f, want 9.99", f.Float64())
	}
}

func TestFlexFloatFromIntString(t *testing.T) {
	var f flexFloat
	if err := json.Unmarshal([]byte(`"100"`), &f); err != nil {
		t.Fatal(err)
	}
	if f.Float64() != 100.0 {
		t.Errorf("got %f, want 100.0", f.Float64())
	}
}

func TestFlexFloatInvalid(t *testing.T) {
	var f flexFloat
	if err := json.Unmarshal([]byte(`"not-a-number"`), &f); err == nil {
		t.Error("expected error for non-numeric string")
	}
}
