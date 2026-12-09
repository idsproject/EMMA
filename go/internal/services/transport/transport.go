// Package transport is the shared HTTP transport of the external service
// clients (the Faraday connection of ApiService): a request timeout, the
// request id of the incoming request forwarded as X-Request-Id, fixed
// headers, and retries of idempotent requests that fail in transit or with a
// 5xx status.
package transport

import (
	"bytes"
	"io"
	"net/http"
	"time"

	"github.com/idsproject/emma/internal/gateway"
)

// Defaults for New.
const (
	DefaultTimeout = 15 * time.Second
	DefaultRetries = 2
	retryDelay     = 200 * time.Millisecond
)

// RoundTripper adds headers and retries to Base.
type RoundTripper struct {
	Base http.RoundTripper
	// Header values set on every request.
	Header http.Header
	// Retries is the number of additional attempts for GET/HEAD requests.
	Retries int
}

// RoundTrip implements http.RoundTripper.
func (t *RoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	for k, v := range t.Header {
		req.Header[k] = v
	}
	if id := gateway.RequestIDOf(req.Context()); id != "" && req.Header.Get("X-Request-Id") == "" {
		req.Header.Set("X-Request-Id", id)
	}
	base := t.Base
	if base == nil {
		base = http.DefaultTransport
	}
	retries := 0
	if req.Method == http.MethodGet || req.Method == http.MethodHead {
		retries = t.Retries
	}
	var body []byte
	if req.Body != nil && retries > 0 {
		b, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		_ = req.Body.Close()
		body = b
	}
	for attempt := 0; ; attempt++ {
		if body != nil {
			req.Body = io.NopCloser(bytes.NewReader(body))
		}
		resp, err := base.RoundTrip(req)
		retry := attempt < retries && req.Context().Err() == nil &&
			(err != nil || resp.StatusCode >= http.StatusInternalServerError)
		if !retry {
			return resp, err
		}
		if resp != nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
		}
		select {
		case <-req.Context().Done():
			return nil, req.Context().Err()
		case <-time.After(retryDelay * time.Duration(attempt+1)):
		}
	}
}

// New returns a client using the shared transport with the given headers.
func New(timeout time.Duration, header http.Header) *http.Client {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	return &http.Client{
		Timeout: timeout,
		Transport: &RoundTripper{
			Base:    http.DefaultTransport,
			Header:  header,
			Retries: DefaultRetries,
		},
		// The services answer directly; redirects are errors
		// (ApiService::RedirectionError).
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
