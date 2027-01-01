package stats

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/VasyliskG/lumen-stream/backend/internal/stats/statsdb"
)

var owner = uuid.New()

// people returns different viewers; the same number is the same person.
var people = func() (ids [20]uuid.UUID) {
	for i := range ids {
		ids[i] = uuid.New()
	}
	return ids
}()

// group is an audience of the people with these numbers.
func group(numbers ...int) *audience {
	a := newAudience(owner)
	for _, n := range numbers {
		a.add(view{UserID: people[n]})
	}
	return a
}

func TestSmallGroupsStayHidden(t *testing.T) {
	ownerOnly := newAudience(owner)
	ownerOnly.add(view{UserID: owner})
	for _, tt := range []struct {
		name   string
		groups []*audience
		want   []bool
	}{
		{"all are large", []*audience{group(0, 1, 2, 3, 4), group(0, 1, 2, 3, 4, 5)}, []bool{false, false}},
		{"four people with many views", []*audience{group(0, 1, 2, 3, 0, 1, 2), group(4, 5, 6, 7, 8)}, []bool{true, true}},
		{"the next smallest hides a small one", []*audience{group(0), group(1, 2, 3, 4, 5), group(1, 2, 3, 4, 5, 6)}, []bool{true, true, false}},
		{"two small ones hide each other", []*audience{group(0, 1), group(2, 3, 4), group(5, 6, 7, 8, 9)}, []bool{true, true, false}},
		{"the same people do not hide each other", []*audience{group(0, 1, 2), group(0, 1, 2), group(5, 6, 7, 8, 9)}, []bool{true, true, true}},
		{"an empty group and the author tell about nobody", []*audience{group(), ownerOnly, group(0, 1, 2, 3, 4)}, []bool{false, false, false}},
		{"nothing to hide behind", []*audience{group(0, 1), group()}, []bool{true, false}},
	} {
		if got := tooSmall(tt.groups); !slices.Equal(got, tt.want) {
			t.Errorf("%s: hidden = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func kyiv(t *testing.T) *time.Location {
	t.Helper()
	zone, err := time.LoadLocation("Europe/Kyiv")
	if err != nil {
		t.Fatal(err)
	}
	return zone
}

// Five people watch at every given moment.
func crowdAt(moments ...time.Time) []view {
	var views []view
	for _, at := range moments {
		for _, id := range people[:5] {
			views = append(views, view{UserID: id, CreatedAt: at})
		}
	}
	return views
}

func wantViews(t *testing.T, name string, got []*int64, want map[int]int64) {
	t.Helper()
	for i, n := range got {
		if n == nil {
			t.Errorf("%s[%d] is hidden", name, i)
		} else if *n != want[i] {
			t.Errorf("%s[%d] = %d, want %d", name, i, *n, want[i])
		}
	}
}

func TestHoursFollowTheClock(t *testing.T) {
	zone := kyiv(t)
	views := crowdAt(
		// On 29 March 2026 the clock jumps from 02:59 to 04:00.
		time.Date(2026, 3, 29, 0, 59, 0, 0, time.UTC), // 02:59
		time.Date(2026, 3, 29, 1, 0, 0, 0, time.UTC),  // 04:00
		// On 25 October 2026 the hour from 03:00 comes twice.
		time.Date(2026, 10, 25, 0, 30, 0, 0, time.UTC), // 03:30, summer time
		time.Date(2026, 10, 25, 1, 30, 0, 0, time.UTC), // 03:30, winter time
		// Sunday in UTC, already Monday in Kyiv.
		time.Date(2026, 10, 25, 22, 0, 0, 0, time.UTC),
	)
	wantViews(t, "hours", byHour(owner, views, zone), map[int]int64{0: 5, 2: 5, 3: 10, 4: 5})
	wantViews(t, "weekdays", byWeekday(owner, views, zone), map[int]int64{0: 5, 6: 20})
}

func TestDaysOfAnOwnPeriod(t *testing.T) {
	zone := kyiv(t)
	now := time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)
	p, err := NewRange(now, "2026-10-24", "2026-10-26", "Europe/Kyiv")
	if err != nil {
		t.Fatal(err)
	}
	w := p.current()
	if want := time.Date(2026, 10, 23, 21, 0, 0, 0, time.UTC); !w.since.Equal(want) {
		t.Errorf("since = %v, want %v", w.since.UTC(), want)
	}
	// Three days and the hour that the clock repeats.
	if want := time.Date(2026, 10, 26, 22, 0, 0, 0, time.UTC); !w.until.Equal(want) {
		t.Errorf("until = %v, want %v", w.until.UTC(), want)
	}
	before := p.previous()
	if !before.since.Equal(time.Date(2026, 10, 21, 0, 0, 0, 0, zone)) || !before.until.Equal(w.since) {
		t.Errorf("previous = %v, want the three days before", before)
	}
	days := daily(p, []view{
		{CreatedAt: w.since},
		{CreatedAt: time.Date(2026, 10, 25, 0, 0, 0, 0, zone).Add(-time.Nanosecond)},
		{CreatedAt: time.Date(2026, 10, 25, 0, 0, 0, 0, zone).Add(24*time.Hour + 59*time.Minute)}, // the 25th hour
		{CreatedAt: w.until.Add(-time.Nanosecond)},
	})
	if want := []Day{{"2026-10-24", 2}, {"2026-10-25", 1}, {"2026-10-26", 1}}; !slices.Equal(days, want) {
		t.Errorf("daily = %v, want %v", days, want)
	}

	// Today is not over.
	if p, err = NewRange(now, "2026-11-05", "2026-11-05", "Europe/Kyiv"); err != nil || !p.current().until.Equal(now) {
		t.Errorf("today = %v, %v, want a period until now", p, err)
	}
	for _, dates := range [][2]string{
		{"2026-11-05", "2026-11-06"}, {"2026-11-05", "2026-11-04"}, {"2016-01-01", "2026-11-05"},
		{"", "2026-11-05"}, {"2026-11-05", ""}, {"5.11.2026", "2026-11-05"}, {"2026-02-30", "2026-11-05"},
	} {
		if _, err := NewRange(now, dates[0], dates[1], "Europe/Kyiv"); err == nil {
			t.Errorf("NewRange(%q, %q) is allowed", dates[0], dates[1])
		}
	}
}

func TestAllTimeStartsWithTheChannel(t *testing.T) {
	p, err := NewAllTime(time.Date(2026, 4, 2, 9, 0, 0, 0, time.UTC), "Europe/Kyiv")
	if err != nil {
		t.Fatal(err)
	}
	// 23:30 in UTC is the next day in Kyiv, and one of the days has 23 hours.
	p = p.from(time.Date(2026, 3, 27, 23, 30, 0, 0, time.UTC))
	if dates := p.dates(); len(dates) != 6 || dates[0] != "2026-03-28" || dates[5] != "2026-04-02" {
		t.Errorf("dates = %v, want 28 March to 2 April", dates)
	}
}

func TestSubscriptionsAfterViews(t *testing.T) {
	first, second := uuid.New(), uuid.New()
	start := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	at := func(hours float64) time.Time { return start.Add(time.Duration(hours * float64(time.Hour))) }
	change := func(person int, hours float64, hasJoined bool) statsdb.ListSubscriptionEventsRow {
		return statsdb.ListSubscriptionEventsRow{UserID: people[person], CreatedAt: at(hours), HasJoined: hasJoined}
	}
	views := []view{
		{UserID: people[0], VideoID: first, CreatedAt: at(0)},
		{UserID: people[1], VideoID: first, CreatedAt: at(0)},
		{UserID: people[2], VideoID: first, CreatedAt: at(0)},
		{UserID: people[0], VideoID: second, CreatedAt: at(2)},
	}
	log := newSubscriptionLog([]statsdb.ListSubscriptionEventsRow{
		change(3, -5, true), // has watched nothing
		change(2, -1, true), // before the view
		change(0, 3, true),  // the second video was the last one
		change(0, 4, false), // leaving is not a subscription
		change(1, 24, true), // a day later
	})
	got := subscribedAfter(views, log)
	if got[first] != 0 || got[second] != 1 {
		t.Errorf("subscriptions = %d and %d, want 0 and 1", got[first], got[second])
	}
	for _, tt := range []struct {
		person int
		hours  float64
		want   bool
	}{{0, 2, false}, {0, 3.5, true}, {0, 5, false}, {2, 0, true}, {4, 0, false}} {
		if got := log.isSubscribed(people[tt.person], at(tt.hours)); got != tt.want {
			t.Errorf("person %d at %v h: subscribed = %v, want %v", tt.person, tt.hours, got, tt.want)
		}
	}
}

func TestSearchesNeedFivePeople(t *testing.T) {
	var views []view
	search := func(query string, ids ...uuid.UUID) {
		for _, id := range ids {
			views = append(views, view{UserID: id, SearchQuery: &query})
		}
	}
	search("говерла", people[:5]...)
	search("карпати", people[:6]...)
	search("мій сусід", people[0], people[1], people[2], people[3], people[0], people[1])
	search("з автором", people[0], people[1], people[2], people[3], owner)
	views = append(views, view{UserID: people[7]})
	if got, want := searches(owner, views), []Search{{"карпати", 6}, {"говерла", 5}}; !slices.Equal(got, want) {
		t.Errorf("searches = %v, want %v", got, want)
	}
}
