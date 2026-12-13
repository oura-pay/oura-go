package oura

import (
	"net/url"
	"strconv"
)

// Payments is the payments resource.
type Payments struct {
	client *Client
}

// CreateParams are the fields for creating a payment. Amount is in paisa (100 = NPR 1).
// Methods: "esewa", "khalti", "fonepay" (connectIPS, mobile banking and cards come through khalti).
// Checkout shows only the ones the account can take right now.
type CreateParams struct {
	Amount      int64          `json:"amount"`
	Currency    string         `json:"currency,omitempty"`
	Methods     []string       `json:"methods"`
	Reference   string         `json:"reference,omitempty"`
	Description string         `json:"description,omitempty"`
	Metadata    map[string]any `json:"metadata,omitempty"`
	ReturnURL   string         `json:"return_url,omitempty"`
	// ExpiresIn is the lifetime in seconds, 300 to 1800 (the default). 0 means the default.
	ExpiresIn int `json:"expires_in,omitempty"`
}

// Create makes a payment; send the customer to its "checkout_url". If idempotencyKey is
// empty, a random one is generated (pass your order ID to make a retry return the same payment).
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

// List returns one page: {"data": [...], "has_more": bool}. Pass limit=0 / startingAfter="" to
// omit; pass the last ID as startingAfter for the next page.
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
