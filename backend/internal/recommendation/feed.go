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
	// SourceLink is the short video that the viewer has opened by its address.
	SourceLink Source = "link"
)

// savedSources gives every source its byte in a saved feed.
var savedSources = []Source{SourceItemBased, SourceContent, SourcePopular, SourceNew, SourceLink}

// FeedItem is a video of the feed.
type FeedItem struct {
	Card   catalog.Card
	Source Source
	// SimilarTo is the title of the video that has brought this one here. It is there
	// only while that video is in the history of the viewer.
	SimilarTo    *string
	IsSubscribed bool
}

// feedPlace is a video in the saved order of a feed.
type feedPlace struct {
	id     uuid.UUID
	source Source
	// because is the video with a vote that is the most similar, or uuid.Nil.
	because uuid.UUID
}

// Feed returns a page of the feed of ordinary videos and the position of the next
// one. A guest has no viewer. The first page makes the whole order and saves it, so a
// like in the meantime neither repeats nor loses videos on the next pages. When the
// saved order is gone, the error is page.ErrCursor.
func (s *Service) Feed(
	ctx context.Context, viewer *uuid.UUID, after *page.Position, limit int32,
) ([]FeedItem, *page.Position, error) {
	o, err := s.open(ctx, orderKey("feed", viewer), after, func() ([]feedPlace, error) {
		return s.newOrder(ctx, viewer, false, uuid.Nil, uuid.Nil)
	})
	if err != nil {
		return nil, nil, err
	}
	rows, err := s.q.ListPlaced(ctx, recommendationdb.ListPlacedParams{
		Ids: o.rest(), ViewerID: viewer, MaxRows: limit + 1,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("list videos of a feed: %w", err)
	}
	rows, next := page.Cut(rows, limit, func(r recommendationdb.ListPlacedRow) page.Position { return o.position(r.Place) })
	if next, err = s.keep(ctx, o, next); err != nil {
		return nil, nil, err
	}
	places := make([]int32, 0, len(rows))
	for _, r := range rows {
		places = append(places, r.Place)
	}
	similarTo, err := s.reasons(ctx, viewer, o, places)
	if err != nil {
		return nil, nil, err
	}
	found := make([]FeedItem, 0, len(rows))
	for _, r := range rows {
		card, err := s.card(ctx, recommendationdb.ListSimilarRow{
			ID: r.ID, Title: r.Title, ThumbnailKey: r.ThumbnailKey, DurationMs: r.DurationMs, IsShort: r.IsShort,
			ViewCount: r.ViewCount, PublishedAt: r.PublishedAt,
			ChannelID: r.ChannelID, ChannelHandle: r.ChannelHandle, ChannelTitle: r.ChannelTitle,
		})
		if err != nil {
			return nil, nil, err
		}
		found = append(found, FeedItem{
			Card: card, Source: o.at(r.Place).source, SimilarTo: similarTo[o.at(r.Place).because], IsSubscribed: r.IsSubscribed,
		})
	}
	return found, next, nil
}

// reasons returns the titles of the videos that have brought the given places into the
// feed. The history is read now, because the viewer may have removed a video from it
// after the feed was made.
func (s *Service) reasons(
	ctx context.Context, viewer *uuid.UUID, o openOrder, places []int32,
) (map[uuid.UUID]*string, error) {
	var ids []uuid.UUID
	for _, place := range places {
		if id := o.at(place).because; id != uuid.Nil {
			ids = append(ids, id)
		}
	}
	if viewer == nil || len(ids) == 0 {
		return nil, nil
	}
	rows, err := s.q.ListWatchedTitles(ctx, recommendationdb.ListWatchedTitlesParams{UserID: *viewer, Ids: ids})
	if err != nil {
		return nil, fmt.Errorf("list reasons of a feed: %w", err)
	}
	titles := make(map[uuid.UUID]*string, len(rows))
	for _, r := range rows {
		titles[r.ID] = &r.Title
	}
	return titles, nil
}

// openOrder is the order of a feed that a viewer goes through.
type openOrder struct {
	places []feedPlace
	id     uuid.UUID
	start  int64  // the number of places on the previous pages
	key    string // in Redis
	isNew  bool   // not saved yet
}

// rest returns the videos after the previous pages.
func (o openOrder) rest() []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(o.places))
	for _, p := range o.places[o.start:] {
		ids = append(ids, p.id)
	}
	return ids
}

// position and at take a place among the rest, counted from 1.
func (o openOrder) position(place int32) page.Position {
	return page.Position{Score: o.start + int64(place), Time: time.Unix(0, 0), ID: o.id}
}

func (o openOrder) at(place int32) feedPlace {
	return o.places[o.start+int64(place)-1]
}

