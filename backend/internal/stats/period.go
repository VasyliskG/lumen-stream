package stats

import (
	"slices"
	"time"

	"github.com/VasyliskG/lumen-stream/backend/internal/validation"
)

// lengths are the periods that an author can choose, in days.
var lengths = []int{7, 28, 90}

// Period is a number of days that ends now. A day starts at midnight in the
// time zone of the author.
type Period struct {
	days int
	now  time.Time // in the zone of the author
}

// NewPeriod returns the last days, today included, in a zone like Europe/Kyiv.
func NewPeriod(now time.Time, days int, zone string) (Period, error) {
	var c validation.Checker
	if !slices.Contains(lengths, days) {
		c.Fail("days", "must be 7, 28 or 90")
	}
	location, err := time.LoadLocation(zone)
	// Go also knows two names that say nothing about the author.
	if err != nil || zone == "" || zone == "Local" {
		c.Fail("timezone", "must be a name from the IANA time zone database")
	}
	if err := c.Err(); err != nil {
		return Period{}, err
	}
	return Period{days: days, now: now.In(location)}, nil
}

// starts returns the first moment of every day.
func (p Period) starts() []time.Time {
	year, month, day := p.now.Date()
	starts := make([]time.Time, p.days)
	for i := range starts {
		starts[i] = time.Date(year, month, day-p.days+1+i, 0, 0, 0, 0, p.now.Location())
	}
	return starts
}

// dates returns the names of the days.
func (p Period) dates() []string {
	year, month, day := p.now.Date()
	dates := make([]string, p.days)
	for i := range dates {
		dates[i] = time.Date(year, month, day-p.days+1+i, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
	}
	return dates
}

// window is a part of time: since is inside, until is not.
type window struct {
	since, until time.Time
}

func (p Period) current() window {
	return window{since: p.starts()[0], until: p.now}
}

// previous is the same number of days before. It ends at the same time of the
// day, because today is not over and would lose to a full day.
func (p Period) previous() window {
	w := p.current()
	return window{since: w.since.AddDate(0, 0, -p.days), until: w.until.AddDate(0, 0, -p.days)}
}
