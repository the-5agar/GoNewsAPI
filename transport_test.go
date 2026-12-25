package newsapi

import (
	"bytes"
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

const testAPIKey = "test-api-key"

func testResponse(status int, header http.Header, body string) *http.Response {
	if header == nil {
		header = http.Header{}
	}
	return &http.Response{
		StatusCode: status,
		Header:     header,
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

// stubTransport records requests and returns scripted results in order.
type stubTransport struct {
	mu        sync.Mutex
	responses []*http.Response
	errs      []error
	requests  []*http.Request
	bodies    []string
}

func (s *stubTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.requests = append(s.requests, req)
	if req.Body != nil {
		body, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		req.Body.Close()
		s.bodies = append(s.bodies, string(body))
	} else {
		s.bodies = append(s.bodies, "")
	}
	i := len(s.bodies) - 1

	if i < len(s.errs) && s.errs[i] != nil {
		return nil, s.errs[i]
	}
	if i >= len(s.responses) {
		return nil, errors.New("stubTransport: no response scripted for request")
	}
	return s.responses[i], nil
}

func (s *stubTransport) attempts() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.bodies)
}

func (s *stubTransport) sentBodies() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.bodies...)
}

type trackedBody struct {
	io.Reader
	closed bool
}

func (b *trackedBody) Close() error {
	b.closed = true
	return nil
}

// newTestRetryTransport records backoff delays with sleeping and jitter disabled.
func newTestRetryTransport(base http.RoundTripper, maxRetries int) (*retryTransport, *[]time.Duration) {
	rt := newRetryTransport(base, maxRetries, nil)
	waits := new([]time.Duration)
	rt.sleep = func(_ context.Context, d time.Duration) error {
		*waits = append(*waits, d)
		return nil
	}
	rt.jitter = func(d time.Duration) time.Duration { return d }
	return rt, waits
}

func TestAuthTransport(t *testing.T) {
	t.Parallel()

	stub := &stubTransport{responses: []*http.Response{testResponse(http.StatusOK, nil, "")}}
	auth := &authTransport{apiKey: testAPIKey, base: stub}
	req, _ := http.NewRequest(http.MethodGet, "https://newsapi.org/v2/everything", nil)

	res, err := auth.RoundTrip(req)
	if err != nil {
		t.Fatalf("RoundTrip() returned an error: %v", err)
	}
	defer res.Body.Close()

	if _, ok := req.Header["X-Api-Key"]; ok {
		t.Error("RoundTrip() added X-Api-Key to the caller's request")
	}
	if got := stub.requests[0].Header.Get("X-Api-Key"); got != testAPIKey {
		t.Errorf("X-Api-Key header = %q, want %q", got, testAPIKey)
	}
}

