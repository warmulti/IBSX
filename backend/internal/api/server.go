package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/ibs-next/backend/internal/billing"
	"github.com/ibs-next/backend/internal/config"
	"github.com/ibs-next/backend/internal/ibsngimport"
	"github.com/ibs-next/backend/internal/models"
	"github.com/ibs-next/backend/internal/radius/dict"
	"github.com/ibs-next/backend/internal/ras"
	"github.com/ibs-next/backend/internal/store"
	"github.com/ibs-next/backend/internal/tgbot"
	"github.com/ibs-next/backend/internal/xui"
	"golang.org/x/crypto/bcrypt"
)

type Server struct {
	Store       store.Repository
	Engine      *billing.Engine
	RAS         *ras.Manager
	Dict        *dict.Registry
	XUI         *xui.Manager
	Bot         *tgbot.Manager
	JWTSecret   []byte
	CORSOrigins []string
	SibVPN      config.SibVPNAppConfig

	sseMu      sync.RWMutex
	sseClients map[chan string]struct{}
}

func NewServer(st store.Repository, eng *billing.Engine, rasMgr *ras.Manager, reg *dict.Registry, xuiMgr *xui.Manager, botMgr *tgbot.Manager, jwtSecret string, corsOrigins []string) *Server {
	s := &Server{
		Store:       st,
		Engine:      eng,
		RAS:         rasMgr,
		Dict:        reg,
		XUI:         xuiMgr,
		Bot:         botMgr,
		JWTSecret:   []byte(jwtSecret),
		CORSOrigins: corsOrigins,
		sseClients:  make(map[chan string]struct{}),
	}
	eng.OnEvent = s.BroadcastEvent
	return s
}

func (s *Server) BroadcastEvent(eventType string, payload any) {
	b, err := json.Marshal(map[string]any{
		"type":      eventType,
		"timestamp": time.Now().Format(time.RFC3339),
		"data":      payload,
	})
	if err != nil {
		return
	}
	msg := string(b)
	s.sseMu.RLock()
	defer s.sseMu.RUnlock()
	for ch := range s.sseClients {
		select {
		case ch <- msg:
		default:
		}
	}
}

