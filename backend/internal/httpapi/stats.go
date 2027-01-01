package httpapi

import (
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/stats"
	"github.com/VasyliskG/lumen-stream/backend/internal/validation"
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
	PositionMs   int32    `json:"positionMs"`
	Share        float64  `json:"share"`
	ChannelShare *float64 `json:"channelShare"`
}

type watchingBody struct {
	WatchedMinutes   int64   `json:"watchedMinutes"`
	AverageWatchedMs int64   `json:"averageWatchedMs"`
	AverageShare     float64 `json:"averageShare"`
	FinishedShare    float64 `json:"finishedShare"`
}

type viewSourceBody struct {
	Source string `json:"source"`
	Views  *int64 `json:"views"`
}

type audienceBody struct {
	NewViewers       *int64   `json:"newViewers"`
	ReturningViewers *int64   `json:"returningViewers"`
	SubscriberShare  *float64 `json:"subscriberShare"`
}

type subscriberChangesBody struct {
	Joined          int64      `json:"joined"`
	Left            *int64     `json:"left"`
	LeftCountedFrom *time.Time `json:"leftCountedFrom"`
}

type formatStatsBody struct {
	Views    int64         `json:"views"`
	Watching *watchingBody `json:"watching"`
}

type formatsBody struct {
	Regular formatStatsBody `json:"regular"`
	Short   formatStatsBody `json:"short"`
}

type videoRowBody struct {
	ID             uuid.UUID     `json:"id"`
	Title          string        `json:"title"`
	IsShort        bool          `json:"isShort"`
	PublishedAt    time.Time     `json:"publishedAt"`
	Views          int64         `json:"views"`
	Watching       *watchingBody `json:"watching"`
	Likes          int64         `json:"likes"`
	Comments       int64         `json:"comments"`
	NewSubscribers *int64        `json:"newSubscribers"`
}

type channelStatsBody struct {
	ViewCount   int64                 `json:"viewCount"`
	Current     channelTotalsBody     `json:"current"`
	Previous    *channelTotalsBody    `json:"previous"`
	Daily       []dayViewsBody        `json:"daily"`
	TopVideos   []topVideoBody        `json:"topVideos"`
	Sources     []viewSourceBody      `json:"sources"`
	Audience    audienceBody          `json:"audience"`
	Subscribers subscriberChangesBody `json:"subscribers"`
	Weekdays    []*int64              `json:"weekdays"`
	Hours       []*int64              `json:"hours"`
	Formats     formatsBody           `json:"formats"`
	Videos      []videoRowBody        `json:"videos"`
}

type videoStartBody struct {
	Views          int64    `json:"views"`
	IsOver         bool     `json:"isOver"`
	UsualViews     *float64 `json:"usualViews"`
	ComparedVideos int      `json:"comparedVideos"`
}

type searchQueryBody struct {
	Query string `json:"query"`
	Views int64  `json:"views"`
}

type videoStatsBody struct {
	Title         string               `json:"title"`
	ViewCount     int64                `json:"viewCount"`
	Current       videoTotalsBody      `json:"current"`
	Previous      *videoTotalsBody     `json:"previous"`
	Daily         []dayViewsBody       `json:"daily"`
	Retention     []retentionPointBody `json:"retention"`
	FirstDay      *videoStartBody      `json:"firstDay"`
	FirstWeek     *videoStartBody      `json:"firstWeek"`
	SearchQueries []searchQueryBody    `json:"searchQueries"`
}

func minutes(ms int64) int64 {
	return int64(math.Round(float64(ms) / 60_000))
}

func newWatchingBody(w *stats.Watching) *watchingBody {
	if w == nil {
		return nil
	}
	return &watchingBody{
		WatchedMinutes: minutes(w.TotalMs), AverageWatchedMs: w.AverageMs,
		AverageShare: w.AverageShare, FinishedShare: w.FinishedShare,
	}
}

func newVideoStartBody(s *stats.Start) *videoStartBody {
	if s == nil {
		return nil
	}
	return &videoStartBody{Views: s.Views, IsOver: s.IsOver, UsualViews: s.Usual, ComparedVideos: s.Compared}
}

func newViewTotalsBody(v stats.Views) viewTotalsBody {
	body := viewTotalsBody{Views: v.Count, Viewers: v.Viewers}
	if v.Watching != nil {
		watched := minutes(v.Watching.TotalMs)
		body.WatchedMinutes = &watched
	}
	return body
}

