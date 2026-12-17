package api

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/ibs-next/backend/internal/models"
	"github.com/ibs-next/backend/internal/payments"
	"github.com/ibs-next/backend/internal/ras"
	"github.com/ibs-next/backend/internal/tgbot"
)

const ctxSubscriberKey ctxKey = "subscriberClaims"

var validUsernameRe = regexp.MustCompile(`^[a-zA-Z0-9._-]{3,32}$`)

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

// ClientPaymentInfo exposes automated Crypto gateways (NOWPayments / CoinPayments),
// Card-to-Card details, and Telegram Support handle managed live from the IBSx Web Admin Panel.
type ClientPaymentInfo struct {
	AllowRegistration    bool    `json:"allow_registration"`
	TrialEnabled         bool    `json:"trial_enabled"`
	CardNumber           string  `json:"card_number,omitempty"`
	CardHolder           string  `json:"card_holder,omitempty"`
	SupportTelegram      string  `json:"support_telegram,omitempty"`
	USDRateToman         float64 `json:"usd_rate_toman"`
	NowPaymentsEnabled   bool    `json:"nowpayments_enabled"`
	CoinPaymentsEnabled  bool    `json:"coinpayments_enabled"`
	CoinPaymentsCurrency string  `json:"coinpayments_currency,omitempty"`
}

// ClientPlanItem represents an available subscription/renewal package in the SibVPN app.
type ClientPlanItem struct {
	ID                  string  `json:"id"`
	Name                string  `json:"name"`
	Description         string  `json:"description,omitempty"`
	Price               float64 `json:"price"`
	PriceUSD            float64 `json:"price_usd"`
	DurationValue       int     `json:"duration_value"`
	DurationUnit        string  `json:"duration_unit"`
	TrafficMode         string  `json:"traffic_mode"`
	MonthlyTrafficBytes int64   `json:"monthly_traffic_bytes"`
	TotalTrafficBytes   int64   `json:"total_traffic_bytes"`
	SimultaneousUse     int     `json:"simultaneous_use"`
}

// ClientProfileResponse is returned on subscriber login, registration, and profile refresh.
type ClientProfileResponse struct {
	ServerTime  time.Time         `json:"server_time"`
	User        ClientUserSummary `json:"user"`
	Servers     []ClientVPNNode   `json:"servers"`
	PaymentInfo ClientPaymentInfo `json:"payment_info"`
	Plans       []ClientPlanItem  `json:"plans"`
}

func (s *Server) effectiveSibVPNSettings(ctx context.Context) *models.SibVPNSettings {
	cfg, err := s.Store.GetSibVPNSettings(ctx)
	if err != nil || cfg == nil {
		cfg = &models.SibVPNSettings{
			AllowRegistration:    true,
			TrialEnabled:         false,
			USDRateToman:         65000,
			CoinPaymentsCurrency: "USDT.TRC20",
		}
	}
	// Honor env ENABLE_SIBVPN_API=true as an optional override if DB wasn't toggled yet
	if s.SibVPN.Enabled {
		cfg.Enabled = true
	}
	if cfg.CardNumber == "" && s.SibVPN.CardNumber != "" {
		cfg.CardNumber = s.SibVPN.CardNumber
	}
	if cfg.CardHolder == "" && s.SibVPN.CardHolder != "" {
		cfg.CardHolder = s.SibVPN.CardHolder
	}
	if cfg.SupportTelegram == "" && s.SibVPN.SupportTelegram != "" {
		cfg.SupportTelegram = s.SibVPN.SupportTelegram
	}
	if cfg.USDRateToman <= 0 {
		cfg.USDRateToman = 65000
	}
	// Fallback to BotSettings for card/support (and outbound proxy for crypto gateways on Iran servers) if still empty
	if botCfg, err := s.Store.GetBotSettings(ctx); err == nil && botCfg != nil {
		if cfg.CardNumber == "" {
			cfg.CardNumber = strings.TrimSpace(botCfg.PaymentCardInfo)
		}
		if cfg.SupportTelegram == "" {
			cfg.SupportTelegram = strings.TrimSpace(botCfg.SupportContact)
		}
		if cfg.CryptoProxyURL == "" && cfg.NowPaymentsBaseURL == "" && strings.TrimSpace(botCfg.ProxyURL) != "" {
			cfg.CryptoProxyURL = strings.TrimSpace(botCfg.ProxyURL)
		}
	}
	return cfg
}

func (s *Server) requireSibVPNEnabled(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cfg := s.effectiveSibVPNSettings(r.Context())
		if !cfg.Enabled {
			writeErr(w, http.StatusNotFound, "SibVPN API is disabled in IBSx Web Settings")
			return
		}
		next(w, r)
	}
}

func (s *Server) subscriberJWTSecret() []byte {
	out := make([]byte, 0, len("sibvpn-subscriber:")+len(s.JWTSecret))
	out = append(out, []byte("sibvpn-subscriber:")...)
	out = append(out, s.JWTSecret...)
	return out
}

