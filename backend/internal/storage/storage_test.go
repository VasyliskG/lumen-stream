package storage_test

import (
	"context"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/VasyliskG/lumen-stream/backend/internal/storage"
	"github.com/VasyliskG/lumen-stream/backend/internal/testenv"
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

func TestEnsureBucketTwice(t *testing.T) {
	bucket := "test-" + uuid.NewString()
	t.Setenv("TEST_S3_BUCKET", bucket)
	files := testenv.Storage(t)
	t.Cleanup(func() { removeBucket(t, bucket) })

	for range 2 {
		if err := files.EnsureBucket(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if keys, err := files.Keys(t.Context(), ""); err != nil || len(keys) != 0 {
		t.Errorf("new bucket: %v, %v, want no keys", keys, err)
	}
}

// removeBucket is only for tests: the platform never removes its bucket.
func removeBucket(t *testing.T, bucket string) {
	endpoint, err := url.Parse(os.Getenv("TEST_S3_ENDPOINT"))
	if err != nil {
		t.Fatal(err)
	}
	key, secret := os.Getenv("TEST_S3_ACCESS_KEY"), os.Getenv("TEST_S3_SECRET_KEY")
	if key == "" {
		key, secret = "lumen", "lumen-dev-secret"
	}
	client, err := minio.New(endpoint.Host, &minio.Options{
		Creds: credentials.NewStaticV4(key, secret, ""), Region: "us-east-1", BucketLookup: minio.BucketLookupPath,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := client.RemoveBucket(context.Background(), bucket); err != nil {
		t.Error(err)
	}
}
