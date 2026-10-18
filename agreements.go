package gocardless

import (
	"context"
	"net/http"
)

// CreateEndUserAgreement creates an optional GoCardless end-user agreement.
func (c *Client) CreateEndUserAgreement(ctx context.Context, req AgreementRequest) (*Agreement, RateLimitHeaders, error) {
	var agreement Agreement
	rl, err := c.do(ctx, http.MethodPost, "/agreements/enduser/", req, &agreement)
	if err != nil {
		return nil, rl, err
	}
	return &agreement, rl, nil
}
