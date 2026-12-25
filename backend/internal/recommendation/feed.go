package recommendation

import (
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/VasyliskG/lumen-stream/backend/internal/catalog"
	"github.com/VasyliskG/lumen-stream/backend/internal/page"
	"github.com/VasyliskG/lumen-stream/backend/internal/recommendation/recommendationdb"
)

const (
	// orderTTL is how long the next page works after the previous one.
	orderTTL = 2 * time.Hour
	// saveTimeout keeps the first page fast when Redis does not answer.
	saveTimeout = 300 * time.Millisecond
	// profileVotes limits the work for a user with a very long history. All
	// votes still hide their videos.
	profileVotes = 1000
	// latestVotes have own places in the feed.
	latestVotes = 3
	// rankedItems is more than the feed needs, because the factors of channels
	// change the order later.
	rankedItems = 2 * feedSize
)

// Source tells why a video is in the feed.
type Source string

// Sources of the feed.
const (
	SourceItemBased Source = "item_based"
	SourceContent   Source = "content"
	SourcePopular   Source = "popular"
	SourceNew       Source = "new"
)

// savedSources gives every source its byte in a saved feed.
var savedSources = []Source{SourceItemBased, SourceContent, SourcePopular, SourceNew}

// FeedItem is a video of the feed.
type FeedItem struct {
	Card   catalog.Card
	Source Source
}

// feedPlace is a video in the saved order of a feed.
type feedPlace struct {
	id     uuid.UUID
	source Source
}

// Feed returns a page of the feed and the position of the next one. A guest has
// no viewer. The first page makes the whole order and saves it, so a like in the
// meantime neither repeats nor loses videos on the next pages. When the saved
// order is gone, the error is page.ErrCursor.
func (s *Service) Feed(
	ctx context.Context, viewer *uuid.UUID, after *page.Position, limit int32,
) ([]FeedItem, *page.Position, error) {
	var (
		order []feedPlace
		id    uuid.UUID
		start int64
		err   error
	)
	if after == nil {
		if order, err = s.newOrder(ctx, viewer); err != nil {
			return nil, nil, err
		}
		id = orderID(order)
	} else {
		id, start = after.ID, after.Score
		if order, err = s.savedOrder(ctx, viewer, id); err != nil {
			return nil, nil, err
		}
		if start < 0 || start > int64(len(order)) {
			return nil, nil, page.ErrCursor
		}
	}

	ids := make([]uuid.UUID, 0, len(order))
	for _, p := range order[start:] {
		ids = append(ids, p.id)
	}
	rows, err := s.q.ListPlaced(ctx, recommendationdb.ListPlacedParams{Ids: ids, MaxRows: limit + 1})
	if err != nil {
		return nil, nil, fmt.Errorf("list videos of a feed: %w", err)
	}
	rows, next := page.Cut(rows, limit, func(r recommendationdb.ListPlacedRow) page.Position {
		return page.Position{Score: start + int64(r.Place), Time: time.Unix(0, 0), ID: id}
	})
	if after == nil && next != nil {
		if err := s.saveOrder(ctx, viewer, id, order); err != nil {
			if ctx.Err() != nil {
				return nil, nil, err
			}
			// The home page is worth more than its next pages, which need the order.
			slog.WarnContext(ctx, "the feed has only one page", "error", err)
			next = nil
		}
	}
	found := make([]FeedItem, 0, len(rows))
	for _, r := range rows {
		card, err := s.card(ctx, recommendationdb.ListSimilarRow{
			ID: r.ID, Title: r.Title, ThumbnailKey: r.ThumbnailKey, DurationMs: r.DurationMs,
			ViewCount: r.ViewCount, PublishedAt: r.PublishedAt,
			ChannelID: r.ChannelID, ChannelHandle: r.ChannelHandle, ChannelTitle: r.ChannelTitle,
		})
		if err != nil {
			return nil, nil, err
		}
		found = append(found, FeedItem{Card: card, Source: order[start+int64(r.Place)-1].source})
	}
	return found, next, nil
}

// newOrder chooses the videos of a feed.
func (s *Service) newOrder(ctx context.Context, viewer *uuid.UUID) ([]feedPlace, error) {
	c, err := s.feedCatalog(ctx)
	if err != nil {
		return nil, err
	}
	var p profile
	if viewer != nil {
		if p, err = s.profile(ctx, c, *viewer); err != nil {
			return nil, err
		}
	}
	return p.order(c), nil
}

