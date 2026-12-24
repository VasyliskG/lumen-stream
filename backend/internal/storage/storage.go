// Package storage keeps media files in an S3-compatible object storage.
package storage

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// ErrNotFound means that there is no object with this key.
var ErrNotFound = errors.New("object not found")

// Config describes the storage.
type Config struct {
	// Endpoint is the address the servers use, e.g. "http://s3:8333".
	Endpoint string
	// PublicURL is the address browsers use. The web server passes requests
	// for the bucket path on to the storage and keeps the Host header, because
	// the host is a part of the signature.
	PublicURL string
	AccessKey string
	SecretKey string
	Bucket    string
	Region    string
}

// Storage reads objects and signs URLs for browsers.
type Storage struct {
	client *minio.Client
	public *minio.Client
	bucket string
}

// New checks the settings. It does not connect to the storage.
func New(cfg Config) (*Storage, error) {
	client, err := newClient(cfg.Endpoint, cfg)
	if err != nil {
		return nil, fmt.Errorf("S3 endpoint: %w", err)
	}
	public, err := newClient(cfg.PublicURL, cfg)
	if err != nil {
		return nil, fmt.Errorf("S3 public URL: %w", err)
	}
	return &Storage{client: client, public: public, bucket: cfg.Bucket}, nil
}

func newClient(address string, cfg Config) (*minio.Client, error) {
	u, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || (u.Path != "" && u.Path != "/") {
		return nil, fmt.Errorf("%q must look like https://host or http://host:port", address)
	}
	return minio.New(u.Host, &minio.Options{
		Creds:        credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
		Secure:       u.Scheme == "https",
		Region:       cfg.Region,
		BucketLookup: minio.BucketLookupPath,
	})
}

// UploadURL signs a single PUT request. The type and the exact size are signed
// too, so the storage rejects any other file.
func (s *Storage) UploadURL(ctx context.Context, key, contentType string, size int64, ttl time.Duration) (string, error) {
	header := http.Header{}
	header.Set("Content-Type", contentType)
	header.Set("Content-Length", strconv.FormatInt(size, 10))
	u, err := s.public.PresignHeader(ctx, http.MethodPut, s.bucket, key, ttl, nil, header)
	if err != nil {
		return "", fmt.Errorf("sign upload of %s: %w", key, err)
	}
	return u.String(), nil
}

// DownloadURL signs a GET request.
func (s *Storage) DownloadURL(ctx context.Context, key string, ttl time.Duration) (string, error) {
	u, err := s.public.PresignedGetObject(ctx, s.bucket, key, ttl, nil)
	if err != nil {
		return "", fmt.Errorf("sign download of %s: %w", key, err)
	}
	return u.String(), nil
}

// Size returns the size of an object in bytes, or ErrNotFound.
func (s *Storage) Size(ctx context.Context, key string) (int64, error) {
	info, err := s.client.StatObject(ctx, s.bucket, key, minio.StatObjectOptions{})
	if minio.ToErrorResponse(err).StatusCode == http.StatusNotFound {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("stat %s: %w", key, err)
	}
	return info.Size, nil
}
