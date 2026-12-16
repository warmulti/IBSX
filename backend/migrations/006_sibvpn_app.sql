-- IBS-Next Migration 006: Web-Managed SibVPN Mobile App Settings & Automatic Crypto Orders (NOWPayments / CoinPayments)

CREATE TABLE IF NOT EXISTS sibvpn_settings (
    id                       INTEGER PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    enabled                  BOOLEAN NOT NULL DEFAULT FALSE,
    public_api_url           TEXT NOT NULL DEFAULT '',
    allow_registration       BOOLEAN NOT NULL DEFAULT TRUE,
    trial_enabled            BOOLEAN NOT NULL DEFAULT FALSE,
    trial_group_id           TEXT NOT NULL DEFAULT '',
    card_number              TEXT NOT NULL DEFAULT '',
    card_holder              TEXT NOT NULL DEFAULT '',
    support_telegram         TEXT NOT NULL DEFAULT '',
    usd_rate_toman           DOUBLE PRECISION NOT NULL DEFAULT 65000,
    nowpayments_enabled      BOOLEAN NOT NULL DEFAULT FALSE,
    nowpayments_api_key      TEXT NOT NULL DEFAULT '',
    nowpayments_ipn_secret   TEXT NOT NULL DEFAULT '',
    nowpayments_sandbox      BOOLEAN NOT NULL DEFAULT FALSE,
    coinpayments_enabled     BOOLEAN NOT NULL DEFAULT FALSE,
    coinpayments_public_key  TEXT NOT NULL DEFAULT '',
    coinpayments_private_key TEXT NOT NULL DEFAULT '',
    coinpayments_merchant_id TEXT NOT NULL DEFAULT '',
    coinpayments_ipn_secret  TEXT NOT NULL DEFAULT '',
    coinpayments_currency    VARCHAR(32) NOT NULL DEFAULT 'USDT.TRC20',
    updated_at               TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO sibvpn_settings (id) VALUES (1) ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS sibvpn_orders (
    id            UUID PRIMARY KEY,
    user_id       TEXT NOT NULL,
    username      VARCHAR(128) NOT NULL,
    group_id      TEXT NOT NULL,
    group_name    VARCHAR(128) NOT NULL,
    amount_toman  DOUBLE PRECISION NOT NULL DEFAULT 0,
    amount_usd    DOUBLE PRECISION NOT NULL DEFAULT 0,
    provider      VARCHAR(32) NOT NULL,
    external_id   TEXT NOT NULL DEFAULT '',
    pay_url       TEXT NOT NULL DEFAULT '',
    status        VARCHAR(32) NOT NULL DEFAULT 'pending',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    paid_at       TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_sibvpn_orders_username ON sibvpn_orders (username);
CREATE INDEX IF NOT EXISTS idx_sibvpn_orders_created ON sibvpn_orders (created_at DESC);
