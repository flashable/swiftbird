package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	AppEnv                string
	HTTPAddr              string
	CORSAllowOrigins      []string
	DBDriver              string
	DatabaseURL           string
	SQLitePath            string
	AllowSQLiteInProd     bool
	AdminDistDir          string
	AdminLoopbackOnly     bool
	AgentDistDir          string
	RedisAddr             string
	RedisPassword         string
	RedisDB               int
	JWTSecret             string
	NodeAgentSharedSecret string
	ConfigSigningSeedHex  string
	SeedAdminEmail        string
	SeedAdminPassword     string
	GuestTrialHours             int
	GuestTrialTrafficGB         int
	GuestTrialMaxDevices        int
	AffiliateHoldDays           int
	AffiliateEnableL2           bool
	AffiliateMinWithdrawalCents int64
	InviteRewardDays            int
	InviteRewardBoth            bool
	DefaultPlanCurrency         string
}

func Load() (*Config, error) {
	cfg := &Config{
		AppEnv:                getEnv("APP_ENV", "development"),
		HTTPAddr:              getEnv("HTTP_ADDR", ":8088"),
		CORSAllowOrigins:      splitCSV(getEnv("CORS_ALLOW_ORIGINS", "http://localhost:5173,http://localhost:5174,http://localhost:3000,http://127.0.0.1:5173,http://127.0.0.1:5174,http://127.0.0.1:3000")),
		DBDriver:              strings.ToLower(getEnv("DB_DRIVER", "sqlite")),
		DatabaseURL:           getEnv("DATABASE_URL", "postgres://swiftbird:swiftbird_dev_pass@127.0.0.1:5432/swiftbird?sslmode=disable"),
		SQLitePath:            getEnv("SQLITE_PATH", "./tmp/swiftbird_dev.db"),
		AllowSQLiteInProd:     strings.EqualFold(getEnv("ALLOW_SQLITE_IN_PROD", "false"), "true"),
		AdminDistDir:          strings.TrimSpace(os.Getenv("ADMIN_DIST_DIR")),
		AdminLoopbackOnly:     strings.EqualFold(getEnv("ADMIN_LOOPBACK_ONLY", "false"), "true"),
		AgentDistDir:          strings.TrimSpace(os.Getenv("AGENT_DIST_DIR")),
		RedisAddr:             strings.TrimSpace(os.Getenv("REDIS_ADDR")),
		RedisPassword:         os.Getenv("REDIS_PASSWORD"),
		RedisDB:               getEnvInt("REDIS_DB", 0),
		JWTSecret:             getEnv("JWT_SECRET", "dev-only-change-me-in-production-32bytes-min"),
		NodeAgentSharedSecret: getEnv("NODE_AGENT_SHARED_SECRET", "dev-only-node-agent-secret-change-me"),
		ConfigSigningSeedHex:  strings.TrimSpace(os.Getenv("CONFIG_SIGNING_SEED_HEX")),
		SeedAdminEmail:        getEnv("SEED_ADMIN_EMAIL", "admin@swiftbird.local"),
		SeedAdminPassword:     getEnv("SEED_ADMIN_PASSWORD", "Admin@123456"),
		GuestTrialHours:             getEnvInt("GUEST_TRIAL_HOURS", 87600),
		GuestTrialTrafficGB:         getEnvInt("GUEST_TRIAL_TRAFFIC_GB", 3),
		GuestTrialMaxDevices:        getEnvInt("GUEST_TRIAL_MAX_DEVICES", 2),
		AffiliateHoldDays:           getEnvInt("AFFILIATE_HOLD_DAYS", 35),
		AffiliateEnableL2:           strings.EqualFold(getEnv("AFFILIATE_ENABLE_L2", "false"), "true"),
		AffiliateMinWithdrawalCents: int64(getEnvInt("AFFILIATE_MIN_WITHDRAWAL_CENTS", 5000)),
		InviteRewardDays:            getEnvInt("INVITE_REWARD_DAYS", 15),
		InviteRewardBoth:            !strings.EqualFold(getEnv("INVITE_REWARD_BOTH", "true"), "false"),
		DefaultPlanCurrency:         strings.ToUpper(getEnv("DEFAULT_PLAN_CURRENCY", "CNY")),
	}

	if cfg.AppEnv == "production" {
		if len(cfg.JWTSecret) < 32 || strings.Contains(cfg.JWTSecret, "dev-only") {
			return nil, fmt.Errorf("production requires a strong JWT_SECRET (>=32 chars)")
		}
		if len(cfg.NodeAgentSharedSecret) < 24 || strings.Contains(cfg.NodeAgentSharedSecret, "dev-only") {
			return nil, fmt.Errorf("production requires a strong NODE_AGENT_SHARED_SECRET")
		}
		if cfg.DBDriver != "postgres" && !(cfg.DBDriver == "sqlite" && cfg.AllowSQLiteInProd) {
			return nil, fmt.Errorf("production requires DB_DRIVER=postgres (or set ALLOW_SQLITE_IN_PROD=true for lightweight single-node deployment)")
		}
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return v
}

func splitCSV(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
