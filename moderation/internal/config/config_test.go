package config

import (
	"os"
	"strings"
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
		"defaults":            {},
		"no database":         {map[string]string{"DATABASE_URL": ""}, true},
		"no redis":            {map[string]string{"REDIS_URL": ""}, true},
		"no storage":          {map[string]string{"S3_ENDPOINT": ""}, true},
		"no S3 key":           {map[string]string{"S3_SECRET_KEY": ""}, true},
		"images":              {map[string]string{"MODERATION_SKIP_IMAGES": "false", "APP_ENV": "development"}, false},
		"bad images":          {map[string]string{"MODERATION_SKIP_IMAGES": "maybe"}, true},
		"skip in production":  {map[string]string{"MODERATION_SKIP_IMAGES": "true", "APP_ENV": "production"}, true},
		"bad env":             {map[string]string{"APP_ENV": "staging"}, true},
		"bad timeout":         {map[string]string{"MODERATION_SHUTDOWN_TIMEOUT_SECONDS": "soon"}, true},
		"no prepare":          {map[string]string{"PREPARE_ON_START": "false"}, false},
		"bad prepare":         {map[string]string{"PREPARE_ON_START": "later"}, true},
		"bad threads":         {map[string]string{"MODERATION_TEXT_MODEL_THREADS": "many"}, true},
		"zero threads":        {map[string]string{"MODERATION_TEXT_MODEL_THREADS": "0"}, true},
		"no parallel work":    {map[string]string{"MODERATION_TEXT_MODEL_PARALLEL": "-1"}, true},
		"bad image threads":   {map[string]string{"MODERATION_IMAGE_MODEL_THREADS": "many"}, true},
		"no parallel images":  {map[string]string{"MODERATION_IMAGE_MODEL_PARALLEL": "0"}, true},
		"skip with a model":   {map[string]string{"MODERATION_SKIP_IMAGES": "true", "MODERATION_IMAGE_MODEL": "/m", "APP_ENV": "development"}, false},
		"bad audio":           {map[string]string{"MODERATION_SKIP_AUDIO": "maybe"}, true},
		"audio in production": {map[string]string{"MODERATION_SKIP_AUDIO": "true", "APP_ENV": "production"}, true},
		"bad speech threads":  {map[string]string{"MODERATION_SPEECH_MODEL_THREADS": "0"}, true},
		"zero timeout":        {map[string]string{"MODERATION_SHUTDOWN_TIMEOUT_SECONDS": "0"}, true},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			for _, key := range []string{
				"MODERATION_ADDR", "APP_ENV", "MODERATION_SHUTDOWN_TIMEOUT_SECONDS", "MODERATION_SKIP_IMAGES", "S3_BUCKET", "S3_REGION",
				"PREPARE_ON_START",
				"MODERATION_TEXT_MODEL", "MODERATION_ONNX_RUNTIME", "MODERATION_TEXT_MODEL_THREADS", "MODERATION_TEXT_MODEL_PARALLEL",
				"MODERATION_IMAGE_MODEL", "MODERATION_IMAGE_MODEL_THREADS", "MODERATION_IMAGE_MODEL_PARALLEL",
				"MODERATION_SPEECH_MODEL", "MODERATION_SPEECH_MODEL_THREADS", "MODERATION_SKIP_AUDIO",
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
			if err == nil && (cfg.TextModel.Dir != "" || cfg.TextModel.Threads != 4 || cfg.TextModel.Parallel != 1) {
				t.Errorf("Load() = %+v, want no model, 4 threads and 1 run at a time", cfg.TextModel)
			}
			if err == nil && (cfg.ImageModel.Dir != test.env["MODERATION_IMAGE_MODEL"] || cfg.ImageModel.Threads != 4 ||
				cfg.ImageModel.Parallel != 1 || cfg.ImageModel.Library != cfg.TextModel.Library) {
				t.Errorf("Load() = %+v, want the given model, 4 threads and 1 run at a time", cfg.ImageModel)
			}
			if err == nil && (cfg.Addr != ":8090" || cfg.Env != "development" || cfg.ShutdownTimeout != 10*time.Second) {
				t.Errorf("Load() = %+v, want the defaults", cfg)
			}
			if err == nil && cfg.PrepareOnStart != (test.env["PREPARE_ON_START"] == "") {
				t.Errorf("PrepareOnStart = %v", cfg.PrepareOnStart)
			}
		})
	}
}

func TestModelsTurnSkippingOff(t *testing.T) {
	for _, key := range []string{"DATABASE_URL", "REDIS_URL", "S3_ENDPOINT", "S3_PUBLIC_URL", "S3_ACCESS_KEY", "S3_SECRET_KEY"} {
		t.Setenv(key, "set")
	}
	t.Setenv("MODERATION_SKIP_IMAGES", "true")
	t.Setenv("MODERATION_SKIP_AUDIO", "true")
	for env, model := range map[string]string{"development": "", "production": "/models/image"} {
		t.Setenv("APP_ENV", env)
		t.Setenv("MODERATION_IMAGE_MODEL", model)
		t.Setenv("MODERATION_SPEECH_MODEL", model)
		cfg, err := Load()
		if err != nil || cfg.SkipImages != (model == "") || cfg.SkipAudio != (model == "") {
			t.Errorf("%s with the model %q: skip images = %v, skip audio = %v, %v", env, model, cfg.SkipImages, cfg.SkipAudio, err)
		}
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
			t.Setenv("REDIS_URL", "redis://redis")
			t.Setenv("S3_ENDPOINT", "http://s3")
			t.Setenv("S3_PUBLIC_URL", "http://s3")
			t.Setenv("S3_ACCESS_KEY", "key")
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
