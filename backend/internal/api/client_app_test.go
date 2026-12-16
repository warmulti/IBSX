package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ibs-next/backend/internal/billing"
	"github.com/ibs-next/backend/internal/config"
	"github.com/ibs-next/backend/internal/models"
	"github.com/ibs-next/backend/internal/radius"
	"github.com/ibs-next/backend/internal/radius/dict"
	"github.com/ibs-next/backend/internal/ras"
	"github.com/ibs-next/backend/internal/store"
)

func setupTestClientServer(t *testing.T, enabled bool) (*Server, store.Repository) {
	t.Helper()
	st := store.NewMemoryStore("admin", "admin123")
	reg := dict.NewRegistry()
	coa := radius.NewCoAClient(0)
	rasMgr := ras.NewManager(coa, reg)
	eng := billing.NewEngine(st, rasMgr, reg)
	srv := NewServer(st, eng, rasMgr, reg, nil, nil, "test-jwt-secret", []string{"*"})
	srv.SibVPN = config.SibVPNAppConfig{
		Enabled:         enabled,
		CardNumber:      "6037-9911-2222-3333",
		CardHolder:      "SibVPN Support",
		CryptoUSDTTRC20: "TExampleTRC20WalletAddress1234567890",
		SupportTelegram: "@sibvpn_support",
	}
	return srv, st
}

func TestSibVPNSwitchDisabledReturns404(t *testing.T) {
	srv, _ := setupTestClientServer(t, false)
	h := srv.Handler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/sibvpn/login", bytes.NewReader([]byte(`{}`)))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when ENABLE_SIBVPN_API=false, got %d", rec.Code)
	}
}

func TestClientLoginAndMultiProtocolProfile(t *testing.T) {
	srv, st := setupTestClientServer(t, true)
	ctx := context.Background()

	// Seed a multi-protocol MikroTik RAS device
	err := st.CreateRAS(ctx, &models.RASDevice{
		Name:         "DE-Node-1",
		IPAddress:    "203.0.113.10",
		Vendor:       "mikrotik",
		RadiusSecret: "secret123",
		IsActive:     true,
		CustomAttributes: map[string]string{
			"vpn_host":         "de1.example.com",
			"vpn_protocols":    "sstp,l2tp,pptp,openvpn,wireguard",
			"sstp_port":        "443",
			"l2tp_port":        "1701",
			"l2tp_psk":         "my-psk",
			"pptp_port":        "1723",
			"openvpn_port":     "1194",
			"wg_port":          "51820",
			"wg_server_pubkey": "SERVER_PUB_KEY_BASE64=",
			"location":         "Germany",
		},
	})
	if err != nil {
		t.Fatalf("CreateRAS failed: %v", err)
	}

	u, err := st.GetUserByUsername(ctx, "demo_vpn")
	if err != nil {
		t.Fatalf("demo_vpn missing: %v", err)
	}
	u.XUIShareLink = "vless://11111111-2222-3333-4444-555555555555@de1.example.com:443?type=tcp&security=reality&pbk=ABC&fp=chrome&sni=www.google.com&sid=1234&flow=xtls-rprx-vision#DE-Reality"
	u.CustomAttributes = map[string]string{
		"wg_private_key": "CLIENT_PRIV_KEY_BASE64=",
		"vmess_backup":   "vmess://eyJ2IjoiMiIsInBzIjoiREUtVk1lc3MiLCJhZGQiOiJkZTEuZXhhbXBsZS5jb20iLCJwb3J0IjoiODQ0MyIsImlkIjoiMTExMTExMTEtMjIyMi0zMzMzLTQ0NDQtNTU1NTU1NTU1NTU1IiwiYWlkIjoiMCIsIm5ldCI6IndzIiwidHlwZSI6Im5vbmUiLCJ0bHMiOiJ0bHMifQ==",
	}
	if err := st.UpdateUser(ctx, u); err != nil {
		t.Fatalf("UpdateUser failed: %v", err)
	}

	h := srv.Handler()

	// 1. Subscriber login via /api/v1/sibvpn/login
	body, _ := json.Marshal(map[string]string{
		"username": "demo_vpn",
		"password": "demo1234",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/sibvpn/login", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 login, got %d: %s", rec.Code, rec.Body.String())
	}

	var loginResp struct {
		Token   string                `json:"token"`
		Profile ClientProfileResponse `json:"profile"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &loginResp); err != nil {
		t.Fatalf("unmarshal login response failed: %v", err)
	}
	if loginResp.Token == "" {
		t.Fatal("expected non-empty subscriber token")
	}

	// Verify payment info & plans returned
	if loginResp.Profile.PaymentInfo.CardNumber != "6037-9911-2222-3333" {
		t.Errorf("unexpected card number: %q", loginResp.Profile.PaymentInfo.CardNumber)
	}
	if loginResp.Profile.PaymentInfo.CryptoUSDTTRC20 == "" {
		t.Errorf("expected crypto USDT TRC20 address")
	}
	if len(loginResp.Profile.Plans) == 0 {
		t.Errorf("expected seeded plans in profile")
	}

	// Verify all requested protocols are represented
	found := map[string]bool{}
	for _, node := range loginResp.Profile.Servers {
		found[node.Protocol] = true
	}
	for _, want := range []string{"reality", "vmess", "wireguard", "openvpn", "sstp", "l2tp", "pptp"} {
		if !found[want] {
			t.Errorf("expected protocol %q in profile servers, found=%v", want, found)
		}
	}

	// 2. Submit Card-to-Card / Crypto payment receipt
	receiptBody, _ := json.Marshal(map[string]string{
		"plan_name":      "1-Month-Unlimited",
		"payment_method": "card_to_card",
		"amount":         "120000",
		"tracking_code":  "987654321",
		"note":           "تمدید اکانت",
	})
	recReq := httptest.NewRequest(http.MethodPost, "/api/v1/sibvpn/payment-receipt", bytes.NewReader(receiptBody))
	recReq.Header.Set("Authorization", "Bearer "+loginResp.Token)
	recRes := httptest.NewRecorder()
	h.ServeHTTP(recRes, recReq)
	if recRes.Code != http.StatusOK {
		t.Fatalf("expected 200 receipt submit, got %d: %s", recRes.Code, recRes.Body.String())
	}

	// 3. Subscriber token MUST be rejected on admin endpoints
	adminReq := httptest.NewRequest(http.MethodGet, "/api/v1/users", nil)
	adminReq.Header.Set("Authorization", "Bearer "+loginResp.Token)
	adminRec := httptest.NewRecorder()
	h.ServeHTTP(adminRec, adminReq)
	if adminRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected subscriber token to be rejected (401) on admin route, got %d", adminRec.Code)
	}
}
