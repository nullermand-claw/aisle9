package fandango

import (
	"fmt"
	"strings"
	"time"
	_ "time/tzdata"
)

// stateTimezone maps US state/territory codes to IANA timezone names.
// States spanning multiple zones use the most populous timezone.
var stateTimezone = map[string]string{
	// Eastern
	"CT": "America/New_York",
	"DC": "America/New_York",
	"DE": "America/New_York",
	"FL": "America/New_York", // majority Eastern
	"GA": "America/New_York",
	"IN": "America/Indiana/Indianapolis",
	"KY": "America/New_York", // majority Eastern
	"MA": "America/New_York",
	"MD": "America/New_York",
	"ME": "America/New_York",
	"MI": "America/New_York", // majority Eastern
	"NC": "America/New_York",
	"NH": "America/New_York",
	"NJ": "America/New_York",
	"NY": "America/New_York",
	"OH": "America/New_York",
	"PA": "America/New_York",
	"RI": "America/New_York",
	"SC": "America/New_York",
	"VA": "America/New_York",
	"VT": "America/New_York",
	"WV": "America/New_York",

	// Central
	"AL": "America/Chicago",
	"AR": "America/Chicago",
	"IA": "America/Chicago",
	"IL": "America/Chicago",
	"KS": "America/Chicago", // majority Central
	"LA": "America/Chicago",
	"MN": "America/Chicago",
	"MO": "America/Chicago",
	"MS": "America/Chicago",
	"ND": "America/Chicago", // majority Central
	"NE": "America/Chicago", // majority Central
	"OK": "America/Chicago",
	"SD": "America/Chicago", // majority Central
	"TN": "America/Chicago", // majority Central
	"TX": "America/Chicago", // majority Central
	"WI": "America/Chicago",

	// Mountain
	"AZ": "America/Phoenix", // no DST
	"CO": "America/Denver",
	"ID": "America/Boise",
	"MT": "America/Denver",
	"NM": "America/Denver",
	"UT": "America/Denver",
	"WY": "America/Denver",

	// Pacific
	"CA": "America/Los_Angeles",
	"NV": "America/Los_Angeles",
	"OR": "America/Los_Angeles", // majority Pacific
	"WA": "America/Los_Angeles",

	// Alaska
	"AK": "America/Anchorage",

	// Hawaii
	"HI": "Pacific/Honolulu", // no DST

	// Territories
	"AS": "Pacific/Pago_Pago",
	"GU": "Pacific/Guam",
	"MP": "Pacific/Guam",
	"PR": "America/Puerto_Rico",
	"VI": "America/Virgin",
}

// ParseTicketingDate converts a Fandango ticketing date string and state code
// to a UTC time string. Fandango uses the format "2026-02-28+14:00" where the
// '+' is a separator (not a timezone offset) and the time is in theater-local time.
//
// Returns the UTC time formatted as "2026-02-28T19:00:00Z".
func ParseTicketingDate(raw, state string) (string, error) {
	// Parse the raw date: "2026-02-28+14:00" -> date="2026-02-28", time="14:00"
	// The '+' separates date from time
	parts := strings.SplitN(raw, "+", 2)
	if len(parts) != 2 {
		return "", fmt.Errorf("invalid ticketing date format %q: expected date+time", raw)
	}
	datePart := parts[0]
	timePart := parts[1]

	// Build a parseable datetime string
	localStr := datePart + "T" + timePart

	// Look up the timezone for this state
	tzName, ok := stateTimezone[strings.ToUpper(state)]
	if !ok {
		// Fall back to America/New_York for unknown states
		tzName = "America/New_York"
	}

	loc, err := time.LoadLocation(tzName)
	if err != nil {
		return "", fmt.Errorf("loading timezone %q for state %q: %w", tzName, state, err)
	}

	// Parse the time in the theater's local timezone
	t, err := time.ParseInLocation("2006-01-02T15:04", localStr, loc)
	if err != nil {
		return "", fmt.Errorf("parsing ticketing date %q: %w", raw, err)
	}

	return t.UTC().Format(time.RFC3339), nil
}
