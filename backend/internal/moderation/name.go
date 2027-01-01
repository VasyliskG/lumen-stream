package moderation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/VasyliskG/lumen-stream/backend/internal/channel"
	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/moderation/moderationdb"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/playlist"
)

// HandleChannel checks the new title and description of a channel. Until the
// verdict others see the approved ones.
func (c *Checker) HandleChannel(ctx context.Context, payload json.RawMessage) error {
	var event outbox.ChannelEvent
	if err := json.Unmarshal(payload, &event); err != nil {
		return fmt.Errorf("decode event: %w", err)
	}
	if event.ChannelID == uuid.Nil {
		return errors.New("event has no channel")
	}
	name := nameTarget{channelID: &event.ChannelID, version: event.ContentVersion}
	return c.checkTexts(ctx, submission{
		kind: ContentChannel, id: event.ChannelID, version: event.ContentVersion, reasons: channelReasons,
		begin: func(ctx context.Context) ([]Item, error) {
			var items []Item
			err := c.currentChannel(ctx, event, func(_ pgx.Tx, q *moderationdb.Queries, found moderationdb.LockChannelRow) error {
				items = []Item{Text(labelTitle, found.DraftTitle)}
				if found.DraftDescription != "" {
					items = append(items, Text(labelDescription, found.DraftDescription))
				}
				return name.start(ctx, q)
			})
			return items, err
		},
		finish: func(ctx context.Context, result outcome) error {
			return c.currentChannel(ctx, event, func(tx pgx.Tx, q *moderationdb.Queries, _ moderationdb.LockChannelRow) error {
				result, err := name.finish(ctx, q, result)
				if err != nil {
					return err
				}
				return setChannelVerdict(ctx, tx, q, event, result.verdict)
			})
		},
	})
}

// HandlePlaylist checks the title of a public playlist. Until the verdict only
// the owner sees the playlist.
func (c *Checker) HandlePlaylist(ctx context.Context, payload json.RawMessage) error {
	var event outbox.PlaylistEvent
	if err := json.Unmarshal(payload, &event); err != nil {
		return fmt.Errorf("decode event: %w", err)
	}
	if event.PlaylistID == uuid.Nil {
		return errors.New("event has no playlist")
	}
	name := nameTarget{playlistID: &event.PlaylistID, version: event.ContentVersion}
	return c.checkTexts(ctx, submission{
		kind: ContentPlaylist, id: event.PlaylistID, version: event.ContentVersion, reasons: playlistReasons,
		begin: func(ctx context.Context) ([]Item, error) {
			var items []Item
			err := c.currentPlaylist(ctx, event, func(_ pgx.Tx, q *moderationdb.Queries, found moderationdb.LockPlaylistRow) error {
				items = []Item{Text(labelTitle, found.Title)}
				return name.start(ctx, q)
			})
			return items, err
		},
		finish: func(ctx context.Context, result outcome) error {
			return c.currentPlaylist(ctx, event, func(tx pgx.Tx, q *moderationdb.Queries, _ moderationdb.LockPlaylistRow) error {
				result, err := name.finish(ctx, q, result)
				if err != nil {
					return err
				}
				return setPlaylistVerdict(ctx, tx, q, event, result.verdict)
			})
		},
	})
}

// nameTarget is a version of a channel, a playlist, subtitles or a post, the others are
// nil.
type nameTarget struct {
	channelID, playlistID, subtitlesID, postID *uuid.UUID
	version                                    int32
}

func (t nameTarget) start(ctx context.Context, q *moderationdb.Queries) error {
	if err := q.DropOutdatedNameChecks(ctx, moderationdb.DropOutdatedNameChecksParams{
		ChannelID: t.channelID, PlaylistID: t.playlistID, SubtitlesID: t.subtitlesID, PostID: t.postID,
		ContentVersion: t.version,
	}); err != nil {
		return fmt.Errorf("drop outdated checks: %w", err)
	}
	if err := q.StartNameCheck(ctx, moderationdb.StartNameCheckParams{
		ChannelID: t.channelID, PlaylistID: t.playlistID, SubtitlesID: t.subtitlesID, PostID: t.postID,
		ContentVersion: t.version,
	}); err != nil {
		return fmt.Errorf("start check: %w", err)
	}
	return nil
}

