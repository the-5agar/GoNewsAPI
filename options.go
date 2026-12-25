package newsapi

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// WithBaseURL sets the base URL of the API, including the version, that
// endpoint paths are resolved against. It defaults to DefaultBaseURL.
//
// An invalid URL does not make NewClient fail; every request made with the
// client returns an error explaining the problem instead.
func WithBaseURL(rawURL string) Option {
	return func(c *Client) {
		u, err := url.Parse(rawURL)
		var reason string
		switch {
		case err != nil:
			reason = err.Error()
		case u.Host == "" || (u.Scheme != "http" && u.Scheme != "https"):
			reason = "expected an http or https URL with a host"
		case u.ForceQuery || u.RawQuery != "" || u.Fragment != "":
			reason = "must not contain a query string or fragment"
		default:
			c.baseURL = u
			c.initErr = nil
			return
		}
		c.initErr = fmt.Errorf("newsapi: invalid base URL %q: %s", rawURL, reason)
	}
}

// WithHTTPClient sets the *http.Client used to make requests.
//
// The client is copied, so the value passed in is never modified, and its
// Transport is wrapped with the client's middleware (see WithMaxRetries and
// WithLogger). A nil Transport is replaced by the transport NewClient would
// otherwise have created. Its Timeout is left untouched; use WithTimeout to
// change it. Redirects are disabled by default. A custom CheckRedirect
// policy can allow redirects within the original scheme and host.
func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) {
		if hc == nil {
			return
		}
		clone := *hc
		if clone.CheckRedirect == nil {
			clone.CheckRedirect = noRedirect
		} else {
			policy := clone.CheckRedirect
			clone.CheckRedirect = func(req *http.Request, via []*http.Request) error {
				if err := policy(req, via); err != nil {
					return err
				}

				if len(via) == 0 || req.URL == nil {
					return http.ErrUseLastResponse
				}
				origin := via[0].URL
				if req.URL.Scheme != origin.Scheme || !strings.EqualFold(req.URL.Host, origin.Host) {
					return http.ErrUseLastResponse
				}
				return nil
			}
		}
		c.httpClient = &clone
	}
}

// WithTimeout sets the timeout of the *http.Client used to make requests. It
// bounds a whole request, including any retries performed by the transport,
// and defaults to DefaultTimeout. A non-positive value disables it, in which
// case use context deadlines to bound requests.
func WithTimeout(d time.Duration) Option {
	return func(c *Client) {
		c.httpClient.Timeout = d
	}
}

// WithUserAgent sets the User-Agent header sent with every request. It
// defaults to DefaultUserAgent; an empty value restores that default.
func WithUserAgent(ua string) Option {
	return func(c *Client) {
		c.userAgent = ua
	}
}

// WithMaxRetries sets how many times an idempotent request is retried after a
// transient failure, such as a 429 or 5xx response or a connection error. It
// defaults to DefaultMaxRetries. Zero disables retries.
func WithMaxRetries(n int) Option {
	return func(c *Client) {
		if n < 0 {
			n = 0
		}
		c.maxRetries = n
	}
}

// WithLogger sets the logger that the client logs requests and retries to.
// The default is not to log anything. Only the HTTP method, path, status and
// duration are logged; query strings and headers are not.
func WithLogger(l Logger) Option {
	return func(c *Client) {
		c.logger = l
	}
}
