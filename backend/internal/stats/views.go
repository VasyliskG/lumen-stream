package stats

import (
	"slices"
	"sort"
	"time"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/stats/statsdb"
)

// view is one counted view with everything that the viewer did in it.
type view = statsdb.ListViewsRow

// audience counts views and the different people behind them. The author knows what
// they watched themselves, so they hide nobody and are not one of the people.
type audience struct {
	ownerID uuid.UUID
	views   int64
	people  map[uuid.UUID]struct{}
}

func newAudience(ownerID uuid.UUID) *audience {
	return &audience{ownerID: ownerID, people: map[uuid.UUID]struct{}{}}
}

func (a *audience) add(v view) {
	a.views++
	if v.UserID != a.ownerID {
		a.people[v.UserID] = struct{}{}
	}
}

// tooSmall tells which groups must stay hidden. A group of one to four people would tell
// what they did. The author also knows the sum of all groups, so what is hidden must not
// be found by subtraction: the hidden groups together have at least five people too.
func tooSmall(groups []*audience) []bool {
	hidden := make([]bool, len(groups))
	together := map[uuid.UUID]struct{}{}
	hide := func(i int) {
		hidden[i] = true
		for id := range groups[i].people {
			together[id] = struct{}{}
		}
	}
	for i, g := range groups {
		if len(g.people) > 0 && len(g.people) < minViewers {
			hide(i)
		}
	}
	for len(together) > 0 && len(together) < minViewers {
		smallest := -1
		for i, g := range groups {
			if !hidden[i] && len(g.people) > 0 && (smallest < 0 || len(g.people) < len(groups[smallest].people)) {
				smallest = i
			}
		}
		if smallest < 0 {
			break // everything is hidden
		}
		hide(smallest)
	}
	return hidden
}

// shownViews returns the views of every group, or nil for the hidden ones.
func shownViews(groups []*audience) []*int64 {
	views := make([]*int64, len(groups))
	for i, isHidden := range tooSmall(groups) {
		if !isHidden {
			views[i] = &groups[i].views
		}
	}
	return views
}

// groupViews puts every view in one of n groups.
func groupViews(ownerID uuid.UUID, views []view, n int, groupOf func(view) int) []*audience {
	groups := make([]*audience, n)
	for i := range groups {
		groups[i] = newAudience(ownerID)
	}
	for _, v := range views {
		groups[groupOf(v)].add(v)
	}
	return groups
}

// watching is how long views lasted.
type watching struct {
	views     int64
	watchedMs int64
	shares    float64
	finished  int64
}

func (w *watching) add(v view) {
	w.views++
	w.watchedMs += v.WatchedMs
	w.shares += min(float64(v.WatchedMs)/float64(v.DurationMs), 1)
	if v.ReachedMs >= v.DurationMs {
		w.finished++
	}
}

func (w *watching) result() *Watching {
	if w.views == 0 {
		return nil
	}
	n := float64(w.views)
	return &Watching{
		TotalMs: w.watchedMs, AverageMs: w.watchedMs / w.views,
		AverageShare: w.shares / n, FinishedShare: float64(w.finished) / n,
	}
}

func sumViews(ownerID uuid.UUID, views []view) Views {
	all := newAudience(ownerID)
	viewers := map[uuid.UUID]struct{}{}
	var w watching
	for _, v := range views {
		all.add(v)
		viewers[v.UserID] = struct{}{}
		w.add(v)
	}
	result := Views{Count: all.views, Viewers: int64(len(viewers))}
	if len(all.people) >= minViewers {
		result.Watching = w.result()
	}
	return result
}

// daily returns every day of the period, also those without views.
func daily(p Period, views []view) []Day {
	starts := p.starts()
	days := make([]Day, 0, p.days)
	for _, date := range p.dates() {
		days = append(days, Day{Date: date})
	}
	for _, v := range views {
		i := sort.Search(len(starts), func(i int) bool { return starts[i].After(v.CreatedAt) })
		days[i-1].Views++
	}
	return days
}

// sourceOrder is the order of the answer. Views without a source are the last.
var sourceOrder = []string{
	"home", "similar", "shorts", "search", "subscriptions", "channel", "playlist", "external", "other", UnknownSource,
}

func bySource(ownerID uuid.UUID, views []view) []Source {
	groups := groupViews(ownerID, views, len(sourceOrder), func(v view) int {
		if v.Source == nil {
			return len(sourceOrder) - 1
		}
		return slices.Index(sourceOrder, *v.Source)
	})
	var result []Source
	for i, shown := range shownViews(groups) {
		if groups[i].views > 0 {
			result = append(result, Source{Name: sourceOrder[i], Views: shown})
		}
	}
	return result
}