func newChannelTotalsBody(t stats.ChannelTotals) channelTotalsBody {
	return channelTotalsBody{viewTotalsBody: newViewTotalsBody(t.Views), NewSubscribers: t.NewSubscribers}
}

func newVideoTotalsBody(t stats.VideoTotals) videoTotalsBody {
	body := videoTotalsBody{viewTotalsBody: newViewTotalsBody(t.Views), Likes: t.Likes, Comments: t.Comments}
	if t.Watching != nil {
		body.AverageShare = &t.Watching.AverageShare
	}
	return body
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
	query, now := r.URL.Query(), time.Now()
	zone, isRange := query.Get("timezone"), query.Has("from") || query.Has("to")
	var period stats.Period
	var err error
	switch {
	case query.Has("allTime") && query.Get("allTime") != "true":
		err = validation.Field("allTime", "must be true or absent")
	case query.Has("allTime") && (isRange || query.Has("days")), isRange && query.Has("days"):
		err = validation.Field("days", "only one of days, allTime and from with to is allowed")
	case query.Has("allTime"):
		period, err = stats.NewAllTime(now, zone)
	case isRange:
		period, err = stats.NewRange(now, query.Get("from"), query.Get("to"), zone)
	default:
		days := 28
		if raw := query.Get("days"); raw != "" {
			// Text becomes 0, which is not a period either.
			days, _ = strconv.Atoi(raw)
		}
		period, err = stats.NewPeriod(now, days, zone)
	}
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
	writeJSON(w, http.StatusOK, newChannelStatsBody(found))
}

func newChannelStatsBody(c stats.Channel) channelStatsBody {
	body := channelStatsBody{
		ViewCount: c.AllViews, Current: newChannelTotalsBody(c.Current), Daily: newDailyBody(c.Daily),
		TopVideos: make([]topVideoBody, 0, len(c.TopVideos)), Sources: make([]viewSourceBody, 0, len(c.Sources)),
		Audience: audienceBody{
			NewViewers: c.Audience.New, ReturningViewers: c.Audience.Returning, SubscriberShare: c.Audience.SubscriberShare,
		},
		Subscribers: subscriberChangesBody{
			Joined: c.Subscribers.Joined, Left: c.Subscribers.Left, LeftCountedFrom: c.Subscribers.KnownSince,
		},
		Weekdays: c.Weekdays, Hours: c.Hours,
		Formats: formatsBody{
			Regular: formatStatsBody{Views: c.Regular.Views, Watching: newWatchingBody(c.Regular.Watching)},
			Short:   formatStatsBody{Views: c.Short.Views, Watching: newWatchingBody(c.Short.Watching)},
		},
		Videos: make([]videoRowBody, 0, len(c.Videos)),
	}
	if c.Previous != nil {
		previous := newChannelTotalsBody(*c.Previous)
		body.Previous = &previous
	}
	for _, v := range c.TopVideos {
		body.TopVideos = append(body.TopVideos, topVideoBody(v))
	}
	for _, source := range c.Sources {
		body.Sources = append(body.Sources, viewSourceBody{Source: source.Name, Views: source.Views})
	}
	for _, v := range c.Videos {
		body.Videos = append(body.Videos, videoRowBody{
			ID: v.ID, Title: v.Title, IsShort: v.IsShort, PublishedAt: v.PublishedAt, Views: v.Views,
			Watching: newWatchingBody(v.Watching), Likes: v.Likes, Comments: v.Comments, NewSubscribers: v.NewSubscribers,
		})
	}
	return body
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
		Current: newVideoTotalsBody(found.Current), Daily: newDailyBody(found.Daily),
		FirstDay: newVideoStartBody(found.FirstDay), FirstWeek: newVideoStartBody(found.FirstWeek),
		SearchQueries: make([]searchQueryBody, 0, len(found.Searches)),
	}
	if found.Previous != nil {
		previous := newVideoTotalsBody(*found.Previous)
		body.Previous = &previous
	}
	for _, p := range found.Retention {
		body.Retention = append(body.Retention, retentionPointBody(p))
	}
	for _, q := range found.Searches {
		body.SearchQueries = append(body.SearchQueries, searchQueryBody(q))
	}
	writeJSON(w, http.StatusOK, body)
}
