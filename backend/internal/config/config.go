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

	SupabaseURL string
	DatabaseURL string

	VerifiedSingleTxLimitKobo   int64
	UnverifiedSingleTxLimitKobo int64
	RateLimitPerIPPerMin        int
	RateLimitPerUserPerMin      int

	DojahBaseURL          string
	DojahAppID            string
	DojahPrivateKey       string
	EnableManualKYCReview bool

	HePaidBaseURL       string
	HePaidSecretKey     string
	HePaidWebhookSecret string

	PaymentProvider                 string
	MonnifyBaseURL                  string
	MonnifyAPIKey                   string
	MonnifySecretKey                string
	MonnifyContractCode             string
	MonnifySourceAccount            string
	MonnifyEnv                      string
	MonnifyWebhookAllowIP           []string
	EnableSimulatedPayins           bool
	AllowUnverifiedBeneficiaryNames bool

	SweepSecret            string
	PollingIntervalSeconds int
	RunMigrationsOnStart   bool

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
		DatabaseURL:                 strings.TrimSpace(os.Getenv("DATABASE_URL")),
		VerifiedSingleTxLimitKobo:   verifiedLimit,
		UnverifiedSingleTxLimitKobo: unverifiedLimit,
		RateLimitPerIPPerMin:        ipRateLimit,
		RateLimitPerUserPerMin:      userRateLimit,

		DojahBaseURL:          getEnvOrDefault("DOJAH_BASE_URL", "https://sandbox.dojah.io"),
		DojahAppID:            strings.TrimSpace(os.Getenv("DOJAH_APP_ID")),
		DojahPrivateKey:       strings.TrimSpace(os.Getenv("DOJAH_PRIVATE_KEY")),
		EnableManualKYCReview: strings.EqualFold(strings.TrimSpace(os.Getenv("ENABLE_MANUAL_KYC_REVIEW")), "true"),

		HePaidBaseURL:                   strings.TrimSpace(os.Getenv("HEPAID_BASE_URL")),
		HePaidSecretKey:                 strings.TrimSpace(os.Getenv("HEPAID_SECRET_KEY")),
		HePaidWebhookSecret:             strings.TrimSpace(os.Getenv("HEPAID_WEBHOOK_SECRET")),
		PaymentProvider:                 strings.ToLower(getEnvOrDefault("PAYMENT_PROVIDER", "monnify")),
		MonnifyBaseURL:                  strings.TrimSpace(os.Getenv("MONNIFY_BASE_URL")),
		MonnifyAPIKey:                   strings.TrimSpace(os.Getenv("MONNIFY_API_KEY")),
		MonnifySecretKey:                strings.TrimSpace(os.Getenv("MONNIFY_SECRET_KEY")),
		MonnifyContractCode:             strings.TrimSpace(os.Getenv("MONNIFY_CONTRACT_CODE")),
		MonnifySourceAccount:            strings.TrimSpace(os.Getenv("MONNIFY_SOURCE_ACCOUNT")),
		MonnifyEnv:                      strings.ToLower(getEnvOrDefault("MONNIFY_ENV", "sandbox")),
		MonnifyWebhookAllowIP:           parseOrigins(os.Getenv("MONNIFY_WEBHOOK_ALLOWED_IPS"), ""),
		EnableSimulatedPayins:           strings.EqualFold(strings.TrimSpace(os.Getenv("ENABLE_SIMULATED_PAYINS")), "true"),
		AllowUnverifiedBeneficiaryNames: strings.EqualFold(strings.TrimSpace(os.Getenv("ALLOW_UNVERIFIED_BENEFICIARY_NAMES")), "true"),
		SweepSecret:                     strings.TrimSpace(os.Getenv("SWEEP_SECRET")),
		PollingIntervalSeconds:          pollingInterval,
		RunMigrationsOnStart:            strings.EqualFold(strings.TrimSpace(os.Getenv("RUN_MIGRATIONS_ON_START")), "true"),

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
	if c.PaymentProvider != "monnify" && c.PaymentProvider != "hepaid" {
		return fmt.Errorf("PAYMENT_PROVIDER must be 'monnify' or 'hepaid', got %q", c.PaymentProvider)
	}
	if c.MonnifyEnv != "sandbox" && c.MonnifyEnv != "live" {
		return fmt.Errorf("MONNIFY_ENV must be 'sandbox' or 'live', got %q", c.MonnifyEnv)
	}
	if c.EnableSimulatedPayins && !c.IsPaymentProviderSandbox() {
		return fmt.Errorf("ENABLE_SIMULATED_PAYINS=true is only permitted when the payment provider is in sandbox mode")
	}
	if c.EnableManualKYCReview && !c.IsPaymentProviderSandbox() {
		return fmt.Errorf("ENABLE_MANUAL_KYC_REVIEW=true is only permitted when the payment provider is in sandbox mode")
	}
	if c.AllowUnverifiedBeneficiaryNames && !c.IsPaymentProviderSandbox() {
		return fmt.Errorf("ALLOW_UNVERIFIED_BENEFICIARY_NAMES=true is only permitted when the payment provider is in sandbox mode")
	}
	if c.AppEnv == "production" {
		if c.Debug {
			return fmt.Errorf("debug mode must be off in production")
		}
		if c.DatabaseURL == "" {
			return fmt.Errorf("DATABASE_URL is required in production")
		}
		if c.SupabaseURL == "" {
			return fmt.Errorf("SUPABASE_URL is required in production")
		}
		if len(c.AllowedOrigins) == 0 {
			return fmt.Errorf("FRONTEND_ORIGIN or CORS_ALLOWED_ORIGINS is required in production")
		}
		switch c.PaymentProvider {
		case "monnify":
			if c.MonnifyBaseURL == "" || c.MonnifyAPIKey == "" || c.MonnifySecretKey == "" || c.MonnifyContractCode == "" || c.MonnifySourceAccount == "" {
				return fmt.Errorf("MONNIFY_BASE_URL, MONNIFY_API_KEY, MONNIFY_SECRET_KEY, MONNIFY_CONTRACT_CODE, and MONNIFY_SOURCE_ACCOUNT are required in production when PAYMENT_PROVIDER=monnify")
			}
		case "hepaid":
			if c.HePaidBaseURL == "" || c.HePaidSecretKey == "" {
				return fmt.Errorf("HEPAID_BASE_URL and HEPAID_SECRET_KEY are required in production when PAYMENT_PROVIDER=hepaid")
			}
		}
		if c.SweepSecret == "" {
			return fmt.Errorf("SWEEP_SECRET is required in production")
		}
		if !c.EnableManualKYCReview && (c.DojahBaseURL == "" || c.DojahAppID == "" || c.DojahPrivateKey == "") {
			return fmt.Errorf("DOJAH_BASE_URL, DOJAH_APP_ID, and DOJAH_PRIVATE_KEY are required in production unless ENABLE_MANUAL_KYC_REVIEW=true")
		}
	}
	return nil
}

