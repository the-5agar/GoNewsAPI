package newsapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Error codes that the News API returns in the code field of an error
// response. Compare with [APIError.Code] or use [HasCode].
const (
	CodeAPIKeyDisabled     = "apiKeyDisabled"     // The API key has been disabled.
	CodeAPIKeyExhausted    = "apiKeyExhausted"    // The API key has no more requests available.
	CodeAPIKeyInvalid      = "apiKeyInvalid"      // The API key is not correct.
	CodeAPIKeyMissing      = "apiKeyMissing"      // The API key is missing from the request.
	CodeParameterInvalid   = "parameterInvalid"   // A parameter is not supported; see the message.
	CodeParametersMissing  = "parametersMissing"  // Required parameters are missing; see the message.
	CodeRateLimited        = "rateLimited"        // Too many requests; back off before trying again.
	CodeSourcesTooMany     = "sourcesTooMany"     // Too many sources were requested at once.
	CodeSourceDoesNotExist = "sourceDoesNotExist" // A requested source does not exist.
	CodeUnexpectedError    = "unexpectedError"    // The API failed unexpectedly; try again shortly.
)

// maxErrorBody limits how much of an error response body is read.
const maxErrorBody = 64 << 10

// maxErrorSnippet limits how much of an undecodable error body is included in
// an error message, in runes.
const maxErrorSnippet = 200

// requestIDHeaders are the headers, in order of preference, that may identify
// the request on the server side.
var requestIDHeaders = []string{"X-Request-Id", "Request-Id", "X-Correlation-Id"}

// APIError is returned when the API responds with a non-success HTTP status.
//
// StatusCode is always set. Code and Message are taken from the response body
// when it is a News API error; when it is not, for example an HTML error page
// from a proxy, Code is empty and Message holds a short excerpt of the body.
// RequestID and RetryAfter are set only when the corresponding headers are
// present.
//
// Inspect it with errors.As:
//
//	var apiErr *newsapi.APIError
//	if errors.As(err, &apiErr) {
//		log.Printf("status %d, code %s", apiErr.StatusCode, apiErr.Code)
//	}
type APIError struct {
	StatusCode int           // HTTP status code.
	Code       string        // Error code from the API, or empty.
	Message    string        // Error message from the API, or an excerpt of the body.
	RequestID  string        // Identifier of the request on the server, if known.
	RetryAfter time.Duration // Wait requested by the server through Retry-After, if any.
}

// Error implements the error interface.
func (e *APIError) Error() string {
	msg := fmt.Sprintf("newsapi: %d", e.StatusCode)
	if text := http.StatusText(e.StatusCode); text != "" {
		msg += " " + text
	}
	if e.Code != "" {
		msg += " (" + e.Code + ")"
	}
	if e.Message != "" {
		msg += ": " + e.Message
	}
	if e.RequestID != "" {
		msg += " [request id " + e.RequestID + "]"
	}
	return msg
}

// newAPIError builds an APIError from a non-success response. The response
// body is consumed.
func newAPIError(resp *http.Response) *APIError {
	e := &APIError{StatusCode: resp.StatusCode}

	if resp.StatusCode >= http.StatusMultipleChoices && resp.StatusCode < http.StatusBadRequest {
		e.Message = "unexpected redirect"
		if location := resp.Header.Get("Location"); location != "" {
			e.Message += " to " + location
		}
	} else {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
		var decoded struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}
		if err := json.Unmarshal(body, &decoded); err == nil && (decoded.Code != "" || decoded.Message != "") {
			e.Code = decoded.Code
			e.Message = decoded.Message
		} else {
			e.Message = bodyExcerpt(body)
		}
	}

	for _, header := range requestIDHeaders {
		if value := resp.Header.Get(header); value != "" {
			e.RequestID = value
			break
		}
	}
	if wait, ok := parseRetryAfter(resp.Header.Get("Retry-After"), time.Now()); ok {
		e.RetryAfter = wait
	}
	return e
}

// bodyExcerpt returns a shortened form of an error response body that could
// not be decoded, or an empty string for an empty body.
func bodyExcerpt(body []byte) string {
	text := strings.TrimSpace(string(body))
	if text == "" {
		return ""
	}
	runes := []rune(text)
	if len(runes) > maxErrorSnippet {
		return string(runes[:maxErrorSnippet]) + "..."
	}
	return text
}

// IsNotFound reports whether err is an API error with a 404 status code.
func IsNotFound(err error) bool {
	return hasStatus(err, http.StatusNotFound)
}

// IsUnauthorized reports whether err is an API error with a 401 status code,
// which the API returns when the API key is missing, invalid or disabled.
func IsUnauthorized(err error) bool {
	return hasStatus(err, http.StatusUnauthorized)
}

// IsRateLimited reports whether err is an API error caused by rate limiting.
// If it is, the wrapped [APIError] may carry a RetryAfter duration.
func IsRateLimited(err error) bool {
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	return apiErr.StatusCode == http.StatusTooManyRequests || apiErr.Code == CodeRateLimited
}

// IsRetryable reports whether err is an API error that may succeed if the
// same request is repeated later, such as a rate limit or a server error.
func IsRetryable(err error) bool {
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	return isTransientStatus(apiErr.StatusCode)
}

// HasCode reports whether err is an API error with the given code, such as
// [CodeAPIKeyInvalid].
func HasCode(err error, code string) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Code == code
}

func hasStatus(err error, status int) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == status
}
