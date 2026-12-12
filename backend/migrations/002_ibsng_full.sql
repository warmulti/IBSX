-- IBS-Next Migration 002: Full IBSng Parity
-- Adds:
-- 1. Duration-based groups (1/3/6/12 months) + Traffic Modes (unlimited, monthly, total, monthly_and_total)
-- 2. Monthly Traffic quotas with automatic monthly cycle reset
-- 3. Add User Saves (IBSng batch user creation history)
-- 4. Deposit Logs (Admin/Reseller financial tracking)
-- 5. Legacy IBSng ID columns for clean, idempotent IBSng PostgreSQL database restore/migration

-- Groups: First-class IBSng duration, speed, traffic mode, and monthly traffic attributes
ALTER TABLE user_groups ADD COLUMN IF NOT EXISTS legacy_ibsng_id INTEGER;
ALTER TABLE user_groups ADD COLUMN IF NOT EXISTS duration_value INTEGER NOT NULL DEFAULT 1;
ALTER TABLE user_groups ADD COLUMN IF NOT EXISTS duration_unit VARCHAR(16) NOT NULL DEFAULT 'months'; -- hours, days, months, years, unlimited
ALTER TABLE user_groups ADD COLUMN IF NOT EXISTS expire_mode VARCHAR(32) NOT NULL DEFAULT 'first_login'; -- first_login, fixed_date, never
ALTER TABLE user_groups ADD COLUMN IF NOT EXISTS traffic_mode VARCHAR(32) NOT NULL DEFAULT 'unlimited'; -- unlimited, total, monthly, monthly_and_total
ALTER TABLE user_groups ADD COLUMN IF NOT EXISTS monthly_traffic_bytes BIGINT NOT NULL DEFAULT 0;
ALTER TABLE user_groups ADD COLUMN IF NOT EXISTS total_traffic_bytes BIGINT NOT NULL DEFAULT 0;
ALTER TABLE user_groups ADD COLUMN IF NOT EXISTS time_limit_seconds BIGINT NOT NULL DEFAULT 0;
ALTER TABLE user_groups ADD COLUMN IF NOT EXISTS download_kbps INTEGER NOT NULL DEFAULT 0;
ALTER TABLE user_groups ADD COLUMN IF NOT EXISTS upload_kbps INTEGER NOT NULL DEFAULT 0;
ALTER TABLE user_groups ADD COLUMN IF NOT EXISTS burst_download_kbps INTEGER NOT NULL DEFAULT 0;
ALTER TABLE user_groups ADD COLUMN IF NOT EXISTS burst_upload_kbps INTEGER NOT NULL DEFAULT 0;
ALTER TABLE user_groups ADD COLUMN IF NOT EXISTS price NUMERIC(14, 2) NOT NULL DEFAULT 0;
ALTER TABLE user_groups ADD COLUMN IF NOT EXISTS interim_interval_sec INTEGER NOT NULL DEFAULT 60;
ALTER TABLE user_groups ADD COLUMN IF NOT EXISTS rules_json JSONB NOT NULL DEFAULT '{}'::jsonb;

-- Users: Monthly traffic tracking, automatic reset anchor, lock reason, and legacy IBSng ID
ALTER TABLE users ADD COLUMN IF NOT EXISTS legacy_ibsng_id INTEGER;
ALTER TABLE users ADD COLUMN IF NOT EXISTS traffic_mode VARCHAR(32) NOT NULL DEFAULT 'inherit'; -- inherit, unlimited, total, monthly, monthly_and_total
ALTER TABLE users ADD COLUMN IF NOT EXISTS monthly_traffic_limit_bytes BIGINT NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN IF NOT EXISTS monthly_traffic_used_bytes BIGINT NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN IF NOT EXISTS monthly_reset_at TIMESTAMPTZ;
ALTER TABLE users ADD COLUMN IF NOT EXISTS rel_exp_value INTEGER;
ALTER TABLE users ADD COLUMN IF NOT EXISTS rel_exp_unit VARCHAR(16) NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN IF NOT EXISTS lock_reason TEXT NOT NULL DEFAULT '';

-- Admins & RAS & IP Pools legacy ID tracking
ALTER TABLE admins ADD COLUMN IF NOT EXISTS legacy_ibsng_id INTEGER;
ALTER TABLE admins ADD COLUMN IF NOT EXISTS comment TEXT NOT NULL DEFAULT '';
ALTER TABLE ras_devices ADD COLUMN IF NOT EXISTS legacy_ibsng_id INTEGER;
ALTER TABLE ip_pools ADD COLUMN IF NOT EXISTS legacy_ibsng_id INTEGER;
ALTER TABLE charge_plans ADD COLUMN IF NOT EXISTS legacy_ibsng_id INTEGER;

