package storage_test

import (
	"context"
	"net/url"
	"testing"
	"time"

	"github.com/VasyliskG/lumen-stream/backend/internal/storage"
)

func config(endpoint, public string) storage.Config {
	return storage.Config{Endpoint: endpoint, PublicURL: public, AccessKey: "key", SecretKey: "secret", Bucket: "media", Region: "us-east-1"}
}

func TestNewRejectsWrongAddresses(t *testing.T) {
	for _, address := range []string{"", "s3:8333", "ftp://s3", "http://", "https://example.com/path"} {
		if _, err := storage.New(config("http://s3:8333", address)); err == nil {
			t.Errorf("public URL %q was accepted", address)
		}
		if _, err := storage.New(config(address, "http://localhost:3000")); err == nil {
			t.Errorf("endpoint %q was accepted", address)
		}
	}
}

func TestSignedURLsUseThePublicAddress(t *testing.T) {
	files, err := storage.New(config("http://s3:8333", "https://video.example"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := files.UploadURL(context.Background(), "videos/1/source", "video/mp4", 10, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if u.Scheme != "https" || u.Host != "video.example" || u.Path != "/media/videos/1/source" {
		t.Errorf("URL = %s", raw)
	}
	if got := u.Query().Get("X-Amz-SignedHeaders"); got != "content-length;content-type;host" {
		t.Errorf("signed headers = %s", got)
	}
}
