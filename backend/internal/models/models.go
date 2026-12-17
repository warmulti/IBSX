package models

import (
	"time"
)

// Admin represents a system administrator, operator, or reseller (IBSng multi-admin RBAC).
type Admin struct {
	ID              string    `json:"id"`
	LegacyIBSngID   *int      `json:"legacy_ibsng_id,omitempty"`
	Username        string    `json:"username"`
	PasswordHash    string    `json:"-"`
	PasswordPlain   string    `json:"password,omitempty"` // Only accepted on create/update requests
	FullName        string    `json:"full_name"`
	Role            string    `json:"role"` // superadmin, admin, reseller, operator
	ParentID        *string   `json:"parent_id,omitempty"`
	DepositBalance  float64   `json:"deposit_balance"`
	DepositLimit    float64   `json:"deposit_limit"` // Allowed negative credit threshold (e.g. 500000)
	DiscountPercent float64   `json:"discount_percent"`
	MaxUsers        int       `json:"max_users"` // 0 = unlimited
	AllowedGroupIDs []string  `json:"allowed_group_ids"`
	TelegramChatID  *int64    `json:"telegram_chat_id,omitempty"`
	Permissions     []string  `json:"permissions"`
	Comment         string    `json:"comment"`
	IsActive        bool      `json:"is_active"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// XUIPanel represents a connected Sanaei 3X-UI server.
type XUIPanel struct {
	ID              string     `json:"id"`
	Name            string     `json:"name"`
	BaseURL         string     `json:"base_url"`
	Username        string     `json:"username"`
	Password        string     `json:"password,omitempty"`
	APIKey          string     `json:"api_key,omitempty"`
	PublicHost      string     `json:"public_host"`
	SubBaseURL      string     `json:"sub_base_url"`
	InsecureTLS     bool       `json:"insecure_tls"`
	IsActive        bool       `json:"is_active"`
	SyncIntervalSec int        `json:"sync_interval_sec"`
	LastSyncAt      *time.Time `json:"last_sync_at,omitempty"`
	LastStatus      string     `json:"last_status"`
	Description     string     `json:"description"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// BotSettings stores persistent configuration for the built-in Telegram Bot.
type BotSettings struct {
	Enabled         bool      `json:"enabled"`
	BotToken        string    `json:"bot_token"`
	APIBaseURL      string    `json:"api_base_url"`
	ProxyURL        string    `json:"proxy_url"`
	AdminChatIDs    []int64   `json:"admin_chat_ids"`
	WelcomeMessage  string    `json:"welcome_message"`
	SupportContact  string    `json:"support_contact"`
	PaymentCardInfo string    `json:"payment_card_info"`
	UsernamePrefix  string    `json:"username_prefix"`
	UsernameMode    string    `json:"username_mode"`
	UsernameLength  int       `json:"username_length"`
	PasswordMode    string    `json:"password_mode"`
	PasswordLength  int       `json:"password_length"`
	BotUsername     string    `json:"bot_username"`
	LastStatus      string    `json:"last_status"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// SibVPNSettings stores web-managed configuration for the SibVPN mobile app, registration,
// optional trial (disabled by default), Card-to-Card/Telegram support, and automatic Crypto gateways.
type SibVPNSettings struct {
	Enabled                bool      `json:"enabled"`
	PublicAPIURL           string    `json:"public_api_url"`
	AllowRegistration      bool      `json:"allow_registration"`
	TrialEnabled           bool      `json:"trial_enabled"`
	TrialGroupID           string    `json:"trial_group_id"`
	CardNumber             string    `json:"card_number"`
	CardHolder             string    `json:"card_holder"`
	SupportTelegram        string    `json:"support_telegram"`
	USDRateToman           float64   `json:"usd_rate_toman"`
	NowPaymentsEnabled     bool      `json:"nowpayments_enabled"`
	NowPaymentsAPIKey      string    `json:"nowpayments_api_key,omitempty"`
	NowPaymentsIPNSecret   string    `json:"nowpayments_ipn_secret,omitempty"`
	NowPaymentsSandbox     bool      `json:"nowpayments_sandbox"`
	NowPaymentsBaseURL     string    `json:"nowpayments_base_url"`
	CryptoProxyURL         string    `json:"crypto_proxy_url"`
	CoinPaymentsEnabled    bool      `json:"coinpayments_enabled"`
	CoinPaymentsPublicKey  string    `json:"coinpayments_public_key,omitempty"`
	CoinPaymentsPrivateKey string    `json:"coinpayments_private_key,omitempty"`
	CoinPaymentsMerchantID string    `json:"coinpayments_merchant_id"`
	CoinPaymentsIPNSecret  string    `json:"coinpayments_ipn_secret,omitempty"`
	CoinPaymentsCurrency   string    `json:"coinpayments_currency"`
	UpdatedAt              time.Time `json:"updated_at"`
}

// SibVPNOrder tracks an automated NOWPayments / CoinPayments subscription order.
type SibVPNOrder struct {
	ID          string     `json:"id"`
	UserID      string     `json:"user_id"`
	Username    string     `json:"username"`
	GroupID     string     `json:"group_id"`
	GroupName   string     `json:"group_name"`
	AmountToman float64    `json:"amount_toman"`
	AmountUSD   float64    `json:"amount_usd"`
	Provider    string     `json:"provider"` // nowpayments | coinpayments
	ExternalID  string     `json:"external_id"`
	PayURL      string     `json:"pay_url"`
	Status      string     `json:"status"` // pending | paid | failed | expired
	CreatedAt   time.Time  `json:"created_at"`
	PaidAt      *time.Time `json:"paid_at,omitempty"`
}

// SibVPNOvpnProfile stores an admin-uploaded OpenVPN (.ovpn) server template (TCP/UDP + CA cert)
// automatically distributed to active SibVPN subscribers with their personal RADIUS credentials.
type SibVPNOvpnProfile struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Location   string    `json:"location"`
	Host       string    `json:"host"`
	Port       int       `json:"port"`
	Transport  string    `json:"transport"` // tcp | udp
	ConfigText string    `json:"config_text"`
	IsActive   bool      `json:"is_active"`
	CreatedAt  time.Time `json:"created_at"`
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
	LegacyIBSngID    *int              `json:"legacy_ibsng_id,omitempty"`
	Name             string            `json:"name"`
	IPAddress        string            `json:"ip_address"`
	NASIdentifier    string            `json:"nas_identifier"`
	Vendor           string            `json:"vendor"`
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
	ID            string    `json:"id"`
	LegacyIBSngID *int      `json:"legacy_ibsng_id,omitempty"`
	Name          string    `json:"name"`
	StartIP       string    `json:"start_ip"`
	EndIP         string    `json:"end_ip"`
	Gateway       string    `json:"gateway,omitempty"`
	DNSPrimary    string    `json:"dns_primary,omitempty"`
	DNSSecondary  string    `json:"dns_secondary,omitempty"`
	RASPoolName   string    `json:"ras_pool_name"`
	Description   string    `json:"description"`
	CreatedAt     time.Time `json:"created_at"`
}

// ReplyAttribute is an extra RADIUS attribute sent in Access-Accept.
type ReplyAttribute struct {
	Vendor string `json:"vendor,omitempty"`
	Name   string `json:"name"`
	Value  string `json:"value"`
}

// ChargeRules captures advanced IBSng billing rules (night-free, FUP, multipliers, allowed hours).
type ChargeRules struct {
	DownloadMultiplier float64 `json:"download_multiplier,omitempty"`
	UploadMultiplier   float64 `json:"upload_multiplier,omitempty"`
	NightFreeEnabled   bool    `json:"night_free_enabled,omitempty"`
	NightStartHour     int     `json:"night_start_hour,omitempty"`
	NightEndHour       int     `json:"night_end_hour,omitempty"`
	NightMultiplier    float64 `json:"night_multiplier,omitempty"`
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
	LegacyIBSngID      *int             `json:"legacy_ibsng_id,omitempty"`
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

// UserGroup implements complete IBSng Group attributes:
// 1/3/6/12 month (or custom) duration + unlimited / monthly / total traffic + speed + IP pool + RAS rules.
type UserGroup struct {
	ID                  string            `json:"id"`
	LegacyIBSngID       *int              `json:"legacy_ibsng_id,omitempty"`
	Name                string            `json:"name"`
	ChargePlanID        *string           `json:"charge_plan_id,omitempty"`
	IPPoolID            *string           `json:"ip_pool_id,omitempty"`
	OwnerAdminID        *string           `json:"owner_admin_id,omitempty"`
	DurationValue       int               `json:"duration_value"`        // e.g. 1, 3, 6, 12
	DurationUnit        string            `json:"duration_unit"`         // hours, days, months, years, unlimited
	ExpireMode          string            `json:"expire_mode"`           // first_login, fixed_date, never
	TrafficMode         string            `json:"traffic_mode"`          // unlimited, total, monthly, monthly_and_total
	MonthlyTrafficBytes int64             `json:"monthly_traffic_bytes"` // resets every 30 days
	TotalTrafficBytes   int64             `json:"total_traffic_bytes"`   // total account byte limit
	TimeLimitSeconds    int64             `json:"time_limit_seconds"`
	DownloadKbps        int               `json:"download_kbps"`
	UploadKbps          int               `json:"upload_kbps"`
	BurstDownloadKbps   int               `json:"burst_download_kbps"`
	BurstUploadKbps     int               `json:"burst_upload_kbps"`
	SimultaneousUse     *int              `json:"simultaneous_use,omitempty"`
	Price               float64           `json:"price"`
	InterimIntervalSec  int               `json:"interim_interval_sec"`
	Rules               ChargeRules       `json:"rules"`
	AllowedRASIDs       []string          `json:"allowed_ras_ids"`
	AllowedProtocols    []string          `json:"allowed_protocols"`
	XUIPanelID          *string           `json:"xui_panel_id,omitempty"`
	XUIInboundID        int               `json:"xui_inbound_id"`
	Attributes          map[string]string `json:"attributes"`
	Description         string            `json:"description"`
	CreatedAt           time.Time         `json:"created_at"`
	UpdatedAt           time.Time         `json:"updated_at"`
}

// AddDuration adds a relative duration (1/3/6/12 months, days, hours, years) to a base timestamp.
func AddDuration(base time.Time, value int, unit string) *time.Time {
	if value <= 0 || unit == "" || unit == "unlimited" || unit == "never" {
		return nil
	}
	var exp time.Time
	switch unit {
	case "hours", "hour", "Hours":
		exp = base.Add(time.Duration(value) * time.Hour)
	case "days", "day", "Days":
		exp = base.AddDate(0, 0, value)
	case "months", "month", "Months":
		exp = base.AddDate(0, value, 0)
	case "years", "year", "Years":
		exp = base.AddDate(value, 0, 0)
	default:
		exp = base.AddDate(0, value, 0)
	}
	return &exp
}

// User represents a subscriber account with full IBSng fields (Monthly + Total + Unlimited traffic, Group inheritance).
type User struct {
	ID                       string            `json:"id"`
	LegacyIBSngID            *int              `json:"legacy_ibsng_id,omitempty"`
	Username                 string            `json:"username"`
	PasswordPlain            string            `json:"password_plain,omitempty"`
	FullName                 string            `json:"full_name"`
	Email                    string            `json:"email"`
	Phone                    string            `json:"phone"`
	GroupID                  *string           `json:"group_id,omitempty"`
	ChargePlanID             *string           `json:"charge_plan_id,omitempty"`
	OwnerAdminID             *string           `json:"owner_admin_id,omitempty"`
	Status                   string            `json:"status"` // active, disabled, expired, locked
	LockReason               string            `json:"lock_reason,omitempty"`
	CreditBalance            float64           `json:"credit_balance"`
	TrafficMode              string            `json:"traffic_mode"` // inherit, unlimited, total, monthly, monthly_and_total
	TrafficLimitBytes        int64             `json:"traffic_limit_bytes"`
	TrafficUsedBytes         int64             `json:"traffic_used_bytes"`
	MonthlyTrafficLimitBytes int64             `json:"monthly_traffic_limit_bytes"`
	MonthlyTrafficUsedBytes  int64             `json:"monthly_traffic_used_bytes"`
	MonthlyResetAt           *time.Time        `json:"monthly_reset_at,omitempty"`
	TimeLimitSeconds         int64             `json:"time_limit_seconds"`
	TimeUsedSeconds          int64             `json:"time_used_seconds"`
	RelExpValue              *int              `json:"rel_exp_value,omitempty"`
	RelExpUnit               string            `json:"rel_exp_unit,omitempty"`
	FirstLoginAt             *time.Time        `json:"first_login_at,omitempty"`
	ExpiresAt                *time.Time        `json:"expires_at,omitempty"`
	SimultaneousUse          *int              `json:"simultaneous_use,omitempty"`
	DownloadKbps             *int              `json:"download_kbps,omitempty"`
	UploadKbps               *int              `json:"upload_kbps,omitempty"`
	StaticIP                 string            `json:"static_ip,omitempty"`
	IPPoolID                 *string           `json:"ip_pool_id,omitempty"`
	MACBinding               string            `json:"mac_binding,omitempty"`
	AllowedRASIDs            []string          `json:"allowed_ras_ids,omitempty"`
	AllowedProtocols         []string          `json:"allowed_protocols,omitempty"`
	XUIPanelID               *string           `json:"xui_panel_id,omitempty"`
	XUIInboundID             int               `json:"xui_inbound_id"`
	XUIClientUUID            string            `json:"xui_client_uuid,omitempty"`
	XUISubID                 string            `json:"xui_sub_id,omitempty"`
	XUIEmail                 string            `json:"xui_email,omitempty"`
	XUIShareLink             string            `json:"xui_share_link,omitempty"`
	XUISubURL                string            `json:"xui_sub_url,omitempty"`
	XUILastSyncedBytes       int64             `json:"xui_last_synced_bytes"`
	TelegramChatID           *int64            `json:"telegram_chat_id,omitempty"`
	CustomAttributes         map[string]string `json:"custom_attributes"`
	Comment                  string            `json:"comment"`
	CreatedAt                time.Time         `json:"created_at"`
	UpdatedAt                time.Time         `json:"updated_at"`
}

// AddUserSave records an IBSng batch user creation event ("Add User Saves").
type AddUserSave struct {
	ID            string              `json:"id"`
	LegacyIBSngID *int                `json:"legacy_ibsng_id,omitempty"`
	AdminID       string              `json:"admin_id"`
	AdminUsername string              `json:"admin_username"`
	GroupID       *string             `json:"group_id,omitempty"`
	GroupName     string              `json:"group_name"`
	UserCount     int                 `json:"user_count"`
	Comment       string              `json:"comment"`
	CreatedAt     time.Time           `json:"created_at"`
	Details       []AddUserSaveDetail `json:"details,omitempty"`
}

// AddUserSaveDetail stores each generated username/password pair in a batch save.
type AddUserSaveDetail struct {
	ID            string `json:"id"`
	SaveID        string `json:"save_id"`
	UserID        string `json:"user_id"`
	Username      string `json:"username"`
	PasswordPlain string `json:"password_plain"`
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
	InputOctets      int64     `json:"input_octets"`
	OutputOctets     int64     `json:"output_octets"`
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
	AuthMethod       string    `json:"auth_method"`
	Result           string    `json:"result"`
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

// DepositLog tracks admin/reseller wallet deposit changes.
type DepositLog struct {
	ID            string    `json:"id"`
	AdminID       string    `json:"admin_id"`
	AdminUsername string    `json:"admin_username"`
	ActorUsername string    `json:"actor_username"`
	Action        string    `json:"action"`
	DeltaDeposit  float64   `json:"delta_deposit"`
	BalanceAfter  float64   `json:"balance_after"`
	Comment       string    `json:"comment"`
	CreatedAt     time.Time `json:"created_at"`
}

// AuditLog tracks administrative operations (IBSng User Audit Logs).
type AuditLog struct {
	ID            string            `json:"id"`
	AdminID       string            `json:"admin_id"`
	AdminUsername string            `json:"admin_username"`
	Action        string            `json:"action"`
	EntityType    string            `json:"entity_type"`
	EntityID      string            `json:"entity_id"`
	Details       map[string]string `json:"details"`
	IPAddress     string            `json:"ip_address"`
	CreatedAt     time.Time         `json:"created_at"`
}

// UsageSummary aggregates usage per user for IBSng "Connection Usages" report.
type UsageSummary struct {
	Username       string `json:"username"`
	SessionsCount  int64  `json:"sessions_count"`
	TotalTimeSec   int64  `json:"total_time_sec"`
	TotalInput     int64  `json:"total_input_bytes"`
	TotalOutput    int64  `json:"total_output_bytes"`
	TotalBytes     int64  `json:"total_bytes"`
}

// DashboardStats summarizes real-time system health for the admin dashboard & graphs.
type DashboardStats struct {
	TotalUsers        int64            `json:"total_users"`
	ActiveUsers       int64            `json:"active_users"`
	ExpiredUsers      int64            `json:"expired_users"`
	LockedUsers       int64            `json:"locked_users"`
	OnlineSessions    int64            `json:"online_sessions"`
	TotalRAS          int64            `json:"total_ras"`
	ActiveRAS         int64            `json:"active_ras"`
	TotalGroups       int64            `json:"total_groups"`
	TotalPlans        int64            `json:"total_plans"`
	TotalAdmins       int64            `json:"total_admins"`
	RecentAuthAccepts int64            `json:"recent_auth_accepts"`
	RecentAuthRejects int64            `json:"recent_auth_rejects"`
	LiveUploadBytes   int64            `json:"live_upload_bytes"`
	LiveDownloadBytes int64            `json:"live_download_bytes"`
	UsersByGroup      map[string]int64 `json:"users_by_group"`
	OnlineByRAS       map[string]int64 `json:"online_by_ras"`
	OnlineByProtocol  map[string]int64 `json:"online_by_protocol"`
}
