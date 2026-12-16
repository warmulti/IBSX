package store

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/ibs-next/backend/internal/models"
	"golang.org/x/crypto/bcrypt"
)

// MemoryStore is a thread-safe in-memory Repository ideal for instant local development and E2E testing.
type MemoryStore struct {
	mu        sync.RWMutex
	admins    map[string]*models.Admin
	ras       map[string]*models.RASDevice
	xuiPanels    map[string]*models.XUIPanel
	botCfg       *models.BotSettings
	sibvpnCfg    *models.SibVPNSettings
	sibvpnOrders map[string]*models.SibVPNOrder
	sibvpnOvpns  map[string]*models.SibVPNOvpnProfile
	vsas         map[string]*models.VSADictionaryEntry
	pools     map[string]*models.IPPool
	plans     map[string]*models.ChargePlan
	groups    map[string]*models.UserGroup
	users     map[string]*models.User
	saves     map[string]*models.AddUserSave
	sessions  map[string]*models.ActiveSession
	connLogs  []*models.ConnectionLog
	authLogs  []*models.AuthLog
	credLogs  []*models.CreditLog
	depLogs   []*models.DepositLog
	auditLogs []*models.AuditLog
}

func NewMemoryStore(defaultAdminUser, defaultAdminPass string) *MemoryStore {
	s := &MemoryStore{
		admins:    make(map[string]*models.Admin),
		ras:       make(map[string]*models.RASDevice),
		xuiPanels: make(map[string]*models.XUIPanel),
		botCfg: &models.BotSettings{
			APIBaseURL:     "https://api.telegram.org",
			WelcomeMessage: "به ربات مدیریت و فروش سرویس IBS-Next خوش آمدید.",
			UsernamePrefix: "vpn",
			UsernameMode:   "random_digits",
			UsernameLength: 6,
			PasswordMode:   "random_digits",
			PasswordLength: 6,
			LastStatus:     "stopped",
		},
		sibvpnCfg: &models.SibVPNSettings{
			Enabled:              false,
			AllowRegistration:    true,
			TrialEnabled:         false,
			USDRateToman:         65000,
			CoinPaymentsCurrency: "USDT.TRC20",
		},
		sibvpnOrders: make(map[string]*models.SibVPNOrder),
		sibvpnOvpns:  make(map[string]*models.SibVPNOvpnProfile),
		vsas:         make(map[string]*models.VSADictionaryEntry),
		pools:    make(map[string]*models.IPPool),
		plans:    make(map[string]*models.ChargePlan),
		groups:   make(map[string]*models.UserGroup),
		users:    make(map[string]*models.User),
		saves:    make(map[string]*models.AddUserSave),
		sessions: make(map[string]*models.ActiveSession),
	}
	s.seedDefaults(defaultAdminUser, defaultAdminPass)
	return s
}

func intPtr(v int) *int { return &v }

