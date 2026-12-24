package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/VasyliskG/lumen-stream/moderation/internal/analysis"
	"github.com/VasyliskG/lumen-stream/moderation/internal/check"
	"github.com/VasyliskG/lumen-stream/moderation/internal/client"
	"github.com/VasyliskG/lumen-stream/moderation/internal/policy"
	"github.com/VasyliskG/lumen-stream/moderation/internal/ratelimit"
	"github.com/VasyliskG/lumen-stream/moderation/internal/storage"
	"github.com/VasyliskG/lumen-stream/moderation/internal/testenv"
)

type object = map[string]any

// syncBuffer collects the log of a server that handles requests in parallel.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type testApp struct {
	url     string
	pool    *pgxpool.Pool
	clients *client.Service
	files   *storage.Storage
	log     *syncBuffer
}

func newTestApp(t *testing.T) *testApp {
	t.Helper()
	return newTestAppWith(t, testenv.Redis(t), false)
}

func newTestAppWith(t *testing.T, rdb *redis.Client, skipImages bool, analyzers ...analysis.Analyzer) *testApp {
	t.Helper()
	pool := testenv.Database(t)
	app := &testApp{pool: pool, clients: client.NewService(pool), files: testenv.Storage(t), log: &syncBuffer{}}
	logger := slog.New(slog.NewTextHandler(app.log, nil))
	settings := policy.NewService(pool)
	srv := httptest.NewServer(NewRouter(Deps{
		Logger:  logger,
		Clients: app.clients,
		Policy:  settings,
		Checks: check.NewService(check.Deps{
			Pool: pool, Files: app.files, Policy: settings,
			Dispatcher: analysis.NewDispatcher(time.Second, analyzers...), SkipImages: skipImages, Logger: logger,
		}),
		Limiter: ratelimit.New(rdb),
	}))
	t.Cleanup(srv.Close)
	app.url = srv.URL
	return app
}

// caller sends requests with one API key.
type caller struct {
	t        *testing.T
	url      string
	key      string
	clientID uuid.UUID
}

func (a *testApp) caller(t *testing.T, perMinute int32, scopes ...client.Scope) *caller {
	t.Helper()
	created, key, err := a.clients.CreateWithKey(context.Background(),
		client.Input{Name: uuid.NewString(), RequestsPerMinute: perMinute, IsActive: true}, scopes)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, key := range a.images(t, created.ID) {
			if err := a.files.Delete(context.Background(), key); err != nil {
				t.Error(err)
			}
		}
	})
	return &caller{t: t, url: a.url, key: key, clientID: created.ID}
}

// images returns the keys of the stored images of a client.
func (a *testApp) images(t *testing.T, clientID uuid.UUID) []string {
	t.Helper()
	keys, err := a.files.Keys(context.Background(), clientID.String()+"/")
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

// want sends a request, checks the status and decodes the answer into out. A
// string body is sent as it is.
func (c *caller) want(status int, method, path string, body, out any) *http.Response {
	c.t.Helper()
	return c.wantWithKey(status, "", method, path, body, out)
}

// wantWithKey is want with an idempotency key.
func (c *caller) wantWithKey(status int, idempotencyKey, method, path string, body, out any) *http.Response {
	c.t.Helper()
	payload, isRaw := body.(string)
	if !isRaw && body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			c.t.Fatal(err)
		}
		payload = string(raw)
	}
	req, err := http.NewRequest(method, c.url+path, strings.NewReader(payload))
	if err != nil {
		c.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	if c.key != "" {
		req.Header.Set("Authorization", "Bearer "+c.key)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != status {
		c.t.Fatalf("%s %s: status = %d, want %d", method, path, resp.StatusCode, status)
	}
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			c.t.Fatalf("%s %s: decode: %v", method, path, err)
		}
	}
	return resp
}

func (c *caller) wantField(field, method, path string, body any) {
	c.t.Helper()
	var got errorBody
	c.want(http.StatusBadRequest, method, path, body, &got)
	if got.Fields[field] == "" {
		c.t.Errorf("%s %s with %v: fields = %v, want %q", method, path, body, got.Fields, field)
	}
}

func TestHealthz(t *testing.T) {
	srv := httptest.NewServer(NewRouter(Deps{Logger: slog.New(slog.DiscardHandler)}))
	defer srv.Close()
	c := &caller{t: t, url: srv.URL}
	c.want(http.StatusOK, "GET", "/healthz", nil, nil)
	c.want(http.StatusNotFound, "GET", "/nope", nil, nil)
}

