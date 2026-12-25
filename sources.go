package newsapi

import (
	"context"
	"net/url"
)

// SourcesService handles the sources endpoint, which lists the news
// publishers and blogs that the top-headlines endpoint covers. Use
// [Client.Sources] to access it.
type SourcesService struct {
	client *Client
}

// SourcesParams are the filters of [SourcesService.List]. The zero value of
// every field means "do not filter", so a nil *SourcesParams lists all
// sources.
type SourcesParams struct {
	// Category keeps only sources that publish news of this category.
	Category Category

	// Language keeps only sources that publish in this language.
	Language Language

	// Country keeps only sources based in this country.
	Country Country
}

// List returns the sources matching params.
func (s *SourcesService) List(ctx context.Context, params *SourcesParams) (*SourcesResponse, error) {
	var query url.Values
	if params != nil {
		query = params.values()
	}
	return get[SourcesResponse](ctx, s.client, pathSources, query)
}

func (p *SourcesParams) values() url.Values {
	v := url.Values{}
	setString(v, "category", p.Category)
	setString(v, "language", p.Language)
	setString(v, "country", p.Country)
	return v
}
