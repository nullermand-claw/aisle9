package fandango

import (
	"encoding/json"
	"fmt"
	"strconv"
)

// flexString accepts both JSON strings and numbers, always returning a string.
type flexString string

func (f *flexString) UnmarshalJSON(data []byte) error {
	// Try string first
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		*f = flexString(s)
		return nil
	}
	// Try number
	var n json.Number
	if err := json.Unmarshal(data, &n); err == nil {
		*f = flexString(n.String())
		return nil
	}
	return fmt.Errorf("flexString: cannot unmarshal %s", string(data))
}

func (f flexString) String() string { return string(f) }

// flexFloat accepts both JSON numbers and numeric strings, always returning a float64.
type flexFloat float64

func (f *flexFloat) UnmarshalJSON(data []byte) error {
	// Try number first
	var n float64
	if err := json.Unmarshal(data, &n); err == nil {
		*f = flexFloat(n)
		return nil
	}
	// Try string containing a number
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return fmt.Errorf("flexFloat: cannot parse %q as float: %w", s, err)
		}
		*f = flexFloat(v)
		return nil
	}
	return fmt.Errorf("flexFloat: cannot unmarshal %s", string(data))
}

func (f flexFloat) Float64() float64 { return float64(f) }
