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
	Port           string
	AppEnv         string
	LogLevel       string
	FrontendOrigin string

	SupabaseURL            string
	SupabaseAnonKey        string
	SupabaseServiceRoleKey string
	SupabaseJWTSecret      string
	DatabaseURL            string

	DojahBaseURL    string
	DojahAppID      string
	DojahPrivateKey string

	HePaidBaseURL       string
	HePaidAPIKey        string
	HePaidSecretKey     string
	HePaidWebhookSecret string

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

	cfg := Config{
		Port:           getEnvOrDefault("PORT", "8080"),
		AppEnv:         getEnvOrDefault("APP_ENV", "development"),
		LogLevel:       getEnvOrDefault("LOG_LEVEL", "info"),
		FrontendOrigin: getEnvOrDefault("FRONTEND_ORIGIN", "http://localhost:5173"),

		SupabaseURL:            strings.TrimSpace(os.Getenv("SUPABASE_URL")),
		SupabaseAnonKey:        strings.TrimSpace(os.Getenv("SUPABASE_ANON_KEY")),
		SupabaseServiceRoleKey: strings.TrimSpace(os.Getenv("SUPABASE_SERVICE_ROLE_KEY")),
		SupabaseJWTSecret:      strings.TrimSpace(os.Getenv("SUPABASE_JWT_SECRET")),
		DatabaseURL:            strings.TrimSpace(os.Getenv("DATABASE_URL")),

		DojahBaseURL:    getEnvOrDefault("DOJAH_BASE_URL", "https://sandbox.dojah.io"),
		DojahAppID:      strings.TrimSpace(os.Getenv("DOJAH_APP_ID")),
		DojahPrivateKey: strings.TrimSpace(os.Getenv("DOJAH_PRIVATE_KEY")),

		HePaidBaseURL:       strings.TrimSpace(os.Getenv("HEPAID_BASE_URL")),
		HePaidAPIKey:        strings.TrimSpace(os.Getenv("HEPAID_API_KEY")),
		HePaidSecretKey:     strings.TrimSpace(os.Getenv("HEPAID_SECRET_KEY")),
		HePaidWebhookSecret: strings.TrimSpace(os.Getenv("HEPAID_WEBHOOK_SECRET")),

		SMTPHost:      getEnvOrDefault("SMTP_HOST", "smtp.zeptomail.com"),
		SMTPPort:      smtpPort,
		SMTPUsername:  strings.TrimSpace(os.Getenv("SMTP_USERNAME")),
		SMTPPassword:  strings.TrimSpace(os.Getenv("SMTP_PASSWORD")),
		SMTPFromEmail: strings.TrimSpace(os.Getenv("SMTP_FROM_EMAIL")),
		SMTPFromName:  getEnvOrDefault("SMTP_FROM_NAME", "PaySplit"),
	}

	return cfg, nil
}

func getEnvOrDefault(key, fallback string) string {
	if val := strings.TrimSpace(os.Getenv(key)); val != "" {
		return val
	}
	return fallback
}
