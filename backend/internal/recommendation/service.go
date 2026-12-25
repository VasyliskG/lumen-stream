package recommendation

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/backend/internal/catalog"
	"github.com/VasyliskG/lumen-stream/backend/internal/recommendation/recommendationdb"
	"github.com/VasyliskG/lumen-stream/backend/internal/storage"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

const (
	// similarVideos is the length of the list on the page of a video.
	similarVideos = 12
	// thumbnailTTL is how long the links to pictures work.
	thumbnailTTL = time.Hour
)

// Service reads the recommendations that the worker has prepared.
type Service struct {
	pool  *pgxpool.Pool
	q     *recommendationdb.Queries
	files *storage.Storage
}

// NewService returns a service that reads from pool and links to pictures in files.
func NewService(pool *pgxpool.Pool, files *storage.Storage) *Service {
	return &Service{pool: pool, q: recommendationdb.New(pool), files: files}
}

// Similar returns published videos similar to one that the viewer may see, the
// most similar first. A hidden video gives video.ErrNotFound.
func (s *Service) Similar(ctx context.Context, viewer video.Viewer, id uuid.UUID) ([]catalog.Card, error) {
	if err := video.CheckWatchable(ctx, s.pool, viewer, id); err != nil {
		return nil, err
	}
	rows, err := s.q.ListSimilar(ctx, recommendationdb.ListSimilarParams{VideoID: id, MaxRows: similarVideos})
	if err != nil {
		return nil, fmt.Errorf("list similar videos: %w", err)
	}
	if missing := similarVideos - len(rows); missing > 0 {
		picked := make([]uuid.UUID, 0, len(rows))
		for _, r := range rows {
			picked = append(picked, r.ID)
		}
		alike, err := s.q.ListAlike(ctx, recommendationdb.ListAlikeParams{
			VideoID: id, Picked: picked, MaxRows: int32(missing), //nolint:gosec // at most 12
		})
		if err != nil {
			return nil, fmt.Errorf("list videos with the same tags: %w", err)
		}
		for _, r := range alike {
			rows = append(rows, recommendationdb.ListSimilarRow(r))
		}
	}
	cards := make([]catalog.Card, 0, len(rows))
	for _, r := range rows {
		card := catalog.Card{
			ID: r.ID, Title: r.Title, DurationMs: r.DurationMs, ViewCount: r.ViewCount, PublishedAt: r.PublishedAt,
			Channel: catalog.Channel{ID: r.ChannelID, Handle: r.ChannelHandle, Title: r.ChannelTitle},
		}
		if r.ThumbnailKey != nil {
			url, err := s.files.DownloadURL(ctx, *r.ThumbnailKey, thumbnailTTL)
			if err != nil {
				return nil, err
			}
			card.ThumbnailURL = &url
		}
		cards = append(cards, card)
	}
	return cards, nil
}
