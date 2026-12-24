package config

import (
	"testing"
	"time"
)

func setRequired(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://localhost/lumen")
	t.Setenv("REDIS_URL", "redis://localhost:6379/0")
	t.Setenv("S3_ENDPOINT", "http://localhost:8333")
	t.Setenv("S3_PUBLIC_URL", "http://localhost:5173")
	t.Setenv("S3_ACCESS_KEY", "key")
	t.Setenv("S3_SECRET_KEY", "secret")
}

func TestLoadDefaults(t *testing.T) {
	setRequired(t)
	t.Setenv("API_ADDR", "")
	t.Setenv("APP_ENV", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Addr != ":8080" {
		t.Errorf("Addr = %q, want %q", cfg.Addr, ":8080")
	}
	if cfg.Env != "development" {
		t.Errorf("Env = %q, want %q", cfg.Env, "development")
	}
	if cfg.ShutdownTimeout != 10*time.Second {
		t.Errorf("ShutdownTimeout = %v, want 10s", cfg.ShutdownTimeout)
	}
}

func TestLoadOverrides(t *testing.T) {
	setRequired(t)
	t.Setenv("API_TRUSTED_PROXIES", "2")
	t.Setenv("API_ADDR", ":9090")
	t.Setenv("APP_ENV", "production")
	t.Setenv("API_SHUTDOWN_TIMEOUT_SECONDS", "3")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Addr != ":9090" || cfg.Env != "production" || cfg.ShutdownTimeout != 3*time.Second || cfg.TrustedProxies != 2 {
		t.Errorf("Load() = %+v, want overrides applied", cfg)
	}
}

func TestLoadRejectsInvalidValues(t *testing.T) {
	tests := map[string]map[string]string{
		"unknown env":       {"APP_ENV": "staging"},
		"negative timeout":  {"API_SHUTDOWN_TIMEOUT_SECONDS": "-1"},
		"non-numeric value": {"API_SHUTDOWN_TIMEOUT_SECONDS": "soon"},
		"negative proxies":  {"API_TRUSTED_PROXIES": "-1"},
		"no database":       {"DATABASE_URL": ""},
		"no redis":          {"REDIS_URL": ""},
		"no storage":        {"S3_ENDPOINT": ""},
		"no moderation key": {"MODERATION_URL": "http://localhost:8081", "MODERATION_API_KEY": ""},
	}
	for name, env := range tests {
		t.Run(name, func(t *testing.T) {
			setRequired(t)
			for k, v := range env {
				t.Setenv(k, v)
			}
			if _, err := Load(); err == nil {
				t.Fatal("Load() error = nil, want an error")
			}
		})
	}
}
