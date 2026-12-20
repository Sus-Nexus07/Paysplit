package config

import "testing"

func TestConfigLoad_ProductionFailFastAndDebugOff(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("DEBUG", "true")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("SUPABASE_JWT_SECRET", "")
	t.Setenv("SUPABASE_URL", "")

	if _, err := Load(); err == nil {
		t.Fatal("expected production Load() to fail fast when DATABASE_URL is missing")
	}

	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/paysplit")
	if _, err := Load(); err == nil {
		t.Fatal("expected production Load() to fail fast when SUPABASE_URL is missing")
	}

	t.Setenv("SUPABASE_URL", "https://example.supabase.co")
	t.Setenv("PAYMENT_PROVIDER", "hepaid")
	if _, err := Load(); err == nil {
		t.Fatal("expected production Load() to fail fast when HEPAID_BASE_URL / HEPAID_SECRET_KEY / SWEEP_SECRET are missing")
	}

	t.Setenv("HEPAID_BASE_URL", "https://api.example.com/v1")
	t.Setenv("HEPAID_SECRET_KEY", "hp_live_sk_test")
	t.Setenv("SWEEP_SECRET", "sweep_secret_test")
	t.Setenv("DOJAH_APP_ID", "dojah_app_test")
	t.Setenv("DOJAH_PRIVATE_KEY", "dojah_key_test")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected valid production hepaid config, got %v", err)
	}
	if cfg.Debug {
		t.Fatal("expected Debug to be forced false in production")
	}

	t.Setenv("PAYMENT_PROVIDER", "monnify")
	if _, err := Load(); err == nil {
		t.Fatal("expected production Load() to fail fast when MONNIFY_* vars are missing")
	}
	t.Setenv("MONNIFY_BASE_URL", "https://sandbox.monnify.com")
	t.Setenv("MONNIFY_API_KEY", "mk_test")
	t.Setenv("MONNIFY_SECRET_KEY", "sk_test")
	t.Setenv("MONNIFY_CONTRACT_CODE", "123456")
	t.Setenv("MONNIFY_SOURCE_ACCOUNT", "9999999999")
	t.Setenv("MONNIFY_ENV", "sandbox")
	if _, err := Load(); err != nil {
		t.Fatalf("expected valid production monnify config, got %v", err)
	}

	t.Setenv("PAYMENT_PROVIDER", "invalid_provider")
	if _, err := Load(); err == nil {
		t.Fatal("expected invalid PAYMENT_PROVIDER to fail")
	}

	// Reset to monnify + sandbox vs live with ENABLE_SIMULATED_PAYINS=true.
	t.Setenv("PAYMENT_PROVIDER", "monnify")
	t.Setenv("MONNIFY_ENV", "live")
	t.Setenv("ENABLE_SIMULATED_PAYINS", "true")
	if _, err := Load(); err == nil {
		t.Fatal("expected ENABLE_SIMULATED_PAYINS=true with MONNIFY_ENV=live to fail fast")
	}
	t.Setenv("MONNIFY_ENV", "sandbox")
	cfg2, err := Load()
	if err != nil || !cfg2.EnableSimulatedPayins {
		t.Fatalf("expected ENABLE_SIMULATED_PAYINS=true with MONNIFY_ENV=sandbox to succeed, got err=%v", err)
	}

	t.Setenv("ENABLE_MANUAL_KYC_REVIEW", "true")
	t.Setenv("MONNIFY_ENV", "live")
	if _, err := Load(); err == nil {
		t.Fatal("expected ENABLE_MANUAL_KYC_REVIEW=true with MONNIFY_ENV=live to fail fast")
	}

	// Production + Monnify sandbox allows ENABLE_MANUAL_KYC_REVIEW=true even without Dojah keys.
	t.Setenv("MONNIFY_ENV", "sandbox")
	t.Setenv("DOJAH_APP_ID", "")
	t.Setenv("DOJAH_PRIVATE_KEY", "")
	cfg3, err := Load()
	if err != nil {
		t.Fatalf("expected production + monnify sandbox + manual kyc review to succeed, got %v", err)
	}
	if cfg3.Debug {
		t.Fatal("expected Debug to remain false in production")
	}
	if !cfg3.EnableManualKYCReview || cfg3.PaymentEnv() != "sandbox" {
		t.Fatalf("unexpected flags on cfg3: manual=%v paymentEnv=%s", cfg3.EnableManualKYCReview, cfg3.PaymentEnv())
	}

	t.Setenv("ENABLE_MANUAL_KYC_REVIEW", "false")
	t.Setenv("ENABLE_SIMULATED_PAYINS", "false")
	t.Setenv("ALLOW_UNVERIFIED_BENEFICIARY_NAMES", "true")
	t.Setenv("MONNIFY_ENV", "live")
	if _, err := Load(); err == nil {
		t.Fatal("expected ALLOW_UNVERIFIED_BENEFICIARY_NAMES=true with MONNIFY_ENV=live to fail fast")
	}
}

func TestConfigValidate_RejectsWildcardCORS(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("CORS_ALLOWED_ORIGINS", "*")
	if _, err := Load(); err == nil {
		t.Fatal("expected wildcard CORS origin to be rejected")
	}
}

func TestConfig_ProviderConfiguredHelpers(t *testing.T) {
	baseOnly := Config{
		DojahBaseURL:   "https://sandbox.dojah.io",
		MonnifyBaseURL: "https://sandbox.monnify.com",
		HePaidBaseURL:  "https://hepaid.example.com/v1",
		SMTPHost:       "smtp.zeptomail.com",
		SMTPPort:       587,
	}
	if baseOnly.IsDojahConfigured() {
		t.Fatal("expected Dojah with base URL only to be unconfigured")
	}
	if baseOnly.IsMonnifyConfigured() {
		t.Fatal("expected Monnify with base URL only to be unconfigured")
	}
	if baseOnly.IsHePaidConfigured() {
		t.Fatal("expected HePaid with base URL only to be unconfigured")
	}
	if baseOnly.IsSMTPConfigured() {
		t.Fatal("expected SMTP with host/port only to be unconfigured")
	}

	full := Config{
		DojahBaseURL:         "https://sandbox.dojah.io",
		DojahAppID:           "app-1",
		DojahPrivateKey:      "pk-1",
		MonnifyBaseURL:       "https://sandbox.monnify.com",
		MonnifyAPIKey:        "mk-1",
		MonnifySecretKey:     "sk-1",
		MonnifyContractCode:  "123456",
		MonnifySourceAccount: "0123456789",
		HePaidBaseURL:        "https://hepaid.example.com/v1",
		HePaidSecretKey:      "hp_test_1",
		SMTPHost:             "smtp.zeptomail.com",
		SMTPPort:             587,
		SMTPUsername:         "user",
		SMTPPassword:         "pass",
		SMTPFromEmail:        "noreply@example.com",
	}
	if !full.IsDojahConfigured() || !full.IsMonnifyConfigured() || !full.IsHePaidConfigured() || !full.IsSMTPConfigured() {
		t.Fatal("expected fully populated provider configs to report configured=true")
	}
}
