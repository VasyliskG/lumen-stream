package identity

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/testenv"
)

func TestBrowserName(t *testing.T) {
	for userAgent, want := range map[string]string{
		"Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0":                                                           "Firefox, Linux",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Safari/537.36 Edg/140.0":            "Edge, Windows",
		"Mozilla/5.0 (Linux; Android 16) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Mobile Safari/537.36":                         "Chrome, Android",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 19_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/19.0 Mobile Safari/604.1": "Safari, iPhone",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/19.0 Safari/605.1.15":            "Safari, macOS",
		"curl/8.0": "",
		"":         "",
	} {
		if got := browserName(userAgent); got != want {
			t.Errorf("browserName(%q) = %q, want %q", userAgent, got, want)
		}
	}
}

func TestCommonPasswords(t *testing.T) {
	for password, want := range map[string]bool{
		"1234567890": true, "QwertyUiop": true, "long enough password": false, "": false,
	} {
		if got := isCommonPassword(password); got != want {
			t.Errorf("isCommonPassword(%q) = %v", password, got)
		}
	}
}

// A sign-in that has checked the old password must not outlive its change.
func TestLoginDuringPasswordChange(t *testing.T) {
	pool := testenv.Database(t)
	ctx := t.Context()
	s := NewService(pool, false)
	const password = "long enough password"
	email := uuid.NewString() + "@example.com"
	user, _, err := s.Register(ctx, Registration{Email: email, Password: password, DisplayName: "Тест"})
	if err != nil {
		t.Fatal(err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "UPDATE users SET password_hash = $2 WHERE id = $1", user.ID, hashPassword("another password")); err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() {
		_, _, err := s.Login(ctx, Credentials{Email: email, Password: password})
		result <- err
	}()
	// The sign-in must reach the lock of the row.
	for waiting := 0; waiting == 0; time.Sleep(10 * time.Millisecond) {
		select {
		case err := <-result:
			t.Fatalf("the sign-in does not wait: %v", err)
		default:
		}
		err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting)
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-result; !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("error = %v, want %v", err, ErrInvalidCredentials)
	}
}
