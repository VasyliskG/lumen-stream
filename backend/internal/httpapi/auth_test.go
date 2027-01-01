package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/VasyliskG/lumen-stream/backend/internal/audit"
	"github.com/VasyliskG/lumen-stream/backend/internal/catalog"
	"github.com/VasyliskG/lumen-stream/backend/internal/channel"
	"github.com/VasyliskG/lumen-stream/backend/internal/comment"
	"github.com/VasyliskG/lumen-stream/backend/internal/complaint"
	"github.com/VasyliskG/lumen-stream/backend/internal/history"
	"github.com/VasyliskG/lumen-stream/backend/internal/identity"
	"github.com/VasyliskG/lumen-stream/backend/internal/notification"
	"github.com/VasyliskG/lumen-stream/backend/internal/playlist"
	"github.com/VasyliskG/lumen-stream/backend/internal/post"
	"github.com/VasyliskG/lumen-stream/backend/internal/ratelimit"
	"github.com/VasyliskG/lumen-stream/backend/internal/recommendation"
	"github.com/VasyliskG/lumen-stream/backend/internal/social"
	"github.com/VasyliskG/lumen-stream/backend/internal/stats"
	"github.com/VasyliskG/lumen-stream/backend/internal/storage"
	"github.com/VasyliskG/lumen-stream/backend/internal/subtitle"
	"github.com/VasyliskG/lumen-stream/backend/internal/testenv"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

const testPassword = "long enough password"

type testApp struct {
	url      string
	pool     *pgxpool.Pool
	identity *identity.Service
	files    *storage.Storage
	limiter  *ratelimit.Limiter
	logger   *slog.Logger
	// moderation is a stand-in for the moderation service.
	moderation *fakeModeration
	notifier   *notification.Notifier
	// cutRedis breaks the connections of the hub to Redis.
	cutRedis func()
	// stop does what the api command does before the shutdown.
	stop func()
	srv  *httptest.Server
}

func newTestApp(t *testing.T) *testApp {
	t.Helper()
	return startTestApp(t, false)
}

func startTestApp(t *testing.T, hasMail bool) *testApp {
	t.Helper()
	pool := testenv.Database(t)
	app := &testApp{
		pool: pool, identity: identity.NewService(pool, hasMail), files: testenv.Storage(t),
		limiter: ratelimit.New(testenv.Redis(t)), logger: slog.New(slog.DiscardHandler), moderation: newFakeModeration(t),
	}
	rdb, cut := breakableRedis(t)
	signals := notification.NewSignals(testenv.Redis(t))
	hub := notification.NewHub(rdb, app.logger)
	ctx, stop := context.WithCancel(context.Background())
	t.Cleanup(stop)
	go hub.Run(ctx)
	app.notifier, app.cutRedis, app.stop = notification.NewNotifier(pool, signals, app.logger), cut, stop
	srv := httptest.NewServer(withContract(t, NewRouter(Deps{
		Logger:         app.logger,
		Identity:       app.identity,
		Catalog:        catalog.NewService(pool, app.files),
		Channels:       channel.NewService(pool),
		Videos:         video.NewService(pool, app.files),
		Subtitles:      subtitle.NewService(pool),
		Social:         social.NewService(pool),
		Comments:       comment.NewService(pool),
		History:        history.NewService(pool, app.files),
		Playlists:      playlist.NewService(pool, app.files),
		Posts:          post.NewService(pool, app.files),
		Stats:          stats.NewService(pool),
		Recommender:    recommendation.NewService(pool, app.files, testenv.Redis(t)),
		Moderation:     app.moderation.queue(t, app),
		Rules:          app.moderation.settings(t, app),
		Clients:        app.moderation.managed(t, app),
		Complaints:     complaint.NewService(pool),
		Audit:          audit.NewLog(pool),
		Notifications:  notification.NewService(pool, signals, app.logger),
		Hub:            hub,
		StreamPing:     100 * time.Millisecond,
		Limiter:        app.limiter,
		TrustedProxies: 1,
	})))
	t.Cleanup(srv.Close)
	t.Cleanup(stop) // runs first, so the server does not wait for open streams
	app.srv, app.url = srv, srv.URL
	return app
}

// client is a browser with its own cookies and address.
type client struct {
	t    *testing.T
	http *http.Client
	url  string
	ip   string
}

func (a *testApp) client(t *testing.T) *client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	ip := fmt.Sprintf("10.%d.%d.%d", rand.IntN(256), rand.IntN(256), rand.IntN(256))
	return &client{t: t, http: &http.Client{Jar: jar}, url: a.url + "/api/v1", ip: ip}
}

