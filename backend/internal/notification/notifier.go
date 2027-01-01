package notification

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/backend/internal/notification/notificationdb"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/post"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

const (
	// retention is how long notifications are kept. Three months cover a long
	// break of a user, and older news is on the pages of the videos anyway. It
	// must stay longer than the week for which an event can be repeated: a deleted
	// row no longer protects from a second notification.
	retention     = 90 * 24 * time.Hour
	cleanInterval = time.Hour
)

// Notifier stores notifications in the worker. An event can come twice, and the
// unique dedup_key lets only the first one add a row. The signals are sent every
// time: an earlier try may have failed before them, and an extra one is harmless.
type Notifier struct {
	q       *notificationdb.Queries
	signals *Signals
	logger  *slog.Logger
}

// NewNotifier returns a notifier for the worker.
func NewNotifier(pool *pgxpool.Pool, signals *Signals, logger *slog.Logger) *Notifier {
	return &Notifier{q: notificationdb.New(pool), signals: signals, logger: logger}
}

// payload is what a row keeps. The texts are not here, because they can be
// changed, hidden or deleted later.
type payload struct {
	VideoID        uuid.UUID `json:"videoId,omitzero"`
	PostID         uuid.UUID `json:"postId,omitzero"`
	CommentID      uuid.UUID `json:"commentId,omitzero"`
	ChannelID      uuid.UUID `json:"channelId,omitzero"`
	PlaylistID     uuid.UUID `json:"playlistId,omitzero"`
	ContentVersion int32     `json:"contentVersion"`
	FailureCode    string    `json:"failureCode,omitempty"`
	AppealID       uuid.UUID `json:"appealId,omitzero"`
}

// HandleVideoStatus tells the author about every new status, and the subscribers
// about a video that is published for the first time.
func (n *Notifier) HandleVideoStatus(ctx context.Context, raw json.RawMessage) error {
	var event outbox.VideoStatusEvent
	if err := json.Unmarshal(raw, &event); err != nil {
		return fmt.Errorf("decode event: %w", err)
	}
	if event.VideoID == uuid.Nil {
		return errors.New("event has no video")
	}
	owner, err := n.q.GetVideoOwner(ctx, event.VideoID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // deleted
	}
	if err != nil {
		return fmt.Errorf("get the author: %w", err)
	}

	body, err := json.Marshal(payload{
		VideoID: event.VideoID, ContentVersion: event.ContentVersion, FailureCode: event.FailureCode,
	})
	if err != nil {
		return fmt.Errorf("encode payload: %w", err)
	}
	if kind, change := authorKind(event); kind != "" {
		if err := n.q.AddVideoNotification(ctx, notificationdb.AddVideoNotificationParams{
			VideoID: event.VideoID, Kind: string(kind), Payload: body,
			DedupKey: fmt.Sprintf("%s:%s:%s", kind, event.VideoID, change),
		}); err != nil {
			return fmt.Errorf("notify the author: %w", err)
		}
		if err := n.signals.notifyUsers(ctx, owner); err != nil {
			return err
		}
	}
	status := signal{Event: Event{Name: eventVideoStatus, VideoID: event.VideoID}, UserIDs: []uuid.UUID{owner}}
	if err := n.signals.send(ctx, status); err != nil {
		return err
	}
	if !event.IsFirstPublication {
		return nil
	}

	if err := n.q.AddNewVideoNotifications(ctx, notificationdb.AddNewVideoNotificationsParams{
		VideoID: event.VideoID, Payload: body,
	}); err != nil {
		return fmt.Errorf("notify subscribers: %w", err)
	}
	recipients, err := n.q.ListNewVideoRecipients(ctx, event.VideoID)
	if err != nil {
		return fmt.Errorf("list subscribers: %w", err)
	}
	return n.signals.notifyUsers(ctx, recipients...)
}

// authorKind returns the notification for a status, if there is one, and what
// tells this change from others of the same kind. A version of the texts gets one
// result, but a new file after a failure has the same version.
func authorKind(event outbox.VideoStatusEvent) (kind Kind, change string) {
	if event.IsAppeal {
		return "", ""
	}
	version := fmt.Sprint(event.ContentVersion)
	switch video.Status(event.Status) {
	case video.StatusPublished:
		return KindVideoPublished, version
	case video.StatusRejected:
		return KindVideoRejected, version
	case video.StatusFailed:
		return KindVideoFailed, event.ChangeID.String()
	}
	return "", ""
}

