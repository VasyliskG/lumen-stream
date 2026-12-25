package stats

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/VasyliskG/lumen-stream/backend/internal/validation"
)

func TestPeriodFollowsTheZone(t *testing.T) {
	// It is already Monday in Kyiv, and the clocks went back the day before.
	now := time.Date(2026, 10, 25, 22, 30, 0, 0, time.UTC)
	p, err := NewPeriod(now, 7, "Europe/Kyiv")
	if err != nil {
		t.Fatal(err)
	}
	dates := p.dates()
	if len(dates) != 7 || dates[0] != "2026-10-20" || dates[6] != "2026-10-26" {
		t.Errorf("dates = %v", dates)
	}
	starts := p.starts()
	for i, want := range map[int]time.Time{
		0: time.Date(2026, 10, 19, 21, 0, 0, 0, time.UTC),
		5: time.Date(2026, 10, 24, 21, 0, 0, 0, time.UTC),
		6: time.Date(2026, 10, 25, 22, 0, 0, 0, time.UTC), // after 25 hours
	} {
		if !starts[i].Equal(want) {
			t.Errorf("starts[%d] = %v, want %v", i, starts[i].UTC(), want)
		}
	}
	// 00:30 of the same day a week earlier, still in summer time.
	previous := p.previous()
	if want := time.Date(2026, 10, 18, 21, 30, 0, 0, time.UTC); !previous.until.Equal(want) {
		t.Errorf("previous.until = %v, want %v", previous.until.UTC(), want)
	}
	if want := time.Date(2026, 10, 12, 21, 0, 0, 0, time.UTC); !previous.since.Equal(want) {
		t.Errorf("previous.since = %v, want %v", previous.since.UTC(), want)
	}
}

func TestPeriodRefusesOtherValues(t *testing.T) {
	for _, tt := range []struct {
		days  int
		zone  string
		field string
	}{
		{30, "Europe/Kyiv", "days"},
		{7, "", "timezone"},
		{7, "Local", "timezone"},
		{7, "Europe/Atlantis", "timezone"},
	} {
		_, err := NewPeriod(time.Now(), tt.days, tt.zone)
		var invalid *validation.Error
		if !errors.As(err, &invalid) || len(invalid.Fields) != 1 || invalid.Fields[tt.field] == "" {
			t.Errorf("NewPeriod(%d, %q) = %v, want an error about %s", tt.days, tt.zone, err, tt.field)
		}
	}
}

func TestCurveMarks(t *testing.T) {
	for _, tt := range []struct {
		durationMs int32
		want       []int32
	}{
		{0, nil},
		{4_000, []int32{0, 4_000}},
		{20_000, []int32{0, 10_000, 20_000}},
		{25_500, []int32{0, 10_000, 20_000, 25_500}},
	} {
		if got := curveMarks(tt.durationMs); !slices.Equal(got, tt.want) {
			t.Errorf("curveMarks(%d) = %v, want %v", tt.durationMs, got, tt.want)
		}
	}
	marks := curveMarks(15 * 60_000)
	if marks[1] != 30_000 || len(marks) != 31 {
		t.Errorf("a long video has %d marks with the step %d", len(marks), marks[1])
	}
}
