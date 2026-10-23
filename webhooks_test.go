package oura

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"
	"time"
)

const testSecret = "whsec_test_secret_key_123456789"

func sign(payload string, ts int64) string {
	mac := hmac.New(sha256.New, []byte(testSecret))
	mac.Write([]byte(fmt.Sprintf("%d.%s", ts, payload)))
	return fmt.Sprintf("t=%d,v1=%s", ts, hex.EncodeToString(mac.Sum(nil)))
}

func TestVerifyAcceptsFresh(t *testing.T) {
	p := `{"id":"evt_1"}`
	now := time.Now().Unix()
	if !VerifyWebhook(p, sign(p, now), testSecret, DefaultToleranceSeconds) {
		t.Fatal("expected valid signature to verify")
	}
}

func TestVerifyRejects(t *testing.T) {
	now := time.Now().Unix()
	cases := []struct {
		name    string
		payload string
		header  string
		secret  string
	}{
		{"tampered", `{"id":"evt_1"} `, sign(`{"id":"evt_1"}`, now), testSecret},
		{"wrong secret", "{}", sign("{}", now), "wrong"},
		{"expired", "{}", sign("{}", now-600), testSecret},
		{"malformed", "{}", "garbage", testSecret},
		{"empty header", "{}", "", testSecret},
	}
	for _, c := range cases {
		if VerifyWebhook(c.payload, c.header, c.secret, DefaultToleranceSeconds) {
			t.Errorf("case %q: expected verification to fail", c.name)
		}
	}
}

func TestConstructEvent(t *testing.T) {
	p := `{"id":"evt_9","type":"payment.failed"}`
	now := time.Now().Unix()
	event, err := ConstructEvent(p, sign(p, now), testSecret, DefaultToleranceSeconds)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if event.ID != "evt_9" || event.Type != "payment.failed" {
		t.Fatalf("unexpected event: %+v", event)
	}

	if _, err := ConstructEvent("{}", "t=1,v1=deadbeef", testSecret, DefaultToleranceSeconds); err == nil {
		t.Fatal("expected error on bad signature")
	}
}

func TestIdempotencyKeyUnique(t *testing.T) {
	if newIdempotencyKey() == newIdempotencyKey() {
		t.Fatal("idempotency keys must be unique")
	}
}