func (c *client) do(method, path string, body, out any, header ...string) *http.Response {
	c.t.Helper()
	var payload bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&payload).Encode(body); err != nil {
			c.t.Fatal(err)
		}
	}
	req, err := http.NewRequest(method, c.url+path, &payload)
	if err != nil {
		c.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-For", "198.51.100.7, "+c.ip)
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			c.t.Fatalf("%s %s: decode: %v", method, path, err)
		}
	}
	return resp
}

func (c *client) want(status int, method, path string, body, out any) *http.Response {
	c.t.Helper()
	resp := c.do(method, path, body, out)
	if resp.StatusCode != status {
		c.t.Fatalf("%s %s: status = %d, want %d", method, path, resp.StatusCode, status)
	}
	return resp
}

type object = map[string]any

func newEmail() string {
	return uuid.NewString() + "@example.com"
}

func (c *client) register(email string) userBody {
	c.t.Helper()
	var user userBody
	c.want(http.StatusCreated, "POST", "/auth/register",
		object{"email": email, "password": testPassword, "displayName": "Тест"}, &user)
	return user
}

// admin registers a user and gives it the admin role.
func (a *testApp) admin(t *testing.T) (*client, userBody) {
	t.Helper()
	c := a.client(t)
	user := c.register(newEmail())
	if _, err := a.identity.GrantRole(context.Background(), user.Email, identity.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	return c, user
}

func TestRegisterLoginLogout(t *testing.T) {
	app := newTestApp(t)
	c := app.client(t)
	email := newEmail()

	c.want(http.StatusUnauthorized, "GET", "/me", nil, nil)
	created := c.register(email)
	if len(created.Roles) != 1 || created.Roles[0] != identity.RoleViewer {
		t.Errorf("roles = %v, want [viewer]", created.Roles)
	}

	var me userBody
	c.want(http.StatusOK, "GET", "/me", nil, &me)
	if me.ID != created.ID || me.Email != email || me.DisplayName != "Тест" {
		t.Errorf("GET /me = %+v, want the registered user", me)
	}

	c.want(http.StatusNoContent, "POST", "/auth/logout", nil, nil)
	c.want(http.StatusUnauthorized, "GET", "/me", nil, nil)

	resp := c.want(http.StatusOK, "POST", "/auth/login",
		object{"email": strings.ToUpper(email), "password": testPassword}, nil)
	cookie := resp.Cookies()[0]
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" {
		t.Errorf("session cookie is not protected: %v", cookie)
	}
	c.want(http.StatusOK, "GET", "/me", nil, nil)

	var stored int
	err := app.pool.QueryRow(context.Background(),
		"SELECT count(*) FROM sessions WHERE token_hash = convert_to($1, 'UTF8')", cookie.Value).Scan(&stored)
	if err != nil {
		t.Fatal(err)
	}
	if stored != 0 {
		t.Error("the session token is stored without hashing")
	}
}

func TestRegisterRejectsInvalidInput(t *testing.T) {
	c := newTestApp(t).client(t)

	var body errorBody
	c.want(http.StatusBadRequest, "POST", "/auth/register",
		object{"email": "Name <a@example.com>", "password": "short", "displayName": "x"}, &body)
	for _, field := range []string{"email", "password", "displayName"} {
		if body.Fields[field] == "" {
			t.Errorf("no message for field %s", field)
		}
	}
	c.want(http.StatusBadRequest, "POST", "/auth/register", object{"unknown": 1}, nil)
	if resp := c.do("POST", "/auth/register", object{}, nil, "Content-Type", "text/plain"); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("text/plain: status = %d, want 400", resp.StatusCode)
	}

	email := newEmail()
	c.register(email)
	c.want(http.StatusConflict, "POST", "/auth/register",
		object{"email": strings.ToUpper(email), "password": testPassword, "displayName": "Інший"}, nil)
}

func TestLoginFailures(t *testing.T) {
	app := newTestApp(t)
	email := newEmail()
	app.client(t).register(email)
	c := app.client(t)

	var unknown, wrong errorBody
	c.want(http.StatusUnauthorized, "POST", "/auth/login", object{"email": newEmail(), "password": testPassword}, &unknown)
	c.want(http.StatusUnauthorized, "POST", "/auth/login", object{"email": email, "password": "wrong"}, &wrong)
	if unknown.Error != wrong.Error {
		t.Errorf("responses reveal whether the account exists: %q and %q", unknown.Error, wrong.Error)
	}

	for range loginEmailLimit.Max - 1 {
		c.want(http.StatusUnauthorized, "POST", "/auth/login", object{"email": email, "password": "wrong"}, nil)
	}
	resp := c.want(http.StatusTooManyRequests, "POST", "/auth/login", object{"email": email, "password": testPassword}, nil)
	if resp.Header.Get("Retry-After") == "" {
		t.Error("Retry-After is missing")
	}
	// The owner signs in from another address.
	app.client(t).want(http.StatusOK, "POST", "/auth/login", object{"email": email, "password": testPassword}, nil)
}

