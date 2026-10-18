package gocardless

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// GetAccountMetadata retrieves top-level metadata (IBAN, status, owner_name) for a GoCardless account.
func (c *Client) GetAccountMetadata(ctx context.Context, accountID string) (*AccountMetadata, RateLimitHeaders, error) {
	path := fmt.Sprintf("/accounts/%s/", url.PathEscape(accountID))
	var meta AccountMetadata
	rl, err := c.do(ctx, http.MethodGet, path, nil, &meta)
	if err != nil {
		return nil, rl, err
	}
	return &meta, rl, nil
}

// GetAccountDetails retrieves detailed account attributes (IBAN, currency, product, displayName).
// Note: Called only during initial connection or 90-day reconnection to conserve daily rate limits.
func (c *Client) GetAccountDetails(ctx context.Context, accountID string) (*AccountDetails, RateLimitHeaders, error) {
	path := fmt.Sprintf("/accounts/%s/details/", url.PathEscape(accountID))
	var resp AccountDetailsResponse
	rl, err := c.do(ctx, http.MethodGet, path, nil, &resp)
	if err != nil {
		return nil, rl, err
	}
	return &resp.Account, rl, nil
}
