package httpapi

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/moderation"
)

const (
	ownPrefix = "lsm_platform"
	ownSecret = ownPrefix + "-own-secret"
)

type fakeKey struct {
	ID        uuid.UUID  `json:"id"`
	Prefix    string     `json:"prefix"`
	Scopes    []string   `json:"scopes"`
	CreatedAt time.Time  `json:"createdAt"`
	RevokedAt *time.Time `json:"revokedAt"`
	client    uuid.UUID
}

// fakeClients is the part of fakeModeration that keeps clients and keys.
type fakeClients struct {
	clients []moderationClientBody
	keys    []*fakeKey
	// When set, requests about clients answer with this.
	clientRefusal *refusal
}

func (f *fakeModeration) handleClients(t *testing.T, handle func(string, func(http.ResponseWriter, *http.Request))) {
	own := moderationClientBody{ID: uuid.New(), Name: "platform", RequestsPerMinute: 600, IsActive: true, CreatedAt: time.Now()}
	f.clients = []moderationClientBody{own}
	f.keys = []*fakeKey{{ID: uuid.New(), Prefix: ownPrefix, Scopes: []string{"admin"}, CreatedAt: time.Now(), client: own.ID}}

	on := func(pattern string, answer func(r *http.Request) (int, any)) {
		handle(pattern, func(w http.ResponseWriter, r *http.Request) {
			f.mu.Lock()
			defer f.mu.Unlock()
			if r.Header.Get("Authorization") != "Bearer "+ownSecret {
				t.Errorf("%s: wrong key", pattern)
			}
			if f.clientRefusal != nil {
				writeJSON(w, f.clientRefusal.status, f.clientRefusal.body)
				return
			}
			status, body := answer(r)
			if body == nil {
				w.WriteHeader(status)
				return
			}
			writeJSON(w, status, body)
		})
	}
	read := func(r *http.Request, dst any) {
		if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
			t.Error(err)
		}
	}
	on("GET /v1/clients", func(*http.Request) (int, any) { return http.StatusOK, f.clients })
	on("POST /v1/clients", func(r *http.Request) (int, any) {
		var c moderationClientBody
		read(r, &c)
		if slices.ContainsFunc(f.clients, func(other moderationClientBody) bool { return other.Name == c.Name }) {
			return http.StatusConflict, errorBody{Error: "taken"}
		}
		c.ID, c.CreatedAt = uuid.New(), time.Now()
		f.clients = append(f.clients, c)
		return http.StatusCreated, c
	})
	on("PUT /v1/clients/{id}", func(r *http.Request) (int, any) {
		var in moderationClientBody
		read(r, &in)
		i := slices.IndexFunc(f.clients, func(c moderationClientBody) bool { return c.ID.String() == r.PathValue("id") })
		if i < 0 {
			return http.StatusNotFound, errorBody{Error: "client not found"}
		}
		in.ID, in.CreatedAt = f.clients[i].ID, f.clients[i].CreatedAt
		f.clients[i] = in
		return http.StatusOK, in
	})
	on("GET /v1/clients/{id}/keys", func(r *http.Request) (int, any) {
		if !slices.ContainsFunc(f.clients, func(c moderationClientBody) bool { return c.ID.String() == r.PathValue("id") }) {
			return http.StatusNotFound, errorBody{Error: "client not found"}
		}
		keys := []*fakeKey{}
		for _, k := range f.keys {
			if k.client.String() == r.PathValue("id") {
				keys = append(keys, k)
			}
		}
		return http.StatusOK, keys
	})
	on("POST /v1/clients/{id}/keys", func(r *http.Request) (int, any) {
		var in fakeKey
		read(r, &in)
		secret := "lsm_" + strings.ReplaceAll(uuid.NewString(), "-", "")
		in.ID, in.CreatedAt, in.Prefix, in.client = uuid.New(), time.Now(), secret[:12], uuid.MustParse(r.PathValue("id"))
		f.keys = append(f.keys, &in)
		return http.StatusCreated, object{
			"id": in.ID, "prefix": in.Prefix, "scopes": in.Scopes, "createdAt": in.CreatedAt, "revokedAt": nil, "key": secret,
		}
	})
	on("DELETE /v1/clients/{id}/keys/{key}", func(r *http.Request) (int, any) {
		for _, k := range f.keys {
			if k.ID.String() == r.PathValue("key") {
				now := time.Now()
				k.RevokedAt = &now
			}
		}
		return http.StatusNoContent, nil
	})
}

