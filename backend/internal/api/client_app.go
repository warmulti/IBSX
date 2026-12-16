package api

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/ibs-next/backend/internal/models"
	"github.com/ibs-next/backend/internal/ras"
)

const ctxSubscriberKey ctxKey = "subscriberClaims"

type subscriberClaims struct {
	UserID   string `json:"user_id"`
	Username string `json:"username"`
	Role     string `json:"role"`
	jwt.RegisteredClaims
}

// ClientVPNNode represents a single ready-to-connect server/protocol entry served to the SibVPN Android app.
type ClientVPNNode struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Protocol    string            `json:"protocol"` // reality, vless, vmess, wireguard, openvpn, sstp, l2tp, pptp
	Host        string            `json:"host"`
	Port        int               `json:"port"`
	Location    string            `json:"location,omitempty"`
	Username    string            `json:"username,omitempty"`
	Password    string            `json:"password,omitempty"`
	RawURI      string            `json:"raw_uri,omitempty"`     // vless:// or vmess:// link
	ConfigText  string            `json:"config_text,omitempty"` // full .ovpn or WireGuard .conf
	PSK         string            `json:"psk,omitempty"`         // L2TP/IPsec PSK or WG preshared key
	TLSInsecure bool              `json:"tls_insecure,omitempty"`
	Transport   string            `json:"transport,omitempty"` // udp, tcp, ws, grpc, reality
	Extra       map[string]string `json:"extra,omitempty"`
}

// ClientUserSummary represents subscriber account quota, expiry, and session state for the mobile app.
type ClientUserSummary struct {
	ID                       string     `json:"id"`
	Username                 string     `json:"username"`
	FullName                 string     `json:"full_name"`
	Status                   string     `json:"status"`
	LockReason               string     `json:"lock_reason,omitempty"`
	GroupName                string     `json:"group_name"`
	TrafficMode              string     `json:"traffic_mode"`
	TrafficLimitBytes        int64      `json:"traffic_limit_bytes"`
	TrafficUsedBytes         int64      `json:"traffic_used_bytes"`
	MonthlyTrafficLimitBytes int64      `json:"monthly_traffic_limit_bytes"`
	MonthlyTrafficUsedBytes  int64      `json:"monthly_traffic_used_bytes"`
	RemainingBytes           int64      `json:"remaining_bytes"` // -1 means unlimited
	DownloadKbps             int        `json:"download_kbps"`
	UploadKbps               int        `json:"upload_kbps"`
	SimultaneousUse          int        `json:"simultaneous_use"`
	OnlineSessions           int        `json:"online_sessions"`
	FirstLoginAt             *time.Time `json:"first_login_at,omitempty"`
	ExpiresAt                *time.Time `json:"expires_at,omitempty"`
	XUISubURL                string     `json:"xui_sub_url,omitempty"`
	XUIShareLink             string     `json:"xui_share_link,omitempty"`
	AllowedProtocols         []string   `json:"allowed_protocols,omitempty"`
}

// ClientPaymentInfo exposes Card-to-Card, Crypto wallets, and Telegram Support details configured on IBSx.
type ClientPaymentInfo struct {
	CardNumber      string `json:"card_number,omitempty"`
	CardHolder      string `json:"card_holder,omitempty"`
	CryptoUSDTTRC20 string `json:"crypto_usdt_trc20,omitempty"`
	CryptoTON       string `json:"crypto_ton,omitempty"`
	CryptoTRX       string `json:"crypto_trx,omitempty"`
	SupportTelegram string `json:"support_telegram,omitempty"`
}

// ClientPlanItem represents an available subscription/renewal package in the SibVPN app.
type ClientPlanItem struct {
	ID                  string  `json:"id"`
	Name                string  `json:"name"`
	Description         string  `json:"description,omitempty"`
	Price               float64 `json:"price"`
	DurationValue       int     `json:"duration_value"`
	DurationUnit        string  `json:"duration_unit"`
	TrafficMode         string  `json:"traffic_mode"`
	MonthlyTrafficBytes int64   `json:"monthly_traffic_bytes"`
	TotalTrafficBytes   int64   `json:"total_traffic_bytes"`
	SimultaneousUse     int     `json:"simultaneous_use"`
}

