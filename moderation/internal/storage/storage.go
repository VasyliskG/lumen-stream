// Package storage keeps checked images in an S3-compatible object storage.
package storage

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// Config describes the storage.
type Config struct {
	// Endpoint is the address the service uses, e.g. "http://s3:8333".
	Endpoint string
	// PublicURL is the address the browsers of moderators use. The host is a part
	// of the signature, so a proxy in between must keep the Host header.
	PublicURL string
	AccessKey string
	SecretKey string
	Bucket    string
	Region    string
}

// Storage writes objects and signs links to them.
type Storage struct {
	client *minio.Client
	public *minio.Client
	bucket string
	region string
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
	return &Storage{client: client, public: public, bucket: cfg.Bucket, region: cfg.Region}, nil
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

// EnsureBucket creates the bucket if it is missing.
func (s *Storage) EnsureBucket(ctx context.Context) error {
	exists, err := s.client.BucketExists(ctx, s.bucket)
	if err != nil {
		return fmt.Errorf("find bucket %s: %w", s.bucket, err)
	}
	if exists {
		return nil
	}
	err = s.client.MakeBucket(ctx, s.bucket, minio.MakeBucketOptions{Region: s.region})
	switch minio.ToErrorResponse(err).Code {
	case minio.BucketAlreadyOwnedByYou, minio.BucketAlreadyExists: // another process was faster
		return nil
	}
	if err != nil {
		return fmt.Errorf("create bucket %s: %w", s.bucket, err)
	}
	return nil
}

// Put stores an object.
func (s *Storage) Put(ctx context.Context, key, contentType string, data []byte) error {
	_, err := s.client.PutObject(ctx, s.bucket, key, bytes.NewReader(data), int64(len(data)),
		minio.PutObjectOptions{ContentType: contentType})
	if err != nil {
		return fmt.Errorf("store %s: %w", key, err)
	}
	return nil
}

// Delete removes an object. A missing object is not an error.
func (s *Storage) Delete(ctx context.Context, key string) error {
	if err := s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{}); err != nil {
		return fmt.Errorf("delete %s: %w", key, err)
	}
	return nil
}

// Keys lists the objects whose keys start with the prefix.
func (s *Storage) Keys(ctx context.Context, prefix string) ([]string, error) {
	keys := []string{}
	for object := range s.client.ListObjects(ctx, s.bucket, minio.ListObjectsOptions{Prefix: prefix, Recursive: true}) {
		if object.Err != nil {
			return nil, fmt.Errorf("list %s: %w", prefix, object.Err)
		}
		keys = append(keys, object.Key)
	}
	return keys, nil
}

// URL signs a link that downloads the object.
func (s *Storage) URL(ctx context.Context, key string, ttl time.Duration) (string, error) {
	u, err := s.public.PresignedGetObject(ctx, s.bucket, key, ttl, nil)
	if err != nil {
		return "", fmt.Errorf("sign a link to %s: %w", key, err)
	}
	return u.String(), nil
}
