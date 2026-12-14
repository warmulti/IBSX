package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/ibs-next/backend/internal/models"
)

func isReseller(r *http.Request) bool {
	return strings.EqualFold(getClaims(r).Role, "reseller")
}

func canAccessUser(r *http.Request, u *models.User) bool {
	if !isReseller(r) {
		return true
	}
	c := getClaims(r)
	return u.OwnerAdminID != nil && *u.OwnerAdminID == c.AdminID
}

// chargeReseller validates reseller deposit balance + allowed negative limit + discount,
// deducts the net amount atomically, and logs a DepositLog entry.
func (s *Server) chargeReseller(ctx context.Context, r *http.Request, grossCost float64, action, comment string) error {
	if !isReseller(r) || grossCost <= 0 {
		return nil
	}
	c := getClaims(r)
	adm, err := s.Store.GetAdmin(ctx, c.AdminID)
	if err != nil {
		return fmt.Errorf("reseller account not found")
	}
	if !adm.IsActive {
		return fmt.Errorf("حساب نمایندگی غیرفعال است")
	}

	netCost := grossCost
	if adm.DiscountPercent > 0 && adm.DiscountPercent <= 100 {
		netCost = grossCost * (1.0 - adm.DiscountPercent/100.0)
	}

	if adm.DepositBalance-netCost < -adm.DepositLimit {
		return fmt.Errorf("اعتبار نمایندگی کافی نیست (موجودی: %.0f، سقف بدهی: %.0f، هزینه پس از تخفیف: %.0f)",
			adm.DepositBalance, adm.DepositLimit, netCost)
	}

	adm.DepositBalance -= netCost
	if err := s.Store.UpdateAdmin(ctx, adm); err != nil {
		return err
	}
	_ = s.Store.AppendDepositLog(ctx, &models.DepositLog{
		AdminID:       adm.ID,
		AdminUsername: adm.Username,
		ActorUsername: adm.Username,
		Action:        action,
		DeltaDeposit:  -netCost,
		BalanceAfter:  adm.DepositBalance,
		Comment:       comment,
	})
	return nil
}

func (s *Server) checkResellerGroupAndQuota(ctx context.Context, r *http.Request, groupID *string, addCount int) error {
	if !isReseller(r) {
		return nil
	}
	c := getClaims(r)
	adm, err := s.Store.GetAdmin(ctx, c.AdminID)
	if err != nil {
		return fmt.Errorf("reseller not found")
	}
	if len(adm.AllowedGroupIDs) > 0 && groupID != nil && *groupID != "" {
		allowed := false
		for _, gid := range adm.AllowedGroupIDs {
			if gid == *groupID {
				allowed = true
				break
			}
		}
		if !allowed {
			return fmt.Errorf("شما مجاز به ساخت کاربر در این گروه نیستید")
		}
	}
	if adm.MaxUsers > 0 {
		all, _ := s.Store.ListUsers(ctx, "", "", "")
		owned := 0
		for _, u := range all {
			if u.OwnerAdminID != nil && *u.OwnerAdminID == adm.ID {
				owned++
			}
		}
		if owned+addCount > adm.MaxUsers {
			return fmt.Errorf("سقف مجاز تعداد کاربران شما (%d عدد) پر شده است", adm.MaxUsers)
		}
	}
	return nil
}

// handleResellerSummary returns wallet balance, discount, user stats, and recent transactions for the logged-in reseller.
func (s *Server) handleResellerSummary(w http.ResponseWriter, r *http.Request) {
	c := getClaims(r)
	adm, err := s.Store.GetAdmin(r.Context(), c.AdminID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "admin not found")
		return
	}
	allUsers, _ := s.Store.ListUsers(r.Context(), "", "", "")
	ownedNames := make(map[string]bool)
	var total, active, expired, locked int
	for _, u := range allUsers {
		if isReseller(r) && (u.OwnerAdminID == nil || *u.OwnerAdminID != adm.ID) {
			continue
		}
		total++
		ownedNames[strings.ToLower(u.Username)] = true
		switch u.Status {
		case "active":
			active++
		case "expired":
			expired++
		case "locked", "disabled":
			locked++
		}
	}
	sessions, _ := s.Store.ListActiveSessions(r.Context())
	online := 0
	for _, sess := range sessions {
		if !isReseller(r) || ownedNames[strings.ToLower(sess.Username)] {
			online++
		}
	}
	depLogs, _ := s.Store.ListDepositLogs(r.Context(), adm.Username, 30)

	writeJSON(w, http.StatusOK, map[string]any{
		"admin":        adm,
		"total_users":  total,
		"active_users": active,
		"expired_users": expired,
		"locked_users": locked,
		"online_users": online,
		"deposit_logs": depLogs,
	})
}

// --- Sanaei 3X-UI Panel Endpoints ---