// ClientProfileResponse is returned on subscriber login and profile refresh.
type ClientProfileResponse struct {
	ServerTime  time.Time         `json:"server_time"`
	User        ClientUserSummary `json:"user"`
	Servers     []ClientVPNNode   `json:"servers"`
	PaymentInfo ClientPaymentInfo `json:"payment_info"`
	Plans       []ClientPlanItem  `json:"plans"`
}

func (s *Server) subscriberJWTSecret() []byte {
	// Distinct HMAC key derived from JWTSecret so SibVPN subscriber tokens can never authenticate against admin endpoints.
	out := make([]byte, 0, len("sibvpn-subscriber:")+len(s.JWTSecret))
	out = append(out, []byte("sibvpn-subscriber:")...)
	out = append(out, s.JWTSecret...)
	return out
}

func (s *Server) subscriberAuthMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rawTok := ""
		if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
			rawTok = strings.TrimPrefix(h, "Bearer ")
		} else if q := r.URL.Query().Get("token"); q != "" {
			rawTok = q
		}
		if rawTok == "" {
			writeErr(w, http.StatusUnauthorized, "missing subscriber bearer token")
			return
		}
		claims := &subscriberClaims{}
		tok, err := jwt.ParseWithClaims(rawTok, claims, func(_ *jwt.Token) (any, error) {
			return s.subscriberJWTSecret(), nil
		})
		if err != nil || !tok.Valid || claims.Role != "subscriber" || claims.UserID == "" {
			writeErr(w, http.StatusUnauthorized, "invalid or expired subscriber token")
			return
		}
		ctx := context.WithValue(r.Context(), ctxSubscriberKey, claims)
		next(w, r.WithContext(ctx))
	}
}

func getSubscriberClaims(r *http.Request) *subscriberClaims {
	if c, ok := r.Context().Value(ctxSubscriberKey).(*subscriberClaims); ok {
		return c
	}
	return &subscriberClaims{}
}

