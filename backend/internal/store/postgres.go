package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ibs-next/backend/internal/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"
)

// PostgresStore implements Repository backed by PostgreSQL 16 + optional Redis hot-session cache.
type PostgresStore struct {
	pool  *pgxpool.Pool
	redis *redis.Client
}

func NewPostgresStore(ctx context.Context, databaseURL, redisAddr, redisPassword, defaultAdminUser, defaultAdminPass string) (*PostgresStore, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("pgxpool.New: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("postgres ping: %w", err)
	}

	var rdb *redis.Client
	if strings.TrimSpace(redisAddr) != "" {
		rdb = redis.NewClient(&redis.Options{
			Addr:     redisAddr,
			Password: redisPassword,
		})
		if err := rdb.Ping(ctx).Err(); err != nil {
			log.Printf("[STORE] warning: redis ping failed (%v), continuing with Postgres only", err)
			_ = rdb.Close()
			rdb = nil
		}
	}

	ps := &PostgresStore{pool: pool, redis: rdb}
	ps.runMigrations(ctx)
	if err := ps.ensureDefaultAdmin(ctx, defaultAdminUser, defaultAdminPass); err != nil {
		log.Printf("[STORE] warning: ensureDefaultAdmin: %v", err)
	}
	return ps, nil
}

// runMigrations idempotently applies SQL files in ./migrations so upgrades apply cleanly to existing DBs.
func (s *PostgresStore) runMigrations(ctx context.Context) {
	dirs := []string{"migrations", "/app/migrations", "../migrations"}
	var found string
	for _, d := range dirs {
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			found = d
			break
		}
	}
	if found == "" {
		return
	}
	entries, err := os.ReadDir(found)
	if err != nil {
		return
	}
	var sqlFiles []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			sqlFiles = append(sqlFiles, filepath.Join(found, e.Name()))
		}
	}
	sort.Strings(sqlFiles)
	for _, f := range sqlFiles {
		raw, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		if _, err := s.pool.Exec(ctx, string(raw)); err != nil {
			log.Printf("[MIGRATION] warning applying %s: %v", filepath.Base(f), err)
		} else {
			log.Printf("[MIGRATION] applied %s", filepath.Base(f))
		}
	}
}

func (s *PostgresStore) Close() {
	if s.pool != nil {
		s.pool.Close()
	}
	if s.redis != nil {
		_ = s.redis.Close()
	}
}

func (s *PostgresStore) ensureDefaultAdmin(ctx context.Context, user, pass string) error {
	if user == "" {
		user = "admin"
	}
	if pass == "" {
		pass = "admin123"
	}
	var count int
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM admins`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.CreateAdmin(ctx, &models.Admin{
		Username:     user,
		PasswordHash: string(hash),
		FullName:     "System Super Administrator",
		Role:         "superadmin",
		Permissions:  []string{"*"},
		IsActive:     true,
	})
}

// --- Admins ---
func (s *PostgresStore) GetAdmin(ctx context.Context, id string) (*models.Admin, error) {
	var a models.Admin
	var permsRaw, grpRaw []byte
	err := s.pool.QueryRow(ctx, `
		SELECT id, legacy_ibsng_id, username, password_hash, full_name, role, parent_id,
		       deposit_balance, deposit_limit, discount_percent, max_users, allowed_group_ids, telegram_chat_id,
		       permissions, comment, is_active, created_at, updated_at
		FROM admins WHERE id = $1`, id).
		Scan(&a.ID, &a.LegacyIBSngID, &a.Username, &a.PasswordHash, &a.FullName, &a.Role, &a.ParentID,
			&a.DepositBalance, &a.DepositLimit, &a.DiscountPercent, &a.MaxUsers, &grpRaw, &a.TelegramChatID,
			&permsRaw, &a.Comment, &a.IsActive, &a.CreatedAt, &a.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(permsRaw, &a.Permissions)
	_ = json.Unmarshal(grpRaw, &a.AllowedGroupIDs)
	return &a, nil
}

func (s *PostgresStore) GetAdminByUsername(ctx context.Context, username string) (*models.Admin, error) {
	var a models.Admin
	var permsRaw, grpRaw []byte
	err := s.pool.QueryRow(ctx, `
		SELECT id, legacy_ibsng_id, username, password_hash, full_name, role, parent_id,
		       deposit_balance, deposit_limit, discount_percent, max_users, allowed_group_ids, telegram_chat_id,
		       permissions, comment, is_active, created_at, updated_at
		FROM admins WHERE LOWER(username) = LOWER($1)`, username).
		Scan(&a.ID, &a.LegacyIBSngID, &a.Username, &a.PasswordHash, &a.FullName, &a.Role, &a.ParentID,
			&a.DepositBalance, &a.DepositLimit, &a.DiscountPercent, &a.MaxUsers, &grpRaw, &a.TelegramChatID,
			&permsRaw, &a.Comment, &a.IsActive, &a.CreatedAt, &a.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(permsRaw, &a.Permissions)
	_ = json.Unmarshal(grpRaw, &a.AllowedGroupIDs)
	return &a, nil
}

func (s *PostgresStore) GetAdminByTelegramID(ctx context.Context, chatID int64) (*models.Admin, error) {
	var a models.Admin
	var permsRaw, grpRaw []byte
	err := s.pool.QueryRow(ctx, `
		SELECT id, legacy_ibsng_id, username, password_hash, full_name, role, parent_id,
		       deposit_balance, deposit_limit, discount_percent, max_users, allowed_group_ids, telegram_chat_id,
		       permissions, comment, is_active, created_at, updated_at
		FROM admins WHERE telegram_chat_id = $1`, chatID).
		Scan(&a.ID, &a.LegacyIBSngID, &a.Username, &a.PasswordHash, &a.FullName, &a.Role, &a.ParentID,
			&a.DepositBalance, &a.DepositLimit, &a.DiscountPercent, &a.MaxUsers, &grpRaw, &a.TelegramChatID,
			&permsRaw, &a.Comment, &a.IsActive, &a.CreatedAt, &a.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(permsRaw, &a.Permissions)
	_ = json.Unmarshal(grpRaw, &a.AllowedGroupIDs)
	return &a, nil
}

func (s *PostgresStore) ListAdmins(ctx context.Context) ([]*models.Admin, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, legacy_ibsng_id, username, full_name, role, parent_id,
		       deposit_balance, deposit_limit, discount_percent, max_users, allowed_group_ids, telegram_chat_id,
		       permissions, comment, is_active, created_at, updated_at
		FROM admins ORDER BY username ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.Admin
	for rows.Next() {
		var a models.Admin
		var permsRaw, grpRaw []byte
		if err := rows.Scan(&a.ID, &a.LegacyIBSngID, &a.Username, &a.FullName, &a.Role, &a.ParentID,
			&a.DepositBalance, &a.DepositLimit, &a.DiscountPercent, &a.MaxUsers, &grpRaw, &a.TelegramChatID,
			&permsRaw, &a.Comment, &a.IsActive, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(permsRaw, &a.Permissions)
		_ = json.Unmarshal(grpRaw, &a.AllowedGroupIDs)
		out = append(out, &a)
	}
	return out, nil
}

func (s *PostgresStore) CreateAdmin(ctx context.Context, a *models.Admin) error {
	if a.ID == "" {
		a.ID = uuid.NewString()
	}
	permsRaw, _ := json.Marshal(a.Permissions)
	grpRaw, _ := json.Marshal(a.AllowedGroupIDs)
	_, err := s.pool.Exec(ctx, `
		INSERT INTO admins (id, legacy_ibsng_id, username, password_hash, full_name, role, parent_id,
		                    deposit_balance, deposit_limit, discount_percent, max_users, allowed_group_ids, telegram_chat_id,
		                    permissions, comment, is_active)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`,
		a.ID, a.LegacyIBSngID, a.Username, a.PasswordHash, a.FullName, a.Role, a.ParentID,
		a.DepositBalance, a.DepositLimit, a.DiscountPercent, a.MaxUsers, grpRaw, a.TelegramChatID,
		permsRaw, a.Comment, a.IsActive)
	return err
}

func (s *PostgresStore) UpdateAdmin(ctx context.Context, a *models.Admin) error {
	permsRaw, _ := json.Marshal(a.Permissions)
	grpRaw, _ := json.Marshal(a.AllowedGroupIDs)
	_, err := s.pool.Exec(ctx, `
		UPDATE admins
		SET password_hash=COALESCE(NULLIF($2,''), password_hash),
		    full_name=$3, role=$4, deposit_balance=$5, deposit_limit=$6,
		    discount_percent=$7, max_users=$8, allowed_group_ids=$9, telegram_chat_id=$10,
		    permissions=$11, comment=$12, is_active=$13, updated_at=NOW()
		WHERE id=$1`,
		a.ID, a.PasswordHash, a.FullName, a.Role, a.DepositBalance, a.DepositLimit,
		a.DiscountPercent, a.MaxUsers, grpRaw, a.TelegramChatID, permsRaw, a.Comment, a.IsActive)
	return err
}

func (s *PostgresStore) DeleteAdmin(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM admins WHERE id=$1`, id)
	return err
}