func (s *Server) issueSubscriberToken(u *models.User) (string, int, error) {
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
	return signed, int(ttl.Seconds()), err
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

// --- Web Admin Panel Endpoints (Zero .env editing) ---

func (s *Server) handleAdminGetSibVPNSettings(w http.ResponseWriter, r *http.Request) {
	cfg := s.effectiveSibVPNSettings(r.Context())
	// Mask secrets in GET response while indicating whether they are configured
	safe := *cfg
	hasNowKey := safe.NowPaymentsAPIKey != ""
	hasNowIPN := safe.NowPaymentsIPNSecret != ""
	hasCPPub := safe.CoinPaymentsPublicKey != ""
	hasCPPriv := safe.CoinPaymentsPrivateKey != ""
	hasCPIPN := safe.CoinPaymentsIPNSecret != ""
	safe.NowPaymentsAPIKey = ""
	safe.NowPaymentsIPNSecret = ""
	safe.CoinPaymentsPublicKey = ""
	safe.CoinPaymentsPrivateKey = ""
	safe.CoinPaymentsIPNSecret = ""

	writeJSON(w, http.StatusOK, map[string]any{
		"settings": safe,
		"secrets_configured": map[string]bool{
			"nowpayments_api_key":      hasNowKey,
			"nowpayments_ipn_secret":   hasNowIPN,
			"coinpayments_public_key":  hasCPPub,
			"coinpayments_private_key": hasCPPriv,
			"coinpayments_ipn_secret":  hasCPIPN,
		},
	})
}

func (s *Server) handleAdminSaveSibVPNSettings(w http.ResponseWriter, r *http.Request) {
	var body models.SibVPNSettings
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	body.PublicAPIURL = strings.TrimRight(strings.TrimSpace(body.PublicAPIURL), "/")
	body.NowPaymentsBaseURL = strings.TrimRight(strings.TrimSpace(body.NowPaymentsBaseURL), "/")
	body.CryptoProxyURL = strings.TrimSpace(body.CryptoProxyURL)
	body.CardNumber = strings.TrimSpace(body.CardNumber)
	body.CardHolder = strings.TrimSpace(body.CardHolder)
	body.SupportTelegram = strings.TrimSpace(body.SupportTelegram)
	body.CoinPaymentsMerchantID = strings.TrimSpace(body.CoinPaymentsMerchantID)
	body.CoinPaymentsCurrency = strings.TrimSpace(body.CoinPaymentsCurrency)

	if err := s.Store.SaveSibVPNSettings(r.Context(), &body); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(r, "update_sibvpn_settings", "sibvpn", "settings", map[string]string{
		"enabled":            strconv.FormatBool(body.Enabled),
		"allow_registration": strconv.FormatBool(body.AllowRegistration),
		"trial_enabled":      strconv.FormatBool(body.TrialEnabled),
		"nowpayments":        strconv.FormatBool(body.NowPaymentsEnabled),
		"coinpayments":       strconv.FormatBool(body.CoinPaymentsEnabled),
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "تنظیمات اپلیکیشن SibVPN ذخیره و بلافاصله اعمال شد"})
}

func (s *Server) handleAdminTestCryptoGateway(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Provider           string `json:"provider"`
		NowPaymentsBaseURL string `json:"nowpayments_base_url"`
		NowPaymentsAPIKey  string `json:"nowpayments_api_key"`
		NowPaymentsSandbox *bool  `json:"nowpayments_sandbox"`
		CryptoProxyURL     string `json:"crypto_proxy_url"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	cfg := *s.effectiveSibVPNSettings(r.Context())
	if strings.TrimSpace(req.NowPaymentsBaseURL) != "" {
		cfg.NowPaymentsBaseURL = strings.TrimRight(strings.TrimSpace(req.NowPaymentsBaseURL), "/")
	}
	if strings.TrimSpace(req.NowPaymentsAPIKey) != "" {
		cfg.NowPaymentsAPIKey = strings.TrimSpace(req.NowPaymentsAPIKey)
	}
	if req.NowPaymentsSandbox != nil {
		cfg.NowPaymentsSandbox = *req.NowPaymentsSandbox
	}
	if strings.TrimSpace(req.CryptoProxyURL) != "" {
		cfg.CryptoProxyURL = strings.TrimSpace(req.CryptoProxyURL)
	}

	msg, err := payments.TestCryptoGateway(r.Context(), &cfg, req.Provider)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": msg})
}

func (s *Server) handleAdminListSibVPNOrders(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	orders, err := s.Store.ListSibVPNOrders(r.Context(), limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if orders == nil {
		orders = []*models.SibVPNOrder{}
	}
	writeJSON(w, http.StatusOK, orders)
}

func (s *Server) handleAdminApproveSibVPNOrder(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	order, err := s.Store.GetSibVPNOrder(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "سفارش یافت نشد")
		return
	}
	var body struct {
		GroupID string `json:"group_id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if strings.TrimSpace(body.GroupID) != "" {
		if grp, err := s.Store.GetGroup(r.Context(), strings.TrimSpace(body.GroupID)); err == nil {
			order.GroupID = grp.ID
			order.GroupName = grp.Name
		}
	}
	if strings.TrimSpace(order.GroupID) == "" {
		writeErr(w, http.StatusBadRequest, "پلن (گروه) برای این فیش مشخص نیست؛ لطفاً ابتدا یک پلن انتخاب کنید.")
		return
	}
	if err := s.fulfillPaidOrder(r.Context(), order, order.ExternalID); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(r, "sibvpn_card_approved", "sibvpn_order", order.ID, map[string]string{
		"username":   order.Username,
		"group_name": order.GroupName,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "فیش تایید و اکانت کاربر فعال شد"})
}

