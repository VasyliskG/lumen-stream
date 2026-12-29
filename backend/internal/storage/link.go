package storage

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"hash/fnv"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
)

// The parameters of the gateway in infra/edge. It checks them before it looks into
// its cache.
const (
	edgeExpires   = "edge-expires"
	edgeSignature = "edge-signature"
)

const amzTime = "20060102T150405Z"

// caching tells how links to one kind of files behave.
type caching struct {
	// window is how long everyone gets the same link.
	window time.Duration
	// control is the Cache-Control of the answer. The time comes from Expires.
	control string
}

// Shared caches of others may keep only thumbnails, segments belong to the browser
// and to the own gateway. The content of a key never changes, so both are immutable.
func cachingOf(key string) caching {
	if isThumbnail(key) {
		return caching{window: time.Hour, control: "public, immutable"}
	}
	return caching{window: 30 * time.Minute, control: "private, immutable"}
}

func isThumbnail(key string) bool {
	return path.Ext(key) == ".jpg"
}

// windowStart returns the last start of a window that is not later than now. The
// windows of different keys are shifted, so the links of a page do not change all at
// once.
func windowStart(key string, window time.Duration, now time.Time) time.Time {
	hash := fnv.New64a()
	_, _ = hash.Write([]byte(key))
	length := int64(window / time.Second)
	shift := int64(hash.Sum64() % uint64(length)) //nolint:gosec // less than the window
	return time.Unix(now.Unix()-(now.Unix()-shift)%length, 0).UTC()
}

// link signs a GET request that works for at least ttl and at most one window longer.
func (s *Storage) link(key string, ttl time.Duration, now time.Time) string {
	rules := cachingOf(key)
	start := windowStart(key, rules.window, now)
	life := rules.window + ttl
	expires := start.Add(life)

	address := s.publicURL
	if isThumbnail(key) {
		address = s.thumbnailURL
	}
	address.Path = "/" + s.bucket + "/" + key

	// The storage copies these two into the headers of its answer, so a cache never
	// keeps a file longer than its link works.
	query := url.Values{
		"response-cache-control": {rules.control},
		"response-expires":       {expires.Format(http.TimeFormat)},
	}
	if s.edgeKey != "" {
		deadline := strconv.FormatInt(expires.Unix(), 10)
		query.Set(edgeExpires, deadline)
		query.Set(edgeSignature, base64.RawURLEncoding.EncodeToString(
			sum([]byte(s.edgeKey), address.Path+"\n"+deadline)))
	}
	return s.presign(address, query, start, life)
}

// presign makes a signed link of AWS Signature Version 4. The library of the storage
// does the same, but always with the current time, so its links never repeat.
func (s *Storage) presign(address url.URL, query url.Values, at time.Time, life time.Duration) string {
	scope := at.Format("20060102") + "/" + s.region + "/s3/aws4_request"
	query.Set("X-Amz-Algorithm", "AWS4-HMAC-SHA256")
	query.Set("X-Amz-Credential", s.accessKey+"/"+scope)
	query.Set("X-Amz-Date", at.Format(amzTime))
	query.Set("X-Amz-Expires", strconv.FormatInt(int64(life/time.Second), 10))
	query.Set("X-Amz-SignedHeaders", "host")
	// The signature needs %20, and Go writes a space in a query as a plus.
	address.RawQuery = strings.ReplaceAll(query.Encode(), "+", "%20")
	address.RawPath = strings.NewReplacer("+", "%20", "%2F", "/").Replace(url.QueryEscape(address.Path))

	request := strings.Join([]string{
		http.MethodGet, address.EscapedPath(), address.RawQuery,
		"host:" + address.Host, "", "host", "UNSIGNED-PAYLOAD",
	}, "\n")
	digest := sha256.Sum256([]byte(request))
	text := strings.Join([]string{
		"AWS4-HMAC-SHA256", at.Format(amzTime), scope, hex.EncodeToString(digest[:]),
	}, "\n")

	key := []byte("AWS4" + s.secretKey)
	for part := range strings.SplitSeq(scope, "/") {
		key = sum(key, part)
	}
	address.RawQuery += "&X-Amz-Signature=" + hex.EncodeToString(sum(key, text))
	return address.String()
}

func sum(key []byte, text string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(text))
	return mac.Sum(nil)
}
