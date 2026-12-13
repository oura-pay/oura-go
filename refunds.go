package oura

import "net/url"

// Refunds is the refunds resource.
type Refunds struct {
	client *Client
}

// RefundParams are the fields for a refund. Amount is in paisa, at most what is left to refund.
type RefundParams struct {
	Amount int64  `json:"amount"`
	Reason string `json:"reason,omitempty"`
}

// Create refunds part or all of a succeeded payment. If idempotencyKey is empty, a random one
// is generated so an automatic retry never refunds twice.
func (r *Refunds) Create(paymentID string, params RefundParams, idempotencyKey string) (map[string]any, error) {
	if idempotencyKey == "" {
		idempotencyKey = newIdempotencyKey()
	}
	return r.client.request("POST", "/v1/payments/"+url.PathEscape(paymentID)+"/refunds", "", params, idempotencyKey)
}

// List returns {"data": [...]} with the payment's refunds.
func (r *Refunds) List(paymentID string) (map[string]any, error) {
	return r.client.request("GET", "/v1/payments/"+url.PathEscape(paymentID)+"/refunds", "", nil, "")
}