// byWeekday returns the views from Monday to Sunday.
func byWeekday(ownerID uuid.UUID, views []view, zone *time.Location) []*int64 {
	return shownViews(groupViews(ownerID, views, 7, func(v view) int {
		return (int(v.CreatedAt.In(zone).Weekday()) + 6) % 7
	}))
}

// byHour returns the views of every hour of the clock.
func byHour(ownerID uuid.UUID, views []view, zone *time.Location) []*int64 {
	return shownViews(groupViews(ownerID, views, 24, func(v view) int {
		return v.CreatedAt.In(zone).Hour()
	}))
}

// newAndReturning counts the viewers who have and have not watched the channel before.
func newAndReturning(ownerID uuid.UUID, views []view, earlier []uuid.UUID) (first, returning *int64) {
	known := make(map[uuid.UUID]struct{}, len(earlier))
	for _, id := range earlier {
		known[id] = struct{}{}
	}
	isNew := func(v view) int {
		if _, ok := known[v.UserID]; ok {
			return 1
		}
		return 0
	}
	groups := groupViews(ownerID, views, 2, isNew)
	all := [2]map[uuid.UUID]struct{}{{}, {}}
	for _, v := range views {
		all[isNew(v)][v.UserID] = struct{}{}
	}
	hidden := tooSmall(groups)
	counts := [2]*int64{}
	for i := range counts {
		if n := int64(len(all[i])); !hidden[i] {
			counts[i] = &n
		}
	}
	return counts[0], counts[1]
}

// subscriptionLog has the changes of every user, the oldest first.
type subscriptionLog map[uuid.UUID][]statsdb.ListSubscriptionEventsRow

func newSubscriptionLog(events []statsdb.ListSubscriptionEventsRow) subscriptionLog {
	log := subscriptionLog{}
	for _, e := range events {
		log[e.UserID] = append(log[e.UserID], e)
	}
	return log
}

// isSubscribed tells whether the user was subscribed at the moment.
func (l subscriptionLog) isSubscribed(userID uuid.UUID, at time.Time) bool {
	is := false
	for _, e := range l[userID] {
		if e.CreatedAt.After(at) {
			break
		}
		is = e.HasJoined
	}
	return is
}

// subscriberShare is the part of the views that came from subscribers.
func subscriberShare(ownerID uuid.UUID, views []view, log subscriptionLog) *float64 {
	if len(views) == 0 {
		return nil
	}
	groups := groupViews(ownerID, views, 2, func(v view) int {
		if log.isSubscribed(v.UserID, v.CreatedAt) {
			return 1
		}
		return 0
	})
	shown := shownViews(groups)[1]
	if shown == nil {
		return nil
	}
	share := float64(*shown) / float64(len(views))
	return &share
}

// subscriptionDelay is how long after a view a subscription belongs to it.
const subscriptionDelay = 24 * time.Hour

// subscribedAfter counts the subscriptions that followed a view, by video. The last view
// before the subscription gets it. The views are sorted by time.
func subscribedAfter(views []view, log subscriptionLog) map[uuid.UUID]int64 {
	byUser := map[uuid.UUID][]view{}
	for _, v := range views {
		if _, ok := log[v.UserID]; ok {
			byUser[v.UserID] = append(byUser[v.UserID], v)
		}
	}
	counts := map[uuid.UUID]int64{}
	for userID, watched := range byUser {
		for _, e := range log[userID] {
			i := sort.Search(len(watched), func(i int) bool { return watched[i].CreatedAt.After(e.CreatedAt) })
			if e.HasJoined && i > 0 && e.CreatedAt.Sub(watched[i-1].CreatedAt) < subscriptionDelay {
				counts[watched[i-1].VideoID]++
			}
		}
	}
	return counts
}

// byFormat compares ordinary and short videos.
func byFormat(ownerID uuid.UUID, views []view) (regular, short Format) {
	formatOf := func(v view) int {
		if v.IsShort {
			return 1
		}
		return 0
	}
	hidden := tooSmall(groupViews(ownerID, views, 2, formatOf))
	var sums [2]watching
	for _, v := range views {
		sums[formatOf(v)].add(v)
	}
	var formats [2]Format
	for i := range formats {
		formats[i].Views = sums[i].views
		if !hidden[i] {
			formats[i].Watching = sums[i].result()
		}
	}
	return formats[0], formats[1]
}