func TestRetryTransport(t *testing.T) {
	t.Parallel()

	const (
		boot    = 500 * time.Millisecond
		oneSlow = time.Second
		twoSlow = 2 * time.Second
	)
	tests := []struct {
		name         string
		method       string
		maxRetries   int
		responses    []*http.Response
		errs         []error
		wantAttempts int
		wantStatus   int
		wantErr      error
		wantWaits    []time.Duration
	}{
		{
			name:         "503 then 200",
			responses:    []*http.Response{testResponse(http.StatusServiceUnavailable, nil, ""), testResponse(http.StatusOK, nil, "")},
			wantAttempts: 2,
			wantStatus:   http.StatusOK,
			wantWaits:    []time.Duration{boot},
		},
		{
			name:         "503 with Retry-After is honoured",
			responses:    []*http.Response{testResponse(http.StatusServiceUnavailable, http.Header{"Retry-After": {"2"}}, ""), testResponse(http.StatusOK, nil, "")},
			wantAttempts: 2,
			wantStatus:   http.StatusOK,
			wantWaits:    []time.Duration{2 * time.Second},
		},
		{
			name:         "503 whose Retry-After is too long is returned",
			responses:    []*http.Response{testResponse(http.StatusServiceUnavailable, http.Header{"Retry-After": {"3600"}}, "")},
			wantAttempts: 1,
			wantStatus:   http.StatusServiceUnavailable,
		},
		{
			name:         "retries are exhausted",
			responses:    []*http.Response{testResponse(http.StatusBadGateway, nil, ""), testResponse(500, nil, ""), testResponse(502, nil, ""), testResponse(504, nil, "")},
			wantAttempts: 4,
			wantStatus:   http.StatusGatewayTimeout,
			wantWaits:    []time.Duration{boot, oneSlow, twoSlow},
		},
		{
			name:         "400 is not retried",
			responses:    []*http.Response{testResponse(http.StatusBadRequest, nil, "")},
			wantAttempts: 1,
			wantStatus:   http.StatusBadRequest,
		},
		{
			name:         "404 is not retried",
			responses:    []*http.Response{testResponse(http.StatusNotFound, nil, "")},
			wantAttempts: 1,
			wantStatus:   http.StatusNotFound,
		},
		{
			name:         "408 is retried",
			responses:    []*http.Response{testResponse(http.StatusRequestTimeout, nil, ""), testResponse(http.StatusOK, nil, "")},
			wantAttempts: 2,
			wantStatus:   http.StatusOK,
			wantWaits:    []time.Duration{boot},
		},
		{
			name:         "429 without Retry-After uses backoff",
			responses:    []*http.Response{testResponse(http.StatusTooManyRequests, nil, ""), testResponse(http.StatusOK, nil, "")},
			wantAttempts: 2,
			wantStatus:   http.StatusOK,
			wantWaits:    []time.Duration{boot},
		},
		{
			name:         "429 with Retry-After in seconds is honoured",
			responses:    []*http.Response{testResponse(http.StatusTooManyRequests, http.Header{"Retry-After": {"2"}}, ""), testResponse(http.StatusOK, nil, "")},
			wantAttempts: 2,
			wantStatus:   http.StatusOK,
			wantWaits:    []time.Duration{2 * time.Second},
		},
		{
			name:         "429 whose Retry-After is too long is returned",
			responses:    []*http.Response{testResponse(http.StatusTooManyRequests, http.Header{"Retry-After": {"3600"}}, "")},
			wantAttempts: 1,
			wantStatus:   http.StatusTooManyRequests,
		},
		{
			name:         "429 with a malformed Retry-After uses backoff",
			responses:    []*http.Response{testResponse(http.StatusTooManyRequests, http.Header{"Retry-After": {"soon"}}, ""), testResponse(http.StatusOK, nil, "")},
			wantAttempts: 2,
			wantStatus:   http.StatusOK,
			wantWaits:    []time.Duration{boot},
		},
		{
			name:         "connection error then success",
			responses:    []*http.Response{nil, testResponse(http.StatusOK, nil, "")},
			errs:         []error{syscall.ECONNRESET},
			wantAttempts: 2,
			wantStatus:   http.StatusOK,
			wantWaits:    []time.Duration{boot},
		},
		{
			name:         "closed connection then success",
			responses:    []*http.Response{nil, testResponse(http.StatusOK, nil, "")},
			errs:         []error{&net.OpError{Op: "read", Err: io.ErrUnexpectedEOF}},
			wantAttempts: 2,
			wantStatus:   http.StatusOK,
			wantWaits:    []time.Duration{boot},
		},
		{
			name:         "TLS error is not retried",
			responses:    []*http.Response{nil},
			errs:         []error{x509.UnknownAuthorityError{}},
			wantAttempts: 1,
			wantErr:      x509.UnknownAuthorityError{},
		},
		{
			name:         "POST is not retried",
			method:       http.MethodPost,
			responses:    []*http.Response{testResponse(http.StatusServiceUnavailable, nil, "")},
			wantAttempts: 1,
			wantStatus:   http.StatusServiceUnavailable,
		},
		{
			name:         "no retries",
			maxRetries:   -1,
			responses:    []*http.Response{testResponse(http.StatusServiceUnavailable, nil, "")},
			wantAttempts: 1,
			wantStatus:   http.StatusServiceUnavailable,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			stub := &stubTransport{responses: tt.responses, errs: tt.errs}
			maxRetries := tt.maxRetries
			if maxRetries == 0 {
				maxRetries = 3
			}
			rt, waits := newTestRetryTransport(stub, maxRetries)

			method := tt.method
			if method == "" {
				method = http.MethodGet
			}
			req, _ := http.NewRequest(method, "https://newsapi.org/v2/everything", nil)
			res, err := rt.RoundTrip(req)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("RoundTrip() error = %v, want %v", err, tt.wantErr)
			}
			if got := stub.attempts(); got != tt.wantAttempts {
				t.Errorf("attempts = %d, want %d", got, tt.wantAttempts)
			}
			if tt.wantErr == nil {
				defer res.Body.Close()
				if res.StatusCode != tt.wantStatus {
					t.Errorf("status = %d, want %d", res.StatusCode, tt.wantStatus)
				}
			}
			if !equalSlices(*waits, tt.wantWaits) {
				t.Errorf("waits = %s, want %s", *waits, tt.wantWaits)
			}
		})
	}
}

