package recommendation

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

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

// Service makes recommendations from the similarities that the worker has counted.
type Service struct {
	pool    *pgxpool.Pool
	q       *recommendationdb.Queries
	files   *storage.Storage
	rdb     *redis.Client
	catalog catalogCache
}

// NewService returns a service that reads from pool, links to pictures in files
// and keeps the open feeds in rdb.
func NewService(pool *pgxpool.Pool, files *storage.Storage, rdb *redis.Client) *Service {
	return &Service{pool: pool, q: recommendationdb.New(pool), files: files, rdb: rdb}
}

// Similar returns published videos similar to one that the viewer may see, the
// most similar first. What the viewer has hidden is left out. A video that the viewer
// may not see gives video.ErrNotFound.
func (s *Service) Similar(ctx context.Context, viewer video.Viewer, id uuid.UUID) ([]catalog.Card, error) {
	if err := video.CheckWatchable(ctx, s.pool, viewer, id); err != nil {
		return nil, err
	}
	rows, err := s.q.ListSimilar(ctx, recommendationdb.ListSimilarParams{
		VideoID: id, ViewerID: viewer.ID, MaxRows: similarVideos,
	})
	if err != nil {
		return nil, fmt.Errorf("list similar videos: %w", err)
	}
	if missing := similarVideos - len(rows); missing > 0 {
		picked := make([]uuid.UUID, 0, len(rows))
		for _, r := range rows {
			picked = append(picked, r.ID)
		}
		alike, err := s.q.ListAlike(ctx, recommendationdb.ListAlikeParams{
			VideoID: id, Picked: picked, ViewerID: viewer.ID, MaxRows: int32(missing), //nolint:gosec // at most 12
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
		card, err := s.card(ctx, r)
		if err != nil {
			return nil, err
		}
		cards = append(cards, card)
	}
	return cards, nil
}

func (s *Service) card(ctx context.Context, r recommendationdb.ListSimilarRow) (catalog.Card, error) {
	card := catalog.Card{
		ID: r.ID, Title: r.Title, DurationMs: r.DurationMs, IsShort: r.IsShort, ViewCount: r.ViewCount, PublishedAt: r.PublishedAt,
		Channel: catalog.Channel{ID: r.ChannelID, Handle: r.ChannelHandle, Title: r.ChannelTitle},
	}
	if r.ThumbnailKey != nil {
		url, err := s.files.DownloadURL(ctx, *r.ThumbnailKey, thumbnailTTL)
		if err != nil {
			return catalog.Card{}, err
		}
		card.ThumbnailURL = &url
	}
	return card, nil
}
