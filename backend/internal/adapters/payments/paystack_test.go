package payments

import (
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"testing"
)

func TestVerifyWebhookSignature(t *testing.T) {
	secret := "sk_test_example_secret"
	adapter := NewPaystackPaymentAdapter(secret)
	body := []byte(`{"event":"charge.success","data":{"amount":60000000}}`)

	mac := hmac.New(sha512.New, []byte(secret))
	_, _ = mac.Write(body)
	validSig := hex.EncodeToString(mac.Sum(nil))

	if !adapter.VerifyWebhookSignature(body, validSig) {
		t.Fatal("expected valid Paystack HMAC signature to pass")
	}
	if adapter.VerifyWebhookSignature([]byte(`{"event":"tampered"}`), validSig) {
		t.Fatal("expected tampered body to fail signature check")
	}
	if adapter.VerifyWebhookSignature(body, "") {
		t.Fatal("expected empty signature to fail")
	}
}