func (s *MemoryStore) seedDefaults(adminUser, adminPass string) {
	now := time.Now()
	if adminUser == "" {
		adminUser = "admin"
	}
	if adminPass == "" {
		adminPass = "admin123"
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte(adminPass), bcrypt.DefaultCost)
	adminID := uuid.NewString()
	s.admins[adminID] = &models.Admin{
		ID:           adminID,
		Username:     adminUser,
		PasswordHash: string(hash),
		FullName:     "System Super Administrator",
		Role:         "superadmin",
		Permissions:  []string{"*"},
		IsActive:     true,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	poolID := uuid.NewString()
	s.pools[poolID] = &models.IPPool{
		ID:           poolID,
		Name:         "VPN-Pool-01",
		StartIP:      "10.100.0.10",
		EndIP:        "10.100.0.250",
		Gateway:      "10.100.0.1",
		DNSPrimary:   "1.1.1.1",
		DNSSecondary: "8.8.8.8",
		RASPoolName:  "vpn-pool",
		Description:  "Default MikroTik L2TP/PPTP/SSTP IP Pool",
		CreatedAt:    now,
	}

	plan1ID := uuid.NewString()
	s.plans[plan1ID] = &models.ChargePlan{
		ID:                 plan1ID,
		Name:               "VPN-50GB-Monthly",
		PlanType:           "hybrid",
		Price:              150000,
		TrafficLimitBytes:  50 * 1024 * 1024 * 1024,
		ValidityDays:       30,
		ExpireMode:         "first_login",
		DownloadKbps:       20480,
		UploadKbps:         10240,
		BurstDownloadKbps:  30720,
		BurstUploadKbps:    15360,
		BurstThresholdKbps: 15360,
		BurstTimeSec:       10,
		SimultaneousUse:    2,
		InterimIntervalSec: 60,
		Rules: models.ChargeRules{
			DownloadMultiplier: 1.0,
			UploadMultiplier:   1.0,
			NightFreeEnabled:   true,
			NightStartHour:     2,
			NightEndHour:       7,
			NightMultiplier:    0.5,
		},
		Description: "پکیج ماهانه ۵۰ گیگابایت VPN با نیم‌بهای شبانه و ۲ کاربر همزمان",
		IsActive:    true,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	// Default IBSng 1/3/6/12 Month Unlimited & Monthly/Total Traffic Groups
	seedGroups := []models.UserGroup{
		{Name: "1-Month-Unlimited", DurationValue: 1, DurationUnit: "months", ExpireMode: "first_login", TrafficMode: "unlimited", DownloadKbps: 20480, UploadKbps: 10240, BurstDownloadKbps: 30720, BurstUploadKbps: 15360, SimultaneousUse: intPtr(2), Price: 120000, Description: "گروه ۱ ماهه نامحدود"},
		{Name: "3-Month-Unlimited", DurationValue: 3, DurationUnit: "months", ExpireMode: "first_login", TrafficMode: "unlimited", DownloadKbps: 20480, UploadKbps: 10240, SimultaneousUse: intPtr(2), Price: 320000, Description: "گروه ۳ ماهه نامحدود"},
		{Name: "6-Month-Unlimited", DurationValue: 6, DurationUnit: "months", ExpireMode: "first_login", TrafficMode: "unlimited", DownloadKbps: 30720, UploadKbps: 15360, SimultaneousUse: intPtr(2), Price: 590000, Description: "گروه ۶ ماهه نامحدود"},
		{Name: "12-Month-Unlimited", DurationValue: 12, DurationUnit: "months", ExpireMode: "first_login", TrafficMode: "unlimited", DownloadKbps: 51200, UploadKbps: 25600, SimultaneousUse: intPtr(3), Price: 990000, Description: "گروه ۱۲ ماهه نامحدود"},
		{Name: "1-Month-50GB", DurationValue: 1, DurationUnit: "months", ExpireMode: "first_login", TrafficMode: "total", TotalTrafficBytes: 50 * 1024 * 1024 * 1024, DownloadKbps: 20480, UploadKbps: 10240, SimultaneousUse: intPtr(2), Price: 95000, Description: "گروه ۱ ماهه ۵۰ گیگ کل"},
		{Name: "3-Month-50GB-Monthly", DurationValue: 3, DurationUnit: "months", ExpireMode: "first_login", TrafficMode: "monthly", MonthlyTrafficBytes: 50 * 1024 * 1024 * 1024, DownloadKbps: 20480, UploadKbps: 10240, SimultaneousUse: intPtr(2), Price: 260000, Description: "گروه ۳ ماهه با ۵۰ گیگ ماهانه (ریست خودکار)"},
		{Name: "6-Month-100GB-Monthly", DurationValue: 6, DurationUnit: "months", ExpireMode: "first_login", TrafficMode: "monthly", MonthlyTrafficBytes: 100 * 1024 * 1024 * 1024, DownloadKbps: 30720, UploadKbps: 15360, SimultaneousUse: intPtr(2), Price: 490000, Description: "گروه ۶ ماهه با ۱۰۰ گیگ ماهانه"},
		{Name: "12-Month-100GB-Monthly", DurationValue: 12, DurationUnit: "months", ExpireMode: "first_login", TrafficMode: "monthly", MonthlyTrafficBytes: 100 * 1024 * 1024 * 1024, DownloadKbps: 51200, UploadKbps: 25600, SimultaneousUse: intPtr(3), Price: 890000, Description: "گروه ۱۲ ماهه با ۱۰۰ گیگ ماهانه"},
	}
	var firstGroupID string
	for i := range seedGroups {
		g := seedGroups[i]
		g.ID = uuid.NewString()
		if i == 0 {
			firstGroupID = g.ID
			g.ChargePlanID = &plan1ID
		}
		g.IPPoolID = &poolID
		g.OwnerAdminID = &adminID
		g.InterimIntervalSec = 60
		g.AllowedProtocols = []string{"l2tp", "pptp", "sstp", "openvpn", "ocserv", "wireguard", "vless", "vmess", "reality"}
		g.Attributes = map[string]string{}
		g.CreatedAt, g.UpdatedAt = now, now
		s.groups[g.ID] = &g
	}

	rasID := uuid.NewString()
	s.ras[rasID] = &models.RASDevice{
		ID:               rasID,
		Name:             "MikroTik-Core-01",
		IPAddress:        "127.0.0.1",
		NASIdentifier:    "MikroTik-Core-01",
		Vendor:           "mikrotik",
		RadiusSecret:     "testing123",
		CoAPort:          3799,
		CoAEnabled:       true,
		APIHost:          "127.0.0.1",
		APIPort:          8728,
		CustomAttributes: map[string]string{},
		Description:      "روتر میکروتیک نمونه",
		IsActive:         true,
		CreatedAt:        now,
		UpdatedAt:        now,
	}

	userID := uuid.NewString()
	s.users[userID] = &models.User{
		ID:                userID,
		Username:          "demo_vpn",
		PasswordPlain:     "demo1234",
		FullName:          "کاربر تست VPN",
		Email:             "demo@ibs-next.local",
		Phone:             "09120000000",
		GroupID:           &firstGroupID,
		ChargePlanID:      &plan1ID,
		OwnerAdminID:      &adminID,
		Status:            "active",
		TrafficMode:       "total",
		CreditBalance:     150000,
		TrafficLimitBytes: 50 * 1024 * 1024 * 1024,
		TrafficUsedBytes:  1280 * 1024 * 1024,
		CustomAttributes:  map[string]string{},
		Comment:           "اکانت آماده برای تست PAP / CHAP / MS-CHAPv2",
		CreatedAt:         now,
		UpdatedAt:         now,
	}
}

func (s *MemoryStore) Close() {}

// --- Admins ---
func (s *MemoryStore) GetAdmin(_ context.Context, id string) (*models.Admin, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.admins[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *a
	return &cp, nil
}

func (s *MemoryStore) GetAdminByUsername(_ context.Context, username string) (*models.Admin, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, a := range s.admins {
		if strings.EqualFold(a.Username, username) {
			cp := *a
			return &cp, nil
		}
	}
	return nil, ErrNotFound
}

func (s *MemoryStore) GetAdminByTelegramID(_ context.Context, chatID int64) (*models.Admin, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, a := range s.admins {
		if a.TelegramChatID != nil && *a.TelegramChatID == chatID {
			cp := *a
			return &cp, nil
		}
	}
	return nil, ErrNotFound
}

func (s *MemoryStore) ListAdmins(_ context.Context) ([]*models.Admin, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*models.Admin, 0, len(s.admins))
	for _, a := range s.admins {
		cp := *a
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Username < out[j].Username })
	return out, nil
}

func (s *MemoryStore) CreateAdmin(_ context.Context, a *models.Admin) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ex := range s.admins {
		if strings.EqualFold(ex.Username, a.Username) {
			return ErrConflict
		}
	}
	if a.ID == "" {
		a.ID = uuid.NewString()
	}
	now := time.Now()
	a.CreatedAt, a.UpdatedAt = now, now
	cp := *a
	s.admins[a.ID] = &cp
	return nil
}