func (f *fakeModeration) managed(t *testing.T, app *testApp) *moderation.Clients {
	t.Helper()
	client, err := moderation.NewClient(f.url, ownSecret)
	if err != nil {
		t.Fatal(err)
	}
	return moderation.NewClients(app.pool, client, app.logger)
}

func clientInput(name string, limit int, isActive bool) object {
	return object{"name": name, "requestsPerMinute": limit, "isActive": isActive}
}

const clientsPath = "/admin/moderation-clients"

func TestModerationClients(t *testing.T) {
	app := newTestApp(t)
	admin, user := app.admin(t)

	var created, updated moderationClientBody
	admin.want(http.StatusCreated, "POST", clientsPath, clientInput("blog", 60, true), &created)
	path := clientsPath + "/" + created.ID.String()
	var taken errorBody
	admin.want(http.StatusConflict, "POST", clientsPath, clientInput("blog", 60, true), &taken)
	if taken.Fields["name"] == "" {
		t.Errorf("fields = %v, want the name", taken.Fields)
	}
	for range 2 { // a repeated request changes nothing
		admin.want(http.StatusOK, "PUT", path, clientInput("blog", 120, false), &updated)
	}
	if updated.RequestsPerMinute != 120 || updated.IsActive {
		t.Errorf("client = %+v", updated)
	}
	admin.want(http.StatusBadRequest, "PUT", path, object{"name": "blog", "requestsPerMinute": 1}, nil)
	admin.want(http.StatusNotFound, "PUT", clientsPath+"/"+uuid.NewString(), clientInput("x", 1, true), nil)
	admin.want(http.StatusNotFound, "GET", clientsPath+"/"+uuid.NewString()+"/keys", nil, nil)
	var clients []moderationClientBody
	admin.want(http.StatusOK, "GET", clientsPath, nil, &clients)
	if len(clients) != 2 || clients[1].Name != "blog" {
		t.Errorf("clients = %+v", clients)
	}

	var key newModerationKeyBody
	resp := admin.want(http.StatusCreated, "POST", path+"/keys", object{"scopes": []string{"check"}}, &key)
	if got := resp.Header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	if !strings.HasPrefix(key.Key, key.Prefix) || len(key.Key) <= len(key.Prefix) || key.IsOwn {
		t.Errorf("key = %+v", key)
	}
	admin.want(http.StatusBadRequest, "POST", path+"/keys", object{"scopes": []string{}}, nil)
	admin.want(http.StatusNotFound, "POST", clientsPath+"/"+uuid.NewString()+"/keys", object{"scopes": []string{"check"}}, nil)
	for range 2 {
		admin.want(http.StatusNoContent, "DELETE", path+"/keys/"+key.ID.String(), nil, nil)
	}
	admin.want(http.StatusNotFound, "DELETE", path+"/keys/"+uuid.NewString(), nil, nil)
	var keys []moderationKeyBody
	admin.want(http.StatusOK, "GET", path+"/keys", nil, &keys)
	if len(keys) != 1 || keys[0].RevokedAt == nil {
		t.Errorf("keys = %+v", keys)
	}

	var page pageBody[auditEntryBody]
	admin.want(http.StatusOK, "GET", "/admin/audit-log?limit=4", nil, &page)
	actions := []string{}
	for _, e := range page.Items {
		actions = append(actions, e.Action)
		if e.ActorID == nil || *e.ActorID != user.ID {
			t.Errorf("%s: actor = %v", e.Action, e.ActorID)
		}
		if strings.Contains(string(e.Details), key.Key) {
			t.Errorf("%s: the log has the key: %s", e.Action, e.Details)
		}
	}
	want := []string{"moderation.key.revoke", "moderation.key.create", "moderation.client.update", "moderation.client.create"}
	if !slices.Equal(actions, want) {
		t.Fatalf("actions = %v, want %v", actions, want)
	}
	var details struct {
		After struct{ Client, Prefix string }
	}
	if err := json.Unmarshal(page.Items[1].Details, &details); err != nil || details.After.Client != "blog" || details.After.Prefix != key.Prefix {
		t.Errorf("details = %s", page.Items[1].Details)
	}
}