// handleClientLogin authenticates a VPN subscriber (from models.User) and issues a mobile client JWT.
func (s *Server) handleClientLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username   string `json:"username"`
		Password   string `json:"password"`
		DeviceID   string `json:"device_id,omitempty"`
		AppVersion string `json:"app_version,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	username := strings.TrimSpace(body.Username)
	if username == "" || body.Password == "" {
		writeErr(w, http.StatusBadRequest, "نام کاربری و رمز عبور الزامی است")
		return
	}

	u, err := s.Store.GetUserByUsername(r.Context(), username)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "نام کاربری یا رمز عبور اشتباه است")
		return
	}
	if subtle.ConstantTimeCompare([]byte(u.PasswordPlain), []byte(body.Password)) != 1 {
		writeErr(w, http.StatusUnauthorized, "نام کاربری یا رمز عبور اشتباه است")
		return
	}
	if u.Status == "disabled" || u.Status == "locked" {
		msg := "حساب کاربری غیرفعال یا قفل شده است"
		if u.LockReason != "" {
			msg = msg + ": " + u.LockReason
		}
		writeErr(w, http.StatusForbidden, msg)
		return
	}

	ttl := 7 * 24 * time.Hour
	claims := subscriberClaims{
		UserID:   u.ID,
		Username: u.Username,
		Role:     "subscriber",
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(ttl)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Subject:   u.ID,
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := tok.SignedString(s.subscriberJWTSecret())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "token signing failed")
		return
	}

	profile, err := s.buildClientProfile(r.Context(), u)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"token":      signed,
		"expires_in": int(ttl.Seconds()),
		"profile":    profile,
	})
}

// handleClientProfile returns updated subscriber usage, expiry, payment info, plans, and multi-protocol VPN nodes.
func (s *Server) handleClientProfile(w http.ResponseWriter, r *http.Request) {
	c := getSubscriberClaims(r)
	u, err := s.Store.GetUser(r.Context(), c.UserID)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "subscriber not found")
		return
	}
	if u.Status == "disabled" || u.Status == "locked" {
		writeErr(w, http.StatusForbidden, "حساب کاربری غیرفعال یا قفل شده است")
		return
	}
	profile, err := s.buildClientProfile(r.Context(), u)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, profile)
}

// handleClientPlans returns available renewal plans and Card-to-Card / Crypto / Telegram support settings.
func (s *Server) handleClientPlans(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"payment_info": s.resolvePaymentInfo(r.Context()),
		"plans":        s.listClientPlans(r.Context()),
	})
}

// handleClientPaymentReceipt records a Card-to-Card or Crypto payment receipt and notifies admins via Telegram Bot.
func (s *Server) handleClientPaymentReceipt(w http.ResponseWriter, r *http.Request) {
	c := getSubscriberClaims(r)
	var body struct {
		PlanName      string `json:"plan_name"`
		PaymentMethod string `json:"payment_method"` // card_to_card | crypto
		Amount        string `json:"amount"`
		TrackingCode  string `json:"tracking_code"` // Card reference number or Crypto TXID
		Note          string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	tracking := strings.TrimSpace(body.TrackingCode)
	if tracking == "" {
		writeErr(w, http.StatusBadRequest, "شماره پیگیری یا هش تراکنش (TXID) الزامی است")
		return
	}

	methodLabel := "کارت به کارت"
	if strings.EqualFold(body.PaymentMethod, "crypto") {
		methodLabel = "ارز دیجیتال"
	}

	_ = s.Store.AppendAuditLog(r.Context(), &models.AuditLog{
		AdminID:       c.UserID,
		AdminUsername: c.Username,
		Action:        "sibvpn_payment_receipt",
		EntityType:    "payment_receipt",
		EntityID:      c.Username,
		Details: map[string]string{
			"plan_name":      strings.TrimSpace(body.PlanName),
			"payment_method": body.PaymentMethod,
			"amount":         strings.TrimSpace(body.Amount),
			"tracking_code":  tracking,
			"note":           strings.TrimSpace(body.Note),
		},
		IPAddress: r.RemoteAddr,
		CreatedAt: time.Now(),
	})

	// Push real-time Telegram alert to admins if IBSx Bot is configured
	if s.Bot != nil {
		msg := fmt.Sprintf(
			"💳 <b>رسید پرداخت جدید از اپلیکیشن SibVPN</b>\n\n"+
				"👤 کاربر: <code>%s</code>\n"+
				"📦 پلن انتخابی: <b>%s</b>\n"+
				"💰 روش پرداخت: %s\n"+
				"💵 مبلغ: %s\n"+
				"🔖 کد پیگیری / TXID: <code>%s</code>\n"+
				"📝 توضیح: %s",
			html.EscapeString(c.Username),
			html.EscapeString(strings.TrimSpace(body.PlanName)),
			methodLabel,
			html.EscapeString(strings.TrimSpace(body.Amount)),
			html.EscapeString(tracking),
			html.EscapeString(strings.TrimSpace(body.Note)),
		)
		go func(text string) {
			notifyCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if err := s.Bot.NotifyAdmins(notifyCtx, text); err != nil {
				log.Printf("[SIBVPN] failed to notify telegram admins: %v", err)
			}
		}(msg)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"message": "رسید پرداخت شما با موفقیت ثبت و برای پشتیبانی ارسال شد. پس از بررسی، اشتراک شما تمدید می‌شود.",
	})
}

// handleClientSubscription returns a base64-encoded V2Ray/sing-box subscription feed for the subscriber.
func (s *Server) handleClientSubscription(w http.ResponseWriter, r *http.Request) {
	c := getSubscriberClaims(r)
	u, err := s.Store.GetUser(r.Context(), c.UserID)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "subscriber not found")
		return
	}
	profile, err := s.buildClientProfile(r.Context(), u)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	var links []string
	for _, srv := range profile.Servers {
		if srv.RawURI != "" {
			links = append(links, srv.RawURI)
		}
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(base64.StdEncoding.EncodeToString([]byte(strings.Join(links, "\n")))))
}

func (s *Server) resolvePaymentInfo(ctx context.Context) ClientPaymentInfo {
	info := ClientPaymentInfo{
		CardNumber:      s.SibVPN.CardNumber,
		CardHolder:      s.SibVPN.CardHolder,
		CryptoUSDTTRC20: s.SibVPN.CryptoUSDTTRC20,
		CryptoTON:       s.SibVPN.CryptoTON,
		CryptoTRX:       s.SibVPN.CryptoTRX,
		SupportTelegram: s.SibVPN.SupportTelegram,
	}
	// Fallback to IBSx BotSettings (configurable live from IBSx Web Admin Panel!)
	if botCfg, err := s.Store.GetBotSettings(ctx); err == nil && botCfg != nil {
		if info.CardNumber == "" {
			info.CardNumber = strings.TrimSpace(botCfg.PaymentCardInfo)
		}
		if info.SupportTelegram == "" {
			info.SupportTelegram = strings.TrimSpace(botCfg.SupportContact)
		}
	}
	return info
}

func (s *Server) listClientPlans(ctx context.Context) []ClientPlanItem {
	groups, err := s.Store.ListGroups(ctx)
	if err != nil {
		return nil
	}
	out := make([]ClientPlanItem, 0, len(groups))
	for _, g := range groups {
		sim := 1
		if g.SimultaneousUse != nil && *g.SimultaneousUse > 0 {
			sim = *g.SimultaneousUse
		}
		out = append(out, ClientPlanItem{
			ID:                  g.ID,
			Name:                g.Name,
			Description:         g.Description,
			Price:               g.Price,
			DurationValue:       g.DurationValue,
			DurationUnit:        g.DurationUnit,
			TrafficMode:         g.TrafficMode,
			MonthlyTrafficBytes: g.MonthlyTrafficBytes,
			TotalTrafficBytes:   g.TotalTrafficBytes,
			SimultaneousUse:     sim,
		})
	}
	return out
}

func (s *Server) buildClientProfile(ctx context.Context, u *models.User) (*ClientProfileResponse, error) {
	var grp *models.UserGroup
	if u.GroupID != nil && *u.GroupID != "" {
		grp, _ = s.Store.GetGroup(ctx, *u.GroupID)
	}
	sessions, _ := s.Store.ListUserActiveSessions(ctx, u.Username)

	summary := ClientUserSummary{
		ID:                       u.ID,
		Username:                 u.Username,
		FullName:                 u.FullName,
		Status:                   u.Status,
		LockReason:               u.LockReason,
		TrafficMode:              u.TrafficMode,
		TrafficLimitBytes:        u.TrafficLimitBytes,
		TrafficUsedBytes:         u.TrafficUsedBytes,
		MonthlyTrafficLimitBytes: u.MonthlyTrafficLimitBytes,
		MonthlyTrafficUsedBytes:  u.MonthlyTrafficUsedBytes,
		OnlineSessions:           len(sessions),
		FirstLoginAt:             u.FirstLoginAt,
		ExpiresAt:                u.ExpiresAt,
		XUISubURL:                u.XUISubURL,
		XUIShareLink:             u.XUIShareLink,
		AllowedProtocols:         u.AllowedProtocols,
	}

	if grp != nil {
		summary.GroupName = grp.Name
		if summary.TrafficMode == "" || summary.TrafficMode == "inherit" {
			summary.TrafficMode = grp.TrafficMode
		}
		if summary.TrafficLimitBytes <= 0 {
			summary.TrafficLimitBytes = grp.TotalTrafficBytes
		}
		if summary.MonthlyTrafficLimitBytes <= 0 {
			summary.MonthlyTrafficLimitBytes = grp.MonthlyTrafficBytes
		}
		if len(summary.AllowedProtocols) == 0 {
			summary.AllowedProtocols = grp.AllowedProtocols
		}
	}
	if summary.TrafficMode == "" {
		summary.TrafficMode = "unlimited"
	}

	if u.DownloadKbps != nil && *u.DownloadKbps > 0 {
		summary.DownloadKbps = *u.DownloadKbps
	} else if grp != nil {
		summary.DownloadKbps = grp.DownloadKbps
	}
	if u.UploadKbps != nil && *u.UploadKbps > 0 {
		summary.UploadKbps = *u.UploadKbps
	} else if grp != nil {
		summary.UploadKbps = grp.UploadKbps
	}
	if u.SimultaneousUse != nil && *u.SimultaneousUse > 0 {
		summary.SimultaneousUse = *u.SimultaneousUse
	} else if grp != nil && grp.SimultaneousUse != nil && *grp.SimultaneousUse > 0 {
		summary.SimultaneousUse = *grp.SimultaneousUse
	}

	summary.RemainingBytes = computeRemainingBytes(summary)

	allowedProtos := make(map[string]bool)
	for _, p := range summary.AllowedProtocols {
		p = strings.ToLower(strings.TrimSpace(p))
		if p != "" {
			allowedProtos[p] = true
		}
	}
	isProtoAllowed := func(proto string) bool {
		if len(allowedProtos) == 0 {
			return true
		}
		p := strings.ToLower(proto)
		if allowedProtos[p] {
			return true
		}
		if p == "reality" && allowedProtos["vless"] {
			return true
		}
		return false
	}

	servers := make([]ClientVPNNode, 0)

	// 1. Add 3X-UI (VLESS / VMess / Reality) node if provisioned on the user
	if strings.TrimSpace(u.XUIShareLink) != "" {
		node := parseShareLinkNode("xui-primary", "سرور اختصاصی Xray", u.XUIShareLink)
		servers = append(servers, node)
	}

	for key, val := range u.CustomAttributes {
		val = strings.TrimSpace(val)
		if val == "" {
			continue
		}
		lower := strings.ToLower(key)
		if strings.HasPrefix(val, "vless://") || strings.HasPrefix(val, "vmess://") {
			node := parseShareLinkNode("attr-"+lower, "سرور "+key, val)
			servers = append(servers, node)
		}
	}

	// 2. Add custom WireGuard config directly from user CustomAttributes if present
	if wgCfg := strings.TrimSpace(u.CustomAttributes["wg_config"]); wgCfg != "" && isProtoAllowed("wireguard") {
		host, port := extractWGEndpoint(wgCfg)
		servers = append(servers, ClientVPNNode{
			ID:         "user-wg-custom",
			Name:       "WireGuard اختصاصی",
			Protocol:   "wireguard",
			Host:       host,
			Port:       port,
			ConfigText: wgCfg,
			Transport:  "udp",
		})
	}

	// 3. Enumerate allowed active RAS devices -> SSTP, L2TP, PPTP, OpenVPN, WireGuard (with MikroTik Auto-WG!)
	allowedRAS := make(map[string]bool)
	rasIDs := u.AllowedRASIDs
	if len(rasIDs) == 0 && grp != nil {
		rasIDs = grp.AllowedRASIDs
	}
	for _, rid := range rasIDs {
		if strings.TrimSpace(rid) != "" {
			allowedRAS[rid] = true
		}
	}

	rasList, _ := s.Store.ListRAS(ctx)
	userDirty := false
	for _, dev := range rasList {
		if !dev.IsActive {
			continue
		}
		if len(allowedRAS) > 0 && !allowedRAS[dev.ID] {
			continue
		}
		nodes, modified := s.buildNodesForRAS(ctx, dev, u, isProtoAllowed)
		if modified {
			userDirty = true
		}
		servers = append(servers, nodes...)
	}
	if userDirty {
		_ = s.Store.UpdateUser(ctx, u)
	}

	return &ClientProfileResponse{
		ServerTime:  time.Now(),
		User:        summary,
		Servers:     servers,
		PaymentInfo: s.resolvePaymentInfo(ctx),
		Plans:       s.listClientPlans(ctx),
	}, nil
}

func computeRemainingBytes(s ClientUserSummary) int64 {
	switch s.TrafficMode {
	case "unlimited":
		return -1
	case "monthly":
		if s.MonthlyTrafficLimitBytes <= 0 {
			return -1
		}
		rem := s.MonthlyTrafficLimitBytes - s.MonthlyTrafficUsedBytes
		if rem < 0 {
			return 0
		}
		return rem
	case "total":
		if s.TrafficLimitBytes <= 0 {
			return -1
		}
		rem := s.TrafficLimitBytes - s.TrafficUsedBytes
		if rem < 0 {
			return 0
		}
		return rem
	case "monthly_and_total":
		remM := s.MonthlyTrafficLimitBytes - s.MonthlyTrafficUsedBytes
		remT := s.TrafficLimitBytes - s.TrafficUsedBytes
		if s.MonthlyTrafficLimitBytes <= 0 {
			remM = remT
		}
		if s.TrafficLimitBytes <= 0 {
			remT = remM
		}
		rem := remM
		if remT < rem {
			rem = remT
		}
		if rem < 0 {
			return 0
		}
		return rem
	default:
		return -1
	}
}

func parseShareLinkNode(id, fallbackName, rawURI string) ClientVPNNode {
	node := ClientVPNNode{
		ID:       id,
		Name:     fallbackName,
		Protocol: "vless",
		RawURI:   rawURI,
	}
	lower := strings.ToLower(rawURI)
	if strings.HasPrefix(lower, "vless://") {
		if parsed, err := url.Parse(rawURI); err == nil {
			node.Host = parsed.Hostname()
			if p, err := strconv.Atoi(parsed.Port()); err == nil {
				node.Port = p
			}
			if parsed.Fragment != "" {
				node.Name = parsed.Fragment
			}
			q := parsed.Query()
			sec := strings.ToLower(q.Get("security"))
			netType := strings.ToLower(q.Get("type"))
			if sec == "reality" {
				node.Protocol = "reality"
				node.Transport = "reality"
			} else {
				node.Protocol = "vless"
				node.Transport = netType
			}
		}
	} else if strings.HasPrefix(lower, "vmess://") {
		node.Protocol = "vmess"
		b64 := strings.TrimPrefix(rawURI, "vmess://")
		if decoded, err := base64.StdEncoding.DecodeString(b64); err == nil {
			var vm map[string]any
			if json.Unmarshal(decoded, &vm) == nil {
				if ps, ok := vm["ps"].(string); ok && ps != "" {
					node.Name = ps
				}
				if add, ok := vm["add"].(string); ok {
					node.Host = add
				}
				switch p := vm["port"].(type) {
				case float64:
					node.Port = int(p)
				case string:
					node.Port, _ = strconv.Atoi(p)
				}
				if nt, ok := vm["net"].(string); ok {
					node.Transport = nt
				}
			}
		}
	}
	return node
}

func (s *Server) buildNodesForRAS(ctx context.Context, dev *models.RASDevice, u *models.User, isProtoAllowed func(string) bool) ([]ClientVPNNode, bool) {
	attrs := dev.CustomAttributes
	if attrs == nil {
		attrs = map[string]string{}
	}
	host := strings.TrimSpace(attrs["vpn_host"])
	if host == "" {
		host = strings.TrimSpace(dev.APIHost)
	}
	if host == "" {
		host = strings.TrimSpace(dev.IPAddress)
	}
	if host == "" {
		return nil, false
	}

	location := strings.TrimSpace(attrs["location"])
	if location == "" {
		location = strings.TrimSpace(attrs["country"])
	}

	protos := resolveRASProtocols(dev.Vendor, attrs["vpn_protocols"])
	out := make([]ClientVPNNode, 0, len(protos))
	userModified := false

	for _, proto := range protos {
		if !isProtoAllowed(proto) {
			continue
		}
		switch proto {
		case "sstp":
			port := parsePortAttr(attrs["sstp_port"], 443)
			out = append(out, ClientVPNNode{
				ID:          fmt.Sprintf("ras-%s-sstp", dev.ID),
				Name:        fmt.Sprintf("%s • SSTP", dev.Name),
				Protocol:    "sstp",
				Host:        host,
				Port:        port,
				Location:    location,
				Username:    u.Username,
				Password:    u.PasswordPlain,
				TLSInsecure: strings.EqualFold(attrs["sstp_tls_insecure"], "true"),
				Transport:   "tls",
			})
		case "l2tp":
			port := parsePortAttr(attrs["l2tp_port"], 1701)
			out = append(out, ClientVPNNode{
				ID:        fmt.Sprintf("ras-%s-l2tp", dev.ID),
				Name:      fmt.Sprintf("%s • L2TP", dev.Name),
				Protocol:  "l2tp",
				Host:      host,
				Port:      port,
				Location:  location,
				Username:  u.Username,
				Password:  u.PasswordPlain,
				PSK:       strings.TrimSpace(attrs["l2tp_psk"]),
				Transport: "udp",
			})
		case "pptp":
			port := parsePortAttr(attrs["pptp_port"], 1723)
			out = append(out, ClientVPNNode{
				ID:        fmt.Sprintf("ras-%s-pptp", dev.ID),
				Name:      fmt.Sprintf("%s • PPTP", dev.Name),
				Protocol:  "pptp",
				Host:      host,
				Port:      port,
				Location:  location,
				Username:  u.Username,
				Password:  u.PasswordPlain,
				Transport: "tcp+gre",
			})
		case "openvpn", "ovpn":
			port := parsePortAttr(attrs["openvpn_port"], 1194)
			tr := strings.ToLower(strings.TrimSpace(attrs["openvpn_proto"]))
			if tr == "" {
				tr = "udp"
			}
			ovpnCfg := strings.TrimSpace(attrs["openvpn_config"])
			if ovpnCfg == "" {
				ovpnCfg = fmt.Sprintf("client\ndev tun\nproto %s\nremote %s %d\nresolv-retry infinite\nnobind\npersist-key\npersist-tun\nauth-user-pass\nverb 3\n", tr, host, port)
			}
			out = append(out, ClientVPNNode{
				ID:         fmt.Sprintf("ras-%s-openvpn", dev.ID),
				Name:       fmt.Sprintf("%s • OpenVPN", dev.Name),
				Protocol:   "openvpn",
				Host:       host,
				Port:       port,
				Location:   location,
				Username:   u.Username,
				Password:   u.PasswordPlain,
				ConfigText: ovpnCfg,
				Transport:  tr,
			})
		case "wireguard", "wg":
			port := parsePortAttr(attrs["wg_port"], 51820)
			wgCfg, srvPub, effectivePort, mod := ensureWireGuardConfigForRAS(ctx, dev, host, port, attrs, u)
			if mod {
				userModified = true
			}
			out = append(out, ClientVPNNode{
				ID:         fmt.Sprintf("ras-%s-wireguard", dev.ID),
				Name:       fmt.Sprintf("%s • WireGuard", dev.Name),
				Protocol:   "wireguard",
				Host:       host,
				Port:       effectivePort,
				Location:   location,
				ConfigText: wgCfg,
				PSK:        strings.TrimSpace(attrs["wg_preshared_key"]),
				Transport:  "udp",
				Extra: map[string]string{
					"server_public_key": srvPub,
				},
			})
		}
	}
	return out, userModified
}

// ensureWireGuardConfigForRAS builds a ready-to-connect WireGuard .conf.
// If the RAS is a MikroTik with RouterOS API credentials configured and the user doesn't have a provisioned
// peer yet (or server pubkey isn't cached), it automatically provisions a Curve25519 peer on MikroTik!
func ensureWireGuardConfigForRAS(
	ctx context.Context,
	dev *models.RASDevice,
	host string,
	port int,
	rasAttrs map[string]string,
	u *models.User,
) (cfgText string, serverPub string, listenPort int, userModified bool) {
	listenPort = port
	serverPub = strings.TrimSpace(rasAttrs["wg_server_pubkey"])

	if u.CustomAttributes == nil {
		u.CustomAttributes = map[string]string{}
	}
	privKeyKey := "wg_priv_" + dev.ID
	addrKey := "wg_addr_" + dev.ID
	srvPubKey := "wg_srvpub_" + dev.ID

	privKey := strings.TrimSpace(u.CustomAttributes[privKeyKey])
	if privKey == "" {
		privKey = strings.TrimSpace(u.CustomAttributes["wg_private_key"])
	}
	clientAddr := strings.TrimSpace(u.CustomAttributes[addrKey])
	if clientAddr == "" {
		clientAddr = strings.TrimSpace(u.CustomAttributes["wg_address"])
	}
	if serverPub == "" {
		serverPub = strings.TrimSpace(u.CustomAttributes[srvPubKey])
	}

	// Auto-provision on MikroTik RouterOS v7+ via RouterOS Binary API if credentials exist and peer not yet cached
	isMikroTik := strings.EqualFold(dev.Vendor, "mikrotik")
	if isMikroTik && strings.TrimSpace(dev.APIUsername) != "" && u.Status == "active" && (privKey == "" || serverPub == "" || clientAddr == "") {
		provCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		res, err := ras.ProvisionMikroTikWireGuardPeer(provCtx, dev, u.Username, privKey, clientAddr)
		cancel()
		if err != nil {
			log.Printf("[SIBVPN] MikroTik auto-WG provision skipped for user=%s ras=%s: %v", u.Username, dev.Name, err)
		} else if res != nil {
			privKey = res.ClientPrivate
			clientAddr = res.ClientAddress
			if res.ServerPublicKey != "" {
				serverPub = res.ServerPublicKey
			}
			if res.ListenPort > 0 {
				listenPort = res.ListenPort
			}
			u.CustomAttributes[privKeyKey] = privKey
			u.CustomAttributes[addrKey] = clientAddr
			u.CustomAttributes[srvPubKey] = serverPub
			userModified = true
		}
	}

	if privKey == "" {
		privKey = strings.TrimSpace(rasAttrs["wg_client_private_key"])
	}
	if clientAddr == "" {
		if u.StaticIP != "" {
			clientAddr = u.StaticIP + "/32"
		} else {
			clientAddr = "10.66.66.2/32"
		}
	}
	if privKey == "" || serverPub == "" {
		return "", serverPub, listenPort, userModified
	}

	dns := strings.TrimSpace(rasAttrs["wg_dns"])
	if dns == "" {
		dns = "1.1.1.1, 8.8.8.8"
	}
	allowedIPs := strings.TrimSpace(rasAttrs["wg_allowed_ips"])
	if allowedIPs == "" {
		allowedIPs = "0.0.0.0/0, ::/0"
	}

	var sb strings.Builder
	sb.WriteString("[Interface]\n")
	sb.WriteString("PrivateKey = " + privKey + "\n")
	sb.WriteString("Address = " + clientAddr + "\n")
	sb.WriteString("DNS = " + dns + "\n\n")
	sb.WriteString("[Peer]\n")
	sb.WriteString("PublicKey = " + serverPub + "\n")
	if psk := strings.TrimSpace(rasAttrs["wg_preshared_key"]); psk != "" {
		sb.WriteString("PresharedKey = " + psk + "\n")
	}
	sb.WriteString("AllowedIPs = " + allowedIPs + "\n")
	sb.WriteString(fmt.Sprintf("Endpoint = %s:%d\n", host, listenPort))
	sb.WriteString("PersistentKeepalive = 25\n")
	return sb.String(), serverPub, listenPort, userModified
}

func resolveRASProtocols(vendor, explicit string) []string {
	if strings.TrimSpace(explicit) != "" {
		parts := strings.Split(explicit, ",")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			p = strings.ToLower(strings.TrimSpace(p))
			if p == "ovpn" {
				p = "openvpn"
			}
			if p == "wg" {
				p = "wireguard"
			}
			if p != "" {
				out = append(out, p)
			}
		}
		return out
	}
	switch strings.ToLower(vendor) {
	case "mikrotik":
		return []string{"sstp", "l2tp", "wireguard", "openvpn", "pptp"}
	case "accel_ppp":
		return []string{"sstp", "l2tp", "pptp", "openvpn"}
	case "openvpn":
		return []string{"openvpn"}
	case "wireguard":
		return []string{"wireguard"}
	case "softether":
		return []string{"sstp", "l2tp", "openvpn"}
	default:
		return []string{"sstp", "l2tp", "openvpn", "wireguard"}
	}
}

func extractWGEndpoint(cfg string) (string, int) {
	for _, line := range strings.Split(cfg, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(strings.ToLower(line), "endpoint") {
			parts := strings.SplitN(line, "=", 2)
			if len(parts) == 2 {
				ep := strings.TrimSpace(parts[1])
				if idx := strings.LastIndex(ep, ":"); idx > 0 {
					port, _ := strconv.Atoi(ep[idx+1:])
					return strings.Trim(ep[:idx], "[]"), port
				}
				return ep, 51820
			}
		}
	}
	return "", 51820
}

func parsePortAttr(v string, fallback int) int {
	if p, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && p > 0 && p <= 65535 {
		return p
	}
	return fallback
}
