// Package channel manages the public pages of authors.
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
	"github.com/VasyliskG/lumen-stream/backend/internal/validation"
)

// Errors that callers are expected to handle.
var (
	ErrNotFound    = errors.New("channel not found")
	ErrExists      = errors.New("the user already has a channel")
	ErrHandleTaken = errors.New("this channel address is taken")
)

var handlePattern = regexp.MustCompile(`^[a-z0-9_-]{3,30}$`)

// Channel is the public page of an author.
type Channel struct {
	ID              uuid.UUID
	Handle          string
	Title           string
	Description     string
	SubscriberCount int64
	IsSubscribed    bool // by the user who asks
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

// Create opens the only channel of the user and makes the user an author.
func (s *Service) Create(ctx context.Context, ownerID uuid.UUID, in Input) (Channel, error) {
	in, err := clean(in)
	if err != nil {
		return Channel{}, err
	}
	var id uuid.UUID
	err = database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		id, err = s.q.WithTx(tx).CreateChannel(ctx, channeldb.CreateChannelParams{
			OwnerID: ownerID, Handle: in.Handle, Title: in.Title, Description: in.Description,
		})
		if err != nil {
			return saveError(err)
		}
		return identity.AddRole(ctx, tx, ownerID, identity.RoleAuthor)
	})
	if err != nil {
		return Channel{}, err
	}
	return s.Get(ctx, id, &ownerID)
}

// Update changes the channel if it belongs to the user.
func (s *Service) Update(ctx context.Context, ownerID, id uuid.UUID, in Input) (Channel, error) {
	in, err := clean(in)
	if err != nil {
		return Channel{}, err
	}
	n, err := s.q.UpdateChannel(ctx, channeldb.UpdateChannelParams{
		ID: id, OwnerID: ownerID, Handle: in.Handle, Title: in.Title, Description: in.Description,
	})
	if err != nil {
		return Channel{}, saveError(err)
	}
	if n == 0 {
		return Channel{}, ErrNotFound
	}
	return s.Get(ctx, id, &ownerID)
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
	return Channel(row), nil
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