func TestKeyIsRequired(t *testing.T) {
	app := newTestApp(t)
	nobody := &caller{t: t, url: app.url}
	resp := nobody.want(http.StatusUnauthorized, "GET", "/v1/thresholds", nil, nil)
	if got := resp.Header.Get("WWW-Authenticate"); got != "Bearer" {
		t.Errorf("WWW-Authenticate = %q, want Bearer", got)
	}
	stranger := &caller{t: t, url: app.url, key: "lsm_unknown"}
	stranger.want(http.StatusUnauthorized, "GET", "/v1/clients", nil, nil)
}

func TestScopes(t *testing.T) {
	app := newTestApp(t)
	id := uuid.NewString()
	routes := []struct {
		method, path string
		scope        client.Scope
	}{
		{"POST", "/v1/checks", client.ScopeCheck},
		{"GET", "/v1/checks", client.ScopeReview},
		{"GET", "/v1/checks/" + id, client.ScopeCheck},
		{"PUT", "/v1/checks/" + id + "/decision", client.ScopeReview},
		{"GET", "/v1/rules", client.ScopeConfigure},
		{"POST", "/v1/rules", client.ScopeConfigure},
		{"PUT", "/v1/rules/" + id, client.ScopeConfigure},
		{"DELETE", "/v1/rules/" + id, client.ScopeConfigure},
		{"GET", "/v1/thresholds", client.ScopeConfigure},
		{"PUT", "/v1/thresholds", client.ScopeConfigure},
		{"GET", "/v1/clients", client.ScopeAdmin},
		{"POST", "/v1/clients", client.ScopeAdmin},
		{"PUT", "/v1/clients/" + id, client.ScopeAdmin},
		{"GET", "/v1/clients/" + id + "/keys", client.ScopeAdmin},
		{"POST", "/v1/clients/" + id + "/keys", client.ScopeAdmin},
		{"DELETE", "/v1/clients/" + id + "/keys/" + id, client.ScopeAdmin},
	}
	all := []client.Scope{client.ScopeCheck, client.ScopeReview, client.ScopeConfigure, client.ScopeAdmin}
	nobody := &caller{t: t, url: app.url}
	for _, route := range routes {
		nobody.want(http.StatusUnauthorized, route.method, route.path, nil, nil)
		var others []client.Scope
		for _, scope := range all {
			if scope != route.scope {
				others = append(others, scope)
			}
		}
		app.caller(t, 100, others...).want(http.StatusForbidden, route.method, route.path, nil, nil)
	}
	app.caller(t, 100, client.ScopeConfigure).want(http.StatusOK, "GET", "/v1/thresholds", nil, nil)
	app.caller(t, 100, client.ScopeAdmin).want(http.StatusOK, "GET", "/v1/clients", nil, nil)
}

func TestClients(t *testing.T) {
	app := newTestApp(t)
	admin := app.caller(t, 1000, client.ScopeAdmin)

	var created clientBody
	admin.want(http.StatusCreated, "POST", "/v1/clients",
		object{"name": " Forum ", "requestsPerMinute": 5, "isActive": true}, &created)
	if created.Name != "Forum" || created.RequestsPerMinute != 5 || !created.IsActive || created.CreatedAt.IsZero() {
		t.Errorf("created client = %+v", created)
	}
	path := "/v1/clients/" + created.ID.String()

	var updated clientBody
	admin.want(http.StatusOK, "PUT", path, object{"name": "Forum 2", "requestsPerMinute": 7, "isActive": false}, &updated)
	if updated.ID != created.ID || updated.Name != "Forum 2" || updated.RequestsPerMinute != 7 || updated.IsActive {
		t.Errorf("updated client = %+v", updated)
	}

	var list []clientBody
	admin.want(http.StatusOK, "GET", "/v1/clients", nil, &list)
	if len(list) != 2 || list[0].ID != admin.clientID || !reflect.DeepEqual(list[1], updated) {
		t.Errorf("clients = %+v, want the administrator and %+v", list, updated)
	}

	other := object{"name": "Shop", "requestsPerMinute": 5, "isActive": true}
	admin.want(http.StatusCreated, "POST", "/v1/clients", other, nil)
	admin.want(http.StatusConflict, "POST", "/v1/clients", other, nil)
	admin.want(http.StatusConflict, "PUT", path, other, nil)
	admin.want(http.StatusNotFound, "PUT", "/v1/clients/"+uuid.NewString(),
		object{"name": "Nobody", "requestsPerMinute": 5, "isActive": true}, nil)
	admin.want(http.StatusNotFound, "PUT", "/v1/clients/7", other, nil)

	admin.wantField("name", "POST", "/v1/clients", object{"name": " ", "requestsPerMinute": 5, "isActive": true})
	admin.wantField("requestsPerMinute", "POST", "/v1/clients", object{"name": "A", "requestsPerMinute": 10001, "isActive": true})
	admin.wantField("requestsPerMinute", "POST", "/v1/clients", object{"name": "A", "isActive": true})
	admin.wantField("isActive", "PUT", path, object{"name": "A", "requestsPerMinute": 5})
	admin.want(http.StatusBadRequest, "POST", "/v1/clients", "{", nil)
}

