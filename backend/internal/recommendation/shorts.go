package recommendation

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/VasyliskG/lumen-stream/backend/internal/page"
	"github.com/VasyliskG/lumen-stream/backend/internal/recommendation/recommendationdb"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

// Short is a short video with everything that its feed shows, so the client makes no
// request for a single video.
type Short struct {
	FeedItem
	Description   string
	Width, Height int32
	LikeCount     int64
	CommentCount  int64
	IsLiked       bool
}

// Shorts returns a page of the feed of short videos. It works like Feed. The first
// page can start with a given video, also with one that the viewer has seen. When the
// viewers have no such short video, the error is video.ErrNotFound.
func (s *Service) Shorts(
	ctx context.Context, viewer, start *uuid.UUID, after *page.Position, limit int32,
) ([]Short, *page.Position, error) {
	o, err := s.open(ctx, orderKey("shorts", viewer), after, func() ([]feedPlace, error) {
		if start == nil {
			return s.newOrder(ctx, viewer, true, uuid.Nil, uuid.Nil)
		}
		channel, err := s.q.GetShortChannel(ctx, *start)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, video.ErrNotFound
		}
		if err != nil {
			return nil, fmt.Errorf("get the first short video: %w", err)
		}
		order, err := s.newOrder(ctx, viewer, true, *start, channel)
		return append([]feedPlace{{id: *start, source: SourceLink}}, order...), err
	})
	if err != nil {
		return nil, nil, err
	}
	rows, err := s.q.ListPlacedShorts(ctx, recommendationdb.ListPlacedShortsParams{
		Ids: o.rest(), Opened: o.opened(), ViewerID: viewer, MaxRows: limit + 1,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("list short videos of a feed: %w", err)
	}
	rows, next := page.Cut(rows, limit, func(r recommendationdb.ListPlacedShortsRow) page.Position { return o.position(r.Place) })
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
	found := make([]Short, 0, len(rows))
	for _, r := range rows {
		card, err := s.card(ctx, recommendationdb.ListSimilarRow{
			ID: r.ID, Title: r.Title, ThumbnailKey: r.ThumbnailKey, DurationMs: r.DurationMs, IsShort: true,
			ViewCount: r.ViewCount, PublishedAt: r.PublishedAt,
			ChannelID: r.ChannelID, ChannelHandle: r.ChannelHandle, ChannelTitle: r.ChannelTitle,
		})
		if err != nil {
			return nil, nil, err
		}
		found = append(found, Short{
			FeedItem: FeedItem{
				Card: card, Source: o.at(r.Place).source, SimilarTo: similarTo[o.at(r.Place).because], IsSubscribed: r.IsSubscribed,
			},
			Description: r.Description,
			Width:       r.Width, Height: r.Height, LikeCount: r.LikeCount, CommentCount: r.CommentCount,
			IsLiked: r.IsLiked,
		})
	}
	return found, next, nil
}

// opened returns the video that the viewer has opened by its address, or uuid.Nil.
func (o openOrder) opened() uuid.UUID {
	if len(o.places) > 0 && o.places[0].source == SourceLink {
		return o.places[0].id
	}
	return uuid.Nil
}
