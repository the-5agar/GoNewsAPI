package newsapi

import (
	"context"
	"net/url"
	"time"
)

// EverythingService handles the everything endpoint, which searches for
// articles across all of the API's sources and blogs. Use [Client.Everything]
// to access it.
type EverythingService struct {
	client *Client
}

// EverythingParams are the parameters of [EverythingService.Search].
//
// The zero value of every field means "do not send the parameter", so a nil
// *EverythingParams searches with the API's defaults.
type EverythingParams struct {
	// Query is the keywords or phrases to search for in the title and body of
	// articles. It supports advanced search: surround phrases with double
	// quotes for an exact match, prefix words with "+" to require them or
	// with "-" to exclude them, or combine them with AND, OR, NOT and
	// parentheses. The API limits it to 500 characters.
	Query string

	// SearchIn restricts the search to these article fields. By default all
	// fields are searched.
	SearchIn []SearchField

	// Sources are identifiers of the sources or blogs to search, at most 20.
	// Use [SourcesService.List] to discover them.
	Sources []string

	// Domains restricts the search to these domains, such as
	// "techcrunch.com".
	Domains []string

	// ExcludeDomains removes these domains from the results.
	ExcludeDomains []string

	// From is the oldest article allowed. It is sent in UTC.
	From time.Time

	// To is the newest article allowed. It is sent in UTC.
	To time.Time

	// Language filters articles written in this language.
	Language Language

	// SortBy is the order of the articles. It defaults to [SortByPublishedAt].
	SortBy SortBy

	// PageSize is the number of results per page, at most 100.
	PageSize int

	// Page is the 1-based number of the page to return.
	Page int
}

// Search returns articles matching params, as one page of an
// [ArticlesResponse].
func (s *EverythingService) Search(ctx context.Context, params *EverythingParams) (*ArticlesResponse, error) {
	var query url.Values
	if params != nil {
		query = params.values()
	}
	return get[ArticlesResponse](ctx, s.client, pathEverything, query)
}

func (p *EverythingParams) values() url.Values {
	v := url.Values{}
	setString(v, "q", p.Query)
	setCSV(v, "searchIn", p.SearchIn)
	setCSV(v, "sources", p.Sources)
	setCSV(v, "domains", p.Domains)
	setCSV(v, "excludeDomains", p.ExcludeDomains)
	setTime(v, "from", p.From)
	setTime(v, "to", p.To)
	setString(v, "language", p.Language)
	setString(v, "sortBy", p.SortBy)
	setInt(v, "pageSize", p.PageSize)
	setInt(v, "page", p.Page)
	return v
}
