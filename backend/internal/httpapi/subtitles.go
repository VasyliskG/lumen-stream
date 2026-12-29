package httpapi

import (
	"io"
	"net/http"

	"github.com/VasyliskG/lumen-stream/backend/internal/subtitle"
)

type subtitleLineBody struct {
	StartMs   int32   `json:"startMs"`
	EndMs     int32   `json:"endMs"`
	Text      string  `json:"text"`
	DraftText *string `json:"draftText"`
}

type subtitlesBody struct {
	Version     int32              `json:"version"`
	Status      subtitle.Status    `json:"status"`
	Reason      *string            `json:"reason"`
	IsEnabled   bool               `json:"isEnabled"`
	IsAutomatic bool               `json:"isAutomatic"`
	Lines       []subtitleLineBody `json:"lines"`
}

func newSubtitlesBody(s subtitle.Subtitles) subtitlesBody {
	body := subtitlesBody{
		Version: s.Version, Status: s.Status, Reason: s.Reason, IsEnabled: s.IsEnabled, IsAutomatic: s.IsAutomatic,
		Lines: make([]subtitleLineBody, 0, len(s.Lines)),
	}
	for _, l := range s.Lines {
		body.Lines = append(body.Lines, subtitleLineBody{StartMs: l.StartMs, EndMs: l.EndMs, Text: l.Text, DraftText: l.Draft})
	}
	return body
}

func (s *server) getSubtitlesFile(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "videoId")
	if !ok {
		return
	}
	file, err := s.Subtitles.WebVTT(r.Context(), currentViewer(r), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/vtt; charset=utf-8")
	// The text can change, and access can be withdrawn at any time.
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, file)
}

func (s *server) getMySubtitles(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "videoId")
	if !ok {
		return
	}
	found, err := s.Subtitles.Get(r.Context(), currentUser(r.Context()).ID, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newSubtitlesBody(found))
}

func (s *server) updateSubtitles(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "videoId")
	if !ok {
		return
	}
	var in struct {
		Version int32 `json:"version"`
		Lines   []struct {
			StartMs int32  `json:"startMs"`
			Text    string `json:"text"`
		} `json:"lines"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	edits := make([]subtitle.Edit, 0, len(in.Lines))
	for _, l := range in.Lines {
		edits = append(edits, subtitle.Edit(l))
	}
	saved, err := s.Subtitles.Update(r.Context(), currentUser(r.Context()).ID, id, in.Version, edits)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newSubtitlesBody(saved))
}

func (s *server) switchSubtitles(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "videoId")
	if !ok {
		return
	}
	var in struct {
		IsEnabled bool `json:"isEnabled"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.Subtitles.SetEnabled(r.Context(), currentUser(r.Context()).ID, id, in.IsEnabled); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