func (s *MemoryStore) UpdateAdmin(_ context.Context, a *models.Admin) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ex, ok := s.admins[a.ID]
	if !ok {
		return ErrNotFound
	}
	a.CreatedAt = ex.CreatedAt
	a.UpdatedAt = time.Now()
	if a.PasswordHash == "" {
		a.PasswordHash = ex.PasswordHash
	}
	cp := *a
	s.admins[a.ID] = &cp
	return nil
}

func (s *MemoryStore) DeleteAdmin(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.admins, id)
	return nil
}

// --- RAS Devices ---
func (s *MemoryStore) ListRAS(_ context.Context) ([]*models.RASDevice, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*models.RASDevice, 0, len(s.ras))
	for _, r := range s.ras {
		cp := *r
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (s *MemoryStore) GetRAS(_ context.Context, id string) (*models.RASDevice, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	r, ok := s.ras[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *r
	return &cp, nil
}

func (s *MemoryStore) FindRASByIPOrNASID(_ context.Context, ip, nasID string) (*models.RASDevice, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, r := range s.ras {
		if r.IPAddress == ip || (nasID != "" && r.NASIdentifier != "" && strings.EqualFold(r.NASIdentifier, nasID)) {
			cp := *r
			return &cp, nil
		}
	}
	for _, r := range s.ras {
		if r.IPAddress == "0.0.0.0" {
			cp := *r
			return &cp, nil
		}
	}
	return nil, ErrNotFound
}

func (s *MemoryStore) CreateRAS(_ context.Context, r *models.RASDevice) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ex := range s.ras {
		if strings.EqualFold(ex.Name, r.Name) {
			return ErrConflict
		}
	}
	if r.ID == "" {
		r.ID = uuid.NewString()
	}
	now := time.Now()
	r.CreatedAt, r.UpdatedAt = now, now
	if r.CoAPort <= 0 {
		r.CoAPort = 3799
	}
	cp := *r
	s.ras[r.ID] = &cp
	return nil
}

func (s *MemoryStore) UpdateRAS(_ context.Context, r *models.RASDevice) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ex, ok := s.ras[r.ID]
	if !ok {
		return ErrNotFound
	}
	r.CreatedAt = ex.CreatedAt
	r.UpdatedAt = time.Now()
	if r.RadiusSecret == "" {
		r.RadiusSecret = ex.RadiusSecret
	}
	if r.APIPassword == "" {
		r.APIPassword = ex.APIPassword
	}
	cp := *r
	s.ras[r.ID] = &cp
	return nil
}

func (s *MemoryStore) DeleteRAS(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.ras, id)
	return nil
}

func (s *MemoryStore) TouchRASLastSeen(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r, ok := s.ras[id]; ok {
		now := time.Now()
		r.LastSeenAt = &now
	}
	return nil
}

