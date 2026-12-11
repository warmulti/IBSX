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
	"github.com/ibs-next/backend/internal/models"
	"github.com/ibs-next/backend/internal/radius/dict"
	"github.com/ibs-next/backend/internal/ras"
	"github.com/ibs-next/backend/internal/store"
	"golang.org/x/crypto/bcrypt"
)

type Server struct {
	Store       store.Repository
	Engine      *billing.Engine
	RAS         *ras.Manager
	Dict        *dict.Registry
	JWTSecret   []byte
	CORSOrigins []string

	sseMu      sync.RWMutex
	sseClients map[chan string]struct{}
}

func NewServer(st store.Repository, eng *billing.Engine, rasMgr *ras.Manager, reg *dict.Registry, jwtSecret string, corsOrigins []string) *Server {
	s := &Server{
		Store:       st,
		Engine:      eng,
		RAS:         rasMgr,
		Dict:        reg,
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

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// Public endpoints
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "ibs-next", "time": time.Now()})
	})
	mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)

	// Protected API routes
	authed := func(h http.HandlerFunc) http.HandlerFunc {
		return s.authMiddleware(h)
	}

	mux.HandleFunc("GET /api/v1/auth/me", authed(s.handleMe))
	mux.HandleFunc("GET /api/v1/dashboard/stats", authed(s.handleDashboardStats))
	mux.HandleFunc("GET /api/v1/events/stream", authed(s.handleSSE))

	// Users
	mux.HandleFunc("GET /api/v1/users", authed(s.handleListUsers))
	mux.HandleFunc("POST /api/v1/users", authed(s.handleCreateUser))
	mux.HandleFunc("GET /api/v1/users/{id}", authed(s.handleGetUser))
	mux.HandleFunc("PUT /api/v1/users/{id}", authed(s.handleUpdateUser))
	mux.HandleFunc("DELETE /api/v1/users/{id}", authed(s.handleDeleteUser))
	mux.HandleFunc("POST /api/v1/users/{id}/recharge", authed(s.handleRechargeUser))
	mux.HandleFunc("POST /api/v1/users/{id}/kick", authed(s.handleKickUser))

	// Groups
	mux.HandleFunc("GET /api/v1/groups", authed(s.handleListGroups))
	mux.HandleFunc("POST /api/v1/groups", authed(s.handleCreateGroup))
	mux.HandleFunc("PUT /api/v1/groups/{id}", authed(s.handleUpdateGroup))
	mux.HandleFunc("DELETE /api/v1/groups/{id}", authed(s.handleDeleteGroup))

	// Charge Plans
	mux.HandleFunc("GET /api/v1/plans", authed(s.handleListPlans))
	mux.HandleFunc("POST /api/v1/plans", authed(s.handleCreatePlan))
	mux.HandleFunc("PUT /api/v1/plans/{id}", authed(s.handleUpdatePlan))
	mux.HandleFunc("DELETE /api/v1/plans/{id}", authed(s.handleDeletePlan))

	// IP Pools
	mux.HandleFunc("GET /api/v1/ip-pools", authed(s.handleListIPPools))
	mux.HandleFunc("POST /api/v1/ip-pools", authed(s.handleCreateIPPool))
	mux.HandleFunc("DELETE /api/v1/ip-pools/{id}", authed(s.handleDeleteIPPool))

	// RAS / NAS Devices
	mux.HandleFunc("GET /api/v1/ras", authed(s.handleListRAS))
	mux.HandleFunc("POST /api/v1/ras", authed(s.handleCreateRAS))
	mux.HandleFunc("PUT /api/v1/ras/{id}", authed(s.handleUpdateRAS))
	mux.HandleFunc("DELETE /api/v1/ras/{id}", authed(s.handleDeleteRAS))
	mux.HandleFunc("GET /api/v1/ras/vendors", authed(s.handleListVendors))
	mux.HandleFunc("POST /api/v1/ras/{id}/test", authed(s.handleTestRAS))
	mux.HandleFunc("GET /api/v1/ras/{id}/remote-sessions", authed(s.handleRemoteSessions))

	// VSA Dictionaries
	mux.HandleFunc("GET /api/v1/dictionaries", authed(s.handleListDictionaries))
	mux.HandleFunc("POST /api/v1/dictionaries", authed(s.handleCreateDictionary))
	mux.HandleFunc("DELETE /api/v1/dictionaries/{id}", authed(s.handleDeleteDictionary))

	// Online Sessions
	mux.HandleFunc("GET /api/v1/sessions", authed(s.handleListSessions))
	mux.HandleFunc("POST /api/v1/sessions/{id}/kick", authed(s.handleKickSession))
	mux.HandleFunc("POST /api/v1/sessions/{id}/rate-limit", authed(s.handleChangeSessionRate))

	// Logs
	mux.HandleFunc("GET /api/v1/logs/connections", authed(s.handleListConnectionLogs))
	mux.HandleFunc("GET /api/v1/logs/auth", authed(s.handleListAuthLogs))
	mux.HandleFunc("GET /api/v1/logs/credit", authed(s.handleListCreditLogs))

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
	writeJSON(w, http.StatusOK, map[string]any{
		"token": signed,
		"admin": admin,
	})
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
	writeJSON(w, http.StatusOK, list)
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
	writeJSON(w, http.StatusCreated, u)
}