func (s *Server) handleAdminRejectSibVPNOrder(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	order, err := s.Store.GetSibVPNOrder(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "سفارش یافت نشد")
		return
	}
	if order.Status == "paid" {
		writeErr(w, http.StatusBadRequest, "سفارش قبلاً تایید و تحویل داده شده است")
		return
	}
	order.Status = "rejected"
	if err := s.Store.UpdateSibVPNOrder(r.Context(), order); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(r, "sibvpn_card_rejected", "sibvpn_order", order.ID, map[string]string{
		"username": order.Username,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "فیش رد شد"})
}

func (s *Server) handleAdminListOvpnProfiles(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListSibVPNOvpnProfiles(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if list == nil {
		list = []*models.SibVPNOvpnProfile{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleAdminCreateOvpnProfile(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name       string `json:"name"`
		Location   string `json:"location"`
		ConfigText string `json:"config_text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	cfgText := strings.TrimSpace(body.ConfigText)
	if cfgText == "" {
		writeErr(w, http.StatusBadRequest, "محتوای فایل .ovpn الزامی است")
		return
	}
	host, port, transport := parseOvpnMetadata(cfgText)
	if host == "" {
		writeErr(w, http.StatusBadRequest, "خط remote (آدرس سرور) در فایل .ovpn یافت نشد")
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		name = fmt.Sprintf("%s • OpenVPN %s", host, strings.ToUpper(transport))
	}

	prof := &models.SibVPNOvpnProfile{
		ID:         uuid.NewString(),
		Name:       name,
		Location:   strings.TrimSpace(body.Location),
		Host:       host,
		Port:       port,
		Transport:  transport,
		ConfigText: cfgText,
		IsActive:   true,
		CreatedAt:  time.Now(),
	}
	if err := s.Store.CreateSibVPNOvpnProfile(r.Context(), prof); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(r, "create_sibvpn_ovpn", "sibvpn_ovpn", prof.Name, map[string]string{
		"host":      prof.Host,
		"port":      strconv.Itoa(prof.Port),
		"transport": prof.Transport,
	})
	writeJSON(w, http.StatusCreated, prof)
}

func (s *Server) handleAdminToggleOvpnProfile(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IsActive bool `json:"is_active"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if err := s.Store.SetSibVPNOvpnProfileActive(r.Context(), id, body.IsActive); err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "is_active": body.IsActive})
}

func (s *Server) handleAdminDeleteOvpnProfile(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if err := s.Store.DeleteSibVPNOvpnProfile(r.Context(), id); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(r, "delete_sibvpn_ovpn", "sibvpn_ovpn", id, nil)
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func parseOvpnMetadata(cfg string) (host string, port int, transport string) {
	port = 1194
	transport = "udp"
	for _, rawLine := range strings.Split(cfg, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		switch strings.ToLower(fields[0]) {
		case "remote":
			if len(fields) >= 2 && host == "" {
				host = fields[1]
			}
			if len(fields) >= 3 {
				if p, err := strconv.Atoi(fields[2]); err == nil && p > 0 {
					port = p
				}
			}
		case "proto":
			if len(fields) >= 2 {
				p := strings.ToLower(fields[1])
				if strings.HasPrefix(p, "tcp") {
					transport = "tcp"
				} else if strings.HasPrefix(p, "udp") {
					transport = "udp"
				}
			}
		}
	}
	return host, port, transport
}

// --- Public / Subscriber Endpoints ---

func (s *Server) handleClientPublicConfig(w http.ResponseWriter, r *http.Request) {
	cfg := s.effectiveSibVPNSettings(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled":              cfg.Enabled,
		"allow_registration":   cfg.AllowRegistration,
		"trial_enabled":        cfg.TrialEnabled,
		"support_telegram":     cfg.SupportTelegram,
		"nowpayments_enabled":  cfg.NowPaymentsEnabled,
		"coinpayments_enabled": cfg.CoinPaymentsEnabled,
	})
}

// handleClientRegister registers a new subscriber account.
// When trial_enabled=false (default), the account starts expired/unpaid so the user can purchase a plan
// (automatically via NOWPayments/CoinPayments or via Card-to-Card/Telegram) before connecting to VPN.
func (s *Server) handleClientRegister(w http.ResponseWriter, r *http.Request) {
	cfg := s.effectiveSibVPNSettings(r.Context())
	if !cfg.AllowRegistration {
		writeErr(w, http.StatusForbidden, "ثبت‌نام مستقیم در اپلیکیشن غیرفعال است")
		return
	}

	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
		FullName string `json:"full_name"`
		Email    string `json:"email"`
		Phone    string `json:"phone"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}

	username := strings.TrimSpace(body.Username)
	if !validUsernameRe.MatchString(username) {
		writeErr(w, http.StatusBadRequest, "نام کاربری باید بین ۳ تا ۳۲ کاراکتر (حروف انگلیسی، عدد، نقطه یا خط تیره) باشد")
		return
	}
	if len(body.Password) < 4 {
		writeErr(w, http.StatusBadRequest, "رمز عبور باید حداقل ۴ کاراکتر باشد")
		return
	}
	if _, err := s.Store.GetUserByUsername(r.Context(), username); err == nil {
		writeErr(w, http.StatusConflict, "این نام کاربری قبلاً ثبت شده است")
		return
	}

	now := time.Now()
	newUser := &models.User{
		Username:         username,
		PasswordPlain:    body.Password,
		FullName:         strings.TrimSpace(body.FullName),
		Email:            strings.TrimSpace(body.Email),
		Phone:            strings.TrimSpace(body.Phone),
		CustomAttributes: map[string]string{"registered_via": "sibvpn_app"},
		Comment:          "ثبت‌نام از اپلیکیشن SibVPN",
	}

	if cfg.TrialEnabled && strings.TrimSpace(cfg.TrialGroupID) != "" {
		gid := strings.TrimSpace(cfg.TrialGroupID)
		if grp, err := s.Store.GetGroup(r.Context(), gid); err == nil && grp != nil {
			newUser.GroupID = &gid
			newUser.Status = "active"
			newUser.TrafficMode = "inherit"
			if grp.ExpireMode == "fixed_date" {
				newUser.ExpiresAt = models.AddDuration(now, grp.DurationValue, grp.DurationUnit)
			}
		} else {
			expiredAt := now.Add(-1 * time.Second)
			newUser.Status = "expired"
			newUser.TrafficMode = "total"
			newUser.ExpiresAt = &expiredAt
		}
	} else {
		// Trial disabled (default): account exists for purchasing a subscription, cannot connect until paid.
		expiredAt := now.Add(-1 * time.Second)
		newUser.Status = "expired"
		newUser.TrafficMode = "total"
		newUser.TrafficLimitBytes = 0
		newUser.ExpiresAt = &expiredAt
	}

	if err := s.Store.CreateUser(r.Context(), newUser); err != nil {
		writeErr(w, http.StatusConflict, "امکان ایجاد حساب کاربری وجود ندارد: "+err.Error())
		return
	}

	// Provision 3X-UI automatically if trial is active and trial group is bound to a 3X-UI panel
	if newUser.Status == "active" && newUser.GroupID != nil && s.XUI != nil {
		if grp, err := s.Store.GetGroup(r.Context(), *newUser.GroupID); err == nil && grp != nil &&
			grp.XUIPanelID != nil && *grp.XUIPanelID != "" && grp.XUIInboundID > 0 {
			_ = s.XUI.ProvisionUser(r.Context(), newUser, grp, *grp.XUIPanelID, grp.XUIInboundID)
		}
	}

	signed, expiresIn, err := s.issueSubscriberToken(newUser)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "token signing failed")
		return
	}

	profile, err := s.buildClientProfile(r.Context(), newUser)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"token":      signed,
		"expires_in": expiresIn,
		"profile":    profile,
	})
}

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

	signed, expiresIn, err := s.issueSubscriberToken(u)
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
		"expires_in": expiresIn,
		"profile":    profile,
	})
}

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

func (s *Server) handleClientPlans(w http.ResponseWriter, r *http.Request) {
	cfg := s.effectiveSibVPNSettings(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"payment_info": s.toClientPaymentInfo(cfg),
		"plans":        s.listClientPlans(r.Context(), cfg.USDRateToman),
	})
}

// handleClientCreateCryptoOrder creates an automatic NOWPayments or CoinPayments checkout invoice
// and returns pay_url so the app opens the crypto gateway; webhook auto-activates the subscription upon payment.
func (s *Server) handleClientCreateCryptoOrder(w http.ResponseWriter, r *http.Request) {
	c := getSubscriberClaims(r)
	cfg := s.effectiveSibVPNSettings(r.Context())

	var body struct {
		GroupID  string `json:"group_id"`
		Provider string `json:"provider"` // nowpayments | coinpayments
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	provider := strings.ToLower(strings.TrimSpace(body.Provider))
	if provider == "" {
		if cfg.NowPaymentsEnabled {
			provider = "nowpayments"
		} else if cfg.CoinPaymentsEnabled {
			provider = "coinpayments"
		}
	}

	grp, err := s.Store.GetGroup(r.Context(), strings.TrimSpace(body.GroupID))
	if err != nil || grp == nil {
		writeErr(w, http.StatusNotFound, "تعرفه انتخاب‌شده یافت نشد")
		return
	}
	if grp.Price <= 0 {
		writeErr(w, http.StatusBadRequest, "قیمت این تعرفه در پنل تنظیم نشده است")
		return
	}

	u, err := s.Store.GetUser(r.Context(), c.UserID)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "subscriber not found")
		return
	}

	amountUSD := grp.Price / cfg.USDRateToman
	if amountUSD < 1.0 {
		amountUSD = 1.0
	}
	amountUSD = float64(int(amountUSD*100+0.5)) / 100.0

	order := &models.SibVPNOrder{
		ID:          uuid.NewString(),
		UserID:      u.ID,
		Username:    u.Username,
		GroupID:     grp.ID,
		GroupName:   grp.Name,
		AmountToman: grp.Price,
		AmountUSD:   amountUSD,
		Provider:    provider,
		Status:      "pending",
		CreatedAt:   time.Now(),
	}

	publicBase := strings.TrimRight(strings.TrimSpace(cfg.PublicAPIURL), "/")
	if publicBase == "" && r.Host != "" {
		scheme := "https"
		if r.TLS == nil && strings.HasPrefix(r.Host, "localhost") {
			scheme = "http"
		}
		publicBase = scheme + "://" + r.Host
	}

	desc := fmt.Sprintf("SibVPN %s (%s)", grp.Name, u.Username)
	var inv *payments.InvoiceResult

	switch provider {
	case "nowpayments":
		if !cfg.NowPaymentsEnabled {
			writeErr(w, http.StatusBadRequest, "درگاه NOWPayments فعال نیست")
			return
		}
		cbURL := ""
		if publicBase != "" {
			cbURL = publicBase + "/api/v1/sibvpn/webhook/nowpayments"
		}
		inv, err = payments.CreateNowPaymentsInvoice(r.Context(), cfg, order.ID, amountUSD, desc, cbURL)
	case "coinpayments":
		if !cfg.CoinPaymentsEnabled {
			writeErr(w, http.StatusBadRequest, "درگاه CoinPayments فعال نیست")
			return
		}
		ipnURL := ""
		if publicBase != "" {
			ipnURL = publicBase + "/api/v1/sibvpn/webhook/coinpayments"
		}
		inv, err = payments.CreateCoinPaymentsTransaction(r.Context(), cfg, order.ID, amountUSD, u.Email, desc, ipnURL)
	default:
		writeErr(w, http.StatusBadRequest, "درگاه ارز دیجیتال فعالی انتخاب نشده است")
		return
	}

	if err != nil {
		writeErr(w, http.StatusBadGateway, "خطا در ایجاد فاکتور ارز دیجیتال: "+err.Error())
		return
	}

	order.ExternalID = inv.ExternalID
	order.PayURL = inv.PayURL
	if err := s.Store.CreateSibVPNOrder(r.Context(), order); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"order_id":     order.ID,
		"provider":     order.Provider,
		"amount_toman": order.AmountToman,
		"amount_usd":   order.AmountUSD,
		"pay_url":      order.PayURL,
		"status":       order.Status,
	})
}

// handleNowPaymentsWebhook verifies HMAC-SHA512 IPN from NOWPayments and automatically activates the user's plan.
func (s *Server) handleNowPaymentsWebhook(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "failed to read webhook body")
		return
	}
	cfg := s.effectiveSibVPNSettings(r.Context())
	sig := r.Header.Get("x-nowpayments-sig")
	if !payments.VerifyNowPaymentsSignature(raw, cfg.NowPaymentsIPNSecret, sig) {
		writeErr(w, http.StatusUnauthorized, "invalid NOWPayments HMAC signature")
		return
	}

	var payload struct {
		OrderID       string `json:"order_id"`
		PaymentStatus string `json:"payment_status"`
		PaymentID     any    `json:"payment_id"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil || payload.OrderID == "" {
		writeErr(w, http.StatusBadRequest, "invalid payload")
		return
	}

	order, err := s.Store.GetSibVPNOrder(r.Context(), payload.OrderID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "order not found")
		return
	}

	status := strings.ToLower(strings.TrimSpace(payload.PaymentStatus))
	if status == "finished" || status == "confirmed" {
		if err := s.fulfillPaidOrder(r.Context(), order, fmt.Sprintf("%v", payload.PaymentID)); err != nil {
			log.Printf("[SIBVPN] NOWPayments fulfill failed order=%s: %v", order.ID, err)
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	} else if status == "failed" || status == "expired" || status == "refunded" {
		if order.Status != "paid" {
			order.Status = status
			_ = s.Store.UpdateSibVPNOrder(r.Context(), order)
		}
	}

	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleCoinPaymentsWebhook verifies HMAC-SHA512 IPN from CoinPayments and automatically activates the user's plan.
func (s *Server) handleCoinPaymentsWebhook(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "failed to read IPN body")
		return
	}
	cfg := s.effectiveSibVPNSettings(r.Context())
	hmacHdr := r.Header.Get("HMAC")
	if !payments.VerifyCoinPaymentsIPN(raw, cfg.CoinPaymentsIPNSecret, hmacHdr) {
		writeErr(w, http.StatusUnauthorized, "invalid CoinPayments HMAC signature")
		return
	}

	vals, err := url.ParseQuery(string(raw))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid form payload")
		return
	}
	if cfg.CoinPaymentsMerchantID != "" && vals.Get("merchant") != cfg.CoinPaymentsMerchantID {
		writeErr(w, http.StatusUnauthorized, "merchant mismatch")
		return
	}

	orderID := strings.TrimSpace(vals.Get("invoice"))
	if orderID == "" {
		orderID = strings.TrimSpace(vals.Get("custom"))
	}
	order, err := s.Store.GetSibVPNOrder(r.Context(), orderID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "order not found")
		return
	}

	statusCode, _ := strconv.Atoi(vals.Get("status"))
	if statusCode >= 100 || statusCode == 2 {
		if err := s.fulfillPaidOrder(r.Context(), order, vals.Get("txn_id")); err != nil {
			log.Printf("[SIBVPN] CoinPayments fulfill failed order=%s: %v", order.ID, err)
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	} else if statusCode < 0 && order.Status != "paid" {
		order.Status = "failed"
		_ = s.Store.UpdateSibVPNOrder(r.Context(), order)
	}

	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// fulfillPaidOrder atomically marks an order paid, activates/recharges the subscriber's IBSx group & quota,
// provisions/syncs 3X-UI if bound, records CreditLog, and notifies admins via Telegram Bot.
func (s *Server) fulfillPaidOrder(ctx context.Context, order *models.SibVPNOrder, externalRef string) error {
	if order.Status == "paid" {
		return nil // idempotent webhook replay
	}

	u, err := s.Store.GetUser(ctx, order.UserID)
	if err != nil {
		return fmt.Errorf("user not found: %w", err)
	}
	grp, err := s.Store.GetGroup(ctx, order.GroupID)
	if err != nil {
		return fmt.Errorf("group not found: %w", err)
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

	// Extend from current active expiry if still valid, else from now
	base := now
	if u.ExpiresAt != nil && u.ExpiresAt.After(now) {
		base = *u.ExpiresAt
	}
	u.ExpiresAt = models.AddDuration(base, grp.DurationValue, grp.DurationUnit)

	if err := s.Store.UpdateUser(ctx, u); err != nil {
		return err
	}

	// Auto-provision or sync Sanaei 3X-UI if this group is linked to a 3X-UI panel
	if s.XUI != nil && grp.XUIPanelID != nil && *grp.XUIPanelID != "" && grp.XUIInboundID > 0 {
		_ = s.XUI.ProvisionUser(ctx, u, grp, *grp.XUIPanelID, grp.XUIInboundID)
		_ = s.XUI.ResetUserTraffic(ctx, u)
	}

	paidAt := now
	order.Status = "paid"
	order.PaidAt = &paidAt
	if externalRef != "" {
		order.ExternalID = externalRef
	}
	if err := s.Store.UpdateSibVPNOrder(ctx, order); err != nil {
		return err
	}

	_ = s.Store.AppendCreditLog(ctx, &models.CreditLog{
		UserID:        u.ID,
		Username:      u.Username,
		AdminID:       "system",
		AdminUsername: order.Provider,
		Action:        "auto_crypto_purchase",
		DeltaCredit:   order.AmountToman,
		Comment:       fmt.Sprintf("خرید خودکار %s از طریق %s ($%.2f)", grp.Name, order.Provider, order.AmountUSD),
		CreatedAt:     now,
	})

	if s.Bot != nil {
		msg := fmt.Sprintf(
			"✅ <b>پرداخت خودکار ارز دیجیتال انجام و اکانت فعال شد!</b>\n\n"+
				"👤 کاربر: <code>%s</code>\n"+
				"📦 پلن: <b>%s</b>\n"+
				"🏦 درگاه: %s\n"+
				"💵 مبلغ: $%.2f\n"+
				"🔖 شناسه سفارش: <code>%s</code>",
			html.EscapeString(u.Username),
			html.EscapeString(grp.Name),
			html.EscapeString(order.Provider),
			order.AmountUSD,
			html.EscapeString(order.ID),
		)
		go func(text string) {
			notifyCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_ = s.Bot.NotifyAdmins(notifyCtx, text)
		}(msg)
	}

	return nil
}

// handleClientPaymentReceipt records a Card-to-Card payment receipt as a pending SibVPN order
// and notifies admins via Telegram Bot with inline one-tap Approve & Deliver / Reject buttons.
func (s *Server) handleClientPaymentReceipt(w http.ResponseWriter, r *http.Request) {
	c := getSubscriberClaims(r)
	var body struct {
		GroupID       string `json:"group_id"`
		PlanName      string `json:"plan_name"`
		PaymentMethod string `json:"payment_method"`
		Amount        string `json:"amount"`
		TrackingCode  string `json:"tracking_code"`
		Note          string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	tracking := strings.TrimSpace(body.TrackingCode)
	if tracking == "" {
		writeErr(w, http.StatusBadRequest, "شماره پیگیری یا ۴ رقم آخر کارت الزامی است")
		return
	}

	planName := strings.TrimSpace(body.PlanName)
	var matchedGroup *models.UserGroup
	if gid := strings.TrimSpace(body.GroupID); gid != "" {
		if g, err := s.Store.GetGroup(r.Context(), gid); err == nil {
			matchedGroup = g
		}
	}
	if matchedGroup == nil && planName != "" {
		if groups, err := s.Store.ListGroups(r.Context()); err == nil {
			lowerPlan := strings.ToLower(planName)
			for _, g := range groups {
				if strings.EqualFold(strings.TrimSpace(g.Name), planName) {
					matchedGroup = g
					break
				}
			}
			if matchedGroup == nil {
				for _, g := range groups {
					gn := strings.ToLower(strings.TrimSpace(g.Name))
					if gn != "" && (strings.Contains(lowerPlan, gn) || strings.Contains(gn, lowerPlan)) {
						matchedGroup = g
						break
					}
				}
			}
		}
	}

	amountToman := parseNumericAmount(body.Amount)
	groupID := ""
	if matchedGroup != nil {
		groupID = matchedGroup.ID
		planName = matchedGroup.Name
		if amountToman <= 0 && matchedGroup.Price > 0 {
			amountToman = matchedGroup.Price
		}
	}
	if planName == "" {
		planName = "نامشخص"
	}

	cfg := s.effectiveSibVPNSettings(r.Context())
	usdRate := cfg.USDRateToman
	if usdRate <= 0 {
		usdRate = 65000
	}
	amountUSD := 0.0
	if amountToman > 0 {
		amountUSD = float64(int((amountToman/usdRate)*100+0.5)) / 100.0
	}

	order := &models.SibVPNOrder{
		ID:          uuid.NewString(),
		UserID:      c.UserID,
		Username:    c.Username,
		GroupID:     groupID,
		GroupName:   planName,
		AmountToman: amountToman,
		AmountUSD:   amountUSD,
		Provider:    "card_to_card",
		ExternalID:  tracking,
		PayURL:      strings.TrimSpace(body.Note),
		Status:      "pending",
		CreatedAt:   time.Now(),
	}
	if err := s.Store.CreateSibVPNOrder(r.Context(), order); err != nil {
		writeErr(w, http.StatusInternalServerError, "خطا در ثبت سفارش کارت‌به‌کارت: "+err.Error())
		return
	}

	_ = s.Store.AppendAuditLog(r.Context(), &models.AuditLog{
		AdminID:       c.UserID,
		AdminUsername: c.Username,
		Action:        "sibvpn_card_receipt",
		EntityType:    "sibvpn_order",
		EntityID:      order.ID,
		Details: map[string]string{
			"plan_name":     planName,
			"group_id":      groupID,
			"amount":        strings.TrimSpace(body.Amount),
			"tracking_code": tracking,
			"note":          strings.TrimSpace(body.Note),
		},
		IPAddress: r.RemoteAddr,
		CreatedAt: time.Now(),
	})

	if s.Bot != nil {
		amountText := strings.TrimSpace(body.Amount)
		if amountText == "" && amountToman > 0 {
			amountText = fmt.Sprintf("%.0f تومان", amountToman)
		}
		if amountText == "" {
			amountText = "—"
		}
		noteText := strings.TrimSpace(body.Note)
		if noteText == "" {
			noteText = "—"
		}
		msg := fmt.Sprintf(
			"💳 <b>فیش کارت‌به‌کارت جدید از اپلیکیشن SibVPN</b>\n\n"+
				"👤 کاربر: <code>%s</code>\n"+
				"📦 پلن انتخابی: <b>%s</b>\n"+
				"💵 مبلغ: <b>%s</b>\n"+
				"🔖 کد پیگیری: <code>%s</code>\n"+
				"📝 توضیح: %s\n\n"+
				"با زدن دکمه تایید، اشتراک کاربر بلافاصله فعال و تحویل داده می‌شود:",
			html.EscapeString(c.Username),
			html.EscapeString(planName),
			html.EscapeString(amountText),
			html.EscapeString(tracking),
			html.EscapeString(noteText),
		)

		var buttons [][]tgbot.InlineButton
		if order.GroupID != "" {
			buttons = [][]tgbot.InlineButton{
				{
					{Text: "✅ تایید و تحویل اکانت", CallbackData: "sib_ok:" + order.ID},
					{Text: "❌ رد فیش", CallbackData: "sib_no:" + order.ID},
				},
				{
					{Text: "📦 تغییر پلن و تایید", CallbackData: "sib_pick:" + order.ID},
				},
			}
		} else {
			buttons = [][]tgbot.InlineButton{
				{
					{Text: "📦 انتخاب پلن و تحویل اکانت", CallbackData: "sib_pick:" + order.ID},
					{Text: "❌ رد فیش", CallbackData: "sib_no:" + order.ID},
				},
			}
		}

		go func(text string, btns [][]tgbot.InlineButton) {
			notifyCtx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			_ = s.Bot.NotifyAdminsWithButtons(notifyCtx, text, btns)
		}(msg, buttons)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"order_id": order.ID,
		"message":  "رسید کارت‌به‌کارت شما ثبت شد و برای تایید فوری به ربات مدیریت ارسال گردید.",
	})
}

func parseNumericAmount(raw string) float64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	var b strings.Builder
	for _, r := range raw {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r >= '۰' && r <= '۹':
			b.WriteRune('0' + (r - '۰'))
		case r >= '٠' && r <= '٩':
			b.WriteRune('0' + (r - '٠'))
		case r == '.':
			b.WriteRune('.')
		}
	}
	v, _ := strconv.ParseFloat(b.String(), 64)
	return v
}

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

