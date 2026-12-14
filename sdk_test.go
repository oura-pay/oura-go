package oura

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

func signWith(secret, payload string, ts int64) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(fmt.Sprintf("%d.%s", ts, payload)))
	return hex.EncodeToString(mac.Sum(nil))
}

func TestVerifyAcceptsAnyV1DuringRotation(t *testing.T) {
	ts := time.Now().Unix()
	p := `{"id":"evt_2"}`
	good, other := signWith(testSecret, p, ts), signWith("whsec_other", p, ts)
	if !VerifyWebhook(p, fmt.Sprintf("t=%d,v1=%s,v1=%s", ts, other, good), testSecret, DefaultToleranceSeconds) {
		t.Fatal("other then good should verify")
	}
	if !VerifyWebhook(p, fmt.Sprintf("t=%d,v1=%s,v1=%s", ts, good, other), testSecret, DefaultToleranceSeconds) {
		t.Fatal("good then other should verify")
	}
	if VerifyWebhook(p, fmt.Sprintf("t=%d,v1=%s", ts, other), testSecret, DefaultToleranceSeconds) {
		t.Fatal("no match must fail")
	}
}

func signedReturn(over map[string]string) url.Values {
	p := map[string]string{"payment_id": "pay_1", "status": "succeeded", "amount": "12550", "currency": "NPR",
		"method": "esewa", "reference": "order_42", "timestamp": strconv.FormatInt(time.Now().Unix(), 10)}
	for k, v := range over {
		p[k] = v
	}
	vals := url.Values{}
	parts := []string{}
	for _, k := range returnFields {
		parts = append(parts, p[k])
		if p[k] != "" {
			vals.Set(k, p[k])
		}
	}
	mac := hmac.New(sha256.New, []byte(testSecret))
	mac.Write([]byte(strings.Join(parts, "|")))
	vals.Set("signature", hex.EncodeToString(mac.Sum(nil)))
	return vals
}

func TestVerifyReturn(t *testing.T) {
	tol := DefaultReturnToleranceSeconds
	if !VerifyReturn(signedReturn(nil), testSecret, tol) {
		t.Fatal("fresh return should verify")
	}
	if !VerifyReturn(signedReturn(map[string]string{"method": "", "reference": ""}), testSecret, tol) {
		t.Fatal("missing method/reference sign as empty")
	}
	changed := signedReturn(nil)
	changed.Set("status", "failed")
	if VerifyReturn(changed, testSecret, tol) {
		t.Fatal("changed status must fail")
	}
	if VerifyReturn(signedReturn(nil), "whsec_wrong", tol) {
		t.Fatal("wrong secret must fail")
	}
	if VerifyReturn(signedReturn(map[string]string{"timestamp": strconv.FormatInt(time.Now().Unix()-3600, 10)}), testSecret, tol) {
		t.Fatal("old timestamp must fail")
	}
	repeated := signedReturn(nil)
	repeated.Add("status", "succeeded")
	if VerifyReturn(repeated, testSecret, tol) {
		t.Fatal("repeated parameter must fail")
	}
}

type seen struct {
	method, path, body string
	header             http.Header
}

func fakeAPI(t *testing.T, replies ...func(w http.ResponseWriter)) (*Client, *[]seen) {
	t.Helper()
	backoffUnit = time.Millisecond
	var log []seen
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		log = append(log, seen{r.Method, r.URL.RequestURI(), string(b), r.Header})
		w.Header().Set("Content-Type", "application/json")
		i := n
		if i >= len(replies) {
			i = len(replies) - 1
		}
		n++
		replies[i](w)
	}))
	t.Cleanup(srv.Close)
	c, err := NewClient("sk_test_abc", WithBaseURL(strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)))
	if err != nil {
		t.Fatal(err)
	}
	return c, &log
}

func reply(status int, body any) func(w http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}
}

func TestCreateSendsKeyIdempotencyAndBody(t *testing.T) {
	c, log := fakeAPI(t, reply(201, map[string]any{"id": "pay_1"}))
	p, err := c.Payments.Create(CreateParams{Amount: 5000, Methods: []string{"esewa"}, ExpiresIn: 600}, "order-1")
	if err != nil || p["id"] != "pay_1" {
		t.Fatalf("create: %v %v", p, err)
	}
	r := (*log)[0]
	if r.method != "POST" || r.path != "/v1/payments" || r.header.Get("Authorization") != "Bearer sk_test_abc" || r.header.Get("Idempotency-Key") != "order-1" {
		t.Fatalf("request: %+v", r)
	}
	if !strings.HasPrefix(r.header.Get("User-Agent"), "ourapayment-go/") {
		t.Fatal("user agent")
	}
	if r.body != `{"amount":5000,"methods":["esewa"],"expires_in":600}` {
		t.Fatalf("body: %s", r.body)
	}
}

func TestErrorsCarryCodeStatusRequestID(t *testing.T) {
	c, _ := fakeAPI(t, func(w http.ResponseWriter) {
		w.Header().Set("X-Request-Id", "req_9")
		reply(400, map[string]any{"error": map[string]any{"code": "VALIDATION_ERROR", "message": "bad"}})(w)
	})
	_, err := c.Payments.Retrieve("pay_x")
	e, ok := err.(*Error)
	if !ok || e.Code != "VALIDATION_ERROR" || e.Status != 400 || e.RequestID != "req_9" {
		t.Fatalf("error: %#v", err)
	}
}

func TestGetRetriedCancelNot(t *testing.T) {
	c, log := fakeAPI(t, reply(503, map[string]any{}), reply(200, map[string]any{"data": []any{}, "has_more": false}))
	page, err := c.Payments.List(5, "")
	if err != nil || page["has_more"] != false || len(*log) != 2 || (*log)[1].path != "/v1/payments?limit=5" {
		t.Fatalf("list: %v %v %d", page, err, len(*log))
	}
	c2, log2 := fakeAPI(t, reply(503, map[string]any{}))
	if _, err := c2.Payments.Cancel("pay_1"); err == nil || len(*log2) != 1 {
		t.Fatalf("cancel must not be retried: %v %d", err, len(*log2))
	}
}

func TestRefunds(t *testing.T) {
	c, log := fakeAPI(t, reply(201, map[string]any{"id": "rf_1"}), reply(200, map[string]any{"data": []any{}}))
	rf, err := c.Refunds.Create("pay_1", RefundParams{Amount: 1000, Reason: "damaged"}, "")
	r := (*log)[0]
	if err != nil || rf["id"] != "rf_1" || r.path != "/v1/payments/pay_1/refunds" || len(r.header.Get("Idempotency-Key")) < 8 || r.body != `{"amount":1000,"reason":"damaged"}` {
		t.Fatalf("refund: %v %v %+v", rf, err, r)
	}
	if _, err := c.Refunds.List("pay_1"); err != nil {
		t.Fatal(err)
	}
}

func TestBaseURLRules(t *testing.T) {
	c, err := NewClient("sk_test_abc")
	if err != nil || c.baseURL != "https://api.ourapayment.com" {
		t.Fatal("default base URL")
	}
	if _, err := NewClient("sk_test_abc", WithBaseURL("http://api.example.com")); err == nil {
		t.Fatal("plain http must be refused")
	}
}
