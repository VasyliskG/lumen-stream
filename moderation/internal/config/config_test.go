package config

import (
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	valid := map[string]string{"DATABASE_URL": "postgres://db", "REDIS_URL": "redis://redis"}
	tests := map[string]struct {
		env     map[string]string
		wantErr bool
	}{
		"defaults":     {},
		"no database":  {map[string]string{"DATABASE_URL": ""}, true},
		"no redis":     {map[string]string{"REDIS_URL": ""}, true},
		"bad env":      {map[string]string{"APP_ENV": "staging"}, true},
		"bad timeout":  {map[string]string{"MODERATION_SHUTDOWN_TIMEOUT_SECONDS": "soon"}, true},
		"zero timeout": {map[string]string{"MODERATION_SHUTDOWN_TIMEOUT_SECONDS": "0"}, true},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			for _, key := range []string{"MODERATION_ADDR", "APP_ENV", "MODERATION_SHUTDOWN_TIMEOUT_SECONDS"} {
				t.Setenv(key, "")
			}
			for key, value := range valid {
				t.Setenv(key, value)
			}
			for key, value := range test.env {
				t.Setenv(key, value)
			}
			cfg, err := Load()
			if (err != nil) != test.wantErr {
				t.Fatalf("Load() error = %v, want an error: %v", err, test.wantErr)
			}
			if err == nil && (cfg.Addr != ":8090" || cfg.Env != "development" || cfg.ShutdownTimeout != 10*time.Second) {
				t.Errorf("Load() = %+v, want the defaults", cfg)
			}
		})
	}
}