// --- RAS Devices ---
func (s *PostgresStore) ListRAS(ctx context.Context) ([]*models.RASDevice, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, legacy_ibsng_id, name, host(ip_address), nas_identifier, vendor, radius_secret, coa_port, coa_enabled,
		       api_host, api_port, api_use_tls, api_username, api_password, snmp_community, custom_attributes,
		       description, is_active, last_seen_at, created_at, updated_at
		FROM ras_devices ORDER BY name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.RASDevice
	for rows.Next() {
		r, err := scanRAS(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

func (s *PostgresStore) GetRAS(ctx context.Context, id string) (*models.RASDevice, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, legacy_ibsng_id, name, host(ip_address), nas_identifier, vendor, radius_secret, coa_port, coa_enabled,
		       api_host, api_port, api_use_tls, api_username, api_password, snmp_community, custom_attributes,
		       description, is_active, last_seen_at, created_at, updated_at
		FROM ras_devices WHERE id = $1`, id)
	r, err := scanRAS(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return r, err
}

func (s *PostgresStore) FindRASByIPOrNASID(ctx context.Context, ip, nasID string) (*models.RASDevice, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, legacy_ibsng_id, name, host(ip_address), nas_identifier, vendor, radius_secret, coa_port, coa_enabled,
		       api_host, api_port, api_use_tls, api_username, api_password, snmp_community, custom_attributes,
		       description, is_active, last_seen_at, created_at, updated_at
		FROM ras_devices
		WHERE host(ip_address) = $1 OR ($2 <> '' AND LOWER(nas_identifier) = LOWER($2)) OR host(ip_address) = '0.0.0.0'
		ORDER BY CASE WHEN host(ip_address) = $1 THEN 0 WHEN LOWER(nas_identifier) = LOWER($2) THEN 1 ELSE 2 END
		LIMIT 1`, ip, nasID)
	r, err := scanRAS(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return r, err
}

func (s *PostgresStore) CreateRAS(ctx context.Context, r *models.RASDevice) error {
	if r.ID == "" {
		r.ID = uuid.NewString()
	}
	if r.CoAPort <= 0 {
		r.CoAPort = 3799
	}
	attrsRaw, _ := json.Marshal(r.CustomAttributes)
	_, err := s.pool.Exec(ctx, `
		INSERT INTO ras_devices (id, legacy_ibsng_id, name, ip_address, nas_identifier, vendor, radius_secret, coa_port, coa_enabled,
		                         api_host, api_port, api_use_tls, api_username, api_password, snmp_community,
		                         custom_attributes, description, is_active)
		VALUES ($1,$2,$3,$4::inet,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)`,
		r.ID, r.LegacyIBSngID, r.Name, r.IPAddress, r.NASIdentifier, r.Vendor, r.RadiusSecret, r.CoAPort, r.CoAEnabled,
		r.APIHost, r.APIPort, r.APIUseTLS, r.APIUsername, r.APIPassword, r.SNMPCommunity,
		attrsRaw, r.Description, r.IsActive)
	return err
}

func (s *PostgresStore) UpdateRAS(ctx context.Context, r *models.RASDevice) error {
	attrsRaw, _ := json.Marshal(r.CustomAttributes)
	_, err := s.pool.Exec(ctx, `
		UPDATE ras_devices
		SET name=$2, ip_address=$3::inet, nas_identifier=$4, vendor=$5,
		    radius_secret=COALESCE(NULLIF($6,''), radius_secret),
		    coa_port=$7, coa_enabled=$8, api_host=$9, api_port=$10, api_use_tls=$11,
		    api_username=$12, api_password=COALESCE(NULLIF($13,''), api_password),
		    snmp_community=$14, custom_attributes=$15, description=$16, is_active=$17, updated_at=NOW()
		WHERE id=$1`,
		r.ID, r.Name, r.IPAddress, r.NASIdentifier, r.Vendor, r.RadiusSecret,
		r.CoAPort, r.CoAEnabled, r.APIHost, r.APIPort, r.APIUseTLS,
		r.APIUsername, r.APIPassword, r.SNMPCommunity, attrsRaw, r.Description, r.IsActive)
	return err
}

func (s *PostgresStore) DeleteRAS(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM ras_devices WHERE id=$1`, id)
	return err
}

func (s *PostgresStore) TouchRASLastSeen(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `UPDATE ras_devices SET last_seen_at=NOW() WHERE id=$1`, id)
	return err
}

// --- VSA Dictionaries ---
func (s *PostgresStore) ListVSAs(ctx context.Context) ([]*models.VSADictionaryEntry, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, vendor_name, vendor_id, attr_name, attr_id, data_type, description, created_at FROM v_dictionaries ORDER BY vendor_name, attr_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.VSADictionaryEntry
	for rows.Next() {
		var v models.VSADictionaryEntry
		var vid, aid int
		if err := rows.Scan(&v.ID, &v.VendorName, &vid, &v.AttrName, &aid, &v.DataType, &v.Description, &v.CreatedAt); err != nil {
			return nil, err
		}
		v.VendorID, v.AttrID = uint32(vid), uint8(aid)
		out = append(out, &v)
	}
	return out, nil
}

func (s *PostgresStore) CreateVSA(ctx context.Context, v *models.VSADictionaryEntry) error {
	if v.ID == "" {
		v.ID = uuid.NewString()
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO v_dictionaries (id, vendor_name, vendor_id, attr_name, attr_id, data_type, description)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		v.ID, v.VendorName, int(v.VendorID), v.AttrName, int(v.AttrID), v.DataType, v.Description)
	return err
}

func (s *PostgresStore) DeleteVSA(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM v_dictionaries WHERE id=$1`, id)
	return err
}

// --- Sanaei 3X-UI Panels ---
func (s *PostgresStore) ListXUIPanels(ctx context.Context) ([]*models.XUIPanel, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, base_url, username, password, api_key, public_host, sub_base_url,
		       insecure_tls, is_active, sync_interval_sec, last_sync_at, last_status, description, created_at, updated_at
		FROM xui_panels ORDER BY name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.XUIPanel
	for rows.Next() {
		var p models.XUIPanel
		if err := rows.Scan(&p.ID, &p.Name, &p.BaseURL, &p.Username, &p.Password, &p.APIKey, &p.PublicHost, &p.SubBaseURL,
			&p.InsecureTLS, &p.IsActive, &p.SyncIntervalSec, &p.LastSyncAt, &p.LastStatus, &p.Description, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, &p)
	}
	return out, nil
}

func (s *PostgresStore) GetXUIPanel(ctx context.Context, id string) (*models.XUIPanel, error) {
	var p models.XUIPanel
	err := s.pool.QueryRow(ctx, `
		SELECT id, name, base_url, username, password, api_key, public_host, sub_base_url,
		       insecure_tls, is_active, sync_interval_sec, last_sync_at, last_status, description, created_at, updated_at
		FROM xui_panels WHERE id=$1`, id).
		Scan(&p.ID, &p.Name, &p.BaseURL, &p.Username, &p.Password, &p.APIKey, &p.PublicHost, &p.SubBaseURL,
			&p.InsecureTLS, &p.IsActive, &p.SyncIntervalSec, &p.LastSyncAt, &p.LastStatus, &p.Description, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &p, err
}

func (s *PostgresStore) CreateXUIPanel(ctx context.Context, p *models.XUIPanel) error {
	if p.ID == "" {
		p.ID = uuid.NewString()
	}
	if p.SyncIntervalSec <= 0 {
		p.SyncIntervalSec = 60
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO xui_panels (id, name, base_url, username, password, api_key, public_host, sub_base_url, insecure_tls, is_active, sync_interval_sec, description)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		p.ID, p.Name, p.BaseURL, p.Username, p.Password, p.APIKey, p.PublicHost, p.SubBaseURL, p.InsecureTLS, p.IsActive, p.SyncIntervalSec, p.Description)
	return err
}

func (s *PostgresStore) UpdateXUIPanel(ctx context.Context, p *models.XUIPanel) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE xui_panels
		SET name=$2, base_url=$3, username=$4,
		    password=COALESCE(NULLIF($5,''), password),
		    api_key=COALESCE(NULLIF($6,''), api_key),
		    public_host=$7, sub_base_url=$8, insecure_tls=$9, is_active=$10, sync_interval_sec=$11, description=$12, updated_at=NOW()
		WHERE id=$1`,
		p.ID, p.Name, p.BaseURL, p.Username, p.Password, p.APIKey, p.PublicHost, p.SubBaseURL, p.InsecureTLS, p.IsActive, p.SyncIntervalSec, p.Description)
	return err
}

func (s *PostgresStore) DeleteXUIPanel(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM xui_panels WHERE id=$1`, id)
	return err
}

func (s *PostgresStore) UpdateXUIPanelStatus(ctx context.Context, id string, syncedAt time.Time, status string) error {
	_, err := s.pool.Exec(ctx, `UPDATE xui_panels SET last_sync_at=$2, last_status=$3 WHERE id=$1`, id, syncedAt, status)
	return err
}

// --- Telegram Bot Settings ---
func (s *PostgresStore) GetBotSettings(ctx context.Context) (*models.BotSettings, error) {
	var cfg models.BotSettings
	var idsRaw []byte
	err := s.pool.QueryRow(ctx, `
		SELECT enabled, bot_token, api_base_url, proxy_url, admin_chat_ids, welcome_message,
		       support_contact, payment_card_info, username_prefix, username_mode, username_length,
		       password_mode, password_length, bot_username, last_status, updated_at
		FROM bot_settings WHERE id = 1`).
		Scan(&cfg.Enabled, &cfg.BotToken, &cfg.APIBaseURL, &cfg.ProxyURL, &idsRaw, &cfg.WelcomeMessage,
			&cfg.SupportContact, &cfg.PaymentCardInfo, &cfg.UsernamePrefix, &cfg.UsernameMode, &cfg.UsernameLength,
			&cfg.PasswordMode, &cfg.PasswordLength, &cfg.BotUsername, &cfg.LastStatus, &cfg.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return &models.BotSettings{
			APIBaseURL:     "https://api.telegram.org",
			WelcomeMessage: "به ربات مدیریت و فروش سرویس IBS-Next خوش آمدید.",
			UsernamePrefix: "vpn",
			UsernameMode:   "random_digits",
			UsernameLength: 6,
			PasswordMode:   "random_digits",
			PasswordLength: 6,
			LastStatus:     "stopped",
		}, nil
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(idsRaw, &cfg.AdminChatIDs)
	return &cfg, nil
}

func (s *PostgresStore) SaveBotSettings(ctx context.Context, cfg *models.BotSettings) error {
	idsRaw, _ := json.Marshal(cfg.AdminChatIDs)
	if strings.TrimSpace(cfg.APIBaseURL) == "" {
		cfg.APIBaseURL = "https://api.telegram.org"
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO bot_settings (id, enabled, bot_token, api_base_url, proxy_url, admin_chat_ids, welcome_message,
		                          support_contact, payment_card_info, username_prefix, username_mode, username_length,
		                          password_mode, password_length, bot_username, last_status, updated_at)
		VALUES (1,$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,NOW())
		ON CONFLICT (id) DO UPDATE SET
		    enabled = EXCLUDED.enabled,
		    bot_token = COALESCE(NULLIF(EXCLUDED.bot_token,''), bot_settings.bot_token),
		    api_base_url = EXCLUDED.api_base_url,
		    proxy_url = EXCLUDED.proxy_url,
		    admin_chat_ids = EXCLUDED.admin_chat_ids,
		    welcome_message = EXCLUDED.welcome_message,
		    support_contact = EXCLUDED.support_contact,
		    payment_card_info = EXCLUDED.payment_card_info,
		    username_prefix = EXCLUDED.username_prefix,
		    username_mode = EXCLUDED.username_mode,
		    username_length = EXCLUDED.username_length,
		    password_mode = EXCLUDED.password_mode,
		    password_length = EXCLUDED.password_length,
		    bot_username = COALESCE(NULLIF(EXCLUDED.bot_username,''), bot_settings.bot_username),
		    last_status = EXCLUDED.last_status,
		    updated_at = NOW()`,
		cfg.Enabled, cfg.BotToken, cfg.APIBaseURL, cfg.ProxyURL, idsRaw, cfg.WelcomeMessage,
		cfg.SupportContact, cfg.PaymentCardInfo, cfg.UsernamePrefix, cfg.UsernameMode, cfg.UsernameLength,
		cfg.PasswordMode, cfg.PasswordLength, cfg.BotUsername, cfg.LastStatus)
	return err
}

// --- SibVPN App Settings & Automated Crypto Orders ---
func (s *PostgresStore) GetSibVPNSettings(ctx context.Context) (*models.SibVPNSettings, error) {
	var cfg models.SibVPNSettings
	err := s.pool.QueryRow(ctx, `
		SELECT enabled, public_api_url, allow_registration, trial_enabled, trial_group_id,
		       card_number, card_holder, support_telegram, usd_rate_toman,
		       nowpayments_enabled, nowpayments_api_key, nowpayments_ipn_secret, nowpayments_sandbox,
		       COALESCE(nowpayments_base_url, ''), COALESCE(crypto_proxy_url, ''),
		       coinpayments_enabled, coinpayments_public_key, coinpayments_private_key,
		       coinpayments_merchant_id, coinpayments_ipn_secret, coinpayments_currency, updated_at
		FROM sibvpn_settings WHERE id = 1`).
		Scan(
			&cfg.Enabled, &cfg.PublicAPIURL, &cfg.AllowRegistration, &cfg.TrialEnabled, &cfg.TrialGroupID,
			&cfg.CardNumber, &cfg.CardHolder, &cfg.SupportTelegram, &cfg.USDRateToman,
			&cfg.NowPaymentsEnabled, &cfg.NowPaymentsAPIKey, &cfg.NowPaymentsIPNSecret, &cfg.NowPaymentsSandbox,
			&cfg.NowPaymentsBaseURL, &cfg.CryptoProxyURL,
			&cfg.CoinPaymentsEnabled, &cfg.CoinPaymentsPublicKey, &cfg.CoinPaymentsPrivateKey,
			&cfg.CoinPaymentsMerchantID, &cfg.CoinPaymentsIPNSecret, &cfg.CoinPaymentsCurrency, &cfg.UpdatedAt,
		)
	if errors.Is(err, pgx.ErrNoRows) {
		return &models.SibVPNSettings{
			Enabled:              false,
			AllowRegistration:    true,
			TrialEnabled:         false,
			USDRateToman:         65000,
			CoinPaymentsCurrency: "USDT.TRC20",
		}, nil
	}
	if err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (s *PostgresStore) SaveSibVPNSettings(ctx context.Context, cfg *models.SibVPNSettings) error {
	if cfg.USDRateToman <= 0 {
		cfg.USDRateToman = 65000
	}
	if strings.TrimSpace(cfg.CoinPaymentsCurrency) == "" {
		cfg.CoinPaymentsCurrency = "USDT.TRC20"
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO sibvpn_settings (
			id, enabled, public_api_url, allow_registration, trial_enabled, trial_group_id,
			card_number, card_holder, support_telegram, usd_rate_toman,
			nowpayments_enabled, nowpayments_api_key, nowpayments_ipn_secret, nowpayments_sandbox,
			nowpayments_base_url, crypto_proxy_url,
			coinpayments_enabled, coinpayments_public_key, coinpayments_private_key,
			coinpayments_merchant_id, coinpayments_ipn_secret, coinpayments_currency, updated_at
		) VALUES (1,$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,NOW())
		ON CONFLICT (id) DO UPDATE SET
			enabled = EXCLUDED.enabled,
			public_api_url = EXCLUDED.public_api_url,
			allow_registration = EXCLUDED.allow_registration,
			trial_enabled = EXCLUDED.trial_enabled,
			trial_group_id = EXCLUDED.trial_group_id,
			card_number = EXCLUDED.card_number,
			card_holder = EXCLUDED.card_holder,
			support_telegram = EXCLUDED.support_telegram,
			usd_rate_toman = EXCLUDED.usd_rate_toman,
			nowpayments_enabled = EXCLUDED.nowpayments_enabled,
			nowpayments_api_key = COALESCE(NULLIF(EXCLUDED.nowpayments_api_key,''), sibvpn_settings.nowpayments_api_key),
			nowpayments_ipn_secret = COALESCE(NULLIF(EXCLUDED.nowpayments_ipn_secret,''), sibvpn_settings.nowpayments_ipn_secret),
			nowpayments_sandbox = EXCLUDED.nowpayments_sandbox,
			nowpayments_base_url = EXCLUDED.nowpayments_base_url,
			crypto_proxy_url = EXCLUDED.crypto_proxy_url,
			coinpayments_enabled = EXCLUDED.coinpayments_enabled,
			coinpayments_public_key = COALESCE(NULLIF(EXCLUDED.coinpayments_public_key,''), sibvpn_settings.coinpayments_public_key),
			coinpayments_private_key = COALESCE(NULLIF(EXCLUDED.coinpayments_private_key,''), sibvpn_settings.coinpayments_private_key),
			coinpayments_merchant_id = EXCLUDED.coinpayments_merchant_id,
			coinpayments_ipn_secret = COALESCE(NULLIF(EXCLUDED.coinpayments_ipn_secret,''), sibvpn_settings.coinpayments_ipn_secret),
			coinpayments_currency = EXCLUDED.coinpayments_currency,
			updated_at = NOW()`,
		cfg.Enabled, cfg.PublicAPIURL, cfg.AllowRegistration, cfg.TrialEnabled, cfg.TrialGroupID,
		cfg.CardNumber, cfg.CardHolder, cfg.SupportTelegram, cfg.USDRateToman,
		cfg.NowPaymentsEnabled, cfg.NowPaymentsAPIKey, cfg.NowPaymentsIPNSecret, cfg.NowPaymentsSandbox,
		cfg.NowPaymentsBaseURL, cfg.CryptoProxyURL,
		cfg.CoinPaymentsEnabled, cfg.CoinPaymentsPublicKey, cfg.CoinPaymentsPrivateKey,
		cfg.CoinPaymentsMerchantID, cfg.CoinPaymentsIPNSecret, cfg.CoinPaymentsCurrency,
	)
	return err
}

func (s *PostgresStore) CreateSibVPNOrder(ctx context.Context, o *models.SibVPNOrder) error {
	if o.ID == "" {
		o.ID = uuid.NewString()
	}
	if o.Status == "" {
		o.Status = "pending"
	}
	if o.CreatedAt.IsZero() {
		o.CreatedAt = time.Now()
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO sibvpn_orders (id, user_id, username, group_id, group_name, amount_toman, amount_usd, provider, external_id, pay_url, status, created_at, paid_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		o.ID, o.UserID, o.Username, o.GroupID, o.GroupName, o.AmountToman, o.AmountUSD, o.Provider, o.ExternalID, o.PayURL, o.Status, o.CreatedAt, o.PaidAt)
	return err
}

func (s *PostgresStore) GetSibVPNOrder(ctx context.Context, id string) (*models.SibVPNOrder, error) {
	var o models.SibVPNOrder
	err := s.pool.QueryRow(ctx, `
		SELECT id, user_id, username, group_id, group_name, amount_toman, amount_usd, provider, external_id, pay_url, status, created_at, paid_at
		FROM sibvpn_orders WHERE id = $1`, id).
		Scan(&o.ID, &o.UserID, &o.Username, &o.GroupID, &o.GroupName, &o.AmountToman, &o.AmountUSD, &o.Provider, &o.ExternalID, &o.PayURL, &o.Status, &o.CreatedAt, &o.PaidAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &o, nil
}

func (s *PostgresStore) UpdateSibVPNOrder(ctx context.Context, o *models.SibVPNOrder) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE sibvpn_orders SET external_id=$2, pay_url=$3, status=$4, paid_at=$5 WHERE id=$1`,
		o.ID, o.ExternalID, o.PayURL, o.Status, o.PaidAt)
	return err
}

func (s *PostgresStore) ListSibVPNOrders(ctx context.Context, limit int) ([]*models.SibVPNOrder, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, username, group_id, group_name, amount_toman, amount_usd, provider, external_id, pay_url, status, created_at, paid_at
		FROM sibvpn_orders ORDER BY created_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.SibVPNOrder
	for rows.Next() {
		var o models.SibVPNOrder
		if err := rows.Scan(&o.ID, &o.UserID, &o.Username, &o.GroupID, &o.GroupName, &o.AmountToman, &o.AmountUSD, &o.Provider, &o.ExternalID, &o.PayURL, &o.Status, &o.CreatedAt, &o.PaidAt); err != nil {
			return nil, err
		}
		out = append(out, &o)
	}
	return out, nil
}

// --- SibVPN OpenVPN (.ovpn) Server Profiles ---
func (s *PostgresStore) ListSibVPNOvpnProfiles(ctx context.Context) ([]*models.SibVPNOvpnProfile, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, location, host, port, transport, config_text, is_active, created_at
		FROM sibvpn_ovpn_profiles ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.SibVPNOvpnProfile
	for rows.Next() {
		var p models.SibVPNOvpnProfile
		if err := rows.Scan(&p.ID, &p.Name, &p.Location, &p.Host, &p.Port, &p.Transport, &p.ConfigText, &p.IsActive, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, &p)
	}
	return out, nil
}

func (s *PostgresStore) CreateSibVPNOvpnProfile(ctx context.Context, p *models.SibVPNOvpnProfile) error {
	if p.ID == "" {
		p.ID = uuid.NewString()
	}
	if p.CreatedAt.IsZero() {
		p.CreatedAt = time.Now()
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO sibvpn_ovpn_profiles (id, name, location, host, port, transport, config_text, is_active, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		p.ID, p.Name, p.Location, p.Host, p.Port, p.Transport, p.ConfigText, p.IsActive, p.CreatedAt)
	return err
}

func (s *PostgresStore) SetSibVPNOvpnProfileActive(ctx context.Context, id string, active bool) error {
	_, err := s.pool.Exec(ctx, `UPDATE sibvpn_ovpn_profiles SET is_active=$2 WHERE id=$1`, id, active)
	return err
}

func (s *PostgresStore) DeleteSibVPNOvpnProfile(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM sibvpn_ovpn_profiles WHERE id=$1`, id)
	return err
}

// --- IP Pools ---
func (s *PostgresStore) ListIPPools(ctx context.Context) ([]*models.IPPool, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, legacy_ibsng_id, name, host(start_ip), host(end_ip), COALESCE(host(gateway),''), COALESCE(host(dns_primary),''),
		       COALESCE(host(dns_secondary),''), ras_pool_name, description, created_at
		FROM ip_pools ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.IPPool
	for rows.Next() {
		var p models.IPPool
		if err := rows.Scan(&p.ID, &p.LegacyIBSngID, &p.Name, &p.StartIP, &p.EndIP, &p.Gateway, &p.DNSPrimary, &p.DNSSecondary, &p.RASPoolName, &p.Description, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, &p)
	}
	return out, nil
}

func (s *PostgresStore) GetIPPool(ctx context.Context, id string) (*models.IPPool, error) {
	var p models.IPPool
	err := s.pool.QueryRow(ctx, `
		SELECT id, legacy_ibsng_id, name, host(start_ip), host(end_ip), COALESCE(host(gateway),''), COALESCE(host(dns_primary),''),
		       COALESCE(host(dns_secondary),''), ras_pool_name, description, created_at
		FROM ip_pools WHERE id=$1`, id).
		Scan(&p.ID, &p.LegacyIBSngID, &p.Name, &p.StartIP, &p.EndIP, &p.Gateway, &p.DNSPrimary, &p.DNSSecondary, &p.RASPoolName, &p.Description, &p.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &p, err
}

func (s *PostgresStore) CreateIPPool(ctx context.Context, p *models.IPPool) error {
	if p.ID == "" {
		p.ID = uuid.NewString()
	}
	if p.StartIP == "" {
		p.StartIP = "10.10.0.1"
	}
	if p.EndIP == "" {
		p.EndIP = "10.10.0.254"
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO ip_pools (id, legacy_ibsng_id, name, start_ip, end_ip, gateway, dns_primary, dns_secondary, ras_pool_name, description)
		VALUES ($1,$2,$3,$4::inet,$5::inet,NULLIF($6,'')::inet,NULLIF($7,'')::inet,NULLIF($8,'')::inet,$9,$10)`,
		p.ID, p.LegacyIBSngID, p.Name, p.StartIP, p.EndIP, p.Gateway, p.DNSPrimary, p.DNSSecondary, p.RASPoolName, p.Description)
	return err
}

func (s *PostgresStore) DeleteIPPool(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM ip_pools WHERE id=$1`, id)
	return err
}

// --- Charge Plans ---
func (s *PostgresStore) ListPlans(ctx context.Context) ([]*models.ChargePlan, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, legacy_ibsng_id, name, plan_type, price, traffic_limit_bytes, time_limit_seconds, validity_days, expire_mode,
		       download_kbps, upload_kbps, burst_download_kbps, burst_upload_kbps, burst_threshold_kbps, burst_time_sec,
		       simultaneous_use, interim_interval_sec, rules_json, reply_attributes, description, is_active, created_at, updated_at
		FROM charge_plans ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.ChargePlan
	for rows.Next() {
		p, err := scanPlan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func (s *PostgresStore) GetPlan(ctx context.Context, id string) (*models.ChargePlan, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, legacy_ibsng_id, name, plan_type, price, traffic_limit_bytes, time_limit_seconds, validity_days, expire_mode,
		       download_kbps, upload_kbps, burst_download_kbps, burst_upload_kbps, burst_threshold_kbps, burst_time_sec,
		       simultaneous_use, interim_interval_sec, rules_json, reply_attributes, description, is_active, created_at, updated_at
		FROM charge_plans WHERE id=$1`, id)
	p, err := scanPlan(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return p, err
}

func (s *PostgresStore) CreatePlan(ctx context.Context, p *models.ChargePlan) error {
	if p.ID == "" {
		p.ID = uuid.NewString()
	}
	rulesRaw, _ := json.Marshal(p.Rules)
	replyRaw, _ := json.Marshal(p.ReplyAttributes)
	_, err := s.pool.Exec(ctx, `
		INSERT INTO charge_plans (id, legacy_ibsng_id, name, plan_type, price, traffic_limit_bytes, time_limit_seconds, validity_days, expire_mode,
		                          download_kbps, upload_kbps, burst_download_kbps, burst_upload_kbps, burst_threshold_kbps, burst_time_sec,
		                          simultaneous_use, interim_interval_sec, rules_json, reply_attributes, description, is_active)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21)`,
		p.ID, p.LegacyIBSngID, p.Name, p.PlanType, p.Price, p.TrafficLimitBytes, p.TimeLimitSeconds, p.ValidityDays, p.ExpireMode,
		p.DownloadKbps, p.UploadKbps, p.BurstDownloadKbps, p.BurstUploadKbps, p.BurstThresholdKbps, p.BurstTimeSec,
		p.SimultaneousUse, p.InterimIntervalSec, rulesRaw, replyRaw, p.Description, p.IsActive)
	return err
}

func (s *PostgresStore) UpdatePlan(ctx context.Context, p *models.ChargePlan) error {
	rulesRaw, _ := json.Marshal(p.Rules)
	replyRaw, _ := json.Marshal(p.ReplyAttributes)
	_, err := s.pool.Exec(ctx, `
		UPDATE charge_plans
		SET name=$2, plan_type=$3, price=$4, traffic_limit_bytes=$5, time_limit_seconds=$6, validity_days=$7, expire_mode=$8,
		    download_kbps=$9, upload_kbps=$10, burst_download_kbps=$11, burst_upload_kbps=$12, burst_threshold_kbps=$13, burst_time_sec=$14,
		    simultaneous_use=$15, interim_interval_sec=$16, rules_json=$17, reply_attributes=$18, description=$19, is_active=$20, updated_at=NOW()
		WHERE id=$1`,
		p.ID, p.Name, p.PlanType, p.Price, p.TrafficLimitBytes, p.TimeLimitSeconds, p.ValidityDays, p.ExpireMode,
		p.DownloadKbps, p.UploadKbps, p.BurstDownloadKbps, p.BurstUploadKbps, p.BurstThresholdKbps, p.BurstTimeSec,
		p.SimultaneousUse, p.InterimIntervalSec, rulesRaw, replyRaw, p.Description, p.IsActive)
	return err
}

func (s *PostgresStore) DeletePlan(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM charge_plans WHERE id=$1`, id)
	return err
}

// --- Groups ---
const groupSelectCols = `
	id, legacy_ibsng_id, name, charge_plan_id, ip_pool_id, owner_admin_id,
	duration_value, duration_unit, expire_mode, traffic_mode,
	monthly_traffic_bytes, total_traffic_bytes, time_limit_seconds,
	download_kbps, upload_kbps, burst_download_kbps, burst_upload_kbps,
	simultaneous_use, price, interim_interval_sec, rules_json,
	allowed_ras_ids, allowed_protocols, xui_panel_id, xui_inbound_id, attributes, description, created_at, updated_at`

func (s *PostgresStore) ListGroups(ctx context.Context) ([]*models.UserGroup, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+groupSelectCols+` FROM user_groups ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.UserGroup
	for rows.Next() {
		g, err := scanGroup(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, nil
}

func (s *PostgresStore) GetGroup(ctx context.Context, id string) (*models.UserGroup, error) {
	row := s.pool.QueryRow(ctx, `SELECT `+groupSelectCols+` FROM user_groups WHERE id=$1`, id)
	g, err := scanGroup(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return g, err
}

func (s *PostgresStore) GetGroupByName(ctx context.Context, name string) (*models.UserGroup, error) {
	row := s.pool.QueryRow(ctx, `SELECT `+groupSelectCols+` FROM user_groups WHERE LOWER(name)=LOWER($1)`, name)
	g, err := scanGroup(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return g, err
}

func (s *PostgresStore) CreateGroup(ctx context.Context, g *models.UserGroup) error {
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
	rulesRaw, _ := json.Marshal(g.Rules)
	rasRaw, _ := json.Marshal(g.AllowedRASIDs)
	protoRaw, _ := json.Marshal(g.AllowedProtocols)
	attrRaw, _ := json.Marshal(g.Attributes)
	_, err := s.pool.Exec(ctx, `
		INSERT INTO user_groups (id, legacy_ibsng_id, name, charge_plan_id, ip_pool_id, owner_admin_id,
		                         duration_value, duration_unit, expire_mode, traffic_mode,
		                         monthly_traffic_bytes, total_traffic_bytes, time_limit_seconds,
		                         download_kbps, upload_kbps, burst_download_kbps, burst_upload_kbps,
		                         simultaneous_use, price, interim_interval_sec, rules_json,
		                         allowed_ras_ids, allowed_protocols, xui_panel_id, xui_inbound_id, attributes, description)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27)`,
		g.ID, g.LegacyIBSngID, g.Name, g.ChargePlanID, g.IPPoolID, g.OwnerAdminID,
		g.DurationValue, g.DurationUnit, g.ExpireMode, g.TrafficMode,
		g.MonthlyTrafficBytes, g.TotalTrafficBytes, g.TimeLimitSeconds,
		g.DownloadKbps, g.UploadKbps, g.BurstDownloadKbps, g.BurstUploadKbps,
		g.SimultaneousUse, g.Price, g.InterimIntervalSec, rulesRaw,
		rasRaw, protoRaw, g.XUIPanelID, g.XUIInboundID, attrRaw, g.Description)
	return err
}

func (s *PostgresStore) UpdateGroup(ctx context.Context, g *models.UserGroup) error {
	rulesRaw, _ := json.Marshal(g.Rules)
	rasRaw, _ := json.Marshal(g.AllowedRASIDs)
	protoRaw, _ := json.Marshal(g.AllowedProtocols)
	attrRaw, _ := json.Marshal(g.Attributes)
	_, err := s.pool.Exec(ctx, `
		UPDATE user_groups
		SET name=$2, charge_plan_id=$3, ip_pool_id=$4,
		    duration_value=$5, duration_unit=$6, expire_mode=$7, traffic_mode=$8,
		    monthly_traffic_bytes=$9, total_traffic_bytes=$10, time_limit_seconds=$11,
		    download_kbps=$12, upload_kbps=$13, burst_download_kbps=$14, burst_upload_kbps=$15,
		    simultaneous_use=$16, price=$17, interim_interval_sec=$18, rules_json=$19,
		    allowed_ras_ids=$20, allowed_protocols=$21, xui_panel_id=$22, xui_inbound_id=$23, attributes=$24, description=$25, updated_at=NOW()
		WHERE id=$1`,
		g.ID, g.Name, g.ChargePlanID, g.IPPoolID,
		g.DurationValue, g.DurationUnit, g.ExpireMode, g.TrafficMode,
		g.MonthlyTrafficBytes, g.TotalTrafficBytes, g.TimeLimitSeconds,
		g.DownloadKbps, g.UploadKbps, g.BurstDownloadKbps, g.BurstUploadKbps,
		g.SimultaneousUse, g.Price, g.InterimIntervalSec, rulesRaw,
		rasRaw, protoRaw, g.XUIPanelID, g.XUIInboundID, attrRaw, g.Description)
	return err
}

func (s *PostgresStore) DeleteGroup(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM user_groups WHERE id=$1`, id)
	return err
}

// --- Users ---
const userSelectCols = `
	id, legacy_ibsng_id, username, password_plain, full_name, email, phone, group_id, charge_plan_id, owner_admin_id,
	status, lock_reason, credit_balance, traffic_mode, traffic_limit_bytes, traffic_used_bytes,
	monthly_traffic_limit_bytes, monthly_traffic_used_bytes, monthly_reset_at,
	time_limit_seconds, time_used_seconds, rel_exp_value, rel_exp_unit,
	first_login_at, expires_at, simultaneous_use, download_kbps, upload_kbps, COALESCE(host(static_ip),''),
	ip_pool_id, mac_binding, allowed_ras_ids, allowed_protocols,
	xui_panel_id, xui_inbound_id, xui_client_uuid, xui_sub_id, xui_email, xui_share_link, xui_sub_url, xui_last_synced_bytes,
	custom_attributes, comment, created_at, updated_at`

func (s *PostgresStore) ListUsers(ctx context.Context, search, status, groupID string) ([]*models.User, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+userSelectCols+`
		FROM users
		WHERE ($1 = '' OR username ILIKE '%'||$1||'%' OR full_name ILIKE '%'||$1||'%' OR phone ILIKE '%'||$1||'%' OR comment ILIKE '%'||$1||'%')
		  AND ($2 = '' OR status = $2)
		  AND ($3 = '' OR group_id::text = $3)
		ORDER BY created_at DESC LIMIT 500`, search, status, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, nil
}

func (s *PostgresStore) GetUser(ctx context.Context, id string) (*models.User, error) {
	row := s.pool.QueryRow(ctx, `SELECT `+userSelectCols+` FROM users WHERE id=$1`, id)
	u, err := scanUser(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

func (s *PostgresStore) GetUserByUsername(ctx context.Context, username string) (*models.User, error) {
	row := s.pool.QueryRow(ctx, `SELECT `+userSelectCols+` FROM users WHERE LOWER(username)=LOWER($1)`, username)
	u, err := scanUser(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

func (s *PostgresStore) CreateUser(ctx context.Context, u *models.User) error {
	if u.ID == "" {
		u.ID = uuid.NewString()
	}
	if u.Status == "" {
		u.Status = "active"
	}
	if u.TrafficMode == "" {
		u.TrafficMode = "inherit"
	}
	rasRaw, _ := json.Marshal(u.AllowedRASIDs)
	protoRaw, _ := json.Marshal(u.AllowedProtocols)
	attrRaw, _ := json.Marshal(u.CustomAttributes)
	_, err := s.pool.Exec(ctx, `
		INSERT INTO users (id, legacy_ibsng_id, username, password_plain, full_name, email, phone, group_id, charge_plan_id, owner_admin_id,
		                   status, lock_reason, credit_balance, traffic_mode, traffic_limit_bytes, traffic_used_bytes,
		                   monthly_traffic_limit_bytes, monthly_traffic_used_bytes, monthly_reset_at,
		                   time_limit_seconds, time_used_seconds, rel_exp_value, rel_exp_unit,
		                   first_login_at, expires_at, simultaneous_use, download_kbps, upload_kbps, static_ip,
		                   ip_pool_id, mac_binding, allowed_ras_ids, allowed_protocols,
		                   xui_panel_id, xui_inbound_id, xui_client_uuid, xui_sub_id, xui_email, xui_share_link, xui_sub_url, xui_last_synced_bytes,
		                   custom_attributes, comment)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28,NULLIF($29,'')::inet,$30,$31,$32,$33,$34,$35,$36,$37,$38,$39,$40,$41,$42,$43)`,
		u.ID, u.LegacyIBSngID, u.Username, u.PasswordPlain, u.FullName, u.Email, u.Phone, u.GroupID, u.ChargePlanID, u.OwnerAdminID,
		u.Status, u.LockReason, u.CreditBalance, u.TrafficMode, u.TrafficLimitBytes, u.TrafficUsedBytes,
		u.MonthlyTrafficLimitBytes, u.MonthlyTrafficUsedBytes, u.MonthlyResetAt,
		u.TimeLimitSeconds, u.TimeUsedSeconds, u.RelExpValue, u.RelExpUnit,
		u.FirstLoginAt, u.ExpiresAt, u.SimultaneousUse, u.DownloadKbps, u.UploadKbps, u.StaticIP,
		u.IPPoolID, u.MACBinding, rasRaw, protoRaw,
		u.XUIPanelID, u.XUIInboundID, u.XUIClientUUID, u.XUISubID, u.XUIEmail, u.XUIShareLink, u.XUISubURL, u.XUILastSyncedBytes,
		attrRaw, u.Comment)
	return err
}

func (s *PostgresStore) UpdateUser(ctx context.Context, u *models.User) error {
	rasRaw, _ := json.Marshal(u.AllowedRASIDs)
	protoRaw, _ := json.Marshal(u.AllowedProtocols)
	attrRaw, _ := json.Marshal(u.CustomAttributes)
	_, err := s.pool.Exec(ctx, `
		UPDATE users
		SET password_plain=COALESCE(NULLIF($2,''), password_plain),
		    full_name=$3, email=$4, phone=$5, group_id=$6, charge_plan_id=$7, status=$8, lock_reason=$9,
		    credit_balance=$10, traffic_mode=$11, traffic_limit_bytes=$12, traffic_used_bytes=$13,
		    monthly_traffic_limit_bytes=$14, monthly_traffic_used_bytes=$15, monthly_reset_at=$16,
		    time_limit_seconds=$17, time_used_seconds=$18, rel_exp_value=$19, rel_exp_unit=$20,
		    first_login_at=$21, expires_at=$22, simultaneous_use=$23, download_kbps=$24, upload_kbps=$25,
		    static_ip=NULLIF($26,'')::inet, ip_pool_id=$27, mac_binding=$28,
		    allowed_ras_ids=$29, allowed_protocols=$30,
		    xui_panel_id=$31, xui_inbound_id=$32, xui_client_uuid=$33, xui_sub_id=$34,
		    xui_email=$35, xui_share_link=$36, xui_sub_url=$37, xui_last_synced_bytes=$38,
		    custom_attributes=$39, comment=$40, updated_at=NOW()
		WHERE id=$1`,
		u.ID, u.PasswordPlain, u.FullName, u.Email, u.Phone, u.GroupID, u.ChargePlanID, u.Status, u.LockReason,
		u.CreditBalance, u.TrafficMode, u.TrafficLimitBytes, u.TrafficUsedBytes,
		u.MonthlyTrafficLimitBytes, u.MonthlyTrafficUsedBytes, u.MonthlyResetAt,
		u.TimeLimitSeconds, u.TimeUsedSeconds, u.RelExpValue, u.RelExpUnit,
		u.FirstLoginAt, u.ExpiresAt, u.SimultaneousUse, u.DownloadKbps, u.UploadKbps,
		u.StaticIP, u.IPPoolID, u.MACBinding, rasRaw, protoRaw,
		u.XUIPanelID, u.XUIInboundID, u.XUIClientUUID, u.XUISubID,
		u.XUIEmail, u.XUIShareLink, u.XUISubURL, u.XUILastSyncedBytes,
		attrRaw, u.Comment)
	return err
}

func (s *PostgresStore) DeleteUser(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, id)
	return err
}

func (s *PostgresStore) ResetUserMonthlyUsageIfDue(ctx context.Context, userID string, now time.Time) (*models.User, error) {
	u, err := s.GetUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	if u.MonthlyResetAt == nil {
		next := now.AddDate(0, 1, 0)
		_, _ = s.pool.Exec(ctx, `UPDATE users SET monthly_reset_at=$2 WHERE id=$1`, userID, next)
		u.MonthlyResetAt = &next
		return u, nil
	}
	if !now.Before(*u.MonthlyResetAt) {
		next := *u.MonthlyResetAt
		for !now.Before(next) {
			next = next.AddDate(0, 1, 0)
		}
		_, err := s.pool.Exec(ctx, `UPDATE users SET monthly_traffic_used_bytes=0, monthly_reset_at=$2, updated_at=NOW() WHERE id=$1`, userID, next)
		if err != nil {
			return nil, err
		}
		u.MonthlyTrafficUsedBytes = 0
		u.MonthlyResetAt = &next
	}
	return u, nil
}

func (s *PostgresStore) AddUserUsage(ctx context.Context, userID string, deltaBytes int64, deltaSeconds int64, now time.Time) (*models.User, error) {
	_, _ = s.ResetUserMonthlyUsageIfDue(ctx, userID, now)
	_, err := s.pool.Exec(ctx, `
		UPDATE users
		SET traffic_used_bytes         = traffic_used_bytes + GREATEST($2, 0),
		    monthly_traffic_used_bytes = monthly_traffic_used_bytes + GREATEST($2, 0),
		    time_used_seconds          = time_used_seconds + GREATEST($3, 0),
		    updated_at = NOW()
		WHERE id = $1`, userID, deltaBytes, deltaSeconds)
	if err != nil {
		return nil, err
	}
	return s.GetUser(ctx, userID)
}

// --- Add User Saves ---
func (s *PostgresStore) CreateAddUserSave(ctx context.Context, save *models.AddUserSave) error {
	if save.ID == "" {
		save.ID = uuid.NewString()
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `
		INSERT INTO add_user_saves (id, legacy_ibsng_id, admin_id, admin_username, group_id, group_name, user_count, comment)
		VALUES ($1,$2,NULLIF($3,'')::uuid,$4,$5,$6,$7,$8)`,
		save.ID, save.LegacyIBSngID, save.AdminID, save.AdminUsername, save.GroupID, save.GroupName, save.UserCount, save.Comment)
	if err != nil {
		return err
	}
	for i := range save.Details {
		d := &save.Details[i]
		if d.ID == "" {
			d.ID = uuid.NewString()
		}
		d.SaveID = save.ID
		_, err = tx.Exec(ctx, `
			INSERT INTO add_user_save_details (id, save_id, user_id, username, password_plain)
			VALUES ($1,$2,NULLIF($3,'')::uuid,$4,$5)`,
			d.ID, d.SaveID, d.UserID, d.Username, d.PasswordPlain)
		if err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *PostgresStore) ListAddUserSaves(ctx context.Context, limit int) ([]*models.AddUserSave, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, legacy_ibsng_id, COALESCE(admin_id::text,''), admin_username, group_id, group_name, user_count, comment, created_at
		FROM add_user_saves ORDER BY created_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.AddUserSave
	for rows.Next() {
		var sv models.AddUserSave
		if err := rows.Scan(&sv.ID, &sv.LegacyIBSngID, &sv.AdminID, &sv.AdminUsername, &sv.GroupID, &sv.GroupName, &sv.UserCount, &sv.Comment, &sv.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, &sv)
	}
	return out, nil
}

func (s *PostgresStore) GetAddUserSave(ctx context.Context, id string) (*models.AddUserSave, error) {
	var sv models.AddUserSave
	err := s.pool.QueryRow(ctx, `
		SELECT id, legacy_ibsng_id, COALESCE(admin_id::text,''), admin_username, group_id, group_name, user_count, comment, created_at
		FROM add_user_saves WHERE id=$1`, id).
		Scan(&sv.ID, &sv.LegacyIBSngID, &sv.AdminID, &sv.AdminUsername, &sv.GroupID, &sv.GroupName, &sv.UserCount, &sv.Comment, &sv.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, save_id, COALESCE(user_id::text,''), username, password_plain
		FROM add_user_save_details WHERE save_id=$1 ORDER BY username`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var d models.AddUserSaveDetail
		if err := rows.Scan(&d.ID, &d.SaveID, &d.UserID, &d.Username, &d.PasswordPlain); err == nil {
			sv.Details = append(sv.Details, d)
		}
	}
	return &sv, nil
}

// --- Active Sessions ---
func (s *PostgresStore) ListActiveSessions(ctx context.Context) ([]*models.ActiveSession, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, acct_session_id, acct_unique_id, COALESCE(user_id::text,''), username, COALESCE(ras_id::text,''),
		       ras_name, host(nas_ip_address), nas_port_id, COALESCE(host(framed_ip_address),''), calling_station_id,
		       called_station_id, protocol, started_at, last_update_at, session_time_sec, input_octets, output_octets, current_rate_limit
		FROM active_sessions ORDER BY started_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.ActiveSession
	for rows.Next() {
		sess, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sess)
	}
	return out, nil
}

func (s *PostgresStore) ListUserActiveSessions(ctx context.Context, username string) ([]*models.ActiveSession, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, acct_session_id, acct_unique_id, COALESCE(user_id::text,''), username, COALESCE(ras_id::text,''),
		       ras_name, host(nas_ip_address), nas_port_id, COALESCE(host(framed_ip_address),''), calling_station_id,
		       called_station_id, protocol, started_at, last_update_at, session_time_sec, input_octets, output_octets, current_rate_limit
		FROM active_sessions WHERE LOWER(username)=LOWER($1)`, username)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.ActiveSession
	for rows.Next() {
		sess, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sess)
	}
	return out, nil
}

func (s *PostgresStore) GetActiveSession(ctx context.Context, uniqueID string) (*models.ActiveSession, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, acct_session_id, acct_unique_id, COALESCE(user_id::text,''), username, COALESCE(ras_id::text,''),
		       ras_name, host(nas_ip_address), nas_port_id, COALESCE(host(framed_ip_address),''), calling_station_id,
		       called_station_id, protocol, started_at, last_update_at, session_time_sec, input_octets, output_octets, current_rate_limit
		FROM active_sessions WHERE acct_unique_id=$1`, uniqueID)
	sess, err := scanSession(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return sess, err
}

func (s *PostgresStore) GetActiveSessionByID(ctx context.Context, id string) (*models.ActiveSession, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, acct_session_id, acct_unique_id, COALESCE(user_id::text,''), username, COALESCE(ras_id::text,''),
		       ras_name, host(nas_ip_address), nas_port_id, COALESCE(host(framed_ip_address),''), calling_station_id,
		       called_station_id, protocol, started_at, last_update_at, session_time_sec, input_octets, output_octets, current_rate_limit
		FROM active_sessions WHERE id=$1`, id)
	sess, err := scanSession(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return sess, err
}

func (s *PostgresStore) UpsertActiveSession(ctx context.Context, sess *models.ActiveSession) error {
	if sess.ID == "" {
		sess.ID = uuid.NewString()
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO active_sessions (id, acct_session_id, acct_unique_id, user_id, username, ras_id, ras_name,
		                             nas_ip_address, nas_port_id, framed_ip_address, calling_station_id, called_station_id,
		                             protocol, started_at, last_update_at, session_time_sec, input_octets, output_octets, current_rate_limit)
		VALUES ($1,$2,$3,NULLIF($4,'')::uuid,$5,NULLIF($6,'')::uuid,$7,$8::inet,$9,NULLIF($10,'')::inet,$11,$12,$13,$14,$15,$16,$17,$18,$19)
		ON CONFLICT (acct_unique_id) DO UPDATE SET
		    framed_ip_address = COALESCE(EXCLUDED.framed_ip_address, active_sessions.framed_ip_address),
		    last_update_at = EXCLUDED.last_update_at,
		    session_time_sec = EXCLUDED.session_time_sec,
		    input_octets = EXCLUDED.input_octets,
		    output_octets = EXCLUDED.output_octets,
		    current_rate_limit = EXCLUDED.current_rate_limit`,
		sess.ID, sess.AcctSessionID, sess.AcctUniqueID, sess.UserID, sess.Username, sess.RASID, sess.RASName,
		sess.NASIPAddress, sess.NASPortID, sess.FramedIPAddress, sess.CallingStationID, sess.CalledStationID,
		sess.Protocol, sess.StartedAt, sess.LastUpdateAt, sess.SessionTimeSec, sess.InputOctets, sess.OutputOctets, sess.CurrentRateLimit)
	if err == nil && s.redis != nil {
		if b, mErr := json.Marshal(sess); mErr == nil {
			_ = s.redis.HSet(ctx, "ibs:sessions", sess.AcctUniqueID, b).Err()
		}
	}
	return err
}

func (s *PostgresStore) DeleteActiveSession(ctx context.Context, uniqueID string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM active_sessions WHERE acct_unique_id=$1`, uniqueID)
	if s.redis != nil {
		_ = s.redis.HDel(ctx, "ibs:sessions", uniqueID).Err()
	}
	return err
}

func (s *PostgresStore) DeleteActiveSessionsByRAS(ctx context.Context, rasID string) ([]*models.ActiveSession, error) {
	rows, err := s.pool.Query(ctx, `
		DELETE FROM active_sessions WHERE ras_id=$1
		RETURNING id, acct_session_id, acct_unique_id, COALESCE(user_id::text,''), username, COALESCE(ras_id::text,''),
		          ras_name, host(nas_ip_address), nas_port_id, COALESCE(host(framed_ip_address),''), calling_station_id,
		          called_station_id, protocol, started_at, last_update_at, session_time_sec, input_octets, output_octets, current_rate_limit`, rasID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.ActiveSession
	for rows.Next() {
		sess, err := scanSession(rows)
		if err == nil {
			out = append(out, sess)
			if s.redis != nil {
				_ = s.redis.HDel(ctx, "ibs:sessions", sess.AcctUniqueID).Err()
			}
		}
	}
	return out, nil
}

// --- Logs, Reports & Dashboard ---
func (s *PostgresStore) AppendConnectionLog(ctx context.Context, l *models.ConnectionLog) error {
	if l.ID == "" {
		l.ID = uuid.NewString()
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO connection_logs (id, acct_session_id, acct_unique_id, user_id, username, ras_id, ras_name,
		                             nas_ip_address, framed_ip_address, calling_station_id, protocol,
		                             started_at, stopped_at, session_time_sec, input_octets, output_octets, terminate_cause, credit_used)
		VALUES ($1,$2,$3,NULLIF($4,'')::uuid,$5,NULLIF($6,'')::uuid,$7,NULLIF($8,'')::inet,NULLIF($9,'')::inet,$10,$11,$12,$13,$14,$15,$16,$17,$18)`,
		l.ID, l.AcctSessionID, l.AcctUniqueID, l.UserID, l.Username, l.RASID, l.RASName,
		l.NASIPAddress, l.FramedIPAddress, l.CallingStationID, l.Protocol,
		l.StartedAt, l.StoppedAt, l.SessionTimeSec, l.InputOctets, l.OutputOctets, l.TerminateCause, l.CreditUsed)
	return err
}

func (s *PostgresStore) ListConnectionLogs(ctx context.Context, username string, limit int) ([]*models.ConnectionLog, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, acct_session_id, acct_unique_id, COALESCE(user_id::text,''), username, COALESCE(ras_id::text,''),
		       ras_name, COALESCE(host(nas_ip_address),''), COALESCE(host(framed_ip_address),''), calling_station_id,
		       protocol, started_at, stopped_at, session_time_sec, input_octets, output_octets, terminate_cause, credit_used
		FROM connection_logs
		WHERE ($1 = '' OR LOWER(username)=LOWER($1))
		ORDER BY stopped_at DESC LIMIT $2`, username, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.ConnectionLog
	for rows.Next() {
		var l models.ConnectionLog
		if err := rows.Scan(&l.ID, &l.AcctSessionID, &l.AcctUniqueID, &l.UserID, &l.Username, &l.RASID, &l.RASName,
			&l.NASIPAddress, &l.FramedIPAddress, &l.CallingStationID, &l.Protocol,
			&l.StartedAt, &l.StoppedAt, &l.SessionTimeSec, &l.InputOctets, &l.OutputOctets, &l.TerminateCause, &l.CreditUsed); err != nil {
			return nil, err
		}
		out = append(out, &l)
	}
	return out, nil
}

func (s *PostgresStore) ListUsageSummaries(ctx context.Context, limit int) ([]*models.UsageSummary, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `
		SELECT username, COUNT(*), COALESCE(SUM(session_time_sec),0),
		       COALESCE(SUM(input_octets),0), COALESCE(SUM(output_octets),0),
		       COALESCE(SUM(input_octets + output_octets),0) AS total_bytes
		FROM connection_logs
		GROUP BY username
		ORDER BY total_bytes DESC
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.UsageSummary
	for rows.Next() {
		var u models.UsageSummary
		if err := rows.Scan(&u.Username, &u.SessionsCount, &u.TotalTimeSec, &u.TotalInput, &u.TotalOutput, &u.TotalBytes); err != nil {
			return nil, err
		}
		out = append(out, &u)
	}
	return out, nil
}

func (s *PostgresStore) AppendAuthLog(ctx context.Context, l *models.AuthLog) error {
	if l.ID == "" {
		l.ID = uuid.NewString()
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO auth_logs (id, username, ras_id, ras_name, nas_ip_address, calling_station_id, auth_method, result, reject_reason)
		VALUES ($1,$2,NULLIF($3,'')::uuid,$4,NULLIF($5,'')::inet,$6,$7,$8,$9)`,
		l.ID, l.Username, l.RASID, l.RASName, l.NASIPAddress, l.CallingStationID, l.AuthMethod, l.Result, l.RejectReason)
	return err
}

func (s *PostgresStore) ListAuthLogs(ctx context.Context, username string, limit int) ([]*models.AuthLog, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, username, COALESCE(ras_id::text,''), ras_name, COALESCE(host(nas_ip_address),''),
		       calling_station_id, auth_method, result, reject_reason, created_at
		FROM auth_logs
		WHERE ($1 = '' OR LOWER(username)=LOWER($1))
		ORDER BY created_at DESC LIMIT $2`, username, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.AuthLog
	for rows.Next() {
		var l models.AuthLog
		if err := rows.Scan(&l.ID, &l.Username, &l.RASID, &l.RASName, &l.NASIPAddress,
			&l.CallingStationID, &l.AuthMethod, &l.Result, &l.RejectReason, &l.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, &l)
	}
	return out, nil
}

func (s *PostgresStore) AppendCreditLog(ctx context.Context, l *models.CreditLog) error {
	if l.ID == "" {
		l.ID = uuid.NewString()
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO credit_logs (id, user_id, username, admin_id, admin_username, action, delta_credit, delta_bytes, delta_seconds, comment)
		VALUES ($1,NULLIF($2,'')::uuid,$3,NULLIF($4,'')::uuid,$5,$6,$7,$8,$9,$10)`,
		l.ID, l.UserID, l.Username, l.AdminID, l.AdminUsername, l.Action, l.DeltaCredit, l.DeltaBytes, l.DeltaSeconds, l.Comment)
	return err
}

func (s *PostgresStore) ListCreditLogs(ctx context.Context, username string, limit int) ([]*models.CreditLog, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, COALESCE(user_id::text,''), username, COALESCE(admin_id::text,''), admin_username,
		       action, delta_credit, delta_bytes, delta_seconds, comment, created_at
		FROM credit_logs
		WHERE ($1 = '' OR LOWER(username)=LOWER($1))
		ORDER BY created_at DESC LIMIT $2`, username, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.CreditLog
	for rows.Next() {
		var l models.CreditLog
		if err := rows.Scan(&l.ID, &l.UserID, &l.Username, &l.AdminID, &l.AdminUsername,
			&l.Action, &l.DeltaCredit, &l.DeltaBytes, &l.DeltaSeconds, &l.Comment, &l.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, &l)
	}
	return out, nil
}

func (s *PostgresStore) AppendDepositLog(ctx context.Context, l *models.DepositLog) error {
	if l.ID == "" {
		l.ID = uuid.NewString()
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO deposit_logs (id, admin_id, admin_username, actor_username, action, delta_deposit, balance_after, comment)
		VALUES ($1,NULLIF($2,'')::uuid,$3,$4,$5,$6,$7,$8)`,
		l.ID, l.AdminID, l.AdminUsername, l.ActorUsername, l.Action, l.DeltaDeposit, l.BalanceAfter, l.Comment)
	return err
}

func (s *PostgresStore) ListDepositLogs(ctx context.Context, adminUsername string, limit int) ([]*models.DepositLog, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, COALESCE(admin_id::text,''), admin_username, actor_username, action, delta_deposit, balance_after, comment, created_at
		FROM deposit_logs
		WHERE ($1 = '' OR LOWER(admin_username)=LOWER($1))
		ORDER BY created_at DESC LIMIT $2`, adminUsername, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.DepositLog
	for rows.Next() {
		var l models.DepositLog
		if err := rows.Scan(&l.ID, &l.AdminID, &l.AdminUsername, &l.ActorUsername, &l.Action, &l.DeltaDeposit, &l.BalanceAfter, &l.Comment, &l.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, &l)
	}
	return out, nil
}

func (s *PostgresStore) AppendAuditLog(ctx context.Context, l *models.AuditLog) error {
	if l.ID == "" {
		l.ID = uuid.NewString()
	}
	detRaw, _ := json.Marshal(l.Details)
	_, err := s.pool.Exec(ctx, `
		INSERT INTO audit_logs (id, admin_id, admin_username, action, entity_type, entity_id, details, ip_address)
		VALUES ($1,NULLIF($2,'')::uuid,$3,$4,$5,$6,$7,$8)`,
		l.ID, l.AdminID, l.AdminUsername, l.Action, l.EntityType, l.EntityID, detRaw, l.IPAddress)
	return err
}

func (s *PostgresStore) ListAuditLogs(ctx context.Context, limit int) ([]*models.AuditLog, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, COALESCE(admin_id::text,''), admin_username, action, entity_type, entity_id, details, ip_address, created_at
		FROM audit_logs ORDER BY created_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.AuditLog
	for rows.Next() {
		var l models.AuditLog
		var detRaw []byte
		if err := rows.Scan(&l.ID, &l.AdminID, &l.AdminUsername, &l.Action, &l.EntityType, &l.EntityID, &detRaw, &l.IPAddress, &l.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(detRaw, &l.Details)
		out = append(out, &l)
	}
	return out, nil
}

func (s *PostgresStore) CleanLogsBefore(ctx context.Context, before time.Time) (int64, error) {
	var total int64
	if tag, err := s.pool.Exec(ctx, `DELETE FROM connection_logs WHERE stopped_at < $1`, before); err == nil {
		total += tag.RowsAffected()
	}
	if tag, err := s.pool.Exec(ctx, `DELETE FROM auth_logs WHERE created_at < $1`, before); err == nil {
		total += tag.RowsAffected()
	}
	return total, nil
}

func (s *PostgresStore) GetDashboardStats(ctx context.Context) (*models.DashboardStats, error) {
	st := &models.DashboardStats{
		UsersByGroup:     make(map[string]int64),
		OnlineByRAS:      make(map[string]int64),
		OnlineByProtocol: make(map[string]int64),
	}
	_ = s.pool.QueryRow(ctx, `
		SELECT COUNT(*),
		       COUNT(*) FILTER (WHERE status='active'),
		       COUNT(*) FILTER (WHERE status='expired'),
		       COUNT(*) FILTER (WHERE status IN ('locked','disabled'))
		FROM users`).
		Scan(&st.TotalUsers, &st.ActiveUsers, &st.ExpiredUsers, &st.LockedUsers)
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*), COALESCE(SUM(input_octets),0), COALESCE(SUM(output_octets),0) FROM active_sessions`).
		Scan(&st.OnlineSessions, &st.LiveUploadBytes, &st.LiveDownloadBytes)
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*), COUNT(*) FILTER (WHERE is_active) FROM ras_devices`).
		Scan(&st.TotalRAS, &st.ActiveRAS)
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM user_groups`).Scan(&st.TotalGroups)
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM charge_plans`).Scan(&st.TotalPlans)
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM admins`).Scan(&st.TotalAdmins)
	_ = s.pool.QueryRow(ctx, `
		SELECT COUNT(*) FILTER (WHERE result='ACCEPT'), COUNT(*) FILTER (WHERE result='REJECT')
		FROM auth_logs WHERE created_at >= $1`, time.Now().Add(-24*time.Hour)).
		Scan(&st.RecentAuthAccepts, &st.RecentAuthRejects)

	if rows, err := s.pool.Query(ctx, `
		SELECT COALESCE(g.name, 'بدون گروه'), COUNT(*)
		FROM users u LEFT JOIN user_groups g ON g.id = u.group_id
		GROUP BY COALESCE(g.name, 'بدون گروه')`); err == nil {
		for rows.Next() {
			var k string
			var v int64
			if rows.Scan(&k, &v) == nil {
				st.UsersByGroup[k] = v
			}
		}
		rows.Close()
	}
	if rows, err := s.pool.Query(ctx, `SELECT ras_name, COUNT(*) FROM active_sessions GROUP BY ras_name`); err == nil {
		for rows.Next() {
			var k string
			var v int64
			if rows.Scan(&k, &v) == nil {
				st.OnlineByRAS[k] = v
			}
		}
		rows.Close()
	}
	if rows, err := s.pool.Query(ctx, `SELECT protocol, COUNT(*) FROM active_sessions GROUP BY protocol`); err == nil {
		for rows.Next() {
			var k string
			var v int64
			if rows.Scan(&k, &v) == nil {
				st.OnlineByProtocol[k] = v
			}
		}
		rows.Close()
	}
	return st, nil
}

