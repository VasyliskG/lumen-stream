package recommendation

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/catalog"
	"github.com/VasyliskG/lumen-stream/backend/internal/channel"
	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/page"
	"github.com/VasyliskG/lumen-stream/backend/internal/recommendation/recommendationdb"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

// HideVideo stops recommending a video that the viewer may see and lowers the similar
// ones. A repeated request changes nothing.
func (s *Service) HideVideo(ctx context.Context, viewer video.Viewer, userID, videoID uuid.UUID) error {
	if err := video.CheckWatchable(ctx, s.pool, viewer, videoID); err != nil {
		return err
	}
	err := s.q.HideVideo(ctx, recommendationdb.HideVideoParams{UserID: userID, VideoID: videoID})
	if database.ForeignKeyViolation(err) != "" {
		return video.ErrNotFound // deleted after the check
	}
	if err != nil {
		return fmt.Errorf("hide video: %w", err)
	}
	return nil
}

// ShowVideo takes HideVideo back. It does not look at the video, because a moderator may
// have hidden it from everyone in the meantime.
func (s *Service) ShowVideo(ctx context.Context, userID, videoID uuid.UUID) error {
	if err := s.q.ShowVideo(ctx, recommendationdb.ShowVideoParams{UserID: userID, VideoID: videoID}); err != nil {
		return fmt.Errorf("show video: %w", err)
	}
	return nil
}

// HideChannel stops recommending all videos of a channel. A subscription stays.
func (s *Service) HideChannel(ctx context.Context, userID, channelID uuid.UUID) error {
	err := s.q.HideChannel(ctx, recommendationdb.HideChannelParams{UserID: userID, ChannelID: channelID})
	if database.ForeignKeyViolation(err) != "" {
		return channel.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("hide channel: %w", err)
	}
	return nil
}

// ShowChannel takes HideChannel back.
func (s *Service) ShowChannel(ctx context.Context, userID, channelID uuid.UUID) error {
	if err := s.q.ShowChannel(ctx, recommendationdb.ShowChannelParams{UserID: userID, ChannelID: channelID}); err != nil {
		return fmt.Errorf("show channel: %w", err)
	}
	return nil
}

// HiddenVideos returns a page of the videos that the user has hidden, the latest first.
func (s *Service) HiddenVideos(
	ctx context.Context, userID uuid.UUID, before *page.Position, limit int32,
) ([]catalog.Card, *page.Position, error) {
	params := recommendationdb.ListHiddenVideosParams{UserID: userID, MaxRows: limit + 1}
	if before != nil {
		params.BeforeID, params.BeforeTime = &before.ID, &before.Time
	}
	rows, err := s.q.ListHiddenVideos(ctx, params)
	if err != nil {
		return nil, nil, fmt.Errorf("list hidden videos: %w", err)
	}
	rows, next := page.Cut(rows, limit, func(r recommendationdb.ListHiddenVideosRow) page.Position {
		return page.Position{Time: r.HiddenAt, ID: r.ID}
	})
	cards := make([]catalog.Card, 0, len(rows))
	for _, r := range rows {
		card, err := s.card(ctx, recommendationdb.ListSimilarRow{
			ID: r.ID, Title: r.Title, ThumbnailKey: r.ThumbnailKey, DurationMs: r.DurationMs, IsShort: r.IsShort,
			ViewCount: r.ViewCount, PublishedAt: r.PublishedAt,
			ChannelID: r.ChannelID, ChannelHandle: r.ChannelHandle, ChannelTitle: r.ChannelTitle,
		})
		if err != nil {
			return nil, nil, err
		}
		cards = append(cards, card)
	}
	return cards, next, nil
}

// HiddenChannels returns a page of the channels that the user has hidden, the latest first.
func (s *Service) HiddenChannels(
	ctx context.Context, userID uuid.UUID, before *page.Position, limit int32,
) ([]catalog.Channel, *page.Position, error) {
	params := recommendationdb.ListHiddenChannelsParams{UserID: userID, MaxRows: limit + 1}
	if before != nil {
		params.BeforeID, params.BeforeTime = &before.ID, &before.Time
	}
	rows, err := s.q.ListHiddenChannels(ctx, params)
	if err != nil {
		return nil, nil, fmt.Errorf("list hidden channels: %w", err)
	}
	rows, next := page.Cut(rows, limit, func(r recommendationdb.ListHiddenChannelsRow) page.Position {
		return page.Position{Time: r.HiddenAt, ID: r.ID}
	})
	channels := make([]catalog.Channel, 0, len(rows))
	for _, r := range rows {
		channels = append(channels, catalog.Channel{ID: r.ID, Handle: r.Handle, Title: r.Title})
	}
	return channels, next, nil
}

// Topics returns the favourite categories of the user.
func (s *Service) Topics(ctx context.Context, userID uuid.UUID) ([]int16, error) {
	ids, err := s.q.ListFavouriteCategories(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list favourite categories: %w", err)
	}
	return ids, nil
}

// Reset makes the feeds forget all earlier votes and skips of the user. The history, the
// likes, the subscriptions, the favourite categories and the hidden videos stay.
func (s *Service) Reset(ctx context.Context, userID uuid.UUID) error {
	if err := s.q.ResetFeed(ctx, userID); err != nil {
		return fmt.Errorf("reset feed: %w", err)
	}
	return nil
}
