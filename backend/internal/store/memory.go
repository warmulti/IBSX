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
	mu       sync.RWMutex
	admins   map[string]*models.Admin
	ras      map[string]*models.RASDevice
	vsas     map[string]*models.VSADictionaryEntry
	pools    map[string]*models.IPPool
	plans    map[string]*models.ChargePlan
	groups   map[string]*models.UserGroup
	users    map[string]*models.User
	sessions map[string]*models.ActiveSession // keyed by AcctUniqueID
	connLogs []*models.ConnectionLog
	authLogs []*models.AuthLog
	credLogs []*models.CreditLog
}

func NewMemoryStore(defaultAdminUser, defaultAdminPass string) *MemoryStore {
	s := &MemoryStore{
		admins:   make(map[string]*models.Admin),
		ras:      make(map[string]*models.RASDevice),
		vsas:     make(map[string]*models.VSADictionaryEntry),
		pools:    make(map[string]*models.IPPool),
		plans:    make(map[string]*models.ChargePlan),
		groups:   make(map[string]*models.UserGroup),
		users:    make(map[string]*models.User),
		sessions: make(map[string]*models.ActiveSession),
	}
	s.seedDefaults(defaultAdminUser, defaultAdminPass)
	return s
}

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

	// Default IP Pool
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

	// Default Charge Plans
	plan1ID := uuid.NewString()
	s.plans[plan1ID] = &models.ChargePlan{
		ID:                 plan1ID,
		Name:               "VPN-50GB-Monthly",
		PlanType:           "hybrid",
		Price:              150000,
		TrafficLimitBytes:  50 * 1024 * 1024 * 1024, // 50 GB
		TimeLimitSeconds:   0,
		ValidityDays:       30,
		ExpireMode:         "first_login",
		DownloadKbps:       20480, // 20 Mbps
		UploadKbps:         10240, // 10 Mbps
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

	plan2ID := uuid.NewString()
	s.plans[plan2ID] = &models.ChargePlan{
		ID:                 plan2ID,
		Name:               "VPN-Unlimited-FUP",
		PlanType:           "unlimited",
		Price:              290000,
		TrafficLimitBytes:  0,
		ValidityDays:       30,
		ExpireMode:         "first_login",
		DownloadKbps:       51200, // 50 Mbps
		UploadKbps:         25600,
		SimultaneousUse:    3,
		InterimIntervalSec: 60,
		Rules: models.ChargeRules{
			DownloadMultiplier: 1.0,
			UploadMultiplier:   1.0,
			FUPEnabled:         true,
			FUPThresholdBytes:  100 * 1024 * 1024 * 1024, // 100 GB FUP threshold
			FUPDownloadKbps:    4096,                     // Drops to 4 Mbps via CoA
			FUPUploadKbps:      2048,
		},
		Description: "سرویس نامحدود با سیاست مصرف منصفانه (کاهش سرعت خودکار با CoA بعد از ۱۰۰ گیگ)",
		IsActive:    true,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	// Default Group
	groupID := uuid.NewString()
	s.groups[groupID] = &models.UserGroup{
		ID:               groupID,
		Name:             "MikroTik-VPN-Standard",
		ChargePlanID:     &plan1ID,
		IPPoolID:         &poolID,
		OwnerAdminID:     &adminID,
		AllowedRASIDs:    []string{},
		AllowedProtocols: []string{"l2tp", "pptp", "sstp", "openvpn", "ocserv", "wireguard"},
		Attributes:       map[string]string{},
		Description:      "گروه پیش‌فرض سرویس‌های تونل و VPN میکروتیک",
		CreatedAt:        now,
		UpdatedAt:        now,
	}

	// Default Localhost MikroTik RAS (ready for radtest & real MikroTik testing)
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
		APIUseTLS:        false,
		CustomAttributes: map[string]string{},
		Description:      "روتر میکروتیک نمونه (برای تست لوکال با radtest و اتصال L2TP/PPTP/SSTP)",
		IsActive:         true,
		CreatedAt:        now,
		UpdatedAt:        now,
	}

	// Default Demo Subscriber
	userID := uuid.NewString()
	s.users[userID] = &models.User{
		ID:                userID,
		Username:          "demo_vpn",
		PasswordPlain:     "demo1234",
		FullName:          "کاربر تست VPN",
		Email:             "demo@ibs-next.local",
		Phone:             "09120000000",
		GroupID:           &groupID,
		ChargePlanID:      &plan1ID,
		OwnerAdminID:      &adminID,
		Status:            "active",
		CreditBalance:     150000,
		TrafficLimitBytes: 50 * 1024 * 1024 * 1024,
		TrafficUsedBytes:  1280 * 1024 * 1024, // 1.25 GB used
		CustomAttributes:  map[string]string{},
		Comment:           "اکانت آماده برای تست PAP / CHAP / MS-CHAPv2",
		CreatedAt:         now,
		UpdatedAt:         now,
	}
}

func (s *MemoryStore) Close() {}

// --- Admins ---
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

func (s *MemoryStore) ListAdmins(_ context.Context) ([]*models.Admin, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*models.Admin, 0, len(s.admins))
	for _, a := range s.admins {
		cp := *a
		out = append(out, &cp)
	}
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
	// Wildcard 0.0.0.0 RAS entry support for dynamic VPN nodes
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
	if _, ok := s.ras[id]; !ok {
		return ErrNotFound
	}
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
			!strings.Contains(strings.ToLower(u.Phone), q) {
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
	now := time.Now()
	u.CreatedAt, u.UpdatedAt = now, now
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
	if _, ok := s.users[id]; !ok {
		return ErrNotFound
	}
	delete(s.users, id)
	return nil
}

func (s *MemoryStore) AddUserUsage(_ context.Context, userID string, deltaBytes int64, deltaSeconds int64) (*models.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[userID]
	if !ok {
		return nil, ErrNotFound
	}
	if deltaBytes > 0 {
		u.TrafficUsedBytes += deltaBytes
	}
	if deltaSeconds > 0 {
		u.TimeUsedSeconds += deltaSeconds
	}
	u.UpdatedAt = time.Now()
	cp := *u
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

// --- Logs & Dashboard ---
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
	if len(s.authLogs) > 5000 {
		s.authLogs = s.authLogs[:5000]
	}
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

func (s *MemoryStore) GetDashboardStats(_ context.Context) (*models.DashboardStats, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	st := &models.DashboardStats{
		TotalUsers:     int64(len(s.users)),
		OnlineSessions: int64(len(s.sessions)),
		TotalRAS:       int64(len(s.ras)),
		TotalGroups:    int64(len(s.groups)),
		TotalPlans:     int64(len(s.plans)),
	}
	for _, u := range s.users {
		if u.Status == "active" {
			st.ActiveUsers++
		} else if u.Status == "expired" {
			st.ExpiredUsers++
		}
	}
	for _, r := range s.ras {
		if r.IsActive {
			st.ActiveRAS++
		}
	}
	for _, sess := range s.sessions {
		st.LiveUploadBytes += sess.InputOctets
		st.LiveDownloadBytes += sess.OutputOctets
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