// IsPaymentProviderSandbox reports whether the selected payment provider is configured in sandbox mode.
func (c Config) IsPaymentProviderSandbox() bool {
	switch c.PaymentProvider {
	case "monnify":
		return c.MonnifyEnv == "sandbox"
	case "hepaid":
		return !strings.HasPrefix(c.HePaidSecretKey, "hp_live_") && c.MonnifyEnv == "sandbox"
	default:
		return false
	}
}

// PaymentEnv returns "sandbox" or "live" for the configured payment provider.
func (c Config) PaymentEnv() string {
	if c.IsPaymentProviderSandbox() {
		return "sandbox"
	}
	return "live"
}

// IsDojahConfigured reports whether Dojah has all required credentials (base URL alone never enables it).
func (c Config) IsDojahConfigured() bool {
	return c.DojahBaseURL != "" && c.DojahAppID != "" && c.DojahPrivateKey != ""
}

// IsMonnifyConfigured reports whether Monnify has all required credentials.
func (c Config) IsMonnifyConfigured() bool {
	return c.MonnifyBaseURL != "" &&
		c.MonnifyAPIKey != "" &&
		c.MonnifySecretKey != "" &&
		c.MonnifyContractCode != "" &&
		c.MonnifySourceAccount != ""
}

// IsHePaidConfigured reports whether HePaid has all required credentials.
func (c Config) IsHePaidConfigured() bool {
	return c.HePaidBaseURL != "" && c.HePaidSecretKey != ""
}

// IsSMTPConfigured reports whether SMTP has all required credentials.
func (c Config) IsSMTPConfigured() bool {
	return c.SMTPHost != "" && c.SMTPPort > 0 && c.SMTPUsername != "" && c.SMTPPassword != "" && c.SMTPFromEmail != ""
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