// --- VSA Dictionaries ---
func (s *MemoryStore) ListVSAs(_ context.Context) ([]*models.VSADictionaryEntry, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*models.VSADictionaryEntry, 0, len(s.vsas))
	for _, v := range s.vsas {
		cp := *v
		out = append(out, &cp)
	}
	return out, nil
}

func (s *MemoryStore) CreateVSA(_ context.Context, v *models.VSADictionaryEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if v.ID == "" {
		v.ID = uuid.NewString()
	}
	v.CreatedAt = time.Now()
	cp := *v
	s.vsas[v.ID] = &cp
	return nil
}

func (s *MemoryStore) DeleteVSA(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.vsas, id)
	return nil
}

// --- Sanaei 3X-UI Panels ---
func (s *MemoryStore) ListXUIPanels(_ context.Context) ([]*models.XUIPanel, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*models.XUIPanel, 0, len(s.xuiPanels))
	for _, p := range s.xuiPanels {
		cp := *p
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (s *MemoryStore) GetXUIPanel(_ context.Context, id string) (*models.XUIPanel, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.xuiPanels[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *p
	return &cp, nil
}

func (s *MemoryStore) CreateXUIPanel(_ context.Context, p *models.XUIPanel) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ex := range s.xuiPanels {
		if strings.EqualFold(ex.Name, p.Name) {
			return ErrConflict
		}
	}
	if p.ID == "" {
		p.ID = uuid.NewString()
	}
	if p.SyncIntervalSec <= 0 {
		p.SyncIntervalSec = 60
	}
	now := time.Now()
	p.CreatedAt, p.UpdatedAt = now, now
	cp := *p
	s.xuiPanels[p.ID] = &cp
	return nil
}

func (s *MemoryStore) UpdateXUIPanel(_ context.Context, p *models.XUIPanel) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ex, ok := s.xuiPanels[p.ID]
	if !ok {
		return ErrNotFound
	}
	p.CreatedAt = ex.CreatedAt
	p.UpdatedAt = time.Now()
	if p.Password == "" {
		p.Password = ex.Password
	}
	cp := *p
	s.xuiPanels[p.ID] = &cp
	return nil
}

func (s *MemoryStore) DeleteXUIPanel(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.xuiPanels, id)
	return nil
}

func (s *MemoryStore) UpdateXUIPanelStatus(_ context.Context, id string, syncedAt time.Time, status string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.xuiPanels[id]; ok {
		p.LastSyncAt = &syncedAt
		p.LastStatus = status
	}
	return nil
}

// --- Telegram Bot Settings ---
func (s *MemoryStore) GetBotSettings(_ context.Context) (*models.BotSettings, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cp := *s.botCfg
	return &cp, nil
}

func (s *MemoryStore) SaveBotSettings(_ context.Context, cfg *models.BotSettings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg.UpdatedAt = time.Now()
	if cfg.BotToken == "" && s.botCfg != nil {
		cfg.BotToken = s.botCfg.BotToken
	}
	cp := *cfg
	s.botCfg = &cp
	return nil
}

// --- SibVPN App Settings & Automated Crypto Orders ---
func (s *MemoryStore) GetSibVPNSettings(_ context.Context) (*models.SibVPNSettings, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cp := *s.sibvpnCfg
	return &cp, nil
}

func (s *MemoryStore) SaveSibVPNSettings(_ context.Context, cfg *models.SibVPNSettings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cfg.USDRateToman <= 0 {
		cfg.USDRateToman = 65000
	}
	if strings.TrimSpace(cfg.CoinPaymentsCurrency) == "" {
		cfg.CoinPaymentsCurrency = "USDT.TRC20"
	}
	if s.sibvpnCfg != nil {
		if cfg.NowPaymentsAPIKey == "" {
			cfg.NowPaymentsAPIKey = s.sibvpnCfg.NowPaymentsAPIKey
		}
		if cfg.NowPaymentsIPNSecret == "" {
			cfg.NowPaymentsIPNSecret = s.sibvpnCfg.NowPaymentsIPNSecret
		}
		if cfg.CoinPaymentsPublicKey == "" {
			cfg.CoinPaymentsPublicKey = s.sibvpnCfg.CoinPaymentsPublicKey
		}
		if cfg.CoinPaymentsPrivateKey == "" {
			cfg.CoinPaymentsPrivateKey = s.sibvpnCfg.CoinPaymentsPrivateKey
		}
		if cfg.CoinPaymentsIPNSecret == "" {
			cfg.CoinPaymentsIPNSecret = s.sibvpnCfg.CoinPaymentsIPNSecret
		}
	}
	cfg.UpdatedAt = time.Now()
	cp := *cfg
	s.sibvpnCfg = &cp
	return nil
}

func (s *MemoryStore) CreateSibVPNOrder(_ context.Context, o *models.SibVPNOrder) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if o.ID == "" {
		o.ID = uuid.NewString()
	}
	if o.Status == "" {
		o.Status = "pending"
	}
	if o.CreatedAt.IsZero() {
		o.CreatedAt = time.Now()
	}
	cp := *o
	s.sibvpnOrders[o.ID] = &cp
	return nil
}

