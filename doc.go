// Package newsapi is a Go client library for the News API v2
// (https://newsapi.org/docs). It is built entirely on the Go standard
// library.
//
// # Usage
//
// Create a client once and reuse it. A Client is immutable after creation and
// safe for concurrent use by multiple goroutines:
//
//	client := newsapi.NewClient(os.Getenv("NEWSAPI_KEY"))
//
//	res, err := client.TopHeadlines.Get(ctx, &newsapi.TopHeadlinesParams{
//		Country:  newsapi.CountryUnitedStates,
//		Category: newsapi.CategoryTechnology,
//	})
//	if err != nil {
//		return err
//	}
//	for _, article := range res.Articles {
//		fmt.Println(article.Title, article.URL)
//	}
//
// # Authentication
//
// The client sends the API key in the X-Api-Key header.
//
// # Errors
//
// When the API responds with a non-success HTTP status, methods return an
// [APIError] pointer. Use errors.As to read its status code, API error code,
// and retry delay. Helpers such as [IsRateLimited] and [IsUnauthorized] can
// classify the error directly.
//
// # Retries
//
// Requests are retried on transient failures with exponential backoff. For
// HTTP 429 and 503 responses, the client uses Retry-After when present and
// returns the response immediately if the delay exceeds the retry backoff
// limit. Use [WithMaxRetries] to change or disable retries.
package newsapi