func TestSignInIsLimitedWithoutRedis(t *testing.T) {
	app := newTestApp(t)
	email := newEmail()
	app.client(t).register(email)

	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1"}) // nothing listens there
	t.Cleanup(func() { _ = rdb.Close() })
	srv := httptest.NewServer(withContract(t, NewRouter(Deps{
		Logger: app.logger, Identity: app.identity, Catalog: catalog.NewService(app.pool, app.files),
		Limiter: ratelimit.New(rdb), TrustedProxies: 1,
	})))
	t.Cleanup(srv.Close)
	client := func() *client {
		c := app.client(t)
		c.url = srv.URL + "/api/v1"
		return c
	}

	c := client()
	login := func(status int, password string) {
		t.Helper()
		c.want(status, "POST", "/auth/login", object{"email": email, "password": password}, nil)
	}
	login(http.StatusUnauthorized, "wrong")
	login(http.StatusOK, testPassword) // forgets the failure
	for range loginEmailLimit.Max {
		login(http.StatusUnauthorized, "wrong")
	}
	login(http.StatusTooManyRequests, testPassword)

	c = client()
	for range registerLimit.Max {
		c.register(newEmail())
	}
	resp := c.want(http.StatusTooManyRequests, "POST", "/auth/register",
		object{"email": newEmail(), "password": testPassword, "displayName": "Тест"}, nil)
	if resp.Header.Get("Retry-After") == "" {
		t.Error("Retry-After is missing")
	}

	// The other limits let everyone through.
	for range searchLimit.Max + 1 {
		c.want(http.StatusOK, "GET", "/videos?q=x", nil, nil)
	}
}

func TestCrossOriginRequestIsRejected(t *testing.T) {
	c := newTestApp(t).client(t)
	c.register(newEmail())

	resp := c.do("POST", "/auth/logout", nil, nil, "Sec-Fetch-Site", "cross-site", "Origin", "https://evil.example")
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("status = %d, want 403", resp.StatusCode)
	}
	c.want(http.StatusOK, "GET", "/me", nil, nil)
}

func TestFavouriteCategories(t *testing.T) {
	app := newTestApp(t)
	c := app.client(t)
	user := c.register(newEmail())

	var categories []struct {
		ID int16 `json:"id"`
	}
	c.want(http.StatusOK, "GET", "/categories", nil, &categories)
	if len(categories) < 3 {
		t.Fatalf("got %d categories, want the default ones", len(categories))
	}
	first, second, third := categories[0].ID, categories[1].ID, categories[2].ID

	c.want(http.StatusNoContent, "PUT", "/me/categories", object{"categoryIds": []int16{first, second}}, nil)
	c.want(http.StatusNoContent, "PUT", "/me/categories", object{"categoryIds": []int16{third}}, nil)
	c.want(http.StatusBadRequest, "PUT", "/me/categories", object{"categoryIds": []int16{first, 9999}}, nil)
	c.want(http.StatusBadRequest, "PUT", "/me/categories", object{}, nil)

	var saved []int16
	err := app.pool.QueryRow(context.Background(),
		"SELECT array_agg(category_id) FROM user_categories WHERE user_id = $1", user.ID).Scan(&saved)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved) != 1 || saved[0] != third {
		t.Errorf("saved categories = %v, want [%d]", saved, third)
	}

	c.want(http.StatusNoContent, "PUT", "/me/categories", object{"categoryIds": []int16{}}, nil)
}