func (s *Server) handleGetUser(w http.ResponseWriter, r *http.Request) {
	u, err := s.Store.GetUser(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "user not found")
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) handleUpdateUser(w http.ResponseWriter, r *http.Request) {
	var u models.User
	if err := json.NewDecoder(r.Body).Decode(&u); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	u.ID = r.PathValue("id")
	if err := s.Store.UpdateUser(r.Context(), &u); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.DeleteUser(r.Context(), r.PathValue("id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *Server) handleRechargeUser(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AddTrafficGB  float64 `json:"add_traffic_gb"`
		AddTimeHours  float64 `json:"add_time_hours"`
		AddDays       int     `json:"add_days"`
		AddCredit     float64 `json:"add_credit"`
		ResetUsage    bool    `json:"reset_usage"`
		ChargePlanID  *string `json:"charge_plan_id"`
		Comment       string  `json:"comment"`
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

	deltaBytes := int64(body.AddTrafficGB * 1024 * 1024 * 1024)
	deltaSec := int64(body.AddTimeHours * 3600)

	if body.ChargePlanID != nil && *body.ChargePlanID != "" {
		if plan, err := s.Store.GetPlan(r.Context(), *body.ChargePlanID); err == nil {
			u.ChargePlanID = body.ChargePlanID
			if deltaBytes == 0 && plan.TrafficLimitBytes > 0 {
				deltaBytes = plan.TrafficLimitBytes
			}
			if body.AddDays == 0 && plan.ValidityDays > 0 {
				body.AddDays = plan.ValidityDays
			}
		}
	}

	if body.ResetUsage {
		u.TrafficUsedBytes = 0
		u.TimeUsedSeconds = 0
	}
	if deltaBytes > 0 {
		u.TrafficLimitBytes += deltaBytes
	}
	if deltaSec > 0 {
		u.TimeLimitSeconds += deltaSec
	}
	if body.AddDays > 0 {
		base := time.Now()
		if u.ExpiresAt != nil && u.ExpiresAt.After(base) {
			base = *u.ExpiresAt
		}
		exp := base.Add(time.Duration(body.AddDays) * 24 * time.Hour)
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
	claims := getClaims(r)
	_ = s.Store.AppendCreditLog(r.Context(), &models.CreditLog{
		UserID:        u.ID,
		Username:      u.Username,
		AdminID:       claims.AdminID,
		AdminUsername: claims.Username,
		Action:        "recharge",
		DeltaCredit:   body.AddCredit,
		DeltaBytes:    deltaBytes,
		DeltaSeconds:  deltaSec,
		Comment:       body.Comment,
	})
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) handleKickUser(w http.ResponseWriter, r *http.Request) {
	u, err := s.Store.GetUser(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "user not found")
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
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateGroup(w http.ResponseWriter, r *http.Request) {
	var g models.UserGroup
	if err := json.NewDecoder(r.Body).Decode(&g); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if err := s.Store.CreateGroup(r.Context(), &g); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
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
	writeJSON(w, http.StatusOK, g)
}

func (s *Server) handleDeleteGroup(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.DeleteGroup(r.Context(), r.PathValue("id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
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
	writeJSON(w, http.StatusCreated, d)
}

func (s *Server) handleUpdateRAS(w http.ResponseWriter, r *http.Request) {
	var d models.RASDevice
	if err := json.NewDecoder(r.Body).Decode(&d); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	d.ID = r.PathValue("id")
	if err := s.Store.UpdateRAS(r.Context(), &d); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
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
	// Dynamically register into live RADIUS dictionary engine!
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
		// Force clean from DB if query ?force=true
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

// --- Logs ---
func (s *Server) handleListConnectionLogs(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	list, err := s.Store.ListConnectionLogs(r.Context(), r.URL.Query().Get("username"), limit)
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
