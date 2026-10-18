package gocardless

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// GetBalances retrieves current balances for a GoCardless account.
func (c *Client) GetBalances(ctx context.Context, accountID string) ([]Balance, RateLimitHeaders, error) {
	path := fmt.Sprintf("/accounts/%s/balances/", url.PathEscape(accountID))
	var resp BalancesResponse
	rl, err := c.do(ctx, http.MethodGet, path, nil, &resp)
	if err != nil {
		return nil, rl, err
	}
	return resp.Balances, rl, nil
}
