package newsapi

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestAPIErrorMessage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  *APIError
		want string
	}{
		{name: "API error", err: &APIError{StatusCode: 401, Code: CodeAPIKeyInvalid, Message: "You have not entered a valid API key."}, want: "newsapi: 401 Unauthorized (apiKeyInvalid): You have not entered a valid API key."},
		{name: "API error with request ID", err: &APIError{StatusCode: 429, Code: CodeRateLimited, Message: "You have made too many requests recently.", RequestID: "req-123"}, want: "newsapi: 429 Too Many Requests (rateLimited): You have made too many requests recently. [request id req-123]"},
		{name: "no body", err: &APIError{StatusCode: 503}, want: "newsapi: 503 Service Unavailable"},
		{name: "non-JSON body", err: &APIError{StatusCode: 502, Message: "<html>Bad Gateway</html>"}, want: "newsapi: 502 Bad Gateway: <html>Bad Gateway</html>"},
		{name: "unknown status", err: &APIError{StatusCode: 599}, want: "newsapi: 599"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := tt.err.Error(); got != tt.want {
				t.Errorf("Error() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNewAPIError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		resp *http.Response
		want *APIError
	}{
		{
			name: "News API error body",
			resp: testResponse(http.StatusUnauthorized, http.Header{"X-Request-Id": {"abc-123"}}, `{"status":"error","code":"apiKeyInvalid","message":"You have not entered a valid API key."}`),
			want: &APIError{StatusCode: 401, Code: "apiKeyInvalid", Message: "You have not entered a valid API key.", RequestID: "abc-123"},
		},
		{
			name: "rate limited with Retry-After in seconds",
			resp: testResponse(http.StatusTooManyRequests, http.Header{"Retry-After": {"2"}}, `{"status":"error","code":"rateLimited","message":"You have made too many requests recently."}`),
			want: &APIError{StatusCode: 429, Code: "rateLimited", Message: "You have made too many requests recently.", RetryAfter: 2 * time.Second},
		},
		{
			name: "request ID header variants",
			resp: testResponse(http.StatusInternalServerError, http.Header{"Request-Id": {"fallback"}}, `{"status":"error","code":"unexpectedError","message":"oops"}`),
			want: &APIError{StatusCode: 500, Code: "unexpectedError", Message: "oops", RequestID: "fallback"},
		},
		{
			name: "non-JSON body is excerpted",
			resp: testResponse(http.StatusBadGateway, nil, "<html><body>Bad Gateway</body></html>"),
			want: &APIError{StatusCode: 502, Message: "<html><body>Bad Gateway</body></html>"},
		},
		{
			name: "empty body",
			resp: testResponse(http.StatusServiceUnavailable, nil, ""),
			want: &APIError{StatusCode: 503},
		},
		{
			name: "JSON body that is not an API error",
			resp: testResponse(http.StatusNotFound, nil, `{"unexpected":"shape"}`),
			want: &APIError{StatusCode: 404, Message: `{"unexpected":"shape"}`},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := newAPIError(tt.resp); *got != *tt.want {
				t.Errorf("newAPIError() = %+v, want %+v", *got, *tt.want)
			}
		})
	}
}

func TestNewAPIErrorExcerptIsBounded(t *testing.T) {
	t.Parallel()

	body := strings.Repeat("é", 1000)
	got := newAPIError(testResponse(http.StatusBadGateway, nil, body))

	if want := strings.Repeat("é", maxErrorSnippet) + "..."; got.Message != want {
		t.Errorf("Message has %d runes, want %d runes followed by an ellipsis", len([]rune(got.Message)), maxErrorSnippet)
	}
}

func TestAPIErrorHelpers(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		err           error
		notFound      bool
		unauthorized  bool
		rateLimited   bool
		retryable     bool
		hasKeyErrCode bool
	}{
		{
			name:      "not found",
			err:       &APIError{StatusCode: 404},
			notFound:  true,
			retryable: false,
		},
		{
			name:          "invalid API key",
			err:           &APIError{StatusCode: 401, Code: CodeAPIKeyInvalid},
			unauthorized:  true,
			hasKeyErrCode: true,
		},
		{
			name:        "rate limited",
			err:         &APIError{StatusCode: 429, Code: CodeRateLimited},
			rateLimited: true,
			retryable:   true,
		},
		{
			name:        "rate limited by code with another status",
			err:         &APIError{StatusCode: 400, Code: CodeRateLimited},
			rateLimited: true,
		},
		{
			name:      "server error",
			err:       &APIError{StatusCode: 503, Code: CodeUnexpectedError},
			retryable: true,
		},
		{
			name:          "invalid key error through a wrapped error",
			err:           fmt.Errorf("wrapped: %w", &APIError{StatusCode: 401, Code: CodeAPIKeyInvalid}),
			unauthorized:  true,
			hasKeyErrCode: true,
		},
		{
			name: "another error",
			err:  errors.New("dial tcp: connection refused"),
		},
		{
			name: "nil",
			err:  nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := IsNotFound(tt.err); got != tt.notFound {
				t.Errorf("IsNotFound() = %t, want %t", got, tt.notFound)
			}
			if got := IsUnauthorized(tt.err); got != tt.unauthorized {
				t.Errorf("IsUnauthorized() = %t, want %t", got, tt.unauthorized)
			}
			if got := IsRateLimited(tt.err); got != tt.rateLimited {
				t.Errorf("IsRateLimited() = %t, want %t", got, tt.rateLimited)
			}
			if got := IsRetryable(tt.err); got != tt.retryable {
				t.Errorf("IsRetryable() = %t, want %t", got, tt.retryable)
			}
			if got := HasCode(tt.err, CodeAPIKeyInvalid); got != tt.hasKeyErrCode {
				t.Errorf("HasCode(CodeAPIKeyInvalid) = %t, want %t", got, tt.hasKeyErrCode)
			}
		})
	}
}
