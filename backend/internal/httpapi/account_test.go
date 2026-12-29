package httpapi

import (
	"encoding/json"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/letter"
	"github.com/VasyliskG/lumen-stream/backend/internal/testenv"
)

const (
	testSite    = "https://site.example"
	newPassword = "another long password"
)

// mailApp is a platform with a mail server.
type mailApp struct {
	*testApp
	box    *testenv.Mailbox
	sender *letter.Sender
}

func newMailApp(t *testing.T) *mailApp {
	t.Helper()
	app := &mailApp{testApp: startTestApp(t, true), box: testenv.NewMailbox(t)}
	app.sender = letter.NewSender(app.pool, letter.SMTP{
		Addr: app.box.Addr, From: mail.Address{Name: "lumen-stream", Address: "no-reply@site.example"},
	}, testSite, app.logger)
	return app
}

// letters gives all stored events to the sender and returns what comes to the
// mailbox. Old events come again every time, so every test also checks that a letter
// is not sent twice.
func (a *mailApp) letters(t *testing.T) []testenv.Letter {
	t.Helper()
	rows, err := a.pool.Query(t.Context(), "SELECT payload FROM outbox_events WHERE topic = 'letter.queued' ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	var events []json.RawMessage
	for rows.Next() {
		var event json.RawMessage
		if err := rows.Scan(&event); err != nil {
			t.Fatal(err)
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for _, event := range events {
		if err := a.sender.Handle(t.Context(), event); err != nil {
			t.Fatal(err)
		}
	}
	return a.box.Take()
}

// letter returns the only new letter.
func (a *mailApp) letter(t *testing.T, to, subject string) testenv.Letter {
	t.Helper()
	letters := a.letters(t)
	if len(letters) != 1 || letters[0].To != to || !strings.Contains(letters[0].Subject, subject) {
		t.Fatalf("letters = %+v, want one to %s about %q", letters, to, subject)
	}
	return letters[0]
}

var linkPattern = regexp.MustCompile(`https?://\S+`)

// key returns the key from the link of a letter to the page.
func key(t *testing.T, l testenv.Letter, page string) string {
	t.Helper()
	link := linkPattern.FindString(l.Text)
	key, ok := strings.CutPrefix(link, testSite+page+"#")
	if !ok || key == "" {
		t.Fatalf("link = %q, want one to %s%s", link, testSite, page)
	}
	if !strings.Contains(l.HTML, `href="`+link+`"`) {
		t.Errorf("the HTML version has no link %s", link)
	}
	return key
}

// member registers a user and confirms the email.
func (a *mailApp) member(t *testing.T) (*client, userBody) {
	t.Helper()
	c := a.client(t)
	user := c.register(newEmail())
	c.want(http.StatusNoContent, "POST", "/auth/email-confirmation",
		object{"key": key(t, a.letter(t, user.Email, "Confirm"), "/confirm-email")}, nil)
	return c, user
}

func (a *mailApp) resetKey(t *testing.T, email string) string {
	t.Helper()
	a.client(t).want(http.StatusAccepted, "POST", "/auth/password-reset", object{"email": email}, nil)
	return key(t, a.letter(t, email, "Reset"), "/reset-password")
}

func TestConfirmEmail(t *testing.T) {
	app := newMailApp(t)
	author, _ := app.member(t)
	author.want(http.StatusCreated, "POST", "/channels", object{"handle": "confirmed", "title": "Канал", "description": ""}, nil)
	videoID := app.publishedVideo(t, author).String()

	c := app.client(t)
	user := c.register(newEmail())
	if !user.MustConfirmEmail {
		t.Error("a new user does not have to confirm the email")
	}
	c.want(http.StatusNoContent, "PUT", "/videos/"+videoID+"/like", nil, nil)
	c.want(http.StatusCreated, "POST", "/channels", object{"handle": "unconfirmed", "title": "Канал", "description": ""}, nil)
	upload := object{"title": "Відео", "description": "", "categoryId": 1, "tags": []string{}}
	for path, body := range map[string]object{
		"/videos/" + videoID + "/comments": {"body": "Привіт"}, "/studio/videos": upload,
	} {
		var refused errorBody
		c.want(http.StatusForbidden, "POST", path, body, &refused)
		if refused.Code != "email_not_confirmed" {
			t.Errorf("POST %s: code = %q", path, refused.Code)
		}
	}

	first := app.letter(t, user.Email, "Confirm your email")
	for _, version := range []string{first.Text, first.HTML} {
		if !strings.Contains(version, "Підтвердьте пошту") || !strings.Contains(version, "Confirm your email") {
			t.Errorf("a language is missing: %s", version)
		}
	}
	old := key(t, first, "/confirm-email")

	// The address of the request must not get into the letter.
	c.do("POST", "/me/email-confirmation", nil, nil, "X-Forwarded-Host", "evil.example", "Origin", "")
	link := key(t, app.letter(t, user.Email, "Confirm"), "/confirm-email")

	stranger, strangerUser := app.member(t)
	stranger.want(http.StatusNotFound, "POST", "/auth/email-confirmation", object{"key": old}, nil) // cancelled
	stranger.want(http.StatusNotFound, "PUT", "/auth/password-reset", object{"key": link, "password": newPassword}, nil)
	app.exec(t, "UPDATE users SET email_confirmed_at = NULL WHERE id = $1", strangerUser.ID)
	stranger.want(http.StatusNoContent, "POST", "/auth/email-confirmation", object{"key": link}, nil)
	stranger.want(http.StatusNotFound, "POST", "/auth/email-confirmation", object{"key": link}, nil) // used

	// The link belongs to its receiver, whoever opens it.
	var me userBody
	stranger.want(http.StatusOK, "GET", "/me", nil, &me)
	if !me.MustConfirmEmail {
		t.Error("a foreign link has confirmed the email of the one who opened it")
	}
	c.want(http.StatusOK, "GET", "/me", nil, &me)
	if me.MustConfirmEmail {
		t.Error("the email is not confirmed")
	}
	c.want(http.StatusAccepted, "POST", "/videos/"+videoID+"/comments", object{"body": "Привіт"}, nil)
	c.want(http.StatusCreated, "POST", "/studio/videos", upload, nil)

	c.want(http.StatusAccepted, "POST", "/me/email-confirmation", nil, nil)
	if letters := app.letters(t); len(letters) != 0 {
		t.Errorf("a confirmed user gets %+v", letters)
	}
}

func TestLinksExpire(t *testing.T) {
	app := newMailApp(t)
	c := app.client(t)
	user := c.register(newEmail())
	confirm := key(t, app.letter(t, user.Email, "Confirm"), "/confirm-email")
	reset := app.resetKey(t, user.Email)
	var hours []int
	err := app.pool.QueryRow(t.Context(), `
		SELECT array_agg(round(extract(epoch FROM link_expires_at - now()) / 3600)::int ORDER BY kind) FROM letters`).Scan(&hours)
	if err != nil {
		t.Fatal(err)
	}
	if len(hours) != 2 || hours[0] != 24 || hours[1] != 1 {
		t.Errorf("the links work for %v hours, want 24 and 1", hours)
	}
	app.exec(t, "UPDATE letters SET link_expires_at = now()")
	c.want(http.StatusNotFound, "POST", "/auth/email-confirmation", object{"key": confirm}, nil)
	c.want(http.StatusNotFound, "PUT", "/auth/password-reset", object{"key": reset, "password": newPassword}, nil)
}

func TestResetPassword(t *testing.T) {
	app := newMailApp(t)
	browser, user := app.member(t)
	phone := app.phone(t, browser)
	app.letter(t, user.Email, "Sign-in from a new device")

	old := app.resetKey(t, user.Email)
	link := app.resetKey(t, user.Email)
	c := app.client(t)
	reset := func(status int, key, password string) {
		t.Helper()
		c.want(status, "PUT", "/auth/password-reset", object{"key": key, "password": password}, nil)
	}
	reset(http.StatusNotFound, old, newPassword)
	reset(http.StatusNotFound, "", newPassword)
	c.want(http.StatusNotFound, "POST", "/auth/email-confirmation", object{"key": link}, nil)
	reset(http.StatusBadRequest, link, "short")
	reset(http.StatusBadRequest, link, "Qwerty12345") // refused passwords leave the link
	browser.want(http.StatusOK, "GET", "/me", nil, nil)

	reset(http.StatusNoContent, link, newPassword)
	reset(http.StatusNotFound, link, testPassword)
	browser.want(http.StatusUnauthorized, "GET", "/me", nil, nil)
	phone.want(http.StatusUnauthorized, "GET", "/me", nil, nil)
	app.letter(t, user.Email, "Your password was changed")

	c.want(http.StatusUnauthorized, "POST", "/auth/login", object{"email": user.Email, "password": testPassword}, nil)
	c.want(http.StatusOK, "POST", "/auth/login", object{"email": user.Email, "password": newPassword}, nil)
	if letters := app.letters(t); len(letters) != 0 {
		t.Errorf("the browser that has set the password is new: %+v", letters)
	}
	browser.want(http.StatusOK, "POST", "/auth/login", object{"email": user.Email, "password": newPassword}, nil)
	app.letter(t, user.Email, "Sign-in from a new device") // forgotten with the old password
}

func TestResetConfirmsEmail(t *testing.T) {
	app := newMailApp(t)
	c := app.client(t)
	user := c.register(newEmail())
	app.letters(t)
	c.want(http.StatusNoContent, "PUT", "/auth/password-reset",
		object{"key": app.resetKey(t, user.Email), "password": newPassword}, nil)
	var me userBody
	c.want(http.StatusOK, "POST", "/auth/login", object{"email": user.Email, "password": newPassword}, &me)
	if me.MustConfirmEmail {
		t.Error("the link came by mail, but the email is not confirmed")
	}
}

func TestLinkWorksOnceInParallel(t *testing.T) {
	app := newMailApp(t)
	_, user := app.member(t)
	link := app.resetKey(t, user.Email)
	var (
		done atomic.Int32
		wg   sync.WaitGroup
	)
	for range 8 {
		c := app.client(t)
		wg.Go(func() {
			switch status := c.do("PUT", "/auth/password-reset", object{"key": link, "password": newPassword}, nil).StatusCode; status {
			case http.StatusNoContent:
				done.Add(1)
			case http.StatusNotFound:
			default:
				t.Errorf("status = %d", status)
			}
		})
	}
	wg.Wait()
	if done.Load() != 1 {
		t.Errorf("the link worked %d times", done.Load())
	}
}

func TestResetDoesNotTellAboutAccounts(t *testing.T) {
	app := newMailApp(t)
	_, user := app.member(t)
	_, blocked := app.member(t)
	app.exec(t, "UPDATE users SET is_blocked = true WHERE id = $1", blocked.ID)

	ask := func(email string) (answers string) {
		c := app.client(t)
		for range resetEmailLimit.Max + 1 {
			resp := c.do("POST", "/auth/password-reset", object{"email": email}, nil)
			answers += resp.Status + resp.Header.Get("Content-Length") + "\n"
		}
		return answers
	}
	known := ask(user.Email)
	if !strings.Contains(known, "202") || !strings.Contains(known, "429") {
		t.Errorf("answers = %s", known)
	}
	for _, email := range []string{newEmail(), blocked.Email} {
		if got := ask(email); got != known {
			t.Errorf("answers differ:\n%s\n%s", got, known)
		}
	}
	// The same rows are written, so the time is the same too.
	var rows, events int
	err := app.pool.QueryRow(t.Context(), `SELECT
		(SELECT count(*) FROM letters WHERE kind = 'reset_password'),
		(SELECT count(*) FROM outbox_events WHERE payload->>'letterId' IN (SELECT id::text FROM letters WHERE kind = 'reset_password'))`,
	).Scan(&rows, &events)
	if err != nil {
		t.Fatal(err)
	}
	if want := 3 * int(resetEmailLimit.Max); rows != want || events != want {
		t.Errorf("letters = %d, events = %d, want %d", rows, events, want)
	}
	app.letter(t, user.Email, "Reset") // only the last one of the three
}

func TestAccountLimits(t *testing.T) {
	app := newMailApp(t)
	c, _ := app.member(t)
	for range resetIPLimit.Max {
		c.want(http.StatusAccepted, "POST", "/auth/password-reset", object{"email": newEmail()}, nil)
	}
	c.want(http.StatusTooManyRequests, "POST", "/auth/password-reset", object{"email": newEmail()}, nil)
	for range confirmLimit.Max {
		c.want(http.StatusAccepted, "POST", "/me/email-confirmation", nil, nil)
	}
	c.want(http.StatusTooManyRequests, "POST", "/me/email-confirmation", nil, nil)
	wrong := object{"currentPassword": "wrong", "newPassword": newPassword}
	for range passwordLimit.Max {
		c.want(http.StatusBadRequest, "PUT", "/me/password", wrong, nil)
	}
	c.want(http.StatusTooManyRequests, "PUT", "/me/password", wrong, nil)
}

func TestChangePassword(t *testing.T) {
	app := newMailApp(t)
	c, user := app.member(t)
	phone := app.phone(t, c)
	link := app.resetKeyAfter(t, user.Email)

	var refused errorBody
	c.want(http.StatusBadRequest, "PUT", "/me/password",
		object{"currentPassword": "wrong", "newPassword": newPassword}, &refused)
	if refused.Fields["currentPassword"] == "" {
		t.Errorf("answer = %+v", refused)
	}
	c.want(http.StatusBadRequest, "PUT", "/me/password",
		object{"currentPassword": testPassword, "newPassword": "1234567890"}, &refused)
	if refused.Fields["newPassword"] == "" {
		t.Errorf("answer = %+v", refused)
	}
	phone.want(http.StatusOK, "GET", "/me", nil, nil)

	c.want(http.StatusNoContent, "PUT", "/me/password",
		object{"currentPassword": testPassword, "newPassword": newPassword}, nil)
	c.want(http.StatusOK, "GET", "/me", nil, nil)
	phone.want(http.StatusUnauthorized, "GET", "/me", nil, nil)
	app.letter(t, user.Email, "Your password was changed")
	c.want(http.StatusNotFound, "PUT", "/auth/password-reset", object{"key": link, "password": testPassword}, nil)
}

// resetKeyAfter skips the letters that wait already.
func (a *mailApp) resetKeyAfter(t *testing.T, email string) string {
	t.Helper()
	a.letters(t)
	return a.resetKey(t, email)
}

func TestSessions(t *testing.T) {
	app := newMailApp(t)
	c := app.client(t)
	email := newEmail()
	c.register(email)
	c.do("POST", "/auth/login", object{"email": email, "password": testPassword}, nil,
		"User-Agent", "Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0")
	phone := app.phone(t, c)
	app.exec(t, "UPDATE sessions SET last_active_at = now() - interval '1 day' WHERE device_name = 'Pixel 9'")

	list := func() (sessions []sessionBody) {
		t.Helper()
		c.want(http.StatusOK, "GET", "/me/sessions", nil, &sessions)
		return sessions
	}
	sessions := list()
	if len(sessions) != 3 || !sessions[0].IsCurrent || sessions[1].IsCurrent || sessions[2].IsCurrent ||
		*sessions[0].DeviceName != "Firefox, Linux" || *sessions[2].DeviceName != "Pixel 9" {
		t.Fatalf("sessions = %+v", sessions)
	}
	phone.want(http.StatusOK, "GET", "/me", nil, nil)
	if active := list()[1]; *active.DeviceName != "Pixel 9" || !active.LastActiveAt.After(sessions[2].LastActiveAt) {
		t.Errorf("the activity is not saved: %+v", active)
	}

	path := "/me/sessions/" + sessions[2].ID.String()
	stranger, _ := app.member2(t)
	stranger.want(http.StatusNotFound, "DELETE", path, nil, nil)
	phone.want(http.StatusOK, "GET", "/me", nil, nil)
	c.want(http.StatusNoContent, "DELETE", path, nil, nil)
	phone.want(http.StatusUnauthorized, "GET", "/me", nil, nil)
	c.want(http.StatusNotFound, "DELETE", path, nil, nil)

	c.want(http.StatusNoContent, "DELETE", "/me/sessions", nil, nil)
	if left := list(); len(left) != 1 || !left[0].IsCurrent {
		t.Errorf("sessions = %+v", left)
	}
	stranger.want(http.StatusOK, "GET", "/me", nil, nil)
}

// member2 is a user whose letters do not matter.
func (a *mailApp) member2(t *testing.T) (*client, userBody) {
	t.Helper()
	c := a.client(t)
	return c, c.register(newEmail())
}

func TestLetterAboutNewDevice(t *testing.T) {
	app := newMailApp(t)
	c, user := app.member(t)
	login := object{"email": user.Email, "password": testPassword}

	c.want(http.StatusNoContent, "POST", "/auth/logout", nil, nil)
	c.want(http.StatusOK, "POST", "/auth/login", login, nil)
	if letters := app.letters(t); len(letters) != 0 {
		t.Errorf("letters about a known browser: %+v", letters)
	}

	other := app.client(t)
	other.do("POST", "/auth/login", login, nil, "User-Agent", "Mozilla/5.0 (Windows NT 10.0) Chrome/140.0 Safari/537.36 Edg/140.0")
	if got := app.letter(t, user.Email, "Sign-in from a new device"); !strings.Contains(got.Text, "Edge, Windows") {
		t.Errorf("letter = %s", got.Text)
	}
	app.client(t).token(user.Email)
	app.letter(t, user.Email, "Sign-in from a new device")
	app.client(t).token(user.Email) // the same name of the application
	if letters := app.letters(t); len(letters) != 0 {
		t.Errorf("letters about a known phone: %+v", letters)
	}

	// The address may belong to a stranger until it is confirmed.
	app.exec(t, "UPDATE users SET email_confirmed_at = NULL")
	app.client(t).want(http.StatusOK, "POST", "/auth/login", login, nil)
	if letters := app.letters(t); len(letters) != 0 {
		t.Errorf("letters to an unconfirmed address: %+v", letters)
	}
}

func TestAccountWithoutMail(t *testing.T) {
	app := newTestApp(t)
	c := app.client(t)
	user := c.register(newEmail())
	if user.MustConfirmEmail {
		t.Error("the email must be confirmed, but there are no letters")
	}
	var settings struct {
		CanResetPassword bool `json:"canResetPassword"`
	}
	c.want(http.StatusOK, "GET", "/auth/settings", nil, &settings)
	if settings.CanResetPassword {
		t.Error("a password can be reset without letters")
	}
	c.want(http.StatusNotFound, "POST", "/auth/password-reset", object{"email": user.Email}, nil)
	c.want(http.StatusNotFound, "POST", "/me/email-confirmation", nil, nil)
	c.want(http.StatusNoContent, "PUT", "/me/password",
		object{"currentPassword": testPassword, "newPassword": newPassword}, nil)
	var letters int
	if err := app.pool.QueryRow(t.Context(), "SELECT count(*) FROM letters").Scan(&letters); err != nil {
		t.Fatal(err)
	}
	if letters != 0 {
		t.Errorf("letters = %d, but nobody sends them", letters)
	}
}

func TestRegisterRefusesCommonPassword(t *testing.T) {
	var body errorBody
	newTestApp(t).client(t).want(http.StatusBadRequest, "POST", "/auth/register",
		object{"email": uuid.NewString() + "@example.com", "password": "Password123", "displayName": "Тест"}, &body)
	if body.Fields["password"] == "" {
		t.Errorf("answer = %+v", body)
	}
}
