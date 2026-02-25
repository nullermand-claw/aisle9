package fandango

import (
	"encoding/xml"
	"fmt"
	"strings"
)

// SitemapEntry represents a single theater from the Fandango sitemap.
type SitemapEntry struct {
	Code string // e.g. "AACFX" (uppercased)
	URL  string // full theater page URL
}

type sitemapURLSet struct {
	XMLName xml.Name     `xml:"urlset"`
	URLs    []sitemapURL `xml:"url"`
}

type sitemapURL struct {
	Loc string `xml:"loc"`
}

// ParseSitemap parses a Fandango sitemap XML and returns theater entries.
// It extracts the theater code from the URL slug (last hyphenated segment before /theater-page).
func ParseSitemap(data []byte) ([]SitemapEntry, error) {
	var urlset sitemapURLSet
	if err := xml.Unmarshal(data, &urlset); err != nil {
		return nil, fmt.Errorf("parsing sitemap XML: %w", err)
	}

	var entries []SitemapEntry
	for _, u := range urlset.URLs {
		if !strings.HasSuffix(u.Loc, "/theater-page") {
			continue
		}
		code, err := extractTheaterCode(u.Loc)
		if err != nil {
			continue
		}
		entries = append(entries, SitemapEntry{
			Code: code,
			URL:  u.Loc,
		})
	}
	return entries, nil
}

// extractTheaterCode extracts the uppercase theater code from a URL like:
// https://www.fandango.com/cinemark-century-mountain-view-16-aacfx/theater-page
// → "AACFX"
func extractTheaterCode(url string) (string, error) {
	// Strip /theater-page suffix
	slug := strings.TrimSuffix(url, "/theater-page")

	// Get the last path segment
	if idx := strings.LastIndex(slug, "/"); idx >= 0 {
		slug = slug[idx+1:]
	}

	// The code is the last hyphen-separated segment
	parts := strings.Split(slug, "-")
	if len(parts) < 2 {
		return "", fmt.Errorf("cannot extract code from slug %q", slug)
	}
	code := parts[len(parts)-1]
	if code == "" {
		return "", fmt.Errorf("empty code in slug %q", slug)
	}
	return strings.ToUpper(code), nil
}