// HandleComment tells the author of a comment that it is rejected. About a new
// published one it tells the author of the video or the post and the user who is answered.
func (n *Notifier) HandleComment(ctx context.Context, raw json.RawMessage) error {
	var event outbox.CommentCheckedEvent
	if err := json.Unmarshal(raw, &event); err != nil {
		return fmt.Errorf("decode event: %w", err)
	}
	if event.CommentID == uuid.Nil {
		return errors.New("event has no comment")
	}
	users, err := n.q.GetCommentUsers(ctx, event.CommentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // deleted
	}
	if err != nil {
		return fmt.Errorf("get comment: %w", err)
	}

	about := payload{CommentID: event.CommentID, ContentVersion: event.ContentVersion}
	if users.VideoID != nil {
		about.VideoID = *users.VideoID
	} else if users.PostID != nil {
		about.PostID = *users.PostID
	}
	page := signal{Event: Event{Name: eventComment, VideoID: about.VideoID, PostID: about.PostID}}
	if !event.IsPublished {
		// Others must not learn about it even from an empty signal.
		page.UserIDs = []uuid.UUID{users.AuthorID}
		key := fmt.Sprintf("%s:%s:%d", KindCommentRejected, event.CommentID, event.ContentVersion)
		if err := n.notifyAboutComment(ctx, KindCommentRejected, users.AuthorID, key, about); err != nil {
			return err
		}
		return n.signals.send(ctx, page)
	}

	// An edited comment that is published again is not new, so the keys have no
	// version. The author of the video or the post has the same key for both kinds and gets
	// one notification, even if the answered comment is deleted between two tries.
	answered := users.AnsweredUserID
	if answered != nil && *answered != users.AuthorID && *answered != users.OwnerID {
		key := fmt.Sprintf("%s:%s", KindCommentReply, event.CommentID)
		if err := n.notifyAboutComment(ctx, KindCommentReply, *answered, key, about); err != nil {
			return err
		}
	}
	if users.AuthorID != users.OwnerID {
		kind := KindNewComment
		if answered != nil && *answered == users.OwnerID {
			kind = KindCommentReply
		}
		key := fmt.Sprintf("%s:%s", KindNewComment, event.CommentID)
		if err := n.notifyAboutComment(ctx, kind, users.OwnerID, key, about); err != nil {
			return err
		}
	}
	return n.signals.send(ctx, page)
}

func (n *Notifier) notifyAboutComment(
	ctx context.Context, kind Kind, receiver uuid.UUID, key string, about payload,
) error {
	body, err := json.Marshal(about)
	if err != nil {
		return fmt.Errorf("encode payload: %w", err)
	}
	if err := n.q.AddNotification(ctx, notificationdb.AddNotificationParams{
		UserID: receiver, Kind: string(kind), Payload: body, DedupKey: key,
	}); err != nil {
		return fmt.Errorf("notify about a comment: %w", err)
	}
	return n.signals.notifyUsers(ctx, receiver)
}

// HandlePost tells the author that a post is rejected or has a broken image, and the
// subscribers about a post that is published for the first time. The author sees the
// publication on the page, which waits for it.
func (n *Notifier) HandlePost(ctx context.Context, raw json.RawMessage) error {
	var event outbox.PostCheckedEvent
	if err := json.Unmarshal(raw, &event); err != nil {
		return fmt.Errorf("decode event: %w", err)
	}
	if event.PostID == uuid.Nil {
		return errors.New("event has no post")
	}
	about := payload{PostID: event.PostID, ContentVersion: event.ContentVersion}
	var kind Kind
	switch post.Status(event.Status) {
	case post.StatusRejected:
		kind = KindPostRejected
	case post.StatusFailed:
		kind = KindPostFailed
	}
	if kind != "" {
		owner, err := n.q.GetPostOwner(ctx, event.PostID)
		return n.notifyOwner(ctx, kind, owner, err, event.PostID, about)
	}
	if !event.IsFirstPublication {
		return nil
	}
	body, err := json.Marshal(about)
	if err != nil {
		return fmt.Errorf("encode payload: %w", err)
	}
	receivers, err := n.q.AddNewPostNotifications(ctx, notificationdb.AddNewPostNotificationsParams{
		PostID: event.PostID, Payload: body,
	})
	if err != nil {
		return fmt.Errorf("notify subscribers: %w", err)
	}
	return n.signals.notifyUsers(ctx, receivers...)
}

