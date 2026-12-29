package httpapi

import (
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

// withKey adds the key to every request, also to the links of the storage: players
// on phones cannot choose the requests that get a header.
type withKey string

func (k withKey) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(k))
	return http.DefaultTransport.RoundTrip(r)
}

func (c *client) token(email string) tokenBody {
	c.t.Helper()
	var body tokenBody
	c.want(http.StatusOK, "POST", "/auth/token",
		object{"email": email, "password": testPassword, "deviceName": "Pixel 9"}, &body)
	return body
}

// phone signs the user of a browser in from an application without cookies.
func (a *testApp) phone(t *testing.T, browser *client) *client {
	t.Helper()
	var me userBody
	browser.want(http.StatusOK, "GET", "/me", nil, &me)
	c := a.client(t)
	c.http = &http.Client{Transport: withKey(c.token(me.Email).Token)}
	return c
}

func TestTokenSession(t *testing.T) {
	app := newTestApp(t)
	browser := app.client(t)
	email := newEmail()
	user := browser.register(email)

	c := app.client(t)
	var body tokenBody
	resp := c.want(http.StatusOK, "POST", "/auth/token",
		object{"email": email, "password": testPassword, "deviceName": " Pixel 9 "}, &body)
	if len(resp.Cookies()) != 0 {
		t.Errorf("an application gets a cookie: %v", resp.Cookies())
	}
	if body.User.ID != user.ID || body.ExpiresAt.IsZero() {
		t.Errorf("answer = %+v", body)
	}
	var device string
	err := app.pool.QueryRow(t.Context(),
		"SELECT device_name FROM sessions WHERE token_hash = sha256(convert_to($1, 'UTF8'))", body.Token).Scan(&device)
	if err != nil {
		t.Fatal(err)
	}
	if device != "Pixel 9" {
		t.Errorf("device = %q", device)
	}
	c.want(http.StatusUnauthorized, "GET", "/me", nil, nil)

	first, second := app.phone(t, browser), app.phone(t, browser)
	var me userBody
	first.want(http.StatusOK, "GET", "/me", nil, &me)
	if me.ID != user.ID {
		t.Errorf("GET /me = %+v, want the owner of the key", me)
	}
	if resp := first.want(http.StatusNoContent, "POST", "/auth/logout", nil, nil); len(resp.Cookies()) != 0 {
		t.Errorf("sign-out of an application changes cookies: %v", resp.Cookies())
	}
	first.want(http.StatusUnauthorized, "GET", "/me", nil, nil)
	first.want(http.StatusUnauthorized, "POST", "/auth/logout", nil, nil)
	second.want(http.StatusOK, "GET", "/me", nil, nil)
	browser.want(http.StatusOK, "GET", "/me", nil, nil)
}

func TestTokenEnds(t *testing.T) {
	app := newTestApp(t)
	admin, _ := app.admin(t)
	email := newEmail()
	browser := app.client(t)
	path := "/admin/users/" + browser.register(email).ID.String()

	phone := app.phone(t, browser)
	app.exec(t, "UPDATE sessions SET expires_at = now() WHERE device_name IS NOT NULL")
	phone.want(http.StatusUnauthorized, "GET", "/me", nil, nil)

	phone = app.phone(t, browser)
	events := phone.openStream("/notifications/stream")
	wantEvent(t, events, "ping {}")
	admin.want(http.StatusOK, "PATCH", path, object{"isBlocked": true}, nil)
	wantEnd(t, events)
	phone.want(http.StatusUnauthorized, "GET", "/me", nil, nil)
	app.client(t).want(http.StatusForbidden, "POST", "/auth/token",
		object{"email": email, "password": testPassword, "deviceName": "Pixel 9"}, nil)
	admin.want(http.StatusOK, "PATCH", path, object{"isBlocked": false}, nil)
	phone.want(http.StatusUnauthorized, "GET", "/me", nil, nil)
}

func TestHeaderDecidesOverCookie(t *testing.T) {
	app := newTestApp(t)
	browser, other := app.client(t), app.client(t)
	inCookie := browser.register(newEmail())
	email := newEmail()
	inHeader := other.register(email)
	key := other.token(email).Token

	var me userBody
	browser.do("GET", "/me", nil, &me, "Authorization", "bearer "+key)
	if me.ID != inHeader.ID {
		t.Errorf("the user is %s, want the one of the header", me.ID)
	}
	for _, wrong := range []string{"", "Bearer", "Bearer ", "Bearer unknown", "Basic " + key, key, "Bearer  " + key} {
		resp := browser.do("GET", "/me", nil, nil, "Authorization", wrong)
		if resp.StatusCode != http.StatusUnauthorized || len(resp.Cookies()) != 0 {
			t.Errorf("Authorization %q: status = %d, cookies = %v, want 401 and the cookie left alone",
				wrong, resp.StatusCode, resp.Cookies())
		}
	}

	// Sign-out ends the session of the header, not the one of the cookie.
	resp := browser.do("POST", "/auth/logout", nil, nil, "Authorization", "Bearer "+key)
	if resp.StatusCode != http.StatusNoContent || len(resp.Cookies()) != 0 {
		t.Errorf("sign-out: status = %d, cookies = %v", resp.StatusCode, resp.Cookies())
	}
	browser.want(http.StatusOK, "GET", "/me", nil, &me)
	if me.ID != inCookie.ID {
		t.Errorf("the user of the cookie is %s, want %s", me.ID, inCookie.ID)
	}
	if status := browser.do("GET", "/me", nil, nil, "Authorization", "Bearer "+key).StatusCode; status != http.StatusUnauthorized {
		t.Errorf("a key after sign-out: status = %d, want 401", status)
	}
}

