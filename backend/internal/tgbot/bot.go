package tgbot

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ibs-next/backend/internal/billing"
	"github.com/ibs-next/backend/internal/models"
	"github.com/ibs-next/backend/internal/store"
	"github.com/ibs-next/backend/internal/xui"
	"golang.org/x/crypto/bcrypt"
)

// Manager manages the hot-reloadable native Telegram Bot connected directly to IBS-Next DB, RADIUS & 3X-UI.
type Manager struct {
	Store  store.Repository
	Engine *billing.Engine
	XUI    *xui.Manager

	mu           sync.Mutex
	cancel       context.CancelFunc
	running      bool
	botUser      string
	lastErr      string
	pending      map[int64]string // chat_id -> awaiting state ("search_user", "check_status", "reseller_login")
	pendingOrder map[int64]string // chat_id -> order_id awaiting admin plan selection
	parentCtx    context.Context
}

func NewManager(st store.Repository, eng *billing.Engine, xuiMgr *xui.Manager) *Manager {
	return &Manager{
		Store:        st,
		Engine:       eng,
		XUI:          xuiMgr,
		pending:      make(map[int64]string),
		pendingOrder: make(map[int64]string),
	}
}

// Start initializes the bot if enabled in PostgreSQL.
func (m *Manager) Start(ctx context.Context) {
	m.mu.Lock()
	m.parentCtx = ctx
	m.mu.Unlock()
	_ = m.Reload(ctx)
}

// Status returns live runtime info of the bot.
func (m *Manager) Status() map[string]any {
	m.mu.Lock()
	defer m.mu.Unlock()
	return map[string]any{
		"running":      m.running,
		"bot_username": m.botUser,
		"last_error":   m.lastErr,
	}
}

// InlineButton represents a Telegram inline keyboard button exported for cross-package admin notifications.
type InlineButton struct {
	Text         string `json:"text"`
	CallbackData string `json:"callback_data"`
}

// NotifyAdmins pushes an HTML message to all configured admin Telegram chat IDs (used for SibVPN notifications).
func (m *Manager) NotifyAdmins(ctx context.Context, htmlText string) error {
	return m.NotifyAdminsWithButtons(ctx, htmlText, nil)
}