func (s *MemoryStore) GetSibVPNOrder(_ context.Context, id string) (*models.SibVPNOrder, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	o, ok := s.sibvpnOrders[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *o
	return &cp, nil
}

func (s *MemoryStore) UpdateSibVPNOrder(_ context.Context, o *models.SibVPNOrder) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ex, ok := s.sibvpnOrders[o.ID]
	if !ok {
		return ErrNotFound
	}
	ex.ExternalID = o.ExternalID
	ex.PayURL = o.PayURL
	ex.Status = o.Status
	ex.PaidAt = o.PaidAt
	return nil
}

func (s *MemoryStore) ListSibVPNOrders(_ context.Context, limit int) ([]*models.SibVPNOrder, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 {
		limit = 100
	}
	out := make([]*models.SibVPNOrder, 0, len(s.sibvpnOrders))
	for _, o := range s.sibvpnOrders {
		cp := *o
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// --- SibVPN OpenVPN (.ovpn) Server Profiles ---
func (s *MemoryStore) ListSibVPNOvpnProfiles(_ context.Context) ([]*models.SibVPNOvpnProfile, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*models.SibVPNOvpnProfile, 0, len(s.sibvpnOvpns))
	for _, p := range s.sibvpnOvpns {
		cp := *p
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (s *MemoryStore) CreateSibVPNOvpnProfile(_ context.Context, p *models.SibVPNOvpnProfile) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p.ID == "" {
		p.ID = uuid.NewString()
	}
	if p.CreatedAt.IsZero() {
		p.CreatedAt = time.Now()
	}
	cp := *p
	s.sibvpnOvpns[p.ID] = &cp
	return nil
}

func (s *MemoryStore) SetSibVPNOvpnProfileActive(_ context.Context, id string, active bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.sibvpnOvpns[id]; ok {
		p.IsActive = active
		return nil
	}
	return ErrNotFound
}

func (s *MemoryStore) DeleteSibVPNOvpnProfile(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sibvpnOvpns, id)
	return nil
}

// --- IP Pools ---
func (s *MemoryStore) ListIPPools(_ context.Context) ([]*models.IPPool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*models.IPPool, 0, len(s.pools))
	for _, p := range s.pools {
		cp := *p
		out = append(out, &cp)
	}
	return out, nil
}

func (s *MemoryStore) GetIPPool(_ context.Context, id string) (*models.IPPool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.pools[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *p
	return &cp, nil
}

func (s *MemoryStore) CreateIPPool(_ context.Context, p *models.IPPool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p.ID == "" {
		p.ID = uuid.NewString()
	}
	p.CreatedAt = time.Now()
	cp := *p
	s.pools[p.ID] = &cp
	return nil
}

func (s *MemoryStore) DeleteIPPool(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.pools, id)
	return nil
}

// --- Charge Plans ---
func (s *MemoryStore) ListPlans(_ context.Context) ([]*models.ChargePlan, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*models.ChargePlan, 0, len(s.plans))
	for _, p := range s.plans {
		cp := *p
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (s *MemoryStore) GetPlan(_ context.Context, id string) (*models.ChargePlan, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.plans[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *p
	return &cp, nil
}

func (s *MemoryStore) CreatePlan(_ context.Context, p *models.ChargePlan) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ex := range s.plans {
		if strings.EqualFold(ex.Name, p.Name) {
			return ErrConflict
		}
	}
	if p.ID == "" {
		p.ID = uuid.NewString()
	}
	now := time.Now()
	p.CreatedAt, p.UpdatedAt = now, now
	cp := *p
	s.plans[p.ID] = &cp
	return nil
}

func (s *MemoryStore) UpdatePlan(_ context.Context, p *models.ChargePlan) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ex, ok := s.plans[p.ID]
	if !ok {
		return ErrNotFound
	}
	p.CreatedAt = ex.CreatedAt
	p.UpdatedAt = time.Now()
	cp := *p
	s.plans[p.ID] = &cp
	return nil
}

func (s *MemoryStore) DeletePlan(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.plans, id)
	return nil
}

