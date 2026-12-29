// Package playlist keeps the lists of videos that users put together.
package playlist

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/backend/internal/catalog"
	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/playlist/playlistdb"
	"github.com/VasyliskG/lumen-stream/backend/internal/storage"
	"github.com/VasyliskG/lumen-stream/backend/internal/validation"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

// Limits of a user and of a playlist.
const (
	MaxPlaylists = 200
	MaxVideos    = 500
)

const maxTitleLength = 100

// thumbnailTTL is how long the links to pictures work.
const thumbnailTTL = time.Hour

// Errors that callers are expected to handle.
var (
	// ErrNotFound means that the playlist does not exist or the user may not
	// see or change it.
	ErrNotFound = errors.New("playlist not found")
	ErrTooMany  = fmt.Errorf("a user can have at most %d playlists", MaxPlaylists)
	ErrFull     = fmt.Errorf("a playlist can have at most %d videos", MaxVideos)
	ErrChanged  = errors.New("the videos of the playlist have changed, load it again")
)

// Status tells what is known about the title. Others see only a public playlist
// with an approved title.
type Status string

// Statuses of a title.
const (
	// StatusUnchecked is the title of a private playlist: nobody else sees it.
	StatusUnchecked  Status = "unchecked"
	StatusModeration Status = "moderation"
	StatusReview     Status = "review"
	StatusPublished  Status = "published"
	StatusRejected   Status = "rejected"
)

// Input is what the owner sets.
type Input struct {
	Title    string
	IsPublic *bool
}

func (in *Input) clean() error {
	in.Title = strings.TrimSpace(in.Title)
	var c validation.Checker
	c.Line("title", in.Title, 1, maxTitleLength)
	if in.IsPublic == nil {
		c.Fail("isPublic", "is required")
	}
	return c.Err()
}

// Playlist is a playlist without its videos. ItemCount is the number of
// published ones.
type Playlist struct {
	ID        uuid.UUID
	OwnerID   uuid.UUID
	Title     string
	IsPublic  bool
	ItemCount int
	Status    Status
	Reason    *string // explains a rejection
}

// Own is a playlist in the list of its owner.
type Own struct {
	Playlist
	// ContainsVideo tells about the video the list was requested for.
	ContainsVideo bool
}

// Service manages playlists.
type Service struct {
	pool  *pgxpool.Pool
	q     *playlistdb.Queries
	files *storage.Storage
}

// NewService returns a service that stores its data in pool and links to
// pictures in files.
func NewService(pool *pgxpool.Pool, files *storage.Storage) *Service {
	return &Service{pool: pool, q: playlistdb.New(pool), files: files}
}

// List returns all playlists of the user, newest first. With videoID it also
// tells which of them contain that video.
func (s *Service) List(ctx context.Context, userID uuid.UUID, videoID *uuid.UUID) ([]Own, error) {
	rows, err := s.q.ListPlaylists(ctx, playlistdb.ListPlaylistsParams{OwnerID: userID, VideoID: videoID})
	if err != nil {
		return nil, fmt.Errorf("list playlists: %w", err)
	}
	playlists := make([]Own, 0, len(rows))
	for _, r := range rows {
		playlists = append(playlists, Own{
			Playlist: Playlist{
				ID: r.ID, OwnerID: r.OwnerID, Title: r.Title, IsPublic: r.IsPublic, ItemCount: int(r.ItemCount),
				Status: Status(r.Status), Reason: optional(r.Reason),
			},
			ContainsVideo: r.ContainsVideo,
		})
	}
	return playlists, nil
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// Create adds an empty playlist. The title of a public one is checked first.
func (s *Service) Create(ctx context.Context, userID uuid.UUID, in Input) (Playlist, error) {
	if err := in.clean(); err != nil {
		return Playlist{}, err
	}
	p := Playlist{OwnerID: userID, Title: in.Title, IsPublic: *in.IsPublic, Status: StatusUnchecked}
	if p.IsPublic {
		p.Status = StatusModeration
	}
	err := database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.LockOwner(ctx, userID); err != nil {
			return fmt.Errorf("lock playlists: %w", err)
		}
		n, err := q.CountPlaylists(ctx, userID)
		if err != nil {
			return fmt.Errorf("count playlists: %w", err)
		}
		if n >= MaxPlaylists {
			return ErrTooMany
		}
		row, err := q.CreatePlaylist(ctx, playlistdb.CreatePlaylistParams{
			OwnerID: userID, Title: p.Title, IsPublic: p.IsPublic, Status: string(p.Status),
		})
		if err != nil {
			return fmt.Errorf("create playlist: %w", err)
		}
		p.ID = row.ID
		if p.Status != StatusModeration {
			return nil
		}
		return submit(ctx, tx, row.ID, row.ContentVersion)
	})
	if err != nil {
		return Playlist{}, err
	}
	return p, nil
}