// NotifyAdminsWithButtons pushes an HTML message with optional inline keyboard buttons to all configured admin Telegram chat IDs.
func (m *Manager) NotifyAdminsWithButtons(ctx context.Context, htmlText string, buttons [][]InlineButton) error {
	if m == nil || m.Store == nil {
		return nil
	}
	cfg, err := m.Store.GetBotSettings(ctx)
	if err != nil || !cfg.Enabled || strings.TrimSpace(cfg.BotToken) == "" || len(cfg.AdminChatIDs) == 0 {
		return nil
	}
	client := buildHTTPClient(cfg.ProxyURL, 10*time.Second)
	var firstErr error
	for _, chatID := range cfg.AdminChatIDs {
		payload := map[string]any{
			"chat_id":    chatID,
			"text":       htmlText,
			"parse_mode": "HTML",
		}
		if len(buttons) > 0 {
			payload["reply_markup"] = map[string]any{"inline_keyboard": buttons}
		}
		_, err := callTG(ctx, client, cfg, "sendMessage", payload)
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// Reload stops any active polling loop and restarts using the latest DB BotSettings.
func (m *Manager) Reload(ctx context.Context) error {
	cfg, err := m.Store.GetBotSettings(ctx)
	if err != nil {
		return err
	}

	m.mu.Lock()
	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
	}
	m.running = false
	m.lastErr = ""
	parent := m.parentCtx
	if parent == nil {
		parent = context.Background()
	}
	m.mu.Unlock()

	if !cfg.Enabled || strings.TrimSpace(cfg.BotToken) == "" {
		cfg.LastStatus = "stopped"
		_ = m.Store.SaveBotSettings(ctx, cfg)
		return nil
	}

	me, err := m.TestConfig(ctx, cfg)
	if err != nil {
		m.mu.Lock()
		m.lastErr = err.Error()
		m.mu.Unlock()
		cfg.LastStatus = "error: " + err.Error()
		_ = m.Store.SaveBotSettings(ctx, cfg)
		return err
	}

	runCtx, cancel := context.WithCancel(parent)
	m.mu.Lock()
	m.cancel = cancel
	m.running = true
	m.botUser = me
	m.lastErr = ""
	m.mu.Unlock()

	cfg.BotUsername = me
	cfg.LastStatus = "running (@" + me + ")"
	_ = m.Store.SaveBotSettings(ctx, cfg)

	log.Printf("[TGBOT] Started Telegram Bot @%s (api=%s)", me, cfg.APIBaseURL)
	go m.pollLoop(runCtx, cfg)
	return nil
}

// TestConfig calls Telegram's getMe endpoint using the given settings (including optional custom API URL / proxy).
func (m *Manager) TestConfig(ctx context.Context, cfg *models.BotSettings) (string, error) {
	if strings.TrimSpace(cfg.BotToken) == "" {
		return "", fmt.Errorf("bot_token is empty")
	}
	client := buildHTTPClient(cfg.ProxyURL, 12*time.Second)
	raw, err := callTG(ctx, client, cfg, "getMe", nil)
	if err != nil {
		return "", err
	}
	var resp struct {
		OK     bool `json:"ok"`
		Result struct {
			Username string `json:"username"`
		} `json:"result"`
		Description string `json:"description"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", fmt.Errorf("invalid telegram response: %w", err)
	}
	if !resp.OK {
		return "", fmt.Errorf("telegram error: %s", resp.Description)
	}
	return resp.Result.Username, nil
}

// --- Telegram API Types ---
type tgUpdate struct {
	UpdateID      int64            `json:"update_id"`
	Message       *tgMessage       `json:"message"`
	CallbackQuery *tgCallbackQuery `json:"callback_query"`
}

type tgMessage struct {
	MessageID int64   `json:"message_id"`
	Chat      tgChat  `json:"chat"`
	From      *tgUser `json:"from"`
	Text      string  `json:"text"`
}

type tgChat struct {
	ID int64 `json:"id"`
}

type tgUser struct {
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	FirstName string `json:"first_name"`
}

type tgCallbackQuery struct {
	ID      string     `json:"id"`
	From    tgUser     `json:"from"`
	Message *tgMessage `json:"message"`
	Data    string     `json:"data"`
}

type inlineBtn struct {
	Text         string `json:"text"`
	CallbackData string `json:"callback_data"`
}

func (m *Manager) pollLoop(ctx context.Context, cfg *models.BotSettings) {
	client := buildHTTPClient(cfg.ProxyURL, 35*time.Second)
	var offset int64
	for {
		if ctx.Err() != nil {
			return
		}
		raw, err := callTG(ctx, client, cfg, "getUpdates", map[string]any{
			"offset":  offset,
			"timeout": 25,
		})
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			m.mu.Lock()
			m.lastErr = err.Error()
			m.mu.Unlock()
			time.Sleep(4 * time.Second)
			continue
		}
		var res struct {
			OK     bool       `json:"ok"`
			Result []tgUpdate `json:"result"`
		}
		if err := json.Unmarshal(raw, &res); err != nil || !res.OK {
			time.Sleep(3 * time.Second)
			continue
		}
		for _, upd := range res.Result {
			if upd.UpdateID >= offset {
				offset = upd.UpdateID + 1
			}
			go m.HandleUpdate(ctx, client, cfg, upd)
		}
	}
}

// HandleUpdate processes a single incoming Telegram message or callback query (exported for unit tests).
func (m *Manager) HandleUpdate(ctx context.Context, client *http.Client, cfg *models.BotSettings, upd tgUpdate) {
	if upd.CallbackQuery != nil && upd.CallbackQuery.Message != nil {
		chatID := upd.CallbackQuery.Message.Chat.ID
		msgID := upd.CallbackQuery.Message.MessageID
		_, _ = callTG(ctx, client, cfg, "answerCallbackQuery", map[string]any{"callback_query_id": upd.CallbackQuery.ID})
		m.handleCallback(ctx, client, cfg, chatID, msgID, upd.CallbackQuery.Data)
		return
	}
	if upd.Message == nil {
		return
	}
	chatID := upd.Message.Chat.ID
	text := strings.TrimSpace(upd.Message.Text)
	if text == "" {
		return
	}
	m.handleMessage(ctx, client, cfg, chatID, text)
}

func (m *Manager) resolveRole(ctx context.Context, cfg *models.BotSettings, chatID int64) (role string, adm *models.Admin) {
	for _, id := range cfg.AdminChatIDs {
		if id == chatID {
			if a, err := m.Store.GetAdminByTelegramID(ctx, chatID); err == nil {
				return "admin", a
			}
			a, _ := m.Store.GetAdminByUsername(ctx, "admin")
			return "admin", a
		}
	}
	if a, err := m.Store.GetAdminByTelegramID(ctx, chatID); err == nil && a.IsActive {
		if strings.EqualFold(a.Role, "reseller") {
			return "reseller", a
		}
		return "admin", a
	}
	return "customer", nil
}

func (m *Manager) handleMessage(ctx context.Context, client *http.Client, cfg *models.BotSettings, chatID int64, text string) {
	role, adm := m.resolveRole(ctx, cfg, chatID)

	// Universal commands
	if text == "/id" {
		m.send(ctx, client, cfg, chatID, fmt.Sprintf("🆔 آیدی عددی تلگرام شما:\n<code>%d</code>\n\nاین عدد را می‌توانید در پنل وب برای دسترسی ادمین یا نماینده ثبت کنید.", chatID), nil)
		return
	}
	if text == "/start" || text == "/menu" {
		m.setPending(chatID, "")
		m.sendMainMenu(ctx, client, cfg, chatID, role, adm)
		return
	}
	if text == "/logout" && adm != nil {
		adm.TelegramChatID = nil
		_ = m.Store.UpdateAdmin(ctx, adm)
		m.send(ctx, client, cfg, chatID, "✅ اکانت شما از این تلگرام جدا شد.", nil)
		return
	}
	if strings.HasPrefix(text, "/login ") {
		parts := strings.Fields(text)
		if len(parts) < 3 {
			m.send(ctx, client, cfg, chatID, "فرمت صحیح:\n<code>/login username password</code>", nil)
			return
		}
		m.processLogin(ctx, client, cfg, chatID, parts[1], parts[2])
		return
	}
	if strings.HasPrefix(text, "/user ") && (role == "admin" || role == "reseller") {
		uname := strings.TrimSpace(strings.TrimPrefix(text, "/user "))
		m.sendUserCard(ctx, client, cfg, chatID, role, adm, uname)
		return
	}
	if strings.HasPrefix(text, "/status ") {
		parts := strings.Fields(text)
		if len(parts) >= 3 {
			m.sendCustomerStatus(ctx, client, cfg, chatID, parts[1], parts[2])
			return
		}
	}

	// Check interactive awaiting states
	state := m.getPending(chatID)
	m.setPending(chatID, "")
	switch state {
	case "search_user":
		if role == "admin" || role == "reseller" {
			m.sendUserCard(ctx, client, cfg, chatID, role, adm, text)
			return
		}
	case "check_status":
		parts := strings.Fields(text)
		if len(parts) < 2 {
			m.send(ctx, client, cfg, chatID, "لطفاً نام کاربری و رمز عبور را با فاصله ارسال کنید:\nمثال: <code>demo_vpn demo1234</code>", nil)
			return
		}
		m.sendCustomerStatus(ctx, client, cfg, chatID, parts[0], parts[1])
		return
	case "reseller_login":
		parts := strings.Fields(text)
		if len(parts) < 2 {
			m.send(ctx, client, cfg, chatID, "لطفاً نام کاربری و رمز اکانت نمایندگی را با فاصله بفرستید:\nمثال: <code>reseller1 pass123</code>", nil)
			return
		}
		m.processLogin(ctx, client, cfg, chatID, parts[0], parts[1])
		return
	}

	m.sendMainMenu(ctx, client, cfg, chatID, role, adm)
}

func (m *Manager) handleCallback(ctx context.Context, client *http.Client, cfg *models.BotSettings, chatID int64, msgID int64, data string) {
	role, adm := m.resolveRole(ctx, cfg, chatID)

	switch {
	case data == "menu":
		m.sendMainMenu(ctx, client, cfg, chatID, role, adm)

	case data == "stats" && role == "admin":
		st, _ := m.Store.GetDashboardStats(ctx)
		msg := fmt.Sprintf(
			"📊 <b>آمار لحظه‌ای سرور IBS-Next</b>\n\n"+
				"🟢 کاربران آنلاین: <b>%d</b>\n"+
				"👥 کل مشترکین: <b>%d</b> (فعال: %d | منقضی: %d | قفل: %d)\n"+
				"📡 روترهای RAS فعال: <b>%d / %d</b>\n"+
				"🗂 گروه‌ها: <b>%d</b> | نمایندگان: <b>%d</b>\n"+
				"📉 مصرف آنلاین: ↓ %s | ↑ %s\n"+
				"🔐 Auth ۲۴ ساعت: %d ✓ / %d ✗",
			st.OnlineSessions, st.TotalUsers, st.ActiveUsers, st.ExpiredUsers, st.LockedUsers,
			st.ActiveRAS, st.TotalRAS, st.TotalGroups, st.TotalAdmins,
			fmtBytes(st.LiveDownloadBytes), fmtBytes(st.LiveUploadBytes),
			st.RecentAuthAccepts, st.RecentAuthRejects,
		)
		m.send(ctx, client, cfg, chatID, msg, [][]inlineBtn{{{Text: "🔄 بروزرسانی", CallbackData: "stats"}, {Text: "🏠 منوی اصلی", CallbackData: "menu"}}})

	case data == "wallet" && role == "reseller" && adm != nil:
		users, _ := m.Store.ListUsers(ctx, "", "", "")
		myCount := 0
		for _, u := range users {
			if u.OwnerAdminID != nil && *u.OwnerAdminID == adm.ID {
				myCount++
			}
		}
		deps, _ := m.Store.ListDepositLogs(ctx, adm.Username, 5)
		var lines []string
		for _, d := range deps {
			lines = append(lines, fmt.Sprintf("• %+.0f ت (مانده: %.0f) — %s", d.DeltaDeposit, d.BalanceAfter, d.Comment))
		}
		ledger := "تراکنشی ثبت نشده است."
		if len(lines) > 0 {
			ledger = strings.Join(lines, "\n")
		}
		msg := fmt.Sprintf(
			"💰 <b>کیف پول نمایندگی (%s)</b>\n\n"+
				"💵 موجودی فعلی: <b>%.0f تومان</b>\n"+
				"📉 سقف بدهی مجاز: <b>%.0f تومان</b>\n"+
				"🏷 درصد تخفیف شما: <b>%.0f%%</b>\n"+
				"👥 تعداد کاربران شما: <b>%d</b>\n\n"+
				"📜 <b>۵ تراکنش اخیر:</b>\n%s",
			html.EscapeString(adm.Username), adm.DepositBalance, adm.DepositLimit, adm.DiscountPercent, myCount, ledger,
		)
		m.send(ctx, client, cfg, chatID, msg, [][]inlineBtn{{{Text: "🏠 منوی اصلی", CallbackData: "menu"}}})

	case data == "create_pick_group" && (role == "admin" || role == "reseller"):
		groups, _ := m.Store.ListGroups(ctx)
		var rows [][]inlineBtn
		for _, g := range groups {
			if role == "reseller" && adm != nil && len(adm.AllowedGroupIDs) > 0 && !containsID(adm.AllowedGroupIDs, g.ID) {
				continue
			}
			price := g.Price
			if role == "reseller" && adm != nil && adm.DiscountPercent > 0 {
				price = price * (1 - adm.DiscountPercent/100)
			}
			lbl := fmt.Sprintf("%s (%d%s • %.0f ت)", g.Name, g.DurationValue, shortUnit(g.DurationUnit), price)
			rows = append(rows, []inlineBtn{{Text: lbl, CallbackData: "cg:" + g.ID}})
		}
		rows = append(rows, []inlineBtn{{Text: "🏠 بازگشت", CallbackData: "menu"}})
		m.send(ctx, client, cfg, chatID, "➕ <b>ساخت سریع اکانت</b>\nگروه مورد نظر (۱/۳/۶/۱۲ ماهه، ماهانه یا نامحدود) را انتخاب کنید:", rows)

	case strings.HasPrefix(data, "cg:") && (role == "admin" || role == "reseller"):
		gid := strings.TrimPrefix(data, "cg:")
		grp, err := m.Store.GetGroup(ctx, gid)
		if err != nil {
			m.send(ctx, client, cfg, chatID, "❌ گروه یافت نشد.", nil)
			return
		}
		price := grp.Price
		if role == "reseller" && adm != nil && adm.DiscountPercent > 0 {
			price = price * (1 - adm.DiscountPercent/100)
		}
		rows := [][]inlineBtn{
			{
				{Text: "۱ عدد (تک)", CallbackData: fmt.Sprintf("mk:%s:1", gid)},
				{Text: "۵ عدد", CallbackData: fmt.Sprintf("mk:%s:5", gid)},
				{Text: "۱۰ عدد", CallbackData: fmt.Sprintf("mk:%s:10", gid)},
			},
			{{Text: "🔙 انتخاب گروه دیگر", CallbackData: "create_pick_group"}},
		}
		m.send(ctx, client, cfg, chatID, fmt.Sprintf("🗂 گروه: <b>%s</b>\n💵 قیمت هر عدد: <b>%.0f تومان</b>\n\nتعداد اکانت برای ساخت را انتخاب کنید:", html.EscapeString(grp.Name), price), rows)

	case strings.HasPrefix(data, "mk:") && (role == "admin" || role == "reseller"):
		parts := strings.Split(data, ":")
		if len(parts) != 3 {
			return
		}
		gid := parts[1]
		cnt, _ := strconv.Atoi(parts[2])
		if cnt <= 0 || cnt > 20 {
			cnt = 1
		}
		m.createAccountsFromBot(ctx, client, cfg, chatID, role, adm, gid, cnt)

	case data == "search_prompt" && (role == "admin" || role == "reseller"):
		m.setPending(chatID, "search_user")
		m.send(ctx, client, cfg, chatID, "🔍 نام کاربری (Username) را ارسال کنید:", nil)

	case data == "my_users" && (role == "admin" || role == "reseller"):
		users, _ := m.Store.ListUsers(ctx, "", "", "")
		var rows [][]inlineBtn
		shown := 0
		for _, u := range users {
			if role == "reseller" && (adm == nil || u.OwnerAdminID == nil || *u.OwnerAdminID != adm.ID) {
				continue
			}
			icon := "🟢"
			if u.Status != "active" {
				icon = "🔴"
			}
			rows = append(rows, []inlineBtn{{Text: fmt.Sprintf("%s %s", icon, u.Username), CallbackData: "uinfo:" + u.Username}})
			shown++
			if shown >= 15 {
				break
			}
		}
		rows = append(rows, []inlineBtn{{Text: "🔍 جستجوی نام کاربری", CallbackData: "search_prompt"}, {Text: "🏠 منو", CallbackData: "menu"}})
		m.send(ctx, client, cfg, chatID, fmt.Sprintf("👥 <b>آخرین کاربران (%d مورد نمایش داده شد):</b>", shown), rows)

	case strings.HasPrefix(data, "uinfo:") && (role == "admin" || role == "reseller"):
		m.sendUserCard(ctx, client, cfg, chatID, role, adm, strings.TrimPrefix(data, "uinfo:"))

	case strings.HasPrefix(data, "urenew:") && (role == "admin" || role == "reseller"):
		m.renewUserFromBot(ctx, client, cfg, chatID, role, adm, strings.TrimPrefix(data, "urenew:"))

	case strings.HasPrefix(data, "uresetm:") && (role == "admin" || role == "reseller"):
		m.resetMonthlyFromBot(ctx, client, cfg, chatID, role, adm, strings.TrimPrefix(data, "uresetm:"))

	case strings.HasPrefix(data, "ulock:") && (role == "admin" || role == "reseller"):
		m.toggleLockFromBot(ctx, client, cfg, chatID, role, adm, strings.TrimPrefix(data, "ulock:"))

	case strings.HasPrefix(data, "ukick:") && (role == "admin" || role == "reseller"):
		m.kickUserFromBot(ctx, client, cfg, chatID, role, adm, strings.TrimPrefix(data, "ukick:"))

	case data == "online" && (role == "admin" || role == "reseller"):
		m.sendOnlineList(ctx, client, cfg, chatID, role, adm)

	case data == "resellers" && role == "admin":
		m.sendResellersList(ctx, client, cfg, chatID)

	case data == "pending_receipts" && role == "admin":
		m.sendPendingCardReceipts(ctx, client, cfg, chatID)

	case strings.HasPrefix(data, "sib_ok:") && role == "admin":
		orderID := strings.TrimPrefix(data, "sib_ok:")
		m.approveSibVPNOrderFromBot(ctx, client, cfg, chatID, msgID, adm, orderID, "")

	case strings.HasPrefix(data, "sib_pick:") && role == "admin":
		orderID := strings.TrimPrefix(data, "sib_pick:")
		m.sendSibVPNPlanPicker(ctx, client, cfg, chatID, orderID)

	case strings.HasPrefix(data, "sib_ag:") && role == "admin":
		groupID := strings.TrimPrefix(data, "sib_ag:")
		orderID := m.getPendingOrder(chatID)
		m.setPendingOrder(chatID, "")
		if orderID == "" {
			m.send(ctx, client, cfg, chatID, "⚠️ سفارش در حال انتخاب منقضی شد. لطفاً دوباره از لیست فیش‌های در انتظار انتخاب کنید.", [][]inlineBtn{{{Text: "💳 فیش‌های در انتظار", CallbackData: "pending_receipts"}}})
			return
		}
		m.approveSibVPNOrderFromBot(ctx, client, cfg, chatID, msgID, adm, orderID, groupID)

	case strings.HasPrefix(data, "sib_no:") && role == "admin":
		orderID := strings.TrimPrefix(data, "sib_no:")
		m.rejectSibVPNOrderFromBot(ctx, client, cfg, chatID, msgID, adm, orderID)

	case strings.HasPrefix(data, "dep:") && role == "admin":
		parts := strings.Split(data, ":")
		if len(parts) == 3 {
			aid := parts[1]
			delta, _ := strconv.ParseFloat(parts[2], 64)
			if target, err := m.Store.GetAdmin(ctx, aid); err == nil {
				target.DepositBalance += delta
				_ = m.Store.UpdateAdmin(ctx, target)
				_ = m.Store.AppendDepositLog(ctx, &models.DepositLog{
					AdminID:       target.ID,
					AdminUsername: target.Username,
					ActorUsername: "telegram-admin",
					Action:        "bot_deposit",
					DeltaDeposit:  delta,
					BalanceAfter:  target.DepositBalance,
					Comment:       "شارژ اعتبار از ربات تلگرام",
				})
				m.send(ctx, client, cfg, chatID, fmt.Sprintf("✅ اعتبار نماینده <b>%s</b> به مبلغ <b>%+.0f تومان</b> تغییر کرد.\nموجودی جدید: <b>%.0f تومان</b>", html.EscapeString(target.Username), delta, target.DepositBalance), [][]inlineBtn{{{Text: "👥 لیست نمایندگان", CallbackData: "resellers"}, {Text: "🏠 منو", CallbackData: "menu"}}})
			}
		}

	// Customer actions
	case data == "check_status":
		m.setPending(chatID, "check_status")
		m.send(ctx, client, cfg, chatID, "🔎 برای استعلام سرویس، <b>نام کاربری</b> و <b>رمز عبور</b> خود را با یک فاصله ارسال کنید:\n\nمثال:\n<code>demo_vpn demo1234</code>", nil)

	case data == "packages":
		groups, _ := m.Store.ListGroups(ctx)
		var lines []string
		for _, g := range groups {
			lines = append(lines, fmt.Sprintf("📦 <b>%s</b> — %d %s | 💵 %.0f تومان", html.EscapeString(g.Name), g.DurationValue, g.DurationUnit, g.Price))
		}
		extra := ""
		if cfg.PaymentCardInfo != "" {
			extra += "\n\n💳 <b>اطلاعات پرداخت:</b>\n" + html.EscapeString(cfg.PaymentCardInfo)
		}
		if cfg.SupportContact != "" {
			extra += "\n\n📞 <b>پشتیبانی و ثبت سفارش:</b> " + html.EscapeString(cfg.SupportContact)
		}
		m.send(ctx, client, cfg, chatID, "📋 <b>تعرفه‌ها و سرویس‌های موجود:</b>\n\n"+strings.Join(lines, "\n")+extra, [][]inlineBtn{{{Text: "🏠 منوی اصلی", CallbackData: "menu"}}})

	case data == "reseller_login":
		m.setPending(chatID, "reseller_login")
		m.send(ctx, client, cfg, chatID, "🔐 برای ورود به <b>پنل نمایندگی / ادمین</b>، نام کاربری و رمز عبور خود را با یک فاصله ارسال کنید:\n\nمثال:\n<code>reseller1 mypass</code>", nil)
	}
}

func (m *Manager) sendMainMenu(ctx context.Context, client *http.Client, cfg *models.BotSettings, chatID int64, role string, adm *models.Admin) {
	switch role {
	case "admin":
		rows := [][]inlineBtn{
			{{Text: "📊 آمار لحظه‌ای سرور", CallbackData: "stats"}, {Text: "🟢 کاربران آنلاین", CallbackData: "online"}},
			{{Text: "💳 فیش‌های کارت‌به‌کارت در انتظار", CallbackData: "pending_receipts"}},
			{{Text: "➕ ساخت سریع اکانت (تکی/تعدادی)", CallbackData: "create_pick_group"}},
			{{Text: "🔍 جستجوی کاربر", CallbackData: "search_prompt"}, {Text: "👥 آخرین کاربران", CallbackData: "my_users"}},
			{{Text: "💼 مدیریت و شارژ نمایندگان", CallbackData: "resellers"}},
		}
		m.send(ctx, client, cfg, chatID, "🛡 <b>پنل مدیریت IBS-Next در تلگرام</b>\nبه سیستم مرکزی PostgreSQL، RADIUS و سنایی 3X-UI متصل هستید.", rows)

	case "reseller":
		bal := 0.0
		disc := 0.0
		uname := ""
		if adm != nil {
			bal, disc, uname = adm.DepositBalance, adm.DiscountPercent, adm.Username
		}
		rows := [][]inlineBtn{
			{{Text: "➕ خرید / ساخت اکانت جدید", CallbackData: "create_pick_group"}},
			{{Text: "💰 کیف پول و تراکنش‌ها", CallbackData: "wallet"}, {Text: "👥 کاربران من", CallbackData: "my_users"}},
			{{Text: "🔍 جستجوی کاربر من", CallbackData: "search_prompt"}, {Text: "🟢 آنلاین‌های من", CallbackData: "online"}},
		}
		m.send(ctx, client, cfg, chatID, fmt.Sprintf("💼 <b>پنل نمایندگی (%s)</b>\n💰 موجودی اعتبار: <b>%.0f تومان</b> | 🏷 تخفیف: <b>%.0f%%</b>", html.EscapeString(uname), bal, disc), rows)

	default:
		rows := [][]inlineBtn{
			{{Text: "🔎 استعلام وضعیت سرویس و دریافت لینک", CallbackData: "check_status"}},
			{{Text: "📦 مشاهده تعرفه‌ها و خرید سرویس", CallbackData: "packages"}},
			{{Text: "🔐 ورود نمایندگان (Reseller Login)", CallbackData: "reseller_login"}},
		}
		welcome := cfg.WelcomeMessage
		if welcome == "" {
			welcome = "به ربات مدیریت و فروش سرویس IBS-Next خوش آمدید."
		}
		m.send(ctx, client, cfg, chatID, "👋 <b>"+html.EscapeString(welcome)+"</b>\n\nیکی از گزینه‌های زیر را انتخاب کنید:", rows)
	}
}

func (m *Manager) processLogin(ctx context.Context, client *http.Client, cfg *models.BotSettings, chatID int64, username, password string) {
	adm, err := m.Store.GetAdminByUsername(ctx, username)
	if err != nil || !adm.IsActive {
		m.send(ctx, client, cfg, chatID, "❌ نام کاربری یا رمز عبور اشتباه است.", nil)
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(adm.PasswordHash), []byte(password)); err != nil {
		m.send(ctx, client, cfg, chatID, "❌ نام کاربری یا رمز عبور اشتباه است.", nil)
		return
	}
	cid := chatID
	adm.TelegramChatID = &cid
	_ = m.Store.UpdateAdmin(ctx, adm)
	m.send(ctx, client, cfg, chatID, fmt.Sprintf("✅ خوش آمدید <b>%s</b>! اکانت شما (%s) با موفقیت به این تلگرام متصل شد.", html.EscapeString(adm.Username), adm.Role), nil)
	role, _ := m.resolveRole(ctx, cfg, chatID)
	m.sendMainMenu(ctx, client, cfg, chatID, role, adm)
}

func (m *Manager) createAccountsFromBot(ctx context.Context, client *http.Client, cfg *models.BotSettings, chatID int64, role string, adm *models.Admin, groupID string, count int) {
	grp, err := m.Store.GetGroup(ctx, groupID)
	if err != nil {
		m.send(ctx, client, cfg, chatID, "❌ گروه انتخاب‌شده یافت نشد.", nil)
		return
	}

	// Reseller credit check & deduction
	if role == "reseller" && adm != nil {
		if len(adm.AllowedGroupIDs) > 0 && !containsID(adm.AllowedGroupIDs, grp.ID) {
			m.send(ctx, client, cfg, chatID, "❌ شما مجاز به ساخت کاربر در این گروه نیستید.", nil)
			return
		}
		netUnit := grp.Price * (1 - adm.DiscountPercent/100)
		totalCost := netUnit * float64(count)
		if totalCost > 0 {
			if adm.DepositBalance-totalCost < -adm.DepositLimit {
				m.send(ctx, client, cfg, chatID, fmt.Sprintf("❌ <b>اعتبار کافی نیست!</b>\nموجودی شما: %.0f تومان\nهزینه کل: %.0f تومان", adm.DepositBalance, totalCost), nil)
				return
			}
			adm.DepositBalance -= totalCost
			_ = m.Store.UpdateAdmin(ctx, adm)
			_ = m.Store.AppendDepositLog(ctx, &models.DepositLog{
				AdminID:       adm.ID,
				AdminUsername: adm.Username,
				ActorUsername: adm.Username,
				Action:        "bot_create_user",
				DeltaDeposit:  -totalCost,
				BalanceAfter:  adm.DepositBalance,
				Comment:       fmt.Sprintf("ساخت %d اکانت در گروه %s از ربات تلگرام", count, grp.Name),
			})
		}
	}

	prefix := cfg.UsernamePrefix
	if prefix == "" {
		prefix = "vpn"
	}
	uLen := cfg.UsernameLength
	if uLen < 4 {
		uLen = 6
	}
	pLen := cfg.PasswordLength
	if pLen < 4 {
		pLen = 6
	}

	var ownerID *string
	ownerName := "telegram-admin"
	if adm != nil {
		ownerID = &adm.ID
		ownerName = adm.Username
	}

	save := &models.AddUserSave{
		AdminUsername: ownerName,
		GroupID:       &grp.ID,
		GroupName:     grp.Name,
		Comment:       "ساخت از ربات تلگرام",
	}
	if adm != nil {
		save.AdminID = adm.ID
	}

	var outLines []string
	for i := 0; i < count; i++ {
		uname := prefix + genByMode(cfg.UsernameMode, uLen)
		pass := genByMode(cfg.PasswordMode, pLen)
		if cfg.PasswordMode == "same_as_username" {
			pass = uname
		}
		u := &models.User{
			Username:      uname,
			PasswordPlain: pass,
			GroupID:       &grp.ID,
			OwnerAdminID:  ownerID,
			Status:        "active",
			TrafficMode:   "inherit",
			CreditBalance: grp.Price,
			Comment:       "ساخت از ربات تلگرام",
		}
		if err := m.Store.CreateUser(ctx, u); err != nil {
			continue
		}
		if m.XUI != nil && grp.XUIPanelID != nil && *grp.XUIPanelID != "" && grp.XUIInboundID > 0 {
			_ = m.XUI.ProvisionUser(ctx, u, grp, *grp.XUIPanelID, grp.XUIInboundID)
		}
		save.Details = append(save.Details, models.AddUserSaveDetail{
			UserID:        u.ID,
			Username:      u.Username,
			PasswordPlain: u.PasswordPlain,
		})
		block := fmt.Sprintf("👤 <code>%s</code>\n🔑 <code>%s</code>", html.EscapeString(u.Username), html.EscapeString(u.PasswordPlain))
		if u.XUIShareLink != "" {
			block += fmt.Sprintf("\n🔗 <code>%s</code>", html.EscapeString(u.XUIShareLink))
		}
		if u.XUISubURL != "" {
			block += fmt.Sprintf("\n🌐 <code>%s</code>", html.EscapeString(u.XUISubURL))
		}
		outLines = append(outLines, block)
	}
	save.UserCount = len(save.Details)
	_ = m.Store.CreateAddUserSave(ctx, save)

	header := fmt.Sprintf("✅ <b>%d اکانت در گروه %s ساخته شد:</b>\n\n", len(outLines), html.EscapeString(grp.Name))
	m.send(ctx, client, cfg, chatID, header+strings.Join(outLines, "\n──────────\n"), [][]inlineBtn{{{Text: "➕ ساخت مجدد", CallbackData: "create_pick_group"}, {Text: "🏠 منوی اصلی", CallbackData: "menu"}}})
}

func (m *Manager) sendUserCard(ctx context.Context, client *http.Client, cfg *models.BotSettings, chatID int64, role string, adm *models.Admin, username string) {
	u, err := m.Store.GetUserByUsername(ctx, username)
	if err != nil {
		m.send(ctx, client, cfg, chatID, "❌ کاربری با این نام پیدا نشد.", [][]inlineBtn{{{Text: "🏠 منو", CallbackData: "menu"}}})
		return
	}
	if role == "reseller" && (adm == nil || u.OwnerAdminID == nil || *u.OwnerAdminID != adm.ID) {
		m.send(ctx, client, cfg, chatID, "⛔️ این کاربر متعلق به شما نیست.", nil)
		return
	}
	grpName := "—"
	var grp *models.UserGroup
	if u.GroupID != nil {
		if g, err := m.Store.GetGroup(ctx, *u.GroupID); err == nil {
			grp = g
			grpName = g.Name
		}
	}
	expStr := "فعال‌سازی در اولین اتصال"
	if u.ExpiresAt != nil {
		expStr = u.ExpiresAt.Format("2006-01-02")
	}
	mLim := u.MonthlyTrafficLimitBytes
	if mLim == 0 && grp != nil {
		mLim = grp.MonthlyTrafficBytes
	}
	tLim := u.TrafficLimitBytes
	if tLim == 0 && grp != nil {
		tLim = grp.TotalTrafficBytes
	}

	msg := fmt.Sprintf(
		"👤 <b>پروفایل کاربر: %s</b>\n\n"+
			"🔑 رمز عبور: <code>%s</code>\n"+
			"📌 وضعیت: <b>%s</b>\n"+
			"🗂 گروه: <b>%s</b>\n"+
			"📅 انقضا: <code>%s</code>\n"+
			"📊 مصرف ماهانه: <b>%s / %s</b>\n"+
			"💾 مصرف کل: <b>%s / %s</b>",
		html.EscapeString(u.Username), html.EscapeString(u.PasswordPlain), u.Status, html.EscapeString(grpName), expStr,
		fmtBytes(u.MonthlyTrafficUsedBytes), fmtLimit(mLim),
		fmtBytes(u.TrafficUsedBytes), fmtLimit(tLim),
	)
	if u.XUIShareLink != "" {
		msg += fmt.Sprintf("\n\n🔗 <b>لینک 3X-UI:</b>\n<code>%s</code>", html.EscapeString(u.XUIShareLink))
	}

	lockTxt := "🔒 قفل کاربر"
	if u.Status == "locked" {
		lockTxt = "🔓 باز کردن قفل"
	}
	rows := [][]inlineBtn{
		{{Text: "⚡ تمدید ۱ ماه", CallbackData: "urenew:" + u.ID}, {Text: "🔄 ریست حجم ماهانه", CallbackData: "uresetm:" + u.ID}},
		{{Text: lockTxt, CallbackData: "ulock:" + u.ID}, {Text: "🔌 قطع نشست آنلاین", CallbackData: "ukick:" + u.ID}},
		{{Text: "🏠 منوی اصلی", CallbackData: "menu"}},
	}
	m.send(ctx, client, cfg, chatID, msg, rows)
}

func (m *Manager) renewUserFromBot(ctx context.Context, client *http.Client, cfg *models.BotSettings, chatID int64, role string, adm *models.Admin, userID string) {
	u, err := m.Store.GetUser(ctx, userID)
	if err != nil {
		return
	}
	if role == "reseller" && (adm == nil || u.OwnerAdminID == nil || *u.OwnerAdminID != adm.ID) {
		return
	}
	if role == "reseller" && adm != nil && u.GroupID != nil {
		if grp, err := m.Store.GetGroup(ctx, *u.GroupID); err == nil && grp.Price > 0 {
			unit := grp.Price
			if grp.DurationValue > 1 && grp.DurationUnit == "months" {
				unit = grp.Price / float64(grp.DurationValue)
			}
			cost := unit * (1 - adm.DiscountPercent/100)
			if adm.DepositBalance-cost < -adm.DepositLimit {
				m.send(ctx, client, cfg, chatID, "❌ اعتبار نمایندگی برای تمدید کافی نیست.", nil)
				return
			}
			adm.DepositBalance -= cost
			_ = m.Store.UpdateAdmin(ctx, adm)
			_ = m.Store.AppendDepositLog(ctx, &models.DepositLog{
				AdminID:       adm.ID,
				AdminUsername: adm.Username,
				ActorUsername: adm.Username,
				Action:        "bot_renew",
				DeltaDeposit:  -cost,
				BalanceAfter:  adm.DepositBalance,
				Comment:       "تمدید ۱ ماهه " + u.Username + " از تلگرام",
			})
		}
	}
	base := time.Now()
	if u.ExpiresAt != nil && u.ExpiresAt.After(base) {
		base = *u.ExpiresAt
	}
	exp := base.AddDate(0, 1, 0)
	u.ExpiresAt = &exp
	u.MonthlyTrafficUsedBytes = 0
	if u.Status == "expired" {
		u.Status = "active"
	}
	_ = m.Store.UpdateUser(ctx, u)
	if m.XUI != nil {
		_ = m.XUI.ResetUserTraffic(ctx, u)
		_ = m.XUI.SyncUserState(ctx, u)
	}
	m.send(ctx, client, cfg, chatID, fmt.Sprintf("✅ کاربر <b>%s</b> به مدت ۱ ماه تمدید شد (انقضا جدید: %s).", html.EscapeString(u.Username), exp.Format("2006-01-02")), [][]inlineBtn{{{Text: "👤 مشاهده پروفایل", CallbackData: "uinfo:" + u.Username}}})
}

func (m *Manager) resetMonthlyFromBot(ctx context.Context, client *http.Client, cfg *models.BotSettings, chatID int64, role string, adm *models.Admin, userID string) {
	u, err := m.Store.GetUser(ctx, userID)
	if err != nil {
		return
	}
	if role == "reseller" && (adm == nil || u.OwnerAdminID == nil || *u.OwnerAdminID != adm.ID) {
		return
	}
	u.MonthlyTrafficUsedBytes = 0
	next := time.Now().AddDate(0, 1, 0)
	u.MonthlyResetAt = &next
	_ = m.Store.UpdateUser(ctx, u)
	if m.XUI != nil {
		_ = m.XUI.ResetUserTraffic(ctx, u)
	}
	m.send(ctx, client, cfg, chatID, fmt.Sprintf("✅ حجم ماهانه کاربر <b>%s</b> صفر شد.", html.EscapeString(u.Username)), [][]inlineBtn{{{Text: "👤 پروفایل", CallbackData: "uinfo:" + u.Username}}})
}

func (m *Manager) toggleLockFromBot(ctx context.Context, client *http.Client, cfg *models.BotSettings, chatID int64, role string, adm *models.Admin, userID string) {
	u, err := m.Store.GetUser(ctx, userID)
	if err != nil {
		return
	}
	if role == "reseller" && (adm == nil || u.OwnerAdminID == nil || *u.OwnerAdminID != adm.ID) {
		return
	}
	if u.Status == "locked" {
		u.Status = "active"
		u.LockReason = ""
	} else {
		u.Status = "locked"
		u.LockReason = "قفل از ربات تلگرام"
	}
	_ = m.Store.UpdateUser(ctx, u)
	if m.XUI != nil {
		_ = m.XUI.SyncUserState(ctx, u)
	}
	m.send(ctx, client, cfg, chatID, fmt.Sprintf("✅ وضعیت کاربر <b>%s</b> به <b>%s</b> تغییر کرد.", html.EscapeString(u.Username), u.Status), [][]inlineBtn{{{Text: "👤 پروفایل", CallbackData: "uinfo:" + u.Username}}})
}

func (m *Manager) kickUserFromBot(ctx context.Context, client *http.Client, cfg *models.BotSettings, chatID int64, role string, adm *models.Admin, userID string) {
	u, err := m.Store.GetUser(ctx, userID)
	if err != nil {
		return
	}
	if role == "reseller" && (adm == nil || u.OwnerAdminID == nil || *u.OwnerAdminID != adm.ID) {
		return
	}
	sessions, _ := m.Store.ListUserActiveSessions(ctx, u.Username)
	for _, s := range sessions {
		_ = m.Engine.KickSession(ctx, s, "telegram_kick")
	}
	m.send(ctx, client, cfg, chatID, fmt.Sprintf("🔌 دستور قطع اتصال برای %d نشست کاربر <b>%s</b> ارسال شد.", len(sessions), html.EscapeString(u.Username)), nil)
}

func (m *Manager) sendOnlineList(ctx context.Context, client *http.Client, cfg *models.BotSettings, chatID int64, role string, adm *models.Admin) {
	sessions, _ := m.Store.ListActiveSessions(ctx)
	var owned map[string]bool
	if role == "reseller" && adm != nil {
		owned = make(map[string]bool)
		all, _ := m.Store.ListUsers(ctx, "", "", "")
		for _, u := range all {
			if u.OwnerAdminID != nil && *u.OwnerAdminID == adm.ID {
				owned[strings.ToLower(u.Username)] = true
			}
		}
	}
	var lines []string
	for _, s := range sessions {
		if owned != nil && !owned[strings.ToLower(s.Username)] {
			continue
		}
		lines = append(lines, fmt.Sprintf("🟢 <code>%s</code> | %s | ↓%s ↑%s", html.EscapeString(s.Username), s.FramedIPAddress, fmtBytes(s.OutputOctets), fmtBytes(s.InputOctets)))
		if len(lines) >= 20 {
			break
		}
	}
	body := "هیچ کاربر آنلاینی متصل نیست."
	if len(lines) > 0 {
		body = strings.Join(lines, "\n")
	}
	m.send(ctx, client, cfg, chatID, fmt.Sprintf("🟢 <b>کاربران آنلاین (%d):</b>\n\n%s", len(lines), body), [][]inlineBtn{{{Text: "🔄 بروزرسانی", CallbackData: "online"}, {Text: "🏠 منو", CallbackData: "menu"}}})
}

func (m *Manager) sendResellersList(ctx context.Context, client *http.Client, cfg *models.BotSettings, chatID int64) {
	admins, _ := m.Store.ListAdmins(ctx)
	var rows [][]inlineBtn
	var lines []string
	for _, a := range admins {
		if a.Role != "reseller" {
			continue
		}
		lines = append(lines, fmt.Sprintf("💼 <b>%s</b> — موجودی: <b>%.0f ت</b> | تخفیف: %.0f%%", html.EscapeString(a.Username), a.DepositBalance, a.DiscountPercent))
		rows = append(rows, []inlineBtn{
			{Text: fmt.Sprintf("➕ 500K به %s", a.Username), CallbackData: fmt.Sprintf("dep:%s:500000", a.ID)},
			{Text: fmt.Sprintf("➕ 1M به %s", a.Username), CallbackData: fmt.Sprintf("dep:%s:1000000", a.ID)},
		})
	}
	rows = append(rows, []inlineBtn{{Text: "🏠 منوی اصلی", CallbackData: "menu"}})
	body := "هیچ نماینده‌ای ثبت نشده است (از پنل وب بخش نماینده‌ها بسازید)."
	if len(lines) > 0 {
		body = strings.Join(lines, "\n")
	}
	m.send(ctx, client, cfg, chatID, "💼 <b>لیست نمایندگان و شارژ سریع اعتبار:</b>\n\n"+body, rows)
}

func (m *Manager) sendCustomerStatus(ctx context.Context, client *http.Client, cfg *models.BotSettings, chatID int64, username, password string) {
	u, err := m.Store.GetUserByUsername(ctx, username)
	if err != nil || u.PasswordPlain != password {
		m.send(ctx, client, cfg, chatID, "❌ نام کاربری یا رمز عبور اشتباه است.", [][]inlineBtn{{{Text: "🔎 تلاش مجدد", CallbackData: "check_status"}, {Text: "🏠 منو", CallbackData: "menu"}}})
		return
	}
	grpName := "—"
	var grp *models.UserGroup
	if u.GroupID != nil {
		if g, err := m.Store.GetGroup(ctx, *u.GroupID); err == nil {
			grp = g
			grpName = g.Name
		}
	}
	expStr := "شروع از اولین اتصال"
	if u.ExpiresAt != nil {
		expStr = u.ExpiresAt.Format("2006-01-02")
	}
	mLim := u.MonthlyTrafficLimitBytes
	if mLim == 0 && grp != nil {
		mLim = grp.MonthlyTrafficBytes
	}
	tLim := u.TrafficLimitBytes
	if tLim == 0 && grp != nil {
		tLim = grp.TotalTrafficBytes
	}

	msg := fmt.Sprintf(
		"✅ <b>وضعیت اشتراک شما</b>\n\n"+
			"👤 نام کاربری: <code>%s</code>\n"+
			"📌 وضعیت: <b>%s</b>\n"+
			"🗂 سرویس: <b>%s</b>\n"+
			"📅 تاریخ انقضا: <code>%s</code>\n"+
			"📊 مصرف ماهانه: <b>%s از %s</b>\n"+
			"💾 مصرف کل: <b>%s از %s</b>",
		html.EscapeString(u.Username), u.Status, html.EscapeString(grpName), expStr,
		fmtBytes(u.MonthlyTrafficUsedBytes), fmtLimit(mLim),
		fmtBytes(u.TrafficUsedBytes), fmtLimit(tLim),
	)
	if u.XUIShareLink != "" {
		msg += fmt.Sprintf("\n\n🔗 <b>لینک اتصال 3X-UI شما (کلیک برای کپی):</b>\n<code>%s</code>", html.EscapeString(u.XUIShareLink))
	}
	if u.XUISubURL != "" {
		msg += fmt.Sprintf("\n\n🌐 <b>لینک سابسکریپشن:</b>\n<code>%s</code>", html.EscapeString(u.XUISubURL))
	}
	m.send(ctx, client, cfg, chatID, msg, [][]inlineBtn{{{Text: "🏠 منوی اصلی", CallbackData: "menu"}}})
}

func (m *Manager) send(ctx context.Context, client *http.Client, cfg *models.BotSettings, chatID int64, text string, keyboard [][]inlineBtn) {
	payload := map[string]any{
		"chat_id":    chatID,
		"text":       text,
		"parse_mode": "HTML",
	}
	if len(keyboard) > 0 {
		payload["reply_markup"] = map[string]any{"inline_keyboard": keyboard}
	}
	_, _ = callTG(ctx, client, cfg, "sendMessage", payload)
}

func (m *Manager) editMessage(ctx context.Context, client *http.Client, cfg *models.BotSettings, chatID int64, msgID int64, text string) {
	if msgID <= 0 {
		return
	}
	_, _ = callTG(ctx, client, cfg, "editMessageText", map[string]any{
		"chat_id":    chatID,
		"message_id": msgID,
		"text":       text,
		"parse_mode": "HTML",
	})
}

func (m *Manager) setPendingOrder(chatID int64, orderID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.pendingOrder == nil {
		m.pendingOrder = make(map[int64]string)
	}
	if orderID == "" {
		delete(m.pendingOrder, chatID)
	} else {
		m.pendingOrder[chatID] = orderID
	}
}

func (m *Manager) getPendingOrder(chatID int64) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.pendingOrder[chatID]
}

func (m *Manager) sendPendingCardReceipts(ctx context.Context, client *http.Client, cfg *models.BotSettings, chatID int64) {
	orders, err := m.Store.ListSibVPNOrders(ctx, 50)
	if err != nil {
		m.send(ctx, client, cfg, chatID, "❌ خطا در خواندن فیش‌ها از دیتابیس.", nil)
		return
	}
	var pending []*models.SibVPNOrder
	for _, o := range orders {
		if o.Provider == "card_to_card" && o.Status == "pending" {
			pending = append(pending, o)
		}
	}
	if len(pending) == 0 {
		m.send(ctx, client, cfg, chatID, "✅ هیچ فیش کارت‌به‌کارتی در انتظار تایید نیست.", [][]inlineBtn{{{Text: "🏠 منوی اصلی", CallbackData: "menu"}}})
		return
	}

	m.send(ctx, client, cfg, chatID, fmt.Sprintf("💳 <b>%d فیش کارت‌به‌کارت در انتظار تایید:</b>", len(pending)), nil)
	for i, o := range pending {
		if i >= 10 {
			break
		}
		planLabel := o.GroupName
		if planLabel == "" {
			planLabel = "انتخاب نشده"
		}
		text := fmt.Sprintf(
			"💳 <b>فیش کارت‌به‌کارت در انتظار تایید</b>\n\n"+
				"👤 کاربر: <code>%s</code>\n"+
				"📦 پلن: <b>%s</b>\n"+
				"💵 مبلغ: <b>%.0f تومان</b>\n"+
				"🔖 کد پیگیری: <code>%s</code>\n"+
				"🕒 زمان: <code>%s</code>",
			html.EscapeString(o.Username),
			html.EscapeString(planLabel),
			o.AmountToman,
			html.EscapeString(o.ExternalID),
			o.CreatedAt.Format("2006-01-02 15:04"),
		)
		var rows [][]inlineBtn
		if o.GroupID != "" {
			rows = [][]inlineBtn{
				{
					{Text: "✅ تایید و تحویل اکانت", CallbackData: "sib_ok:" + o.ID},
					{Text: "❌ رد فیش", CallbackData: "sib_no:" + o.ID},
				},
				{
					{Text: "📦 تغییر پلن و تایید", CallbackData: "sib_pick:" + o.ID},
				},
			}
		} else {
			rows = [][]inlineBtn{
				{
					{Text: "📦 انتخاب پلن و تحویل اکانت", CallbackData: "sib_pick:" + o.ID},
					{Text: "❌ رد فیش", CallbackData: "sib_no:" + o.ID},
				},
			}
		}
		m.send(ctx, client, cfg, chatID, text, rows)
	}
}

func (m *Manager) sendSibVPNPlanPicker(ctx context.Context, client *http.Client, cfg *models.BotSettings, chatID int64, orderID string) {
	order, err := m.Store.GetSibVPNOrder(ctx, orderID)
	if err != nil {
		m.send(ctx, client, cfg, chatID, "❌ سفارش یافت نشد.", nil)
		return
	}
	if order.Status == "paid" {
		m.send(ctx, client, cfg, chatID, "⚠️ این فیش قبلاً تایید و اکانت تحویل داده شده است.", nil)
		return
	}
	groups, err := m.Store.ListGroups(ctx)
	if err != nil || len(groups) == 0 {
		m.send(ctx, client, cfg, chatID, "❌ هیچ گروه/پلنی در IBSx تعریف نشده است.", nil)
		return
	}
	m.setPendingOrder(chatID, order.ID)
	var rows [][]inlineBtn
	for _, g := range groups {
		lbl := fmt.Sprintf("✅ %s (%d%s • %.0f ت)", g.Name, g.DurationValue, shortUnit(g.DurationUnit), g.Price)
		rows = append(rows, []inlineBtn{{Text: lbl, CallbackData: "sib_ag:" + g.ID}})
	}
	rows = append(rows, []inlineBtn{{Text: "❌ رد فیش", CallbackData: "sib_no:" + order.ID}, {Text: "🏠 منو", CallbackData: "menu"}})
	msg := fmt.Sprintf(
		"📦 <b>انتخاب پلن برای تایید و تحویل اکانت</b>\n\n"+
			"👤 کاربر: <code>%s</code>\n"+
			"🔖 کد پیگیری: <code>%s</code>\n"+
			"💵 مبلغ اعلامی: <b>%.0f تومان</b>\n\n"+
			"پلن مورد نظر برای فعال‌سازی اکانت را انتخاب کنید:",
		html.EscapeString(order.Username),
		html.EscapeString(order.ExternalID),
		order.AmountToman,
	)
	m.send(ctx, client, cfg, chatID, msg, rows)
}

func (m *Manager) approveSibVPNOrderFromBot(ctx context.Context, client *http.Client, cfg *models.BotSettings, chatID int64, msgID int64, adm *models.Admin, orderID string, overrideGroupID string) {
	order, err := m.Store.GetSibVPNOrder(ctx, orderID)
	if err != nil {
		m.send(ctx, client, cfg, chatID, "❌ سفارش مورد نظر یافت نشد.", nil)
		return
	}
	if order.Status == "paid" {
		m.editMessage(ctx, client, cfg, chatID, msgID, fmt.Sprintf("✅ فیش کاربر <code>%s</code> قبلاً تایید و تحویل داده شده است.", html.EscapeString(order.Username)))
		return
	}

	groupID := strings.TrimSpace(overrideGroupID)
	if groupID == "" {
		groupID = strings.TrimSpace(order.GroupID)
	}
	if groupID == "" {
		m.sendSibVPNPlanPicker(ctx, client, cfg, chatID, order.ID)
		return
	}

	u, err := m.Store.GetUser(ctx, order.UserID)
	if err != nil {
		u, err = m.Store.GetUserByUsername(ctx, order.Username)
		if err != nil {
			m.send(ctx, client, cfg, chatID, "❌ کاربر سفارش در دیتابیس یافت نشد.", nil)
			return
		}
	}
	grp, err := m.Store.GetGroup(ctx, groupID)
	if err != nil {
		m.sendSibVPNPlanPicker(ctx, client, cfg, chatID, order.ID)
		return
	}

	now := time.Now()
	gid := grp.ID
	u.GroupID = &gid
	u.Status = "active"
	u.LockReason = ""
	u.TrafficMode = "inherit"
	u.TrafficUsedBytes = 0
	u.MonthlyTrafficUsedBytes = 0
	if grp.TrafficMode == "monthly" || grp.TrafficMode == "monthly_and_total" {
		nextReset := now.AddDate(0, 1, 0)
		u.MonthlyResetAt = &nextReset
	}

	base := now
	if u.ExpiresAt != nil && u.ExpiresAt.After(now) {
		base = *u.ExpiresAt
	}
	u.ExpiresAt = models.AddDuration(base, grp.DurationValue, grp.DurationUnit)

	if err := m.Store.UpdateUser(ctx, u); err != nil {
		m.send(ctx, client, cfg, chatID, "❌ خطا در فعال‌سازی کاربر: "+html.EscapeString(err.Error()), nil)
		return
	}

	if m.XUI != nil && grp.XUIPanelID != nil && *grp.XUIPanelID != "" && grp.XUIInboundID > 0 {
		_ = m.XUI.ProvisionUser(ctx, u, grp, *grp.XUIPanelID, grp.XUIInboundID)
		_ = m.XUI.ResetUserTraffic(ctx, u)
	}

	paidAt := now
	order.Status = "paid"
	order.PaidAt = &paidAt
	order.GroupID = grp.ID
	order.GroupName = grp.Name
	if order.AmountToman <= 0 && grp.Price > 0 {
		order.AmountToman = grp.Price
	}
	_ = m.Store.UpdateSibVPNOrder(ctx, order)

	adminID := "telegram-admin"
	adminName := "telegram-admin"
	if adm != nil {
		adminID = adm.ID
		adminName = adm.Username
	}
	_ = m.Store.AppendCreditLog(ctx, &models.CreditLog{
		UserID:        u.ID,
		Username:      u.Username,
		AdminID:       adminID,
		AdminUsername: adminName,
		Action:        "card_to_card_approved",
		DeltaCredit:   order.AmountToman,
		Comment:       fmt.Sprintf("تایید فیش کارت‌به‌کارت %s (کد پیگیری: %s) از ربات تلگرام", grp.Name, order.ExternalID),
		CreatedAt:     now,
	})
	_ = m.Store.AppendAuditLog(ctx, &models.AuditLog{
		AdminID:       adminID,
		AdminUsername: adminName,
		Action:        "sibvpn_card_approved",
		EntityType:    "sibvpn_order",
		EntityID:      order.ID,
		Details: map[string]string{
			"username":      u.Username,
			"group_name":    grp.Name,
			"tracking_code": order.ExternalID,
		},
		CreatedAt: now,
	})

	expStr := "نامحدود"
	if u.ExpiresAt != nil {
		expStr = u.ExpiresAt.Format("2006-01-02")
	}
	doneMsg := fmt.Sprintf(
		"✅ <b>فیش تایید و اکانت تحویل داده شد!</b>\n\n"+
			"👤 کاربر: <code>%s</code>\n"+
			"📦 پلن فعال‌شده: <b>%s</b>\n"+
			"📅 تاریخ انقضا: <code>%s</code>\n"+
			"🔖 کد پیگیری: <code>%s</code>\n"+
			"👮 تاییدکننده: <b>%s</b>\n\n"+
			"🚀 سرورها و پروتکل‌ها بلافاصله در اپلیکیشن SibVPN کاربر فعال شدند.",
		html.EscapeString(u.Username),
		html.EscapeString(grp.Name),
		expStr,
		html.EscapeString(order.ExternalID),
		html.EscapeString(adminName),
	)
	if u.XUIShareLink != "" {
		doneMsg += fmt.Sprintf("\n\n🔗 <b>لینک Xray/3X-UI:</b>\n<code>%s</code>", html.EscapeString(u.XUIShareLink))
	}
	m.editMessage(ctx, client, cfg, chatID, msgID, doneMsg)

	// Notify the customer on Telegram too if they previously linked their Telegram chat ID
	if u.TelegramChatID != nil && *u.TelegramChatID != 0 {
		custMsg := fmt.Sprintf(
			"🎉 <b>اشتراک SibVPN شما با موفقیت فعال شد!</b>\n\n"+
				"👤 نام کاربری: <code>%s</code>\n"+
				"📦 پلن: <b>%s</b>\n"+
				"📅 اعتبار تا: <code>%s</code>\n\n"+
				"کافی است وارد اپلیکیشن SibVPN شده و دکمه اتصال را بزنید.",
			html.EscapeString(u.Username),
			html.EscapeString(grp.Name),
			expStr,
		)
		m.send(ctx, client, cfg, *u.TelegramChatID, custMsg, nil)
	}
}

func (m *Manager) rejectSibVPNOrderFromBot(ctx context.Context, client *http.Client, cfg *models.BotSettings, chatID int64, msgID int64, adm *models.Admin, orderID string) {
	order, err := m.Store.GetSibVPNOrder(ctx, orderID)
	if err != nil {
		m.send(ctx, client, cfg, chatID, "❌ سفارش یافت نشد.", nil)
		return
	}
	if order.Status == "paid" {
		m.send(ctx, client, cfg, chatID, "⚠️ این فیش قبلاً تایید و تحویل داده شده است و قابل رد نیست.", nil)
		return
	}
	order.Status = "rejected"
	_ = m.Store.UpdateSibVPNOrder(ctx, order)

	adminID := "telegram-admin"
	adminName := "telegram-admin"
	if adm != nil {
		adminID = adm.ID
		adminName = adm.Username
	}
	_ = m.Store.AppendAuditLog(ctx, &models.AuditLog{
		AdminID:       adminID,
		AdminUsername: adminName,
		Action:        "sibvpn_card_rejected",
		EntityType:    "sibvpn_order",
		EntityID:      order.ID,
		Details: map[string]string{
			"username":      order.Username,
			"tracking_code": order.ExternalID,
		},
		CreatedAt: time.Now(),
	})

	rejectMsg := fmt.Sprintf(
		"❌ <b>فیش کارت‌به‌کارت رد شد</b>\n\n"+
			"👤 کاربر: <code>%s</code>\n"+
			"🔖 کد پیگیری: <code>%s</code>\n"+
			"👮 بررسی‌کننده: <b>%s</b>",
		html.EscapeString(order.Username),
		html.EscapeString(order.ExternalID),
		html.EscapeString(adminName),
	)
	m.editMessage(ctx, client, cfg, chatID, msgID, rejectMsg)
}

func (m *Manager) setPending(chatID int64, state string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if state == "" {
		delete(m.pending, chatID)
	} else {
		m.pending[chatID] = state
	}
}

func (m *Manager) getPending(chatID int64) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.pending[chatID]
}

func buildHTTPClient(proxyRaw string, timeout time.Duration) *http.Client {
	tr := &http.Transport{}
	if strings.TrimSpace(proxyRaw) != "" {
		if pu, err := url.Parse(strings.TrimSpace(proxyRaw)); err == nil {
			tr.Proxy = http.ProxyURL(pu)
		}
	}
	return &http.Client{Transport: tr, Timeout: timeout}
}

func callTG(ctx context.Context, client *http.Client, cfg *models.BotSettings, method string, payload any) ([]byte, error) {
	base := strings.TrimRight(strings.TrimSpace(cfg.APIBaseURL), "/")
	if base == "" {
		base = "https://api.telegram.org"
	}
	endpoint := fmt.Sprintf("%s/bot%s/%s", base, strings.TrimSpace(cfg.BotToken), method)

	var body io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, body)
	if err != nil {
		return nil, err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

func genByMode(mode string, length int) string {
	charset := "0123456789"
	switch mode {
	case "random_alpha":
		charset = "abcdefghjkmnpqrstuvwxyz"
	case "random_alnum":
		charset = "abcdefghjkmnpqrstuvwxyz23456789"
	case "random_strong":
		charset = "abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789@#$"
	}
	var b strings.Builder
	max := big.NewInt(int64(len(charset)))
	for i := 0; i < length; i++ {
		idx, _ := rand.Int(rand.Reader, max)
		b.WriteByte(charset[idx.Int64()])
	}
	return b.String()
}

func fmtBytes(b int64) string {
	if b <= 0 {
		return "0 B"
	}
	units := []string{"B", "KB", "MB", "GB", "TB"}
	val := float64(b)
	idx := 0
	for val >= 1024 && idx < len(units)-1 {
		val /= 1024
		idx++
	}
	return fmt.Sprintf("%.2f %s", val, units[idx])
}

func fmtLimit(b int64) string {
	if b <= 0 {
		return "∞ نامحدود"
	}
	return fmtBytes(b)
}

func shortUnit(u string) string {
	switch u {
	case "months":
		return "M"
	case "days":
		return "D"
	case "hours":
		return "H"
	case "years":
		return "Y"
	default:
		return ""
	}
}

func containsID(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}
