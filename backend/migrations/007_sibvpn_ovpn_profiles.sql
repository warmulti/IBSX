-- IBS-Next Migration 007: Web-Managed OpenVPN (.ovpn) Server Profiles for SibVPN App

CREATE TABLE IF NOT EXISTS sibvpn_ovpn_profiles (
    id          UUID PRIMARY KEY,
    name        VARCHAR(128) NOT NULL,
    location    VARCHAR(128) NOT NULL DEFAULT '',
    host        VARCHAR(255) NOT NULL DEFAULT '',
    port        INTEGER NOT NULL DEFAULT 1194,
    transport   VARCHAR(32) NOT NULL DEFAULT 'udp',
    config_text TEXT NOT NULL,
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_sibvpn_ovpn_active ON sibvpn_ovpn_profiles (is_active, created_at DESC);
