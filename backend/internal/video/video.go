// Package video manages the videos of authors from the first draft to the
// published version.
package video

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// Status is the stage of a video on the way to the public catalog.
type Status string

// A video goes through the statuses from top to bottom; failed, review and
// rejected are the side branches.
const (
	StatusAwaitingUpload Status = "awaiting_upload"
	StatusUploaded       Status = "uploaded"
	StatusProcessing     Status = "processing"
	StatusFailed         Status = "failed"
	StatusModeration     Status = "moderation"
	StatusReview         Status = "review"
	StatusPublished      Status = "published"
	StatusRejected       Status = "rejected"
)

// Valid reports whether the status exists.
func (s Status) Valid() bool {
	switch s {
	case StatusAwaitingUpload, StatusUploaded, StatusProcessing, StatusFailed,
		StatusModeration, StatusReview, StatusPublished, StatusRejected:
		return true
	}
	return false
}

// processed reports whether the files are ready and only the texts can still
// need a check.
func (s Status) processed() bool {
	switch s {
	case StatusModeration, StatusReview, StatusPublished, StatusRejected:
		return true
	}
	return false
}

// MaxSourceSize is the largest file that can be uploaded.
const MaxSourceSize = 500 << 20

const uploadTTL = time.Hour

var sourceTypes = map[string]bool{
	"video/mp4":        true,
	"video/quicktime":  true,
	"video/webm":       true,
	"video/x-matroska": true,
}

// Errors that callers are expected to handle.
var (
	ErrNotFound       = errors.New("video not found")
	ErrNoChannel      = errors.New("create a channel first")
	ErrUploadClosed   = errors.New("the file of this video is already accepted")
	ErrUploadNotReady = errors.New("the file is not uploaded yet")
	ErrUploadFailed   = errors.New("processing failed, start a new upload")
)

// Video is a video as its author sees it.
type Video struct {
	ID           uuid.UUID
	Title        string
	Description  string
	CategoryID   int16
	Tags         []string
	Status       Status
	Reason       *string // why processing failed or the video was rejected
	ThumbnailURL *string
	DurationMs   *int32
	IsShort      bool
	ViewCount    int64
	LikeCount    int64
	CreatedAt    time.Time
	PublishedAt  *time.Time
}

// Input is what the author writes about the video.
type Input struct {
	Title       string
	Description string
	CategoryID  int16
	Tags        []string
}

// UploadTarget is a signed URL for one PUT request.
type UploadTarget struct {
	URL       string
	ExpiresAt time.Time
}
