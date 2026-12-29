package storage

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

const (
	segment   = "videos/1/hls/a/720/0001.ts"
	thumbnail = "videos/1/thumbnails/a.jpg"
	edgeKey   = "a key of the gateway for the tests"
)

func newStorage(t *testing.T, change func(*Config)) *Storage {
	t.Helper()
	cfg := Config{
		Endpoint: "http://s3:8333", PublicURL: "https://video.example", AccessKey: "key", SecretKey: "secret",
		Bucket: "media", Region: "us-east-1",
	}
	if change != nil {
		change(&cfg)
	}
	files, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func parse(t *testing.T, link string) (*url.URL, url.Values) {
	t.Helper()
	u, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	return u, u.Query()
}

func TestLinkIsTheSameInsideWindow(t *testing.T) {
	files := newStorage(t, func(c *Config) { c.EdgeKey = edgeKey })
	for _, tc := range []struct {
		key         string
		window, ttl time.Duration
	}{
		{thumbnail, time.Hour, time.Hour},
		{segment, 30 * time.Minute, 2 * time.Hour},
	} {
		start := windowStart(tc.key, tc.window, time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC))
		first := files.link(tc.key, tc.ttl, start)
		lastMoment := start.Add(tc.window - time.Nanosecond)
		if last := files.link(tc.key, tc.ttl, lastMoment); last != first {
			t.Errorf("%s: the link has changed inside the window:\n%s\n%s", tc.key, first, last)
		}
		if next := files.link(tc.key, tc.ttl, start.Add(tc.window)); next == first {
			t.Errorf("%s: the link is the same in the next window", tc.key)
		}

		_, query := parse(t, first)
		expires, err := http.ParseTime(query.Get("response-expires"))
		if err != nil {
			t.Fatal(err)
		}
		if life := expires.Sub(start); life != tc.window+tc.ttl {
			t.Errorf("%s: a new link lives %s", tc.key, life)
		}
		if life := expires.Sub(lastMoment); life < tc.ttl {
			t.Errorf("%s: the last link of the window lives only %s", tc.key, life)
		}
		if query.Get("edge-expires") != strconv.FormatInt(expires.Unix(), 10) ||
			query.Get("X-Amz-Expires") != strconv.Itoa(int((tc.window+tc.ttl).Seconds())) {
			t.Errorf("%s: the signatures end at different times: %v", tc.key, query)
		}
	}
}

func TestWindowsOfFilesAreShifted(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	starts := map[time.Time]bool{}
	for i := range 50 {
		start := windowStart("videos/"+strconv.Itoa(i)+"/thumbnails/a.jpg", time.Hour, now)
		if start.After(now) || now.Sub(start) >= time.Hour {
			t.Errorf("window of %d starts at %s", i, start)
		}
		starts[start] = true
	}
	if len(starts) < 40 {
		t.Errorf("50 files have only %d different windows", len(starts))
	}
}

// The library signs with the current time, so its link gives the time for ours.
func TestSignatureIsTheSameAsOfTheLibrary(t *testing.T) {
	for _, address := range []string{"https://video.example", "https://video.example:443", "http://localhost:3000", "http://localhost:80/"} {
		files := newStorage(t, func(c *Config) { c.PublicURL = address })
		for _, key := range []string{segment, "videos/a b+c/ї.ts"} {
			query := url.Values{"response-cache-control": {"private, immutable"}, "edge-signature": {"a-b_c"}}
			want, err := files.public.PresignedGetObject(t.Context(), "media", key, 90*time.Minute, query)
			if err != nil {
				t.Fatal(err)
			}
			at, err := time.Parse(amzTime, want.Query().Get("X-Amz-Date"))
			if err != nil {
				t.Fatal(err)
			}
			base := files.publicURL
			base.Path = "/media/" + key
			got, gotQuery := parse(t, files.presign(base, query, at, 90*time.Minute))
			if got.Host != want.Host || got.Path != want.Path || gotQuery.Encode() != want.Query().Encode() {
				t.Errorf("%s:\n got %s\nwant %s", address, got, want)
			}
		}
	}
}

