package httpapi

import (
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/identity"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

type channelRefBody struct {
	ID     uuid.UUID `json:"id"`
	Handle string    `json:"handle"`
	Title  string    `json:"title"`
}

type videoBody struct {
	ID           uuid.UUID      `json:"id"`
	Title        string         `json:"title"`
	Description  string         `json:"description"`
	Status       video.Status   `json:"status"`
	Channel      channelRefBody `json:"channel"`
	Category     categoryBody   `json:"category"`
	Tags         []string       `json:"tags"`
	ThumbnailURL *string        `json:"thumbnailUrl"`
	DurationMs   int32          `json:"durationMs"`
	ViewCount    int64          `json:"viewCount"`
	LikeCount    int64          `json:"likeCount"`
	IsLiked      bool           `json:"isLiked"`
	ResumeAtMs   *int32         `json:"resumeAtMs"`
	PublishedAt  *time.Time     `json:"publishedAt"`
	// Subtitles is left out when there is nothing to turn on.
	Subtitles *shownSubtitlesBody `json:"subtitles,omitempty"`
}

type shownSubtitlesBody struct {
	IsAutomatic bool `json:"isAutomatic"`
}

// currentViewer describes the user of a maybeSignedIn request.
func currentViewer(r *http.Request) video.Viewer {
	user := currentUser(r.Context())
	if user.ID == uuid.Nil {
		return video.Viewer{}
	}
	return video.Viewer{ID: &user.ID, IsModerator: user.HasRole(identity.RoleModerator, identity.RoleAdmin)}
}

func (s *server) getVideo(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "videoId")
	if !ok {
		return
	}
	p, err := s.Videos.Watch(r.Context(), currentViewer(r), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	shown, err := s.Subtitles.Shown(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	body := videoBody{
		ID: p.ID, Title: p.Title, Description: p.Description, Status: p.Status,
		Channel: channelRefBody(p.Channel), Category: categoryBody(p.Category), Tags: p.Tags,
		ThumbnailURL: p.ThumbnailURL, DurationMs: p.DurationMs, ViewCount: p.ViewCount,
		LikeCount: p.LikeCount, IsLiked: p.IsLiked, ResumeAtMs: p.ResumeAtMs, PublishedAt: p.PublishedAt,
	}
	if shown != nil {
		subtitles := shownSubtitlesBody(*shown)
		body.Subtitles = &subtitles
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *server) getPlaylist(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "videoId")
	if !ok {
		return
	}
	name, ok := strings.CutSuffix(r.PathValue("playlist"), ".m3u8")
	if !ok {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	var (
		playlist string
		err      error
	)
	if name == "master" {
		playlist, err = s.Videos.MasterPlaylist(r.Context(), currentViewer(r), id)
	} else {
		playlist, err = s.Videos.Playlist(r.Context(), currentViewer(r), id, name)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
	// The links inside expire, and access can be withdrawn at any time.
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, playlist)
}
