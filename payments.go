package oura

import (
	"net/url"
	"strconv"
)

// Payments is the payments resource.
type Payments struct {
	client *Client
}

// CreateParams are the fields for creating a payment. Amount is in paisa.
type CreateParams struct {
	Amount      int64          `json:"amount"`
	Currency    string         `json:"currency,omitempty"`
	Methods     []string       `json:"methods"`
	Reference   string         `json:"reference,omitempty"`
	Description string         `json:"description,omitempty"`
	Metadata    map[string]any `json:"metadata,omitempty"`
	ReturnURL   string         `json:"return_url,omitempty"`
}

// Create makes a payment. If idempotencyKey is empty, a UUID is generated.
func (p *Payments) Create(params CreateParams, idempotencyKey string) (map[string]any, error) {
	if idempotencyKey == "" {
		idempotencyKey = newIdempotencyKey()
	}
	return p.client.request("POST", "/v1/payments", "", params, idempotencyKey)
}

// Retrieve fetches a payment by id.
func (p *Payments) Retrieve(id string) (map[string]any, error) {
	return p.client.request("GET", "/v1/payments/"+url.PathEscape(id), "", nil, "")
}

// List returns a page of payments. Pass limit=0 / startingAfter="" to omit.
func (p *Payments) List(limit int, startingAfter string) (map[string]any, error) {
	q := url.Values{}
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	if startingAfter != "" {
		q.Set("starting_after", startingAfter)
	}
	return p.client.request("GET", "/v1/payments", q.Encode(), nil, "")
}

// Cancel cancels a created or pending payment.
func (p *Payments) Cancel(id string) (map[string]any, error) {
	return p.client.request("POST", "/v1/payments/"+url.PathEscape(id)+"/cancel", "", nil, "")
}
