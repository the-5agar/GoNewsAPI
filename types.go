package newsapi

import "time"

// ArticlesResponse is the response of the [Client.Everything] and
// [Client.TopHeadlines] endpoints: one page of articles matching a request.
type ArticlesResponse struct {
	// Status is "ok" for a successful response.
	Status string `json:"status"`
	// TotalResults is the total number of results available for the request,
	// across all pages.
	TotalResults int `json:"totalResults"`
	// Articles are the results on the requested page.
	Articles []Article `json:"articles"`
}

// Article is a news article or blog post.
//
// The API represents missing values as JSON null, which decode to the zero
// value of the corresponding field.
type Article struct {
	// Source is the publication the article comes from. Its ID is empty
	// when the API does not identify the publisher.
	Source      ArticleSource `json:"source"`
	Author      string        `json:"author"`
	Title       string        `json:"title"`
	Description string        `json:"description"`
	URL         string        `json:"url"`
	URLToImage  string        `json:"urlToImage"`
	PublishedAt time.Time     `json:"publishedAt"`
	// Content is the unformatted content of the article, truncated to 200
	// characters by the API.
	Content string `json:"content"`
}

// ArticleSource identifies the publication an [Article] comes from.
type ArticleSource struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// SourcesResponse is the response of the [Client.Sources] endpoint.
type SourcesResponse struct {
	// Status is "ok" for a successful response.
	Status string `json:"status"`
	// Sources are the news publishers and blogs matching the request.
	Sources []Source `json:"sources"`
}

// Source is a news publisher or blog available on the API.
type Source struct {
	// ID identifies the source in the sources parameter of other endpoints.
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	URL         string `json:"url"`
	Category    string `json:"category"`
	Language    string `json:"language"`
	Country     string `json:"country"`
}
