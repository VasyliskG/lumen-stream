// Package post keeps the community posts of channels: a text with images and a link to a
// video, or a poll. A new or edited post waits for the content check. Until then others
// see its approved version, or nothing if there is none.
package post

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// Limits of a post.
const (
	MaxLength    = 2000
	MaxImages    = 4
	minOptions   = 2
	maxOptions   = 5
	maxOption    = 100
	maxImageSize = 10 << 20
)

const (
	// The links do not live long: an image must not stay open after its post is hidden.
	imageTTL     = 30 * time.Minute
	thumbnailTTL = time.Hour
	uploadTTL    = time.Hour
	// unusedImageAge is how long an image may wait for its post.
	unusedImageAge = 24 * time.Hour
)

// Status is the state of the newest version of a post.
type Status string

// A version goes through the statuses from top to bottom; failed, review and rejected are
// the side branches.
const (
	// StatusProcessing means that the images are being converted.
	StatusProcessing Status = "processing"
	// StatusFailed means that one of the files is not a usable image.
	StatusFailed     Status = "failed"
	StatusModeration Status = "moderation"
	StatusReview     Status = "review"
	StatusPublished  Status = "published"
	StatusRejected   Status = "rejected"
)

// Errors that callers are expected to handle.
var (
	ErrNotFound      = errors.New("post not found")
	ErrNoChannel     = errors.New("create a channel first")
	ErrNotUploaded   = errors.New("an image is not uploaded yet")
	ErrPollPublished = errors.New("the options of a published poll cannot change")
	ErrHidden        = errors.New("nobody sees this post, so it cannot be pinned")
	ErrVoted         = errors.New("you have already voted for another option")
)

// Channel is the author of a post.
type Channel struct {
	ID     uuid.UUID
	Handle string
	Title  string
}

// Image is a picture of a post. Without a link it is still being converted.
type Image struct {
	ID     uuid.UUID
	URL    *string
	Width  *int32
	Height *int32
}

// Video is the card of a linked video.
type Video struct {
	ID           uuid.UUID
	Title        string
	ThumbnailURL *string
	DurationMs   *int32
}

// Option is an answer of a poll. Votes are nil until the viewer may see the results.
type Option struct {
	Text  string
	Votes *int64
}

// Poll is a question with several answers; the question is the text of the post.
type Poll struct {
	Options   []Option
	VoteCount int64
	OwnOption *int16
}

// Check tells the owner what has happened to the newest version.
type Check struct {
	Status Status
	Reason *string
	// IsVisible means that others see the post, maybe its earlier version.
	IsVisible bool
}

// Post is a post as the viewer sees it.
type Post struct {
	ID           uuid.UUID
	Channel      Channel
	Body         string
	Images       []Image
	Video        *Video
	Poll         *Poll
	LikeCount    int64
	IsLiked      bool
	CommentCount int64
	IsPinned     bool
	IsEdited     bool
	PublishedAt  *time.Time
	CreatedAt    time.Time
	Check        *Check // only for the owner
}

// Input is what the author writes.
type Input struct {
	Body     string
	ImageIDs []uuid.UUID
	VideoID  *uuid.UUID
	Options  []string
}

// UploadTarget is where the browser sends an image.
type UploadTarget struct {
	ID        uuid.UUID
	URL       string
	ExpiresAt time.Time
}

// filePrefix is the directory of an image in the storage.
func filePrefix(id uuid.UUID) string { return "posts/" + id.String() + "/" }

// sourceKey is the file as the author has sent it. Nobody gets a link to it.
func sourceKey(id uuid.UUID) string { return filePrefix(id) + "source" }

// ImageKey is the converted image. Without an extension its links are private, unlike the
// links to thumbnails.
func ImageKey(id uuid.UUID) string { return filePrefix(id) + "image" }
