package config

import (
	"os"
	"strings"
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
	if !cfg.PrepareOnStart {
		t.Error("PrepareOnStart = false, want true")
	}
	if cfg.ShutdownTimeout != 10*time.Second {
		t.Errorf("ShutdownTimeout = %v, want 10s", cfg.ShutdownTimeout)
	}
}

func TestLoadOverrides(t *testing.T) {
	setRequired(t)
	t.Setenv("API_TRUSTED_PROXIES", "2")
	t.Setenv("API_ADDR", ":9090")
	t.Setenv("PREPARE_ON_START", "false")
	t.Setenv("APP_ENV", "production")
	t.Setenv("API_SHUTDOWN_TIMEOUT_SECONDS", "3")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Addr != ":9090" || cfg.Env != "production" || cfg.ShutdownTimeout != 3*time.Second || cfg.TrustedProxies != 2 || cfg.PrepareOnStart {
		t.Errorf("Load() = %+v, want overrides applied", cfg)
	}
}

func TestLoadRejectsInvalidValues(t *testing.T) {
	tests := map[string]map[string]string{
		"unknown env":       {"APP_ENV": "staging"},
		"negative timeout":  {"API_SHUTDOWN_TIMEOUT_SECONDS": "-1"},
		"non-numeric value": {"API_SHUTDOWN_TIMEOUT_SECONDS": "soon"},
		"unknown prepare":   {"PREPARE_ON_START": "later"},
		"negative proxies":  {"API_TRUSTED_PROXIES": "-1"},
		"no database":       {"DATABASE_URL": ""},
		"no redis":          {"REDIS_URL": ""},
		"no storage":        {"S3_ENDPOINT": ""},
		"short edge key":    {"EDGE_KEY": "secret"},
		"no moderation key": {"MODERATION_URL": "http://localhost:8090", "MODERATION_API_KEY": ""},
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

// The names of the passwords in .env.example and the code must not drift apart.
func TestProductionRejectsExamplePasswords(t *testing.T) {
	raw, err := os.ReadFile("../../../.env.example")
	if err != nil {
		t.Fatal(err)
	}
	example := map[string]string{}
	for line := range strings.Lines(string(raw)) {
		if name, value, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
			example[name] = value
		}
	}
	password, secret := example["POSTGRES_PASSWORD"], example["S3_SECRET_KEY"]
	if password == "" || secret == "" {
		t.Fatal(".env.example has no passwords")
	}
	for name, tc := range map[string]struct {
		env, database, secret string
		want                  string // part of the error
	}{
		"development":      {"development", password, secret, ""},
		"own passwords":    {"production", "own", "own", ""},
		"example database": {"production", password, "own", "POSTGRES_PASSWORD"},
		"example storage":  {"production", "own", secret, "S3_SECRET_KEY"},
	} {
		t.Run(name, func(t *testing.T) {
			setRequired(t)
			t.Setenv("APP_ENV", tc.env)
			t.Setenv("DATABASE_URL", "postgres://lumen:"+tc.database+"@postgres:5432/lumen")
			t.Setenv("S3_SECRET_KEY", tc.secret)
			_, err := Load()
			if tc.want == "" && err != nil {
				t.Errorf("Load() error = %v", err)
			}
			if tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Errorf("Load() error = %v, want it to name %s", err, tc.want)
			}
		})
	}
}

func TestLoadMail(t *testing.T) {
	setRequired(t)
	for name, tc := range map[string]struct {
		addr, from string
		ok, has    bool
	}{
		"off":        {"", "", true, false},
		"on":         {"smtp.example.com:587", "lumen-stream <no-reply@example.com>", true, true},
		"no port":    {"smtp.example.com", "no-reply@example.com", false, false},
		"no sender":  {"smtp.example.com:587", "", false, false},
		"bad sender": {"smtp.example.com:587", "lumen-stream", false, false},
	} {
		t.Setenv("SMTP_ADDR", tc.addr)
		t.Setenv("MAIL_FROM", tc.from)
		cfg, err := Load()
		if (err == nil) != tc.ok || cfg.HasMail() != tc.has {
			t.Errorf("%s: mail = %v, error = %v", name, cfg.HasMail(), err)
		}
	}
	t.Setenv("SMTP_ADDR", "smtp.example.com:587")
	t.Setenv("MAIL_FROM", "no-reply@example.com")
	t.Setenv("APP_ENV", "production")
	if cfg, err := Load(); err != nil || !cfg.Mail.RequireTLS {
		t.Errorf("production sends letters without encryption: %+v, %v", cfg.Mail.RequireTLS, err)
	}
}
