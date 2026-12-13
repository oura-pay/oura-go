package oura

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// DefaultToleranceSeconds is the replay window for webhook timestamps.
const DefaultToleranceSeconds int64 = 300

// Event is a verified webhook event. Type is one of payment.succeeded, payment.failed,
// payment.expired, payment.cancelled. Data holds payment_id, status, amount, currency, method
// and reference.
type Event struct {
	ID        string         `json:"id"`
	Type      string         `json:"type"`
	Livemode  bool           `json:"livemode"`
	Account   string         `json:"account,omitempty"`
	Data      map[string]any `json:"data"`
	CreatedAt string         `json:"created_at"`
}

// VerifyWebhook returns true only if the signature is valid AND fresh. It uses a
// constant-time comparison and rejects timestamps outside the tolerance window.
// Fails closed. payload must be the raw request body.
func VerifyWebhook(payload, signatureHeader, secret string, toleranceSeconds int64) bool {
	if payload == "" || signatureHeader == "" || secret == "" {
		return false
	}

	// t=<unix>,v1=<hex>[,v1=<hex>...]: one v1 per secret while a secret is being rotated.
	var tsStr string
	var presented []string
	for _, segment := range strings.Split(signatureHeader, ",") {
		kv := strings.SplitN(segment, "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch strings.TrimSpace(kv[0]) {
		case "t":
			tsStr = strings.TrimSpace(kv[1])
		case "v1":
			if v := strings.TrimSpace(kv[1]); v != "" {
				presented = append(presented, v)
			}
		}
	}

	if tsStr == "" || len(presented) == 0 {
		return false
	}

	timestamp, err := strconv.ParseInt(tsStr, 10, 64)
	if err != nil || timestamp == 0 {
		return false
	}

	now := time.Now().Unix()
	if abs(now-timestamp) > toleranceSeconds {
		return false
	}

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(timestamp, 10) + "." + payload))
	expected := hex.EncodeToString(mac.Sum(nil))

	for _, sig := range presented {
		if subtle.ConstantTimeCompare([]byte(expected), []byte(sig)) == 1 {
			return true
		}
	}
	return false
}

// ConstructEvent verifies a webhook and unmarshals it. Returns an *Error on
// verification failure.
func ConstructEvent(payload, signatureHeader, secret string, toleranceSeconds int64) (*Event, error) {
	if !VerifyWebhook(payload, signatureHeader, secret, toleranceSeconds) {
		return nil, &Error{Code: "INVALID_SIGNATURE", Message: "Webhook signature verification failed", Status: 400}
	}
	var event Event
	if err := json.Unmarshal([]byte(payload), &event); err != nil {
		return nil, &Error{Code: "INTERNAL", Message: "Failed to parse webhook payload", Status: 400}
	}
	return &event, nil
}

func abs(x int64) int64 {
	if x < 0 {
		return -x
	}
	return x
}