// open makes a new order for the first page and reads the saved one for the others.
func (s *Service) open(
	ctx context.Context, owner string, after *page.Position, makeOrder func() ([]feedPlace, error),
) (openOrder, error) {
	if after == nil {
		places, err := makeOrder()
		if err != nil {
			return openOrder{}, err
		}
		id := orderID(places)
		return openOrder{places: places, id: id, key: owner + id.String(), isNew: true}, nil
	}
	o := openOrder{id: after.ID, start: after.Score, key: owner + after.ID.String()}
	var err error
	if o.places, err = s.savedOrder(ctx, o.key); err != nil {
		return openOrder{}, err
	}
	if o.start < 0 || o.start > int64(len(o.places)) {
		return openOrder{}, page.ErrCursor
	}
	return o, nil
}

// keep saves a new order if there is a next page.
func (s *Service) keep(ctx context.Context, o openOrder, next *page.Position) (*page.Position, error) {
	if !o.isNew || next == nil {
		return next, nil
	}
	if err := s.saveOrder(ctx, o.key, o.places); err != nil {
		if ctx.Err() != nil {
			return nil, err
		}
		// The first page is worth more than the next ones, which need the order.
		slog.WarnContext(ctx, "the feed has only one page", "error", err)
		return nil, nil
	}
	return next, nil
}

// newOrder chooses the videos of a feed: either the short ones or the others. The
// viewer may have opened one video of a channel already, and then it is not repeated.
func (s *Service) newOrder(
	ctx context.Context, viewer *uuid.UUID, isShort bool, opened, openedChannel uuid.UUID,
) ([]feedPlace, error) {
	c, err := s.feedCatalog(ctx)
	if err != nil {
		return nil, err
	}
	p := newProfile(c, isShort)
	if viewer != nil {
		if err := s.addViewer(ctx, &p, c, *viewer); err != nil {
			return nil, err
		}
	}
	if item, known := c.items[opened]; known {
		p.hide(item)
	}
	return p.order(c, openedChannel), nil
}

// profile is what the feed knows about a viewer. A new one is a guest.
type profile struct {
	// isShort chooses the feed of short videos.
	isShort bool
	// seen has the videos that the feed does not show, in ascending order: of the
	// other feed, own ones, hidden by the viewer, with a vote and, among the short
	// ones, skipped.
	seen []int32
	// liked has the videos with a vote, the latest first.
	liked []int32
	// repeated are the liked short videos that were watched to the end again. They
	// count twice.
	repeated []int32
	// neighbours of the liked, skipped and disliked videos. The index is an item.
	neighbours [][]Neighbour
	favourites map[int16]bool
	// factors are the ones of the catalog, lowered for the videos similar to skipped
	// and disliked.
	factors   []float64
	isLowered bool
}

func newProfile(c *feedCatalog, isShort bool) profile {
	p := profile{isShort: isShort, factors: c.factors}
	for i, v := range c.videos {
		if v.IsShort != isShort {
			p.seen = append(p.seen, int32(i)) //nolint:gosec // see newFeedCatalog
		}
	}
	return p
}

// hide adds videos to the seen ones.
func (p *profile) hide(items ...int32) {
	p.seen = append(p.seen, items...)
	slices.Sort(p.seen)
	p.seen = slices.Compact(p.seen)
}