// Get returns a playlist the viewer may see and its published videos in order.
// The viewer is nil for a guest.
func (s *Service) Get(ctx context.Context, viewerID *uuid.UUID, id uuid.UUID) (Playlist, []catalog.Card, error) {
	r, err := s.q.GetVisible(ctx, playlistdb.GetVisibleParams{ID: id, ViewerID: viewerID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Playlist{}, nil, ErrNotFound
	}
	if err != nil {
		return Playlist{}, nil, fmt.Errorf("get playlist: %w", err)
	}
	rows, err := s.q.ListVideos(ctx, id)
	if err != nil {
		return Playlist{}, nil, fmt.Errorf("list videos of playlist: %w", err)
	}
	cards := make([]catalog.Card, 0, len(rows))
	for _, v := range rows {
		card := catalog.Card{
			ID: v.ID, Title: v.Title, DurationMs: v.DurationMs, IsShort: v.IsShort, ViewCount: v.ViewCount, PublishedAt: v.PublishedAt,
			Channel: catalog.Channel{ID: v.ChannelID, Handle: v.ChannelHandle, Title: v.ChannelTitle},
		}
		if v.ThumbnailKey != nil {
			url, err := s.files.DownloadURL(ctx, *v.ThumbnailKey, thumbnailTTL)
			if err != nil {
				return Playlist{}, nil, err
			}
			card.ThumbnailURL = &url
		}
		cards = append(cards, card)
	}
	return Playlist{
		ID: r.ID, OwnerID: r.OwnerID, Title: r.Title, IsPublic: r.IsPublic, ItemCount: len(cards),
		Status: Status(r.Status), Reason: optional(r.Reason),
	}, cards, nil
}

// Update changes the title and the visibility of the user's own playlist. Others
// see a public playlist after its title is checked.
func (s *Service) Update(ctx context.Context, userID, id uuid.UUID, in Input) (Playlist, error) {
	if err := in.clean(); err != nil {
		return Playlist{}, err
	}
	err := s.changeOwn(ctx, userID, id, func(tx pgx.Tx, q *playlistdb.Queries, old playlistdb.LockOwnRow) error {
		status, version := nextStatus(old, in)
		if err := q.UpdatePlaylist(ctx, playlistdb.UpdatePlaylistParams{
			ID: id, Title: in.Title, IsPublic: *in.IsPublic, Status: string(status), ContentVersion: version,
		}); err != nil {
			return fmt.Errorf("update playlist: %w", err)
		}
		if status != StatusModeration || Status(old.Status) == StatusModeration && version == old.ContentVersion {
			return nil
		}
		return submit(ctx, tx, id, version)
	})
	if err != nil {
		return Playlist{}, err
	}
	p, _, err := s.Get(ctx, &userID, id)
	return p, err
}

// nextStatus returns the status and the version of the title after the change. A
// title keeps its result, so a rejected one gets no second try with another
// visibility.
func nextStatus(old playlistdb.LockOwnRow, in Input) (Status, int32) {
	status, version := Status(old.Status), old.ContentVersion
	isWaiting := status == StatusModeration || status == StatusReview
	if in.Title != old.Title || (!*in.IsPublic && isWaiting) {
		// The new version also takes a private title away from the moderators.
		status, version = StatusUnchecked, version+1
	}
	if *in.IsPublic && status == StatusUnchecked {
		status = StatusModeration
	}
	return status, version
}

// submit asks the worker to check this version of the title.
func submit(ctx context.Context, tx pgx.Tx, id uuid.UUID, version int32) error {
	return outbox.Add(ctx, tx, outbox.PlaylistSubmitted, outbox.PlaylistEvent{PlaylistID: id, ContentVersion: version})
}

// Delete removes the user's own playlist. The videos stay.
func (s *Service) Delete(ctx context.Context, userID, id uuid.UUID) error {
	n, err := s.q.DeletePlaylist(ctx, playlistdb.DeletePlaylistParams{ID: id, OwnerID: userID})
	if err != nil {
		return fmt.Errorf("delete playlist: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// AddVideo puts a video the viewer may see at the end of the viewer's own
// playlist. A repeated request changes nothing.
func (s *Service) AddVideo(ctx context.Context, viewer video.Viewer, id, videoID uuid.UUID) error {
	if viewer.ID == nil {
		return errors.New("viewer must be signed in")
	}
	return s.changeOwn(ctx, *viewer.ID, id, func(tx pgx.Tx, q *playlistdb.Queries, _ playlistdb.LockOwnRow) error {
		if err := video.CheckWatchable(ctx, tx, viewer, videoID); err != nil {
			return err
		}
		fill, err := q.GetFill(ctx, playlistdb.GetFillParams{PlaylistID: id, VideoID: videoID})
		if err != nil {
			return fmt.Errorf("count videos of playlist: %w", err)
		}
		if fill.ContainsVideo {
			return nil
		}
		if fill.Total >= MaxVideos {
			return ErrFull
		}
		err = q.AddItem(ctx, playlistdb.AddItemParams{PlaylistID: id, VideoID: videoID, Position: fill.NextPosition})
		if database.ForeignKeyViolation(err) != "" {
			return video.ErrNotFound // deleted after the check
		}
		if err != nil {
			return fmt.Errorf("add video to playlist: %w", err)
		}
		return nil
	})
}

// RemoveVideo takes a video out of the user's own playlist, also one that is
// hidden now. Removing a missing video changes nothing.
func (s *Service) RemoveVideo(ctx context.Context, userID, id, videoID uuid.UUID) error {
	return s.changeOwn(ctx, userID, id, func(_ pgx.Tx, q *playlistdb.Queries, _ playlistdb.LockOwnRow) error {
		if err := q.RemoveItem(ctx, playlistdb.RemoveItemParams{PlaylistID: id, VideoID: videoID}); err != nil {
			return fmt.Errorf("remove video from playlist: %w", err)
		}
		return nil
	})
}

// Reorder changes the order of the published videos. The list must name each of
// them once, so a client with an old copy cannot drop or return a video. The
// published videos share out their own places, and the hidden ones stay where
// they are.
func (s *Service) Reorder(ctx context.Context, userID, id uuid.UUID, videoIDs []uuid.UUID) error {
	if err := checkOrder(videoIDs); err != nil {
		return err
	}
	return s.changeOwn(ctx, userID, id, func(_ pgx.Tx, q *playlistdb.Queries, _ playlistdb.LockOwnRow) error {
		places, err := q.ListPlaces(ctx, id)
		if err != nil {
			return fmt.Errorf("list places in playlist: %w", err)
		}
		current := make(map[uuid.UUID]bool, len(places))
		positions := make([]int32, 0, len(places))
		for _, p := range places {
			current[p.VideoID] = true
			positions = append(positions, p.Position)
		}
		isMissing := func(videoID uuid.UUID) bool { return !current[videoID] }
		if len(videoIDs) != len(places) || slices.ContainsFunc(videoIDs, isMissing) {
			return ErrChanged
		}
		err = q.SetPlaces(ctx, playlistdb.SetPlacesParams{PlaylistID: id, VideoIds: videoIDs, Positions: positions})
		if err != nil {
			return fmt.Errorf("reorder playlist: %w", err)
		}
		return nil
	})
}

func checkOrder(videoIDs []uuid.UUID) error {
	if videoIDs == nil {
		return validation.Field("videoIds", "is required")
	}
	if len(videoIDs) > MaxVideos {
		return validation.Field("videoIds", fmt.Sprintf("must have at most %d items", MaxVideos))
	}
	seen := make(map[uuid.UUID]bool, len(videoIDs))
	for _, id := range videoIDs {
		if seen[id] {
			return validation.Field("videoIds", "must not repeat a video")
		}
		seen[id] = true
	}
	return nil
}

// changeOwn locks the user's own playlist and runs fn in the same transaction.
func (s *Service) changeOwn(
	ctx context.Context, userID, id uuid.UUID, fn func(pgx.Tx, *playlistdb.Queries, playlistdb.LockOwnRow) error,
) error {
	return database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		old, err := q.LockOwn(ctx, playlistdb.LockOwnParams{ID: id, OwnerID: userID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock playlist: %w", err)
		}
		return fn(tx, q, old)
	})
}
