package fandango

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFetchSeatMap200(t *testing.T) {
	fixture, err := os.ReadFile(filepath.Join("testdata", "seatmap_response.json"))
	if err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/napi/seatMap/abc123hash" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if got := r.Header.Get("Accept"); got != "application/json" {
			t.Errorf("Accept header = %q, want application/json", got)
		}
		if got := r.Header.Get("Referer"); got == "" {
			t.Error("Referer header not set")
		}
		w.Header().Set("ETag", `"etag-v1"`)
		w.Write(fixture)
	}))
	defer srv.Close()

	client := NewClient(srv.URL, 5*time.Second, 0, 0)
	resp, etag, err := client.FetchSeatMap(context.Background(), "abc123hash", "")
	if err != nil {
		t.Fatal(err)
	}
	if resp == nil {
		t.Fatal("expected non-nil response")
	}
	if etag != `"etag-v1"` {
		t.Errorf("etag = %q, want %q", etag, `"etag-v1"`)
	}
	if resp.AvailableCount() != 6 {
		t.Errorf("AvailableCount() = %d, want 6", resp.AvailableCount())
	}
}

func TestFetchSeatMap304(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == `"etag-v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		t.Error("expected If-None-Match header")
	}))
	defer srv.Close()

	client := NewClient(srv.URL, 5*time.Second, 0, 0)
	resp, etag, err := client.FetchSeatMap(context.Background(), "abc123hash", `"etag-v1"`)
	if err != nil {
		t.Fatal(err)
	}
	if resp != nil {
		t.Error("expected nil response on 304")
	}
	if etag != `"etag-v1"` {
		t.Errorf("etag = %q, want %q", etag, `"etag-v1"`)
	}
}

func TestFetchSeatMapServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	client := NewClient(srv.URL, 5*time.Second, 0, 0)
	_, _, err := client.FetchSeatMap(context.Background(), "abc123hash", "")
	if err == nil {
		t.Error("expected error for 500 response")
	}
}

func TestFetchSeatMapContextCancel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately

	client := NewClient(srv.URL, 5*time.Second, 0, 0)
	_, _, err := client.FetchSeatMap(ctx, "abc123hash", "")
	if err == nil {
		t.Error("expected error for cancelled context")
	}
}

func TestRandSleepNoDelay(t *testing.T) {
	client := NewClient("http://example.com", 5*time.Second, 0, 0)
	start := time.Now()
	client.RandSleep(context.Background())
	if elapsed := time.Since(start); elapsed > 50*time.Millisecond {
		t.Errorf("RandSleep with zero delays took %v", elapsed)
	}
}

func TestRandSleepContextCancel(t *testing.T) {
	client := NewClient("http://example.com", 5*time.Second, 5*time.Second, 10*time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	client.RandSleep(ctx)
	if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
		t.Errorf("RandSleep with cancelled context took %v", elapsed)
	}
}