func equalSlices[T comparable](a, b []T) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestRetryTransportClosesRetriedBodies(t *testing.T) {
	t.Parallel()

	bodies := []*trackedBody{
		{Reader: strings.NewReader("first")},
		{Reader: strings.NewReader("second")},
	}
	stub := &stubTransport{responses: []*http.Response{
		{StatusCode: http.StatusServiceUnavailable, Header: http.Header{}, Body: bodies[0]},
		{StatusCode: http.StatusOK, Header: http.Header{}, Body: bodies[1]},
	}}
	rt, _ := newTestRetryTransport(stub, 3)
	req, _ := http.NewRequest(http.MethodGet, "https://newsapi.org/v2/everything", nil)

	res, err := rt.RoundTrip(req)
	if err != nil {
		t.Fatalf("RoundTrip() returned an error: %v", err)
	}

	if !bodies[0].closed {
		t.Error("the body of the retried response was not closed")
	}
	if bodies[1].closed {
		t.Error("the body of the final response was closed before being returned to the caller")
	}
	if res.Body != bodies[1] {
		t.Errorf("returned body is %v, want the final response's body %v", res.Body, bodies[1])
	}
}

func TestDrainAndCloseLimitsReads(t *testing.T) {
	t.Parallel()

	const bodySize = 128 << 10
	reader := strings.NewReader(strings.Repeat("x", bodySize))
	body := &trackedBody{Reader: reader}
	drainAndClose(body)

	if !body.closed {
		t.Error("response body was left open")
	}
	if got := bodySize - reader.Len(); got > 64<<10 {
		t.Errorf("drained %d bytes, want at most 64 KiB", got)
	}
}

func TestRetryTransportStopsWhenBackoffIsCancelled(t *testing.T) {
	t.Parallel()

	stub := &stubTransport{responses: []*http.Response{testResponse(http.StatusServiceUnavailable, nil, "")}}
	rt := newRetryTransport(stub, 3, nil)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://newsapi.org/v2/everything", nil)
	rt.sleep = func(ctx context.Context, wait time.Duration) error {
		cancel()
		return sleepContext(ctx, wait)
	}

	_, err := rt.RoundTrip(req)

	if !errors.Is(err, context.Canceled) {
		t.Errorf("RoundTrip() error = %v, want it to wrap context.Canceled", err)
	}
	if got := stub.attempts(); got != 1 {
		t.Errorf("attempts = %d, want 1; a cancelled request must not be retried", got)
	}
}

func TestRetryTransportReplaysRequestBody(t *testing.T) {
	t.Parallel()

	stub := &stubTransport{responses: []*http.Response{
		testResponse(http.StatusServiceUnavailable, nil, ""),
		testResponse(http.StatusOK, nil, ""),
	}}
	rt, _ := newTestRetryTransport(stub, 3)
	// http.NewRequest sets GetBody for a *strings.Reader body.
	req, _ := http.NewRequest(http.MethodGet, "https://newsapi.org/v2/everything", strings.NewReader("payload"))

	if _, err := rt.RoundTrip(req); err != nil {
		t.Fatalf("RoundTrip() returned an error: %v", err)
	}

	want := []string{"payload", "payload"}
	if got := stub.sentBodies(); !equalSlices(got, want) {
		t.Errorf("request bodies = %q, want %q", got, want)
	}
}

func TestRetryTransportDoesNotReplayUnrepeatableBody(t *testing.T) {
	t.Parallel()

	stub := &stubTransport{responses: []*http.Response{testResponse(http.StatusServiceUnavailable, nil, "")}}
	rt, _ := newTestRetryTransport(stub, 3)
	req, _ := http.NewRequest(http.MethodGet, "https://newsapi.org/v2/everything", io.NopCloser(strings.NewReader("payload")))
	req.GetBody = nil

	res, err := rt.RoundTrip(req)
	if err != nil {
		t.Fatalf("RoundTrip() returned an error: %v", err)
	}
	if res.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want the 503 to be returned", res.StatusCode)
	}
	if got := stub.attempts(); got != 1 {
		t.Errorf("attempts = %d, want 1; a request whose body cannot be replayed must not be retried", got)
	}
}