// --- Groups ---
func (s *MemoryStore) ListGroups(_ context.Context) ([]*models.UserGroup, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*models.UserGroup, 0, len(s.groups))
	for _, g := range s.groups {
		cp := *g
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (s *MemoryStore) GetGroup(_ context.Context, id string) (*models.UserGroup, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	g, ok := s.groups[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *g
	return &cp, nil
}

func (s *MemoryStore) GetGroupByName(_ context.Context, name string) (*models.UserGroup, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, g := range s.groups {
		if strings.EqualFold(g.Name, name) {
			cp := *g
			return &cp, nil
		}
	}
	return nil, ErrNotFound
}

func (s *MemoryStore) CreateGroup(_ context.Context, g *models.UserGroup) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ex := range s.groups {
		if strings.EqualFold(ex.Name, g.Name) {
			return ErrConflict
		}
	}
	if g.ID == "" {
		g.ID = uuid.NewString()
	}
	if g.DurationUnit == "" {
		g.DurationUnit = "months"
	}
	if g.ExpireMode == "" {
		g.ExpireMode = "first_login"
	}
	if g.TrafficMode == "" {
		g.TrafficMode = "unlimited"
	}
	if g.InterimIntervalSec <= 0 {
		g.InterimIntervalSec = 60
	}
	now := time.Now()
	g.CreatedAt, g.UpdatedAt = now, now
	cp := *g
	s.groups[g.ID] = &cp
	return nil
}

func (s *MemoryStore) UpdateGroup(_ context.Context, g *models.UserGroup) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ex, ok := s.groups[g.ID]
	if !ok {
		return ErrNotFound
	}
	g.CreatedAt = ex.CreatedAt
	g.UpdatedAt = time.Now()
	cp := *g
	s.groups[g.ID] = &cp
	return nil
}

func (s *MemoryStore) DeleteGroup(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.groups, id)
	return nil
}

// --- Users ---
func (s *MemoryStore) ListUsers(_ context.Context, search, status, groupID string) ([]*models.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	q := strings.ToLower(strings.TrimSpace(search))
	out := make([]*models.User, 0, len(s.users))
	for _, u := range s.users {
		if status != "" && u.Status != status {
			continue
		}
		if groupID != "" && (u.GroupID == nil || *u.GroupID != groupID) {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(u.Username), q) &&
			!strings.Contains(strings.ToLower(u.FullName), q) &&
			!strings.Contains(strings.ToLower(u.Phone), q) &&
			!strings.Contains(strings.ToLower(u.Comment), q) {
			continue
		}
		cp := *u
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (s *MemoryStore) GetUser(_ context.Context, id string) (*models.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.users[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *u
	return &cp, nil
}

func (s *MemoryStore) GetUserByUsername(_ context.Context, username string) (*models.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, u := range s.users {
		if strings.EqualFold(u.Username, username) {
			cp := *u
			return &cp, nil
		}
	}
	return nil, ErrNotFound
}

func (s *MemoryStore) CreateUser(_ context.Context, u *models.User) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ex := range s.users {
		if strings.EqualFold(ex.Username, u.Username) {
			return ErrConflict
		}
	}
	if u.ID == "" {
		u.ID = uuid.NewString()
	}
	if u.Status == "" {
		u.Status = "active"
	}
	if u.TrafficMode == "" {
		u.TrafficMode = "inherit"
	}
	now := time.Now()
	if u.CreatedAt.IsZero() {
		u.CreatedAt = now
	}
	u.UpdatedAt = now
	cp := *u
	s.users[u.ID] = &cp
	return nil
}

func (s *MemoryStore) UpdateUser(_ context.Context, u *models.User) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ex, ok := s.users[u.ID]
	if !ok {
		return ErrNotFound
	}
	u.CreatedAt = ex.CreatedAt
	u.UpdatedAt = time.Now()
	if u.PasswordPlain == "" {
		u.PasswordPlain = ex.PasswordPlain
	}
	cp := *u
	s.users[u.ID] = &cp
	return nil
}

func (s *MemoryStore) DeleteUser(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.users, id)
	return nil
}

func (s *MemoryStore) ResetUserMonthlyUsageIfDue(_ context.Context, userID string, now time.Time) (*models.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[userID]
	if !ok {
		return nil, ErrNotFound
	}
	if u.MonthlyResetAt == nil {
		next := now.AddDate(0, 1, 0)
		u.MonthlyResetAt = &next
	} else if !now.Before(*u.MonthlyResetAt) {
		next := *u.MonthlyResetAt
		for !now.Before(next) {
			next = next.AddDate(0, 1, 0)
		}
		u.MonthlyTrafficUsedBytes = 0
		u.MonthlyResetAt = &next
		u.UpdatedAt = now
	}
	cp := *u
	return &cp, nil
}

func (s *MemoryStore) AddUserUsage(_ context.Context, userID string, deltaBytes int64, deltaSeconds int64, now time.Time) (*models.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[userID]
	if !ok {
		return nil, ErrNotFound
	}
	// Auto-reset monthly traffic counter if cycle boundary passed
	if u.MonthlyResetAt == nil {
		next := now.AddDate(0, 1, 0)
		u.MonthlyResetAt = &next
	} else if !now.Before(*u.MonthlyResetAt) {
		next := *u.MonthlyResetAt
		for !now.Before(next) {
			next = next.AddDate(0, 1, 0)
		}
		u.MonthlyTrafficUsedBytes = 0
		u.MonthlyResetAt = &next
	}
	if deltaBytes > 0 {
		u.TrafficUsedBytes += deltaBytes
		u.MonthlyTrafficUsedBytes += deltaBytes
	}
	if deltaSeconds > 0 {
		u.TimeUsedSeconds += deltaSeconds
	}
	u.UpdatedAt = now
	cp := *u
	return &cp, nil
}