// profile is what the feed knows about a viewer. The zero value is a guest.
type profile struct {
	// seen has own videos and videos with a vote, in ascending order.
	seen []int32
	// liked has the videos with a vote, the latest first.
	liked []int32
	// neighbours of the liked videos. The index is an item.
	neighbours [][]Neighbour
	favourites map[int16]bool
}

func (s *Service) profile(ctx context.Context, c *feedCatalog, viewer uuid.UUID) (profile, error) {
	votes, err := s.q.ListVotes(ctx, &viewer)
	if err != nil {
		return profile{}, fmt.Errorf("list votes of the viewer: %w", err)
	}
	categories, err := s.q.ListFavouriteCategories(ctx, viewer)
	if err != nil {
		return profile{}, fmt.Errorf("list favourite categories: %w", err)
	}
	p := profile{favourites: make(map[int16]bool, len(categories)), neighbours: make([][]Neighbour, len(c.videos))}
	for _, id := range categories {
		p.favourites[id] = true
	}
	for i, v := range c.videos {
		if v.OwnerID == viewer {
			p.seen = append(p.seen, int32(i)) //nolint:gosec // see newFeedCatalog
		}
	}
	slices.SortFunc(votes, func(a, b recommendationdb.ListVotesRow) int {
		return cmp.Or(cmp.Compare(b.At, a.At), slices.Compare(a.VideoID[:], b.VideoID[:]))
	})
	var ids []uuid.UUID
	for _, vote := range votes {
		item, known := c.items[vote.VideoID]
		if !known {
			continue // published after the catalog was read
		}
		p.seen = append(p.seen, item)
		if len(p.liked) < profileVotes {
			p.liked = append(p.liked, item)
			ids = append(ids, vote.VideoID)
		}
	}
	slices.Sort(p.seen)
	p.seen = slices.Compact(p.seen)

	rows, err := s.q.ListNeighbours(ctx, ids)
	if err != nil {
		return profile{}, fmt.Errorf("list neighbours: %w", err)
	}
	for _, r := range rows {
		if other, known := c.items[r.SimilarID]; known {
			item := c.items[r.VideoID]
			p.neighbours[item] = append(p.neighbours[item], Neighbour{Item: other, Score: r.Score})
		}
	}
	shared := newCounter(len(c.videos))
	for _, item := range p.liked {
		if len(p.neighbours[item]) == 0 {
			p.neighbours[item] = c.alike(item, shared)
		}
	}
	return p, nil
}

func (p profile) order(c *feedCatalog) []feedPlace {
	// The sum of similarities is the code that receval measures on MovieLens.
	// The popular videos are counted in SQL, because the feed also needs the
	// numbers of votes for the factors of channels.
	method := NewItemBased(p.neighbours, nil)
	rank := func(liked []int32) []int32 {
		return c.lower(method.rank(Query{Seen: p.seen, Liked: liked}, rankedItems))
	}
	var lists [origins][]int32
	if len(p.liked) > 0 {
		lists[fromPersonal] = rank(p.liked)
		var latest [][]int32
		for _, item := range p.liked[:min(len(p.liked), latestVotes)] {
			latest = append(latest, rank([]int32{item}))
		}
		lists[fromLatest] = interleave(latest)
	}
	lists[fromPopular] = p.popular(c)
	fresh, topics := p.fresh(c)
	lists[fromFresh] = fresh

	byContent := p.byContent(c)
	places := compose(lists, c.channelOf, feedSize)
	order := make([]feedPlace, 0, len(places))
	for _, place := range places {
		source := SourcePopular
		switch place.from {
		case fromLatest, fromPersonal:
			source = SourceItemBased
			if byContent(place.item) {
				source = SourceContent
			}
		case fromFresh:
			source = SourceNew
			if topics[place.item] > 0 {
				source = SourceContent
			}
		}
		order = append(order, feedPlace{id: c.videos[place.item].ID, source: source})
	}
	return order
}

// lower applies the factors of channels to the scores.
func (c *feedCatalog) lower(found []candidate) []int32 {
	for i := range found {
		found[i].score *= float32(c.factors[found[i].item])
	}
	slices.SortFunc(found, compareCandidates)
	list := make([]int32, 0, len(found))
	for _, one := range found {
		list = append(list, one.item)
	}
	return list
}

