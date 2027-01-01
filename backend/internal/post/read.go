package post

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/page"
	"github.com/VasyliskG/lumen-stream/backend/internal/post/postdb"
	"github.com/VasyliskG/lumen-stream/backend/internal/validation"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

// CheckVisible returns ErrNotFound unless the viewer may see the post. Other modules call
// it in their own transactions before they act on a post, as they do with videos.
func CheckVisible(ctx context.Context, db postdb.DBTX, viewer video.Viewer, id uuid.UUID) error {
	_, err := postdb.New(db).GetVisible(ctx, postdb.GetVisibleParams{
		ID: id, ViewerID: viewer.ID, IsModerator: viewer.IsModerator,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("get post: %w", err)
	}
	return nil
}

// Get returns one post.
func (s *Service) Get(ctx context.Context, viewer video.Viewer, id uuid.UUID) (Post, error) {
	posts, _, err := s.list(ctx, postdb.ListPostsParams{ViewerID: viewer.ID, IsModerator: viewer.IsModerator, ID: &id}, nil, 1)
	if err != nil {
		return Post{}, err
	}
	if len(posts) == 0 {
		return Post{}, ErrNotFound
	}
	return posts[0], nil
}

// OfChannel returns a page of the posts of a channel, newest first, and the position of
// the next one. The pinned post comes before the first page.
func (s *Service) OfChannel(
	ctx context.Context, viewer video.Viewer, channelID uuid.UUID, before *page.Position, limit int32,
) ([]Post, *page.Position, error) {
	exists, err := s.q.ChannelExists(ctx, channelID)
	if err != nil {
		return nil, nil, fmt.Errorf("find channel: %w", err)
	}
	if !exists {
		return nil, nil, ErrNotFound
	}
	// Moderators see hidden posts only in their queue, not among the others.
	isPinned := false
	posts, next, err := s.list(ctx, postdb.ListPostsParams{ViewerID: viewer.ID, ChannelID: &channelID, IsPinned: &isPinned}, before, limit)
	if err != nil || before != nil {
		return posts, next, err
	}
	isPinned = true
	pinned, _, err := s.list(ctx, postdb.ListPostsParams{ViewerID: viewer.ID, ChannelID: &channelID, IsPinned: &isPinned}, nil, 1)
	return append(pinned, posts...), next, err
}

// OfSubscriptions returns a page of the posts of the channels the user follows.
func (s *Service) OfSubscriptions(
	ctx context.Context, userID uuid.UUID, before *page.Position, limit int32,
) ([]Post, *page.Position, error) {
	return s.list(ctx, postdb.ListPostsParams{ViewerID: &userID, SubscriberID: &userID}, before, limit)
}

func (s *Service) list(
	ctx context.Context, params postdb.ListPostsParams, before *page.Position, limit int32,
) ([]Post, *page.Position, error) {
	params.MaxRows = limit + 1
	if before != nil {
		params.BeforeTime, params.BeforeID = &before.Time, &before.ID
	}
	rows, err := s.q.ListPosts(ctx, params)
	if err != nil {
		return nil, nil, fmt.Errorf("list posts: %w", err)
	}
	rows, next := page.Cut(rows, limit, func(r postdb.ListPostsRow) page.Position {
		return page.Position{Time: r.ListedAt, ID: r.ID}
	})
	var postIDs, imageIDs []uuid.UUID
	for _, r := range rows {
		imageIDs = append(imageIDs, r.ImageIds...)
		if len(r.Options) > 0 {
			postIDs = append(postIDs, r.ID)
		}
	}
	images, err := s.images(ctx, imageIDs)
	if err != nil {
		return nil, nil, err
	}
	votes, err := s.votes(ctx, postIDs)
	if err != nil {
		return nil, nil, err
	}

	posts := make([]Post, 0, len(rows))
	for _, r := range rows {
		p := Post{
			ID: r.ID, Channel: Channel{ID: r.ChannelID, Handle: r.ChannelHandle, Title: r.ChannelTitle},
			Body: r.Body, LikeCount: r.LikeCount, IsLiked: r.IsLiked, CommentCount: r.CommentCount,
			IsPinned: r.IsPinned, IsEdited: r.EditedAt != nil, PublishedAt: r.PublishedAt, CreatedAt: r.CreatedAt,
		}
		for _, id := range r.ImageIds {
			if image, ok := images[id]; ok && (image.URL != nil || r.IsOwner) {
				p.Images = append(p.Images, image)
			}
		}
		if r.VideoID != nil && r.VideoTitle != nil {
			p.Video = &Video{ID: *r.VideoID, Title: *r.VideoTitle, DurationMs: r.DurationMs}
			if r.ThumbnailKey != nil {
				url, err := s.files.DownloadURL(ctx, *r.ThumbnailKey, thumbnailTTL)
				if err != nil {
					return nil, nil, err
				}
				p.Video.ThumbnailURL = &url
			}
		}
		if len(r.Options) > 0 {
			p.Poll = newPoll(r.Options, votes[r.ID], r.OwnOption, r.IsOwner)
		}
		if r.IsOwner {
			p.Check = &Check{Status: Status(r.Status), IsVisible: r.IsVisible}
			if r.Reason != "" {
				p.Check.Reason = &r.Reason
			}
		}
		posts = append(posts, p)
	}
	return posts, next, nil
}

func (s *Service) images(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Image, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := s.q.ListImages(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list images: %w", err)
	}
	images := make(map[uuid.UUID]Image, len(rows))
	for _, r := range rows {
		image := Image{ID: r.ID, Width: r.Width, Height: r.Height}
		if r.Width != nil {
			url, err := s.files.DownloadURL(ctx, ImageKey(r.ID), imageTTL)
			if err != nil {
				return nil, err
			}
			image.URL = &url
		}
		images[r.ID] = image
	}
	return images, nil
}

func (s *Service) votes(ctx context.Context, postIDs []uuid.UUID) (map[uuid.UUID]map[int16]int64, error) {
	if len(postIDs) == 0 {
		return nil, nil
	}
	rows, err := s.q.CountVotes(ctx, postIDs)
	if err != nil {
		return nil, fmt.Errorf("count votes: %w", err)
	}
	votes := map[uuid.UUID]map[int16]int64{}
	for _, r := range rows {
		if votes[r.PostID] == nil {
			votes[r.PostID] = map[int16]int64{}
		}
		votes[r.PostID][r.Option] = r.Votes
	}
	return votes, nil
}

// newPoll shows the results only to those who have voted and to the author, so they do
// not influence the others.
func newPoll(options []string, votes map[int16]int64, ownOption int16, isOwner bool) *Poll {
	poll := &Poll{Options: make([]Option, 0, len(options))}
	if ownOption >= 0 {
		poll.OwnOption = &ownOption
	}
	for i, text := range options {
		n := votes[int16(i)] //nolint:gosec // at most five options
		poll.VoteCount += n
		option := Option{Text: text}
		if ownOption >= 0 || isOwner {
			option.Votes = &n
		}
		poll.Options = append(poll.Options, option)
	}
	return poll
}

// Vote stores the choice of the user and returns the results. The first vote counts: a
// repeated request with the same option changes nothing, another option is refused.
func (s *Service) Vote(ctx context.Context, userID, id uuid.UUID, option int16) (Poll, error) {
	err := database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		options, err := q.LockPoll(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) || err == nil && options == 0 {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock poll: %w", err)
		}
		if option < 0 || int32(option) >= options {
			return validation.Field("option", "is not in the poll")
		}
		if err := q.AddVote(ctx, postdb.AddVoteParams{PostID: id, UserID: userID, Option: option}); err != nil {
			return fmt.Errorf("add vote: %w", err)
		}
		// A parallel request may have been the first one.
		stored, err := q.GetVote(ctx, postdb.GetVoteParams{PostID: id, UserID: userID})
		if err != nil {
			return fmt.Errorf("get vote: %w", err)
		}
		if stored != option {
			return ErrVoted
		}
		return nil
	})
	if err != nil {
		return Poll{}, err
	}
	found, err := s.Get(ctx, video.Viewer{ID: &userID}, id)
	if err != nil {
		return Poll{}, err
	}
	return *found.Poll, nil
}