// HandleChannelRejected tells the owner that the new texts of the channel are
// rejected.
func (n *Notifier) HandleChannelRejected(ctx context.Context, raw json.RawMessage) error {
	var event outbox.ChannelEvent
	if err := json.Unmarshal(raw, &event); err != nil {
		return fmt.Errorf("decode event: %w", err)
	}
	if event.ChannelID == uuid.Nil {
		return errors.New("event has no channel")
	}
	owner, err := n.q.GetChannelOwner(ctx, event.ChannelID)
	return n.notifyOwner(ctx, KindChannelRejected, owner, err, event.ChannelID,
		payload{ChannelID: event.ChannelID, ContentVersion: event.ContentVersion})
}

// HandlePlaylistRejected tells the owner that the title of the playlist is
// rejected.
func (n *Notifier) HandlePlaylistRejected(ctx context.Context, raw json.RawMessage) error {
	var event outbox.PlaylistEvent
	if err := json.Unmarshal(raw, &event); err != nil {
		return fmt.Errorf("decode event: %w", err)
	}
	if event.PlaylistID == uuid.Nil {
		return errors.New("event has no playlist")
	}
	owner, err := n.q.GetPlaylistOwner(ctx, event.PlaylistID)
	return n.notifyOwner(ctx, KindPlaylistRejected, owner, err, event.PlaylistID,
		payload{PlaylistID: event.PlaylistID, ContentVersion: event.ContentVersion})
}

// notifyOwner takes the error of the search for the owner too.
func (n *Notifier) notifyOwner(
	ctx context.Context, kind Kind, owner uuid.UUID, ownerErr error, id uuid.UUID, about payload,
) error {
	if errors.Is(ownerErr, pgx.ErrNoRows) {
		return nil // deleted
	}
	if ownerErr != nil {
		return fmt.Errorf("get the owner: %w", ownerErr)
	}
	body, err := json.Marshal(about)
	if err != nil {
		return fmt.Errorf("encode payload: %w", err)
	}
	if err := n.q.AddNotification(ctx, notificationdb.AddNotificationParams{
		UserID: owner, Kind: string(kind), Payload: body,
		DedupKey: fmt.Sprintf("%s:%s:%d", kind, id, about.ContentVersion),
	}); err != nil {
		return fmt.Errorf("notify the owner: %w", err)
	}
	return n.signals.notifyUsers(ctx, owner)
}

// HandleAppeal tells the author what the moderator has answered.
func (n *Notifier) HandleAppeal(ctx context.Context, raw json.RawMessage) error {
	var event outbox.AppealEvent
	if err := json.Unmarshal(raw, &event); err != nil {
		return fmt.Errorf("decode event: %w", err)
	}
	if event.AppealID == uuid.Nil {
		return errors.New("event has no appeal")
	}
	appeal, err := n.q.GetAppeal(ctx, event.AppealID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // the content is deleted
	}
	if err != nil {
		return fmt.Errorf("get appeal: %w", err)
	}
	about := payload{AppealID: event.AppealID, ContentVersion: appeal.ContentVersion}
	for _, id := range []struct{ from, to *uuid.UUID }{
		{appeal.VideoID, &about.VideoID}, {appeal.PostID, &about.PostID}, {appeal.CommentID, &about.CommentID},
		{appeal.ChannelID, &about.ChannelID}, {appeal.PlaylistID, &about.PlaylistID},
	} {
		if id.from != nil {
			*id.to = *id.from
		}
	}
	body, err := json.Marshal(about)
	if err != nil {
		return fmt.Errorf("encode payload: %w", err)
	}
	kind := KindAppealRejected
	if event.IsApproved {
		kind = KindAppealApproved
	}
	if err := n.q.AddNotification(ctx, notificationdb.AddNotificationParams{
		UserID: appeal.AuthorID, Kind: string(kind), Payload: body, DedupKey: fmt.Sprintf("%s:%s", kind, event.AppealID),
	}); err != nil {
		return fmt.Errorf("notify about an appeal: %w", err)
	}
	return n.signals.notifyUsers(ctx, appeal.AuthorID)
}

// RunCleaner deletes old notifications until the context is cancelled.
func (n *Notifier) RunCleaner(ctx context.Context) {
	ticker := time.NewTicker(cleanInterval)
	defer ticker.Stop()
	for {
		if err := n.Clean(ctx); err != nil && ctx.Err() == nil {
			n.logger.Error("clean notifications", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Clean deletes the notifications that are older than the retention time.
func (n *Notifier) Clean(ctx context.Context) error {
	deleted, err := n.q.DeleteOldNotifications(ctx, time.Now().Add(-retention))
	if err != nil {
		return fmt.Errorf("delete old notifications: %w", err)
	}
	if deleted > 0 {
		n.logger.Info("old notifications deleted", "count", deleted)
	}
	return nil
}
