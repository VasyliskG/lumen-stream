// Package outbox stores events in the same transaction as the data they
// describe. The worker delivers them to Redis Streams later, so an event is
// never lost and never appears for a change that was rolled back.
package outbox

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/VasyliskG/lumen-stream/backend/internal/logs"
)

// Topic names an event.
type Topic string

// Stream is the Redis stream that carries the events of the topic.
func (t Topic) Stream() string {
	return "events:" + string(t)
}

// The events of the video module.
const (
	// VideoUploaded asks to transcode the source file.
	VideoUploaded Topic = "video.uploaded"
	// VideoProcessed asks to check the texts and frames of a new video.
	VideoProcessed Topic = "video.processed"
	// VideoAudioQueued asks to check the sound of a video whose texts and frames are
	// checked already. It takes minutes, so it has its own queue.
	VideoAudioQueued Topic = "video.audio_queued"
	// VideoTextChanged asks to check the texts of the video again.
	VideoTextChanged Topic = "video.text_changed"
	// VideoDeleted asks to delete the files of the video.
	VideoDeleted Topic = "video.deleted"
)

// VideoEvent is the payload of the video events.
type VideoEvent struct {
	VideoID        uuid.UUID `json:"videoId"`
	ContentVersion int32     `json:"contentVersion"`
}

// CommentSubmitted asks to check the text of a new or edited comment.
const CommentSubmitted Topic = "comment.submitted"

// CommentEvent is the payload of the comment events. The version lets the
// handler ignore the result for a text that was edited again.
type CommentEvent struct {
	CommentID      uuid.UUID `json:"commentId"`
	ContentVersion int32     `json:"contentVersion"`
}

// The events about names that others will see. The versions work as in comments.
const (
	// ChannelSubmitted asks to check the title and the description of a channel.
	ChannelSubmitted Topic = "channel.submitted"
	// PlaylistSubmitted asks to check the title of a public playlist.
	PlaylistSubmitted Topic = "playlist.submitted"
)

// ChannelEvent is the payload of the channel events.
type ChannelEvent struct {
	ChannelID      uuid.UUID `json:"channelId"`
	ContentVersion int32     `json:"contentVersion"`
}

// PlaylistEvent is the payload of the playlist events.
type PlaylistEvent struct {
	PlaylistID     uuid.UUID `json:"playlistId"`
	ContentVersion int32     `json:"contentVersion"`
}

// SubtitlesSubmitted asks to check a new text of subtitles. The payload is VideoEvent
// with the version of the subtitles.
const SubtitlesSubmitted Topic = "subtitles.submitted"

// The events of the community posts.
const (
	// PostSubmitted asks to convert the images of a new or edited post.
	PostSubmitted Topic = "post.submitted"
	// PostReady asks to check the texts and the images of a post.
	PostReady Topic = "post.ready"
	// PostChecked says that a version of a post is published, rejected or has a broken
	// image.
	PostChecked Topic = "post.checked"
	// PostImagesRemoved asks to delete the files of images that are not in the database
	// any more.
	PostImagesRemoved Topic = "post.images_removed"
)

// PostEvent is the payload of PostSubmitted and PostReady.
type PostEvent struct {
	PostID         uuid.UUID `json:"postId"`
	ContentVersion int32     `json:"contentVersion"`
}

// PostCheckedEvent is the payload of PostChecked.
type PostCheckedEvent struct {
	PostID         uuid.UUID `json:"postId"`
	ContentVersion int32     `json:"contentVersion"`
	Status         string    `json:"status"`
	// IsFirstPublication separates a new post from an edited one.
	IsFirstPublication bool `json:"isFirstPublication,omitempty"`
	// IsAppeal says that the author gets AppealDecided about the same change.
	IsAppeal bool `json:"isAppeal,omitempty"`
}

// PostImagesEvent is the payload of PostImagesRemoved.
type PostImagesEvent struct {
	ImageIDs []uuid.UUID `json:"imageIds"`
}

// The events about results. The notification module tells the users about them.
const (
	// VideoStatusChanged says that a video has moved to another status.
	VideoStatusChanged Topic = "video.status_changed"
	// CommentChecked says that a comment is published or rejected.
	CommentChecked Topic = "comment.checked"
	// ChannelRejected says that the new texts of a channel are rejected.
	ChannelRejected Topic = "channel.rejected"
	// PlaylistRejected says that the title of a playlist is rejected.
	PlaylistRejected Topic = "playlist.rejected"
	// AppealDecided says that a moderator has answered an appeal.
	AppealDecided Topic = "appeal.decided"
)

// VideoStatusEvent is the payload of VideoStatusChanged.
type VideoStatusEvent struct {
	// ChangeID differs for every change, also when a video fails twice.
	ChangeID       uuid.UUID `json:"changeId"`
	VideoID        uuid.UUID `json:"videoId"`
	ContentVersion int32     `json:"contentVersion"`
	Status         string    `json:"status"`
	// IsFirstPublication separates a new video from one with new texts.
	IsFirstPublication bool `json:"isFirstPublication,omitempty"`
	// IsAppeal says that the author gets AppealDecided about the same change.
	IsAppeal bool `json:"isAppeal,omitempty"`
	// FailureCode tells why processing failed.
	FailureCode string `json:"failureCode,omitempty"`
}

// CommentCheckedEvent is the payload of CommentChecked.
type CommentCheckedEvent struct {
	CommentID      uuid.UUID `json:"commentId"`
	ContentVersion int32     `json:"contentVersion"`
	IsPublished    bool      `json:"isPublished"`
}

// AppealEvent is the payload of AppealDecided.
type AppealEvent struct {
	AppealID   uuid.UUID `json:"appealId"`
	IsApproved bool      `json:"isApproved"`
}

// LetterQueued asks to send a letter to a user.
const LetterQueued Topic = "letter.queued"

// LetterEvent is the payload of LetterQueued. The address and the link are not here:
// events stay in the database and in Redis.
type LetterEvent struct {
	LetterID uuid.UUID `json:"letterId"`
}

// AddVideoStatus stores VideoStatusChanged with a new ChangeID.
func AddVideoStatus(ctx context.Context, tx pgx.Tx, event VideoStatusEvent) error {
	event.ChangeID = uuid.New()
	return Add(ctx, tx, VideoStatusChanged, event)
}

// Add stores an event in the transaction, together with the number of the request.
func Add(ctx context.Context, tx pgx.Tx, topic Topic, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode event %s: %w", topic, err)
	}
	body = withRequest(body, logs.Request(ctx))
	if _, err := tx.Exec(ctx, "INSERT INTO outbox_events (topic, payload) VALUES ($1, $2)", string(topic), body); err != nil {
		return fmt.Errorf("store event %s: %w", topic, err)
	}
	return nil
}
