package moderation

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/VasyliskG/lumen-stream/backend/internal/moderation/moderationdb"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
)

// Group is the consumer group that sends content to the moderation service.
const Group = "moderation"

// Sources describes the content that waits for a check, so that the outbox can
// repeat its lost events. The repeated check has the same idempotency key.
func Sources() []outbox.Source {
	return []outbox.Source{
		waitingSource((*moderationdb.Queries).ListWaitingVideos, func(r moderationdb.ListWaitingVideosRow) outbox.VideoEvent {
			return outbox.VideoEvent{VideoID: r.ID, ContentVersion: r.ContentVersion}
		}, outbox.VideoProcessed, outbox.VideoTextChanged, outbox.VideoAudioQueued),
		waitingSource((*moderationdb.Queries).ListWaitingComments, func(r moderationdb.ListWaitingCommentsRow) outbox.CommentEvent {
			return outbox.CommentEvent{CommentID: r.ID, ContentVersion: r.ContentVersion}
		}, outbox.CommentSubmitted),
		waitingSource((*moderationdb.Queries).ListWaitingChannels, func(r moderationdb.ListWaitingChannelsRow) outbox.ChannelEvent {
			return outbox.ChannelEvent{ChannelID: r.ID, ContentVersion: r.ContentVersion}
		}, outbox.ChannelSubmitted),
		waitingSource((*moderationdb.Queries).ListWaitingPlaylists, func(r moderationdb.ListWaitingPlaylistsRow) outbox.PlaylistEvent {
			return outbox.PlaylistEvent{PlaylistID: r.ID, ContentVersion: r.ContentVersion}
		}, outbox.PlaylistSubmitted),
		waitingSource((*moderationdb.Queries).ListWaitingSubtitles, func(r moderationdb.ListWaitingSubtitlesRow) outbox.VideoEvent {
			return outbox.VideoEvent{VideoID: r.VideoID, ContentVersion: r.ContentVersion}
		}, outbox.SubtitlesSubmitted),
		waitingSource((*moderationdb.Queries).ListWaitingPosts, func(r moderationdb.ListWaitingPostsRow) outbox.PostEvent {
			return outbox.PostEvent{PostID: r.ID, ContentVersion: r.ContentVersion}
		}, outbox.PostReady),
	}
}

func waitingSource[R any, E comparable](
	list func(*moderationdb.Queries, context.Context) ([]R, error), event func(R) E, topics ...outbox.Topic,
) outbox.Source {
	return outbox.NewSource(Group, func(ctx context.Context, tx pgx.Tx) ([]E, error) {
		rows, err := list(moderationdb.New(tx), ctx)
		if err != nil {
			return nil, fmt.Errorf("list waiting content: %w", err)
		}
		events := make([]E, 0, len(rows))
		for _, r := range rows {
			events = append(events, event(r))
		}
		return events, nil
	}, topics...)
}