func (s *Server) toClientPaymentInfo(cfg *models.SibVPNSettings) ClientPaymentInfo {
	return ClientPaymentInfo{
		AllowRegistration:    cfg.AllowRegistration,
		TrialEnabled:         cfg.TrialEnabled,
		CardNumber:           cfg.CardNumber,
		CardHolder:           cfg.CardHolder,
		SupportTelegram:      cfg.SupportTelegram,
		USDRateToman:         cfg.USDRateToman,
		NowPaymentsEnabled:   cfg.NowPaymentsEnabled,
		CoinPaymentsEnabled:  cfg.CoinPaymentsEnabled,
		CoinPaymentsCurrency: cfg.CoinPaymentsCurrency,
	}
}

func (s *Server) listClientPlans(ctx context.Context, usdRate float64) []ClientPlanItem {
	groups, err := s.Store.ListGroups(ctx)
	if err != nil {
		return nil
	}
	if usdRate <= 0 {
		usdRate = 65000
	}
	out := make([]ClientPlanItem, 0, len(groups))
	for _, g := range groups {
		sim := 1
		if g.SimultaneousUse != nil && *g.SimultaneousUse > 0 {
			sim = *g.SimultaneousUse
		}
		usd := 0.0
		if g.Price > 0 {
			usd = float64(int((g.Price/usdRate)*100+0.5)) / 100.0
			if usd < 1.0 {
				usd = 1.0
			}
		}
		out = append(out, ClientPlanItem{
			ID:                  g.ID,
			Name:                g.Name,
			Description:         g.Description,
			Price:               g.Price,
			PriceUSD:            usd,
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
	cfg := s.effectiveSibVPNSettings(ctx)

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

	// Only return VPN nodes when account is active (expired/unpaid registered accounts must buy a plan first!)
	if u.Status == "active" {
		if strings.TrimSpace(u.XUIShareLink) != "" {
			servers = append(servers, parseShareLinkNode("xui-primary", "سرور اختصاصی Xray", u.XUIShareLink))
		}
		for key, val := range u.CustomAttributes {
			val = strings.TrimSpace(val)
			if val == "" {
				continue
			}
			lower := strings.ToLower(key)
			if strings.HasPrefix(val, "vless://") || strings.HasPrefix(val, "vmess://") {
				servers = append(servers, parseShareLinkNode("attr-"+lower, "سرور "+key, val))
			}
		}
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

		// Uploaded OpenVPN (.ovpn) server profiles (managed live from IBSx Web Admin Panel)
		uploadedOvpnHosts := make(map[string]bool)
		if isProtoAllowed("openvpn") {
			if ovpnList, err := s.Store.ListSibVPNOvpnProfiles(ctx); err == nil {
				for _, op := range ovpnList {
					if !op.IsActive {
						continue
					}
					uploadedOvpnHosts[strings.ToLower(strings.TrimSpace(op.Host))] = true
					servers = append(servers, ClientVPNNode{
						ID:         "ovpn-" + op.ID,
						Name:       op.Name,
						Protocol:   "openvpn",
						Host:       op.Host,
						Port:       op.Port,
						Location:   op.Location,
						Username:   u.Username,
						Password:   u.PasswordPlain,
						ConfigText: op.ConfigText,
						Transport:  op.Transport,
					})
				}
			}
		}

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
			nodes, modified := s.buildNodesForRAS(ctx, dev, u, isProtoAllowed, uploadedOvpnHosts)
			if modified {
				userDirty = true
			}
			servers = append(servers, nodes...)
		}
		if userDirty {
			_ = s.Store.UpdateUser(ctx, u)
		}
	}

	return &ClientProfileResponse{
		ServerTime:  time.Now(),
		User:        summary,
		Servers:     servers,
		PaymentInfo: s.toClientPaymentInfo(cfg),
		Plans:       s.listClientPlans(ctx, cfg.USDRateToman),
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

func (s *Server) buildNodesForRAS(ctx context.Context, dev *models.RASDevice, u *models.User, isProtoAllowed func(string) bool, uploadedOvpnHosts map[string]bool) ([]ClientVPNNode, bool) {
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
			// Skip generic fallback OpenVPN node when real .ovpn profile(s) were uploaded in Web Panel for this host
			if uploadedOvpnHosts[strings.ToLower(host)] && strings.TrimSpace(attrs["openvpn_config"]) == "" {
				continue
			}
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
