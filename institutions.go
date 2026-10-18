package gocardless

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// ListInstitutions returns available banking institutions for the given ISO 3166 country code (e.g., "ES").
func (c *Client) ListInstitutions(ctx context.Context, country string) ([]Institution, RateLimitHeaders, error) {
	if country == "" {
		country = "ES"
	}
	path := fmt.Sprintf("/institutions/?country=%s", url.QueryEscape(country))
	var institutions []Institution
	rl, err := c.do(ctx, http.MethodGet, path, nil, &institutions)
	if err != nil {
		return nil, rl, err
	}
	return institutions, rl, nil
}
