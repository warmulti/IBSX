-- IBS-Next Migration 003: Full Reseller Panel (Credit/Discount/Scoping) + Sanaei 3X-UI Panel Integration

-- 1. Reseller credit policy columns on admins
ALTER TABLE admins ADD COLUMN IF NOT EXISTS discount_percent NUMERIC(5, 2) NOT NULL DEFAULT 0;
ALTER TABLE admins ADD COLUMN IF NOT EXISTS max_users INTEGER NOT NULL DEFAULT 0; -- 0 = unlimited
ALTER TABLE admins ADD COLUMN IF NOT EXISTS allowed_group_ids JSONB NOT NULL DEFAULT '[]'::jsonb;

-- 2. Sanaei 3X-UI Panels Registry (supports multiple 3X-UI servers)
CREATE TABLE IF NOT EXISTS xui_panels (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name            VARCHAR(128) NOT NULL UNIQUE,
    base_url        TEXT NOT NULL,          -- e.g. https://sub.domain.com:2053/panelpath
    username        VARCHAR(128) NOT NULL,
    password        TEXT NOT NULL,
    public_host     VARCHAR(255) NOT NULL DEFAULT '', -- Host/domain used in vless:// links
    sub_base_url    TEXT NOT NULL DEFAULT '',         -- Optional subscription URL base e.g. https://sub.domain.com:2096/sub
    insecure_tls    BOOLEAN NOT NULL DEFAULT TRUE,
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    sync_interval_sec INTEGER NOT NULL DEFAULT 60,
    last_sync_at    TIMESTAMPTZ,
    last_status     TEXT NOT NULL DEFAULT '',
    description     TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 3. Optional 3X-UI default binding on User Groups (auto-provisions 3X-UI client when creating a user in this group)
ALTER TABLE user_groups ADD COLUMN IF NOT EXISTS xui_panel_id UUID REFERENCES xui_panels(id) ON DELETE SET NULL;
ALTER TABLE user_groups ADD COLUMN IF NOT EXISTS xui_inbound_id INTEGER NOT NULL DEFAULT 0;

-- 4. 3X-UI Client binding & synced usage tracking on Users
ALTER TABLE users ADD COLUMN IF NOT EXISTS xui_panel_id UUID REFERENCES xui_panels(id) ON DELETE SET NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS xui_inbound_id INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN IF NOT EXISTS xui_client_uuid VARCHAR(128) NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN IF NOT EXISTS xui_sub_id VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN IF NOT EXISTS xui_email VARCHAR(128) NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN IF NOT EXISTS xui_share_link TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN IF NOT EXISTS xui_sub_url TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN IF NOT EXISTS xui_last_synced_bytes BIGINT NOT NULL DEFAULT 0;

CREATE INDEX IF NOT EXISTS idx_users_xui_panel ON users (xui_panel_id) WHERE xui_panel_id IS NOT NULL;