func TestKeys(t *testing.T) {
	app := newTestApp(t)
	admin := app.caller(t, 1000, client.ScopeAdmin)
	owner := app.caller(t, 1000, client.ScopeCheck)
	path := "/v1/clients/" + owner.clientID.String() + "/keys"

	var issued newKeyBody
	admin.want(http.StatusCreated, "POST", path, object{"scopes": []string{"configure", "review"}}, &issued)
	if len(issued.Key) < 40 || !strings.HasPrefix(issued.Key, issued.Prefix) || issued.RevokedAt != nil {
		t.Errorf("issued key = %+v", issued)
	}

	var keys []object
	admin.want(http.StatusOK, "GET", path, nil, &keys)
	if len(keys) != 2 || keys[1]["prefix"] != issued.Prefix || keys[1]["key"] != nil {
		t.Errorf("keys = %v, want two without the full key", keys)
	}

	// The database keeps only the hash and the prefix.
	var prefix string
	var hash []byte
	err := app.pool.QueryRow(context.Background(),
		"SELECT prefix, key_hash FROM api_keys WHERE id = $1", issued.ID).Scan(&prefix, &hash)
	if err != nil {
		t.Fatal(err)
	}
	if sum := sha256.Sum256([]byte(issued.Key)); !bytes.Equal(hash, sum[:]) || len(prefix) != 12 {
		t.Errorf("stored prefix = %q, hash = %x, want 12 characters and the SHA-256 of the key", prefix, hash)
	}

	user := &caller{t: t, url: app.url, key: issued.Key}
	user.want(http.StatusOK, "GET", "/v1/thresholds", nil, nil)

	keyPath := path + "/" + issued.ID.String()
	admin.want(http.StatusNotFound, "DELETE", "/v1/clients/"+admin.clientID.String()+"/keys/"+issued.ID.String(), nil, nil)
	user.want(http.StatusOK, "GET", "/v1/thresholds", nil, nil)
	admin.want(http.StatusNoContent, "DELETE", keyPath, nil, nil)
	user.want(http.StatusUnauthorized, "GET", "/v1/thresholds", nil, nil)

	var revoked, again []keyBody
	admin.want(http.StatusOK, "GET", path, nil, &revoked)
	admin.want(http.StatusNoContent, "DELETE", keyPath, nil, nil)
	admin.want(http.StatusOK, "GET", path, nil, &again)
	if revoked[1].RevokedAt == nil || !reflect.DeepEqual(revoked, again) {
		t.Errorf("keys after revoking = %+v, after revoking twice = %+v", revoked, again)
	}

	nobody := "/v1/clients/" + uuid.NewString() + "/keys"
	admin.want(http.StatusNotFound, "GET", nobody, nil, nil)
	admin.want(http.StatusNotFound, "POST", nobody, object{"scopes": []string{"check"}}, nil)
	for _, scopes := range [][]string{nil, {}, {"root"}, {"check", "check"}} {
		admin.wantField("scopes", "POST", path, object{"scopes": scopes})
	}
}

func TestDisabledClient(t *testing.T) {
	app := newTestApp(t)
	admin := app.caller(t, 1000, client.ScopeAdmin)
	user := app.caller(t, 1000, client.ScopeConfigure)
	set := func(isActive bool) {
		t.Helper()
		admin.want(http.StatusOK, "PUT", "/v1/clients/"+user.clientID.String(),
			object{"name": "User", "requestsPerMinute": 1000, "isActive": isActive}, nil)
	}

	user.want(http.StatusOK, "GET", "/v1/thresholds", nil, nil)
	set(false)
	user.want(http.StatusUnauthorized, "GET", "/v1/thresholds", nil, nil)
	set(true)
	user.want(http.StatusOK, "GET", "/v1/thresholds", nil, nil)
}