func (s *Server) audit(r *http.Request, action, entityType, entityID string, details map[string]string) {
	c := getClaims(r)
	_ = s.Store.AppendAuditLog(r.Context(), &models.AuditLog{
		AdminID:       c.AdminID,
		AdminUsername: c.Username,
		Action:        action,
		EntityType:    entityType,
		EntityID:      entityID,
		Details:       details,
		IPAddress:     r.RemoteAddr,
		CreatedAt:     time.Now(),
	})
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "ibs-next", "time": time.Now()})
	})
	mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)

	// SibVPN Mobile Client App API (hot-toggled live from Web Admin Panel -> Settings -> SibVPN, or ENABLE_SIBVPN_API=true)
	mux.HandleFunc("GET /api/v1/sibvpn/config", s.requireSibVPNEnabled(s.handleClientPublicConfig))
	mux.HandleFunc("POST /api/v1/sibvpn/register", s.requireSibVPNEnabled(s.handleClientRegister))
	mux.HandleFunc("POST /api/v1/sibvpn/login", s.requireSibVPNEnabled(s.handleClientLogin))
	mux.HandleFunc("GET /api/v1/sibvpn/profile", s.requireSibVPNEnabled(s.subscriberAuthMiddleware(s.handleClientProfile)))
	mux.HandleFunc("GET /api/v1/sibvpn/sub", s.requireSibVPNEnabled(s.subscriberAuthMiddleware(s.handleClientSubscription)))
	mux.HandleFunc("GET /api/v1/sibvpn/plans", s.requireSibVPNEnabled(s.subscriberAuthMiddleware(s.handleClientPlans)))
	mux.HandleFunc("POST /api/v1/sibvpn/orders/crypto", s.requireSibVPNEnabled(s.subscriberAuthMiddleware(s.handleClientCreateCryptoOrder)))
	mux.HandleFunc("POST /api/v1/sibvpn/payment-receipt", s.requireSibVPNEnabled(s.subscriberAuthMiddleware(s.handleClientPaymentReceipt)))
	mux.HandleFunc("POST /api/v1/sibvpn/webhook/nowpayments", s.handleNowPaymentsWebhook)
	mux.HandleFunc("POST /api/v1/sibvpn/webhook/coinpayments", s.handleCoinPaymentsWebhook)

	// Legacy alias routes
	mux.HandleFunc("POST /api/v1/client/login", s.requireSibVPNEnabled(s.handleClientLogin))
	mux.HandleFunc("GET /api/v1/client/profile", s.requireSibVPNEnabled(s.subscriberAuthMiddleware(s.handleClientProfile)))
	mux.HandleFunc("GET /api/v1/client/sub", s.requireSibVPNEnabled(s.subscriberAuthMiddleware(s.handleClientSubscription)))

	authed := func(h http.HandlerFunc) http.HandlerFunc {
		return s.authMiddleware(h)
	}
	adminOnly := func(h http.HandlerFunc) http.HandlerFunc {
		return s.authMiddleware(func(w http.ResponseWriter, r *http.Request) {
			if isReseller(r) {
				writeErr(w, http.StatusForbidden, "این بخش فقط برای ادمین اصلی مجاز است")
				return
			}
			h(w, r)
		})
	}

	mux.HandleFunc("GET /api/v1/auth/me", authed(s.handleMe))
	mux.HandleFunc("GET /api/v1/dashboard/stats", authed(s.handleDashboardStats))
	mux.HandleFunc("GET /api/v1/reseller/summary", authed(s.handleResellerSummary))
	mux.HandleFunc("GET /api/v1/events/stream", authed(s.handleSSE))

	// Users + IBSng User Info, Account Creator (Single/Batch), Add User Saves & 3X-UI Provisioning
	mux.HandleFunc("GET /api/v1/users", authed(s.handleListUsers))
	mux.HandleFunc("POST /api/v1/users", authed(s.handleCreateUser))
	mux.HandleFunc("POST /api/v1/users/batch", authed(s.handleBatchCreateUsers))
	mux.HandleFunc("POST /api/v1/users/import", authed(s.handleImportUsers))
	mux.HandleFunc("POST /api/v1/users/bulk-delete", authed(s.handleBulkDeleteUsers))
	mux.HandleFunc("POST /api/v1/users/preview-pattern", authed(s.handlePreviewAccountPattern))
	mux.HandleFunc("GET /api/v1/users/lookup/{username}", authed(s.handleUserInfoByUsername))
	mux.HandleFunc("GET /api/v1/users/{id}", authed(s.handleGetUser))
	mux.HandleFunc("PUT /api/v1/users/{id}", authed(s.handleUpdateUser))
	mux.HandleFunc("DELETE /api/v1/users/{id}", authed(s.handleDeleteUser))
	mux.HandleFunc("POST /api/v1/users/{id}/recharge", authed(s.handleRechargeUser))
	mux.HandleFunc("POST /api/v1/users/{id}/lock", authed(s.handleLockUser))
	mux.HandleFunc("POST /api/v1/users/{id}/reset-monthly", authed(s.handleResetMonthly))
	mux.HandleFunc("POST /api/v1/users/{id}/kick", authed(s.handleKickUser))
	mux.HandleFunc("POST /api/v1/users/{id}/provision-xui", authed(s.handleProvisionUserXUI))

	mux.HandleFunc("GET /api/v1/user-saves", authed(s.handleListUserSaves))
	mux.HandleFunc("GET /api/v1/user-saves/{id}", authed(s.handleGetUserSave))

	// Groups (1/3/6/12 Month, Unlimited, Monthly/Total Traffic, optional 3X-UI binding)
	mux.HandleFunc("GET /api/v1/groups", authed(s.handleListGroups))
	mux.HandleFunc("POST /api/v1/groups", adminOnly(s.handleCreateGroup))
	mux.HandleFunc("PUT /api/v1/groups/{id}", adminOnly(s.handleUpdateGroup))
	mux.HandleFunc("DELETE /api/v1/groups/{id}", adminOnly(s.handleDeleteGroup))

	// Admins & Resellers
	mux.HandleFunc("GET /api/v1/admins", adminOnly(s.handleListAdmins))
	mux.HandleFunc("POST /api/v1/admins", adminOnly(s.handleCreateAdmin))
	mux.HandleFunc("PUT /api/v1/admins/{id}", adminOnly(s.handleUpdateAdmin))
	mux.HandleFunc("DELETE /api/v1/admins/{id}", adminOnly(s.handleDeleteAdmin))
	mux.HandleFunc("POST /api/v1/admins/{id}/deposit", adminOnly(s.handleChangeDeposit))

	// Sanaei 3X-UI Panels
	mux.HandleFunc("GET /api/v1/xui-panels", authed(s.handleListXUIPanels))
	mux.HandleFunc("POST /api/v1/xui-panels", adminOnly(s.handleCreateXUIPanel))
	mux.HandleFunc("PUT /api/v1/xui-panels/{id}", adminOnly(s.handleUpdateXUIPanel))
	mux.HandleFunc("DELETE /api/v1/xui-panels/{id}", adminOnly(s.handleDeleteXUIPanel))
	mux.HandleFunc("POST /api/v1/xui-panels/{id}/test", adminOnly(s.handleTestXUIPanel))
	mux.HandleFunc("GET /api/v1/xui-panels/{id}/inbounds", authed(s.handleListXUIInbounds))
	mux.HandleFunc("POST /api/v1/xui-panels/{id}/sync", adminOnly(s.handleSyncXUIPanel))

	// Charge Plans
	mux.HandleFunc("GET /api/v1/plans", authed(s.handleListPlans))
	mux.HandleFunc("POST /api/v1/plans", adminOnly(s.handleCreatePlan))
	mux.HandleFunc("PUT /api/v1/plans/{id}", adminOnly(s.handleUpdatePlan))
	mux.HandleFunc("DELETE /api/v1/plans/{id}", adminOnly(s.handleDeletePlan))

	// IP Pools
	mux.HandleFunc("GET /api/v1/ip-pools", authed(s.handleListIPPools))
	mux.HandleFunc("POST /api/v1/ip-pools", adminOnly(s.handleCreateIPPool))
	mux.HandleFunc("DELETE /api/v1/ip-pools/{id}", adminOnly(s.handleDeleteIPPool))

	// RAS / NAS Devices
	mux.HandleFunc("GET /api/v1/ras", adminOnly(s.handleListRAS))
	mux.HandleFunc("POST /api/v1/ras", adminOnly(s.handleCreateRAS))
	mux.HandleFunc("PUT /api/v1/ras/{id}", adminOnly(s.handleUpdateRAS))
	mux.HandleFunc("DELETE /api/v1/ras/{id}", adminOnly(s.handleDeleteRAS))
	mux.HandleFunc("GET /api/v1/ras/vendors", authed(s.handleListVendors))
	mux.HandleFunc("POST /api/v1/ras/{id}/test", adminOnly(s.handleTestRAS))
	mux.HandleFunc("GET /api/v1/ras/{id}/remote-sessions", adminOnly(s.handleRemoteSessions))

	// VSA Dictionaries
	mux.HandleFunc("GET /api/v1/dictionaries", adminOnly(s.handleListDictionaries))
	mux.HandleFunc("POST /api/v1/dictionaries", adminOnly(s.handleCreateDictionary))
	mux.HandleFunc("DELETE /api/v1/dictionaries/{id}", adminOnly(s.handleDeleteDictionary))

	// Online Sessions
	mux.HandleFunc("GET /api/v1/sessions", authed(s.handleListSessions))
	mux.HandleFunc("POST /api/v1/sessions/{id}/kick", authed(s.handleKickSession))
	mux.HandleFunc("POST /api/v1/sessions/{id}/rate-limit", adminOnly(s.handleChangeSessionRate))

	// Reports & Logs
	mux.HandleFunc("GET /api/v1/logs/connections", authed(s.handleListConnectionLogs))
	mux.HandleFunc("GET /api/v1/reports/usages", authed(s.handleListUsages))
	mux.HandleFunc("GET /api/v1/logs/auth", authed(s.handleListAuthLogs))
	mux.HandleFunc("GET /api/v1/logs/credit", authed(s.handleListCreditLogs))
	mux.HandleFunc("GET /api/v1/logs/deposits", authed(s.handleListDepositLogs))
	mux.HandleFunc("GET /api/v1/logs/audit", adminOnly(s.handleListAuditLogs))

	// Settings: Clean Reports, IBSng Database Restore & Native Telegram Bot
	mux.HandleFunc("POST /api/v1/settings/clean-reports", adminOnly(s.handleCleanReports))
	mux.HandleFunc("POST /api/v1/settings/restore-ibsng", adminOnly(s.handleRestoreIBSng))
	mux.HandleFunc("GET /api/v1/bot/settings", adminOnly(s.handleGetBotSettings))
	mux.HandleFunc("PUT /api/v1/bot/settings", adminOnly(s.handleSaveBotSettings))
	mux.HandleFunc("POST /api/v1/bot/test", adminOnly(s.handleTestBotSettings))

	// Admin Web UI endpoints for managing SibVPN App Settings, OpenVPN Profiles & Automated Crypto Orders (zero .env edits)
	mux.HandleFunc("GET /api/v1/sibvpn/admin/settings", adminOnly(s.handleAdminGetSibVPNSettings))
	mux.HandleFunc("PUT /api/v1/sibvpn/admin/settings", adminOnly(s.handleAdminSaveSibVPNSettings))
	mux.HandleFunc("POST /api/v1/sibvpn/admin/test-crypto", adminOnly(s.handleAdminTestCryptoGateway))
	mux.HandleFunc("GET /api/v1/sibvpn/admin/orders", adminOnly(s.handleAdminListSibVPNOrders))
	mux.HandleFunc("POST /api/v1/sibvpn/admin/orders/{id}/approve", adminOnly(s.handleAdminApproveSibVPNOrder))
	mux.HandleFunc("POST /api/v1/sibvpn/admin/orders/{id}/reject", adminOnly(s.handleAdminRejectSibVPNOrder))
	mux.HandleFunc("GET /api/v1/sibvpn/admin/ovpn", adminOnly(s.handleAdminListOvpnProfiles))
	mux.HandleFunc("POST /api/v1/sibvpn/admin/ovpn", adminOnly(s.handleAdminCreateOvpnProfile))
	mux.HandleFunc("PUT /api/v1/sibvpn/admin/ovpn/{id}/toggle", adminOnly(s.handleAdminToggleOvpnProfile))
	mux.HandleFunc("DELETE /api/v1/sibvpn/admin/ovpn/{id}", adminOnly(s.handleAdminDeleteOvpnProfile))

	return s.corsMiddleware(mux)
}

