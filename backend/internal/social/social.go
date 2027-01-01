// Package social keeps the likes of videos and posts and the subscriptions to channels.
package social

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/page"
	"github.com/VasyliskG/lumen-stream/backend/internal/post"
	"github.com/VasyliskG/lumen-stream/backend/internal/social/socialdb"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

// Errors that callers are expected to handle.
var (
	ErrChannelNotFound = errors.New("channel not found")
	ErrOwnChannel      = errors.New("you cannot subscribe to your own channel")
)

// Channel is a channel in the list of subscriptions.
type Channel struct {
	ID     uuid.UUID
	Handle string
	Title  string
}

// Service manages likes and subscriptions.
type Service struct {
	pool *pgxpool.Pool
	q    *socialdb.Queries
}

// NewService returns a service that stores its data in pool.
func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, q: socialdb.New(pool)}
}

// Like adds the like of the viewer to a video the viewer may see. A second like
// changes nothing, so the client can repeat the request safely.
func (s *Service) Like(ctx context.Context, viewer video.Viewer, videoID uuid.UUID) error {
	return s.changeLike(ctx, viewer, videoID, videoLikes, 1)
}

// Unlike removes the like. Removing a missing like changes nothing.
func (s *Service) Unlike(ctx context.Context, viewer video.Viewer, videoID uuid.UUID) error {
	return s.changeLike(ctx, viewer, videoID, videoLikes, -1)
}

// LikePost is Like for a community post.
func (s *Service) LikePost(ctx context.Context, viewer video.Viewer, postID uuid.UUID) error {
	return s.changeLike(ctx, viewer, postID, postLikes, 1)
}

// UnlikePost is Unlike for a community post.
func (s *Service) UnlikePost(ctx context.Context, viewer video.Viewer, postID uuid.UUID) error {
	return s.changeLike(ctx, viewer, postID, postLikes, -1)
}

// likes tells where the likes of one kind of content are.
type likes struct {
	check       func(ctx context.Context, tx pgx.Tx, viewer video.Viewer, id uuid.UUID) error
	notFound    error
	add, remove func(q *socialdb.Queries, ctx context.Context, userID, id uuid.UUID) (int64, error)
	count       func(q *socialdb.Queries, ctx context.Context, id uuid.UUID, delta int64) error
}

var videoLikes = likes{
	check: func(ctx context.Context, tx pgx.Tx, viewer video.Viewer, id uuid.UUID) error {
		return video.CheckWatchable(ctx, tx, viewer, id)
	},
	notFound: video.ErrNotFound,
	add: func(q *socialdb.Queries, ctx context.Context, userID, id uuid.UUID) (int64, error) {
		return q.AddLike(ctx, socialdb.AddLikeParams{UserID: userID, VideoID: id})
	},
	remove: func(q *socialdb.Queries, ctx context.Context, userID, id uuid.UUID) (int64, error) {
		return q.RemoveLike(ctx, socialdb.RemoveLikeParams{UserID: userID, VideoID: id})
	},
	count: func(q *socialdb.Queries, ctx context.Context, id uuid.UUID, delta int64) error {
		return q.ChangeLikeCount(ctx, socialdb.ChangeLikeCountParams{ID: id, Delta: delta})
	},
}

var postLikes = likes{
	check: func(ctx context.Context, tx pgx.Tx, viewer video.Viewer, id uuid.UUID) error {
		return post.CheckVisible(ctx, tx, viewer, id)
	},
	notFound: post.ErrNotFound,
	add: func(q *socialdb.Queries, ctx context.Context, userID, id uuid.UUID) (int64, error) {
		return q.AddPostLike(ctx, socialdb.AddPostLikeParams{UserID: userID, PostID: id})
	},
	remove: func(q *socialdb.Queries, ctx context.Context, userID, id uuid.UUID) (int64, error) {
		return q.RemovePostLike(ctx, socialdb.RemovePostLikeParams{UserID: userID, PostID: id})
	},
	count: func(q *socialdb.Queries, ctx context.Context, id uuid.UUID, delta int64) error {
		return q.ChangePostLikeCount(ctx, socialdb.ChangePostLikeCountParams{ID: id, Delta: delta})
	},
}

// changeLike keeps like_count equal to the number of likes: the counter moves
// only when a row was really added or removed, in the same transaction.
func (s *Service) changeLike(ctx context.Context, viewer video.Viewer, id uuid.UUID, of likes, delta int64) error {
	if viewer.ID == nil {
		return errors.New("viewer must be signed in")
	}
	return database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := of.check(ctx, tx, viewer, id); err != nil {
			return err
		}
		q := s.q.WithTx(tx)
		change := of.add
		if delta < 0 {
			change = of.remove
		}
		n, err := change(q, ctx, *viewer.ID, id)
		if database.ForeignKeyViolation(err) != "" {
			return of.notFound // deleted after the check
		}
		if err != nil {
			return fmt.Errorf("save like: %w", err)
		}
		if n == 0 {
			return nil
		}
		if err := of.count(q, ctx, id, delta); err != nil {
			return fmt.Errorf("count likes: %w", err)
		}
		return nil
	})
}

// Subscribe adds the channel to the subscriptions of the user. A repeated
// request changes nothing.
func (s *Service) Subscribe(ctx context.Context, userID, channelID uuid.UUID) error {
	owner, err := s.channelOwner(ctx, channelID)
	if err != nil {
		return err
	}
	if owner == userID {
		return ErrOwnChannel
	}
	err = s.q.Subscribe(ctx, socialdb.SubscribeParams{UserID: userID, ChannelID: channelID})
	if database.ForeignKeyViolation(err) != "" {
		return ErrChannelNotFound
	}
	if err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}
	return nil
}

// Unsubscribe removes the channel from the subscriptions of the user.
func (s *Service) Unsubscribe(ctx context.Context, userID, channelID uuid.UUID) error {
	if _, err := s.channelOwner(ctx, channelID); err != nil {
		return err
	}
	if err := s.q.Unsubscribe(ctx, socialdb.UnsubscribeParams{UserID: userID, ChannelID: channelID}); err != nil {
		return fmt.Errorf("unsubscribe: %w", err)
	}
	return nil
}

func (s *Service) channelOwner(ctx context.Context, channelID uuid.UUID) (uuid.UUID, error) {
	owner, err := s.q.GetChannelOwner(ctx, channelID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.UUID{}, ErrChannelNotFound
	}
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("get channel: %w", err)
	}
	return owner, nil
}

// Subscriptions returns a page of the channels the user follows, the latest
// subscription first, and the position of the next page.
func (s *Service) Subscriptions(ctx context.Context, userID uuid.UUID, before *page.Position, limit int32) ([]Channel, *page.Position, error) {
	params := socialdb.ListSubscriptionsParams{UserID: userID, MaxRows: limit + 1}
	if before != nil {
		params.BeforeID, params.BeforeTime = &before.ID, &before.Time
	}
	rows, err := s.q.ListSubscriptions(ctx, params)
	if err != nil {
		return nil, nil, fmt.Errorf("list subscriptions: %w", err)
	}
	rows, next := page.Cut(rows, limit, func(r socialdb.ListSubscriptionsRow) page.Position {
		return page.Position{Time: r.CreatedAt, ID: r.ID}
	})
	channels := make([]Channel, 0, len(rows))
	for _, r := range rows {
		channels = append(channels, Channel{ID: r.ID, Handle: r.Handle, Title: r.Title})
	}
	return channels, next, nil
}
