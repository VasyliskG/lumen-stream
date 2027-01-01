package video

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/VasyliskG/lumen-stream/backend/internal/media"
	"github.com/VasyliskG/lumen-stream/backend/internal/video/videodb"
)

// segmentTTL is how long the links in a playlist work at least. The player asks for a
// new playlist when they expire, for example after a long pause.
const segmentTTL = 2 * time.Hour

// audioKbps is added to the picture bitrate in the master playlist.
const audioKbps = 128

// Viewer is who asks for a video. The zero value is a guest.
type Viewer struct {
	ID          *uuid.UUID
	IsModerator bool
}

// Channel is the author of a video as viewers see it.
type Channel struct {
	ID     uuid.UUID
	Handle string
	Title  string
}

// Category is the topic of a video.
type Category struct {
	ID     int16
	Slug   string
	Name   string
	NameEn *string // nil without a translation
}

// Page is everything the page of a video shows.
type Page struct {
	ID           uuid.UUID
	Title        string
	Description  string
	Status       Status
	Channel      Channel
	Category     Category
	Tags         []string
	ThumbnailURL *string
	DurationMs   int32
	ViewCount    int64
	LikeCount    int64
	IsLiked      bool
	ResumeAtMs   *int32
	PublishedAt  *time.Time
}

// Watch returns a video that the viewer may see, or ErrNotFound. A hidden video
// looks the same as a missing one.
func (s *Service) Watch(ctx context.Context, viewer Viewer, id uuid.UUID) (Page, error) {
	r, err := s.watchable(ctx, viewer, id)
	if err != nil {
		return Page{}, err
	}
	p := Page{
		ID: r.ID, Title: r.Title, Description: r.Description, Status: Status(r.Status),
		Channel:  Channel{ID: r.ChannelID, Handle: r.ChannelHandle, Title: r.ChannelTitle},
		Category: Category{ID: r.CategoryID, Slug: r.CategorySlug, Name: r.CategoryName, NameEn: r.CategoryNameEn},
		Tags:     r.Tags, ViewCount: r.ViewCount, LikeCount: r.LikeCount, IsLiked: r.IsLiked,
		PublishedAt: r.PublishedAt,
	}
	if r.ResumeAtMs > 0 {
		p.ResumeAtMs = &r.ResumeAtMs
	}
	if r.DurationMs != nil {
		p.DurationMs = *r.DurationMs
	}
	if r.ThumbnailKey != nil {
		url, err := s.files.DownloadURL(ctx, *r.ThumbnailKey, thumbnailTTL)
		if err != nil {
			return Page{}, err
		}
		p.ThumbnailURL = &url
	}
	return p, nil
}

func (s *Service) watchable(ctx context.Context, viewer Viewer, id uuid.UUID) (videodb.GetWatchableRow, error) {
	return getWatchable(ctx, s.q, viewer, id)
}

// CheckWatchable is the same rule for callers without a transaction.
func (s *Service) CheckWatchable(ctx context.Context, viewer Viewer, id uuid.UUID) error {
	_, err := s.watchable(ctx, viewer, id)
	return err
}

// CheckWatchable returns ErrNotFound unless the viewer may see the video. Other
// modules call it in their own transactions before they act on a video, so the
// rule of who sees what stays in one place.
func CheckWatchable(ctx context.Context, db videodb.DBTX, viewer Viewer, id uuid.UUID) error {
	_, err := getWatchable(ctx, videodb.New(db), viewer, id)
	return err
}

func getWatchable(ctx context.Context, q *videodb.Queries, viewer Viewer, id uuid.UUID) (videodb.GetWatchableRow, error) {
	row, err := q.GetWatchable(ctx, videodb.GetWatchableParams{
		ID: id, ViewerID: viewer.ID, IsModerator: viewer.IsModerator,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return row, ErrNotFound
	}
	if err != nil {
		return row, fmt.Errorf("get video: %w", err)
	}
	return row, nil
}

// MasterPlaylist lists the qualities of a video, best first. The addresses are
// relative, so the playlists of the qualities are served by the same handler.
func (s *Service) MasterPlaylist(ctx context.Context, viewer Viewer, id uuid.UUID) (string, error) {
	renditions, err := s.renditions(ctx, viewer, id)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-INDEPENDENT-SEGMENTS\n")
	for _, r := range renditions {
		// The bitrate is a limit for a two-second window, so the peak is close to it.
		fmt.Fprintf(&b, "#EXT-X-STREAM-INF:BANDWIDTH=%d", (r.BitrateKbps+audioKbps)*1000)
		if r.Codecs != nil {
			fmt.Fprintf(&b, ",CODECS=%q", *r.Codecs)
		}
		fmt.Fprintf(&b, ",NAME=\"%dp\"\n%s.m3u8\n", r.Height, renditionName(r.Height, r.Codec))
	}
	return b.String(), nil
}

func renditionName(height int16, codec string) string {
	return media.Rendition{Codec: media.Codec(codec), Quality: int(height)}.Name()
}

// Playlist returns the segments of one quality with signed links. The name is the one from
// the main playlist, without the extension.
func (s *Service) Playlist(ctx context.Context, viewer Viewer, id uuid.UUID, name string) (string, error) {
	renditions, err := s.renditions(ctx, viewer, id)
	if err != nil {
		return "", err
	}
	for _, r := range renditions {
		if renditionName(r.Height, r.Codec) == name {
			return s.signPlaylist(ctx, r.PlaylistKey)
		}
	}
	return "", ErrNotFound
}

func (s *Service) renditions(ctx context.Context, viewer Viewer, id uuid.UUID) ([]videodb.ListRenditionsRow, error) {
	if _, err := s.watchable(ctx, viewer, id); err != nil {
		return nil, err
	}
	renditions, err := s.q.ListRenditions(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("list renditions: %w", err)
	}
	if len(renditions) == 0 {
		return nil, ErrNotFound
	}
	return renditions, nil
}

// signPlaylist replaces the file names in a stored playlist with signed links.
func (s *Service) signPlaylist(ctx context.Context, key string) (string, error) {
	stored, err := s.files.Read(ctx, key)
	if err != nil {
		return "", err
	}
	folder := key[:strings.LastIndex(key, "/")+1]
	lines := strings.Split(string(stored), "\n")
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if before, name, after, ok := cutInit(line); ok {
			link, err := s.files.DownloadURL(ctx, folder+name, segmentTTL)
			if err != nil {
				return "", err
			}
			lines[i] = before + link + after
			continue
		}
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if lines[i], err = s.files.DownloadURL(ctx, folder+line, segmentTTL); err != nil {
			return "", err
		}
	}
	return strings.Join(lines, "\n"), nil
}

// cutInit finds the name of the file with the properties of the stream, which stands in a
// tag and not on its own line.
func cutInit(line string) (before, name, after string, ok bool) {
	const tag = `#EXT-X-MAP:URI="`
	rest, found := strings.CutPrefix(line, tag)
	if !found {
		return "", "", "", false
	}
	name, after, ok = strings.Cut(rest, `"`)
	return tag, name, `"` + after, ok
}
