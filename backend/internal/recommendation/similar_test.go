package recommendation

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// watched makes the events of users, one list of items per user.
func watched(users ...[]int32) []Event {
	var events []Event
	for user, items := range users {
		for i, item := range items {
			events = append(events, Event{User: int32(user), Item: item, Time: int64(i)})
		}
	}
	return events
}

func numbers(neighbours []Neighbour) []int32 {
	found := []int32{}
	for _, n := range neighbours {
		found = append(found, n.Item)
	}
	return found
}

func TestSimilarByHand(t *testing.T) {
	// Item 0 has users 0-3, item 1 users 0-2, item 2 users 0 and 1, item 3 only user 0.
	events := watched([]int32{0, 1, 2, 3}, []int32{0, 1, 2}, []int32{0, 1}, []int32{0})
	p := Parameters{Neighbours: 10, Shrinkage: 1, UserLimit: 100}
	got := Similar(events, make([][]int32, 5), p, 2)
	want := []Neighbour{
		{Item: 1, Score: float32(3 / math.Sqrt(12) * 3 / 4)},
		{Item: 2, Score: float32(2 / math.Sqrt(8) * 2 / 3)},
	}
	if !slices.Equal(got[0], want) {
		t.Errorf("neighbours of 0 = %v, want %v", got[0], want)
	}
	if len(got[3]) != 0 {
		t.Errorf("one common user is not enough, got %v", got[3])
	}

	// Items 3 and 4 share one of three features, items 0 and 4 share both.
	features := [][]int32{{0, 1}, nil, nil, {1, 2}, {0, 1}}
	p.ContentWeight = 0.25
	got = Similar(events, features, p, 2)
	if want := []Neighbour{{Item: 0, Score: 0.25}, {Item: 3, Score: float32(0.25 / 3)}}; !slices.Equal(got[4], want) {
		t.Errorf("neighbours of 4 = %v, want %v", got[4], want)
	}
	if want := []int32{1, 2, 4, 3}; !slices.Equal(numbers(got[0]), want) {
		t.Errorf("neighbours of 0 with content = %v, want %v", got[0], want)
	}
	if want := float32(0.75 * 3 / math.Sqrt(12) * 3 / 4); got[0][0].Score != want {
		t.Errorf("score = %v, want %v", got[0][0].Score, want)
	}
}

func TestSimilarEqualScores(t *testing.T) {
	// All items have the same feature. Item 3 has more users than the others.
	features := [][]int32{{0}, {0}, {0}, {0}, {0}}
	p := Parameters{Neighbours: 3, ContentWeight: 1, UserLimit: 100}
	got := Similar(watched([]int32{3}, []int32{3}), features, p, 1)
	if want := []int32{3, 1, 2}; !slices.Equal(numbers(got[0]), want) {
		t.Errorf("neighbours = %v, want %v", numbers(got[0]), want)
	}
}

func TestSimilarUserLimit(t *testing.T) {
	// The last two items of both users are 2 and 3, the others do not count.
	events := watched([]int32{0, 1, 2, 3}, []int32{0, 1, 3, 2})
	got := Similar(events, make([][]int32, 4), Parameters{Neighbours: 5, UserLimit: 2}, 1)
	if len(got[0]) != 0 || len(got[1]) != 0 || !slices.Equal(got[2], []Neighbour{{Item: 3, Score: 1}}) {
		t.Errorf("neighbours = %v", got)
	}
}

func TestSimilarDoesNotDependOnThreadsAndOrder(t *testing.T) {
	random := rand.New(rand.NewPCG(5, 6))
	const items = 150
	var events []Event
	features := make([][]int32, items)
	for item := range int32(items) {
		for user := range int32(80) {
			if random.IntN(int(item)/10+2) == 0 {
				events = append(events, Event{User: user, Item: item, Time: random.Int64N(20)})
			}
		}
		for feature := range int32(6) {
			if random.IntN(3) == 0 {
				features[item] = append(features[item], feature)
			}
		}
	}
	p := Parameters{Neighbours: 7, Shrinkage: 3, ContentWeight: 0.2, UserLimit: 25}
	want := Similar(events, features, p, 1)
	all := p
	all.Neighbours = items
	complete := Similar(events, features, all, 1)
	random.Shuffle(len(events), func(i, j int) { events[i], events[j] = events[j], events[i] })
	got := Similar(events, features, p, 5)
	for item := range want {
		if !slices.Equal(got[item], want[item]) {
			t.Fatalf("item %d: %v and %v", item, got[item], want[item])
		}
		if !slices.Equal(complete[item][:len(want[item])], want[item]) {
			t.Fatalf("item %d: a short list %v is not the start of the full one", item, want[item])
		}
	}
}

func TestItemBased(t *testing.T) {
	neighbours := [][]Neighbour{
		0: {{Item: 2, Score: 0.5}, {Item: 3, Score: 0.4}, {Item: 1, Score: 0.3}},
		1: {{Item: 3, Score: 0.4}, {Item: 0, Score: 0.3}},
		5: nil,
	}
	r := NewItemBased(neighbours, NewRecentPopular([]Event{{Item: 4}, {Item: 4}, {Item: 3}}, 6))
	for _, test := range []struct {
		name  string
		query Query
		k     int
		want  []int32
	}{
		{"similarities are added, popular items fill the rest", Query{Liked: []int32{0, 1}, Seen: []int32{0, 1}}, 4, []int32{3, 2, 4, 5}},
		{"seen items are skipped", Query{Liked: []int32{0, 1}, Seen: []int32{0, 1, 3}}, 1, []int32{2}},
		{"nothing liked", Query{Seen: []int32{4}}, 2, []int32{3, 0}},
	} {
		// The second call must not see the sums of the first one.
		for range 2 {
			if got := r.Recommend(test.query, test.k); !slices.Equal(got, test.want) {
				t.Errorf("%s: got %v, want %v", test.name, got, test.want)
			}
		}
	}
}