func TestRetryTransportLogsRetries(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		responses []*http.Response
		errs      []error
		wantLog   string
	}{
		{
			name:      "response",
			responses: []*http.Response{testResponse(http.StatusServiceUnavailable, nil, ""), testResponse(http.StatusOK, nil, "")},
			wantLog:   "newsapi: GET /v2/everything: retrying in 500ms (attempt 1 of 2): status 503\n",
		},
		{
			name:      "network error",
			responses: []*http.Response{nil, testResponse(http.StatusOK, nil, "")},
			errs:      []error{fmt.Errorf("https://newsapi.org/v2/everything?q=secret-search: %w", syscall.ECONNRESET)},
			wantLog:   "newsapi: GET /v2/everything: retrying in 500ms (attempt 1 of 2): transport error\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var buf bytes.Buffer
			rt := newRetryTransport(&stubTransport{responses: tt.responses, errs: tt.errs}, 2, log.New(&buf, "", 0))
			rt.sleep = func(context.Context, time.Duration) error { return nil }
			rt.jitter = func(d time.Duration) time.Duration { return d }

			req, _ := http.NewRequest(http.MethodGet, "https://newsapi.org/v2/everything?q=secret-search", nil)
			if _, err := rt.RoundTrip(req); err != nil {
				t.Fatalf("RoundTrip() returned an error: %v", err)
			}

			if got := buf.String(); got != tt.wantLog {
				t.Errorf("log = %q, want %q", got, tt.wantLog)
			}
		})
	}
}

func TestRetryTransportDoesNotRetryCancelledRequest(t *testing.T) {
	t.Parallel()

	stub := &stubTransport{responses: []*http.Response{testResponse(http.StatusServiceUnavailable, nil, "")}}
	rt, waits := newTestRetryTransport(stub, 3)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://newsapi.org/v2/everything", nil)

	res, err := rt.RoundTrip(req)

	if err != nil {
		t.Fatalf("RoundTrip() returned an error: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want the 503 to be returned to the caller", res.StatusCode)
	}
	if got := stub.attempts(); got != 1 {
		t.Errorf("attempts = %d, want 1; a cancelled request must not be retried", got)
	}
	if len(*waits) != 0 {
		t.Errorf("waits = %s, want none", *waits)
	}
}

func TestRetryTransportRewindFailure(t *testing.T) {
	t.Parallel()

	stub := &stubTransport{responses: []*http.Response{testResponse(http.StatusServiceUnavailable, nil, "")}}
	rt, _ := newTestRetryTransport(stub, 3)
	req, _ := http.NewRequest(http.MethodGet, "https://newsapi.org/v2/everything", strings.NewReader("payload"))
	req.GetBody = func() (io.ReadCloser, error) { return nil, errors.New("body is no longer available") }

	_, err := rt.RoundTrip(req)

	var netErr net.Error
	if err == nil || !strings.Contains(err.Error(), "newsapi: rewind request body: body is no longer available") {
		t.Fatalf("RoundTrip() error = %v, want a rewind error", err)
	}
	if errors.As(err, &netErr) {
		t.Error("a rewind failure is reported as a network error, which could be retried again")
	}
	if got := stub.attempts(); got != 1 {
		t.Errorf("attempts = %d, want 1", got)
	}
}

func TestIsTransientError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "nil", err: nil, want: false},
		{name: "connection refused", err: &net.OpError{Op: "dial", Err: syscall.ECONNREFUSED}, want: true},
		{name: "DNS failure", err: &net.DNSError{Err: "no such host", Name: "newsapi.org"}, want: true},
		{name: "network timeout", err: &net.DNSError{Err: "i/o timeout", IsTimeout: true}, want: true},
		{name: "wrapped connection reset", err: fmt.Errorf("post: %w", syscall.ECONNRESET), want: true},
		{name: "EOF", err: io.EOF, want: true},
		{name: "unexpected EOF", err: io.ErrUnexpectedEOF, want: true},
		{name: "context cancelled", err: context.Canceled, want: false},
		{name: "certificate error", err: x509.CertificateInvalidError{}, want: false},
		{name: "plain error", err: errors.New("boom"), want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := isTransientError(tt.err); got != tt.want {
				t.Errorf("isTransientError(%v) = %t, want %t", tt.err, got, tt.want)
			}
		})
	}
}