type ctxKey string

const ctxAdminKey ctxKey = "adminClaims"

type adminClaims struct {
	AdminID  string `json:"admin_id"`
	Username string `json:"username"`
	Role     string `json:"role"`
	jwt.RegisteredClaims
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	admin, err := s.Store.GetAdminByUsername(r.Context(), strings.TrimSpace(body.Username))
	if err != nil || !admin.IsActive {
		writeErr(w, http.StatusUnauthorized, "invalid username or password")
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(admin.PasswordHash), []byte(body.Password)); err != nil {
		writeErr(w, http.StatusUnauthorized, "invalid username or password")
		return
	}

	claims := adminClaims{
		AdminID:  admin.ID,
		Username: admin.Username,
		Role:     admin.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(24 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Subject:   admin.ID,
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := tok.SignedString(s.JWTSecret)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "token signing failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"token": signed, "admin": admin})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	c := getClaims(r)
	admin, err := s.Store.GetAdminByUsername(r.Context(), c.Username)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "admin not found")
		return
	}
	writeJSON(w, http.StatusOK, admin)
}

func (s *Server) handleDashboardStats(w http.ResponseWriter, r *http.Request) {
	st, err := s.Store.GetDashboardStats(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch := make(chan string, 32)
	s.sseMu.Lock()
	s.sseClients[ch] = struct{}{}
	s.sseMu.Unlock()
	defer func() {
		s.sseMu.Lock()
		delete(s.sseClients, ch)
		s.sseMu.Unlock()
	}()

	fmt.Fprintf(w, "event: connected\ndata: {\"ok\":true}\n\n")
	flusher.Flush()

	keepalive := time.NewTicker(20 * time.Second)
	defer keepalive.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case msg := <-ch:
			fmt.Fprintf(w, "data: %s\n\n", msg)
			flusher.Flush()
		case <-keepalive.C:
			fmt.Fprintf(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

// --- Users ---
func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, err := s.Store.ListUsers(r.Context(), q.Get("search"), q.Get("status"), q.Get("group_id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if isReseller(r) {
		c := getClaims(r)
		filtered := make([]*models.User, 0, len(list))
		for _, u := range list {
			if u.OwnerAdminID != nil && *u.OwnerAdminID == c.AdminID {
				filtered = append(filtered, u)
			}
		}
		list = filtered
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleUserInfoByUsername(w http.ResponseWriter, r *http.Request) {
	uname := strings.TrimSpace(r.PathValue("username"))
	u, err := s.Store.GetUserByUsername(r.Context(), uname)
	if err != nil {
		writeErr(w, http.StatusNotFound, "user not found")
		return
	}
	if !canAccessUser(r, u) {
		writeErr(w, http.StatusForbidden, "شما فقط به کاربران خودتان دسترسی دارید")
		return
	}
	var grp *models.UserGroup
	if u.GroupID != nil && *u.GroupID != "" {
		grp, _ = s.Store.GetGroup(r.Context(), *u.GroupID)
	}
	sessions, _ := s.Store.ListUserActiveSessions(r.Context(), u.Username)
	cdrs, _ := s.Store.ListConnectionLogs(r.Context(), u.Username, 30)
	credits, _ := s.Store.ListCreditLogs(r.Context(), u.Username, 30)
	auths, _ := s.Store.ListAuthLogs(r.Context(), u.Username, 30)

	writeJSON(w, http.StatusOK, map[string]any{
		"user":            u,
		"group":           grp,
		"active_sessions": sessions,
		"connection_logs": cdrs,
		"credit_logs":     credits,
		"auth_logs":       auths,
	})
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var u models.User
	if err := json.NewDecoder(r.Body).Decode(&u); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	u.Username = strings.TrimSpace(u.Username)
	if u.Username == "" || u.PasswordPlain == "" {
		writeErr(w, http.StatusBadRequest, "username and password_plain are required")
		return
	}
	if err := s.checkResellerGroupAndQuota(r.Context(), r, u.GroupID, 1); err != nil {
		writeErr(w, http.StatusForbidden, err.Error())
		return
	}

	var grp *models.UserGroup
	if u.GroupID != nil && *u.GroupID != "" {
		grp, _ = s.Store.GetGroup(r.Context(), *u.GroupID)
	}
	if grp != nil && grp.Price > 0 {
		if err := s.chargeReseller(r.Context(), r, grp.Price, "create_user", fmt.Sprintf("ساخت کاربر %s (گروه %s)", u.Username, grp.Name)); err != nil {
			writeErr(w, http.StatusPaymentRequired, err.Error())
			return
		}
	}

	claims := getClaims(r)
	u.OwnerAdminID = &claims.AdminID
	if err := s.Store.CreateUser(r.Context(), &u); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeErr(w, http.StatusConflict, "username already exists")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	// Auto-provision on Sanaei 3X-UI if user or group is linked to a 3X-UI panel + inbound!
	if s.XUI != nil {
		pID, inbID := "", 0
		if u.XUIPanelID != nil && *u.XUIPanelID != "" && u.XUIInboundID > 0 {
			pID, inbID = *u.XUIPanelID, u.XUIInboundID
		} else if grp != nil && grp.XUIPanelID != nil && *grp.XUIPanelID != "" && grp.XUIInboundID > 0 {
			pID, inbID = *grp.XUIPanelID, grp.XUIInboundID
		}
		if pID != "" && inbID > 0 {
			_ = s.XUI.ProvisionUser(r.Context(), &u, grp, pID, inbID)
		}
	}

	s.audit(r, "create_user", "user", u.Username, map[string]string{"traffic_mode": u.TrafficMode})
	writeJSON(w, http.StatusCreated, u)
}

func (s *Server) handleListUserSaves(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	list, err := s.Store.ListAddUserSaves(r.Context(), limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if isReseller(r) {
		c := getClaims(r)
		var mine []*models.AddUserSave
		for _, sv := range list {
			if sv.AdminID == c.AdminID {
				mine = append(mine, sv)
			}
		}
		list = mine
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleGetUserSave(w http.ResponseWriter, r *http.Request) {
	sv, err := s.Store.GetAddUserSave(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "save batch not found")
		return
	}
	if isReseller(r) && sv.AdminID != getClaims(r).AdminID {
		writeErr(w, http.StatusForbidden, "دسترسی غیرمجاز")
		return
	}
	writeJSON(w, http.StatusOK, sv)
}

func (s *Server) handleGetUser(w http.ResponseWriter, r *http.Request) {
	u, err := s.Store.GetUser(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "user not found")
		return
	}
	if !canAccessUser(r, u) {
		writeErr(w, http.StatusForbidden, "دسترسی غیرمجاز")
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) handleUpdateUser(w http.ResponseWriter, r *http.Request) {
	existing, err := s.Store.GetUser(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "user not found")
		return
	}
	if !canAccessUser(r, existing) {
		writeErr(w, http.StatusForbidden, "دسترسی غیرمجاز")
		return
	}
	// Start from existing record so omitted fields (3X-UI bindings, usage counters, timestamps) are preserved.
	u := *existing
	if err := json.NewDecoder(r.Body).Decode(&u); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	u.ID = existing.ID
	u.Username = existing.Username
	u.OwnerAdminID = existing.OwnerAdminID
	if u.PasswordPlain == "" {
		u.PasswordPlain = existing.PasswordPlain
	}
	if err := s.Store.UpdateUser(r.Context(), &u); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if s.XUI != nil {
		_ = s.XUI.SyncUserState(r.Context(), &u)
	}
	s.audit(r, "update_user", "user", u.Username, map[string]string{"status": u.Status})
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	u, err := s.Store.GetUser(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "user not found")
		return
	}
	if !canAccessUser(r, u) {
		writeErr(w, http.StatusForbidden, "دسترسی غیرمجاز")
		return
	}
	// Kick any active sessions before deleting the subscriber
	if s.Engine != nil {
		if sessions, sErr := s.Store.ListUserActiveSessions(r.Context(), u.Username); sErr == nil {
			for _, sess := range sessions {
				_ = s.Engine.KickSession(r.Context(), sess, "user_deleted")
			}
		}
	}
	if s.XUI != nil {
		_ = s.XUI.DeleteUserFromPanel(r.Context(), u)
	}
	if err := s.Store.DeleteUser(r.Context(), id); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(r, "delete_user", "user", u.Username, nil)
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *Server) handleBulkDeleteUsers(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.IDs) == 0 {
		writeErr(w, http.StatusBadRequest, "ids list is required")
		return
	}
	deleted := 0
	for _, id := range body.IDs {
		u, err := s.Store.GetUser(r.Context(), id)
		if err != nil || !canAccessUser(r, u) {
			continue
		}
		if s.Engine != nil {
			if sessions, sErr := s.Store.ListUserActiveSessions(r.Context(), u.Username); sErr == nil {
				for _, sess := range sessions {
					_ = s.Engine.KickSession(r.Context(), sess, "user_deleted")
				}
			}
		}
		if s.XUI != nil {
			_ = s.XUI.DeleteUserFromPanel(r.Context(), u)
		}
		if err := s.Store.DeleteUser(r.Context(), id); err == nil {
			deleted++
			s.audit(r, "delete_user", "user", u.Username, map[string]string{"bulk": "true"})
		}
	}
	writeJSON(w, http.StatusOK, map[string]int{"deleted": deleted})
}

func (s *Server) handleLockUser(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Lock   bool   `json:"lock"`
		Reason string `json:"reason"`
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
		writeErr(w, http.StatusForbidden, "دسترسی غیرمجاز")
		return
	}
	if body.Lock {
		u.Status = "locked"
		u.LockReason = body.Reason
	} else {
		u.Status = "active"
		u.LockReason = ""
	}
	if err := s.Store.UpdateUser(r.Context(), u); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if s.XUI != nil {
		_ = s.XUI.SyncUserState(r.Context(), u)
	}
	s.audit(r, "lock_user", "user", u.Username, map[string]string{"locked": strconv.FormatBool(body.Lock), "reason": body.Reason})
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) handleResetMonthly(w http.ResponseWriter, r *http.Request) {
	u, err := s.Store.GetUser(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "user not found")
		return
	}
	if !canAccessUser(r, u) {
		writeErr(w, http.StatusForbidden, "دسترسی غیرمجاز")
		return
	}
	u.MonthlyTrafficUsedBytes = 0
	next := time.Now().AddDate(0, 1, 0)
	u.MonthlyResetAt = &next
	if err := s.Store.UpdateUser(r.Context(), u); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if s.XUI != nil {
		_ = s.XUI.ResetUserTraffic(r.Context(), u)
	}
	s.audit(r, "reset_monthly_traffic", "user", u.Username, nil)
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) handleRechargeUser(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AddTrafficGB        float64 `json:"add_traffic_gb"`
		AddMonthlyTrafficGB float64 `json:"add_monthly_traffic_gb"`
		AddTimeHours        float64 `json:"add_time_hours"`
		AddDays             int     `json:"add_days"`
		AddMonths           int     `json:"add_months"`
		AddCredit           float64 `json:"add_credit"`
		ResetUsage          bool    `json:"reset_usage"`
		ResetMonthlyUsage   bool    `json:"reset_monthly_usage"`
		GroupID             *string `json:"group_id"`
		Comment             string  `json:"comment"`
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
		writeErr(w, http.StatusForbidden, "دسترسی غیرمجاز")
		return
	}

	// Calculate renewal cost for resellers based on group price
	if isReseller(r) {
		var grp *models.UserGroup
		gid := u.GroupID
		if body.GroupID != nil && *body.GroupID != "" {
			gid = body.GroupID
		}
		if gid != nil && *gid != "" {
			grp, _ = s.Store.GetGroup(r.Context(), *gid)
		}
		if grp != nil && grp.Price > 0 {
			mult := 1.0
			if body.AddMonths > 0 && grp.DurationValue > 0 && grp.DurationUnit == "months" {
				mult = float64(body.AddMonths) / float64(grp.DurationValue)
			}
			if err := s.chargeReseller(r.Context(), r, grp.Price*mult, "recharge_user", fmt.Sprintf("تمدید کاربر %s (%s)", u.Username, body.Comment)); err != nil {
				writeErr(w, http.StatusPaymentRequired, err.Error())
				return
			}
		}
	}

	deltaBytes := int64(body.AddTrafficGB * 1024 * 1024 * 1024)
	deltaMonthlyBytes := int64(body.AddMonthlyTrafficGB * 1024 * 1024 * 1024)
	deltaSec := int64(body.AddTimeHours * 3600)

	if body.GroupID != nil && *body.GroupID != "" {
		if grp, err := s.Store.GetGroup(r.Context(), *body.GroupID); err == nil {
			u.GroupID = body.GroupID
			if body.AddMonths == 0 && body.AddDays == 0 && grp.DurationValue > 0 && grp.DurationUnit == "months" {
				body.AddMonths = grp.DurationValue
			}
		}
	}

	if body.ResetUsage {
		u.TrafficUsedBytes = 0
		u.MonthlyTrafficUsedBytes = 0
		u.TimeUsedSeconds = 0
	} else if body.ResetMonthlyUsage {
		u.MonthlyTrafficUsedBytes = 0
	}
	if deltaBytes > 0 {
		u.TrafficLimitBytes += deltaBytes
	}
	if deltaMonthlyBytes > 0 {
		u.MonthlyTrafficLimitBytes += deltaMonthlyBytes
	}
	if deltaSec > 0 {
		u.TimeLimitSeconds += deltaSec
	}
	if body.AddMonths > 0 || body.AddDays > 0 {
		base := time.Now()
		if u.ExpiresAt != nil && u.ExpiresAt.After(base) {
			base = *u.ExpiresAt
		}
		exp := base.AddDate(0, body.AddMonths, body.AddDays)
		u.ExpiresAt = &exp
	}
	u.CreditBalance += body.AddCredit
	if u.Status == "expired" {
		u.Status = "active"
	}

	if err := s.Store.UpdateUser(r.Context(), u); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if s.XUI != nil {
		if body.ResetUsage || body.ResetMonthlyUsage {
			_ = s.XUI.ResetUserTraffic(r.Context(), u)
		}
		_ = s.XUI.SyncUserState(r.Context(), u)
	}
	claims := getClaims(r)
	_ = s.Store.AppendCreditLog(r.Context(), &models.CreditLog{
		UserID:        u.ID,
		Username:      u.Username,
		AdminID:       claims.AdminID,
		AdminUsername: claims.Username,
		Action:        "recharge",
		DeltaCredit:   body.AddCredit,
		DeltaBytes:    deltaBytes + deltaMonthlyBytes,
		DeltaSeconds:  deltaSec,
		Comment:       body.Comment,
	})
	s.audit(r, "recharge_user", "user", u.Username, map[string]string{"comment": body.Comment})
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) handleKickUser(w http.ResponseWriter, r *http.Request) {
	u, err := s.Store.GetUser(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "user not found")
		return
	}
	if !canAccessUser(r, u) {
		writeErr(w, http.StatusForbidden, "دسترسی غیرمجاز")
		return
	}
	sessions, _ := s.Store.ListUserActiveSessions(r.Context(), u.Username)
	kicked := 0
	var errs []string
	for _, sess := range sessions {
		if err := s.Engine.KickSession(r.Context(), sess, "admin_kick"); err != nil {
			errs = append(errs, err.Error())
		} else {
			kicked++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"kicked": kicked, "errors": errs})
}

