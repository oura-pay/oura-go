# oura-go

Official Oura payment gateway SDK for Go (1.21+). **Zero third-party
dependencies** (stdlib only). Server-side — holds your secret key.

```bash
go get github.com/oura-pay/oura-go
```

## Accept a payment

```go
import oura "github.com/oura-pay/oura-go"

client, err := oura.NewClient(os.Getenv("OURA_SECRET_KEY"))
if err != nil {
    log.Fatal(err)
}

payment, err := client.Payments.Create(oura.CreateParams{
    Amount:    1000,                         // paisa -> NPR 10.00
    Methods:   []string{"esewa", "khalti"},
    ReturnURL: "https://shop.example.com/return",
}, "") // empty idempotency key -> auto UUID

checkoutURL := payment["checkout_url"].(string) // Oura's hosted checkout
```

For dev: `oura.NewClient(key, oura.WithBaseURL("http://localhost:8080"))`.

Other calls: `client.Payments.Retrieve(id)`, `client.Payments.List(20, "")`,
`client.Payments.Cancel(id)`, `client.Balance()`.

## Verify webhooks

```go
func handler(w http.ResponseWriter, r *http.Request) {
    raw, _ := io.ReadAll(r.Body)
    event, err := oura.ConstructEvent(
        string(raw),                      // RAW body
        r.Header.Get("X-Oura-Signature"),
        os.Getenv("OURA_WEBHOOK_SECRET"),
        oura.DefaultToleranceSeconds,
    )
    if err != nil {
        w.WriteHeader(http.StatusBadRequest)
        return
    }
    if event.Type == "payment.succeeded" {
        // fulfil — event.Data["payment_id"]
    }
    w.WriteHeader(http.StatusOK)
}
```

`oura.VerifyWebhook(raw, header, secret, 300)` returns a bool. Both use
`crypto/subtle.ConstantTimeCompare` and reject stale timestamps.

## Errors

Errors are `*oura.Error` with `Code`, `Message`, and `Status` fields:

```go
var oerr *oura.Error
if errors.As(err, &oerr) {
    log.Printf("%s %d: %s", oerr.Code, oerr.Status, oerr.Message)
}
```

## Test

```bash
go test ./...
```
