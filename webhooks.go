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

// Event is a verified webhook event.
type Event struct {
	ID        string         `json:"id"`
	Type      string         `json:"type"`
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

	var tsStr, presented string
	for _, segment := range strings.Split(signatureHeader, ",") {
		kv := strings.SplitN(segment, "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch strings.TrimSpace(kv[0]) {
		case "t":
			tsStr = strings.TrimSpace(kv[1])
		case "v1":
			presented = strings.TrimSpace(kv[1])
		}
	}

	if tsStr == "" || presented == "" {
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

	return subtle.ConstantTimeCompare([]byte(expected), []byte(presented)) == 1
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
