package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// SibVPNAppConfig configures the optional SibVPN mobile client API module.
type SibVPNAppConfig struct {
	Enabled         bool
	CardNumber      string
	CardHolder      string
	CryptoUSDTTRC20 string
	CryptoTON       string
	CryptoTRX       string
	SupportTelegram string
}

type Config struct {
	StorageMode            string // "postgres" or "memory"
	DatabaseURL            string
	RedisAddr              string
	RedisPassword          string
	APIListenAddr          string
	RadiusAuthAddr         string
	RadiusAcctAddr         string
	SessionWatcherInterval time.Duration
	StaleSessionTimeout    time.Duration
	JWTSecret              string
	DefaultAdminUser       string
	DefaultAdminPass       string
	CORSOrigins            []string
	SibVPN                 SibVPNAppConfig
}

func Load() Config {
	watcherSec := envInt("SESSION_WATCHER_INTERVAL_SEC", 10)
	staleSec := envInt("STALE_SESSION_TIMEOUT_SEC", 600)

	originsRaw := envStr("CORS_ORIGINS", "http://localhost:3000,http://127.0.0.1:3000")
	var origins []string
	for _, o := range strings.Split(originsRaw, ",") {
		o = strings.TrimSpace(o)
		if o != "" {
			origins = append(origins, o)
		}
	}

	return Config{
		StorageMode:            envStr("STORAGE_MODE", "memory"),
		DatabaseURL:            envStr("DATABASE_URL", "postgres://ibsnext:ibsnext_secret@localhost:5432/ibsnext?sslmode=disable"),
		RedisAddr:              envStr("REDIS_ADDR", ""),
		RedisPassword:          envStr("REDIS_PASSWORD", ""),
		APIListenAddr:          envStr("API_LISTEN_ADDR", ":8080"),
		RadiusAuthAddr:         envStr("RADIUS_AUTH_ADDR", ":1812"),
		RadiusAcctAddr:         envStr("RADIUS_ACCT_ADDR", ":1813"),
		SessionWatcherInterval: time.Duration(watcherSec) * time.Second,
		StaleSessionTimeout:    time.Duration(staleSec) * time.Second,
		JWTSecret:              envStr("JWT_SECRET", "ibs-next-dev-secret-change-in-production-32chars"),
		DefaultAdminUser:       envStr("DEFAULT_ADMIN_USER", "admin"),
		DefaultAdminPass:       envStr("DEFAULT_ADMIN_PASS", "admin123"),
		CORSOrigins:            origins,
		SibVPN: SibVPNAppConfig{
			Enabled:         envBool("ENABLE_SIBVPN_API", false),
			CardNumber:      envStr("SIBVPN_CARD_NUMBER", ""),
			CardHolder:      envStr("SIBVPN_CARD_HOLDER", ""),
			CryptoUSDTTRC20: envStr("SIBVPN_CRYPTO_USDT_TRC20", ""),
			CryptoTON:       envStr("SIBVPN_CRYPTO_TON", ""),
			CryptoTRX:       envStr("SIBVPN_CRYPTO_TRX", ""),
			SupportTelegram: envStr("SIBVPN_SUPPORT_TELEGRAM", ""),
		},
	}
}

func envStr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	switch v {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}
