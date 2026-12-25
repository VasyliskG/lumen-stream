package video

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/video/videodb"
)

// Group is the consumer group that converts videos.
const Group = "transcoding"

// uploadRef leaves the version of the texts out: they may change while the file
// waits, and its event stays the same.
type uploadRef struct {
	VideoID uuid.UUID `json:"videoId"`
}

// Source describes the videos that wait for processing, so that the outbox can
// repeat their lost events. An event may be done before its video, when other
// authors go first or the author has another conversion. Such an event is repeated
// too, which is harmless: it only makes a worker look into the queue.
func Source() outbox.Source {
	return outbox.NewSource(Group, func(ctx context.Context, tx pgx.Tx) ([]uploadRef, error) {
		ids, err := videodb.New(tx).ListUnprocessed(ctx)
		if err != nil {
			return nil, fmt.Errorf("list unprocessed videos: %w", err)
		}
		refs := make([]uploadRef, 0, len(ids))
		for _, id := range ids {
			refs = append(refs, uploadRef{id})
		}
		return refs, nil
	}, outbox.VideoUploaded)
}
