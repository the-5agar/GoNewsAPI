package newsapi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"syscall"
	"time"
)

const (
	defaultMinBackoff = 500 * time.Millisecond
	defaultMaxBackoff = 8 * time.Second
	maxDrainBytes     = 64 << 10
)

func wrapTransport(base http.RoundTripper, apiKey string, maxRetries int, logger Logger) http.RoundTripper {
	if base == nil {
		base = newDefaultTransport()
	}
	rt := http.RoundTripper(&authTransport{apiKey: apiKey, base: base})
	if maxRetries > 0 {
		rt = newRetryTransport(rt, maxRetries, logger)
	}
	if logger != nil {
		rt = &loggingTransport{logger: logger, base: rt}
	}
	return rt
}

type authTransport struct {
	apiKey string
	base   http.RoundTripper
}

func (t *authTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	// A RoundTripper must not modify the request it is given.
	signed := req.Clone(req.Context())
	signed.Header.Set("X-Api-Key", t.apiKey)
	return t.base.RoundTrip(signed)
}

func (t *authTransport) CloseIdleConnections() {
	closeIdleConnections(t.base)
}

type loggingTransport struct {
	logger Logger
	base   http.RoundTripper
}

func (t *loggingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	start := time.Now()
	resp, err := t.base.RoundTrip(req)
	elapsed := time.Since(start).Round(time.Millisecond)

	// A transport error can contain the full URL or other request data.
	if err != nil || resp == nil {
		t.logger.Printf("newsapi: %s %s: request failed after %s", req.Method, req.URL.Path, elapsed)
		return resp, err
	}
	t.logger.Printf("newsapi: %s %s: %d in %s", req.Method, req.URL.Path, resp.StatusCode, elapsed)
	return resp, nil
}

func (t *loggingTransport) CloseIdleConnections() {
	closeIdleConnections(t.base)
}

// retryTransport is a [net/http.RoundTripper] that retries idempotent requests
// that fail transiently: with a 429, 408 or 5xx response, or with a
// connection error. Requests are retried at most maxRetries times, waiting
// between attempts with exponential backoff and jitter. A Retry-After header
// on a 429 or 503 response takes precedence; if it asks to wait longer than
// maxBackoff the response is returned instead of retrying.
type retryTransport struct {
	base       http.RoundTripper
	maxRetries int
	minBackoff time.Duration
	maxBackoff time.Duration
	logger     Logger
	sleep      func(context.Context, time.Duration) error
	jitter     func(time.Duration) time.Duration
}

func newRetryTransport(base http.RoundTripper, maxRetries int, logger Logger) *retryTransport {
	return &retryTransport{
		base:       base,
		maxRetries: maxRetries,
		minBackoff: defaultMinBackoff,
		maxBackoff: defaultMaxBackoff,
		logger:     logger,
		sleep:      sleepContext,
		jitter:     fullJitter,
	}
}

func (t *retryTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.base.RoundTrip(req)

	for attempt := 1; attempt <= t.maxRetries; attempt++ {
		if !t.shouldRetry(req, resp, err) {
			return resp, err
		}
		wait, ok := t.waitDuration(resp, attempt)
		if !ok {
			return resp, err
		}
		if t.logger != nil {
			reason := "transport error"
			if err == nil {
				reason = fmt.Sprintf("status %d", resp.StatusCode)
			}
			t.logger.Printf("newsapi: %s %s: retrying in %s (attempt %d of %d): %s",
				req.Method, req.URL.Path, wait, attempt, t.maxRetries, reason)
		}
		if resp != nil {
			drainAndClose(resp.Body)
		}
		if err := t.sleep(req.Context(), wait); err != nil {
			return nil, err
		}
		req, err = rewind(req)
		if err != nil {
			return nil, err
		}
		resp, err = t.base.RoundTrip(req)
	}
	return resp, err
}

func (t *retryTransport) CloseIdleConnections() {
	closeIdleConnections(t.base)
}

func (t *retryTransport) shouldRetry(req *http.Request, resp *http.Response, err error) bool {
	if req.Context().Err() != nil {
		return false
	}
	// Only requests that are safe to repeat may be retried, and only if
	// their body can be sent again.
	if !isIdempotent(req.Method) || (req.Body != nil && req.GetBody == nil) {
		return false
	}
	if err != nil {
		return isTransientError(err)
	}
	return resp != nil && isTransientStatus(resp.StatusCode)
}

// waitDuration returns how long to wait before the given retry attempt. It
// reports false when the response should be returned to the caller rather
// than retried.
func (t *retryTransport) waitDuration(resp *http.Response, attempt int) (time.Duration, bool) {
	if resp != nil && (resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable) {
		if wait, ok := parseRetryAfter(resp.Header.Get("Retry-After"), time.Now()); ok {
			if wait > t.maxBackoff {
				return 0, false
			}
			return wait, true
		}
	}

	shift := attempt - 1
	wait := t.maxBackoff
	if t.minBackoff <= t.maxBackoff>>shift {
		wait = t.minBackoff << shift
	}
	return t.jitter(wait), true
}

func isIdempotent(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return true
	}
	return false
}

func isTransientStatus(status int) bool {
	return status == http.StatusTooManyRequests ||
		status == http.StatusRequestTimeout ||
		status >= http.StatusInternalServerError
}

// isTransientError reports whether err may resolve without any change on the
// caller's side: network failures such as dropped connections, timeouts and
// lookup errors, as well as a connection closed early by the server. Errors
// such as an invalid TLS certificate are not transient.
func isTransientError(err error) bool {
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	return errors.Is(err, io.EOF) ||
		errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, syscall.ECONNRESET) ||
		errors.Is(err, syscall.ECONNREFUSED)
}

// rewind returns a request that can be sent again, with its body reset if it
// has one.
func rewind(req *http.Request) (*http.Request, error) {
	if req.Body == nil || req.GetBody == nil {
		return req, nil
	}
	body, err := req.GetBody()
	if err != nil {
		return nil, fmt.Errorf("newsapi: rewind request body: %w", err)
	}
	replayed := req.Clone(req.Context())
	replayed.Body = body
	return replayed, nil
}

func sleepContext(ctx context.Context, d time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// fullJitter returns a random duration in [0, d), which spreads out retries
// from many clients that would otherwise be synchronised.
func fullJitter(d time.Duration) time.Duration {
	if d <= 0 {
		return 0
	}
	return time.Duration(rand.Int64N(int64(d)))
}

// drainAndClose discards up to maxDrainBytes before closing the body. Reaching
// EOF allows the transport to reuse the connection.
func drainAndClose(body io.ReadCloser) {
	if body != nil {
		io.Copy(io.Discard, io.LimitReader(body, maxDrainBytes))
		body.Close()
	}
}

// closeIdleConnections forwards CloseIdleConnections to base if it supports
// it, so that wrapping a transport does not hide the method.
func closeIdleConnections(base http.RoundTripper) {
	if c, ok := base.(interface{ CloseIdleConnections() }); ok {
		c.CloseIdleConnections()
	}
}
