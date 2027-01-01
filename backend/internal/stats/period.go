package stats

import (
	"slices"
	"time"

	"github.com/VasyliskG/lumen-stream/backend/internal/validation"
)

// lengths are the periods that an author can choose, in days.
var lengths = []int{7, 28, 90}

// maxDays is the longest own period. Every day is a part of the answer.
const maxDays = 3660

// Period is a number of whole days. A day starts at midnight in the time zone of
// the author. The last day may not be over yet.
type Period struct {
	first time.Time // midnight of the first day, in the zone of the author
	days  int
	until time.Time
	// isAll means that the period starts with the channel or the video, see from.
	isAll bool
}

// NewPeriod returns the last days, today included, in a zone like Europe/Kyiv.
func NewPeriod(now time.Time, days int, zone string) (Period, error) {
	var c validation.Checker
	if !slices.Contains(lengths, days) {
		c.Fail("days", "must be 7, 28 or 90")
	}
	location := checkZone(&c, zone)
	if err := c.Err(); err != nil {
		return Period{}, err
	}
	now = now.In(location)
	return Period{first: midnight(now, 1-days), days: days, until: now}, nil
}

// NewAllTime returns the period from the very beginning until now.
func NewAllTime(now time.Time, zone string) (Period, error) {
	var c validation.Checker
	location := checkZone(&c, zone)
	if err := c.Err(); err != nil {
		return Period{}, err
	}
	return Period{until: now.In(location), isAll: true}, nil
}

// NewRange returns the days between two dates like 2026-12-25, both included.
func NewRange(now time.Time, from, to, zone string) (Period, error) {
	var c validation.Checker
	location := checkZone(&c, zone)
	first, err := time.Parse(time.DateOnly, from)
	if err != nil {
		c.Fail("from", "must be a date like 2026-12-25")
	}
	last, err := time.Parse(time.DateOnly, to)
	if err != nil {
		c.Fail("to", "must be a date like 2026-12-25")
	}
	if err := c.Err(); err != nil {
		return Period{}, err
	}
	now = now.In(location)
	days := daysBetween(first, last) + 1
	switch {
	case days < 1:
		c.Fail("to", "must not be before from")
	case to > now.Format(time.DateOnly):
		c.Fail("to", "must not be in the future")
	case days > maxDays:
		c.Fail("from", "must be at most ten years before to")
	}
	if err := c.Err(); err != nil {
		return Period{}, err
	}
	year, month, day := first.Date()
	p := Period{first: time.Date(year, month, day, 0, 0, 0, 0, location), days: days}
	p.until = midnight(p.first, days)
	if p.until.After(now) {
		p.until = now
	}
	return p, nil
}

func checkZone(c *validation.Checker, zone string) *time.Location {
	location, err := time.LoadLocation(zone)
	// Go also knows two names that say nothing about the author.
	if err != nil || zone == "" || zone == "Local" {
		c.Fail("timezone", "must be a name from the IANA time zone database")
	}
	return location
}

// midnight returns the first moment of the day that is some days after t.
func midnight(t time.Time, days int) time.Time {
	year, month, day := t.Date()
	return time.Date(year, month, day+days, 0, 0, 0, 0, t.Location())
}

// daysBetween counts days of the calendar, also when one of them had 23 hours.
func daysBetween(a, b time.Time) int {
	date := func(t time.Time) time.Time {
		year, month, day := t.Date()
		return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	}
	return int(date(b).Sub(date(a)) / (24 * time.Hour))
}

// from gives the period of all time its first day. Other periods stay the same.
func (p Period) from(beginning time.Time) Period {
	if p.isAll {
		p.first = midnight(beginning.In(p.until.Location()), 0)
		p.days = daysBetween(p.first, p.until) + 1
	}
	return p
}

// starts returns the first moment of every day.
func (p Period) starts() []time.Time {
	starts := make([]time.Time, p.days)
	for i := range starts {
		starts[i] = midnight(p.first, i)
	}
	return starts
}

// dates returns the names of the days.
func (p Period) dates() []string {
	year, month, day := p.first.Date()
	dates := make([]string, p.days)
	for i := range dates {
		dates[i] = time.Date(year, month, day+i, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
	}
	return dates
}

// window is a part of time: since is inside, until is not.
type window struct {
	since, until time.Time
}

func (p Period) current() window {
	return window{since: p.first, until: p.until}
}

// previous is the same number of days before. It ends at the same time of the
// day, because today is not over and would lose to a full day.
func (p Period) previous() window {
	return window{since: p.first.AddDate(0, 0, -p.days), until: p.until.AddDate(0, 0, -p.days)}
}
