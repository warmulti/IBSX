-- IBS-Next Migration 008: Outbound Proxy & Custom Reverse-Proxy Base URL for Crypto Gateways (Iran/Restricted Network Support)

ALTER TABLE sibvpn_settings
    ADD COLUMN IF NOT EXISTS crypto_proxy_url TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS nowpayments_base_url TEXT NOT NULL DEFAULT '';
