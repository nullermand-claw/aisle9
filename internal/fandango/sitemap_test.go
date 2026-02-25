package fandango

import (
	"os"
	"testing"
)

func TestParseSitemap(t *testing.T) {
	data, err := os.ReadFile("testdata/sitemap_theaters.xml")
	if err != nil {
		t.Fatal(err)
	}

	entries, err := ParseSitemap(data)
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 3 {
		t.Fatalf("got %d entries, want 3", len(entries))
	}

	want := []struct {
		code string
		url  string
	}{
		{"AACFX", "https://www.fandango.com/cinemark-century-mountain-view-16-aacfx/theater-page"},
		{"AAHBJ", "https://www.fandango.com/the-grand-cinema-aahbj/theater-page"},
		{"AABCC", "https://www.fandango.com/amc-lincoln-square-13-aabcc/theater-page"},
	}

	for i, w := range want {
		if entries[i].Code != w.code {
			t.Errorf("entry %d code = %q, want %q", i, entries[i].Code, w.code)
		}
		if entries[i].URL != w.url {
			t.Errorf("entry %d url = %q, want %q", i, entries[i].URL, w.url)
		}
	}
}

func TestExtractTheaterCode(t *testing.T) {
	tests := []struct {
		url  string
		want string
		err  bool
	}{
		{"https://www.fandango.com/foo-bar-aacfx/theater-page", "AACFX", false},
		{"https://www.fandango.com/simple-abc/theater-page", "ABC", false},
		{"https://www.fandango.com/nocode/theater-page", "", true},
	}

	for _, tt := range tests {
		got, err := extractTheaterCode(tt.url)
		if (err != nil) != tt.err {
			t.Errorf("extractTheaterCode(%q) error = %v, wantErr %v", tt.url, err, tt.err)
			continue
		}
		if got != tt.want {
			t.Errorf("extractTheaterCode(%q) = %q, want %q", tt.url, got, tt.want)
		}
	}
}
