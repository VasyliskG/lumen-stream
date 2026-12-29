// Package storage keeps media files in an S3-compatible object storage.
package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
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
	// ThumbnailURL is the address for thumbnails, PublicURL when it is empty.
	ThumbnailURL string
	// EdgeKey signs links for the gateway that caches files. Without it the links
	// have no signature for a gateway.
	EdgeKey   string
	AccessKey string
	SecretKey string
	Bucket    string
	Region    string
}

// Storage reads objects and signs URLs for browsers.
type Storage struct {
	client       *minio.Client
	public       *minio.Client
	publicURL    url.URL
	thumbnailURL url.URL
	bucket       string
	region       string
	accessKey    string
	secretKey    string
	edgeKey      string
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
	publicURL, err := parseAddress(cfg.PublicURL)
	if err != nil {
		return nil, fmt.Errorf("S3 public URL: %w", err)
	}
	thumbnailURL := publicURL
	if cfg.ThumbnailURL != "" {
		if thumbnailURL, err = parseAddress(cfg.ThumbnailURL); err != nil {
			return nil, fmt.Errorf("thumbnail URL: %w", err)
		}
	}
	return &Storage{
		client: client, public: public, publicURL: publicURL, thumbnailURL: thumbnailURL,
		bucket: cfg.Bucket, region: cfg.Region,
		accessKey: cfg.AccessKey, secretKey: cfg.SecretKey, edgeKey: cfg.EdgeKey,
	}, nil
}

func parseAddress(address string) (url.URL, error) {
	u, err := url.Parse(address)
	if err != nil {
		return url.URL{}, err
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || (u.Path != "" && u.Path != "/") {
		return url.URL{}, fmt.Errorf("%q must look like https://host or http://host:port", address)
	}
	host := u.Host
	// Browsers leave the usual port out of the Host header, which is signed.
	if port := u.Port(); (u.Scheme == "http" && port == "80") || (u.Scheme == "https" && port == "443") {
		host = strings.TrimSuffix(host, ":"+port)
	}
	return url.URL{Scheme: u.Scheme, Host: host}, nil
}

func newClient(address string, cfg Config) (*minio.Client, error) {
	u, err := parseAddress(address)
	if err != nil {
		return nil, err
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
	if err := s.client.MakeBucket(ctx, s.bucket, minio.MakeBucketOptions{Region: s.region}); err != nil {
		return fmt.Errorf("create bucket %s: %w", s.bucket, err)
	}
	return nil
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

// DownloadURL signs a GET request that works for at least ttl. For a while everyone
// gets the same link, so that caches can use the file again.
func (s *Storage) DownloadURL(_ context.Context, key string, ttl time.Duration) (string, error) {
	return s.link(key, ttl, time.Now()), nil
}

// Download saves an object to a local file.
func (s *Storage) Download(ctx context.Context, key, path string) error {
	err := s.client.FGetObject(ctx, s.bucket, key, path, minio.GetObjectOptions{})
	if minio.ToErrorResponse(err).StatusCode == http.StatusNotFound {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("download %s: %w", key, err)
	}
	return nil
}

// maxReadSize bounds the objects that Read keeps in memory.
const maxReadSize = 1 << 20

// Read returns the content of a small object.
func (s *Storage) Read(ctx context.Context, key string) ([]byte, error) {
	object, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", key, err)
	}
	defer func() { _ = object.Close() }()
	content, err := io.ReadAll(io.LimitReader(object, maxReadSize+1))
	if minio.ToErrorResponse(err).StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", key, err)
	}
	if len(content) > maxReadSize {
		return nil, fmt.Errorf("read %s: the object is too large", key)
	}
	return content, nil
}

// Upload stores a local file.
func (s *Storage) Upload(ctx context.Context, key, path, contentType string) error {
	_, err := s.client.FPutObject(ctx, s.bucket, key, path, minio.PutObjectOptions{ContentType: contentType})
	if err != nil {
		return fmt.Errorf("upload %s: %w", key, err)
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

// DeletePrefix removes all objects whose keys start with the prefix.
func (s *Storage) DeletePrefix(ctx context.Context, prefix string) error {
	keys, err := s.Keys(ctx, prefix)
	if err != nil {
		return err
	}
	for _, key := range keys {
		if err := s.Delete(ctx, key); err != nil {
			return err
		}
	}
	return nil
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
