package fandango

import (
	"context"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"time"
)

// Client fetches seatmap data from Fandango with ETag support.
type Client struct {
	BaseURL    string
	HTTPClient *http.Client
	DelayMin   time.Duration
	DelayMax   time.Duration
}

// NewClient creates a Client with the given settings.
func NewClient(baseURL string, timeout, delayMin, delayMax time.Duration) *Client {
	return &Client{
		BaseURL: baseURL,
		HTTPClient: &http.Client{
			Timeout: timeout,
		},
		DelayMin: delayMin,
		DelayMax: delayMax,
	}
}

// FetchSeatMap fetches the seatmap for a showtime hash code.
// If etag is non-empty, sends If-None-Match header.
// Returns (nil, etag, nil) on 304 Not Modified.
// Returns (response, newEtag, nil) on 200 OK.
func (c *Client) FetchSeatMap(ctx context.Context, hashCode, etag string) (*SeatMapResponse, string, error) {
	url := c.BaseURL + "/napi/seatMap/" + hashCode

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, "", fmt.Errorf("creating request: %w", err)
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("Referer", c.BaseURL+"/")

	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("fetching seatmap: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotModified {
		return nil, etag, nil
	}

	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("seatmap %s: unexpected status %d", hashCode, resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", fmt.Errorf("reading seatmap body: %w", err)
	}

	seatmap, err := ParseSeatMapResponse(body)
	if err != nil {
		return nil, "", fmt.Errorf("parsing seatmap %s: %w", hashCode, err)
	}

	newETag := resp.Header.Get("ETag")
	return seatmap, newETag, nil
}

// RandSleep sleeps for a random duration between DelayMin and DelayMax.
// Returns early if the context is cancelled.
func (c *Client) RandSleep(ctx context.Context) {
	if c.DelayMin <= 0 && c.DelayMax <= 0 {
		return
	}
	d := c.DelayMin
	if diff := c.DelayMax - c.DelayMin; diff > 0 {
		d += time.Duration(rand.Int63n(int64(diff)))
	}
	select {
	case <-time.After(d):
	case <-ctx.Done():
	}
}
