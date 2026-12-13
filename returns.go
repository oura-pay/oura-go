package oura

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// DefaultReturnToleranceSeconds is how long a signed return URL stays valid.
const DefaultReturnToleranceSeconds int64 = 600

var returnFields = []string{"payment_id", "status", "amount", "currency", "method", "reference", "timestamp"}

// VerifyReturn checks the signed query parameters OuraPayment adds to your return_url
// (pass r.URL.Query()). The secret is your webhook secret. Only trust "status" when this
// returns true, and still let the webhook mark the order paid. Find the order by payment_id
// or reference, never by a parameter you added yourself.
func VerifyReturn(params url.Values, secret string, toleranceSeconds int64) bool {
	if secret == "" {
		return false
	}
	for _, k := range append(returnFields, "signature") {
		if len(params[k]) > 1 {
			return false
		}
	}
	signature := params.Get("signature")
	timestamp, err := strconv.ParseInt(params.Get("timestamp"), 10, 64)
	if signature == "" || err != nil || timestamp <= 0 || abs(time.Now().Unix()-timestamp) > toleranceSeconds {
		return false
	}
	values := make([]string, len(returnFields))
	for i, k := range returnFields {
		values[i] = params.Get(k)
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strings.Join(values, "|")))
	expected := hex.EncodeToString(mac.Sum(nil))
	return subtle.ConstantTimeCompare([]byte(expected), []byte(signature)) == 1
}
