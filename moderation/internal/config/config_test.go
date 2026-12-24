package config

import (
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	valid := map[string]string{
		"DATABASE_URL": "postgres://db", "REDIS_URL": "redis://redis",
		"S3_ENDPOINT": "http://s3", "S3_PUBLIC_URL": "http://s3", "S3_ACCESS_KEY": "key", "S3_SECRET_KEY": "secret",
	}
	tests := map[string]struct {
		env     map[string]string
		wantErr bool
	}{
		"defaults":           {},
		"no database":        {map[string]string{"DATABASE_URL": ""}, true},
		"no redis":           {map[string]string{"REDIS_URL": ""}, true},
		"no storage":         {map[string]string{"S3_ENDPOINT": ""}, true},
		"no S3 key":          {map[string]string{"S3_SECRET_KEY": ""}, true},
		"images":             {map[string]string{"MODERATION_SKIP_IMAGES": "false", "APP_ENV": "development"}, false},
		"bad images":         {map[string]string{"MODERATION_SKIP_IMAGES": "maybe"}, true},
		"skip in production": {map[string]string{"MODERATION_SKIP_IMAGES": "true", "APP_ENV": "production"}, true},
		"bad env":            {map[string]string{"APP_ENV": "staging"}, true},
		"bad timeout":        {map[string]string{"MODERATION_SHUTDOWN_TIMEOUT_SECONDS": "soon"}, true},
		"zero timeout":       {map[string]string{"MODERATION_SHUTDOWN_TIMEOUT_SECONDS": "0"}, true},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			for _, key := range []string{
				"MODERATION_ADDR", "APP_ENV", "MODERATION_SHUTDOWN_TIMEOUT_SECONDS", "MODERATION_SKIP_IMAGES", "S3_BUCKET", "S3_REGION",
			} {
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
			if err == nil && (cfg.Storage.Bucket != "moderation" || cfg.SkipImages) {
				t.Errorf("Load() = %+v, want the bucket moderation and checked images", cfg)
			}
			if err == nil && (cfg.Addr != ":8090" || cfg.Env != "development" || cfg.ShutdownTimeout != 10*time.Second) {
				t.Errorf("Load() = %+v, want the defaults", cfg)
			}
		})
	}
}
