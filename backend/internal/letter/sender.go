package letter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/letter/letterdb"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
)

const (
	// retention is longer than any link works and any event is repeated.
	retention     = 7 * 24 * time.Hour
	cleanInterval = time.Hour
	// storeTimeout bounds the note about a sent letter while the process stops.
	storeTimeout = 5 * time.Second
)

var errBusy = errors.New("another process is sending this letter")

// Sender sends the queued letters.
type Sender struct {
	pool   *pgxpool.Pool
	q      *letterdb.Queries
	smtp   SMTP
	site   string
	logger *slog.Logger
}

// NewSender returns a sender. The links in the letters lead to the address site: the
// address of a request can be forged, so it is never used.
func NewSender(pool *pgxpool.Pool, smtp SMTP, site string, logger *slog.Logger) *Sender {
	return &Sender{pool: pool, q: letterdb.New(pool), smtp: smtp, site: strings.TrimRight(site, "/"), logger: logger}
}

// Handle sends one letter. An event can come twice, but a sent letter is marked and
// is not sent again. Every try makes a new link, because the old key is not kept.
func (s *Sender) Handle(ctx context.Context, raw json.RawMessage) error {
	var event outbox.LetterEvent
	if err := json.Unmarshal(raw, &event); err != nil {
		return fmt.Errorf("decode event: %w", err)
	}
	if event.LetterID == uuid.Nil {
		return errors.New("event has no letter")
	}
	row, err := s.q.GetLetter(ctx, event.LetterID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // the account is deleted
	}
	if err != nil {
		return fmt.Errorf("get letter: %w", err)
	}
	if row.DoneAt != nil {
		return nil
	}
	kind := Kind(row.Kind)
	ttl := linkTTL(kind)
	isBlocked := row.IsBlocked != nil && *row.IsBlocked
	if row.Email == nil || isBlocked || time.Since(row.CreatedAt) > sendWithin || (ttl > 0 && row.HasNewer) {
		return s.drop(ctx, event.LetterID)
	}

	claim := letterdb.ClaimLetterParams{ID: event.LetterID}
	key := ""
	if ttl > 0 {
		key = newKey()
		expiresAt := time.Now().Add(ttl)
		claim.LinkHash, claim.LinkExpiresAt = hashKey(key), &expiresAt
	}
	err = database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if ttl > 0 {
			if err := q.DropOlderLinks(ctx, event.LetterID); err != nil {
				return fmt.Errorf("drop older links: %w", err)
			}
		}
		claimed, err := q.ClaimLetter(ctx, claim)
		if err != nil {
			return fmt.Errorf("claim letter: %w", err)
		}
		if claimed == 0 {
			return errBusy // or cancelled a moment ago, then the next try finds that
		}
		return nil
	})
	if err != nil {
		return err
	}

	deviceName := ""
	if row.DeviceName != nil {
		deviceName = *row.DeviceName
	}
	message, err := compose(s.smtp.From, *row.Email, event.LetterID, textOf(kind, s.site, key, deviceName))
	if err == nil {
		err = s.smtp.send(ctx, *row.Email, message)
	}

	// The process may be stopping, but a sent letter must be marked in any case.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), storeTimeout)
	defer cancel()
	if errors.Is(err, errRefused) {
		// Another try gets the same answer, and many of them spoil the name of the sender.
		s.logger.WarnContext(ctx, "letter is refused", "letter", event.LetterID, "kind", kind, "error", err)
		return s.drop(ctx, event.LetterID)
	}
	if err != nil {
		if releaseErr := s.q.ReleaseLetter(ctx, event.LetterID); releaseErr != nil {
			err = errors.Join(err, releaseErr)
		}
		return fmt.Errorf("send letter: %w", err)
	}
	if err := s.q.FinishLetter(ctx, event.LetterID); err != nil {
		return fmt.Errorf("mark letter: %w", err)
	}
	return nil
}

func (s *Sender) drop(ctx context.Context, id uuid.UUID) error {
	if err := s.q.DropLetter(ctx, id); err != nil {
		return fmt.Errorf("drop letter: %w", err)
	}
	return nil
}

// RunCleaner deletes old letters until the context is cancelled.
func (s *Sender) RunCleaner(ctx context.Context) {
	ticker := time.NewTicker(cleanInterval)
	defer ticker.Stop()
	for {
		if err := s.q.DeleteOldLetters(ctx, time.Now().Add(-retention)); err != nil && ctx.Err() == nil {
			s.logger.ErrorContext(ctx, "delete old letters", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
