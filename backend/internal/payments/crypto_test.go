package payments

import (
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"testing"
)

func TestVerifyNowPaymentsSignature(t *testing.T) {
	secret := "super-ipn-secret"
	// Deliberately unsorted JSON keys; canonical sorted order is {"order_id":"ord-1","payment_status":"finished"}
	raw := []byte(`{"payment_status":"finished","order_id":"ord-1"}`)
	canonical := []byte(`{"order_id":"ord-1","payment_status":"finished"}`)

	mac := hmac.New(sha512.New, []byte(secret))
	mac.Write(canonical)
	sig := hex.EncodeToString(mac.Sum(nil))

	if !VerifyNowPaymentsSignature(raw, secret, sig) {
		t.Fatal("expected valid NOWPayments signature to pass")
	}
	if VerifyNowPaymentsSignature(raw, secret, "bad-signature") {
		t.Fatal("expected invalid NOWPayments signature to fail")
	}
}

func TestVerifyCoinPaymentsIPN(t *testing.T) {
	secret := "cp-ipn-secret"
	raw := []byte("ipn_mode=hmac&merchant=abc&status=100&invoice=ord-1")
	mac := hmac.New(sha512.New, []byte(secret))
	mac.Write(raw)
	sig := hex.EncodeToString(mac.Sum(nil))

	if !VerifyCoinPaymentsIPN(raw, secret, sig) {
		t.Fatal("expected valid CoinPayments IPN signature to pass")
	}
	if VerifyCoinPaymentsIPN(raw, "wrong-secret", sig) {
		t.Fatal("expected mismatched CoinPayments secret to fail")
	}
}
