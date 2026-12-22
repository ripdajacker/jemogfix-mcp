package httpclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jesenko/jemogfix-mcp/internal/config"
	"github.com/jesenko/jemogfix-mcp/internal/ratelimit"
)

const maxBodyBytes = 16 << 20

// Client is a polite HTTP client for jemogfix.dk with rate limiting,
// retries with backoff, and a simple circuit breaker.
type Client struct {
	baseURL   string
	userAgent string
	http      *http.Client
	limiter   *ratelimit.Limiter
	retries   int
	now       func() time.Time

	mu                  sync.Mutex
	consecutiveFailures int
	openUntil           time.Time
}

// New creates a Client from config.
func New(cfg config.Config) *Client {
	return &Client{
		baseURL:   strings.TrimRight(cfg.BaseURL, "/"),
		userAgent: cfg.UserAgent,
		http: &http.Client{
			Timeout: cfg.Timeout,
		},
		limiter: ratelimit.New(cfg.RateLimit, cfg.Burst),
		retries: cfg.Retries,
		now:     time.Now,
	}
}

// BaseURL returns the configured base URL without trailing slash.
func (c *Client) BaseURL() string { return c.baseURL }

// GetJSON performs a GET request and decodes the JSON response into out.
func (c *Client) GetJSON(ctx context.Context, path string, query url.Values, out any) error {
	u := c.baseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	body, err := c.do(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("decode JSON from %s: %w", path, err)
	}
	return nil
}

// PostJSON performs a POST request with a JSON body and decodes the response.
func (c *Client) PostJSON(ctx context.Context, path string, payload any, out any) error {
	var buf bytes.Buffer
	if payload != nil {
		if err := json.NewEncoder(&buf).Encode(payload); err != nil {
			return fmt.Errorf("encode request for %s: %w", path, err)
		}
	}
	body, err := c.do(ctx, http.MethodPost, c.baseURL+path, buf.Bytes())
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("decode JSON from %s: %w", path, err)
	}
	return nil
}

// GetHTML performs a GET request and returns the raw response body.
func (c *Client) GetHTML(ctx context.Context, path string) ([]byte, error) {
	return c.do(ctx, http.MethodGet, c.baseURL+path, nil)
}

func (c *Client) do(ctx context.Context, method, fullURL string, reqBody []byte) ([]byte, error) {
	var lastErr error
	attempts := c.retries + 1
	for attempt := 0; attempt < attempts; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(1<<uint(attempt-1)) * time.Second
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff):
			}
		}
		if err := c.checkCircuit(); err != nil {
			return nil, err
		}
		if err := c.limiter.Wait(ctx); err != nil {
			return nil, err
		}

		var reader io.Reader
		if reqBody != nil {
			reader = bytes.NewReader(reqBody)
		}
		req, err := http.NewRequestWithContext(ctx, method, fullURL, reader)
		if err != nil {
			return nil, err
		}
		c.setHeaders(req, method, reqBody != nil)

		resp, err := c.http.Do(req)
		if err != nil {
			c.recordFailure()
			lastErr = fmt.Errorf("%s %s: %w", method, fullURL, err)
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
		resp.Body.Close()
		if readErr != nil {
			c.recordFailure()
			lastErr = fmt.Errorf("%s %s: read body: %w", method, fullURL, readErr)
			continue
		}

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			c.recordSuccess()
			return body, nil
		}

		err = &HTTPError{Method: method, URL: fullURL, StatusCode: resp.StatusCode, Body: strings.TrimSpace(string(body))}
		if isRetryableStatus(resp.StatusCode) {
			c.recordFailure()
			lastErr = err
			if retryAfter := resp.Header.Get("Retry-After"); retryAfter != "" {
				if secs, parseErr := strconv.Atoi(retryAfter); parseErr == nil && secs > 0 && secs <= 10 {
					select {
					case <-ctx.Done():
						return nil, ctx.Err()
					case <-time.After(time.Duration(secs) * time.Second):
					}
				}
			}
			continue
		}
		// Non-retryable HTTP error (e.g. 400/404).
		c.recordSuccess()
		return nil, err
	}
	if lastErr == nil {
		lastErr = errors.New("request failed")
	}
	return nil, lastErr
}

func (c *Client) setHeaders(req *http.Request, method string, hasBody bool) {
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json, text/html, */*;q=0.8")
	req.Header.Set("Accept-Language", "da-DK,da;q=0.9,en;q=0.8")
	req.Header.Set("Referer", c.baseURL+"/")
	if hasBody {
		req.Header.Set("Content-Type", "application/json")
	}
	if method == http.MethodPost {
		req.Header.Set("Origin", c.baseURL)
	}
}

func (c *Client) checkCircuit() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.openUntil.IsZero() && c.now().Before(c.openUntil) {
		return fmt.Errorf("upstream circuit open until %s after repeated failures", c.openUntil.Format(time.RFC3339))
	}
	return nil
}

func (c *Client) recordFailure() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.consecutiveFailures++
	if c.consecutiveFailures >= 5 {
		c.openUntil = c.now().Add(60 * time.Second)
		c.consecutiveFailures = 0
	}
}

func (c *Client) recordSuccess() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.consecutiveFailures = 0
	c.openUntil = time.Time{}
}

func isRetryableStatus(code int) bool {
	switch code {
	case http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

// HTTPError describes a non-2xx response from the upstream site.
type HTTPError struct {
	Method     string
	URL        string
	StatusCode int
	Body       string
}

func (e *HTTPError) Error() string {
	body := e.Body
	if len(body) > 200 {
		body = body[:200] + "..."
	}
	if body == "" {
		return fmt.Sprintf("%s %s returned HTTP %d", e.Method, e.URL, e.StatusCode)
	}
	return fmt.Sprintf("%s %s returned HTTP %d: %s", e.Method, e.URL, e.StatusCode, body)
}
