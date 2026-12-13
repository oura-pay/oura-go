package oura

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const (
	defaultBaseURL = "https://api.ourapayment.com"
	version        = "0.1.0"
)

// Client is a server-side OuraPayment client. It holds your secret key: never embed it
// in a browser-facing program.
type Client struct {
	apiKey     string
	baseURL    string
	maxRetries int
	httpClient *http.Client

	Payments *Payments
	Refunds  *Refunds
}

// Option configures a Client.
type Option func(*Client)

// WithBaseURL overrides the API base URL (e.g. http://localhost:8080 in dev).
func WithBaseURL(u string) Option { return func(c *Client) { c.baseURL = u } }

// WithHTTPClient supplies a custom *http.Client (timeouts, proxies). TLS
// verification must remain enabled.
func WithHTTPClient(h *http.Client) Option { return func(c *Client) { c.httpClient = h } }

// WithMaxRetries sets retries for network errors, 429 and 5xx on reads and keyed calls (default 2).
func WithMaxRetries(n int) Option { return func(c *Client) { c.maxRetries = n } }

// NewClient builds a Client. It returns an *Error if the key or base URL is invalid.
func NewClient(apiKey string, opts ...Option) (*Client, error) {
	if apiKey == "" {
		return nil, &Error{Code: "VALIDATION_ERROR", Message: "An API key (sk_test_... or sk_live_...) is required", Status: 0}
	}
	c := &Client{
		apiKey:     apiKey,
		baseURL:    defaultBaseURL,
		maxRetries: 2,
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
	for _, opt := range opts {
		opt(c)
	}
	c.baseURL = trimTrailingSlash(c.baseURL)
	if !isAllowedBaseURL(c.baseURL) {
		return nil, &Error{Code: "VALIDATION_ERROR", Message: "baseURL must use https (localhost may use http)", Status: 0}
	}
	c.Payments = &Payments{client: c}
	c.Refunds = &Refunds{client: c}
	return c, nil
}

func (c *Client) request(method, path, query string, body any, idempotencyKey string) (map[string]any, error) {
	endpoint := c.baseURL + path
	if query != "" {
		endpoint += "?" + query
	}

	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			return nil, &Error{Code: "VALIDATION_ERROR", Message: err.Error(), Status: 0}
		}
	}

	// Retrying is safe only when the server can tell a retry from a new request.
	retryable := method == "GET" || idempotencyKey != ""
	var lastErr error
	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		req, err := http.NewRequest(method, endpoint, bytes.NewReader(payload))
		if err != nil {
			return nil, &Error{Code: "VALIDATION_ERROR", Message: err.Error(), Status: 0}
		}
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "ourapayment-go/"+version)
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if idempotencyKey != "" {
			req.Header.Set("Idempotency-Key", idempotencyKey)
		}

		resp, err := c.httpClient.Do(req)
		if err != nil {
			lastErr = &Error{Code: "CONNECTION_ERROR", Message: err.Error(), Status: 0}
			if retryable && attempt < c.maxRetries {
				time.Sleep(backoff(attempt))
				continue
			}
			return nil, lastErr
		}

		respBody, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			if len(respBody) == 0 {
				return map[string]any{}, nil
			}
			var out map[string]any
			if err := json.Unmarshal(respBody, &out); err != nil {
				return nil, &Error{Code: "INTERNAL", Message: "Failed to parse response", Status: resp.StatusCode}
			}
			return out, nil
		}

		apiErr := toError(resp.StatusCode, respBody, resp.Header.Get("X-Request-Id"))
		if retryable && (resp.StatusCode == 429 || resp.StatusCode >= 500) && attempt < c.maxRetries {
			lastErr = apiErr
			time.Sleep(backoff(attempt))
			continue
		}
		return nil, apiErr
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, &Error{Code: "CONNECTION_ERROR", Message: "Request failed", Status: 0}
}

func toError(status int, body []byte, requestID string) *Error {
	var parsed struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
			Details any    `json:"details"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &parsed)
	code := parsed.Error.Code
	if code == "" {
		code = "INTERNAL"
	}
	message := parsed.Error.Message
	if message == "" {
		message = "HTTP " + strconv.Itoa(status)
	}
	return &Error{Code: code, Message: message, Status: status, Details: parsed.Error.Details, RequestID: requestID}
}

// backoffUnit is one second; tests shorten it.
var backoffUnit = time.Second

func backoff(attempt int) time.Duration {
	d := time.Duration(1<<uint(attempt)) * backoffUnit
	if d > 4*backoffUnit {
		d = 4 * backoffUnit
	}
	return d
}

func trimTrailingSlash(s string) string {
	for len(s) > 0 && s[len(s)-1] == '/' {
		s = s[:len(s)-1]
	}
	return s
}

func isAllowedBaseURL(base string) bool {
	u, err := url.Parse(base)
	if err != nil {
		return false
	}
	if u.Scheme == "https" {
		return true
	}
	return u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1")
}

// newIdempotencyKey returns a cryptographically random UUIDv4.
func newIdempotencyKey() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// crypto/rand failure is catastrophic; surface a non-colliding fallback.
		return fmt.Sprintf("idem-%d", time.Now().UnixNano())
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant 10
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