func (s *Server) handleListXUIPanels(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListXUIPanels(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	// Strip secrets for resellers
	if isReseller(r) {
		for _, p := range list {
			p.Password = ""
			p.APIKey = ""
		}
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateXUIPanel(w http.ResponseWriter, r *http.Request) {
	var p models.XUIPanel
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	p.Name = strings.TrimSpace(p.Name)
	p.BaseURL = strings.TrimSpace(p.BaseURL)
	p.APIKey = strings.TrimSpace(p.APIKey)
	if p.Name == "" || p.BaseURL == "" {
		writeErr(w, http.StatusBadRequest, "name and base_url are required")
		return
	}
	if p.APIKey == "" && (strings.TrimSpace(p.Username) == "" || strings.TrimSpace(p.Password) == "") {
		writeErr(w, http.StatusBadRequest, "either api_key or username+password is required")
		return
	}
	p.IsActive = true
	if err := s.Store.CreateXUIPanel(r.Context(), &p); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	s.audit(r, "create_xui_panel", "xui_panel", p.Name, map[string]string{"url": p.BaseURL})
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) handleUpdateXUIPanel(w http.ResponseWriter, r *http.Request) {
	existing, err := s.Store.GetXUIPanel(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "3X-UI panel not found")
		return
	}
	p := *existing
	p.Password = ""
	p.APIKey = ""
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	p.ID = existing.ID
	p.APIKey = strings.TrimSpace(p.APIKey)
	if p.SyncIntervalSec <= 0 {
		p.SyncIntervalSec = 60
	}
	if err := s.Store.UpdateXUIPanel(r.Context(), &p); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(r, "update_xui_panel", "xui_panel", p.Name, nil)
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleDeleteXUIPanel(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.DeleteXUIPanel(r.Context(), r.PathValue("id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(r, "delete_xui_panel", "xui_panel", r.PathValue("id"), nil)
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *Server) handleTestXUIPanel(w http.ResponseWriter, r *http.Request) {
	panel, err := s.Store.GetXUIPanel(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "3X-UI panel not found")
		return
	}
	if s.XUI == nil {
		writeErr(w, http.StatusInternalServerError, "3X-UI manager not initialized")
		return
	}
	inbounds, err := s.XUI.TestPanel(r.Context(), panel)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "message": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"message":  fmt.Sprintf("اتصال به پنل سنایی 3X-UI برقرار شد (%d Inbound یافت شد)", len(inbounds)),
		"inbounds": inbounds,
	})
}

func (s *Server) handleListXUIInbounds(w http.ResponseWriter, r *http.Request) {
	panel, err := s.Store.GetXUIPanel(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "3X-UI panel not found")
		return
	}
	inbounds, err := s.XUI.TestPanel(r.Context(), panel)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, inbounds)
}

func (s *Server) handleSyncXUIPanel(w http.ResponseWriter, r *http.Request) {
	panel, err := s.Store.GetXUIPanel(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "3X-UI panel not found")
		return
	}
	synced, err := s.XUI.SyncPanel(r.Context(), panel)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"synced_users": synced})
}

func (s *Server) handleProvisionUserXUI(w http.ResponseWriter, r *http.Request) {
	var body struct {
		XUIPanelID   string `json:"xui_panel_id"`
		XUIInboundID int    `json:"xui_inbound_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	u, err := s.Store.GetUser(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "user not found")
		return
	}
	if !canAccessUser(r, u) {
		writeErr(w, http.StatusForbidden, "دسترسی غیرمجاز به کاربر دیگران")
		return
	}
	var grp *models.UserGroup
	if u.GroupID != nil && *u.GroupID != "" {
		grp, _ = s.Store.GetGroup(r.Context(), *u.GroupID)
	}
	panelID := body.XUIPanelID
	inboundID := body.XUIInboundID
	if panelID == "" && u.XUIPanelID != nil {
		panelID = *u.XUIPanelID
		inboundID = u.XUIInboundID
	}
	if panelID == "" && grp != nil && grp.XUIPanelID != nil {
		panelID = *grp.XUIPanelID
		inboundID = grp.XUIInboundID
	}
	if panelID == "" || inboundID <= 0 {
		writeErr(w, http.StatusBadRequest, "xui_panel_id و xui_inbound_id الزامی هستند")
		return
	}
	if err := s.XUI.ProvisionUser(r.Context(), u, grp, panelID, inboundID); err != nil {
		writeErr(w, http.StatusBadGateway, "خطا در ساخت کلاینت روی 3X-UI: "+err.Error())
		return
	}
	s.audit(r, "provision_xui_user", "user", u.Username, map[string]string{"panel_id": panelID, "inbound_id": fmt.Sprintf("%d", inboundID)})
	writeJSON(w, http.StatusOK, u)
}

// --- Native Telegram Bot Settings Endpoints ---

func (s *Server) handleGetBotSettings(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.Store.GetBotSettings(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	var status map[string]any
	if s.Bot != nil {
		status = s.Bot.Status()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"settings": cfg,
		"runtime":  status,
	})
}

func (s *Server) handleSaveBotSettings(w http.ResponseWriter, r *http.Request) {
	var cfg models.BotSettings
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if err := s.Store.SaveBotSettings(r.Context(), &cfg); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	var reloadErr string
	if s.Bot != nil {
		if err := s.Bot.Reload(r.Context()); err != nil {
			reloadErr = err.Error()
		}
	}
	updated, _ := s.Store.GetBotSettings(r.Context())
	var status map[string]any
	if s.Bot != nil {
		status = s.Bot.Status()
	}
	s.audit(r, "update_telegram_bot", "bot", fmt.Sprintf("enabled=%v", cfg.Enabled), nil)
	writeJSON(w, http.StatusOK, map[string]any{
		"settings": updated,
		"runtime":  status,
		"error":    reloadErr,
	})
}

func (s *Server) handleTestBotSettings(w http.ResponseWriter, r *http.Request) {
	var cfg models.BotSettings
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if cfg.BotToken == "" {
		if ex, err := s.Store.GetBotSettings(r.Context()); err == nil {
			cfg.BotToken = ex.BotToken
		}
	}
	if s.Bot == nil {
		writeErr(w, http.StatusInternalServerError, "bot manager unavailable")
		return
	}
	botUser, err := s.Bot.TestConfig(r.Context(), &cfg)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "message": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"bot_username": botUser,
		"message":      fmt.Sprintf("اتصال به ربات تلگرام @%s با موفقیت برقرار شد!", botUser),
	})
}
