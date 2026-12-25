# GoNewsAPI

A Go SDK for [News API v2](https://newsapi.org/docs). It provides article search, top headlines, and publisher discovery.

## Install

```sh
go get github.com/the-5agar/GoNewsAPI
```

Set your News API key in server configuration, for example with the `NEWSAPI_KEY` environment variable.

## Use from a Go server

Create one client during server startup and reuse it. Pass each handler's request context so canceled requests stop their upstream call.

```go
package server

import (
	"encoding/json"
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
			http.Error(w, "Could not load headlines", http.StatusBadGateway)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	})
}
```

At startup:

```go
client := newsapi.NewClient(apiKey)
defer client.CloseIdleConnections()
registerNewsRoutes(mux, client)
```

## Methods

```go
articles, err := client.Everything.Search(ctx, &newsapi.EverythingParams{
	Query:    "renewable energy",
	Language: newsapi.LanguageEnglish,
	Page:     1,
	PageSize: 20,
})

headlines, err := client.TopHeadlines.Get(ctx, &newsapi.TopHeadlinesParams{
	Country: newsapi.CountryUnitedStates,
	PageSize: 10,
})

sources, err := client.Sources.List(ctx, &newsapi.SourcesParams{
	Language: newsapi.LanguageEnglish,
})
```

Search supports keywords, source IDs, domains, date range, language, and sort order. Headlines support country, category, source IDs, and a query. Source results include IDs that can be used in article requests. Article endpoints return one page per request. `Page` starts at 1 and `PageSize` supports up to 100.

## Options and errors

Configure the client with `newsapi.WithTimeout`, `newsapi.WithMaxRetries`, `newsapi.WithHTTPClient`, `newsapi.WithBaseURL`, `newsapi.WithUserAgent`, or `newsapi.WithLogger`.

Use `errors.As` to inspect `*newsapi.APIError`. Its fields include `StatusCode`, `Code`, `Message`, and `RetryAfter`. Helpers include `newsapi.IsRateLimited` and `newsapi.IsUnauthorized`.

## Development

```sh
go build ./...
go test ./...
go vet ./...
```