// --- Scanners ---
type scanner interface {
	Scan(dest ...any) error
}

func scanRAS(sc scanner) (*models.RASDevice, error) {
	var r models.RASDevice
	var attrsRaw []byte
	if err := sc.Scan(&r.ID, &r.LegacyIBSngID, &r.Name, &r.IPAddress, &r.NASIdentifier, &r.Vendor, &r.RadiusSecret, &r.CoAPort, &r.CoAEnabled,
		&r.APIHost, &r.APIPort, &r.APIUseTLS, &r.APIUsername, &r.APIPassword, &r.SNMPCommunity, &attrsRaw,
		&r.Description, &r.IsActive, &r.LastSeenAt, &r.CreatedAt, &r.UpdatedAt); err != nil {
		return nil, err
	}
	_ = json.Unmarshal(attrsRaw, &r.CustomAttributes)
	return &r, nil
}

func scanPlan(sc scanner) (*models.ChargePlan, error) {
	var p models.ChargePlan
	var rulesRaw, replyRaw []byte
	if err := sc.Scan(&p.ID, &p.LegacyIBSngID, &p.Name, &p.PlanType, &p.Price, &p.TrafficLimitBytes, &p.TimeLimitSeconds, &p.ValidityDays, &p.ExpireMode,
		&p.DownloadKbps, &p.UploadKbps, &p.BurstDownloadKbps, &p.BurstUploadKbps, &p.BurstThresholdKbps, &p.BurstTimeSec,
		&p.SimultaneousUse, &p.InterimIntervalSec, &rulesRaw, &replyRaw, &p.Description, &p.IsActive, &p.CreatedAt, &p.UpdatedAt); err != nil {
		return nil, err
	}
	_ = json.Unmarshal(rulesRaw, &p.Rules)
	_ = json.Unmarshal(replyRaw, &p.ReplyAttributes)
	return &p, nil
}