func TestEdgeSignature(t *testing.T) {
	now := time.Now()
	if _, query := parse(t, newStorage(t, nil).link(segment, time.Hour, now)); query.Has(edgeSignature) || query.Has(edgeExpires) {
		t.Error("the link has a signature for the gateway without its key")
	}
	u, query := parse(t, newStorage(t, func(c *Config) { c.EdgeKey = edgeKey }).link(segment, time.Hour, now))
	mac := hmac.New(sha256.New, []byte(edgeKey))
	mac.Write([]byte(u.Path + "\n" + query.Get(edgeExpires)))
	if want := base64.RawURLEncoding.EncodeToString(mac.Sum(nil)); query.Get(edgeSignature) != want {
		t.Errorf("signature = %s, want %s", query.Get(edgeSignature), want)
	}
}

func TestThumbnailsHaveOwnAddress(t *testing.T) {
	files := newStorage(t, func(c *Config) { c.ThumbnailURL = "https://img.video.example" })
	for key, host := range map[string]string{thumbnail: "img.video.example", segment: "video.example"} {
		if u, _ := parse(t, files.link(key, time.Hour, time.Now())); u.Host != host {
			t.Errorf("%s: host = %s, want %s", key, u.Host, host)
		}
	}
	if _, err := New(Config{Endpoint: "http://s3", PublicURL: "http://a", ThumbnailURL: "img.example"}); err == nil {
		t.Error("a wrong address of thumbnails was accepted")
	}
}

func TestStorageChecksLinks(t *testing.T) {
	endpoint := os.Getenv("TEST_S3_ENDPOINT")
	if endpoint == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_S3_ENDPOINT must be set in CI")
		}
		t.Skip("TEST_S3_ENDPOINT is not set")
	}
	files := newStorage(t, func(c *Config) {
		c.Endpoint, c.PublicURL, c.EdgeKey = endpoint, endpoint, edgeKey
		c.AccessKey, c.SecretKey = "lumen", "lumen-dev-secret"
		if key := os.Getenv("TEST_S3_ACCESS_KEY"); key != "" {
			c.AccessKey, c.SecretKey = key, os.Getenv("TEST_S3_SECRET_KEY")
		}
	})
	key := "test-links/" + strconv.FormatInt(time.Now().UnixNano(), 36) + ".jpg"
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte("picture"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := files.Upload(t.Context(), key, path, "image/jpeg"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = files.Delete(t.Context(), key) })

	get := func(link string) *http.Response {
		resp, err := http.Get(link) //nolint:gosec // the storage of the tests
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp
	}
	link := files.link(key, time.Hour, time.Now())
	resp := get(link)
	expires, err := http.ParseTime(resp.Header.Get("Expires"))
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Cache-Control") != "public, immutable" ||
		err != nil || time.Until(expires) < time.Hour-time.Minute || time.Until(expires) > 2*time.Hour {
		t.Errorf("status = %d, headers = %v", resp.StatusCode, resp.Header)
	}

	if resp := get(files.link(key, time.Hour, time.Now().Add(-3*time.Hour))); resp.StatusCode != http.StatusForbidden {
		t.Errorf("an old link: status = %d", resp.StatusCode)
	}
	u, query := parse(t, link)
	for name := range query {
		changed := clone(query)
		changed.Set(name, changed.Get(name)+"1")
		u.RawQuery = changed.Encode()
		if resp := get(u.String()); resp.StatusCode < 400 || resp.StatusCode >= 500 {
			t.Errorf("changed %s: status = %d", name, resp.StatusCode)
		}
	}
}

func clone(query url.Values) url.Values {
	copied := url.Values{}
	for name, values := range query {
		copied[name] = append([]string(nil), values...)
	}
	return copied
}
