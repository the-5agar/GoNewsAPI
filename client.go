package newsapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// DefaultBaseURL is the base URL used when WithBaseURL is not supplied.
	// It includes the API version; endpoint paths are relative to it.
	DefaultBaseURL = "https://newsapi.org/v2"

	// DefaultTimeout is the timeout of the *http.Client created by
	// NewClient. It bounds a whole request, including any retries performed
	// by the transport.
	DefaultTimeout = 15 * time.Second

	// Version is the version of this client library.
	Version = "0.1.0"

	// DefaultUserAgent is the User-Agent header sent when WithUserAgent is
	// not supplied.
	DefaultUserAgent = "GoNewsAPI/" + Version

	// DefaultMaxRetries is the default number of retries after a transient failure.
	DefaultMaxRetries = 3
)

const (
	pathEverything   = "everything"
	pathTopHeadlines = "top-headlines"
	pathSources      = "top-headlines/sources"
)

// Client is a client for the News API v2.
//
// Clients are created with NewClient; the zero value is not usable. A Client
// is immutable once created and safe for concurrent use by multiple
// goroutines, so it should be created once and reused.
type Client struct {
	baseURL    *url.URL
	apiKey     string
	httpClient *http.Client
	userAgent  string
	logger     Logger
	maxRetries int
	initErr    error

	// Everything searches for articles across all sources and blogs.
	Everything *EverythingService
	// TopHeadlines returns live top and breaking headlines.
	TopHeadlines *TopHeadlinesService
	// Sources lists the publishers available to the TopHeadlines endpoint.
	Sources *SourcesService
}

// Option configures a Client in NewClient.
type Option func(*Client)

// Logger receives request and retry messages from clients using WithLogger.
type Logger interface {
	Printf(format string, args ...any)
}

// NewClient creates a Client that authenticates with apiKey using the
// X-Api-Key header.
//
// By default the client uses DefaultBaseURL, a dedicated *http.Client with a
// DefaultTimeout timeout and a tuned connection pool, and DefaultMaxRetries
// retries. Options are applied in order. A client created with an empty API
// key or an invalid base URL does not fail here; every request made with it
// returns the configuration error instead.
func NewClient(apiKey string, opts ...Option) *Client {
	baseURL, err := url.Parse(DefaultBaseURL)
	if err != nil {
		panic("newsapi: invalid DefaultBaseURL: " + err.Error())
	}

	c := &Client{
		baseURL: baseURL,
		apiKey:  apiKey,
		httpClient: &http.Client{
			Transport:     newDefaultTransport(),
			CheckRedirect: noRedirect,
			Timeout:       DefaultTimeout,
		},
		userAgent:  DefaultUserAgent,
		maxRetries: DefaultMaxRetries,
	}

	for _, opt := range opts {
		opt(c)
	}
	if c.initErr == nil && strings.TrimSpace(apiKey) == "" {
		c.initErr = errors.New("newsapi: API key must not be empty")
	}
	if c.userAgent == "" {
		c.userAgent = DefaultUserAgent
	}

	// Wrap last, so that a transport supplied through WithHTTPClient is
	// also authenticated, retried and logged.
	c.httpClient.Transport = wrapTransport(c.httpClient.Transport, c.apiKey, c.maxRetries, c.logger)

	c.Everything = &EverythingService{client: c}
	c.TopHeadlines = &TopHeadlinesService{client: c}
	c.Sources = &SourcesService{client: c}
	return c
}

// CloseIdleConnections closes idle connections kept in the underlying
// transport's connection pool. Active requests are not interrupted.
func (c *Client) CloseIdleConnections() {
	if c != nil && c.httpClient != nil {
		c.httpClient.CloseIdleConnections()
	}
}

// Dynamic segments in path must already be escaped with url.PathEscape.
func get[T any](ctx context.Context, c *Client, path string, query url.Values) (*T, error) {
	if c == nil || c.httpClient == nil {
		return nil, errors.New("newsapi: client is not initialised; use newsapi.NewClient")
	}
	if c.initErr != nil {
		return nil, c.initErr
	}
	if ctx == nil {
		return nil, errors.New("newsapi: context must not be nil")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.urlFor(path), nil)
	if err != nil {
		return nil, fmt.Errorf("newsapi: build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)
	if len(query) > 0 {
		req.URL.RawQuery = query.Encode()
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("newsapi: %s %s: %w", req.Method, req.URL.Path, err)
	}
	defer drainAndClose(resp.Body)

	if resp.StatusCode >= http.StatusMultipleChoices {
		return nil, newAPIError(resp)
	}

	var out T
	if resp.StatusCode == http.StatusNoContent {
		return &out, nil
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("newsapi: decode response: %w", err)
	}
	return &out, nil
}

func (c *Client) urlFor(path string) string {
	base := strings.TrimSuffix(c.baseURL.String(), "/")
	return base + "/" + strings.TrimPrefix(path, "/")
}

func newDefaultTransport() *http.Transport {
	return &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   30 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   20,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
}

// noRedirect is the redirect policy of the client. Redirects are not
// followed so that a redirect cannot cause the API key to be sent to a host
// other than the configured base URL.
func noRedirect(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}
