package fandango

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"math/rand"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

// Client fetches seatmap data from Fandango with ETag support.
type Client struct {
	BaseURL      string
	HTTPClient   *http.Client
	Logger       *slog.Logger
	delayMinMs   atomic.Int32
	delayMaxMs   atomic.Int32
	BytesFetched atomic.Int64
}

// NewClient creates a Client with the given settings.
// Delay parameters are in milliseconds.
func NewClient(baseURL string, timeout time.Duration, delayMinMs, delayMaxMs int, logger *slog.Logger) *Client {
	if logger == nil {
		logger = slog.Default()
	}
	c := &Client{
		BaseURL: baseURL,
		HTTPClient: &http.Client{
			Timeout: timeout,
		},
		Logger: logger,
	}
	c.delayMinMs.Store(int32(delayMinMs))
	c.delayMaxMs.Store(int32(delayMaxMs))
	return c
}

// SetDelays updates the random sleep bounds (milliseconds) atomically.
func (c *Client) SetDelays(min, max int) {
	c.delayMinMs.Store(int32(min))
	c.delayMaxMs.Store(int32(max))
}

// Delays returns the current random sleep bounds (milliseconds).
func (c *Client) Delays() (min, max int) {
	return int(c.delayMinMs.Load()), int(c.delayMaxMs.Load())
}

// FetchSeatMap fetches the seatmap for a showtime hash code.
// If etag is non-empty, a HEAD request checks whether the ETag changed first.
// Returns (nil, etag, nil) if the content is unchanged.
// Returns (response, newEtag, nil) on 200 OK with new content.
func (c *Client) FetchSeatMap(ctx context.Context, hashCode, etag string) (*SeatMapResponse, string, error) {
	url := c.BaseURL + "/napi/seatMap/" + hashCode

	// HEAD check: skip the full GET if ETag hasn't changed.
	if etag != "" {
		headETag, err := c.headETag(ctx, url)
		if err != nil {
			c.Logger.LogAttrs(ctx, slog.LevelDebug, "head_check_failed",
				slog.String("hash_code", hashCode),
				slog.String("error", err.Error()),
			)
			// Fall through to full GET on HEAD failure.
		} else if headETag == etag {
			c.Logger.LogAttrs(ctx, slog.LevelDebug, "head_etag_match",
				slog.String("hash_code", hashCode),
				slog.String("etag", etag),
			)
			return nil, etag, nil
		} else {
			c.Logger.LogAttrs(ctx, slog.LevelDebug, "head_etag_changed",
				slog.String("hash_code", hashCode),
				slog.String("old_etag", etag),
				slog.String("new_etag", headETag),
			)
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, "", fmt.Errorf("creating request: %w", err)
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("Referer", c.BaseURL+"/")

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
	c.BytesFetched.Add(int64(len(body)))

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

// headETag sends a HEAD request and returns the ETag header value.
func (c *Client) headETag(ctx context.Context, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, url, nil)
	if err != nil {
		return "", fmt.Errorf("creating HEAD request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Referer", c.BaseURL+"/")

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("HEAD request: %w", err)
	}
	resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HEAD status %d", resp.StatusCode)
	}
	return resp.Header.Get("ETag"), nil
}

// FetchPage fetches a raw page by URL and returns the response body.
// It uses the same Cloudflare detection logic as FetchSeatMap.
func (c *Client) FetchPage(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}

	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Referer", c.BaseURL+"/")

	c.Logger.LogAttrs(ctx, slog.LevelDebug, "http_request",
		slog.String("method", http.MethodGet),
		slog.String("url", url),
	)

	start := time.Now()
	resp, err := c.HTTPClient.Do(req)
	elapsed := time.Since(start)

	if err != nil {
		c.Logger.LogAttrs(ctx, slog.LevelError, "http_error",
			slog.String("url", url),
			slog.Duration("elapsed", elapsed),
			slog.String("error", err.Error()),
		)
		return nil, fmt.Errorf("fetching page: %w", err)
	}
	defer resp.Body.Close()

	cfRay := resp.Header.Get("Cf-Ray")

	if resp.StatusCode == http.StatusTooManyRequests ||
		resp.StatusCode == http.StatusForbidden ||
		resp.StatusCode == http.StatusServiceUnavailable {
		c.Logger.LogAttrs(ctx, slog.LevelError, "cloudflare_block",
			slog.String("url", url),
			slog.Int("status", resp.StatusCode),
			slog.String("cf_ray", cfRay),
			slog.Duration("elapsed", elapsed),
		)
		return nil, fmt.Errorf("page %s: blocked status %d", url, resp.StatusCode)
	}

	if resp.StatusCode != http.StatusOK {
		c.Logger.LogAttrs(ctx, slog.LevelError, "http_response",
			slog.String("url", url),
			slog.Int("status", resp.StatusCode),
			slog.String("cf_ray", cfRay),
			slog.Duration("elapsed", elapsed),
		)
		return nil, fmt.Errorf("page %s: unexpected status %d", url, resp.StatusCode)
	}

	c.Logger.LogAttrs(ctx, slog.LevelDebug, "http_response",
		slog.String("url", url),
		slog.Int("status", resp.StatusCode),
		slog.Duration("elapsed", elapsed),
		slog.String("cf_ray", cfRay),
	)

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading page body: %w", err)
	}
	c.BytesFetched.Add(int64(len(body)))

	c.Logger.LogAttrs(ctx, slog.LevelDebug, "http_body",
		slog.String("url", url),
		slog.Int("body_bytes", len(body)),
	)

	return body, nil
}

// RandSleep sleeps for a random duration between delayMin and delayMax,
// or returns early if the context is cancelled.
func (c *Client) RandSleep(ctx context.Context) {
	mn := int(c.delayMinMs.Load())
	mx := int(c.delayMaxMs.Load())
	if mn <= 0 {
		return
	}
	d := mn
	if mx > mn {
		d += rand.Intn(mx - mn)
	}
	sleep := time.Duration(d) * time.Millisecond
	c.Logger.LogAttrs(ctx, slog.LevelDebug, "rate_delay",
		slog.Duration("sleep", sleep),
	)
	select {
	case <-time.After(sleep):
	case <-ctx.Done():
	}
}
