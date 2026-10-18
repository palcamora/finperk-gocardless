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
func (c *Client) GetRequisition(ctx context.Context, requisitionID string) (*Requisition, RateLimitHeaders, error) {
	path := fmt.Sprintf("/requisitions/%s/", url.PathEscape(requisitionID))
	var requisition Requisition
	rl, err := c.do(ctx, http.MethodGet, path, nil, &requisition)
	if err != nil {
		return nil, rl, err
	}
	return &requisition, rl, nil
}

// DeleteRequisition revokes and deletes a requisition in GoCardless.
func (c *Client) DeleteRequisition(ctx context.Context, requisitionID string) (RateLimitHeaders, error) {
	path := fmt.Sprintf("/requisitions/%s/", url.PathEscape(requisitionID))
	return c.do(ctx, http.MethodDelete, path, nil, nil)
}