// finish saves the check and returns the result that counts.
func (t nameTarget) finish(ctx context.Context, q *moderationdb.Queries, result outcome) (outcome, error) {
	about := target{channelID: t.channelID, playlistID: t.playlistID, subtitlesID: t.subtitlesID, postID: t.postID}
	result, err := settle(ctx, q, about, t.version, result)
	if err != nil {
		return outcome{}, err
	}
	if err := q.FinishNameCheck(ctx, moderationdb.FinishNameCheckParams{
		ChannelID: t.channelID, PlaylistID: t.playlistID, SubtitlesID: t.subtitlesID, PostID: t.postID,
		ContentVersion: t.version, Status: checkStatus(result.verdict), ExternalID: result.checkID, Reason: result.reason,
		Categories: result.categories, IsEscalated: result.escalated, IsPlatformReview: result.isPlatformReview,
	}); err != nil {
		return outcome{}, fmt.Errorf("save the check: %w", err)
	}
	return result, nil
}

// setChannelVerdict shows the new texts to everyone, or keeps the old ones and
// tells the notification module about a rejection.
func setChannelVerdict(
	ctx context.Context, tx pgx.Tx, q *moderationdb.Queries, event outbox.ChannelEvent, verdict Verdict,
) error {
	if verdict == VerdictAllow {
		if err := q.ApproveChannel(ctx, event.ChannelID); err != nil {
			return fmt.Errorf("approve the channel: %w", err)
		}
		return nil
	}
	status := channel.StatusReview
	if verdict == VerdictReject {
		status = channel.StatusRejected
	}
	if err := q.SetChannelStatus(ctx, moderationdb.SetChannelStatusParams{ID: event.ChannelID, Status: string(status)}); err != nil {
		return fmt.Errorf("save the channel status: %w", err)
	}
	if status == channel.StatusReview {
		return nil
	}
	return outbox.Add(ctx, tx, outbox.ChannelRejected, event)
}

func setPlaylistVerdict(
	ctx context.Context, tx pgx.Tx, q *moderationdb.Queries, event outbox.PlaylistEvent, verdict Verdict,
) error {
	status := playlist.StatusReview
	switch verdict {
	case VerdictAllow:
		status = playlist.StatusPublished
	case VerdictReject:
		status = playlist.StatusRejected
	}
	if err := q.SetPlaylistStatus(ctx, moderationdb.SetPlaylistStatusParams{ID: event.PlaylistID, Status: string(status)}); err != nil {
		return fmt.Errorf("save the playlist status: %w", err)
	}
	if status != playlist.StatusRejected {
		return nil
	}
	return outbox.Add(ctx, tx, outbox.PlaylistRejected, event)
}

// currentChannel locks the channel and runs fn if this version still waits for a
// check.
func (c *Checker) currentChannel(
	ctx context.Context, event outbox.ChannelEvent,
	fn func(pgx.Tx, *moderationdb.Queries, moderationdb.LockChannelRow) error,
) error {
	return database.InTx(ctx, c.pool, func(tx pgx.Tx) error {
		q := c.q.WithTx(tx)
		found, err := q.LockChannel(ctx, event.ChannelID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errStale // the owner is deleted
		}
		if err != nil {
			return fmt.Errorf("lock channel: %w", err)
		}
		if channel.Status(found.Status) != channel.StatusModeration || found.ContentVersion != event.ContentVersion {
			return errStale
		}
		return fn(tx, q, found)
	})
}

// currentPlaylist does the same for a playlist.
func (c *Checker) currentPlaylist(
	ctx context.Context, event outbox.PlaylistEvent,
	fn func(pgx.Tx, *moderationdb.Queries, moderationdb.LockPlaylistRow) error,
) error {
	return database.InTx(ctx, c.pool, func(tx pgx.Tx) error {
		q := c.q.WithTx(tx)
		found, err := q.LockPlaylist(ctx, event.PlaylistID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errStale
		}
		if err != nil {
			return fmt.Errorf("lock playlist: %w", err)
		}
		if playlist.Status(found.Status) != playlist.StatusModeration || found.ContentVersion != event.ContentVersion {
			return errStale
		}
		return fn(tx, q, found)
	})
}