// --- Add User Saves ---
func (s *MemoryStore) CreateAddUserSave(_ context.Context, save *models.AddUserSave) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if save.ID == "" {
		save.ID = uuid.NewString()
	}
	if save.CreatedAt.IsZero() {
		save.CreatedAt = time.Now()
	}
	for i := range save.Details {
		if save.Details[i].ID == "" {
			save.Details[i].ID = uuid.NewString()
		}
		save.Details[i].SaveID = save.ID
	}
	cp := *save
	s.saves[save.ID] = &cp
	return nil
}

func (s *MemoryStore) ListAddUserSaves(_ context.Context, limit int) ([]*models.AddUserSave, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 {
		limit = 100
	}
	out := make([]*models.AddUserSave, 0, len(s.saves))
	for _, sv := range s.saves {
		cp := *sv
		cp.Details = nil // list view omits heavy detail rows
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (s *MemoryStore) GetAddUserSave(_ context.Context, id string) (*models.AddUserSave, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sv, ok := s.saves[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *sv
	return &cp, nil
}

// --- Active Sessions ---
func (s *MemoryStore) ListActiveSessions(_ context.Context) ([]*models.ActiveSession, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*models.ActiveSession, 0, len(s.sessions))
	for _, sess := range s.sessions {
		cp := *sess
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].StartedAt.After(out[j].StartedAt) })
	return out, nil
}

func (s *MemoryStore) ListUserActiveSessions(_ context.Context, username string) ([]*models.ActiveSession, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []*models.ActiveSession
	for _, sess := range s.sessions {
		if strings.EqualFold(sess.Username, username) {
			cp := *sess
			out = append(out, &cp)
		}
	}
	return out, nil
}

func (s *MemoryStore) GetActiveSession(_ context.Context, uniqueID string) (*models.ActiveSession, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sess, ok := s.sessions[uniqueID]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *sess
	return &cp, nil
}

func (s *MemoryStore) GetActiveSessionByID(_ context.Context, id string) (*models.ActiveSession, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, sess := range s.sessions {
		if sess.ID == id {
			cp := *sess
			return &cp, nil
		}
	}
	return nil, ErrNotFound
}

func (s *MemoryStore) UpsertActiveSession(_ context.Context, sess *models.ActiveSession) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sess.ID == "" {
		if ex, ok := s.sessions[sess.AcctUniqueID]; ok {
			sess.ID = ex.ID
		} else {
			sess.ID = uuid.NewString()
		}
	}
	cp := *sess
	s.sessions[sess.AcctUniqueID] = &cp
	return nil
}

func (s *MemoryStore) DeleteActiveSession(_ context.Context, uniqueID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, uniqueID)
	return nil
}

func (s *MemoryStore) DeleteActiveSessionsByRAS(_ context.Context, rasID string) ([]*models.ActiveSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var removed []*models.ActiveSession
	for k, sess := range s.sessions {
		if sess.RASID == rasID {
			cp := *sess
			removed = append(removed, &cp)
			delete(s.sessions, k)
		}
	}
	return removed, nil
}

// --- Logs, Reports & Dashboard ---
func (s *MemoryStore) AppendConnectionLog(_ context.Context, l *models.ConnectionLog) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if l.ID == "" {
		l.ID = uuid.NewString()
	}
	cp := *l
	s.connLogs = append([]*models.ConnectionLog{&cp}, s.connLogs...)
	if len(s.connLogs) > 5000 {
		s.connLogs = s.connLogs[:5000]
	}
	return nil
}

func (s *MemoryStore) ListConnectionLogs(_ context.Context, username string, limit int) ([]*models.ConnectionLog, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	out := make([]*models.ConnectionLog, 0, limit)
	for _, l := range s.connLogs {
		if username != "" && !strings.EqualFold(l.Username, username) {
			continue
		}
		cp := *l
		out = append(out, &cp)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

func (s *MemoryStore) ListUsageSummaries(_ context.Context, limit int) ([]*models.UsageSummary, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 {
		limit = 100
	}
	agg := make(map[string]*models.UsageSummary)
	for _, c := range s.connLogs {
		u, ok := agg[c.Username]
		if !ok {
			u = &models.UsageSummary{Username: c.Username}
			agg[c.Username] = u
		}
		u.SessionsCount++
		u.TotalTimeSec += c.SessionTimeSec
		u.TotalInput += c.InputOctets
		u.TotalOutput += c.OutputOctets
		u.TotalBytes += c.InputOctets + c.OutputOctets
	}
	out := make([]*models.UsageSummary, 0, len(agg))
	for _, u := range agg {
		out = append(out, u)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].TotalBytes > out[j].TotalBytes })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (s *MemoryStore) AppendAuthLog(_ context.Context, l *models.AuthLog) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if l.ID == "" {
		l.ID = uuid.NewString()
	}
	if l.CreatedAt.IsZero() {
		l.CreatedAt = time.Now()
	}
	cp := *l
	s.authLogs = append([]*models.AuthLog{&cp}, s.authLogs...)
	return nil
}

