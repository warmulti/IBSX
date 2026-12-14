-- IBS-Next Migration 005: Sanaei 3X-UI API Key (Bearer Token) Authentication Support
ALTER TABLE xui_panels ADD COLUMN IF NOT EXISTS api_key TEXT NOT NULL DEFAULT '';