func scanGroup(sc scanner) (*models.UserGroup, error) {
	var g models.UserGroup
	var rulesRaw, rasRaw, protoRaw, attrRaw []byte
	if err := sc.Scan(&g.ID, &g.LegacyIBSngID, &g.Name, &g.ChargePlanID, &g.IPPoolID, &g.OwnerAdminID,
		&g.DurationValue, &g.DurationUnit, &g.ExpireMode, &g.TrafficMode,
		&g.MonthlyTrafficBytes, &g.TotalTrafficBytes, &g.TimeLimitSeconds,
		&g.DownloadKbps, &g.UploadKbps, &g.BurstDownloadKbps, &g.BurstUploadKbps,
		&g.SimultaneousUse, &g.Price, &g.InterimIntervalSec, &rulesRaw,
		&rasRaw, &protoRaw, &g.XUIPanelID, &g.XUIInboundID, &attrRaw, &g.Description, &g.CreatedAt, &g.UpdatedAt); err != nil {
		return nil, err
	}
	_ = json.Unmarshal(rulesRaw, &g.Rules)
	_ = json.Unmarshal(rasRaw, &g.AllowedRASIDs)
	_ = json.Unmarshal(protoRaw, &g.AllowedProtocols)
	_ = json.Unmarshal(attrRaw, &g.Attributes)
	return &g, nil
}