// --- Groups ---
func (s *Server) handleListGroups(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListGroups(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if isReseller(r) {
		if adm, err := s.Store.GetAdmin(r.Context(), getClaims(r).AdminID); err == nil && len(adm.AllowedGroupIDs) > 0 {
			allowed := make(map[string]bool)
			for _, id := range adm.AllowedGroupIDs {
				allowed[id] = true
			}
			var filtered []*models.UserGroup
			for _, g := range list {
				if allowed[g.ID] {
					filtered = append(filtered, g)
				}
			}
			list = filtered
		}
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateGroup(w http.ResponseWriter, r *http.Request) {
	var g models.UserGroup
	if err := json.NewDecoder(r.Body).Decode(&g); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if strings.TrimSpace(g.Name) == "" {
		writeErr(w, http.StatusBadRequest, "group name is required")
		return
	}
	claims := getClaims(r)
	g.OwnerAdminID = &claims.AdminID
	if err := s.Store.CreateGroup(r.Context(), &g); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(r, "create_group", "group", g.Name, map[string]string{
		"duration":     fmt.Sprintf("%d %s", g.DurationValue, g.DurationUnit),
		"traffic_mode": g.TrafficMode,
	})
	writeJSON(w, http.StatusCreated, g)
}

func (s *Server) handleUpdateGroup(w http.ResponseWriter, r *http.Request) {
	var g models.UserGroup
	if err := json.NewDecoder(r.Body).Decode(&g); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	g.ID = r.PathValue("id")
	if err := s.Store.UpdateGroup(r.Context(), &g); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(r, "update_group", "group", g.Name, nil)
	writeJSON(w, http.StatusOK, g)
}

func (s *Server) handleDeleteGroup(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.DeleteGroup(r.Context(), r.PathValue("id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(r, "delete_group", "group", r.PathValue("id"), nil)
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// --- Admins & Resellers ---
func (s *Server) handleListAdmins(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListAdmins(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateAdmin(w http.ResponseWriter, r *http.Request) {
	var a models.Admin
	if err := json.NewDecoder(r.Body).Decode(&a); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	a.Username = strings.TrimSpace(a.Username)
	if a.Username == "" || a.PasswordPlain == "" {
		writeErr(w, http.StatusBadRequest, "username and password are required")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(a.PasswordPlain), bcrypt.DefaultCost)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "hash error")
		return
	}
	a.PasswordHash = string(hash)
	a.PasswordPlain = ""
	if a.Role == "" {
		a.Role = "reseller"
	}
	a.IsActive = true
	claims := getClaims(r)
	a.ParentID = &claims.AdminID
	if err := s.Store.CreateAdmin(r.Context(), &a); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	s.audit(r, "create_admin", "admin", a.Username, map[string]string{"role": a.Role})
	writeJSON(w, http.StatusCreated, a)
}

func (s *Server) handleUpdateAdmin(w http.ResponseWriter, r *http.Request) {
	existing, err := s.Store.GetAdmin(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "admin not found")
		return
	}
	a := *existing
	a.PasswordPlain = ""
	if err := json.NewDecoder(r.Body).Decode(&a); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	a.ID = existing.ID
	a.Username = existing.Username
	if a.PasswordPlain != "" {
		hash, _ := bcrypt.GenerateFromPassword([]byte(a.PasswordPlain), bcrypt.DefaultCost)
		a.PasswordHash = string(hash)
		a.PasswordPlain = ""
	}
	if err := s.Store.UpdateAdmin(r.Context(), &a); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(r, "update_admin", "admin", a.Username, nil)
	writeJSON(w, http.StatusOK, a)
}

func (s *Server) handleDeleteAdmin(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.Store.DeleteAdmin(r.Context(), id); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(r, "delete_admin", "admin", id, nil)
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *Server) handleChangeDeposit(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Delta   float64 `json:"delta"`
		Comment string  `json:"comment"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	adm, err := s.Store.GetAdmin(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "admin not found")
		return
	}
	adm.DepositBalance += body.Delta
	if err := s.Store.UpdateAdmin(r.Context(), adm); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	claims := getClaims(r)
	_ = s.Store.AppendDepositLog(r.Context(), &models.DepositLog{
		AdminID:       adm.ID,
		AdminUsername: adm.Username,
		ActorUsername: claims.Username,
		Action:        "change_deposit",
		DeltaDeposit:  body.Delta,
		BalanceAfter:  adm.DepositBalance,
		Comment:       body.Comment,
	})
	s.audit(r, "change_deposit", "admin", adm.Username, map[string]string{"delta": fmt.Sprintf("%.2f", body.Delta)})
	writeJSON(w, http.StatusOK, adm)
}

// --- Plans ---
func (s *Server) handleListPlans(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListPlans(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreatePlan(w http.ResponseWriter, r *http.Request) {
	var p models.ChargePlan
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if p.SimultaneousUse <= 0 {
		p.SimultaneousUse = 1
	}
	if p.InterimIntervalSec <= 0 {
		p.InterimIntervalSec = 60
	}
	p.IsActive = true
	if err := s.Store.CreatePlan(r.Context(), &p); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) handleUpdatePlan(w http.ResponseWriter, r *http.Request) {
	var p models.ChargePlan
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	p.ID = r.PathValue("id")
	if err := s.Store.UpdatePlan(r.Context(), &p); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleDeletePlan(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.DeletePlan(r.Context(), r.PathValue("id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// --- IP Pools ---
func (s *Server) handleListIPPools(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListIPPools(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateIPPool(w http.ResponseWriter, r *http.Request) {
	var p models.IPPool
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if err := s.Store.CreateIPPool(r.Context(), &p); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(r, "create_ip_pool", "ip_pool", p.Name, nil)
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) handleDeleteIPPool(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.DeleteIPPool(r.Context(), r.PathValue("id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// --- RAS Devices ---
func (s *Server) handleListRAS(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListRAS(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateRAS(w http.ResponseWriter, r *http.Request) {
	var d models.RASDevice
	if err := json.NewDecoder(r.Body).Decode(&d); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if d.Name == "" || d.IPAddress == "" || d.RadiusSecret == "" {
		writeErr(w, http.StatusBadRequest, "name, ip_address, and radius_secret are required")
		return
	}
	if d.Vendor == "" {
		d.Vendor = "generic"
	}
	if d.CoAPort <= 0 {
		d.CoAPort = 3799
	}
	if err := s.Store.CreateRAS(r.Context(), &d); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(r, "create_ras", "ras", d.Name, map[string]string{"ip": d.IPAddress, "vendor": d.Vendor})
	writeJSON(w, http.StatusCreated, d)
}

func (s *Server) handleUpdateRAS(w http.ResponseWriter, r *http.Request) {
	existing, err := s.Store.GetRAS(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "RAS not found")
		return
	}
	d := *existing
	d.RadiusSecret = ""
	d.APIPassword = ""
	if err := json.NewDecoder(r.Body).Decode(&d); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	d.ID = existing.ID
	if d.CoAPort <= 0 {
		d.CoAPort = 3799
	}
	if err := s.Store.UpdateRAS(r.Context(), &d); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(r, "update_ras", "ras", d.Name, map[string]string{"ip": d.IPAddress, "vendor": d.Vendor})
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) handleDeleteRAS(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.DeleteRAS(r.Context(), r.PathValue("id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *Server) handleListVendors(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"vendors": s.RAS.SupportedVendors()})
}

func (s *Server) handleTestRAS(w http.ResponseWriter, r *http.Request) {
	dev, err := s.Store.GetRAS(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "RAS not found")
		return
	}
	res := s.RAS.Get(dev.Vendor).TestConnection(r.Context(), dev)
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleRemoteSessions(w http.ResponseWriter, r *http.Request) {
	dev, err := s.Store.GetRAS(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "RAS not found")
		return
	}
	list, err := s.RAS.Get(dev.Vendor).FetchOnlineSessions(r.Context(), dev)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// --- VSA Dictionaries ---
func (s *Server) handleListDictionaries(w http.ResponseWriter, r *http.Request) {
	custom, _ := s.Store.ListVSAs(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"builtin": s.Dict.ListAll(),
		"custom":  custom,
	})
}

func (s *Server) handleCreateDictionary(w http.ResponseWriter, r *http.Request) {
	var v models.VSADictionaryEntry
	if err := json.NewDecoder(r.Body).Decode(&v); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if v.VendorName == "" || v.VendorID == 0 || v.AttrName == "" || v.AttrID == 0 {
		writeErr(w, http.StatusBadRequest, "vendor_name, vendor_id, attr_name, and attr_id are required")
		return
	}
	if err := s.Store.CreateVSA(r.Context(), &v); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Dict.RegisterVSA(dict.VSADef{
		VendorName:  v.VendorName,
		VendorID:    v.VendorID,
		AttrName:    v.AttrName,
		AttrID:      v.AttrID,
		DataType:    v.DataType,
		Description: v.Description,
	})
	writeJSON(w, http.StatusCreated, v)
}

func (s *Server) handleDeleteDictionary(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.DeleteVSA(r.Context(), r.PathValue("id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// --- Online Sessions ---
func (s *Server) handleListSessions(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListActiveSessions(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if isReseller(r) {
		c := getClaims(r)
		allUsers, _ := s.Store.ListUsers(r.Context(), "", "", "")
		owned := make(map[string]bool)
		for _, u := range allUsers {
			if u.OwnerAdminID != nil && *u.OwnerAdminID == c.AdminID {
				owned[strings.ToLower(u.Username)] = true
			}
		}
		var mine []*models.ActiveSession
		for _, sess := range list {
			if owned[strings.ToLower(sess.Username)] {
				mine = append(mine, sess)
			}
		}
		list = mine
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleKickSession(w http.ResponseWriter, r *http.Request) {
	sess, err := s.Store.GetActiveSessionByID(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "session not found")
		return
	}
	err = s.Engine.KickSession(r.Context(), sess, "admin_manual_kick")
	if err != nil {
		if r.URL.Query().Get("force") == "true" {
			_ = s.Store.DeleteActiveSession(r.Context(), sess.AcctUniqueID)
			writeJSON(w, http.StatusOK, map[string]any{"kicked": true, "forced": true, "warning": err.Error()})
			return
		}
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"kicked": true})
}

func (s *Server) handleChangeSessionRate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		DownloadKbps int `json:"download_kbps"`
		UploadKbps   int `json:"upload_kbps"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	sess, err := s.Store.GetActiveSessionByID(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "session not found")
		return
	}
	dev, err := s.Store.GetRAS(r.Context(), sess.RASID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "RAS not found")
		return
	}
	if err := s.RAS.Get(dev.Vendor).ChangeRateLimit(r.Context(), dev, sess, body.DownloadKbps, body.UploadKbps); err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	sess.CurrentRateLimit = fmt.Sprintf("%dk/%dk", body.UploadKbps, body.DownloadKbps)
	_ = s.Store.UpsertActiveSession(r.Context(), sess)
	writeJSON(w, http.StatusOK, sess)
}

// --- Reports & Logs ---
func (s *Server) handleListConnectionLogs(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	list, err := s.Store.ListConnectionLogs(r.Context(), r.URL.Query().Get("username"), limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleListUsages(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	list, err := s.Store.ListUsageSummaries(r.Context(), limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleListAuthLogs(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	list, err := s.Store.ListAuthLogs(r.Context(), r.URL.Query().Get("username"), limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleListCreditLogs(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	list, err := s.Store.ListCreditLogs(r.Context(), r.URL.Query().Get("username"), limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleListDepositLogs(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	targetAdmin := r.URL.Query().Get("admin")
	if isReseller(r) {
		targetAdmin = getClaims(r).Username
	}
	list, err := s.Store.ListDepositLogs(r.Context(), targetAdmin, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleListAuditLogs(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	list, err := s.Store.ListAuditLogs(r.Context(), limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// --- Settings: Clean Reports & IBSng Database Restore ---
func (s *Server) handleCleanReports(w http.ResponseWriter, r *http.Request) {
	var body struct {
		OlderThanDays int `json:"older_than_days"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if body.OlderThanDays < 1 {
		body.OlderThanDays = 30
	}
	cutoff := time.Now().AddDate(0, 0, -body.OlderThanDays)
	removed, err := s.Store.CleanLogsBefore(r.Context(), cutoff)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(r, "clean_reports", "logs", strconv.Itoa(body.OlderThanDays)+"d", map[string]string{"removed": strconv.FormatInt(removed, 10)})
	writeJSON(w, http.StatusOK, map[string]any{"removed": removed, "cutoff": cutoff})
}

func (s *Server) handleRestoreIBSng(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(128 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, "failed to parse upload: "+err.Error())
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "missing 'file' field")
		return
	}
	defer file.Close()

	opts := ibsngimport.Options{
		DryRun:        r.FormValue("dry_run") == "true",
		ConflictMode:  r.FormValue("conflict_mode"),
		ImportCDRs:    r.FormValue("import_cdrs") == "true",
		DefaultSecret: r.FormValue("default_secret"),
	}

	report, err := ibsngimport.RestoreFromReader(r.Context(), s.Store, file, opts)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if !opts.DryRun {
		s.audit(r, "restore_ibsng_db", "database", header.Filename, map[string]string{
			"users_imported":  strconv.Itoa(report.UsersImported),
			"groups_imported": strconv.Itoa(report.GroupsImported),
			"ras_imported":    strconv.Itoa(report.RASImported),
		})
	}
	writeJSON(w, http.StatusOK, report)
}

// --- Middleware & Helpers ---
func (s *Server) authMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rawTok := ""
		if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
			rawTok = strings.TrimPrefix(h, "Bearer ")
		} else if q := r.URL.Query().Get("token"); q != "" {
			rawTok = q
		}
		if rawTok == "" {
			writeErr(w, http.StatusUnauthorized, "missing bearer token")
			return
		}
		claims := &adminClaims{}
		tok, err := jwt.ParseWithClaims(rawTok, claims, func(_ *jwt.Token) (any, error) {
			return s.JWTSecret, nil
		})
		if err != nil || !tok.Valid {
			writeErr(w, http.StatusUnauthorized, "invalid or expired token")
			return
		}
		ctx := context.WithValue(r.Context(), ctxAdminKey, claims)
		next(w, r.WithContext(ctx))
	}
}

func getClaims(r *http.Request) *adminClaims {
	if c, ok := r.Context().Value(ctxAdminKey).(*adminClaims); ok {
		return c
	}
	return &adminClaims{Username: "system"}
}

func (s *Server) corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		allowed := "*"
		if origin != "" {
			for _, o := range s.CORSOrigins {
				if o == "*" || strings.EqualFold(o, origin) {
					allowed = origin
					break
				}
			}
		}
		w.Header().Set("Access-Control-Allow-Origin", allowed)
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}
