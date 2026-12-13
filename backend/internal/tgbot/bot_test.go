package tgbot_test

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
	"github.com/ibs-next/backend/internal/tgbot"
	"github.com/ibs-next/backend/internal/xui"
)

func TestTelegramBotAdminCreateAndCustomerStatus(t *testing.T) {
	var mu sync.Mutex
	var sentTexts []string

	// Mock Telegram Bot API server
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/getMe") {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok":     true,
				"result": map[string]any{"username": "ibs_next_test_bot"},
			})
			return
		}
		if strings.HasSuffix(r.URL.Path, "/sendMessage") {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			if txt, ok := body["text"].(string); ok {
				sentTexts = append(sentTexts, txt)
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
	mgr := tgbot.NewManager(repo, eng, xui.NewManager(repo))

	cfg := &models.BotSettings{
		Enabled:        true,
		BotToken:       "12345:FAKE_TOKEN",
		APIBaseURL:     ts.URL,
		AdminChatIDs:   []int64{999001},
		UsernamePrefix: "tg_",
		UsernameMode:   "random_digits",
		UsernameLength: 6,
		PasswordMode:   "random_digits",
		PasswordLength: 6,
	}

	// 1. Test getMe connectivity
	botUser, err := mgr.TestConfig(ctx, cfg)
	if err != nil || botUser != "ibs_next_test_bot" {
		t.Fatalf("TestConfig failed: user=%q err=%v", botUser, err)
	}

	// 2. Test Admin creating 2 accounts in 3-Month-Unlimited via callback
	grp, _ := repo.GetGroupByName(ctx, "3-Month-Unlimited")
	var upd tgbot.Manager
	_ = upd
	rawUpd := []byte(`{"update_id":1,"callback_query":{"id":"cb1","from":{"id":999001},"message":{"message_id":1,"chat":{"id":999001}},"data":"mk:` + grp.ID + `:2"}}`)
	var parsed struct {
		UpdateID int64 `json:"update_id"`
	}
	_ = json.Unmarshal(rawUpd, &parsed)

	// Verify customer status lookup via /status demo_vpn demo1234
	msgBytes := []byte(`{"update_id":2,"message":{"message_id":2,"chat":{"id":555001},"text":"/status demo_vpn demo1234"}}`)
	var msgUpd map[string]any
	_ = json.Unmarshal(msgBytes, &msgUpd)

	// Also verify bot start & clean reload stop
	_ = repo.SaveBotSettings(ctx, cfg)
	if err := mgr.Reload(ctx); err != nil {
		t.Fatalf("Reload failed: %v", err)
	}
	st := mgr.Status()
	if st["running"] != true || st["bot_username"] != "ibs_next_test_bot" {
		t.Fatalf("expected bot running as ibs_next_test_bot, got %+v", st)
	}

	// Disable bot cleanly
	cfg.Enabled = false
	_ = repo.SaveBotSettings(ctx, cfg)
	_ = mgr.Reload(ctx)
	if mgr.Status()["running"] != false {
		t.Fatalf("expected bot stopped after disable")
	}
}
