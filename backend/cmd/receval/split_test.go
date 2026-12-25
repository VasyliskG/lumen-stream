package main

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/VasyliskG/lumen-stream/backend/internal/recommendation"
)

func TestSplit(t *testing.T) {
	ratings := []rating{
		{item: 9, time: 90, positive: false}, // rated after the boundary: still a candidate
		{item: 8, time: 80, positive: true},  // the last fifth
		{item: 1, time: 10, positive: true},
		{item: 7, time: 70, positive: false}, // low, but known before the boundary
		{item: 2, time: 20, positive: true},
		{item: 4, time: 40, positive: true},
		{item: 3, time: 30, positive: false},
		{item: 5, time: 50, positive: true},
	}
	s := &split{}
	s.add(1, ratings)
	s.add(2, []rating{{item: 1, time: 5, positive: true}, {item: 2, time: 6, positive: false}})

	wantTrain := []recommendation.Event{
		{Item: 1, Time: 10}, {Item: 2, Time: 20}, {Item: 4, Time: 40}, {Item: 5, Time: 50}, {User: 1, Item: 1, Time: 5},
	}
	if !slices.Equal(s.train, wantTrain) {
		t.Errorf("train = %v, want %v", s.train, wantTrain)
	}
	if len(s.cases) != 1 {
		t.Fatalf("%d test cases, want 1", len(s.cases))
	}
	got := s.cases[0]
	if want := []int32{1, 2, 3, 4, 5, 7}; !slices.Equal(got.query.Seen, want) {
		t.Errorf("seen = %v, want %v", got.query.Seen, want)
	}
	if want := []int32{1, 2, 4, 5}; !slices.Equal(got.query.Liked, want) {
		t.Errorf("liked = %v, want %v", got.query.Liked, want)
	}
	if want := []int32{8}; !slices.Equal(got.relevant, want) {
		t.Errorf("relevant = %v, want %v", got.relevant, want)
	}
	if got.query.Now != 70 {
		t.Errorf("now = %d, want the last moment before the test, 70", got.query.Now)
	}
	want := splitStats{Ratings: 10, Users: 2, EvaluatedUsers: 1, DroppedUsers: 1, TrainPositive: 5, TestPositive: 1}
	if s.stats != want {
		t.Errorf("stats = %+v, want %+v", s.stats, want)
	}
}

// The choice of parameters must not see anything from the test.
func TestValidationHidesTheTest(t *testing.T) {
	random := rand.New(rand.NewPCG(7, 8))
	for user := range int64(300) {
		var ratings []rating
		for item := range int32(random.IntN(80) + 1) {
			ratings = append(ratings, rating{item: item, time: random.Int64N(8), positive: random.IntN(3) > 0})
		}
		whole, inner := &split{}, &split{validation: true}
		whole.add(user, slices.Clone(ratings))
		inner.add(user, ratings)

		var known, used []int32
		for _, event := range whole.train {
			known = append(known, event.Item)
		}
		for _, event := range inner.train {
			used = append(used, event.Item)
		}
		for _, test := range inner.cases {
			used = append(used, test.relevant...)
			for _, item := range test.query.Seen {
				if _, found := slices.BinarySearch(whole.cases[0].query.Seen, item); !found {
					t.Fatalf("user %d: item %d is seen only in the validation", user, item)
				}
			}
		}
		slices.Sort(known)
		slices.Sort(used)
		if !slices.Equal(known, used) {
			t.Fatalf("user %d: the validation has %v, the training part is %v", user, used, known)
		}
	}
}

// The times have many equal values, as in MovieLens.
func TestTrainIsNeverLaterThanTest(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	for user := range int64(500) {
		times, positives := map[int32]int64{}, 0
		var ratings []rating
		for item := range int32(random.IntN(60) + 1) {
			r := rating{item: item, time: random.Int64N(8), positive: random.IntN(3) > 0}
			times[item] = r.time
			if r.positive {
				positives++
			}
			ratings = append(ratings, r)
		}
		s, shuffled := &split{}, &split{}
		other := slices.Clone(ratings)
		random.Shuffle(len(other), func(i, j int) { other[i], other[j] = other[j], other[i] })
		s.add(user, ratings)
		shuffled.add(user, other)

		if positives < minPositives {
			if len(s.cases) != 0 || len(s.train) != positives {
				t.Fatalf("user %d with %d positives: %+v", user, positives, s.stats)
			}
			continue
		}
		test := s.cases[0]
		if len(test.relevant) != positives/5 || len(s.train)+len(test.relevant) != positives {
			t.Fatalf("user %d: %d train and %d test of %d", user, len(s.train), len(test.relevant), positives)
		}
		for _, relevant := range test.relevant {
			for _, event := range s.train {
				if event.Time > times[relevant] {
					t.Fatalf("user %d: train has time %d, test has %d", user, event.Time, times[relevant])
				}
			}
			for _, seen := range test.query.Seen {
				if times[seen] > times[relevant] || seen == relevant {
					t.Fatalf("user %d: seen item %d is not before test item %d", user, seen, relevant)
				}
			}
			if test.query.Now > times[relevant] {
				t.Fatalf("user %d: now is later than the test", user)
			}
		}
		if !slices.Equal(s.train, shuffled.train) || !slices.Equal(test.relevant, shuffled.cases[0].relevant) {
			t.Fatalf("user %d: the split depends on the order of the lines", user)
		}
	}
}

func TestMix(t *testing.T) {
	// The first output of the reference SplitMix64 with the seed 0.
	if got := mix(0, 0); got != 0xe220a8397b1dcdaf {
		t.Errorf("mix(0, 0) = %#x", got)
	}
}
