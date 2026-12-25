package httpapi

import (
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/stats"
)

type viewTotalsBody struct {
	Views          int64  `json:"views"`
	Viewers        int64  `json:"viewers"`
	WatchedMinutes *int64 `json:"watchedMinutes"`
}

type channelTotalsBody struct {
	viewTotalsBody
	NewSubscribers int64 `json:"newSubscribers"`
}

type videoTotalsBody struct {
	viewTotalsBody
	AverageShare *float64 `json:"averageShare"`
	Likes        int64    `json:"likes"`
	Comments     int64    `json:"comments"`
}

type dayViewsBody struct {
	Date  string `json:"date"`
	Views int64  `json:"views"`
}

type topVideoBody struct {
	ID    uuid.UUID `json:"id"`
	Title string    `json:"title"`
	Views int64     `json:"views"`
}

type retentionPointBody struct {
	PositionMs int32   `json:"positionMs"`
	Share      float64 `json:"share"`
}

type channelStatsBody struct {
	ViewCount int64             `json:"viewCount"`
	Current   channelTotalsBody `json:"current"`
	Previous  channelTotalsBody `json:"previous"`
	Daily     []dayViewsBody    `json:"daily"`
	TopVideos []topVideoBody    `json:"topVideos"`
}

type videoStatsBody struct {
	Title     string               `json:"title"`
	ViewCount int64                `json:"viewCount"`
	Current   videoTotalsBody      `json:"current"`
	Previous  videoTotalsBody      `json:"previous"`
	Daily     []dayViewsBody       `json:"daily"`
	Retention []retentionPointBody `json:"retention"`
}

func newViewTotalsBody(v stats.Views) viewTotalsBody {
	body := viewTotalsBody{Views: v.Count, Viewers: v.Viewers}
	if v.WatchedMs != nil {
		minutes := int64(math.Round(float64(*v.WatchedMs) / 60_000))
		body.WatchedMinutes = &minutes
	}
	return body
}

func newChannelTotalsBody(t stats.ChannelTotals) channelTotalsBody {
	return channelTotalsBody{viewTotalsBody: newViewTotalsBody(t.Views), NewSubscribers: t.NewSubscribers}
}

func newVideoTotalsBody(t stats.VideoTotals) videoTotalsBody {
	return videoTotalsBody{
		viewTotalsBody: newViewTotalsBody(t.Views), AverageShare: t.AverageShare, Likes: t.Likes, Comments: t.Comments,
	}
}

func newDailyBody(days []stats.Day) []dayViewsBody {
	body := make([]dayViewsBody, 0, len(days))
	for _, d := range days {
		body = append(body, dayViewsBody(d))
	}
	return body
}

// readPeriod reads the period and the time zone. When it returns false, the
// error response is already written.
func (s *server) readPeriod(w http.ResponseWriter, r *http.Request) (stats.Period, bool) {
	days := 28
	if raw := r.URL.Query().Get("days"); raw != "" {
		// Text becomes 0, which is not a period either.
		days, _ = strconv.Atoi(raw)
	}
	period, err := stats.NewPeriod(time.Now(), days, r.URL.Query().Get("timezone"))
	if err != nil {
		s.fail(w, r, err)
		return stats.Period{}, false
	}
	return period, true
}

func (s *server) getChannelStats(w http.ResponseWriter, r *http.Request) {
	period, ok := s.readPeriod(w, r)
	if !ok {
		return
	}
	found, err := s.Stats.Channel(r.Context(), currentUser(r.Context()).ID, period)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	body := channelStatsBody{
		ViewCount: found.AllViews,
		Current:   newChannelTotalsBody(found.Current), Previous: newChannelTotalsBody(found.Previous),
		Daily: newDailyBody(found.Daily), TopVideos: make([]topVideoBody, 0, len(found.TopVideos)),
	}
	for _, v := range found.TopVideos {
		body.TopVideos = append(body.TopVideos, topVideoBody(v))
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *server) getVideoStats(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "videoId")
	if !ok {
		return
	}
	period, ok := s.readPeriod(w, r)
	if !ok {
		return
	}
	found, err := s.Stats.Video(r.Context(), currentUser(r.Context()).ID, id, period)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	body := videoStatsBody{
		Title: found.Title, ViewCount: found.AllViews,
		Current: newVideoTotalsBody(found.Current), Previous: newVideoTotalsBody(found.Previous),
		Daily: newDailyBody(found.Daily),
	}
	for _, p := range found.Retention {
		body.Retention = append(body.Retention, retentionPointBody(p))
	}
	writeJSON(w, http.StatusOK, body)
}