func TestThresholds(t *testing.T) {
	app := newTestApp(t)
	first := app.caller(t, 1000, client.ScopeConfigure)
	second := app.caller(t, 1000, client.ScopeConfigure)
	const path = "/v1/thresholds"

	read := func(c *caller) []thresholdBody {
		t.Helper()
		var got []thresholdBody
		c.want(http.StatusOK, "GET", path, nil, &got)
		return got
	}
	if got := read(first); got == nil || len(got) != 0 {
		t.Errorf("new client: thresholds = %v, want []", got)
	}

	want := []thresholdBody{{"spam", 0.35, 0.8}, {"toxicity", 0, 1}}
	var saved []thresholdBody
	first.want(http.StatusOK, "PUT", path, []thresholdBody{want[1], want[0]}, &saved)
	if !reflect.DeepEqual(saved, want) || !reflect.DeepEqual(read(first), want) {
		t.Errorf("saved = %v, read = %v, want %v", saved, read(first), want)
	}
	if got := read(second); len(got) != 0 {
		t.Errorf("another client sees %v", got)
	}
	second.want(http.StatusOK, "PUT", path, []thresholdBody{{"spam", 0.1, 0.2}}, nil)
	if got := read(first); !reflect.DeepEqual(got, want) {
		t.Errorf("another client changed the thresholds to %v", got)
	}

	first.wantField("0.reviewAt", "PUT", path, []thresholdBody{{"spam", 0.9, 0.8}})
	first.wantField("0.rejectAt", "PUT", path, []thresholdBody{{"spam", 0.9, 1.1}})
	first.wantField("0.reviewAt", "PUT", path, []thresholdBody{{"spam", -0.1, 0.8}})
	first.wantField("0.category", "PUT", path, []thresholdBody{{"", 0.1, 0.8}})
	first.wantField("1.category", "PUT", path, []thresholdBody{{"spam", 0.1, 0.8}, {"spam", 0.2, 0.8}})
	first.wantField("0.rejectAt", "PUT", path, []object{{"category": "spam", "reviewAt": 0.5}})
	first.want(http.StatusBadRequest, "PUT", path, "null", nil)
	var many []thresholdBody
	for i := range 51 {
		many = append(many, thresholdBody{Category: strconv.Itoa(i), RejectAt: 1})
	}
	first.wantField("thresholds", "PUT", path, many)
	if got := read(first); !reflect.DeepEqual(got, want) {
		t.Errorf("a rejected request changed the thresholds to %v", got)
	}

	first.want(http.StatusOK, "PUT", path, []thresholdBody{}, nil)
	if got := read(first); len(got) != 0 {
		t.Errorf("after clearing: thresholds = %v", got)
	}
}

func TestParallelThresholds(t *testing.T) {
	app := newTestApp(t)
	c := app.caller(t, 1000, client.ScopeConfigure)
	service := policy.NewService(app.pool)

	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			_, err := service.SetThresholds(context.Background(), c.clientID,
				[]policy.Threshold{{Category: "spam", RejectAt: 1}, {Category: fmt.Sprint(i), RejectAt: 1}})
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	got, err := service.Thresholds(context.Background(), c.clientID)
	if err != nil || len(got) != 2 {
		t.Errorf("thresholds = %v, %v, want the two of one request", got, err)
	}
}

func TestRateLimit(t *testing.T) {
	app := newTestApp(t)
	limited := app.caller(t, 2, client.ScopeConfigure)
	other := app.caller(t, 2, client.ScopeConfigure)

	limited.want(http.StatusOK, "GET", "/v1/thresholds", nil, nil)
	limited.want(http.StatusForbidden, "GET", "/v1/clients", nil, nil)
	resp := limited.want(http.StatusTooManyRequests, "GET", "/v1/thresholds", nil, nil)
	if wait, err := strconv.Atoi(resp.Header.Get("Retry-After")); err != nil || wait < 1 || wait > 60 {
		t.Errorf("Retry-After = %q, want 1 to 60", resp.Header.Get("Retry-After"))
	}

	// All keys of a client share its limit, other clients have their own.
	_, key, err := app.clients.CreateKey(context.Background(), limited.clientID, []client.Scope{client.ScopeConfigure})
	if err != nil {
		t.Fatal(err)
	}
	second := &caller{t: t, url: app.url, key: key}
	second.want(http.StatusTooManyRequests, "GET", "/v1/thresholds", nil, nil)
	other.want(http.StatusOK, "GET", "/v1/thresholds", nil, nil)
}

func TestRedisIsDown(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", MaxRetries: -1})
	defer func() { _ = rdb.Close() }()
	app := newTestAppWith(t, rdb, false)
	app.caller(t, 1, client.ScopeConfigure).want(http.StatusOK, "GET", "/v1/thresholds", nil, nil)
	if !strings.Contains(app.log.String(), "rate limiter is unavailable") {
		t.Error("the log does not mention the rate limiter")
	}
}

func TestLogHasNoKeys(t *testing.T) {
	app := newTestApp(t)
	admin := app.caller(t, 100, client.ScopeAdmin)
	var issued newKeyBody
	admin.want(http.StatusCreated, "POST", "/v1/clients/"+admin.clientID.String()+"/keys",
		object{"scopes": []string{"check"}}, &issued)
	admin.want(http.StatusOK, "GET", "/v1/clients?key="+admin.key, nil, nil)

	log := app.log.String()
	if !strings.Contains(log, "path=/v1/clients ") {
		t.Errorf("the request is not in the log:\n%s", log)
	}
	if strings.Contains(log, admin.key) || strings.Contains(log, issued.Key) {
		t.Error("the log contains an API key")
	}
}
