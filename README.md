# oura-go

Go SDK for [OuraPayment](https://ourapayment.com): take eSewa, Khalti and Fonepay payments in Nepal with one
integration. Server-side only: it holds your secret key. Standard library only.

```bash
go get github.com/oura-pay/oura-go
```

Needs Go 1.21 or later.

## Take a payment

```go
import oura "github.com/oura-pay/oura-go"

client, err := oura.NewClient(os.Getenv("OURA_SECRET_KEY")) // sk_test_... or sk_live_...

payment, err := client.Payments.Create(oura.CreateParams{
	Amount:    125050, // paisa: NPR 1,250.50
	Methods:   []string{"esewa", "khalti", "fonepay"},
	Reference: "order_1234",
	ReturnURL: "https://shop.example.com/oura/return",
}, "order_1234") // Idempotency-Key: "" generates one; your order ID makes a retry return the same payment

http.Redirect(w, r, payment["checkout_url"].(string), http.StatusSeeOther)
```

Checkout shows only the methods your account can take right now. Through `khalti` the customer can also pay
with connectIPS, mobile banking or a card.

Other calls:

```go
client.Payments.Retrieve("pay_...")
client.Payments.List(20, "pay_...") // {"data": [...], "has_more": bool}
client.Payments.Cancel("pay_...")   // only while not paid

client.Refunds.Create("pay_...", oura.RefundParams{Amount: 5000, Reason: "damaged item"}, "")
client.Refunds.List("pay_...")      // {"data": [...]}
```

## Confirm the payment with the webhook

The webhook is the reliable confirmation: it arrives even if the customer closes the browser. Verify it
against the **raw** request body.

```go
func ouraWebhook(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	event, err := oura.ConstructEvent(string(body), r.Header.Get("X-Oura-Signature"), os.Getenv("OURA_WEBHOOK_SECRET"), oura.DefaultToleranceSeconds)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if event.Type == "payment.succeeded" {
		// Mark the order event.Data["reference"] as paid, once. Check event.Data["amount"].
	}
	w.WriteHeader(http.StatusOK)
}
```

Event types: `payment.succeeded`, `payment.failed`, `payment.expired`, `payment.cancelled`, and for refunds
`refund.succeeded`, `refund.failed` and `refund.manual_required` (eSewa and Fonepay: finish it in their portal).

## Check the return URL

When the customer comes back, OuraPayment adds signed parameters to your `return_url`. Check them before you
show "paid", and find the order by `payment_id` or `reference`, never by a parameter you added yourself.

```go
if !oura.VerifyReturn(r.URL.Query(), os.Getenv("OURA_WEBHOOK_SECRET"), oura.DefaultReturnToleranceSeconds) {
	http.Error(w, "Invalid return", http.StatusBadRequest)
	return
}
// r.URL.Query().Get("status") is now trustworthy for display. The webhook still marks the order paid.
```

## Errors

Every failed call returns an `*oura.Error` with `Code` (for example `VALIDATION_ERROR`, `UNAUTHORIZED`,
`CONFLICT`, `RATE_LIMITED`), `Status`, `Message` and `RequestID`. Reads and calls with an Idempotency-Key are
retried twice on network errors, 429 and 5xx.

```go
oura.NewClient(key, oura.WithBaseURL("https://api.ourapayment.com"), oura.WithMaxRetries(2), oura.WithHTTPClient(&http.Client{Timeout: 30 * time.Second}))
```

## Development

```bash
go vet ./... && go test ./...
```

## Links

* Docs: <https://docs.ourapayment.com/sdks/go/>
* API reference: <https://docs.ourapayment.com/api/>
* Report a security issue: security@ourapayment.com

MIT licensed. Contributions are welcome.
