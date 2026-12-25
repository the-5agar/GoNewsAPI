# GoNewsAPI

GoNewsAPI is a Go SDK for [News API v2](https://newsapi.org/docs). It provides typed requests and responses for article search, top headlines, and publisher discovery. It uses the Go standard library and requires Go 1.27.4 or later.

## Add it to your Go server

From your server module:

```sh
go get github.com/the-5agar/GoNewsAPI
```

The root package is named `newsapi`. If your server imported an earlier checkout, remove the trailing `/newsapi` from its import path.

To develop against a local checkout, add this directive to your server's `go.mod` before running `go get`. Adjust the path relative to your server's `go.mod`.

```go
replace github.com/the-5agar/GoNewsAPI => ../NewsAPI
```

Load your [News API key](https://newsapi.org/register) from server configuration, such as the `NEWSAPI_KEY` environment variable. Create one client at startup, share it across handlers, and call `CloseIdleConnections` during shutdown. In each handler, pass `r.Context()` so the upstream call follows the incoming request's cancellation and deadline.

```go
package server

import (
	"encoding/json"
	"log"
	"net/http"

	"github.com/the-5agar/GoNewsAPI"
)

func registerNewsRoutes(mux *http.ServeMux, client *newsapi.Client) {
	mux.HandleFunc("GET /news/headlines", func(w http.ResponseWriter, r *http.Request) {
		result, err := client.TopHeadlines.Get(r.Context(), &newsapi.TopHeadlinesParams{
			Country:  newsapi.CountryUnitedStates,
			Category: newsapi.CategoryTechnology,
			PageSize: 10,
		})
		if err != nil {
			log.Printf("load headlines: %v", err)
			http.Error(w, "Could not load headlines", http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(result); err != nil {
			log.Printf("write headlines: %v", err)
		}
	})
}
```

At startup, create the client with `client := newsapi.NewClient(apiKey)` and pass it to `registerNewsRoutes(mux, client)`.

## Usage reference

The examples below use a shared `client` and a request context named `ctx`. Every method returns a typed response and an error. Check the error before reading the response.

### Search articles

```go
page, err := client.Everything.Search(ctx, &newsapi.EverythingParams{
	Query:    "renewable energy",
	SearchIn: []newsapi.SearchField{newsapi.SearchFieldTitle, newsapi.SearchFieldDescription},
	Language: newsapi.LanguageEnglish,
	SortBy:   newsapi.SortByPublishedAt,
	Page:     1,
	PageSize: 20,
})
```

`Query` accepts keywords, quoted phrases, and Boolean operators. Use `Sources`, `Domains`, and `ExcludeDomains` to narrow publishers. `From` and `To` are `time.Time` values sent in UTC. The response contains `Articles` and `TotalResults`. [Everything endpoint](https://newsapi.org/docs/endpoints/everything)

### Get top headlines

```go
page, err := client.TopHeadlines.Get(ctx, &newsapi.TopHeadlinesParams{
	Country:  newsapi.CountryUnitedStates,
	Category: newsapi.CategoryTechnology,
	PageSize: 10,
})
```

Supply at least one of `Country`, `Sources`, or `Query`. Use `Category` with a country, or use `Sources` with publisher IDs. The API rejects requests that combine `Sources` with `Country` or `Category`. The response contains `Articles` and `TotalResults`. [Top headlines endpoint](https://newsapi.org/docs/endpoints/top-headlines)

Both article methods fetch one page per call. `Page` starts at 1 and `PageSize` supports up to 100 articles. Read `TotalResults` to estimate how many pages are available, and stop on an empty page. The number of pages and the searchable date range also depend on your News API plan. [Pricing and limits](https://newsapi.org/pricing)

### Discover publishers

```go
directory, err := client.Sources.List(ctx, &newsapi.SourcesParams{
	Language: newsapi.LanguageEnglish,
	Category: newsapi.CategoryTechnology,
})
```

Pass `nil` to list all available publishers or set any of `Country`, `Language`, and `Category`. Each entry in `directory.Sources` contains an `ID` you can pass in the `Sources` field of either article request. [Sources endpoint](https://newsapi.org/docs/endpoints/sources)

### Configure the client

| Option | Purpose |
| --- | --- |
| `WithTimeout(d)` | Set the HTTP client timeout. The default client uses 15 seconds, including retries. |
| `WithMaxRetries(n)` | Set the number of retries after a transient failure. The default is three, and zero disables retries. |
| `WithHTTPClient(hc)` | Use a copy of a configured HTTP client. Redirects are disabled by default, and a custom policy can allow redirects within the original scheme and host. |
| `WithBaseURL(url)` | Override the endpoint root, including `/v2`, for a test server or proxy. |
| `WithUserAgent(value)` | Set the outgoing User-Agent header. |
| `WithLogger(logger)` | Enable SDK request and retry logging. |

### Handle errors

The SDK authenticates with the `X-Api-Key` header. Inspect API failures with `errors.As` and a `*newsapi.APIError` to read `StatusCode`, `Code`, `Message`, and `RetryAfter`. Use `errors.Is` for `context.Canceled` or `context.DeadlineExceeded`. Helpers such as `newsapi.IsRateLimited(err)` and `newsapi.IsUnauthorized(err)` are available when you only need to classify a failure. [News API error codes](https://newsapi.org/docs/errors)

## Develop

The module root contains the SDK, tests, and runnable Go examples. The tests require no News API key.

```sh
go doc .
go build ./...
go test -race ./...
go vet ./...
```
