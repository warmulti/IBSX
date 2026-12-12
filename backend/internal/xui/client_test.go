package xui_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ibs-next/backend/internal/models"
	"github.com/ibs-next/backend/internal/store"
	"github.com/ibs-next/backend/internal/xui"
)

func TestSanaei3XUIClientProvisionAndSync(t *testing.T) {
	var addedClient bool
	var resetCalled bool

	// Mock Sanaei 3X-UI HTTP server
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/secret/login":
			http.SetCookie(w, &http.Cookie{Name: "3x-ui", Value: "valid-cookie"})
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "msg": "ok"})
		case r.URL.Path == "/secret/panel/api/inbounds/list":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"obj": []map[string]any{
					{
						"id":       1,
						"remark":   "DE-VLESS-Reality",
						"protocol": "vless",
						"port":     443,
						"enable":   true,
						"streamSettings": `{"network":"tcp","security":"reality","realitySettings":{"serverNames":["www.google.com"],"shortIds":["abcd1234"],"settings":{"publicKey":"PUBKEY123","fingerprint":"chrome"}}}`,
						"clientStats": []map[string]any{
							{"id": 1, "inboundId": 1, "enable": true, "email": "xui_test_user", "up": 5000000, "down": 25000000},
						},
					},
				},
			})
		case r.URL.Path == "/secret/panel/api/inbounds/addClient":
			addedClient = true
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "msg": "added"})
		case strings.HasPrefix(r.URL.Path, "/secret/panel/api/inbounds/1/resetClientTraffic/"):
			resetCalled = true
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "msg": "reset"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	ctx := context.Background()
	repo := store.NewMemoryStore("admin", "admin123")
	panel := &models.XUIPanel{
		Name:       "Germany-3XUI",
		BaseURL:    ts.URL + "/secret",
		Username:   "admin",
		Password:   "pass",
		PublicHost: "de.example.com",
		SubBaseURL: "https://de.example.com:2096/sub",
		IsActive:   true,
	}
	if err := repo.CreateXUIPanel(ctx, panel); err != nil {
		t.Fatalf("create panel: %v", err)
	}

	grp, _ := repo.GetGroupByName(ctx, "3-Month-50GB-Monthly")
	u := &models.User{
		Username:      "xui_test_user",
		PasswordPlain: "pass123",
		GroupID:       &grp.ID,
		Status:        "active",
		TrafficMode:   "inherit",
	}
	_ = repo.CreateUser(ctx, u)

	mgr := xui.NewManager(repo)
	if err := mgr.ProvisionUser(ctx, u, grp, panel.ID, 1); err != nil {
		t.Fatalf("provision 3x-ui user failed: %v", err)
	}
	if !addedClient {
		t.Fatalf("expected addClient API call on 3x-ui")
	}
	if !strings.HasPrefix(u.XUIShareLink, "vless://") || !strings.Contains(u.XUIShareLink, "pbk=PUBKEY123") || !strings.Contains(u.XUIShareLink, "sni=www.google.com") {
		t.Fatalf("invalid generated VLESS Reality link: %s", u.XUIShareLink)
	}
	if !strings.HasPrefix(u.XUISubURL, "https://de.example.com:2096/sub/") {
		t.Fatalf("invalid sub URL: %s", u.XUISubURL)
	}

	// Sync traffic from 3X-UI (5MB up + 25MB down = 30,000,000 bytes)
	n, err := mgr.SyncPanel(ctx, panel)
	if err != nil || n != 1 {
		t.Fatalf("sync failed: n=%d err=%v", n, err)
	}
	updated, _ := repo.GetUserByUsername(ctx, "xui_test_user")
	if updated.TrafficUsedBytes != 30000000 || updated.MonthlyTrafficUsedBytes != 30000000 {
		t.Fatalf("expected 30000000 synced bytes, got total=%d monthly=%d", updated.TrafficUsedBytes, updated.MonthlyTrafficUsedBytes)
	}

	// Reset traffic on 3X-UI
	if err := mgr.ResetUserTraffic(ctx, updated); err != nil || !resetCalled {
		t.Fatalf("expected reset traffic call, err=%v", err)
	}
}
