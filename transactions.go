package gocardless

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// GetTransactions retrieves booked and pending transactions for a GoCardless account.
func (c *Client) GetTransactions(ctx context.Context, accountID, dateFrom, dateTo string) (*TransactionsList, RateLimitHeaders, error) {
	path := fmt.Sprintf("/accounts/%s/transactions/", url.PathEscape(accountID))
	query := url.Values{}
	if dateFrom != "" {
		query.Set("date_from", dateFrom)
	}
	if dateTo != "" {
		query.Set("date_to", dateTo)
	}
	if encoded := query.Encode(); encoded != "" {
		path += "?" + encoded
	}

	var resp TransactionsResponse
	rl, err := c.do(ctx, http.MethodGet, path, nil, &resp)
	if err != nil {
		return nil, rl, err
	}
	return &resp.Transactions, rl, nil
}