func TestModerationOwnKey(t *testing.T) {
	app := newTestApp(t)
	admin, _ := app.admin(t)
	own := app.moderation.clients[0]
	path := clientsPath + "/" + own.ID.String()
	var keys []moderationKeyBody
	admin.want(http.StatusOK, "GET", path+"/keys", nil, &keys)
	if len(keys) != 1 || !keys[0].IsOwn {
		t.Fatalf("keys = %+v, want the own one", keys)
	}
	for _, request := range []struct {
		method, path string
		body         any
		code         string
	}{
		{"DELETE", path + "/keys/" + keys[0].ID.String(), nil, "own_key"},
		{"PUT", path, clientInput("platform", 600, false), "own_key"},
		{"PUT", path, clientInput("platform", 5, true), "own_limit"},
	} {
		var got errorBody
		admin.want(http.StatusConflict, request.method, request.path, request.body, &got)
		if got.Code != request.code {
			t.Errorf("%s: code = %q, want %q", request.method, got.Code, request.code)
		}
	}
	if !app.moderation.clients[0].IsActive || app.moderation.keys[0].RevokedAt != nil {
		t.Error("the platform has lost its access")
	}
	// The limit and other keys of the same client can be changed.
	admin.want(http.StatusOK, "PUT", path, clientInput("platform", 900, true), nil)
	// A limit that is low already does not get in the way of other changes.
	app.moderation.clients[0].RequestsPerMinute = 30
	admin.want(http.StatusOK, "PUT", path, clientInput("site", 30, true), nil)
	var other newModerationKeyBody
	admin.want(http.StatusCreated, "POST", path+"/keys", object{"scopes": []string{"check"}}, &other)
	admin.want(http.StatusNoContent, "DELETE", path+"/keys/"+other.ID.String(), nil, nil)
}

func TestModerationClientsUnavailable(t *testing.T) {
	app := newTestApp(t)
	admin, _ := app.admin(t)
	own := app.moderation.clients[0].ID.String()
	check := func(status int, code string) {
		t.Helper()
		for _, request := range []struct {
			method, path string
			body         any
		}{
			{"GET", clientsPath, nil},
			{"POST", clientsPath, clientInput("blog", 60, true)},
			{"PUT", clientsPath + "/" + own, clientInput("platform", 60, true)},
			{"GET", clientsPath + "/" + own + "/keys", nil},
			{"POST", clientsPath + "/" + own + "/keys", object{"scopes": []string{"check"}}},
			{"DELETE", clientsPath + "/" + own + "/keys/" + uuid.NewString(), nil},
		} {
			var got errorBody
			admin.want(status, request.method, request.path, request.body, &got)
			if got.Code != code || strings.Contains(got.Error, "secret") {
				t.Errorf("%s %s: %+v, want the code %q", request.method, request.path, got, code)
			}
		}
	}
	for status, code := range map[int]string{401: "wrong_key", 403: "no_admin_scope", 429: "", 500: ""} {
		app.moderation.set(func() { app.moderation.clientRefusal = &refusal{status, object{"error": "secret"}} })
		check(http.StatusBadGateway, code)
	}

	srv := httptest.NewServer(withContract(t, NewRouter(Deps{
		Logger: app.logger, Identity: app.identity, Limiter: app.limiter, TrustedProxies: 1,
		Clients: moderation.NewClients(app.pool, nil, app.logger),
	})))
	t.Cleanup(srv.Close)
	app.url = srv.URL
	admin, _ = app.admin(t)
	check(http.StatusBadGateway, "not_connected")
	if got := app.settingsAudit(t); len(got) != 0 {
		t.Errorf("audit = %+v, want no entries", got)
	}
}

// The service has the key already, so the log of the server must tell about it,
// but without the key.
func TestModerationKeyWithoutAuditLog(t *testing.T) {
	app := newTestApp(t)
	var log bytes.Buffer
	app.logger = slog.New(slog.NewTextHandler(&log, nil))
	srv := httptest.NewServer(withContract(t, NewRouter(Deps{
		Logger: app.logger, Identity: app.identity, Limiter: app.limiter, TrustedProxies: 1, Clients: app.moderation.managed(t, app),
	})))
	t.Cleanup(srv.Close)
	app.url = srv.URL
	admin, user := app.admin(t)
	if _, err := app.pool.Exec(t.Context(), "ALTER TABLE audit_log RENAME TO broken"); err != nil {
		t.Fatal(err)
	}
	path := clientsPath + "/" + app.moderation.clients[0].ID.String() + "/keys"
	var got map[string]any
	admin.want(http.StatusInternalServerError, "POST", path, object{"scopes": []string{"check"}}, &got)
	if got["key"] != nil {
		t.Error("the answer has the key")
	}
	created := app.moderation.keys[1]
	for _, want := range []string{"not in the audit log", user.ID.String(), "moderation.key.create", created.ID.String()} {
		if !strings.Contains(log.String(), want) {
			t.Errorf("log = %q, want %q", log.String(), want)
		}
	}
	if strings.Contains(log.String(), created.Prefix) || strings.Contains(log.String(), ownPrefix) {
		t.Errorf("log = %q, want no keys", log.String())
	}
}
