package letter

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/mail"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/testenv"
)

type env struct {
	t      *testing.T
	pool   *pgxpool.Pool
	box    *testenv.Mailbox
	sender *Sender
	log    *strings.Builder
	userID uuid.UUID
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, pool: testenv.Database(t), box: testenv.NewMailbox(t), log: &strings.Builder{}}
	server := SMTP{Addr: e.box.Addr, From: mail.Address{Address: "no-reply@site.example"}}
	e.sender = NewSender(e.pool, server, "https://site.example/", slog.New(slog.NewTextHandler(e.log, nil)))
	if err := e.pool.QueryRow(t.Context(), `INSERT INTO users (email, password_hash, display_name)
		VALUES ('olena@example.com', '-', 'Олена') RETURNING id`).Scan(&e.userID); err != nil {
		t.Fatal(err)
	}
	return e
}

// queue stores a letter and returns its event.
func (e *env) queue(kind Kind) json.RawMessage {
	e.t.Helper()
	err := database.InTx(e.t.Context(), e.pool, func(tx pgx.Tx) error {
		return Queue(e.t.Context(), tx, Letter{UserID: &e.userID, Kind: kind})
	})
	if err != nil {
		e.t.Fatal(err)
	}
	var event json.RawMessage
	err = e.pool.QueryRow(e.t.Context(), "SELECT payload FROM outbox_events ORDER BY id DESC LIMIT 1").Scan(&event)
	if err != nil {
		e.t.Fatal(err)
	}
	return event
}

var keyPattern = regexp.MustCompile(`#(\S+)`)

func keyOf(t *testing.T, l testenv.Letter) string {
	t.Helper()
	found := keyPattern.FindStringSubmatch(l.Text)
	if found == nil {
		t.Fatalf("no link in %s", l.Text)
	}
	return found[1]
}

func TestFailedLetterIsRepeated(t *testing.T) {
	e := newEnv(t)
	event := e.queue(KindConfirmEmail)
	for _, command := range []string{"EHLO", "MAIL", "RCPT", "DATA"} {
		e.box.Fail(command, "451 try later, olena@example.com")
		if command == "EHLO" {
			e.box.Fail("HELO", "451 try later")
		}
		err := e.sender.Handle(t.Context(), event)
		if err == nil {
			t.Fatalf("%s: a failure is hidden", command)
		}
		if strings.Contains(err.Error(), "olena") {
			t.Errorf("the error names the user: %v", err)
		}
		e.box.Fail(command, "")
		e.box.Fail("HELO", "")
	}
	for range 2 {
		if err := e.sender.Handle(t.Context(), event); err != nil {
			t.Fatal(err)
		}
	}
	letters := e.box.Take()
	if len(letters) != 1 {
		t.Fatalf("letters = %d, want 1", len(letters))
	}
	if err := CheckLink(t.Context(), e.pool, KindConfirmEmail, keyOf(t, letters[0])); err != nil {
		t.Error(err)
	}
}

func TestRefusedLetterIsNotRepeated(t *testing.T) {
	e := newEnv(t)
	event := e.queue(KindConfirmEmail)
	e.box.Fail("RCPT", "550 no such user olena@example.com")
	if err := e.sender.Handle(t.Context(), event); err != nil {
		t.Fatal(err)
	}
	e.box.Fail("RCPT", "")
	if err := e.sender.Handle(t.Context(), event); err != nil {
		t.Fatal(err)
	}
	if letters := e.box.Take(); len(letters) != 0 {
		t.Errorf("letters = %+v", letters)
	}
	if log := e.log.String(); !strings.Contains(log, "550") || strings.Contains(log, "olena") {
		t.Errorf("log = %s", log)
	}
}

func TestParallelEventsSendOneLetter(t *testing.T) {
	e := newEnv(t)
	event := e.queue(KindPasswordChanged)
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			if err := e.sender.Handle(t.Context(), event); err != nil && !errors.Is(err, errBusy) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if letters := e.box.Take(); len(letters) != 1 {
		t.Errorf("letters = %d, want 1", len(letters))
	}
}

func TestKeyIsNotStored(t *testing.T) {
	e := newEnv(t)
	if err := e.sender.Handle(t.Context(), e.queue(KindResetPassword)); err != nil {
		t.Fatal(err)
	}
	key := keyOf(t, e.box.Take()[0])
	var stored string
	err := e.pool.QueryRow(t.Context(), `SELECT
		(SELECT string_agg(l::text, ' ') FROM letters l) || (SELECT string_agg(o::text, ' ') FROM outbox_events o)`).Scan(&stored)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored, key) || strings.Contains(stored, "olena") {
		t.Errorf("the database has the key or the address: %s", stored)
	}
	if e.log.Len() != 0 {
		t.Errorf("log = %s", e.log)
	}
}

func TestOldLetterIsNotSent(t *testing.T) {
	e := newEnv(t)
	event := e.queue(KindConfirmEmail)
	if _, err := e.pool.Exec(t.Context(), "UPDATE letters SET created_at = now() - interval '25 hours'"); err != nil {
		t.Fatal(err)
	}
	if err := e.sender.Handle(t.Context(), event); err != nil {
		t.Fatal(err)
	}
	if letters := e.box.Take(); len(letters) != 0 {
		t.Errorf("letters = %+v", letters)
	}
	if err := e.sender.q.DeleteOldLetters(t.Context(), time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := e.sender.Handle(t.Context(), event); err != nil { // the row is deleted
		t.Fatal(err)
	}
}

func TestServerWithoutEncryptionIsRefused(t *testing.T) {
	e := newEnv(t)
	e.sender.smtp.RequireTLS = true
	if err := e.sender.Handle(t.Context(), e.queue(KindConfirmEmail)); err == nil {
		t.Error("a letter with a secret link goes without encryption")
	}
	if letters := e.box.Take(); len(letters) != 0 {
		t.Errorf("letters = %+v", letters)
	}
}

func TestDeviceNameIsEscaped(t *testing.T) {
	message, err := compose(mail.Address{Address: "a@site.example"}, "b@example.com", uuid.New(),
		textOf(KindNewDevice, "https://site.example", "", `<img src=x>`))
	if err != nil {
		t.Fatal(err)
	}
	_, html, _ := strings.Cut(string(message), "text/html")
	if strings.Contains(html, "<img") || !strings.Contains(html, "&lt;img") {
		t.Errorf("the name is not escaped: %s", html)
	}
}
