package recommendation

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/recommendation/recommendationdb"
)

const (
	// catalogTTL is how long a new video may wait for a place in the feeds. The
	// votes of the viewer are read at every request.
	catalogTTL = time.Minute
	// A new video is at most freshDays old and has fewer than freshVotes votes.
	freshDays  = 14
	freshVotes = 3
)

// feedCatalog is what the feeds of all viewers have in common. An item is the
// place of a video in the lists. It never changes after it is made.
type feedCatalog struct {
	videos   []recommendationdb.ListFeedVideosRow
	items    map[uuid.UUID]int32
	features [][]int32
	// itemsWith has the videos with every feature.
	itemsWith [][]int32
	// factors lower the channels with many rejected videos.
	factors []float64
	popular []int32
	fresh   []int32
}

// catalogCache keeps the catalog in memory, because counting all votes for every
// request would be slow.
type catalogCache struct {
	mu       sync.Mutex
	value    *feedCatalog
	loadedAt time.Time
}

func (s *Service) feedCatalog(ctx context.Context) (*feedCatalog, error) {
	// Others wait for the first request instead of counting the same.
	s.catalog.mu.Lock()
	defer s.catalog.mu.Unlock()
	if s.catalog.value != nil && time.Since(s.catalog.loadedAt) < catalogTTL {
		return s.catalog.value, nil
	}
	now := time.Now()
	videos, err := s.q.ListFeedVideos(ctx, now.AddDate(0, 0, -recentDays))
	if err != nil {
		return nil, fmt.Errorf("list videos for feeds: %w", err)
	}
	rejections, err := s.q.ListRejections(ctx, now.AddDate(0, 0, -rejectionDays))
	if err != nil {
		return nil, fmt.Errorf("list rejections: %w", err)
	}
	s.catalog.value, s.catalog.loadedAt = newFeedCatalog(videos, rejections, now), now
	return s.catalog.value, nil
}

func newFeedCatalog(
	videos []recommendationdb.ListFeedVideosRow, rejections []recommendationdb.ListRejectionsRow, now time.Time,
) *feedCatalog {
	channels := make(map[uuid.UUID]float64, len(rejections))
	for _, r := range rejections {
		channels[r.ChannelID] = channelFactor(r.Decided, r.Rejected)
	}
	c := &feedCatalog{
		videos: videos, items: make(map[uuid.UUID]int32, len(videos)),
		factors: make([]float64, len(videos)), popular: make([]int32, len(videos)),
	}
	described := make([]recommendationdb.ListPublishedVideosRow, len(videos))
	freshSince := now.AddDate(0, 0, -freshDays)
	for i, v := range videos {
		item := int32(i) //nolint:gosec // the platform has far fewer videos than 2^31
		c.items[v.ID], c.popular[i] = item, item
		described[i] = recommendationdb.ListPublishedVideosRow{ID: v.ID, CategoryID: v.CategoryID, TagIds: v.TagIds}
		c.factors[i] = 1
		// The decision of a moderator about this video is worth more than the
		// history of the channel.
		if factor, lowered := channels[v.ChannelID]; lowered && !v.IsApprovedByModerator {
			c.factors[i] = factor
		}
		if v.Votes < freshVotes && v.PublishedAt.After(freshSince) {
			c.fresh = append(c.fresh, item)
		}
	}
	c.features = features(described)
	c.itemsWith = invert(c.features, 0)
	// A young platform may have no recent votes or no votes at all, so the next
	// number decides, and at last the time.
	slices.SortFunc(c.popular, c.morePopular(c.factors))
	return c
}

// morePopular compares videos by the numbers multiplied by the factors.
func (c *feedCatalog) morePopular(factors []float64) func(a, b int32) int {
	return func(a, b int32) int {
		x, y := c.videos[a], c.videos[b]
		return cmp.Or(
			cmp.Compare(float64(y.RecentVotes)*factors[b], float64(x.RecentVotes)*factors[a]),
			cmp.Compare(float64(y.Votes)*factors[b], float64(x.Votes)*factors[a]),
			cmp.Compare(float64(y.ViewCount)*factors[b], float64(x.ViewCount)*factors[a]),
			y.PublishedAt.Compare(x.PublishedAt), cmp.Compare(a, b))
	}
}

func (c *feedCatalog) channelOf(item int32) uuid.UUID {
	return c.videos[item].ChannelID
}

// contentScore is the part of the similarity that common tags and the category give.
func (c *feedCatalog) contentScore(a, b int32) float64 {
	var shared int32
	for _, feature := range c.features[a] {
		if slices.Contains(c.features[b], feature) {
			shared++
		}
	}
	return videoParameters.ContentWeight * commonFeatures(shared, len(c.features[a]), len(c.features[b]))
}

// alike finds neighbours by content, short ones or others. It is for a video that the
// worker has not counted yet, otherwise a like of a new video would change nothing for
// an hour, and for one whose counted neighbours all belong to the other feed.
func (c *feedCatalog) alike(item int32, isShort bool, shared *counter) []Neighbour {
	for _, feature := range c.features[item] {
		shared.add(c.itemsWith[feature])
	}
	best := newTop(videoParameters.Neighbours)
	for _, other := range shared.touched {
		if other != item && c.videos[other].IsShort == isShort {
			score := videoParameters.ContentWeight *
				commonFeatures(shared.of[other], len(c.features[item]), len(c.features[other]))
			best.add(candidate{item: other, score: float32(score)})
		}
	}
	shared.reset()
	var found []Neighbour
	for _, one := range best.sorted() {
		found = append(found, Neighbour{Item: one.item, Score: one.score})
	}
	return found
}
