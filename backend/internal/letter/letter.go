// Package letter sends letters to users and owns the one-time links in them.
//
// Other modules queue a letter in their own transaction. The key of a link appears
// only when the letter is sent: the database keeps its hash, and neither the event
// nor the logs ever have the key.
package letter

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/VasyliskG/lumen-stream/backend/internal/letter/letterdb"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
)

// Kind tells what a letter is about.
type Kind string

// The letters of the platform.
const (
	KindConfirmEmail    Kind = "confirm_email"
	KindResetPassword   Kind = "reset_password"
	KindPasswordChanged Kind = "password_changed"
	KindNewDevice       Kind = "new_device"
)

// How long the links work after the letter is sent.
const (
	confirmTTL = 24 * time.Hour
	resetTTL   = time.Hour
)

// sendWithin is how long a letter may wait for the mail server. After that it is not
// news any more, and the user can ask for another one.
const sendWithin = 24 * time.Hour

const linkKeyLength = 32

// Group is the consumer group that sends the letters.
const Group = "letters"

// ErrLink means that a link is wrong, used, cancelled or too old.
var ErrLink = errors.New("the link does not work any more")

// Letter is what other modules ask to send.
type Letter struct {
	// UserID is nil when there is no such user. Nothing is sent then, but the request
	// takes the same work.
	UserID *uuid.UUID
	Kind   Kind
	// DeviceName is only for KindNewDevice.
	DeviceName *string
}

// Queue stores a letter in the transaction of another module. A new letter with a
// link cancels the earlier ones of the same kind.
func Queue(ctx context.Context, tx pgx.Tx, in Letter) error {
	q := letterdb.New(tx)
	if linkTTL(in.Kind) > 0 {
		if err := cancel(ctx, q, in.UserID, in.Kind); err != nil {
			return err
		}
	}
	id, err := q.AddLetter(ctx, letterdb.AddLetterParams{
		UserID: in.UserID, Kind: string(in.Kind), DeviceName: in.DeviceName,
	})
	if err != nil {
		return fmt.Errorf("add letter: %w", err)
	}
	return outbox.Add(ctx, tx, outbox.LetterQueued, outbox.LetterEvent{LetterID: id})
}

// Cancel stops the links and the unsent letters of the kind.
func Cancel(ctx context.Context, tx pgx.Tx, userID uuid.UUID, kind Kind) error {
	return cancel(ctx, letterdb.New(tx), &userID, kind)
}

func cancel(ctx context.Context, q *letterdb.Queries, userID *uuid.UUID, kind Kind) error {
	if err := q.CancelLetters(ctx, letterdb.CancelLettersParams{UserID: userID, Kind: string(kind)}); err != nil {
		return fmt.Errorf("cancel letters: %w", err)
	}
	return nil
}

// CheckLink returns ErrLink when UseLink would refuse the key. It lets the caller
// refuse early, before expensive work.
func CheckLink(ctx context.Context, db letterdb.DBTX, kind Kind, key string) error {
	works, err := letterdb.New(db).LinkWorks(ctx, letterdb.LinkWorksParams{LinkHash: hashKey(key), Kind: string(kind)})
	if err != nil {
		return fmt.Errorf("check link: %w", err)
	}
	if !works {
		return ErrLink
	}
	return nil
}

// UseLink turns the link off and returns its owner. Of several parallel requests only
// one gets the owner, the others get ErrLink.
func UseLink(ctx context.Context, tx pgx.Tx, kind Kind, key string) (uuid.UUID, error) {
	owner, err := letterdb.New(tx).UseLink(ctx, letterdb.UseLinkParams{LinkHash: hashKey(key), Kind: string(kind)})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && owner == nil {
		return uuid.UUID{}, ErrLink
	}
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("use link: %w", err)
	}
	return *owner, nil
}

// Source finds letters whose event is lost.
func Source() outbox.Source {
	return outbox.NewSource(Group, func(ctx context.Context, tx pgx.Tx) ([]outbox.LetterEvent, error) {
		ids, err := letterdb.New(tx).ListWaiting(ctx, time.Now().Add(-sendWithin))
		if err != nil {
			return nil, fmt.Errorf("list waiting letters: %w", err)
		}
		events := make([]outbox.LetterEvent, 0, len(ids))
		for _, id := range ids {
			events = append(events, outbox.LetterEvent{LetterID: id})
		}
		return events, nil
	}, outbox.LetterQueued)
}

// linkTTL returns zero for letters without a one-time link.
func linkTTL(kind Kind) time.Duration {
	switch kind {
	case KindConfirmEmail:
		return confirmTTL
	case KindResetPassword:
		return resetTTL
	}
	return 0
}

func newKey() string {
	raw := make([]byte, linkKeyLength)
	_, _ = rand.Read(raw) // crypto/rand.Read never fails
	return base64.RawURLEncoding.EncodeToString(raw)
}

// hashKey uses a fast hash: the key has 256 random bits and cannot be guessed.
func hashKey(key string) []byte {
	sum := sha256.Sum256([]byte(key))
	return sum[:]
}
