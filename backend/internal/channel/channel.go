// Package channel manages the public pages of authors. New texts of a channel wait
// for the content check, and until then others see the last approved ones.
package channel

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/backend/internal/channel/channeldb"
	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/identity"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/validation"
)

// Errors that callers are expected to handle.
var (
	ErrNotFound    = errors.New("channel not found")
	ErrExists      = errors.New("the user already has a channel")
	ErrHandleTaken = errors.New("this channel address is taken")
)

var handlePattern = regexp.MustCompile(`^[a-z0-9_-]{3,30}$`)

// Status tells whether others see the current texts of a channel.
type Status string

// Statuses of a channel. The channel itself is always visible.
const (
	StatusModeration Status = "moderation"
	StatusReview     Status = "review"
	StatusPublished  Status = "published"
	StatusRejected   Status = "rejected"
)

// Channel is the public page of an author. The owner gets the latest texts,
// others the approved ones.
type Channel struct {
	ID              uuid.UUID
	Handle          string
	Title           string
	Description     string
	SubscriberCount int64
	IsSubscribed    bool // by the user who asks
	IsOwn           bool // the user who asks is the owner
	// Status and Reason, which explains a rejection, are only for the owner.
	Status Status
	Reason *string
}

// Input is what the author can change.
type Input struct {
	Handle      string
	Title       string
	Description string
}

// Service manages channels.
type Service struct {
	pool *pgxpool.Pool
	q    *channeldb.Queries
}

// NewService returns a service that stores its data in pool.
func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, q: channeldb.New(pool)}
}

// Create opens the only channel of the user, makes the user an author and asks to
// check the texts.
func (s *Service) Create(ctx context.Context, ownerID uuid.UUID, in Input) (Channel, error) {
	in, err := clean(in)
	if err != nil {
		return Channel{}, err
	}
	var id uuid.UUID
	err = database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		row, err := s.q.WithTx(tx).CreateChannel(ctx, channeldb.CreateChannelParams{
			OwnerID: ownerID, Handle: in.Handle, Title: in.Title, Description: in.Description,
		})
		if err != nil {
			return saveError(err)
		}
		id = row.ID
		if err := submit(ctx, tx, id, row.ContentVersion); err != nil {
			return err
		}
		return identity.AddRole(ctx, tx, ownerID, identity.RoleAuthor)
	})
	if err != nil {
		return Channel{}, err
	}
	return s.Get(ctx, id, &ownerID)
}

// Update changes the channel if it belongs to the user. New texts are checked
// before others see them; a new handle works at once.
func (s *Service) Update(ctx context.Context, ownerID, id uuid.UUID, in Input) (Channel, error) {
	in, err := clean(in)
	if err != nil {
		return Channel{}, err
	}
	err = database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		old, err := q.LockOwnChannel(ctx, channeldb.LockOwnChannelParams{ID: id, OwnerID: ownerID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock channel: %w", err)
		}
		if err := q.SetHandle(ctx, channeldb.SetHandleParams{ID: id, Handle: in.Handle}); err != nil {
			return saveError(err)
		}
		if in.Title == old.OwnTitle && in.Description == old.OwnDescription {
			return nil // a rejected text does not get another try
		}
		if old.WasApproved && in.Title == old.Title && in.Description == old.Description {
			// The author has returned to what everyone sees already.
			if err := q.DropDraft(ctx, id); err != nil {
				return fmt.Errorf("drop draft: %w", err)
			}
			return nil
		}
		version, err := q.SubmitTexts(ctx, channeldb.SubmitTextsParams{ID: id, Title: in.Title, Description: in.Description})
		if err != nil {
			return fmt.Errorf("save texts: %w", err)
		}
		return submit(ctx, tx, id, version)
	})
	if err != nil {
		return Channel{}, err
	}
	return s.Get(ctx, id, &ownerID)
}

// submit asks the worker to check this version of the texts.
func submit(ctx context.Context, tx pgx.Tx, id uuid.UUID, version int32) error {
	return outbox.Add(ctx, tx, outbox.ChannelSubmitted, outbox.ChannelEvent{ChannelID: id, ContentVersion: version})
}

// Get returns a channel. The viewer is nil for a guest.
func (s *Service) Get(ctx context.Context, id uuid.UUID, viewer *uuid.UUID) (Channel, error) {
	row, err := s.q.GetChannel(ctx, channeldb.GetChannelParams{ID: id, ViewerID: viewer})
	if errors.Is(err, pgx.ErrNoRows) {
		return Channel{}, ErrNotFound
	}
	if err != nil {
		return Channel{}, fmt.Errorf("get channel: %w", err)
	}
	found := Channel{
		ID: row.ID, Handle: row.Handle, Title: row.Title, Description: row.Description,
		SubscriberCount: row.SubscriberCount, IsSubscribed: row.IsSubscribed, IsOwn: row.IsOwner,
	}
	if row.IsOwner {
		found.Status = Status(row.Status)
		if row.Reason != "" {
			found.Reason = &row.Reason
		}
	}
	return found, nil
}

func clean(in Input) (Input, error) {
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	var check validation.Checker
	if !handlePattern.MatchString(in.Handle) {
		check.Fail("handle", "must be 3 to 30 characters: a-z, 0-9, _ and -")
	}
	check.Line("title", in.Title, 1, 100)
	check.Length("description", in.Description, 0, 5000)
	return in, check.Err()
}

func saveError(err error) error {
	switch database.UniqueViolation(err) {
	case "":
		return fmt.Errorf("save channel: %w", err)
	case "channels_owner_id_key":
		return ErrExists
	default:
		return ErrHandleTaken
	}
}
