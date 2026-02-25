package fandango

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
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
		w.Header().Set("Content-Type", "application/json")
		w.Write(fixture)
	}))
	defer srv.Close()

	client := NewClient(srv.URL, 5*time.Second, 0, 0, nil)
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
		// HEAD check: return matching ETag so client skips the GET.
		if r.Method == http.MethodHead {
			w.Header().Set("ETag", `"etag-v1"`)
			return
		}
		t.Error("expected HEAD to short-circuit, but got GET")
	}))
	defer srv.Close()

	client := NewClient(srv.URL, 5*time.Second, 0, 0, nil)
	resp, etag, err := client.FetchSeatMap(context.Background(), "abc123hash", `"etag-v1"`)
	if err != nil {
		t.Fatal(err)
	}
	if resp != nil {
		t.Error("expected nil response on ETag match")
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

	client := NewClient(srv.URL, 5*time.Second, 0, 0, nil)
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

	client := NewClient(srv.URL, 5*time.Second, 0, 0, nil)
	_, _, err := client.FetchSeatMap(ctx, "abc123hash", "")
	if err == nil {
		t.Error("expected error for cancelled context")
	}
}

func TestFetchSeatMapCloudflareBlock(t *testing.T) {
	for _, code := range []int{429, 403, 503} {
		t.Run(fmt.Sprintf("status_%d", code), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Cf-Ray", "test-ray-IAD")
				w.WriteHeader(code)
			}))
			defer srv.Close()

			client := NewClient(srv.URL, 5*time.Second, 0, 0, nil)
			_, _, err := client.FetchSeatMap(context.Background(), "abc123hash", "")
			if err == nil {
				t.Errorf("expected error for %d response", code)
			}
			if !strings.Contains(err.Error(), "blocked") {
				t.Errorf("error %q should mention 'blocked'", err.Error())
			}
		})
	}
}

func TestFetchSeatMapCloudflareChallenge(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Header().Set("Cf-Ray", "test-ray-IAD")
		w.Write([]byte("<html>challenge</html>"))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, 5*time.Second, 0, 0, nil)
	_, _, err := client.FetchSeatMap(context.Background(), "abc123hash", "")
	if err == nil {
		t.Error("expected error for non-JSON 200 response")
	}
	if !strings.Contains(err.Error(), "non-JSON") {
		t.Errorf("error %q should mention 'non-JSON'", err.Error())
	}
}

func TestRandSleepNoDelay(t *testing.T) {
	client := NewClient("http://example.com", 5*time.Second, 0, 0, nil)
	start := time.Now()
	client.RandSleep(context.Background())
	if elapsed := time.Since(start); elapsed > 50*time.Millisecond {
		t.Errorf("RandSleep with zero delays took %v", elapsed)
	}
}

func TestRandSleepContextCancel(t *testing.T) {
	client := NewClient("http://example.com", 5*time.Second, 5000, 10000, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	client.RandSleep(ctx)
	if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
		t.Errorf("RandSleep with cancelled context took %v", elapsed)
	}
}
