package newsapi

import (
	"context"
	"net/url"
)

// TopHeadlinesService handles the top-headlines endpoint, which returns live
// top and breaking headlines for a country, a category in a country, specific
// sources, or a search query. Use [Client.TopHeadlines] to access it.
type TopHeadlinesService struct {
	client *Client
}

// TopHeadlinesParams are the parameters of [TopHeadlinesService.Get].
//
// The zero value of every field means "do not send the parameter". The API
// requires at least one of Query, Sources or Country, and Sources cannot be
// combined with Country or Category; a request that breaks either rule fails
// with an [APIError].
type TopHeadlinesParams struct {
	// Country is the country to get headlines for.
	Country Country

	// Category is the category to get headlines for.
	Category Category

	// Sources are identifiers of the sources or blogs to get headlines from.
	// Use [SourcesService.List] to discover them.
	Sources []string

	// Query is the keywords or phrase to search for.
	Query string

	// PageSize is the number of results per page, at most 100.
	PageSize int

	// Page is the 1-based number of the page to return.
	Page int
}

// Get returns top headlines matching params, as one page of an
// [ArticlesResponse].
func (s *TopHeadlinesService) Get(ctx context.Context, params *TopHeadlinesParams) (*ArticlesResponse, error) {
	var query url.Values
	if params != nil {
		query = params.values()
	}
	return get[ArticlesResponse](ctx, s.client, pathTopHeadlines, query)
}

func (p *TopHeadlinesParams) values() url.Values {
	v := url.Values{}
	setString(v, "country", p.Country)
	setString(v, "category", p.Category)
	setCSV(v, "sources", p.Sources)
	setString(v, "q", p.Query)
	setInt(v, "pageSize", p.PageSize)
	setInt(v, "page", p.Page)
	return v
}
