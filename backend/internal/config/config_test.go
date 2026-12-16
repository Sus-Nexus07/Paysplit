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
		t.Fatal("expected production Load() to fail fast when auth secret/url is missing")
	}

	t.Setenv("SUPABASE_JWT_SECRET", "test-secret")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected valid production config, got %v", err)
	}
	if cfg.Debug {
		t.Fatal("expected Debug to be forced false in production")
	}
}

func TestConfigValidate_RejectsWildcardCORS(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("CORS_ALLOWED_ORIGINS", "*")
	if _, err := Load(); err == nil {
		t.Fatal("expected wildcard CORS origin to be rejected")
	}
}
