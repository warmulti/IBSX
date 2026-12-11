package models

import (
	"time"
)

// Admin represents a system administrator, operator, or reseller (IBSng multi-admin RBAC).
type Admin struct {
	ID             string    `json:"id"`
	Username       string    `json:"username"`
	PasswordHash   string    `json:"-"`
	FullName       string    `json:"full_name"`
	Role           string    `json:"role"` // superadmin, admin, reseller, operator
	ParentID       *string   `json:"parent_id,omitempty"`
	DepositBalance float64   `json:"deposit_balance"`
	DepositLimit   float64   `json:"deposit_limit"`
	Permissions    []string  `json:"permissions"`
	IsActive       bool      `json:"is_active"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// VSADictionaryEntry defines a custom or built-in RADIUS Vendor-Specific Attribute.
type VSADictionaryEntry struct {
	ID          string    `json:"id"`
	VendorName  string    `json:"vendor_name"`
	VendorID    uint32    `json:"vendor_id"`
	AttrName    string    `json:"attr_name"`
	AttrID      uint8     `json:"attr_id"`
	DataType    string    `json:"data_type"` // string, integer, ipaddr, octets, integer64
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
}

// RASDevice represents any NAS/RAS (MikroTik, Cisco, Juniper, Huawei, OpenVPN, Ocserv, WireGuard, Generic).
type RASDevice struct {
	ID               string            `json:"id"`
	Name             string            `json:"name"`
	IPAddress        string            `json:"ip_address"`
	NASIdentifier    string            `json:"nas_identifier"`
	Vendor           string            `json:"vendor"` // mikrotik, cisco, juniper, huawei, accel_ppp, coovachilli, openvpn, ocserv, wireguard, generic
	RadiusSecret     string            `json:"radius_secret"`
	CoAPort          int               `json:"coa_port"`
	CoAEnabled       bool              `json:"coa_enabled"`
	APIHost          string            `json:"api_host"`
	APIPort          int               `json:"api_port"`
	APIUseTLS        bool              `json:"api_use_tls"`
	APIUsername      string            `json:"api_username"`
	APIPassword      string            `json:"api_password,omitempty"`
	SNMPCommunity    string            `json:"snmp_community,omitempty"`
	CustomAttributes map[string]string `json:"custom_attributes"`
	Description      string            `json:"description"`
	IsActive         bool              `json:"is_active"`
	LastSeenAt       *time.Time        `json:"last_seen_at,omitempty"`
	CreatedAt        time.Time         `json:"created_at"`
	UpdatedAt        time.Time         `json:"updated_at"`
}

// IPPool defines an IP address pool (managed locally or referenced via Framed-Pool on RAS).
type IPPool struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	StartIP      string    `json:"start_ip"`
	EndIP        string    `json:"end_ip"`
	Gateway      string    `json:"gateway,omitempty"`
	DNSPrimary   string    `json:"dns_primary,omitempty"`
	DNSSecondary string    `json:"dns_secondary,omitempty"`
	RASPoolName  string    `json:"ras_pool_name"`
	Description  string    `json:"description"`
	CreatedAt    time.Time `json:"created_at"`
}

// ReplyAttribute is an extra RADIUS attribute sent in Access-Accept.
type ReplyAttribute struct {
	Vendor string `json:"vendor,omitempty"` // empty for standard RFC attribute
	Name   string `json:"name"`
	Value  string `json:"value"`
}

// ChargeRules captures advanced IBSng billing rules (night-free, FUP, multipliers, allowed hours).
type ChargeRules struct {
	DownloadMultiplier float64 `json:"download_multiplier,omitempty"` // default 1.0
	UploadMultiplier   float64 `json:"upload_multiplier,omitempty"`   // default 1.0
	NightFreeEnabled   bool    `json:"night_free_enabled,omitempty"`
	NightStartHour     int     `json:"night_start_hour,omitempty"`    // e.g. 2 (02:00)
	NightEndHour       int     `json:"night_end_hour,omitempty"`      // e.g. 7 (07:00)
	NightMultiplier    float64 `json:"night_multiplier,omitempty"`    // e.g. 0.0 (free) or 0.5 (half)
	FUPEnabled         bool    `json:"fup_enabled,omitempty"`
	FUPThresholdBytes  int64   `json:"fup_threshold_bytes,omitempty"`
	FUPDownloadKbps    int     `json:"fup_download_kbps,omitempty"`
	FUPUploadKbps      int     `json:"fup_upload_kbps,omitempty"`
	AllowedStartHour   *int    `json:"allowed_start_hour,omitempty"`
	AllowedEndHour     *int    `json:"allowed_end_hour,omitempty"`
}

// ChargePlan represents an IBSng Charge / Tariff Plan.
type ChargePlan struct {
	ID                 string           `json:"id"`
	Name               string           `json:"name"`
	PlanType           string           `json:"plan_type"` // volume, time, unlimited, hybrid, credit
	Price              float64          `json:"price"`
	TrafficLimitBytes  int64            `json:"traffic_limit_bytes"`
	TimeLimitSeconds   int64            `json:"time_limit_seconds"`
	ValidityDays       int              `json:"validity_days"`
	ExpireMode         string           `json:"expire_mode"` // first_login, fixed_date, never
	DownloadKbps       int              `json:"download_kbps"`
	UploadKbps         int              `json:"upload_kbps"`
	BurstDownloadKbps  int              `json:"burst_download_kbps"`
	BurstUploadKbps    int              `json:"burst_upload_kbps"`
	BurstThresholdKbps int              `json:"burst_threshold_kbps"`
	BurstTimeSec       int              `json:"burst_time_sec"`
	SimultaneousUse    int              `json:"simultaneous_use"`
	InterimIntervalSec int              `json:"interim_interval_sec"`
	Rules              ChargeRules      `json:"rules"`
	ReplyAttributes    []ReplyAttribute `json:"reply_attributes"`
	Description        string           `json:"description"`
	IsActive           bool             `json:"is_active"`
	CreatedAt          time.Time        `json:"created_at"`
	UpdatedAt          time.Time        `json:"updated_at"`
}

// UserGroup implements IBSng group-level defaults inherited by users.
type UserGroup struct {
	ID               string            `json:"id"`
	Name             string            `json:"name"`
	ChargePlanID     *string           `json:"charge_plan_id,omitempty"`
	IPPoolID         *string           `json:"ip_pool_id,omitempty"`
	OwnerAdminID     *string           `json:"owner_admin_id,omitempty"`
	SimultaneousUse  *int              `json:"simultaneous_use,omitempty"`
	AllowedRASIDs    []string          `json:"allowed_ras_ids"`
	AllowedProtocols []string          `json:"allowed_protocols"`
	Attributes       map[string]string `json:"attributes"`
	Description      string            `json:"description"`
	CreatedAt        time.Time         `json:"created_at"`
	UpdatedAt        time.Time         `json:"updated_at"`
}

// User represents a subscriber account (VPN/PPP/Hotspot/etc.).
type User struct {
	ID                string            `json:"id"`
	Username          string            `json:"username"`
	PasswordPlain     string            `json:"password_plain,omitempty"`
	FullName          string            `json:"full_name"`
	Email             string            `json:"email"`
	Phone             string            `json:"phone"`
	GroupID           *string           `json:"group_id,omitempty"`
	ChargePlanID      *string           `json:"charge_plan_id,omitempty"`
	OwnerAdminID      *string           `json:"owner_admin_id,omitempty"`
	Status            string            `json:"status"` // active, disabled, expired, locked
	CreditBalance     float64           `json:"credit_balance"`
	TrafficLimitBytes int64             `json:"traffic_limit_bytes"`
	TrafficUsedBytes  int64             `json:"traffic_used_bytes"`
	TimeLimitSeconds  int64             `json:"time_limit_seconds"`
	TimeUsedSeconds   int64             `json:"time_used_seconds"`
	FirstLoginAt      *time.Time        `json:"first_login_at,omitempty"`
	ExpiresAt         *time.Time        `json:"expires_at,omitempty"`
	SimultaneousUse   *int              `json:"simultaneous_use,omitempty"`
	DownloadKbps      *int              `json:"download_kbps,omitempty"`
	UploadKbps        *int              `json:"upload_kbps,omitempty"`
	StaticIP          string            `json:"static_ip,omitempty"`
	IPPoolID          *string           `json:"ip_pool_id,omitempty"`
	MACBinding        string            `json:"mac_binding,omitempty"`
	AllowedRASIDs     []string          `json:"allowed_ras_ids,omitempty"`
	AllowedProtocols  []string          `json:"allowed_protocols,omitempty"`
	CustomAttributes  map[string]string `json:"custom_attributes"`
	Comment           string            `json:"comment"`
	CreatedAt         time.Time         `json:"created_at"`
	UpdatedAt         time.Time         `json:"updated_at"`
}

// ActiveSession tracks a currently connected user session.
type ActiveSession struct {
	ID               string    `json:"id"`
	AcctSessionID    string    `json:"acct_session_id"`
	AcctUniqueID     string    `json:"acct_unique_id"`
	UserID           string    `json:"user_id"`
	Username         string    `json:"username"`
	RASID            string    `json:"ras_id"`
	RASName          string    `json:"ras_name"`
	NASIPAddress     string    `json:"nas_ip_address"`
	NASPortID        string    `json:"nas_port_id"`
	FramedIPAddress  string    `json:"framed_ip_address"`
	CallingStationID string    `json:"calling_station_id"`
	CalledStationID  string    `json:"called_station_id"`
	Protocol         string    `json:"protocol"`
	StartedAt        time.Time `json:"started_at"`
	LastUpdateAt     time.Time `json:"last_update_at"`
	SessionTimeSec   int64     `json:"session_time_sec"`
	InputOctets      int64     `json:"input_octets"`  // Upload from user
	OutputOctets     int64     `json:"output_octets"` // Download to user
	CurrentRateLimit string    `json:"current_rate_limit"`
	FUPApplied       bool      `json:"fup_applied"`
}

// ConnectionLog records a completed CDR session.
type ConnectionLog struct {
	ID               string    `json:"id"`
	AcctSessionID    string    `json:"acct_session_id"`
	AcctUniqueID     string    `json:"acct_unique_id"`
	UserID           string    `json:"user_id"`
	Username         string    `json:"username"`
	RASID            string    `json:"ras_id"`
	RASName          string    `json:"ras_name"`
	NASIPAddress     string    `json:"nas_ip_address"`
	FramedIPAddress  string    `json:"framed_ip_address"`
	CallingStationID string    `json:"calling_station_id"`
	Protocol         string    `json:"protocol"`
	StartedAt        time.Time `json:"started_at"`
	StoppedAt        time.Time `json:"stopped_at"`
	SessionTimeSec   int64     `json:"session_time_sec"`
	InputOctets      int64     `json:"input_octets"`
	OutputOctets     int64     `json:"output_octets"`
	TerminateCause   string    `json:"terminate_cause"`
	CreditUsed       float64   `json:"credit_used"`
}

// AuthLog records every RADIUS Access-Accept and Access-Reject with exact diagnostic reason.
type AuthLog struct {
	ID               string    `json:"id"`
	Username         string    `json:"username"`
	RASID            string    `json:"ras_id"`
	RASName          string    `json:"ras_name"`
	NASIPAddress     string    `json:"nas_ip_address"`
	CallingStationID string    `json:"calling_station_id"`
	AuthMethod       string    `json:"auth_method"` // PAP, CHAP, MS-CHAPv1, MS-CHAPv2
	Result           string    `json:"result"`      // ACCEPT, REJECT
	RejectReason     string    `json:"reject_reason"`
	CreatedAt        time.Time `json:"created_at"`
}

// CreditLog tracks recharges, resets, and manual quota/credit adjustments.
type CreditLog struct {
	ID            string    `json:"id"`
	UserID        string    `json:"user_id"`
	Username      string    `json:"username"`
	AdminID       string    `json:"admin_id"`
	AdminUsername string    `json:"admin_username"`
	Action        string    `json:"action"`
	DeltaCredit   float64   `json:"delta_credit"`
	DeltaBytes    int64     `json:"delta_bytes"`
	DeltaSeconds  int64     `json:"delta_seconds"`
	Comment       string    `json:"comment"`
	CreatedAt     time.Time `json:"created_at"`
}

// DashboardStats summarizes real-time system health for the admin dashboard.
type DashboardStats struct {
	TotalUsers        int64 `json:"total_users"`
	ActiveUsers       int64 `json:"active_users"`
	ExpiredUsers      int64 `json:"expired_users"`
	OnlineSessions    int64 `json:"online_sessions"`
	TotalRAS          int64 `json:"total_ras"`
	ActiveRAS         int64 `json:"active_ras"`
	TotalGroups       int64 `json:"total_groups"`
	TotalPlans        int64 `json:"total_plans"`
	RecentAuthAccepts int64 `json:"recent_auth_accepts"`
	RecentAuthRejects int64 `json:"recent_auth_rejects"`
	LiveUploadBytes   int64 `json:"live_upload_bytes"`
	LiveDownloadBytes int64 `json:"live_download_bytes"`
}
