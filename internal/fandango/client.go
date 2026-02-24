package fandango

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"math/rand"
	"net/http"
	"strings"
	"time"
)

// Client fetches seatmap data from Fandango with ETag support.
type Client struct {
	BaseURL    string
	HTTPClient *http.Client
	DelayMin   time.Duration
	DelayMax   time.Duration
	Logger     *slog.Logger
}

// NewClient creates a Client with the given settings.
func NewClient(baseURL string, timeout, delayMin, delayMax time.Duration, logger *slog.Logger) *Client {
	if logger == nil {
		logger = slog.Default()
	}
	return &Client{
		BaseURL: baseURL,
		HTTPClient: &http.Client{
			Timeout: timeout,
		},
		DelayMin: delayMin,
		DelayMax: delayMax,
		Logger:   logger,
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

	c.Logger.LogAttrs(ctx, slog.LevelDebug, "http_request",
		slog.String("hash_code", hashCode),
		slog.String("method", http.MethodGet),
		slog.String("url", url),
		slog.Bool("has_etag", etag != ""),
	)

	start := time.Now()
	resp, err := c.HTTPClient.Do(req)
	elapsed := time.Since(start)

	if err != nil {
		c.Logger.LogAttrs(ctx, slog.LevelError, "http_error",
			slog.String("hash_code", hashCode),
			slog.String("url", url),
			slog.Duration("elapsed", elapsed),
			slog.String("error", err.Error()),
		)
		return nil, "", fmt.Errorf("fetching seatmap: %w", err)
	}
	defer resp.Body.Close()

	cfRay := resp.Header.Get("Cf-Ray")

	if resp.StatusCode == http.StatusNotModified {
		c.Logger.LogAttrs(ctx, slog.LevelDebug, "http_response",
			slog.String("hash_code", hashCode),
			slog.Int("status", resp.StatusCode),
			slog.Duration("elapsed", elapsed),
			slog.String("cf_ray", cfRay),
		)
		return nil, etag, nil
	}

	// Cloudflare block detection: 429, 403, 503
	if resp.StatusCode == http.StatusTooManyRequests ||
		resp.StatusCode == http.StatusForbidden ||
		resp.StatusCode == http.StatusServiceUnavailable {
		c.Logger.LogAttrs(ctx, slog.LevelError, "cloudflare_block",
			slog.String("hash_code", hashCode),
			slog.Int("status", resp.StatusCode),
			slog.String("cf_ray", cfRay),
			slog.String("retry_after", resp.Header.Get("Retry-After")),
			slog.Duration("elapsed", elapsed),
		)
		return nil, "", fmt.Errorf("seatmap %s: blocked status %d", hashCode, resp.StatusCode)
	}

	if resp.StatusCode != http.StatusOK {
		c.Logger.LogAttrs(ctx, slog.LevelError, "http_response",
			slog.String("hash_code", hashCode),
			slog.Int("status", resp.StatusCode),
			slog.String("cf_ray", cfRay),
			slog.Duration("elapsed", elapsed),
		)
		return nil, "", fmt.Errorf("seatmap %s: unexpected status %d", hashCode, resp.StatusCode)
	}

	contentType := resp.Header.Get("Content-Type")
	c.Logger.LogAttrs(ctx, slog.LevelDebug, "http_response",
		slog.String("hash_code", hashCode),
		slog.Int("status", resp.StatusCode),
		slog.Duration("elapsed", elapsed),
		slog.String("cf_ray", cfRay),
		slog.String("content_type", contentType),
	)

	// Cloudflare challenge detection: 200 but non-JSON content
	if contentType != "" && !strings.Contains(contentType, "json") {
		body, _ := io.ReadAll(resp.Body)
		c.Logger.LogAttrs(ctx, slog.LevelError, "cloudflare_challenge",
			slog.String("hash_code", hashCode),
			slog.String("content_type", contentType),
			slog.Int("body_size", len(body)),
			slog.String("cf_ray", cfRay),
		)
		return nil, "", fmt.Errorf("seatmap %s: non-JSON response (content-type: %s)", hashCode, contentType)
	}

	bodyStart := time.Now()
	body, err := io.ReadAll(resp.Body)
	bodyElapsed := time.Since(bodyStart)
	if err != nil {
		return nil, "", fmt.Errorf("reading seatmap body: %w", err)
	}

	c.Logger.LogAttrs(ctx, slog.LevelDebug, "http_body",
		slog.String("hash_code", hashCode),
		slog.Int("body_bytes", len(body)),
		slog.Duration("elapsed", bodyElapsed),
	)

	seatmap, err := ParseSeatMapResponse(body)
	if err != nil {
		c.Logger.LogAttrs(ctx, slog.LevelError, "parse_error",
			slog.String("hash_code", hashCode),
			slog.Int("body_bytes", len(body)),
			slog.String("error", err.Error()),
		)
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
	c.Logger.LogAttrs(ctx, slog.LevelDebug, "rate_delay",
		slog.Duration("sleep", d),
	)
	select {
	case <-time.After(d):
	case <-ctx.Done():
	}
}
