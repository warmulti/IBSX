-- IBS-Next Core Database Schema (PostgreSQL 16+)
-- Covers IBSng-equivalent Users, Groups (with attribute inheritance), Charge Plans,
-- Universal RAS/NAS + Custom VSA Dictionaries, IP Pools, Online Sessions, CDRs,
-- Auth Logs, Credit Logs, Resellers/Admins (RBAC), and Audit Logs.

CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- 1. Admins & Resellers (Hierarchical RBAC)
CREATE TABLE IF NOT EXISTS admins (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username        VARCHAR(64) NOT NULL UNIQUE,
    password_hash   TEXT NOT NULL,
    full_name       VARCHAR(128) NOT NULL DEFAULT '',
    role            VARCHAR(32) NOT NULL DEFAULT 'reseller', -- superadmin, admin, reseller, operator
    parent_id       UUID REFERENCES admins(id) ON DELETE SET NULL,
    deposit_balance NUMERIC(14, 2) NOT NULL DEFAULT 0,
    deposit_limit   NUMERIC(14, 2) NOT NULL DEFAULT 0,
    permissions     JSONB NOT NULL DEFAULT '[]'::jsonb,
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2. Custom VSA Dictionaries (Universal RAS Support)
CREATE TABLE IF NOT EXISTS v_dictionaries (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    vendor_name     VARCHAR(64) NOT NULL,
    vendor_id       INTEGER NOT NULL,
    attr_name       VARCHAR(128) NOT NULL,
    attr_id         INTEGER NOT NULL,
    data_type       VARCHAR(32) NOT NULL, -- string, integer, ipaddr, octets, integer64
    description     TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (vendor_id, attr_id),
    UNIQUE (vendor_name, attr_name)
);

-- 3. RAS / NAS Registry (MikroTik, Cisco, Juniper, Huawei, OpenVPN, Ocserv, WireGuard, Generic)
CREATE TABLE IF NOT EXISTS ras_devices (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name                VARCHAR(128) NOT NULL UNIQUE,
    ip_address          INET NOT NULL,
    nas_identifier      VARCHAR(128) NOT NULL DEFAULT '',
    vendor              VARCHAR(64) NOT NULL DEFAULT 'mikrotik', -- mikrotik, cisco, juniper, huawei, accel_ppp, coovachilli, openvpn, ocserv, wireguard, generic
    radius_secret       TEXT NOT NULL,
    coa_port            INTEGER NOT NULL DEFAULT 3799,
    coa_enabled         BOOLEAN NOT NULL DEFAULT TRUE,
    api_host            VARCHAR(255) NOT NULL DEFAULT '',
    api_port            INTEGER NOT NULL DEFAULT 8728,
    api_use_tls         BOOLEAN NOT NULL DEFAULT FALSE,
    api_username        VARCHAR(128) NOT NULL DEFAULT '',
    api_password        TEXT NOT NULL DEFAULT '',
    snmp_community      VARCHAR(128) NOT NULL DEFAULT '',
    custom_attributes   JSONB NOT NULL DEFAULT '{}'::jsonb,
    description         TEXT NOT NULL DEFAULT '',
    is_active           BOOLEAN NOT NULL DEFAULT TRUE,
    last_seen_at        TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_ras_ip ON ras_devices (ip_address);

-- 4. IP Pools
CREATE TABLE IF NOT EXISTS ip_pools (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name            VARCHAR(128) NOT NULL UNIQUE,
    start_ip        INET NOT NULL,
    end_ip          INET NOT NULL,
    gateway         INET,
    dns_primary     INET,
    dns_secondary   INET,
    ras_pool_name   VARCHAR(128) NOT NULL DEFAULT '', -- Optional Framed-Pool name on RAS
    description     TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 5. Charge Plans (Internet / VPN / Hybrid Rules)
CREATE TABLE IF NOT EXISTS charge_plans (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name                    VARCHAR(128) NOT NULL UNIQUE,
    plan_type               VARCHAR(32) NOT NULL DEFAULT 'hybrid', -- volume, time, unlimited, hybrid, credit
    price                   NUMERIC(14, 2) NOT NULL DEFAULT 0,
    traffic_limit_bytes     BIGINT NOT NULL DEFAULT 0,   -- 0 = unlimited
    time_limit_seconds      BIGINT NOT NULL DEFAULT 0,   -- 0 = unlimited
    validity_days           INTEGER NOT NULL DEFAULT 30, -- relative days from first login or activation
    expire_mode             VARCHAR(32) NOT NULL DEFAULT 'first_login', -- first_login, fixed_date, never
    download_kbps           INTEGER NOT NULL DEFAULT 0,  -- 0 = unlimited
    upload_kbps             INTEGER NOT NULL DEFAULT 0,
    burst_download_kbps     INTEGER NOT NULL DEFAULT 0,
    burst_upload_kbps       INTEGER NOT NULL DEFAULT 0,
    burst_threshold_kbps    INTEGER NOT NULL DEFAULT 0,
    burst_time_sec          INTEGER NOT NULL DEFAULT 0,
    simultaneous_use        INTEGER NOT NULL DEFAULT 1,
    interim_interval_sec    INTEGER NOT NULL DEFAULT 60,
    -- Advanced IBSng rules (Night-free, FUP, Download/Upload multipliers, Allowed hours)
    rules_json              JSONB NOT NULL DEFAULT '{}'::jsonb,
    reply_attributes        JSONB NOT NULL DEFAULT '[]'::jsonb, -- Extra RADIUS Reply AVPs
    description             TEXT NOT NULL DEFAULT '',
    is_active               BOOLEAN NOT NULL DEFAULT TRUE,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 6. IBSng-Style Groups (Default profile inherited by Users)
CREATE TABLE IF NOT EXISTS user_groups (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name                VARCHAR(128) NOT NULL UNIQUE,
    charge_plan_id      UUID REFERENCES charge_plans(id) ON DELETE SET NULL,
    ip_pool_id          UUID REFERENCES ip_pools(id) ON DELETE SET NULL,
    owner_admin_id      UUID REFERENCES admins(id) ON DELETE SET NULL,
    simultaneous_use    INTEGER,
    allowed_ras_ids     JSONB NOT NULL DEFAULT '[]'::jsonb, -- empty = all RASes allowed
    allowed_protocols   JSONB NOT NULL DEFAULT '[]'::jsonb, -- e.g. ["l2tp","pptp","sstp","openvpn","ocserv","wireguard"]
    attributes          JSONB NOT NULL DEFAULT '{}'::jsonb, -- Group-level attribute overrides
    description         TEXT NOT NULL DEFAULT '',
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 7. Users (Subscribers with per-user overrides over Group defaults)
CREATE TABLE IF NOT EXISTS users (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username                VARCHAR(128) NOT NULL UNIQUE,
    password_plain          TEXT NOT NULL, -- Stored for CHAP / MS-CHAPv2 authentication (encrypt at rest in prod)
    full_name               VARCHAR(128) NOT NULL DEFAULT '',
    email                   VARCHAR(128) NOT NULL DEFAULT '',
    phone                   VARCHAR(64) NOT NULL DEFAULT '',
    group_id                UUID REFERENCES user_groups(id) ON DELETE SET NULL,
    charge_plan_id          UUID REFERENCES charge_plans(id) ON DELETE SET NULL,
    owner_admin_id          UUID REFERENCES admins(id) ON DELETE SET NULL,
    status                  VARCHAR(32) NOT NULL DEFAULT 'active', -- active, disabled, expired, locked
    credit_balance          NUMERIC(14, 2) NOT NULL DEFAULT 0,
    -- Quotas & Usage (64-bit counters for >4GB accuracy)
    traffic_limit_bytes     BIGINT NOT NULL DEFAULT 0, -- 0 = inherit or unlimited
    traffic_used_bytes      BIGINT NOT NULL DEFAULT 0,
    time_limit_seconds      BIGINT NOT NULL DEFAULT 0,
    time_used_seconds       BIGINT NOT NULL DEFAULT 0,
    first_login_at          TIMESTAMPTZ,
    expires_at              TIMESTAMPTZ,
    -- Per-user overrides (nullable = inherit from group/plan)
    simultaneous_use        INTEGER,
    download_kbps           INTEGER,
    upload_kbps             INTEGER,
    static_ip               INET,
    ip_pool_id              UUID REFERENCES ip_pools(id) ON DELETE SET NULL,
    mac_binding             VARCHAR(64) NOT NULL DEFAULT '', -- Calling-Station-Id lock
    allowed_ras_ids         JSONB,
    allowed_protocols       JSONB,
    custom_attributes       JSONB NOT NULL DEFAULT '{}'::jsonb,
    comment                 TEXT NOT NULL DEFAULT '',
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_users_username ON users (username);
CREATE INDEX IF NOT EXISTS idx_users_group ON users (group_id);
CREATE INDEX IF NOT EXISTS idx_users_owner ON users (owner_admin_id);
CREATE INDEX IF NOT EXISTS idx_users_status ON users (status);

-- 8. Active / Online Sessions (Backed by Redis for hot path, persisted in PG for durability)
CREATE TABLE IF NOT EXISTS active_sessions (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    acct_session_id     VARCHAR(128) NOT NULL,
    acct_unique_id      VARCHAR(128) NOT NULL UNIQUE,
    user_id             UUID REFERENCES users(id) ON DELETE CASCADE,
    username            VARCHAR(128) NOT NULL,
    ras_id              UUID REFERENCES ras_devices(id) ON DELETE SET NULL,
    ras_name            VARCHAR(128) NOT NULL DEFAULT '',
    nas_ip_address      INET NOT NULL,
    nas_port_id         VARCHAR(128) NOT NULL DEFAULT '',
    framed_ip_address   INET,
    calling_station_id  VARCHAR(128) NOT NULL DEFAULT '',
    called_station_id   VARCHAR(128) NOT NULL DEFAULT '',
    protocol            VARCHAR(32) NOT NULL DEFAULT 'ppp',
    started_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_update_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    session_time_sec    BIGINT NOT NULL DEFAULT 0,
    input_octets        BIGINT NOT NULL DEFAULT 0, -- Upload from user
    output_octets       BIGINT NOT NULL DEFAULT 0, -- Download to user
    current_rate_limit  VARCHAR(128) NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_active_sessions_user ON active_sessions (username);
CREATE INDEX IF NOT EXISTS idx_active_sessions_ras ON active_sessions (ras_id);

-- 9. Connection Logs (CDRs - Closed Sessions History)
CREATE TABLE IF NOT EXISTS connection_logs (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    acct_session_id     VARCHAR(128) NOT NULL,
    acct_unique_id      VARCHAR(128) NOT NULL,
    user_id             UUID REFERENCES users(id) ON DELETE SET NULL,
    username            VARCHAR(128) NOT NULL,
    ras_id              UUID REFERENCES ras_devices(id) ON DELETE SET NULL,
    ras_name            VARCHAR(128) NOT NULL DEFAULT '',
    nas_ip_address      INET,
    framed_ip_address   INET,
    calling_station_id  VARCHAR(128) NOT NULL DEFAULT '',
    protocol            VARCHAR(32) NOT NULL DEFAULT 'ppp',
    started_at          TIMESTAMPTZ NOT NULL,
    stopped_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    session_time_sec    BIGINT NOT NULL DEFAULT 0,
    input_octets        BIGINT NOT NULL DEFAULT 0,
    output_octets       BIGINT NOT NULL DEFAULT 0,
    terminate_cause     VARCHAR(64) NOT NULL DEFAULT '',
    credit_used         NUMERIC(14, 4) NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_conn_logs_username ON connection_logs (username, stopped_at DESC);
CREATE INDEX IF NOT EXISTS idx_conn_logs_stopped ON connection_logs (stopped_at DESC);

-- 10. Auth Logs (Accept / Reject Diagnostics like IBSng)
CREATE TABLE IF NOT EXISTS auth_logs (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username            VARCHAR(128) NOT NULL,
    ras_id              UUID REFERENCES ras_devices(id) ON DELETE SET NULL,
    ras_name            VARCHAR(128) NOT NULL DEFAULT '',
    nas_ip_address      INET,
    calling_station_id  VARCHAR(128) NOT NULL DEFAULT '',
    auth_method         VARCHAR(32) NOT NULL DEFAULT 'PAP',
    result              VARCHAR(16) NOT NULL, -- ACCEPT, REJECT
    reject_reason       TEXT NOT NULL DEFAULT '',
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_auth_logs_created ON auth_logs (created_at DESC);
CREATE INDEX IF NOT EXISTS idx_auth_logs_username ON auth_logs (username, created_at DESC);

-- 11. Credit & Audit Logs
CREATE TABLE IF NOT EXISTS credit_logs (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID REFERENCES users(id) ON DELETE SET NULL,
    username        VARCHAR(128) NOT NULL,
    admin_id        UUID REFERENCES admins(id) ON DELETE SET NULL,
    admin_username  VARCHAR(64) NOT NULL DEFAULT 'system',
    action          VARCHAR(64) NOT NULL, -- recharge, plan_assign, reset_usage, manual_adjust
    delta_credit    NUMERIC(14, 2) NOT NULL DEFAULT 0,
    delta_bytes     BIGINT NOT NULL DEFAULT 0,
    delta_seconds   BIGINT NOT NULL DEFAULT 0,
    comment         TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS audit_logs (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    admin_id        UUID REFERENCES admins(id) ON DELETE SET NULL,
    admin_username  VARCHAR(64) NOT NULL DEFAULT '',
    action          VARCHAR(64) NOT NULL,
    entity_type     VARCHAR(64) NOT NULL,
    entity_id       VARCHAR(128) NOT NULL DEFAULT '',
    details         JSONB NOT NULL DEFAULT '{}'::jsonb,
    ip_address      VARCHAR(64) NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_audit_logs_created ON audit_logs (created_at DESC);