func scanUser(sc scanner) (*models.User, error) {
	var u models.User
	var rasRaw, protoRaw, attrRaw []byte
	if err := sc.Scan(&u.ID, &u.LegacyIBSngID, &u.Username, &u.PasswordPlain, &u.FullName, &u.Email, &u.Phone, &u.GroupID, &u.ChargePlanID, &u.OwnerAdminID,
		&u.Status, &u.LockReason, &u.CreditBalance, &u.TrafficMode, &u.TrafficLimitBytes, &u.TrafficUsedBytes,
		&u.MonthlyTrafficLimitBytes, &u.MonthlyTrafficUsedBytes, &u.MonthlyResetAt,
		&u.TimeLimitSeconds, &u.TimeUsedSeconds, &u.RelExpValue, &u.RelExpUnit,
		&u.FirstLoginAt, &u.ExpiresAt, &u.SimultaneousUse, &u.DownloadKbps, &u.UploadKbps, &u.StaticIP,
		&u.IPPoolID, &u.MACBinding, &rasRaw, &protoRaw,
		&u.XUIPanelID, &u.XUIInboundID, &u.XUIClientUUID, &u.XUISubID, &u.XUIEmail, &u.XUIShareLink, &u.XUISubURL, &u.XUILastSyncedBytes,
		&attrRaw, &u.Comment, &u.CreatedAt, &u.UpdatedAt); err != nil {
		return nil, err
	}
	_ = json.Unmarshal(rasRaw, &u.AllowedRASIDs)
	_ = json.Unmarshal(protoRaw, &u.AllowedProtocols)
	_ = json.Unmarshal(attrRaw, &u.CustomAttributes)
	return &u, nil
}

func scanSession(sc scanner) (*models.ActiveSession, error) {
	var sess models.ActiveSession
	if err := sc.Scan(&sess.ID, &sess.AcctSessionID, &sess.AcctUniqueID, &sess.UserID, &sess.Username, &sess.RASID,
		&sess.RASName, &sess.NASIPAddress, &sess.NASPortID, &sess.FramedIPAddress, &sess.CallingStationID,
		&sess.CalledStationID, &sess.Protocol, &sess.StartedAt, &sess.LastUpdateAt, &sess.SessionTimeSec,
		&sess.InputOctets, &sess.OutputOctets, &sess.CurrentRateLimit); err != nil {
		return nil, err
	}
	return &sess, nil
}
