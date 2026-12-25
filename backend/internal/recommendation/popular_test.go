package recommendation

import (
	"slices"
	"testing"
)

const day = secondsPerDay

func TestPopular(t *testing.T) {
	events := []Event{{Item: 3}, {Item: 1}, {Item: 3}, {Item: 2}, {Item: 1}, {Item: 3}, {Item: 0}}
	p := NewPopular(events, 5)
	for _, test := range []struct {
		name string
		seen []int32
		k    int
		want []int32
	}{
		{"equal counts go by number, items without events are last", nil, 5, []int32{3, 1, 0, 2, 4}},
		{"only k items", nil, 2, []int32{3, 1}},
		{"seen items give their place to the next ones", []int32{1, 3}, 2, []int32{0, 2}},
		{"the catalog is exhausted", []int32{0, 1, 2, 3}, 3, []int32{4}},
	} {
		if got := p.Recommend(Query{Seen: test.seen}, test.k); !slices.Equal(got, test.want) {
			t.Errorf("%s: got %v, want %v", test.name, got, test.want)
		}
	}
}

func TestRecentPopular(t *testing.T) {
	// Item 0 was popular long ago, item 1 on day 100, item 2 on day 129.
	events := []Event{
		{Item: 2, Time: 129*day + 5},
		{Item: 0, Time: 10 * day}, {Item: 0, Time: 10 * day}, {Item: 0, Time: 11 * day},
		{Item: 1, Time: 100 * day}, {Item: 1, Time: 101*day - 1},
	}
	r := NewRecentPopular(events, 4)
	for _, test := range []struct {
		name string
		now  int64
		seen []int32
		want []int32
	}{
		{"before the first event", 5 * day, nil, []int32{0, 1, 2}},
		{"events of the same day do not count", 100*day + 10, nil, []int32{0, 1, 2}},
		{"the first day after", 101 * day, nil, []int32{1, 0, 2}},
		{"the last day of the window for item 1", 130 * day, nil, []int32{1, 2, 0}},
		{"item 1 left the window", 131 * day, nil, []int32{2, 0, 1}},
		{"the last day of the window for item 2", 159 * day, nil, []int32{2, 0, 1}},
		{"no recent events", 160 * day, nil, []int32{0, 1, 2}},
		{"long after the last event", 9999 * day, nil, []int32{0, 1, 2}},
		{"seen items are skipped", 130 * day, []int32{0, 1}, []int32{2, 3}},
	} {
		if got := r.Recommend(Query{Now: test.now, Seen: test.seen}, 3); !slices.Equal(got, test.want) {
			t.Errorf("%s: got %v, want %v", test.name, got, test.want)
		}
	}
	if got := NewRecentPopular(nil, 2).Recommend(Query{Now: day}, 3); !slices.Equal(got, []int32{0, 1}) {
		t.Errorf("without events: got %v", got)
	}
}
