package fandango

import (
	"strings"
	"testing"
)

func TestParseTicketingDate(t *testing.T) {
	tests := []struct {
		name  string
		raw   string
		state string
		want  string
	}{
		// Eastern Standard Time (UTC-5)
		{
			name:  "Eastern/standard/NY",
			raw:   "2026-02-28+14:00",
			state: "NY",
			want:  "2026-02-28T19:00:00Z",
		},
		// Eastern Daylight Time (UTC-4)
		{
			name:  "Eastern/DST/NY",
			raw:   "2026-07-04+14:00",
			state: "NY",
			want:  "2026-07-04T18:00:00Z",
		},
		// Central Standard Time (UTC-6)
		{
			name:  "Central/standard/TX",
			raw:   "2026-01-15+19:00",
			state: "TX",
			want:  "2026-01-16T01:00:00Z",
		},
		// Central Daylight Time (UTC-5)
		{
			name:  "Central/DST/IL",
			raw:   "2026-06-15+20:00",
			state: "IL",
			want:  "2026-06-16T01:00:00Z",
		},
		// Mountain Standard Time (UTC-7)
		{
			name:  "Mountain/standard/CO",
			raw:   "2026-12-25+18:00",
			state: "CO",
			want:  "2026-12-26T01:00:00Z",
		},
		// Mountain Daylight Time (UTC-6)
		{
			name:  "Mountain/DST/CO",
			raw:   "2026-07-04+18:00",
			state: "CO",
			want:  "2026-07-05T00:00:00Z",
		},
		// Arizona: no DST, always MST (UTC-7)
		{
			name:  "Arizona/standard",
			raw:   "2026-01-15+19:00",
			state: "AZ",
			want:  "2026-01-16T02:00:00Z",
		},
		{
			name:  "Arizona/summer/no_DST",
			raw:   "2026-07-04+19:00",
			state: "AZ",
			want:  "2026-07-05T02:00:00Z",
		},
		// Pacific Standard Time (UTC-8)
		{
			name:  "Pacific/standard/CA",
			raw:   "2026-02-28+14:00",
			state: "CA",
			want:  "2026-02-28T22:00:00Z",
		},
		// Pacific Daylight Time (UTC-7)
		{
			name:  "Pacific/DST/CA",
			raw:   "2026-07-04+14:00",
			state: "CA",
			want:  "2026-07-04T21:00:00Z",
		},
		// Alaska Standard Time (UTC-9)
		{
			name:  "Alaska/standard/AK",
			raw:   "2026-01-15+20:00",
			state: "AK",
			want:  "2026-01-16T05:00:00Z",
		},
		// Alaska Daylight Time (UTC-8)
		{
			name:  "Alaska/DST/AK",
			raw:   "2026-07-04+20:00",
			state: "AK",
			want:  "2026-07-05T04:00:00Z",
		},
		// Hawaii: no DST, always HST (UTC-10)
		{
			name:  "Hawaii/standard/HI",
			raw:   "2026-01-15+19:00",
			state: "HI",
			want:  "2026-01-16T05:00:00Z",
		},
		{
			name:  "Hawaii/summer/no_DST",
			raw:   "2026-07-04+19:00",
			state: "HI",
			want:  "2026-07-05T05:00:00Z",
		},
		// Indiana (Eastern, observes DST)
		{
			name:  "Indiana/standard",
			raw:   "2026-02-28+14:00",
			state: "IN",
			want:  "2026-02-28T19:00:00Z",
		},
		// Puerto Rico (AST, UTC-4, no DST)
		{
			name:  "PuertoRico/PR",
			raw:   "2026-02-28+14:00",
			state: "PR",
			want:  "2026-02-28T18:00:00Z",
		},
		// Unknown state falls back to Eastern
		{
			name:  "unknown_state_fallback",
			raw:   "2026-02-28+14:00",
			state: "XX",
			want:  "2026-02-28T19:00:00Z",
		},
		// Lowercase state code
		{
			name:  "lowercase_state",
			raw:   "2026-02-28+14:00",
			state: "ny",
			want:  "2026-02-28T19:00:00Z",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseTicketingDate(tt.raw, tt.state)
			if err != nil {
				t.Fatalf("ParseTicketingDate(%q, %q) error: %v", tt.raw, tt.state, err)
			}
			if got != tt.want {
				t.Errorf("ParseTicketingDate(%q, %q) = %q, want %q", tt.raw, tt.state, got, tt.want)
			}
		})
	}
}

func TestParseTicketingDateErrors(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		state   string
		wantErr string
	}{
		{
			name:    "no_plus_separator",
			raw:     "2026-02-28T14:00",
			state:   "NY",
			wantErr: "invalid ticketing date format",
		},
		{
			name:    "empty_string",
			raw:     "",
			state:   "NY",
			wantErr: "invalid ticketing date format",
		},
		{
			name:    "bad_time",
			raw:     "2026-02-28+25:99",
			state:   "NY",
			wantErr: "parsing ticketing date",
		},
		{
			name:    "bad_date",
			raw:     "not-a-date+14:00",
			state:   "NY",
			wantErr: "parsing ticketing date",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseTicketingDate(tt.raw, tt.state)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error = %q, want to contain %q", err.Error(), tt.wantErr)
			}
		})
	}
}

func TestStateTimezoneCompleteness(t *testing.T) {
	// All 50 states + DC
	states := []string{
		"AL", "AK", "AZ", "AR", "CA", "CO", "CT", "DC", "DE", "FL",
		"GA", "HI", "ID", "IL", "IN", "IA", "KS", "KY", "LA", "ME",
		"MD", "MA", "MI", "MN", "MS", "MO", "MT", "NE", "NV", "NH",
		"NJ", "NM", "NY", "NC", "ND", "OH", "OK", "OR", "PA", "RI",
		"SC", "SD", "TN", "TX", "UT", "VT", "VA", "WA", "WV", "WI",
		"WY",
	}
	for _, s := range states {
		if _, ok := stateTimezone[s]; !ok {
			t.Errorf("state %q missing from stateTimezone map", s)
		}
	}
}