func TestAdminChangesUsers(t *testing.T) {
	app := newTestApp(t)
	admin, adminUser := app.admin(t)
	viewer := app.client(t)
	email := newEmail()
	user := viewer.register(email)
	path := "/admin/users/" + user.ID.String()

	viewer.want(http.StatusForbidden, "GET", "/admin/users", nil, nil)
	viewer.want(http.StatusForbidden, "PATCH", path, object{"roles": []string{"admin"}}, nil)
	app.client(t).want(http.StatusUnauthorized, "GET", "/admin/users", nil, nil)

	var updated adminUserBody
	admin.want(http.StatusOK, "PATCH", path, object{"roles": []string{"moderator"}}, &updated)
	if fmt.Sprint(updated.Roles) != "[moderator viewer]" {
		t.Errorf("roles = %v, want [moderator viewer]", updated.Roles)
	}
	admin.want(http.StatusBadRequest, "PATCH", path, object{"roles": []string{"root"}}, nil)
	admin.want(http.StatusBadRequest, "PATCH", path, object{"roles": []string{}}, nil)
	admin.want(http.StatusBadRequest, "PATCH", path, object{}, nil)
	admin.want(http.StatusNotFound, "PATCH", "/admin/users/1", object{"isBlocked": true}, nil)
	admin.want(http.StatusNotFound, "PATCH", "/admin/users/"+uuid.NewString(), object{"isBlocked": true}, nil)

	admin.want(http.StatusOK, "PATCH", path, object{"isBlocked": true}, nil)
	viewer.want(http.StatusUnauthorized, "GET", "/me", nil, nil)
	viewer.want(http.StatusForbidden, "POST", "/auth/login", object{"email": email, "password": testPassword}, nil)
	viewer.want(http.StatusUnauthorized, "POST", "/auth/login", object{"email": email, "password": "wrong"}, nil)
	admin.want(http.StatusOK, "PATCH", path, object{"isBlocked": false}, nil)
	viewer.want(http.StatusOK, "POST", "/auth/login", object{"email": email, "password": testPassword}, nil)

	own := "/admin/users/" + adminUser.ID.String()
	admin.want(http.StatusConflict, "PATCH", own, object{"roles": []string{"viewer"}}, nil)
	admin.want(http.StatusConflict, "PATCH", own, object{"isBlocked": true}, nil)
	admin.want(http.StatusOK, "GET", "/me", nil, nil)

	var entries int
	err := app.pool.QueryRow(context.Background(),
		"SELECT count(*) FROM audit_log WHERE actor_id = $1 AND target_id = $2", adminUser.ID, user.ID.String()).Scan(&entries)
	if err != nil {
		t.Fatal(err)
	}
	if entries != 3 {
		t.Errorf("audit entries = %d, want 3", entries)
	}
}

func TestListUsers(t *testing.T) {
	app := newTestApp(t)
	admin, _ := app.admin(t)
	for i := range 4 {
		_, _, err := app.identity.Register(context.Background(), identity.Registration{
			Email: fmt.Sprintf("user_%d@example.com", i), Password: testPassword, DisplayName: "Page user",
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	type page struct {
		Items      []adminUserBody `json:"items"`
		NextCursor *string         `json:"nextCursor"`
	}
	seen := map[string]bool{}
	path := "/admin/users?limit=2"
	for pages := 1; ; pages++ {
		var p page
		admin.want(http.StatusOK, "GET", path, nil, &p)
		for _, u := range p.Items {
			if seen[u.Email] {
				t.Errorf("%s is listed twice", u.Email)
			}
			seen[u.Email] = true
		}
		if p.NextCursor == nil {
			if pages != 3 {
				t.Errorf("pages = %d, want 3", pages)
			}
			break
		}
		path = "/admin/users?limit=2&cursor=" + *p.NextCursor
	}
	if len(seen) != 5 {
		t.Errorf("listed %d users, want 5", len(seen))
	}

	var found page
	admin.want(http.StatusOK, "GET", "/admin/users?q=user_1", nil, &found)
	if len(found.Items) != 1 {
		t.Errorf("search found %d users, want 1", len(found.Items))
	}
	admin.want(http.StatusOK, "GET", "/admin/users?q=%25", nil, &found)
	if len(found.Items) != 0 {
		t.Errorf("a percent sign matched %d users, want 0", len(found.Items))
	}
	admin.want(http.StatusBadRequest, "GET", "/admin/users?limit=101", nil, nil)
	admin.want(http.StatusBadRequest, "GET", "/admin/users?cursor=broken", nil, nil)
}

func TestClientIP(t *testing.T) {
	for _, tc := range []struct {
		name    string
		proxies int
		header  string
		want    string
	}{
		{"no proxy ignores the header", 0, "203.0.113.9", "192.0.2.1"},
		{"one proxy", 1, "203.0.113.9", "203.0.113.9"},
		{"forged entry on the left", 1, "1.1.1.1, 203.0.113.9", "203.0.113.9"},
		{"two proxies", 2, "1.1.1.1, 203.0.113.9, 10.0.0.2", "203.0.113.9"},
		{"header is missing", 1, "", "192.0.2.1"},
		{"fewer entries than proxies", 2, "203.0.113.9", "192.0.2.1"},
		{"not an address", 1, "unknown", "192.0.2.1"},
		{"IPv6 home network", 1, "2001:db8:1:2:aaaa::1", "2001:db8:1:2::/64"},
		{"IPv4 inside IPv6", 1, "::ffff:203.0.113.9", "203.0.113.9"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			if tc.header != "" {
				r.Header.Set("X-Forwarded-For", tc.header)
			}
			s := &server{Deps: Deps{TrustedProxies: tc.proxies}}
			if got := s.clientIP(r); got != tc.want {
				t.Errorf("clientIP = %s, want %s", got, tc.want)
			}
		})
	}
}
