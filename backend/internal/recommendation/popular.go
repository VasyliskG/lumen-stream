// Package recommendation has the algorithms that choose videos for a viewer.
//
// The offline evaluation in cmd/receval runs the same code as the platform.
// Items are numbers from 0 to the size of the catalog, the caller maps them to
// its own identifiers. A recommender is safe for parallel use.
package recommendation

import (
	"cmp"
	"slices"
	"sync"
)

const (
	secondsPerDay = 24 * 60 * 60
	// recentDays was chosen before the first evaluation and not tuned on it.
	recentDays = 30
)

// Event is one positive interaction of a user with an item. Time is in Unix
// seconds. A user has at most one event for an item.
type Event struct {
	Item int32
	User int32
	Time int64
}

// Query describes the viewer who needs recommendations.
type Query struct {
	// Now is the moment of the request in Unix seconds.
	Now int64
	// Seen has the items that must not be recommended, in ascending order.
	Seen []int32
	// Liked has the items with a positive interaction, in ascending order.
	Liked []int32
}

// Popular recommends the items with the most positive interactions.
type Popular struct {
	ranking []int32
}

// NewPopular counts the events. A catalog has items from 0 to items-1.
func NewPopular(events []Event, items int) *Popular {
	counts := make([]int32, items)
	for _, event := range events {
		counts[event.Item]++
	}
	ranking := make([]int32, items)
	for item := range ranking {
		ranking[item] = int32(item) //nolint:gosec // items are int32 by definition
	}
	sortByCount(ranking, counts)
	return &Popular{ranking: ranking}
}

// Recommend returns at most k items, the best first.
func (p *Popular) Recommend(query Query, k int) []int32 {
	return pick(make([]int32, 0, k), p.ranking, query.Seen, k)
}

// RecentPopular recommends what was popular in the 30 full days before the day
// of the request. When this is not enough, it adds items popular of all time.
type RecentPopular struct {
	allTime  *Popular
	items    int
	firstDay int64
	// byDay has the items of all events in the order of days, the events of
	// day d are byDay[dayStart[d]:dayStart[d+1]], where 0 is firstDay.
	byDay    []int32
	dayStart []int
	rankings []dayRanking
}

// dayRanking is made at the first request for this day.
type dayRanking struct {
	once  sync.Once
	items []int32
}

// NewRecentPopular groups the events by day. A catalog has items from 0 to items-1.
func NewRecentPopular(events []Event, items int) *RecentPopular {
	r := &RecentPopular{allTime: NewPopular(events, items), items: items}
	if len(events) == 0 {
		return r
	}
	first, last := events[0].Time/secondsPerDay, events[0].Time/secondsPerDay
	for _, event := range events {
		first = min(first, event.Time/secondsPerDay)
		last = max(last, event.Time/secondsPerDay)
	}
	days := int(last - first + 1)
	r.firstDay = first
	r.dayStart = make([]int, days+1)
	for _, event := range events {
		r.dayStart[event.Time/secondsPerDay-first+1]++
	}
	for day := range days {
		r.dayStart[day+1] += r.dayStart[day]
	}
	next := slices.Clone(r.dayStart)
	r.byDay = make([]int32, len(events))
	for _, event := range events {
		day := event.Time/secondsPerDay - first
		r.byDay[next[day]] = event.Item
		next[day]++
	}
	// Later requests have no events in their window.
	r.rankings = make([]dayRanking, days+recentDays)
	return r
}

// Recommend returns at most k items, the best first.
func (r *RecentPopular) Recommend(query Query, k int) []int32 {
	return r.fill(make([]int32, 0, k), query, k)
}

// fill adds popular items to the picked ones, up to k in total.
func (r *RecentPopular) fill(picked []int32, query Query, k int) []int32 {
	picked = pick(picked, r.recent(query.Now/secondsPerDay-r.firstDay), query.Seen, k)
	return pick(picked, r.allTime.ranking, query.Seen, k)
}

// recent ranks the items of the window before the given day.
func (r *RecentPopular) recent(day int64) []int32 {
	if day < 0 || day >= int64(len(r.rankings)) {
		return nil
	}
	ranking := &r.rankings[day]
	ranking.once.Do(func() {
		days := int64(len(r.dayStart) - 1)
		from, to := r.dayStart[max(day-recentDays, 0)], r.dayStart[min(day, days)]
		counts := make([]int32, r.items)
		for _, item := range r.byDay[from:to] {
			if counts[item] == 0 {
				ranking.items = append(ranking.items, item)
			}
			counts[item]++
		}
		sortByCount(ranking.items, counts)
	})
	return ranking.items
}

// sortByCount puts the largest counts first. Equal ones go by number, so the
// result does not depend on the order of the events.
func sortByCount(items, counts []int32) {
	slices.SortFunc(items, func(a, b int32) int {
		return cmp.Or(cmp.Compare(counts[b], counts[a]), cmp.Compare(a, b))
	})
}

// pick adds items of the ranking that are neither seen nor picked, up to k in total.
func pick(picked, ranking, seen []int32, k int) []int32 {
	for _, item := range ranking {
		if len(picked) >= k {
			break
		}
		if _, found := slices.BinarySearch(seen, item); !found && !slices.Contains(picked, item) {
			picked = append(picked, item)
		}
	}
	return picked
}