-- IBSng "Add User Saves" (Batch User Creation Records)
CREATE TABLE IF NOT EXISTS add_user_saves (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_ibsng_id INTEGER,
    admin_id        UUID REFERENCES admins(id) ON DELETE SET NULL,
    admin_username  VARCHAR(64) NOT NULL DEFAULT 'admin',
    group_id        UUID REFERENCES user_groups(id) ON DELETE SET NULL,
    group_name      VARCHAR(128) NOT NULL DEFAULT '',
    user_count      INTEGER NOT NULL DEFAULT 0,
    comment         TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS add_user_save_details (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    save_id         UUID NOT NULL REFERENCES add_user_saves(id) ON DELETE CASCADE,
    user_id         UUID REFERENCES users(id) ON DELETE SET NULL,
    username        VARCHAR(128) NOT NULL,
    password_plain  TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_save_details_save_id ON add_user_save_details (save_id);

-- IBSng Deposit Change Logs (Admin/Reseller wallet history)
CREATE TABLE IF NOT EXISTS deposit_logs (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    admin_id        UUID REFERENCES admins(id) ON DELETE SET NULL,
    admin_username  VARCHAR(64) NOT NULL DEFAULT '',
    actor_username  VARCHAR(64) NOT NULL DEFAULT 'system',
    action          VARCHAR(64) NOT NULL DEFAULT 'change_deposit',
    delta_deposit   NUMERIC(14, 2) NOT NULL DEFAULT 0,
    balance_after   NUMERIC(14, 2) NOT NULL DEFAULT 0,
    comment         TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_deposit_logs_created ON deposit_logs (created_at DESC);

-- Seed default IBSng-style duration & traffic groups if none exist yet
INSERT INTO user_groups (
    name, duration_value, duration_unit, expire_mode, traffic_mode,
    monthly_traffic_bytes, total_traffic_bytes, download_kbps, upload_kbps,
    simultaneous_use, price, description
)
SELECT * FROM (VALUES
    ('1-Month-Unlimited',   1,  'months', 'first_login', 'unlimited', 0::bigint,                     0::bigint,                      20480, 10240, 2, 120000::numeric, 'گروه ۱ ماهه حجم نامحدود (شروع از اولین اتصال)'),
    ('3-Month-Unlimited',   3,  'months', 'first_login', 'unlimited', 0::bigint,                     0::bigint,                      20480, 10240, 2, 320000::numeric, 'گروه ۳ ماهه حجم نامحدود (شروع از اولین اتصال)'),
    ('6-Month-Unlimited',   6,  'months', 'first_login', 'unlimited', 0::bigint,                     0::bigint,                      30720, 15360, 2, 590000::numeric, 'گروه ۶ ماهه حجم نامحدود (شروع از اولین اتصال)'),
    ('12-Month-Unlimited',  12, 'months', 'first_login', 'unlimited', 0::bigint,                     0::bigint,                      51200, 25600, 3, 990000::numeric, 'گروه ۱۲ ماهه (یکساله) حجم نامحدود'),
    ('1-Month-50GB',        1,  'months', 'first_login', 'total',     0::bigint,                     53687091200::bigint,            20480, 10240, 2, 95000::numeric,  'گروه ۱ ماهه ۵۰ گیگابایت ترافیک کل'),
    ('3-Month-50GB-Monthly',3,  'months', 'first_login', 'monthly',   53687091200::bigint,           0::bigint,                      20480, 10240, 2, 260000::numeric, 'گروه ۳ ماهه — هر ماه ۵۰ گیگابایت (ریست خودکار ماهانه)'),
    ('6-Month-100GB-Monthly',6, 'months', 'first_login', 'monthly',   107374182400::bigint,          0::bigint,                      30720, 15360, 2, 490000::numeric, 'گروه ۶ ماهه — هر ماه ۱۰۰ گیگابایت (ریست خودکار ماهانه)'),
    ('12-Month-100GB-Monthly',12,'months','first_login', 'monthly',   107374182400::bigint,          0::bigint,                      51200, 25600, 3, 890000::numeric, 'گروه ۱۲ ماهه — هر ماه ۱۰۰ گیگابایت (ریست خودکار ماهانه)')
) AS v(name, duration_value, duration_unit, expire_mode, traffic_mode, monthly_traffic_bytes, total_traffic_bytes, download_kbps, upload_kbps, simultaneous_use, price, description)
WHERE NOT EXISTS (SELECT 1 FROM user_groups WHERE user_groups.name = v.name);
