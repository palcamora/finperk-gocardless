package gocardless

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// CreateRequisition initiates a new bank connection requisition and returns the hosted consent link.
func (c *Client) CreateRequisition(ctx context.Context, req RequisitionRequest) (*Requisition, RateLimitHeaders, error) {
	var requisition Requisition
	rl, err := c.do(ctx, http.MethodPost, "/requisitions/", req, &requisition)
	if err != nil {
		return nil, rl, err
	}
	return &requisition, rl, nil
}

// GetRequisition retrieves requisition details including the linked accounts[] array.
// If requisitionID is a callback reference (?ref=...) rather than the requisition UUID,
// it falls back to searching recent requisitions by Reference.
func (c *Client) GetRequisition(ctx context.Context, requisitionID string) (*Requisition, RateLimitHeaders, error) {
	path := fmt.Sprintf("/requisitions/%s/", url.PathEscape(requisitionID))
	var requisition Requisition
	rl, err := c.do(ctx, http.MethodGet, path, nil, &requisition)
	if err == nil {
		return &requisition, rl, nil
	}

	var listResp RequisitionsListResponse
	if listRL, listErr := c.do(ctx, http.MethodGet, "/requisitions/?limit=50", nil, &listResp); listErr == nil {
		for i := range listResp.Results {
			r := &listResp.Results[i]
			if r.ID == requisitionID || (r.Reference != "" && r.Reference == requisitionID) {
				return r, listRL, nil
			}
		}
	}
	return nil, rl, err
}

// DeleteRequisition revokes and deletes a requisition in GoCardless.
func (c *Client) DeleteRequisition(ctx context.Context, requisitionID string) (RateLimitHeaders, error) {
	path := fmt.Sprintf("/requisitions/%s/", url.PathEscape(requisitionID))
	return c.do(ctx, http.MethodDelete, path, nil, nil)
}
