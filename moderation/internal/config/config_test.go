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
		"bad threads":        {map[string]string{"MODERATION_TEXT_MODEL_THREADS": "many"}, true},
		"zero threads":       {map[string]string{"MODERATION_TEXT_MODEL_THREADS": "0"}, true},
		"no parallel work":   {map[string]string{"MODERATION_TEXT_MODEL_PARALLEL": "-1"}, true},
		"bad image threads":  {map[string]string{"MODERATION_IMAGE_MODEL_THREADS": "many"}, true},
		"no parallel images": {map[string]string{"MODERATION_IMAGE_MODEL_PARALLEL": "0"}, true},
		"skip with a model":  {map[string]string{"MODERATION_SKIP_IMAGES": "true", "MODERATION_IMAGE_MODEL": "/m", "APP_ENV": "development"}, false},
		"zero timeout":       {map[string]string{"MODERATION_SHUTDOWN_TIMEOUT_SECONDS": "0"}, true},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			for _, key := range []string{
				"MODERATION_ADDR", "APP_ENV", "MODERATION_SHUTDOWN_TIMEOUT_SECONDS", "MODERATION_SKIP_IMAGES", "S3_BUCKET", "S3_REGION",
				"MODERATION_TEXT_MODEL", "MODERATION_ONNX_RUNTIME", "MODERATION_TEXT_MODEL_THREADS", "MODERATION_TEXT_MODEL_PARALLEL",
				"MODERATION_IMAGE_MODEL", "MODERATION_IMAGE_MODEL_THREADS", "MODERATION_IMAGE_MODEL_PARALLEL",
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
		})
	}
}

func TestImageModelTurnsSkippingOff(t *testing.T) {
	for _, key := range []string{"DATABASE_URL", "REDIS_URL", "S3_ENDPOINT", "S3_PUBLIC_URL", "S3_ACCESS_KEY", "S3_SECRET_KEY"} {
		t.Setenv(key, "set")
	}
	t.Setenv("MODERATION_SKIP_IMAGES", "true")
	for env, model := range map[string]string{"development": "", "production": "/models/image"} {
		t.Setenv("APP_ENV", env)
		t.Setenv("MODERATION_IMAGE_MODEL", model)
		cfg, err := Load()
		if err != nil || cfg.SkipImages != (model == "") {
			t.Errorf("%s with the model %q: skip images = %v, %v", env, model, cfg.SkipImages, err)
		}
	}
}