func TestWaitDurationBackoffIsBounded(t *testing.T) {
	t.Parallel()

	rt := newRetryTransport(&stubTransport{}, 10, nil)
	rt.jitter = func(d time.Duration) time.Duration { return d }
	for attempt := 1; attempt <= 100; attempt++ {
		got, ok := rt.waitDuration(nil, attempt)
		if !ok {
			t.Fatalf("waitDuration(attempt %d) ok = false, want true", attempt)
		}
		if got <= 0 || got > defaultMaxBackoff {
			t.Errorf("waitDuration(attempt %d) = %s, want it in (0, %s]", attempt, got, defaultMaxBackoff)
		}
	}
}

func TestFullJitterStaysWithinBounds(t *testing.T) {
	t.Parallel()

	for range 1000 {
		if got := fullJitter(time.Second); got < 0 || got >= time.Second {
			t.Fatalf("fullJitter(1s) = %s, want it in [0, 1s)", got)
		}
	}
	if got := fullJitter(0); got != 0 {
		t.Errorf("fullJitter(0) = %s, want 0", got)
	}
}

func TestSleepContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := sleepContext(ctx, 0); err != nil {
		t.Errorf("sleepContext() with a zero duration returned an error: %v", err)
	}

	deadlineCtx, cancelDeadline := context.WithTimeout(ctx, time.Millisecond)
	defer cancelDeadline()
	if err := sleepContext(deadlineCtx, time.Second); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("sleepContext() with a deadline returned %v, want context.DeadlineExceeded", err)
	}

	cancel()
	if err := sleepContext(ctx, time.Hour); !errors.Is(err, context.Canceled) {
		t.Errorf("sleepContext() with a cancelled context returned %v, want context.Canceled", err)
	}
}

func TestLoggingTransport(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	logger := log.New(&buf, "", 0)
	req, _ := http.NewRequest(http.MethodGet, "https://newsapi.org/v2/everything?q=secret-search&apiKey=secret-key", nil)

	ok := &loggingTransport{logger: logger, base: &stubTransport{responses: []*http.Response{testResponse(http.StatusTooManyRequests, nil, "")}}}
	if _, err := ok.RoundTrip(req); err != nil {
		t.Fatalf("RoundTrip() returned an error: %v", err)
	}
	assertLogLine(t, buf.String(), "newsapi: GET /v2/everything: 429 in ", "s")

	buf.Reset()
	failing := &loggingTransport{
		logger: logger,
		base: stubTransportFunc(func(req *http.Request) (*http.Response, error) {
			return nil, fmt.Errorf("connection refused: %s", req.URL)
		}),
	}
	if _, err := failing.RoundTrip(req); err == nil {
		t.Fatal("RoundTrip() error = nil, want an error")
	}
	assertLogLine(t, buf.String(), "newsapi: GET /v2/everything: request failed after ", "s")

	if strings.Contains(buf.String(), "secret") {
		t.Error("log contains the query string")
	}
}

func TestWrapReturnsInvalidTransportResultToHTTPClient(t *testing.T) {
	t.Parallel()

	base := stubTransportFunc(func(*http.Request) (*http.Response, error) { return nil, nil })
	client := &http.Client{Transport: wrapTransport(base, testAPIKey, 1, log.New(io.Discard, "", 0))}
	resp, err := client.Get("https://newsapi.org/v2/everything")
	if err == nil || resp != nil {
		t.Fatalf("got response %v and error %v, want a transport error", resp, err)
	}
}

func assertLogLine(t *testing.T, logLine, prefix, suffix string) {
	t.Helper()

	line := strings.TrimSuffix(logLine, "\n")
	if line == logLine {
		t.Errorf("log = %q, want it to end with a newline", logLine)
	}
	if strings.Count(line, "\n") != 0 {
		t.Errorf("log = %q, want exactly one line", logLine)
	}
	if !strings.HasPrefix(line, prefix) || !strings.HasSuffix(line, suffix) {
		t.Errorf("log = %q, want it to start with %q and end with %q", logLine, prefix, suffix)
	}
}

type stubTransportFunc func(*http.Request) (*http.Response, error)

func (f stubTransportFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}
