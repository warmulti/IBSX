package api

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ibs-next/backend/internal/billing"
	"github.com/ibs-next/backend/internal/models"
	"github.com/ibs-next/backend/internal/radius"
	"github.com/ibs-next/backend/internal/radius/dict"
	"github.com/ibs-next/backend/internal/ras"
	"github.com/ibs-next/backend/internal/store"
)

func setupTestClientServer(t *testing.T, enabled bool) (*Server, store.Repository) {
	t.Helper()
	st := store.NewMemoryStore("admin", "admin123")
	_ = st.SaveSibVPNSettings(context.Background(), &models.SibVPNSettings{
		Enabled:              enabled,
		PublicAPIURL:         "https://ibsx.sibvpn.com",
		AllowRegistration:    true,
		TrialEnabled:         false, // disabled by default!
		CardNumber:           "6037-9911-2222-3333",
		CardHolder:           "SibVPN Support",
		SupportTelegram:      "@sibvpn_support",
		USDRateToman:         65000,
		NowPaymentsEnabled:   true,
		NowPaymentsAPIKey:    "test-api-key",
		NowPaymentsIPNSecret: "test-now-ipn-secret",
		CoinPaymentsEnabled:  true,
		CoinPaymentsCurrency: "USDT.TRC20",
	})
	reg := dict.NewRegistry()
	coa := radius.NewCoAClient(0)
	rasMgr := ras.NewManager(coa, reg)
	eng := billing.NewEngine(st, rasMgr, reg)
	srv := NewServer(st, eng, rasMgr, reg, nil, nil, "test-jwt-secret", []string{"*"})
	return srv, st
}

func TestSibVPNSwitchDisabledReturns404(t *testing.T) {
	srv, _ := setupTestClientServer(t, false)
	h := srv.Handler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/sibvpn/login", bytes.NewReader([]byte(`{}`)))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when SibVPN disabled in web settings, got %d", rec.Code)
	}
}

func TestRegisterWithoutTrialAndWebhookAutoActivation(t *testing.T) {
	srv, st := setupTestClientServer(t, true)
	h := srv.Handler()
	ctx := context.Background()

	// 1. Register new user (trial_enabled = false -> must start expired with 0 servers!)
	regBody, _ := json.Marshal(map[string]string{
		"username":  "newbuyer",
		"password":  "pass1234",
		"full_name": "New Buyer",
	})
	regReq := httptest.NewRequest(http.MethodPost, "/api/v1/sibvpn/register", bytes.NewReader(regBody))
	regRec := httptest.NewRecorder()
	h.ServeHTTP(regRec, regReq)
	if regRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 register, got %d: %s", regRec.Code, regRec.Body.String())
	}

	var regResp struct {
		Token   string                `json:"token"`
		Profile ClientProfileResponse `json:"profile"`
	}
	if err := json.Unmarshal(regRec.Body.Bytes(), &regResp); err != nil {
		t.Fatalf("unmarshal register failed: %v", err)
	}
	if regResp.Profile.User.Status != "expired" {
		t.Fatalf("expected new user without trial to be 'expired', got %q", regResp.Profile.User.Status)
	}
	if len(regResp.Profile.Servers) != 0 {
		t.Fatalf("expected 0 VPN servers for unpaid registered user, got %d", len(regResp.Profile.Servers))
	}
	if !regResp.Profile.PaymentInfo.NowPaymentsEnabled || !regResp.Profile.PaymentInfo.CoinPaymentsEnabled {
		t.Fatalf("expected crypto gateways flags enabled in profile")
	}

	// 2. Simulate pending NOWPayments order and IPN webhook auto-activation
	groups, _ := st.ListGroups(ctx)
	if len(groups) == 0 {
		t.Fatal("expected seeded groups")
	}
	order := &models.SibVPNOrder{
		ID:          "ord-auto-1",
		UserID:      regResp.Profile.User.ID,
		Username:    "newbuyer",
		GroupID:     groups[0].ID,
		GroupName:   groups[0].Name,
		AmountToman: groups[0].Price,
		AmountUSD:   2.0,
		Provider:    "nowpayments",
		Status:      "pending",
	}
	if err := st.CreateSibVPNOrder(ctx, order); err != nil {
		t.Fatalf("CreateSibVPNOrder failed: %v", err)
	}

	ipnRaw := []byte(`{"order_id":"ord-auto-1","payment_id":"np-999","payment_status":"finished"}`)
	mac := hmac.New(sha512.New, []byte("test-now-ipn-secret"))
	mac.Write(ipnRaw)
	sig := hex.EncodeToString(mac.Sum(nil))

	whReq := httptest.NewRequest(http.MethodPost, "/api/v1/sibvpn/webhook/nowpayments", bytes.NewReader(ipnRaw))
	whReq.Header.Set("x-nowpayments-sig", sig)
	whRec := httptest.NewRecorder()
	h.ServeHTTP(whRec, whReq)
	if whRec.Code != http.StatusOK {
		t.Fatalf("expected 200 webhook, got %d: %s", whRec.Code, whRec.Body.String())
	}

	// 3. Verify user is now ACTIVE automatically!
	updatedUser, err := st.GetUserByUsername(ctx, "newbuyer")
	if err != nil {
		t.Fatalf("GetUserByUsername failed: %v", err)
	}
	if updatedUser.Status != "active" {
		t.Fatalf("expected user to be auto-activated after NOWPayments webhook, got %q", updatedUser.Status)
	}
	updatedOrder, _ := st.GetSibVPNOrder(ctx, "ord-auto-1")
	if updatedOrder.Status != "paid" {
		t.Fatalf("expected order status 'paid', got %q", updatedOrder.Status)
	}
}

func TestClientLoginAndMultiProtocolProfile(t *testing.T) {
	srv, st := setupTestClientServer(t, true)
	ctx := context.Background()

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

	found := map[string]bool{}
	for _, node := range loginResp.Profile.Servers {
		found[node.Protocol] = true
	}
	for _, want := range []string{"reality", "vmess", "wireguard", "openvpn", "sstp", "l2tp", "pptp"} {
		if !found[want] {
			t.Errorf("expected protocol %q in profile servers, found=%v", want, found)
		}
	}

	// Subscriber token MUST be rejected on admin endpoints
	adminReq := httptest.NewRequest(http.MethodGet, "/api/v1/users", nil)
	adminReq.Header.Set("Authorization", "Bearer "+loginResp.Token)
	adminRec := httptest.NewRecorder()
	h.ServeHTTP(adminRec, adminReq)
	if adminRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected subscriber token to be rejected (401) on admin route, got %d", adminRec.Code)
	}
}

func TestParseOvpnMetadataAndDelivery(t *testing.T) {
	host, port, tr := parseOvpnMetadata("client\ndev tun\nproto tcp-client\nremote mq.sibvpn.com 1194\n<ca>\nCERT\n</ca>")
	if host != "mq.sibvpn.com" || port != 1194 || tr != "tcp" {
		t.Fatalf("unexpected TCP ovpn parse: host=%s port=%d tr=%s", host, port, tr)
	}
	host2, port2, tr2 := parseOvpnMetadata("client\ndev tun\nproto udp-client\nremote mq.sibvpn.com 1194\n")
	if host2 != "mq.sibvpn.com" || port2 != 1194 || tr2 != "udp" {
		t.Fatalf("unexpected UDP ovpn parse: host=%s port=%d tr=%s", host2, port2, tr2)
	}
}
