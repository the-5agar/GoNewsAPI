package newsapi_test

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/the-5agar/GoNewsAPI"
)

func newExampleServer(body string) (*newsapi.Client, func()) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, body)
	}))
	client := newsapi.NewClient("YOUR_API_KEY", newsapi.WithBaseURL(srv.URL+"/v2"))
	return client, srv.Close
}

func ExampleTopHeadlinesService_Get() {
	client, closeServer := newExampleServer(`{
	  "status": "ok",
	  "totalResults": 2,
	  "articles": [
	    {"source": {"id": "bbc-news", "name": "BBC News"}, "title": "Markets rally", "url": "https://example.com/1", "publishedAt": "2026-12-25T09:00:00Z"},
	    {"source": {"id": "the-verge", "name": "The Verge"}, "title": "New phone announced", "url": "https://example.com/2", "publishedAt": "2026-12-25T10:00:00Z"}
	  ]
	}`)
	defer closeServer()

	res, err := client.TopHeadlines.Get(context.Background(), &newsapi.TopHeadlinesParams{
		Country:  newsapi.CountryUnitedStates,
		Category: newsapi.CategoryBusiness,
		PageSize: 2,
	})
	if err != nil {
		log.Fatal(err)
	}
	for _, article := range res.Articles {
		fmt.Printf("%s: %s (%s)\n", article.Source.Name, article.Title, article.PublishedAt.Format(time.DateOnly))
	}
	fmt.Println(res.TotalResults, "results in total")
	// Output:
	// BBC News: Markets rally (2026-12-25)
	// The Verge: New phone announced (2026-12-25)
	// 2 results in total
}

func ExampleEverythingService_Search() {
	client, closeServer := newExampleServer(`{
	  "status": "ok",
	  "totalResults": 1,
	  "articles": [
	    {"source": {"id": "techcrunch", "name": "TechCrunch"}, "title": "Startup raises funding", "url": "https://example.com/1", "publishedAt": "2026-12-25T09:00:00Z"}
	  ]
	}`)
	defer closeServer()

	res, err := client.Everything.Search(context.Background(), &newsapi.EverythingParams{
		Query:    `"artificial intelligence" AND startups`,
		Language: newsapi.LanguageEnglish,
		SortBy:   newsapi.SortByPublishedAt,
		From:     time.Date(2026, time.December, 24, 0, 0, 0, 0, time.UTC),
		PageSize: 25,
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(len(res.Articles), "article:", res.Articles[0].Title)
	// Output:
	// 1 article: Startup raises funding
}

func ExampleSourcesService_List() {
	client, closeServer := newExampleServer(`{
	  "status": "ok",
	  "sources": [
	    {"id": "ars-technica", "name": "Ars Technica", "category": "technology", "language": "en", "country": "us"}
	  ]
	}`)
	defer closeServer()

	res, err := client.Sources.List(context.Background(), &newsapi.SourcesParams{
		Category: newsapi.CategoryTechnology,
	})
	if err != nil {
		log.Fatal(err)
	}
	for _, source := range res.Sources {
		fmt.Println(source.ID, source.Name)
	}
	// Output:
	// ars-technica Ars Technica
}

func ExampleIsRateLimited() {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(http.StatusTooManyRequests)
		fmt.Fprint(w, `{"status":"error","code":"rateLimited","message":"You have made too many requests recently."}`)
	}))
	defer srv.Close()

	client := newsapi.NewClient("YOUR_API_KEY", newsapi.WithBaseURL(srv.URL+"/v2"), newsapi.WithMaxRetries(0))

	_, err := client.Sources.List(context.Background(), nil)

	var apiErr *newsapi.APIError
	if errors.As(err, &apiErr) {
		switch {
		case newsapi.IsRateLimited(err):
			fmt.Printf("rate limited (HTTP %d); retry after %s\n", apiErr.StatusCode, apiErr.RetryAfter)
		default:
			fmt.Println("request failed:", apiErr.Code)
		}
	}
	// Output:
	// rate limited (HTTP 429); retry after 30s
}
