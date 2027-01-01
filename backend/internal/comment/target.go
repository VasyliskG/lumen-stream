package comment

import (
	"context"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/comment/commentdb"
	"github.com/VasyliskG/lumen-stream/backend/internal/post"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

// Target is what the comments are about. One identifier is set.
type Target struct {
	VideoID *uuid.UUID
	PostID  *uuid.UUID
}

// ID is unique among videos and posts together.
func (t Target) ID() uuid.UUID {
	if t.PostID != nil {
		return *t.PostID
	}
	return *t.VideoID
}

// check returns an error of the video or the post module unless the viewer may see the
// target, and its comments with it.
func (t Target) check(ctx context.Context, db commentdb.DBTX, viewer video.Viewer) error {
	if t.PostID != nil {
		return post.CheckVisible(ctx, db, viewer, *t.PostID)
	}
	return video.CheckWatchable(ctx, db, viewer, *t.VideoID)
}

func (t Target) notFound() error {
	if t.PostID != nil {
		return post.ErrNotFound
	}
	return video.ErrNotFound
}
