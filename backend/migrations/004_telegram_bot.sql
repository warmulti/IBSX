-- IBS-Next Migration 004: Native Telegram Bot Settings & Telegram Chat ID Bindings

ALTER TABLE admins ADD COLUMN IF NOT EXISTS telegram_chat_id BIGINT;
ALTER TABLE users ADD COLUMN IF NOT EXISTS telegram_chat_id BIGINT;
CREATE INDEX IF NOT EXISTS idx_admins_tg_chat ON admins (telegram_chat_id) WHERE telegram_chat_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_users_tg_chat ON users (telegram_chat_id) WHERE telegram_chat_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS bot_settings (
    id                  INTEGER PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    enabled             BOOLEAN NOT NULL DEFAULT FALSE,
    bot_token           TEXT NOT NULL DEFAULT '',
    api_base_url        TEXT NOT NULL DEFAULT 'https://api.telegram.org', -- Supports custom Cloudflare Worker mirror for Iran VPS
    proxy_url           TEXT NOT NULL DEFAULT '',                         -- Optional http:// or socks5:// proxy
    admin_chat_ids      JSONB NOT NULL DEFAULT '[]'::jsonb,
    welcome_message     TEXT NOT NULL DEFAULT 'به ربات مدیریت و فروش سرویس خوش آمدید.',
    support_contact     TEXT NOT NULL DEFAULT '',
    payment_card_info   TEXT NOT NULL DEFAULT '',
    username_prefix     VARCHAR(32) NOT NULL DEFAULT 'vpn',
    username_mode       VARCHAR(32) NOT NULL DEFAULT 'random_digits',
    username_length     INTEGER NOT NULL DEFAULT 6,
    password_mode       VARCHAR(32) NOT NULL DEFAULT 'random_digits',
    password_length     INTEGER NOT NULL DEFAULT 6,
    bot_username        VARCHAR(128) NOT NULL DEFAULT '',
    last_status         TEXT NOT NULL DEFAULT 'stopped',
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO bot_settings (id) VALUES (1) ON CONFLICT (id) DO NOTHING;
