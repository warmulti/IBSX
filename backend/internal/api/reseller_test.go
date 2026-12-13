package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ibs-next/backend/internal/api"
	"github.com/ibs-next/backend/internal/billing"
	"github.com/ibs-next/backend/internal/models"
	"github.com/ibs-next/backend/internal/radius"
	"github.com/ibs-next/backend/internal/radius/dict"
	"github.com/ibs-next/backend/internal/ras"
	"github.com/ibs-next/backend/internal/store"
	"github.com/ibs-next/backend/internal/xui"
	"golang.org/x/crypto/bcrypt"
)

func TestResellerCreditDeductionAndTenantIsolation(t *testing.T) {
	ctx := context.Background()
	repo := store.NewMemoryStore("admin", "admin123")
	reg := dict.NewRegistry()
	rasMgr := ras.NewManager(radius.NewCoAClient(time.Second), reg)
	eng := billing.NewEngine(repo, rasMgr, reg)
	xuiMgr := xui.NewManager(repo)
	srv := api.NewServer(repo, eng, rasMgr, reg, xuiMgr, nil, "test-secret-key", []string{"*"})
	handler := srv.Handler()

	// Create reseller with 100,000 balance, 0 negative limit, 20% discount
	hash, _ := bcrypt.GenerateFromPassword([]byte("res123"), bcrypt.DefaultCost)
	reseller := &models.Admin{
		Username:        "reseller_ali",
		PasswordHash:    string(hash),
		FullName:        "Ali Reseller",
		Role:            "reseller",
		DepositBalance:  100000,
		DepositLimit:    0,
		DiscountPercent: 20, // 1-Month-Unlimited price 120,000 -> net 96,000!
		IsActive:        true,
	}
	_ = repo.CreateAdmin(ctx, reseller)

	// Login as reseller
	loginReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(`{"username":"reseller_ali","password":"res123"}`))
	loginRec := httptest.NewRecorder()
	handler.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("reseller login failed: %d %s", loginRec.Code, loginRec.Body.String())
	}
	var loginRes struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(loginRec.Body.Bytes(), &loginRes)

	// Verify reseller CANNOT list all admins (403)
	admReq := httptest.NewRequest(http.MethodGet, "/api/v1/admins", nil)
	admReq.Header.Set("Authorization", "Bearer "+loginRes.Token)
	admRec := httptest.NewRecorder()
	handler.ServeHTTP(admRec, admReq)
	if admRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for reseller accessing /api/v1/admins, got %d", admRec.Code)
	}

	// Verify reseller sees 0 users initially (cannot see admin's demo_vpn!)
	uListReq := httptest.NewRequest(http.MethodGet, "/api/v1/users", nil)
	uListReq.Header.Set("Authorization", "Bearer "+loginRes.Token)
	uListRec := httptest.NewRecorder()
	handler.ServeHTTP(uListRec, uListReq)
	var visibleUsers []models.User
	_ = json.Unmarshal(uListRec.Body.Bytes(), &visibleUsers)
	if len(visibleUsers) != 0 {
		t.Fatalf("expected tenant isolation (0 users), got %d", len(visibleUsers))
	}

	// Create 1 user in 1-Month-Unlimited (price 120,000 - 20% = 96,000 -> balance becomes 4,000!)
	grp, _ := repo.GetGroupByName(ctx, "1-Month-Unlimited")
	body1, _ := json.Marshal(map[string]any{"username": "ali_client1", "password_plain": "p123", "group_id": grp.ID})
	cReq1 := httptest.NewRequest(http.MethodPost, "/api/v1/users", bytes.NewReader(body1))
	cReq1.Header.Set("Authorization", "Bearer "+loginRes.Token)
	cRec1 := httptest.NewRecorder()
	handler.ServeHTTP(cRec1, cReq1)
	if cRec1.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating first reseller user, got %d %s", cRec1.Code, cRec1.Body.String())
	}

	after, _ := repo.GetAdmin(ctx, reseller.ID)
	if after.DepositBalance != 4000 {
		t.Fatalf("expected reseller balance 4000 after 20%% discount on 120000, got %.2f", after.DepositBalance)
	}

	// Creating a 2nd user should fail with 402 Payment Required (4,000 < 96,000)
	body2, _ := json.Marshal(map[string]any{"username": "ali_client2", "password_plain": "p123", "group_id": grp.ID})
	cReq2 := httptest.NewRequest(http.MethodPost, "/api/v1/users", bytes.NewReader(body2))
	cReq2.Header.Set("Authorization", "Bearer "+loginRes.Token)
	cRec2 := httptest.NewRecorder()
	handler.ServeHTTP(cRec2, cReq2)
	if cRec2.Code != http.StatusPaymentRequired {
		t.Fatalf("expected 402 insufficient credit, got %d %s", cRec2.Code, cRec2.Body.String())
	}
}

func TestIBSngAccountCreatorPatterns(t *testing.T) {
	// 1. Sequential username + random digits password
	specSeq := api.AccountPatternSpec{
		UsernameMode:   "sequential",
		UsernamePrefix: "vpn-",
		UsernameSuffix: "-ir",
		UsernameLength: 4,
		StartNumber:    42,
		PasswordMode:   "random_digits",
		PasswordLength: 6,
	}
	u0 := specSeq.GenerateUsername(0)
	u1 := specSeq.GenerateUsername(1)
	if u0 != "vpn-0042-ir" || u1 != "vpn-0043-ir" {
		t.Fatalf("unexpected sequential usernames: %q, %q", u0, u1)
	}
	p0 := specSeq.GeneratePassword(u0)
	if len(p0) != 6 {
		t.Fatalf("expected 6-digit password, got %q", p0)
	}

	// 2. Custom Mask (IBSng Account Creator style: #=digit, a=lower, A=upper)
	specMask := api.AccountPatternSpec{
		UsernameMode:   "custom_mask",
		UsernamePrefix: "vip-",
		UsernameMask:   "###-aa",
		PasswordMode:   "custom_mask",
		PasswordMask:   "A####",
	}
	um := specMask.GenerateUsername(0)
	pm := specMask.GeneratePassword(um)
	if len(um) != len("vip-123-ab") || len(pm) != 5 {
		t.Fatalf("unexpected mask outputs: user=%q pass=%q", um, pm)
	}

	// 3. Same-as-username password mode
	specSame := api.AccountPatternSpec{
		UsernameMode:   "random_digits",
		UsernamePrefix: "u",
		UsernameLength: 5,
		PasswordMode:   "same_as_username",
	}
	us := specSame.GenerateUsername(0)
	if specSame.GeneratePassword(us) != us {
		t.Fatalf("expected password equal to username %q", us)
	}
}
