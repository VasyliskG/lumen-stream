// Package notification tells users about news: what happened to their videos and
// comments, and what is new on the channels they follow. The worker stores the
// notifications, and the API server shows them and sends signals to open pages.
package notification

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/backend/internal/notification/notificationdb"
	"github.com/VasyliskG/lumen-stream/backend/internal/page"
)

const (
	// maxUnread is one more than the largest number that the client shows.
	maxUnread = 100
	// excerptLength is how much of a comment or a post the list shows, in characters.
	excerptLength = 200
)

// Kind tells what a notification is about.
type Kind string

// Kinds of notifications.
const (
	KindVideoPublished  Kind = "video_published"
	KindVideoRejected   Kind = "video_rejected"
	KindVideoFailed     Kind = "video_failed"
	KindCommentRejected Kind = "comment_rejected"
	KindNewVideo        Kind = "new_video"
	KindNewComment      Kind = "new_comment"
	KindCommentReply    Kind = "comment_reply"

	KindNewPost      Kind = "new_post"
	KindPostRejected Kind = "post_rejected"
	KindPostFailed   Kind = "post_failed"

	KindChannelRejected  Kind = "channel_rejected"
	KindPlaylistRejected Kind = "playlist_rejected"

	KindAppealApproved Kind = "appeal_approved"
	KindAppealRejected Kind = "appeal_rejected"
)

// Notification is one piece of news. The texts are nil when the video, the
// post or the comment is deleted or hidden from the user.
type Notification struct {
	ID            uuid.UUID
	Kind          Kind
	VideoID       *uuid.UUID
	VideoTitle    *string
	PostID        *uuid.UUID
	PostBody      *string // the beginning of the text
	ChannelTitle  *string
	CommentID     *uuid.UUID
	ThreadID      *uuid.UUID // only for a reply: the first comment of its thread
	CommentAuthor *string
	CommentBody   *string
	PlaylistTitle *string // only while the playlist has the title that was rejected
	Reason        *string
	AppealAbout   *string // the type of the content, only for appeals
	ReadAt        *time.Time
	CreatedAt     time.Time
}

// Service shows users their notifications.
type Service struct {
	q       *notificationdb.Queries
	signals *Signals
	logger  *slog.Logger
}

// NewService returns a service that reads the notifications from pool.
func NewService(pool *pgxpool.Pool, signals *Signals, logger *slog.Logger) *Service {
	return &Service{q: notificationdb.New(pool), signals: signals, logger: logger}
}

// List returns a page of the user's notifications, newest first, and the
// position of the next page.
func (s *Service) List(ctx context.Context, userID uuid.UUID, before *page.Position, limit int32) ([]Notification, *page.Position, error) {
	params := notificationdb.ListNotificationsParams{UserID: userID, ExcerptLength: excerptLength, MaxRows: limit + 1}
	if before != nil {
		params.BeforeID, params.BeforeTime = &before.ID, &before.Time
	}
	rows, err := s.q.ListNotifications(ctx, params)
	if err != nil {
		return nil, nil, fmt.Errorf("list notifications: %w", err)
	}
	rows, next := page.Cut(rows, limit, func(r notificationdb.ListNotificationsRow) page.Position {
		return page.Position{Time: r.CreatedAt, ID: r.ID}
	})
	items := make([]Notification, 0, len(rows))
	for _, r := range rows {
		items = append(items, Notification{
			ID: r.ID, Kind: Kind(r.Kind), VideoID: r.VideoID, VideoTitle: r.VideoTitle, ChannelTitle: r.ChannelTitle,
			PostID: r.PostID, PostBody: optional(r.PostBody), CommentID: r.CommentID, ThreadID: r.ThreadID,
			CommentAuthor: r.CommentAuthor, CommentBody: optional(r.CommentBody),
			PlaylistTitle: optional(r.PlaylistTitle), Reason: optional(r.Reason),
			AppealAbout: optional(r.AppealAbout),
			ReadAt:      r.ReadAt, CreatedAt: r.CreatedAt,
		})
	}
	return items, next, nil
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// CountUnread returns the number of unread notifications, at most 100.
func (s *Service) CountUnread(ctx context.Context, userID uuid.UUID) (int64, error) {
	n, err := s.q.CountUnread(ctx, notificationdb.CountUnreadParams{UserID: userID, MaxCount: maxUnread})
	if err != nil {
		return 0, fmt.Errorf("count unread notifications: %w", err)
	}
	return n, nil
}

// MarkRead marks the notifications that are not newer than until, so one that
// came after the user had opened the list stays unread.
func (s *Service) MarkRead(ctx context.Context, userID uuid.UUID, until time.Time) error {
	n, err := s.q.MarkRead(ctx, notificationdb.MarkReadParams{UserID: userID, Until: until})
	if err != nil {
		return fmt.Errorf("mark notifications as read: %w", err)
	}
	if n == 0 {
		return nil
	}
	// The number changes on the other devices too. It is not worth an error.
	if err := s.signals.notifyUsers(ctx, userID); err != nil {
		s.logger.Warn("signal about read notifications", "error", err)
	}
	return nil
}
