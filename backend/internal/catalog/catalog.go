// Package catalog serves public video metadata.
package catalog

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/backend/internal/catalog/catalogdb"
	"github.com/VasyliskG/lumen-stream/backend/internal/page"
	"github.com/VasyliskG/lumen-stream/backend/internal/storage"
)

// thumbnailTTL is how long the links to pictures work.
const thumbnailTTL = time.Hour

// Category groups videos by topic.
type Category struct {
	ID   int16
	Slug string
	Name string
	// NameEn is nil for a category that was added before the translation.
	NameEn *string
}

// Channel is the author of a video.
type Channel struct {
	ID     uuid.UUID
	Handle string
	Title  string
}

// Card is a published video in a list.
type Card struct {
	ID           uuid.UUID
	Title        string
	Channel      Channel
	ThumbnailURL *string
	DurationMs   int32
	// IsShort means an upright video of at most a minute.
	IsShort     bool
	ViewCount   int64
	PublishedAt time.Time
	// Moment is set only by Search, when the words of the query are said in the video.
	Moment *Moment
}

// Moment is a place in a video and what is said there.
type Moment struct {
	Phrase  string
	StartMs int32
}

// Sort is the order of a list of videos.
type Sort string

// Orders of the catalog. Relevance needs a text query.
const (
	SortNewest    Sort = "newest"
	SortPopular   Sort = "popular"
	SortRelevance Sort = "relevance"
)

// Valid reports whether the order is known.
func (s Sort) Valid() bool {
	return s == SortNewest || s == SortPopular || s == SortRelevance
}

// Filter selects a page of published videos. Empty fields do not limit it.
type Filter struct {
	Text       string
	CategoryID *int16
	Tag        string
	// IsShort leaves only the short videos or only the others.
	IsShort *bool
	Sort    Sort
	Before  *page.Position
	Limit   int32
}

// Service reads the catalog and manages its categories.
type Service struct {
	pool  *pgxpool.Pool
	q     *catalogdb.Queries
	files *storage.Storage
}

// NewService returns a catalog that stores its data in pool and links to pictures
// in files.
func NewService(pool *pgxpool.Pool, files *storage.Storage) *Service {
	return &Service{pool: pool, q: catalogdb.New(pool), files: files}
}

// Categories returns all categories in display order.
func (s *Service) Categories(ctx context.Context) ([]Category, error) {
	rows, err := s.q.ListCategories(ctx)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	categories := make([]Category, 0, len(rows))
	for _, r := range rows {
		categories = append(categories, Category(r))
	}
	return categories, nil
}

// Search returns a page of published videos and the position of the next one.
func (s *Service) Search(ctx context.Context, f Filter) ([]Card, *page.Position, error) {
	var query *string
	if f.Text != "" {
		q := textQuery(f.Text)
		if q == "" {
			return nil, nil, nil // only punctuation, no video can match
		}
		query = &q
	}
	cards, next, err := s.search(ctx, f, query)
	if err != nil || query == nil {
		return cards, next, err
	}
	return cards, next, s.addMoments(ctx, cards, *query)
}

// addMoments tells where in the videos the words of the query are said.
func (s *Service) addMoments(ctx context.Context, cards []Card, query string) error {
	ids := make([]uuid.UUID, 0, len(cards))
	for _, card := range cards {
		ids = append(ids, card.ID)
	}
	rows, err := s.q.ListMoments(ctx, catalogdb.ListMomentsParams{VideoIds: ids, Query: query})
	if err != nil {
		return fmt.Errorf("list moments: %w", err)
	}
	for _, r := range rows {
		i := slices.Index(ids, r.VideoID)
		cards[i].Moment = &Moment{Phrase: r.Phrase, StartMs: r.StartMs}
	}
	return nil
}

func (s *Service) search(ctx context.Context, f Filter, query *string) ([]Card, *page.Position, error) {
	var tag *string
	if t := strings.ToLower(strings.TrimSpace(f.Tag)); t != "" {
		tag = &t
	}
	byRelevance := f.Sort == SortRelevance && query != nil
	if !byRelevance && f.Sort != SortPopular {
		return s.newest(ctx, f.Limit, f.Before, catalogdb.ListNewestParams{
			Query: query, CategoryID: f.CategoryID, Tag: tag, IsShort: f.IsShort,
		})
	}

	params := catalogdb.ListRankedParams{
		Query: query, CategoryID: f.CategoryID, Tag: tag, IsShort: f.IsShort, ByRelevance: byRelevance, MaxRows: f.Limit + 1,
	}
	if f.Before != nil {
		params.BeforeScore, params.BeforeTime, params.BeforeID = &f.Before.Score, &f.Before.Time, &f.Before.ID
	}
	rows, err := s.q.ListRanked(ctx, params)
	if err != nil {
		return nil, nil, fmt.Errorf("list ranked videos: %w", err)
	}
	rows, next := page.Cut(rows, f.Limit, func(r catalogdb.ListRankedRow) page.Position {
		return page.Position{Score: r.Score, Time: r.PublishedAt, ID: r.ID}
	})
	cards := make([]Card, 0, len(rows))
	for _, r := range rows {
		card, err := s.card(ctx, catalogdb.ListNewestRow{
			ID: r.ID, Title: r.Title, ThumbnailKey: r.ThumbnailKey, DurationMs: r.DurationMs,
			IsShort: r.IsShort, ViewCount: r.ViewCount, PublishedAt: r.PublishedAt,
			ChannelID: r.ChannelID, ChannelHandle: r.ChannelHandle, ChannelTitle: r.ChannelTitle,
		})
		if err != nil {
			return nil, nil, err
		}
		cards = append(cards, card)
	}
	return cards, next, nil
}

// ChannelVideos returns a page of the published videos of a channel, newest first.
// isShort is the same as in Filter.
func (s *Service) ChannelVideos(
	ctx context.Context, channelID uuid.UUID, isShort *bool, before *page.Position, limit int32,
) ([]Card, *page.Position, error) {
	return s.newest(ctx, limit, before, catalogdb.ListNewestParams{ChannelID: &channelID, IsShort: isShort})
}

func (s *Service) newest(
	ctx context.Context, limit int32, before *page.Position, params catalogdb.ListNewestParams,
) ([]Card, *page.Position, error) {
	params.MaxRows = limit + 1
	if before != nil {
		params.BeforeTime, params.BeforeID = &before.Time, &before.ID
	}
	rows, err := s.q.ListNewest(ctx, params)
	if err != nil {
		return nil, nil, fmt.Errorf("list newest videos: %w", err)
	}
	rows, next := page.Cut(rows, limit, func(r catalogdb.ListNewestRow) page.Position {
		return page.Position{Time: r.PublishedAt, ID: r.ID}
	})
	cards := make([]Card, 0, len(rows))
	for _, r := range rows {
		card, err := s.card(ctx, r)
		if err != nil {
			return nil, nil, err
		}
		cards = append(cards, card)
	}
	return cards, next, nil
}

func (s *Service) card(ctx context.Context, r catalogdb.ListNewestRow) (Card, error) {
	card := Card{
		ID: r.ID, Title: r.Title, DurationMs: r.DurationMs, IsShort: r.IsShort, ViewCount: r.ViewCount, PublishedAt: r.PublishedAt,
		Channel: Channel{ID: r.ChannelID, Handle: r.ChannelHandle, Title: r.ChannelTitle},
	}
	if r.ThumbnailKey != nil {
		url, err := s.files.DownloadURL(ctx, *r.ThumbnailKey, thumbnailTTL)
		if err != nil {
			return Card{}, err
		}
		card.ThumbnailURL = &url
	}
	return card, nil
}