// popular puts the favourite categories first.
func (p profile) popular(c *feedCatalog) []int32 {
	var favourite, others []int32
	for _, item := range c.popular {
		if _, seen := slices.BinarySearch(p.seen, item); seen {
			continue
		}
		if p.favourites[c.videos[item].CategoryID] {
			favourite = append(favourite, item)
		} else {
			others = append(others, item)
		}
	}
	return append(favourite, others...)
}

// fresh orders the new videos by the topics of the viewer. The topics of a video
// weigh as much as the share of votes that have them, and a favourite category
// as much as all votes.
func (p profile) fresh(c *feedCatalog) (list []int32, topics map[int32]float64) {
	weights := make([]float64, len(c.itemsWith))
	for _, item := range p.liked {
		for _, feature := range c.features[item] {
			weights[feature] += 1 / float64(len(p.liked))
		}
	}
	topics = map[int32]float64{}
	for _, item := range c.fresh {
		if _, seen := slices.BinarySearch(p.seen, item); seen {
			continue
		}
		list = append(list, item)
		var total float64
		for _, feature := range c.features[item] {
			total += weights[feature]
		}
		if p.favourites[c.videos[item].CategoryID] {
			total++
		}
		topics[item] = total * c.factors[item]
	}
	slices.SortFunc(list, func(a, b int32) int {
		return cmp.Or(cmp.Compare(topics[b], topics[a]),
			c.videos[b].PublishedAt.Compare(c.videos[a].PublishedAt), cmp.Compare(a, b))
	})
	return list, topics
}

// byContent tells whether common topics gave a video more than common viewers.
func (p profile) byContent(c *feedCatalog) func(item int32) bool {
	total, content := make([]float64, len(c.videos)), make([]float64, len(c.videos))
	for _, item := range p.liked {
		for _, n := range p.neighbours[item] {
			total[n.Item] += float64(n.Score)
			content[n.Item] += c.contentScore(item, n.Item)
		}
	}
	return func(item int32) bool { return content[item]*2 > total[item] }
}

// orderID is made from the content, so guests with the same feed share one copy.
func orderID(order []feedPlace) uuid.UUID {
	sum := sha256.Sum256(encodeOrder(order))
	return uuid.UUID(sum[:16])
}

// orderKey has the viewer, so a cursor does not open the feed of another person.
func orderKey(viewer *uuid.UUID, id uuid.UUID) string {
	owner := "guest"
	if viewer != nil {
		owner = viewer.String()
	}
	return "feed:" + owner + ":" + id.String()
}

const placeBytes = len(uuid.UUID{}) + 1

func encodeOrder(order []feedPlace) []byte {
	saved := make([]byte, 0, len(order)*placeBytes)
	for _, p := range order {
		saved = append(saved, p.id[:]...)
		saved = append(saved, byte(slices.Index(savedSources, p.source))) //nolint:gosec // there are four sources
	}
	return saved
}

func (s *Service) saveOrder(ctx context.Context, viewer *uuid.UUID, id uuid.UUID, order []feedPlace) error {
	ctx, cancel := context.WithTimeout(ctx, saveTimeout)
	defer cancel()
	if err := s.rdb.Set(ctx, orderKey(viewer, id), encodeOrder(order), orderTTL).Err(); err != nil {
		return fmt.Errorf("save feed: %w", err)
	}
	return nil
}

func (s *Service) savedOrder(ctx context.Context, viewer *uuid.UUID, id uuid.UUID) ([]feedPlace, error) {
	saved, err := s.rdb.GetEx(ctx, orderKey(viewer, id), orderTTL).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, page.ErrCursor
	}
	if err != nil {
		return nil, fmt.Errorf("read feed: %w", err)
	}
	order := make([]feedPlace, 0, len(saved)/placeBytes)
	for one := range slices.Chunk(saved, placeBytes) {
		last := len(one) - 1
		if last != len(uuid.UUID{}) || int(one[last]) >= len(savedSources) {
			return nil, page.ErrCursor // written by another version
		}
		order = append(order, feedPlace{id: uuid.UUID(one[:last]), source: savedSources[one[last]]})
	}
	return order, nil
}
