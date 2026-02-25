package fandango

import (
	"encoding/json"
	"fmt"
	"strings"
)

// TheaterPageData holds data extracted from a Fandango theater page's JSON-LD.
type TheaterPageData struct {
	Name      string
	Address   string
	City      string
	State     string
	ZipCode   string
	Latitude  float64
	Longitude float64
}

// jsonLDTheater maps the JSON-LD structure embedded in theater pages.
type jsonLDTheater struct {
	Type    string        `json:"@type"`
	Name    string        `json:"name"`
	Address jsonLDAddress `json:"address"`
	Geo     jsonLDGeo     `json:"geo"`
}

type jsonLDAddress struct {
	StreetAddress   string `json:"streetAddress"`
	AddressLocality string `json:"addressLocality"`
	AddressRegion   string `json:"addressRegion"`
	PostalCode      string `json:"postalCode"`
}

type jsonLDGeo struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

// ParseTheaterPage extracts theater data from HTML containing JSON-LD.
func ParseTheaterPage(html []byte) (*TheaterPageData, error) {
	s := string(html)

	const startTag = `<script type="application/ld+json">`
	const endTag = `</script>`

	idx := strings.Index(s, startTag)
	if idx < 0 {
		return nil, fmt.Errorf("no JSON-LD script tag found")
	}
	s = s[idx+len(startTag):]

	end := strings.Index(s, endTag)
	if end < 0 {
		return nil, fmt.Errorf("unclosed JSON-LD script tag")
	}
	jsonData := strings.TrimSpace(s[:end])

	var theater jsonLDTheater
	if err := json.Unmarshal([]byte(jsonData), &theater); err != nil {
		return nil, fmt.Errorf("parsing JSON-LD: %w", err)
	}

	if theater.Type != "MovieTheater" {
		return nil, fmt.Errorf("unexpected @type %q, want MovieTheater", theater.Type)
	}

	return &TheaterPageData{
		Name:      theater.Name,
		Address:   theater.Address.StreetAddress,
		City:      theater.Address.AddressLocality,
		State:     theater.Address.AddressRegion,
		ZipCode:   theater.Address.PostalCode,
		Latitude:  theater.Geo.Latitude,
		Longitude: theater.Geo.Longitude,
	}, nil
}
