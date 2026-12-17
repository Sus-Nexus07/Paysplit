package hepaid

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

var (
	ErrInvalidSignature = errors.New("invalid hepaid webhook signature")
	ErrStaleSignature   = errors.New("stale hepaid webhook signature")
)

const DefaultWebhookTolerance = 5 * time.Minute

type WebhookEnvelope struct {
	ID        string          `json:"id"`
	Type      string          `json:"type"`
	CreatedAt string          `json:"createdAt"`
	Mode      string          `json:"mode"`
	Data      json.RawMessage `json:"data"`
}

type VirtualAccountCreditedData struct {
	Transaction    Transaction    `json:"transaction"`
	VirtualAccount VirtualAccount `json:"virtualAccount"`
}

// VerifyWebhookSignature verifies HePaid-Signature ("t=<unix>,v1=<hex>") against rawBody
// using HMAC-SHA256 over "{t}.{rawBody}" with the full secret (including whsec_).
func VerifyWebhookSignature(rawBody []byte, header, secret string, tolerance time.Duration) error {
	return verifyWebhookSignatureAt(rawBody, header, secret, tolerance, time.Now().UTC())
}

func verifyWebhookSignatureAt(rawBody []byte, header, secret string, tolerance time.Duration, now time.Time) error {
	secret = strings.TrimSpace(secret)
	if secret == "" || strings.TrimSpace(header) == "" {
		return ErrInvalidSignature
	}
	if tolerance <= 0 {
		tolerance = DefaultWebhookTolerance
	}

	var tStr, v1 string
	for _, part := range strings.Split(header, ",") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch strings.TrimSpace(kv[0]) {
		case "t":
			tStr = strings.TrimSpace(kv[1])
		case "v1":
			v1 = strings.TrimSpace(kv[1])
		}
	}
	if tStr == "" || v1 == "" {
		return ErrInvalidSignature
	}

	ts, err := strconv.ParseInt(tStr, 10, 64)
	if err != nil || ts <= 0 {
		return ErrInvalidSignature
	}

	diff := now.Sub(time.Unix(ts, 0).UTC())
	if diff < 0 {
		diff = -diff
	}
	if diff > tolerance {
		return ErrStaleSignature
	}

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(tStr + "."))
	mac.Write(rawBody)
	expectedHex := hex.EncodeToString(mac.Sum(nil))

	v1Bytes, err := hex.DecodeString(strings.ToLower(v1))
	if err != nil {
		return ErrInvalidSignature
	}
	expectedBytes, _ := hex.DecodeString(expectedHex)
	if len(v1Bytes) != len(expectedBytes) || !hmac.Equal(v1Bytes, expectedBytes) {
		return ErrInvalidSignature
	}
	return nil
}

// SignWebhookPayload generates a valid HePaid-Signature header for tests.
func SignWebhookPayload(rawBody []byte, secret string, ts int64) string {
	tStr := strconv.FormatInt(ts, 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(tStr + "."))
	mac.Write(rawBody)
	return fmt.Sprintf("t=%s,v1=%s", tStr, hex.EncodeToString(mac.Sum(nil)))
}

func ParseWebhookEnvelope(rawBody []byte) (WebhookEnvelope, error) {
	var env WebhookEnvelope
	if err := json.Unmarshal(rawBody, &env); err != nil {
		return WebhookEnvelope{}, fmt.Errorf("parse webhook envelope: %w", err)
	}
	if strings.TrimSpace(env.ID) == "" || strings.TrimSpace(env.Type) == "" {
		return WebhookEnvelope{}, errors.New("webhook envelope missing id or type")
	}
	return env, nil
}