// addViewer reads the votes, the skips, the hidden videos and the favourite categories.
// The votes for videos of both kinds tell about the interests, whichever feed is open.
func (s *Service) addViewer(ctx context.Context, p *profile, c *feedCatalog, viewer uuid.UUID) error {
	votes, err := s.q.ListVotes(ctx, &viewer)
	if err != nil {
		return fmt.Errorf("list votes of the viewer: %w", err)
	}
	categories, err := s.q.ListFavouriteCategories(ctx, viewer)
	if err != nil {
		return fmt.Errorf("list favourite categories: %w", err)
	}
	p.favourites = make(map[int16]bool, len(categories))
	for _, id := range categories {
		p.favourites[id] = true
	}
	dislikes, err := s.q.ListHiddenVideoIDs(ctx, viewer)
	if err != nil {
		return fmt.Errorf("list hidden videos: %w", err)
	}
	channels, err := s.q.ListHiddenChannelIDs(ctx, viewer)
	if err != nil {
		return fmt.Errorf("list hidden channels: %w", err)
	}
	var hidden, disliked []int32
	for i, v := range c.videos {
		if v.OwnerID == viewer || slices.Contains(channels, v.ChannelID) {
			hidden = append(hidden, int32(i)) //nolint:gosec // see newFeedCatalog
		}
	}
	isDisliked := make(map[int32]bool, len(dislikes))
	for _, id := range dislikes {
		if item, known := c.items[id]; known {
			isDisliked[item] = true
			disliked = append(disliked, item)
		}
	}
	hidden = append(hidden, disliked...)
	disliked = disliked[:min(len(disliked), latestDislikes)]
	slices.SortFunc(votes, func(a, b recommendationdb.ListVotesRow) int {
		return cmp.Or(cmp.Compare(b.At, a.At), slices.Compare(a.VideoID[:], b.VideoID[:]))
	})
	voted := make(map[int32]bool, len(votes))
	for _, vote := range votes {
		item, known := c.items[vote.VideoID]
		if !known {
			continue // published after the catalog was read
		}
		if isDisliked[item] {
			continue // said later and directly, so it is worth more than a view
		}
		voted[item] = true
		hidden = append(hidden, item)
		if len(p.liked) < profileVotes {
			p.liked = append(p.liked, item)
			if vote.IsRepeated {
				p.repeated = append(p.repeated, item)
			}
		}
	}
	var skipped []int32
	if p.isShort {
		ids, err := s.q.ListSkipped(ctx, viewer)
		if err != nil {
			return fmt.Errorf("list skipped videos: %w", err)
		}
		for _, id := range ids {
			// Whoever likes a video and then goes past it is still interested.
			if item, known := c.items[id]; known && !voted[item] && !isDisliked[item] {
				hidden = append(hidden, item)
				skipped = append(skipped, item)
			}
		}
		skipped = skipped[:min(len(skipped), latestSkips)]
	}
	p.hide(hidden...)
	if err := s.addNeighbours(ctx, p, c, slices.Concat(p.liked, skipped, disliked)); err != nil {
		return err
	}
	p.lowerSimilar(skipped, disliked)
	return nil
}

// addNeighbours finds the similar videos that this feed can show.
func (s *Service) addNeighbours(ctx context.Context, p *profile, c *feedCatalog, items []int32) error {
	ids := make([]uuid.UUID, 0, len(items))
	for _, item := range items {
		ids = append(ids, c.videos[item].ID)
	}
	rows, err := s.q.ListNeighbours(ctx, ids)
	if err != nil {
		return fmt.Errorf("list neighbours: %w", err)
	}
	p.neighbours = make([][]Neighbour, len(c.videos))
	for _, r := range rows {
		if other, known := c.items[r.SimilarID]; known && c.videos[other].IsShort == p.isShort {
			item := c.items[r.VideoID]
			p.neighbours[item] = append(p.neighbours[item], Neighbour{Item: other, Score: r.Score})
		}
	}
	shared := newCounter(len(c.videos))
	for _, item := range items {
		if len(p.neighbours[item]) == 0 {
			p.neighbours[item] = c.alike(item, p.isShort, shared)
		}
	}
	return nil
}

// lowerSimilar lowers the videos similar to the skipped and the disliked ones.
func (p *profile) lowerSimilar(skipped, disliked []int32) {
	if len(skipped)+len(disliked) == 0 {
		return
	}
	similarity := make([]float64, len(p.factors))
	add := func(items []int32, weight float64) {
		for _, item := range items {
			for _, n := range p.neighbours[item] {
				similarity[n.Item] += weight * float64(n.Score)
			}
		}
	}
	add(skipped, 1)
	add(disliked, dislikeWeight)
	p.isLowered, p.factors = true, slices.Clone(p.factors)
	for item, total := range similarity {
		p.factors[item] *= interestFactor(total)
	}
}

// votes has every liked video as many times as it counts.
func (p profile) votes() []int32 {
	return slices.Concat(p.liked, p.repeated)
}

// order fills the places of the feed. The video before it, if there is one, is of the
// given channel.
func (p profile) order(c *feedCatalog, before uuid.UUID) []feedPlace {
	// The sum of similarities is the code that receval measures on MovieLens.
	// The popular videos are counted in SQL, because the feed also needs the
	// numbers of votes for the factors of channels.
	method := NewItemBased(p.neighbours, nil)
	rank := func(liked []int32) []int32 {
		return p.lower(method.rank(Query{Seen: p.seen, Liked: liked}, rankedItems))
	}
	var lists [origins][]int32
	if len(p.liked) > 0 {
		lists[fromPersonal] = rank(p.votes())
		var latest [][]int32
		for _, item := range p.liked[:min(len(p.liked), latestVotes)] {
			latest = append(latest, rank([]int32{item}))
		}
		lists[fromLatest] = interleave(latest)
	}
	lists[fromPopular] = p.popular(c)
	fresh, topics := p.fresh(c)
	lists[fromFresh] = fresh

	origin := p.origins(c)
	places := compose(lists, c.channelOf, before, feedSize)
	order := make([]feedPlace, 0, len(places))
	for _, place := range places {
		source, because := SourcePopular, uuid.Nil
		switch place.from {
		case fromLatest, fromPersonal:
			source, because = origin(place.item)
		case fromFresh:
			source = SourceNew
			if topics[place.item] > 0 {
				source = SourceContent
			}
		}
		order = append(order, feedPlace{id: c.videos[place.item].ID, source: source, because: because})
	}
	return order
}

