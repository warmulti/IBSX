package tgbot

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ibs-next/backend/internal/billing"
	"github.com/ibs-next/backend/internal/models"
	"github.com/ibs-next/backend/internal/radius"
	"github.com/ibs-next/backend/internal/radius/dict"
	"github.com/ibs-next/backend/internal/ras"
	"github.com/ibs-next/backend/internal/store"
	"github.com/ibs-next/backend/internal/xui"
)

func TestTelegramBotCardReceiptApprovalAndReject(t *testing.T) {
	var mu sync.Mutex
	var editedTexts []string

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/editMessageText") {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			if txt, ok := body["text"].(string); ok {
				editedTexts = append(editedTexts, txt)
			}
			mu.Unlock()
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": true})
	}))
	defer ts.Close()

	ctx := context.Background()
	repo := store.NewMemoryStore("admin", "admin123")
	reg := dict.NewRegistry()
	rasMgr := ras.NewManager(radius.NewCoAClient(time.Second), reg)
	eng := billing.NewEngine(repo, rasMgr, reg)
	mgr := NewManager(repo, eng, xui.NewManager(repo))

	cfg := &models.BotSettings{
		Enabled:      true,
		BotToken:     "12345:FAKE",
		APIBaseURL:   ts.URL,
		AdminChatIDs: []int64{72385213},
	}

	// Create an unpaid/expired SibVPN user and a target plan group
	grp, err := repo.GetGroupByName(ctx, "3-Month-Unlimited")
	if err != nil {
		t.Fatalf("missing default group: %v", err)
	}
	u := &models.User{
		Username:      "card_buyer",
		PasswordPlain: "pass1234",
		Status:        "expired",
		LockReason:    "no_active_plan",
	}
	if err := repo.CreateUser(ctx, u); err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}

	ord1 := &models.SibVPNOrder{
		ID:          "11111111-1111-1111-1111-111111111111",
		UserID:      u.ID,
		Username:    u.Username,
		GroupID:     grp.ID,
		GroupName:   grp.Name,
		AmountToman: grp.Price,
		Provider:    "card_to_card",
		ExternalID:  "987654",
		Status:      "pending",
	}
	if err := repo.CreateSibVPNOrder(ctx, ord1); err != nil {
		t.Fatalf("CreateSibVPNOrder failed: %v", err)
	}

	// 1. Unauthorized customer must NOT be able to approve
	mgr.HandleUpdate(ctx, ts.Client(), cfg, tgUpdate{
		UpdateID: 1,
		CallbackQuery: &tgCallbackQuery{
			ID:      "cb_unauth",
			From:    tgUser{ID: 555555},
			Message: &tgMessage{MessageID: 10, Chat: tgChat{ID: 555555}},
			Data:    "sib_ok:" + ord1.ID,
		},
	})
	checkU, _ := repo.GetUser(ctx, u.ID)
	if checkU.Status != "expired" {
		t.Fatalf("unauthorized user approved order! status=%s", checkU.Status)
	}

	// 2. Authorized Admin taps "تایید و تحویل اکانت"
	mgr.HandleUpdate(ctx, ts.Client(), cfg, tgUpdate{
		UpdateID: 2,
		CallbackQuery: &tgCallbackQuery{
			ID:      "cb_admin_ok",
			From:    tgUser{ID: 72385213},
			Message: &tgMessage{MessageID: 11, Chat: tgChat{ID: 72385213}},
			Data:    "sib_ok:" + ord1.ID,
		},
	})

	activated, _ := repo.GetUser(ctx, u.ID)
	if activated.Status != "active" || activated.GroupID == nil || *activated.GroupID != grp.ID {
		t.Fatalf("expected user active in group %s, got status=%s group=%v", grp.ID, activated.Status, activated.GroupID)
	}
	if activated.ExpiresAt == nil || !activated.ExpiresAt.After(time.Now().AddDate(0, 2, 0)) {
		t.Fatalf("expected expires_at extended ~3 months, got %v", activated.ExpiresAt)
	}
	paidOrd, _ := repo.GetSibVPNOrder(ctx, ord1.ID)
	if paidOrd.Status != "paid" || paidOrd.PaidAt == nil {
		t.Fatalf("expected order status=paid, got %+v", paidOrd)
	}

	// 3. Reject flow on a second order
	ord2 := &models.SibVPNOrder{
		ID:          "22222222-2222-2222-2222-222222222222",
		UserID:      u.ID,
		Username:    u.Username,
		GroupID:     grp.ID,
		GroupName:   grp.Name,
		AmountToman: 100000,
		Provider:    "card_to_card",
		ExternalID:  "000000",
		Status:      "pending",
	}
	_ = repo.CreateSibVPNOrder(ctx, ord2)
	mgr.HandleUpdate(ctx, ts.Client(), cfg, tgUpdate{
		UpdateID: 3,
		CallbackQuery: &tgCallbackQuery{
			ID:      "cb_admin_no",
			From:    tgUser{ID: 72385213},
			Message: &tgMessage{MessageID: 12, Chat: tgChat{ID: 72385213}},
			Data:    "sib_no:" + ord2.ID,
		},
	})
	rejOrd, _ := repo.GetSibVPNOrder(ctx, ord2.ID)
	if rejOrd.Status != "rejected" {
		t.Fatalf("expected order2 status=rejected, got %s", rejOrd.Status)
	}

	mu.Lock()
	editCount := len(editedTexts)
	mu.Unlock()
	if editCount < 2 {
		t.Fatalf("expected at least 2 editMessageText calls (approve + reject), got %d", editCount)
	}
}