func TestBrowserGetsNoToken(t *testing.T) {
	app := newTestApp(t)
	c := app.client(t)
	email := newEmail()
	c.register(email)
	in := object{"email": email, "password": testPassword, "deviceName": "Pixel 9"}
	for _, header := range [][]string{
		{"Sec-Fetch-Site", "same-origin"},
		{"Sec-Fetch-Site", "none"},
		{"Origin", app.url}, // plain HTTP has no Sec-Fetch-Site
		{"Sec-Fetch-Site", "cross-site", "Origin", "https://evil.example"},
	} {
		var answer map[string]any
		resp := c.do("POST", "/auth/token", in, &answer, header...)
		if resp.StatusCode != http.StatusForbidden || answer["token"] != nil {
			t.Errorf("%v: status = %d, answer = %v, want 403", header, resp.StatusCode, answer)
		}
	}

	// The browser signs in as before, and its key stays out of the body.
	var answer map[string]any
	resp := c.do("POST", "/auth/login", object{"email": email, "password": testPassword}, &answer, "Origin", app.url)
	if resp.StatusCode != http.StatusOK || resp.Cookies()[0].Name != sessionCookie || answer["token"] != nil {
		t.Errorf("sign-in of a browser: status = %d, answer = %v", resp.StatusCode, answer)
	}
}

func TestHeaderDoesNotOpenCrossOrigin(t *testing.T) {
	app := newTestApp(t)
	c := app.viewer(t)
	phone := app.phone(t, c)
	for name, sender := range map[string]*client{"cookie": c, "key": phone} {
		for _, extra := range [][]string{nil, {"Authorization", "Bearer x"}} {
			header := append([]string{"Sec-Fetch-Site", "cross-site", "Origin", "https://evil.example"}, extra...)
			if status := sender.do("POST", "/auth/logout", nil, nil, header...).StatusCode; status != http.StatusForbidden {
				t.Errorf("%s %v: status = %d, want 403", name, extra, status)
			}
		}
		sender.want(http.StatusOK, "GET", "/me", nil, nil)
	}
}

func TestTokenInputAndLimit(t *testing.T) {
	app := newTestApp(t)
	email := newEmail()
	app.client(t).register(email)
	c := app.client(t)

	for _, name := range []string{"", "  ", "a\nb", strings.Repeat("я", 101)} {
		var body errorBody
		c.want(http.StatusBadRequest, "POST", "/auth/token",
			object{"email": email, "password": testPassword, "deviceName": name}, &body)
		if body.Fields["deviceName"] == "" {
			t.Errorf("no message for the name %q", name)
		}
	}
	c.token(email) // forgets the attempts

	// Both ways to sign in use up the same attempts.
	for i := range loginEmailLimit.Max {
		in, path := object{"email": email, "password": "wrong"}, "/auth/login"
		if i%2 == 0 {
			in["deviceName"], path = "Pixel 9", "/auth/token"
		}
		c.want(http.StatusUnauthorized, "POST", path, in, nil)
	}
	c.want(http.StatusTooManyRequests, "POST", "/auth/login", object{"email": email, "password": testPassword}, nil)
	c.want(http.StatusTooManyRequests, "POST", "/auth/token",
		object{"email": email, "password": testPassword, "deviceName": "Pixel 9"}, nil)
}

func TestPhonePlaysVideo(t *testing.T) {
	app := newTestApp(t)
	owner, _ := app.author(t)
	id := app.processedVideo(t, owner)
	app.setStatus(t, uuid.MustParse(id), video.StatusModeration)
	path := "/videos/" + id + "/hls/"
	phone, stranger := app.phone(t, owner), app.phone(t, app.viewer(t))

	for _, name := range []string{"master.m3u8", "360.m3u8"} {
		app.client(t).want(http.StatusNotFound, "GET", path+name, nil, nil)
		stranger.want(http.StatusNotFound, "GET", path+name, nil, nil)
	}
	if master := phone.text(http.StatusOK, path+"master.m3u8"); !strings.Contains(master, "\n360.m3u8\n") {
		t.Errorf("qualities are not relative:\n%s", master)
	}
	lines := strings.Split(phone.text(http.StatusOK, path+"360.m3u8"), "\n")
	link := slices.IndexFunc(lines, func(line string) bool { return strings.HasPrefix(line, "http") })
	if link < 0 {
		t.Fatalf("no links in %v", lines)
	}
	// The key goes to the storage too, and the signed link must still work.
	for name, sender := range map[string]*http.Client{"with the key": phone.http, "without it": http.DefaultClient} {
		resp, err := sender.Get(lines[link])
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil || string(body) != "first segment" {
			t.Errorf("segment %s: status = %d, body = %q", name, resp.StatusCode, body)
		}
	}
}