// lower applies the factors to the scores.
func (p profile) lower(found []candidate) []int32 {
	for i := range found {
		found[i].score *= float32(p.factors[found[i].item])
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
	if p.isLowered {
		slices.SortFunc(favourite, c.morePopular(p.factors))
		slices.SortFunc(others, c.morePopular(p.factors))
	}
	return append(favourite, others...)
}

// fresh orders the new videos by the topics of the viewer. The topics of a video
// weigh as much as the share of votes that have them, and a favourite category
// as much as all votes.
func (p profile) fresh(c *feedCatalog) (list []int32, topics map[int32]float64) {
	weights := make([]float64, len(c.itemsWith))
	votes := p.votes()
	for _, item := range votes {
		for _, feature := range c.features[item] {
			weights[feature] += 1 / float64(len(votes))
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
		topics[item] = total * p.factors[item]
	}
	slices.SortFunc(list, func(a, b int32) int {
		return cmp.Or(cmp.Compare(topics[b], topics[a]),
			c.videos[b].PublishedAt.Compare(c.videos[a].PublishedAt), cmp.Compare(a, b))
	})
	return list, topics
}

// origins tells why a video is similar to the liked ones: whether common viewers or
// common topics gave more, and which liked video gave the most.
func (p profile) origins(c *feedCatalog) func(item int32) (Source, uuid.UUID) {
	total, content := make([]float64, len(c.videos)), make([]float64, len(c.videos))
	best, because := make([]float32, len(c.videos)), make([]uuid.UUID, len(c.videos))
	for _, item := range p.votes() {
		for _, n := range p.neighbours[item] {
			total[n.Item] += float64(n.Score)
			content[n.Item] += c.contentScore(item, n.Item)
			// Of equal ones the latest stays.
			if n.Score > best[n.Item] {
				best[n.Item], because[n.Item] = n.Score, c.videos[item].ID
			}
		}
	}
	return func(item int32) (Source, uuid.UUID) {
		if content[item]*2 > total[item] {
			return SourceContent, because[item]
		}
		return SourceItemBased, because[item]
	}
}

// orderID is made from the content, so guests with the same feed share one copy.
func orderID(order []feedPlace) uuid.UUID {
	sum := sha256.Sum256(encodeOrder(order))
	return uuid.UUID(sum[:16])
}

// orderKey is the beginning of a key. It has the kind of the feed and the viewer, so a
// cursor opens neither another feed nor the feed of another person.
func orderKey(kind string, viewer *uuid.UUID) string {
	owner := "guest"
	if viewer != nil {
		owner = viewer.String()
	}
	return kind + ":" + owner + ":"
}

// idBytes is the length of an identifier. A place has two of them and the source.
const (
	idBytes    = len(uuid.UUID{})
	placeBytes = 2*idBytes + 1
)

func encodeOrder(order []feedPlace) []byte {
	saved := make([]byte, 0, len(order)*placeBytes)
	for _, p := range order {
		saved = append(saved, p.id[:]...)
		saved = append(saved, p.because[:]...)
		saved = append(saved, byte(slices.Index(savedSources, p.source))) //nolint:gosec // there are five sources
	}
	return saved
}

func (s *Service) saveOrder(ctx context.Context, key string, order []feedPlace) error {
	ctx, cancel := context.WithTimeout(ctx, saveTimeout)
	defer cancel()
	if err := s.rdb.Set(ctx, key, encodeOrder(order), orderTTL).Err(); err != nil {
		return fmt.Errorf("save feed: %w", err)
	}
	return nil
}

func (s *Service) savedOrder(ctx context.Context, key string) ([]feedPlace, error) {
	saved, err := s.rdb.GetEx(ctx, key, orderTTL).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, page.ErrCursor
	}
	if err != nil {
		return nil, fmt.Errorf("read feed: %w", err)
	}
	order := make([]feedPlace, 0, len(saved)/placeBytes)
	for one := range slices.Chunk(saved, placeBytes) {
		last := len(one) - 1
		if len(one) != placeBytes || int(one[last]) >= len(savedSources) {
			return nil, page.ErrCursor // written by another version
		}
		order = append(order, feedPlace{
			id: uuid.UUID(one[:idBytes]), because: uuid.UUID(one[idBytes:last]), source: savedSources[one[last]],
		})
	}
	return order, nil
}
