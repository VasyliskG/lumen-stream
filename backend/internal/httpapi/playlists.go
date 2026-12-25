package httpapi

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/playlist"
	"github.com/VasyliskG/lumen-stream/backend/internal/ratelimit"
)

// All changes of playlists share one limit per user. Moving a video over several
// places takes a request for each step, so the limit is generous.
var playlistLimit = ratelimit.Rule{Name: "playlist", Max: 120, Window: time.Minute}

type playlistInput struct {
	Title    string `json:"title"`
	IsPublic *bool  `json:"isPublic"`
}

type playlistBody struct {
	ID            uuid.UUID `json:"id"`
	OwnerID       uuid.UUID `json:"ownerId"`
	Title         string    `json:"title"`
	IsPublic      bool      `json:"isPublic"`
	ItemCount     int       `json:"itemCount"`
	ContainsVideo *bool     `json:"containsVideo,omitempty"`
	// Check is only for the owner.
	Check *nameCheckBody `json:"check"`
}

type playlistDetailsBody struct {
	playlistBody
	Videos []videoCardBody `json:"videos"`
}

func newPlaylistBody(p playlist.Playlist, viewer uuid.UUID) playlistBody {
	body := playlistBody{ID: p.ID, OwnerID: p.OwnerID, Title: p.Title, IsPublic: p.IsPublic, ItemCount: p.ItemCount}
	if p.OwnerID == viewer && p.Status != playlist.StatusUnchecked {
		body.Check = &nameCheckBody{Status: string(p.Status), Reason: p.Reason}
	}
	return body
}

func (s *server) allowPlaylistChange(w http.ResponseWriter, r *http.Request) bool {
	return s.allow(w, r, playlistLimit, currentUser(r.Context()).ID.String())
}

func (s *server) listMyPlaylists(w http.ResponseWriter, r *http.Request) {
	var videoID *uuid.UUID
	if raw := r.URL.Query().Get("videoId"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "videoId is not valid")
			return
		}
		videoID = &id
	}
	playlists, err := s.Playlists.List(r.Context(), currentUser(r.Context()).ID, videoID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	body := make([]playlistBody, 0, len(playlists))
	for _, p := range playlists {
		b := newPlaylistBody(p.Playlist, p.OwnerID)
		if videoID != nil {
			b.ContainsVideo = &p.ContainsVideo
		}
		body = append(body, b)
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *server) createPlaylist(w http.ResponseWriter, r *http.Request) {
	var in playlistInput
	if !readJSON(w, r, &in) || !s.allowPlaylistChange(w, r) {
		return
	}
	created, err := s.Playlists.Create(r.Context(), currentUser(r.Context()).ID, playlist.Input(in))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, newPlaylistBody(created, created.OwnerID))
}

func (s *server) getPlaylistDetails(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "playlistId")
	if !ok {
		return
	}
	p, cards, err := s.Playlists.Get(r.Context(), currentViewer(r).ID, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	body := playlistDetailsBody{playlistBody: newPlaylistBody(p, currentUser(r.Context()).ID), Videos: make([]videoCardBody, 0, len(cards))}
	for _, c := range cards {
		body.Videos = append(body.Videos, newVideoCardBody(c))
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *server) updatePlaylist(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "playlistId")
	if !ok {
		return
	}
	var in playlistInput
	if !readJSON(w, r, &in) || !s.allowPlaylistChange(w, r) {
		return
	}
	updated, err := s.Playlists.Update(r.Context(), currentUser(r.Context()).ID, id, playlist.Input(in))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newPlaylistBody(updated, updated.OwnerID))
}

func (s *server) deletePlaylist(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "playlistId")
	if !ok || !s.allowPlaylistChange(w, r) {
		return
	}
	if err := s.Playlists.Delete(r.Context(), currentUser(r.Context()).ID, id); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) setPlaylistVideos(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "playlistId")
	if !ok {
		return
	}
	var in struct {
		VideoIDs []uuid.UUID `json:"videoIds"`
	}
	if !readJSON(w, r, &in) || !s.allowPlaylistChange(w, r) {
		return
	}
	if err := s.Playlists.Reorder(r.Context(), currentUser(r.Context()).ID, id, in.VideoIDs); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) addPlaylistVideo(w http.ResponseWriter, r *http.Request) {
	id, videoID, ok := playlistVideoPath(w, r)
	if !ok || !s.allowPlaylistChange(w, r) {
		return
	}
	if err := s.Playlists.AddVideo(r.Context(), currentViewer(r), id, videoID); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) removePlaylistVideo(w http.ResponseWriter, r *http.Request) {
	id, videoID, ok := playlistVideoPath(w, r)
	if !ok || !s.allowPlaylistChange(w, r) {
		return
	}
	if err := s.Playlists.RemoveVideo(r.Context(), currentUser(r.Context()).ID, id, videoID); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func playlistVideoPath(w http.ResponseWriter, r *http.Request) (id, videoID uuid.UUID, ok bool) {
	if id, ok = pathID(w, r, "playlistId"); !ok {
		return id, videoID, false
	}
	videoID, ok = pathID(w, r, "videoId")
	return id, videoID, ok
}