// byVideo returns the table of the videos in the order of the given list.
func byVideo(ownerID uuid.UUID, videos []statsdb.ListVideosRow, views []view, log subscriptionLog) []VideoRow {
	// A video that lost its date of publication still has its views in the sums.
	places := make(map[uuid.UUID]int, len(videos))
	for i, v := range videos {
		places[v.ID] = i
	}
	views = slices.DeleteFunc(slices.Clone(views), func(v view) bool {
		_, ok := places[v.VideoID]
		return !ok
	})
	placeOf := func(v view) int { return places[v.VideoID] }
	hidden := tooSmall(groupViews(ownerID, views, len(videos), placeOf))
	sums := make([]watching, len(videos))
	for _, v := range views {
		sums[placeOf(v)].add(v)
	}
	subscribed := subscribedAfter(views, log)

	rows := make([]VideoRow, 0, len(videos))
	for i, v := range videos {
		row := VideoRow{
			ID: v.ID, Title: v.Title, IsShort: v.IsShort, PublishedAt: v.PublishedAt,
			Views: sums[i].views, Likes: v.Likes, Comments: v.Comments,
		}
		if !hidden[i] {
			row.Watching = sums[i].result()
			n := subscribed[v.ID]
			row.NewSubscribers = &n
		}
		rows = append(rows, row)
	}
	return rows
}

// topOf returns the videos with the most views. The newer one wins a draw, as in rows.
func topOf(rows []VideoRow) []TopVideo {
	rows = slices.DeleteFunc(slices.Clone(rows), func(r VideoRow) bool { return r.Views == 0 })
	slices.SortStableFunc(rows, func(a, b VideoRow) int { return int(b.Views - a.Views) })
	var top []TopVideo
	for _, r := range rows[:min(len(rows), topVideos)] {
		top = append(top, TopVideo{ID: r.ID, Title: r.Title, Views: r.Views})
	}
	return top
}

// curveMarks returns the positions of the curve: the start, the end and steps
// that are never shorter than the pause between two events of the player.
func curveMarks(durationMs int32) []int32 {
	if durationMs <= 0 {
		return nil
	}
	step := int32(eventStepMs)
	for durationMs/step > maxCurveSteps {
		step += eventStepMs
	}
	var marks []int32
	for mark := int32(0); mark < durationMs; mark += step {
		marks = append(marks, mark)
	}
	return append(marks, durationMs)
}

// curve returns the share of views that reached every mark. The other videos have other
// lengths, so their views are compared at the same part of the video.
func curve(durationMs int32, own, others []view, hasOthers bool) []Point {
	var points []Point
	for _, mark := range curveMarks(durationMs) {
		part := float64(mark) / float64(durationMs)
		point := Point{PositionMs: mark, Share: reachedShare(own, part)}
		if hasOthers {
			share := reachedShare(others, part)
			point.ChannelShare = &share
		}
		points = append(points, point)
	}
	return points
}

func reachedShare(views []view, part float64) float64 {
	reached := 0
	for _, v := range views {
		if float64(v.ReachedMs)/float64(v.DurationMs) >= part {
			reached++
		}
	}
	return float64(reached) / float64(len(views))
}

// searches returns what the viewers typed to find the video, the most frequent first.
// A text that only a few people typed may be about them, so it is not here at all.
func searches(ownerID uuid.UUID, views []view) []Search {
	groups := map[string]*audience{}
	for _, v := range views {
		if v.SearchQuery == nil {
			continue
		}
		if groups[*v.SearchQuery] == nil {
			groups[*v.SearchQuery] = newAudience(ownerID)
		}
		groups[*v.SearchQuery].add(v)
	}
	var result []Search
	for query, g := range groups {
		if len(g.people) >= minViewers {
			result = append(result, Search{Query: query, Views: g.views})
		}
	}
	slices.SortFunc(result, func(a, b Search) int {
		if a.Views != b.Views {
			return int(b.Views - a.Views)
		}
		if a.Query < b.Query {
			return -1
		}
		return 1
	})
	return result[:min(len(result), maxSearches)]
}

// firstViews compares the start of a video, which is the first row, with the others.
func firstViews(rows []statsdb.CountFirstViewsRow, age time.Duration) (day, week *Start) {
	if len(rows) == 0 {
		return nil, nil
	}
	day = &Start{Views: rows[0].DayViews, IsOver: age >= 24*time.Hour, Compared: len(rows) - 1}
	week = &Start{Views: rows[0].WeekViews, IsOver: age >= 7*24*time.Hour, Compared: len(rows) - 1}
	if len(rows) > 1 {
		var days, weeks int64
		for _, r := range rows[1:] {
			days += r.DayViews
			weeks += r.WeekViews
		}
		n := float64(len(rows) - 1)
		usualDay, usualWeek := float64(days)/n, float64(weeks)/n
		day.Usual, week.Usual = &usualDay, &usualWeek
	}
	return day, week
}
