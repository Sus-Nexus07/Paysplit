package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Config holds all runtime configuration loaded from environment variables.
// Secrets are never hardcoded or logged.
type Config struct {
	Port              string
	AppEnv            string
	LogLevel          string
	Debug             bool
	FrontendOrigin    string
	AllowedOrigins    []string
	TrustedProxy      bool
	TrustedProxyCount int

	SupabaseURL            string
	SupabaseAnonKey        string
	SupabaseServiceRoleKey string
	SupabaseJWTSecret      string
	DatabaseURL            string

	VerifiedSingleTxLimitKobo   int64
	UnverifiedSingleTxLimitKobo int64
	RateLimitPerIPPerMin        int
	RateLimitPerUserPerMin      int

	DojahBaseURL    string
	DojahAppID      string
	DojahPrivateKey string

	HePaidBaseURL       string
	HePaidAPIKey        string
	HePaidSecretKey     string
	HePaidWebhookSecret string

	SweepSecret            string
	PollingIntervalSeconds int

	SMTPHost      string
	SMTPPort      int
	SMTPUsername  string
	SMTPPassword  string
	SMTPFromEmail string
	SMTPFromName  string
}

// Load reads configuration from environment variables with safe defaults for local development.
func Load() (Config, error) {
	smtpPort := 587
	if rawPort := strings.TrimSpace(os.Getenv("SMTP_PORT")); rawPort != "" {
		parsed, err := strconv.Atoi(rawPort)
		if err != nil || parsed <= 0 || parsed > 65535 {
			return Config{}, fmt.Errorf("invalid SMTP_PORT: %q", rawPort)
		}
		smtpPort = parsed
	}

	appEnv := strings.ToLower(getEnvOrDefault("APP_ENV", "development"))
	frontendOrigin := getEnvOrDefault("FRONTEND_ORIGIN", "http://localhost:5173")
	allowedOrigins := parseOrigins(os.Getenv("CORS_ALLOWED_ORIGINS"), frontendOrigin)

	debug := strings.EqualFold(strings.TrimSpace(os.Getenv("DEBUG")), "true")
	if appEnv == "production" {
		debug = false
	}

	verifiedLimit, err := parsePositiveOrZeroInt64("VERIFIED_SINGLE_TX_LIMIT_KOBO", 500_000_000)
	if err != nil {
		return Config{}, err
	}
	unverifiedLimit, err := parsePositiveOrZeroInt64("UNVERIFIED_SINGLE_TX_LIMIT_KOBO", 0)
	if err != nil {
		return Config{}, err
	}
	ipRateLimit, err := parsePositiveInt("RATE_LIMIT_PER_IP_PER_MIN", 60)
	if err != nil {
		return Config{}, err
	}
	userRateLimit, err := parsePositiveInt("RATE_LIMIT_PER_USER_PER_MIN", 30)
	if err != nil {
		return Config{}, err
	}

	trustedProxy := strings.EqualFold(strings.TrimSpace(os.Getenv("TRUSTED_PROXY")), "true")
	trustedProxyCount64, err := parsePositiveOrZeroInt64("TRUSTED_PROXY_COUNT", 0)
	if err != nil {
		return Config{}, err
	}
	trustedProxyCount := int(trustedProxyCount64)
	if trustedProxy && trustedProxyCount == 0 && strings.TrimSpace(os.Getenv("TRUSTED_PROXY_COUNT")) == "" {
		trustedProxyCount = 1
	}

	pollingInterval, err := parsePositiveInt("POLLING_INTERVAL_SECONDS", 60)
	if err != nil {
		return Config{}, err
	}

	cfg := Config{
		Port:                        getEnvOrDefault("PORT", "8080"),
		AppEnv:                      appEnv,
		LogLevel:                    getEnvOrDefault("LOG_LEVEL", "info"),
		Debug:                       debug,
		FrontendOrigin:              frontendOrigin,
		AllowedOrigins:              allowedOrigins,
		TrustedProxy:                trustedProxy,
		TrustedProxyCount:           trustedProxyCount,
		SupabaseURL:                 strings.TrimSpace(os.Getenv("SUPABASE_URL")),
		SupabaseAnonKey:             strings.TrimSpace(os.Getenv("SUPABASE_ANON_KEY")),
		SupabaseServiceRoleKey:      strings.TrimSpace(os.Getenv("SUPABASE_SERVICE_ROLE_KEY")),
		SupabaseJWTSecret:           strings.TrimSpace(os.Getenv("SUPABASE_JWT_SECRET")),
		DatabaseURL:                 strings.TrimSpace(os.Getenv("DATABASE_URL")),
		VerifiedSingleTxLimitKobo:   verifiedLimit,
		UnverifiedSingleTxLimitKobo: unverifiedLimit,
		RateLimitPerIPPerMin:        ipRateLimit,
		RateLimitPerUserPerMin:      userRateLimit,

		DojahBaseURL:    getEnvOrDefault("DOJAH_BASE_URL", "https://sandbox.dojah.io"),
		DojahAppID:      strings.TrimSpace(os.Getenv("DOJAH_APP_ID")),
		DojahPrivateKey: strings.TrimSpace(os.Getenv("DOJAH_PRIVATE_KEY")),

		HePaidBaseURL:          strings.TrimSpace(os.Getenv("HEPAID_BASE_URL")),
		HePaidAPIKey:           strings.TrimSpace(os.Getenv("HEPAID_API_KEY")),
		HePaidSecretKey:        strings.TrimSpace(os.Getenv("HEPAID_SECRET_KEY")),
		HePaidWebhookSecret:    strings.TrimSpace(os.Getenv("HEPAID_WEBHOOK_SECRET")),
		SweepSecret:            strings.TrimSpace(os.Getenv("SWEEP_SECRET")),
		PollingIntervalSeconds: pollingInterval,

		SMTPHost:      getEnvOrDefault("SMTP_HOST", "smtp.zeptomail.com"),
		SMTPPort:      smtpPort,
		SMTPUsername:  strings.TrimSpace(os.Getenv("SMTP_USERNAME")),
		SMTPPassword:  strings.TrimSpace(os.Getenv("SMTP_PASSWORD")),
		SMTPFromEmail: strings.TrimSpace(os.Getenv("SMTP_FROM_EMAIL")),
		SMTPFromName:  getEnvOrDefault("SMTP_FROM_NAME", "PaySplit"),
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

// Validate enforces fail-fast configuration invariants, especially in production.
func (c Config) Validate() error {
	for _, origin := range c.AllowedOrigins {
		if origin == "*" {
			return fmt.Errorf("wildcard CORS origin '*' is not permitted")
		}
	}
	if c.AppEnv == "production" {
		if c.Debug {
			return fmt.Errorf("debug mode must be off in production")
		}
		if c.DatabaseURL == "" {
			return fmt.Errorf("DATABASE_URL is required in production")
		}
		if c.SupabaseJWTSecret == "" && c.SupabaseURL == "" {
			return fmt.Errorf("SUPABASE_JWT_SECRET or SUPABASE_URL is required in production")
		}
		if len(c.AllowedOrigins) == 0 {
			return fmt.Errorf("FRONTEND_ORIGIN or CORS_ALLOWED_ORIGINS is required in production")
		}
		if c.HePaidBaseURL == "" {
			return fmt.Errorf("HEPAID_BASE_URL is required in production")
		}
		if c.HePaidSecretKey == "" {
			return fmt.Errorf("HEPAID_SECRET_KEY is required in production")
		}
		if c.SweepSecret == "" {
			return fmt.Errorf("SWEEP_SECRET is required in production")
		}
	}
	return nil
}

func parseOrigins(rawList, fallback string) []string {
	src := strings.TrimSpace(rawList)
	if src == "" {
		src = strings.TrimSpace(fallback)
	}
	if src == "" {
		return nil
	}
	parts := strings.Split(src, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func parsePositiveOrZeroInt64(key string, fallback int64) (int64, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	val, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || val < 0 {
		return 0, fmt.Errorf("invalid %s: %q", key, raw)
	}
	return val, nil
}

func parsePositiveInt(key string, fallback int) (int, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	val, err := strconv.Atoi(raw)
	if err != nil || val <= 0 {
		return 0, fmt.Errorf("invalid %s: %q", key, raw)
	}
	return val, nil
}

func getEnvOrDefault(key, fallback string) string {
	if val := strings.TrimSpace(os.Getenv(key)); val != "" {
		return val
	}
	return fallback
}