func (s *MemoryStore) ListAuthLogs(_ context.Context, username string, limit int) ([]*models.AuthLog, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	out := make([]*models.AuthLog, 0, limit)
	for _, l := range s.authLogs {
		if username != "" && !strings.EqualFold(l.Username, username) {
			continue
		}
		cp := *l
		out = append(out, &cp)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

func (s *MemoryStore) AppendCreditLog(_ context.Context, l *models.CreditLog) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if l.ID == "" {
		l.ID = uuid.NewString()
	}
	if l.CreatedAt.IsZero() {
		l.CreatedAt = time.Now()
	}
	cp := *l
	s.credLogs = append([]*models.CreditLog{&cp}, s.credLogs...)
	return nil
}

func (s *MemoryStore) ListCreditLogs(_ context.Context, username string, limit int) ([]*models.CreditLog, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	out := make([]*models.CreditLog, 0, limit)
	for _, l := range s.credLogs {
		if username != "" && !strings.EqualFold(l.Username, username) {
			continue
		}
		cp := *l
		out = append(out, &cp)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

func (s *MemoryStore) AppendDepositLog(_ context.Context, l *models.DepositLog) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if l.ID == "" {
		l.ID = uuid.NewString()
	}
	if l.CreatedAt.IsZero() {
		l.CreatedAt = time.Now()
	}
	cp := *l
	s.depLogs = append([]*models.DepositLog{&cp}, s.depLogs...)
	return nil
}

func (s *MemoryStore) ListDepositLogs(_ context.Context, adminUsername string, limit int) ([]*models.DepositLog, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	out := make([]*models.DepositLog, 0, limit)
	for _, l := range s.depLogs {
		if adminUsername != "" && !strings.EqualFold(l.AdminUsername, adminUsername) {
			continue
		}
		cp := *l
		out = append(out, &cp)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

func (s *MemoryStore) AppendAuditLog(_ context.Context, l *models.AuditLog) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if l.ID == "" {
		l.ID = uuid.NewString()
	}
	if l.CreatedAt.IsZero() {
		l.CreatedAt = time.Now()
	}
	cp := *l
	s.auditLogs = append([]*models.AuditLog{&cp}, s.auditLogs...)
	return nil
}

func (s *MemoryStore) ListAuditLogs(_ context.Context, limit int) ([]*models.AuditLog, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	if len(s.auditLogs) < limit {
		limit = len(s.auditLogs)
	}
	out := make([]*models.AuditLog, 0, limit)
	for i := 0; i < limit; i++ {
		cp := *s.auditLogs[i]
		out = append(out, &cp)
	}
	return out, nil
}

func (s *MemoryStore) CleanLogsBefore(_ context.Context, before time.Time) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var removed int64
	keepConn := s.connLogs[:0]
	for _, c := range s.connLogs {
		if c.StoppedAt.Before(before) {
			removed++
		} else {
			keepConn = append(keepConn, c)
		}
	}
	s.connLogs = keepConn

	keepAuth := s.authLogs[:0]
	for _, a := range s.authLogs {
		if a.CreatedAt.Before(before) {
			removed++
		} else {
			keepAuth = append(keepAuth, a)
		}
	}
	s.authLogs = keepAuth
	return removed, nil
}

func (s *MemoryStore) GetDashboardStats(_ context.Context) (*models.DashboardStats, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	st := &models.DashboardStats{
		TotalUsers:       int64(len(s.users)),
		OnlineSessions:   int64(len(s.sessions)),
		TotalRAS:         int64(len(s.ras)),
		TotalGroups:      int64(len(s.groups)),
		TotalPlans:       int64(len(s.plans)),
		TotalAdmins:      int64(len(s.admins)),
		UsersByGroup:     make(map[string]int64),
		OnlineByRAS:      make(map[string]int64),
		OnlineByProtocol: make(map[string]int64),
	}
	for _, u := range s.users {
		switch u.Status {
		case "active":
			st.ActiveUsers++
		case "expired":
			st.ExpiredUsers++
		case "locked", "disabled":
			st.LockedUsers++
		}
		gName := "بدون گروه"
		if u.GroupID != nil {
			if g, ok := s.groups[*u.GroupID]; ok {
				gName = g.Name
			}
		}
		st.UsersByGroup[gName]++
	}
	for _, r := range s.ras {
		if r.IsActive {
			st.ActiveRAS++
		}
	}
	for _, sess := range s.sessions {
		st.LiveUploadBytes += sess.InputOctets
		st.LiveDownloadBytes += sess.OutputOctets
		st.OnlineByRAS[sess.RASName]++
		st.OnlineByProtocol[sess.Protocol]++
	}
	cutoff := time.Now().Add(-24 * time.Hour)
	for _, a := range s.authLogs {
		if a.CreatedAt.Before(cutoff) {
			continue
		}
		if a.Result == "ACCEPT" {
			st.RecentAuthAccepts++
		} else {
			st.RecentAuthRejects++
		}
	}
	return st, nil
}
