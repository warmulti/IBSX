package ras

import (
	"encoding/base64"
	"testing"
)

func TestGenerateWGKeyPairAndDerive(t *testing.T) {
	kp, err := GenerateWGKeyPair()
	if err != nil {
		t.Fatalf("GenerateWGKeyPair failed: %v", err)
	}
	privBytes, err := base64.StdEncoding.DecodeString(kp.PrivateKey)
	if err != nil || len(privBytes) != 32 {
		t.Fatalf("invalid private key length: %d", len(privBytes))
	}
	pubBytes, err := base64.StdEncoding.DecodeString(kp.PublicKey)
	if err != nil || len(pubBytes) != 32 {
		t.Fatalf("invalid public key length: %d", len(pubBytes))
	}
	derived, err := DeriveWGPublicKey(kp.PrivateKey)
	if err != nil {
		t.Fatalf("DeriveWGPublicKey failed: %v", err)
	}
	if derived != kp.PublicKey {
		t.Fatalf("derived pubkey %s != generated %s", derived, kp.PublicKey)
	}
}

func TestAllocateFreeWGIP(t *testing.T) {
	used := map[string]bool{
		"10.66.66.2": true,
		"10.66.66.3": true,
	}
	got, err := AllocateFreeWGIP("10.66.66.0/24", used)
	if err != nil {
		t.Fatalf("AllocateFreeWGIP failed: %v", err)
	}
	if got != "10.66.66.4/32" {
		t.Fatalf("expected 10.66.66.4/32, got %s", got)
	}
}
