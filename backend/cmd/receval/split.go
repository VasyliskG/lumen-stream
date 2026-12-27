package main

import (
	"cmp"
	"maps"
	"slices"

	"github.com/VasyliskG/lumen-stream/backend/internal/recommendation"
)

const (
	// One of testShare positive interactions goes to the test, rounded down.
	testShare = 5
	// minPositives is the smallest number that gives at least one test item.
	minPositives = testShare

	secondsPerDay = 24 * 60 * 60
)

// split divides the ratings. Methods get only train and one query at a time;
// both are separate copies, so no slice of theirs leads to the test.
type split struct {
	// validation hides the test completely and splits what is left once more by
	// the same rule. Parameters are chosen on this second split.
	validation bool
	// date is a common boundary for all users in Unix seconds. Without it every
	// user has an own one.
	date int64
	// newFilms marks the films whose positives the methods must not know, by
	// item. Without it there are none.
	newFilms []bool

	train []recommendation.Event
	cases []testCase
	stats splitStats
}

// testCase is one user of the evaluation.
type testCase struct {
	query recommendation.Query
	// relevant has the positive items after the boundary, in ascending order.
	relevant []int32
}

type splitStats struct {
	Ratings        int `json:"ratings"`
	Users          int `json:"users"`
	EvaluatedUsers int `json:"evaluatedUsers"`
	// DroppedUsers have too few positive interactions to be evaluated. The ones
	// before the boundary stay in the training part.
	DroppedUsers  int `json:"droppedUsers"`
	TrainPositive int `json:"trainPositives"`
	TestPositive  int `json:"testPositives"`
	// NewPositive are the positives of new films that the training part lost.
	NewPositive int `json:"-"`
	// TiedUsers have the last item before the boundary and the first one after
	// it at the same second, so the order of these two is not known.
	TiedUsers int `json:"usersWithTieAtBoundary"`
}

// add splits the ratings of one user and changes their order.
func (s *split) add(user int64, ratings []rating) {
	sortByTime(user, ratings)
	if s.validation {
		ratings = ratings[:boundaryOf(ratings)]
	}
	number := int32(s.stats.Users) //nolint:gosec // the set has far fewer users than 2^31
	s.stats.Users++
	s.stats.Ratings += len(ratings)
	boundary, evaluated := s.boundary(ratings)
	before, after := ratings[:boundary], ratings[boundary:]

	for _, r := range before {
		switch {
		case !r.positive:
		case s.isNew(r.item):
			s.stats.NewPositive++
		default:
			s.train = append(s.train, recommendation.Event{User: number, Item: r.item, Time: r.time})
			s.stats.TrainPositive++
		}
	}
	if !evaluated {
		s.stats.DroppedUsers++
		return
	}
	s.stats.EvaluatedUsers++
	if before[len(before)-1].time == after[0].time {
		s.stats.TiedUsers++
	}
	// The method must not learn when the test of the user begins, so the moment
	// of the request is the last thing known about the user before it. A common
	// date tells nothing about one user.
	now := before[len(before)-1].time
	if s.date != 0 {
		now = s.date
	}
	test := testCase{query: recommendation.Query{
		Now:  now,
		Seen: make([]int32, 0, len(before)),
	}}
	for _, r := range before {
		// A new film that the user has already rated is still not recommended.
		test.query.Seen = append(test.query.Seen, r.item)
		if r.positive && !s.isNew(r.item) {
			test.query.Liked = append(test.query.Liked, r.item)
		}
	}
	for _, r := range after {
		if r.positive {
			test.relevant = append(test.relevant, r.item)
		}
	}
	s.stats.TestPositive += len(test.relevant)
	slices.Sort(test.query.Seen)
	slices.Sort(test.query.Liked)
	slices.Sort(test.relevant)
	s.cases = append(s.cases, test)
}

func (s *split) isNew(item int32) bool {
	return s.newFilms != nil && s.newFilms[item]
}

// boundary returns the index of the first rating of the test and whether the
// user can be evaluated.
func (s *split) boundary(ratings []rating) (index int, evaluated bool) {
	if s.date == 0 {
		index = boundaryOf(ratings)
		return index, index < len(ratings)
	}
	known, later := 0, 0
	for _, r := range ratings {
		switch {
		case r.time < s.date:
			index++
			if r.positive {
				known++
			}
		case r.positive:
			later++
		}
	}
	// The same smallest history as with own boundaries.
	return index, known >= minPositives-minPositives/testShare && later > 0
}

// dayCounter finds the common date.
type dayCounter map[int64]int

func (c dayCounter) add(_ int64, ratings []rating) {
	for _, r := range ratings {
		if r.positive {
			c[r.time/secondsPerDay]++
		}
	}
}

// date returns the first midnight (UTC) that leaves at most a fifth of all
// positive ratings for the test.
func (c dayCounter) date() int64 {
	total, after := 0, 0
	for _, count := range c {
		total += count
	}
	days := slices.Sorted(maps.Keys(c))
	for i := len(days) - 1; i >= 0; i-- {
		after += c[days[i]]
		if after > total/testShare {
			return (days[i] + 1) * secondsPerDay
		}
	}
	return 0
}

// boundaryOf returns where the last fifth of the positive ratings begins, or the
// end for a user with too few of them.
func boundaryOf(ratings []rating) int {
	positives := 0
	for _, r := range ratings {
		if r.positive {
			positives++
		}
	}
	if positives < minPositives {
		return len(ratings)
	}
	return position(ratings, positives-positives/testShare)
}

// position returns the index of the n-th positive rating, counting from 0.
func position(ratings []rating, n int) int {
	for i, r := range ratings {
		if !r.positive {
			continue
		}
		if n == 0 {
			return i
		}
		n--
	}
	return len(ratings)
}

// sortByTime orders equal times by a hash. The order of the file would not do:
// it goes by movie number, so newer movies would get into the test more often.
func sortByTime(user int64, ratings []rating) {
	slices.SortFunc(ratings, func(a, b rating) int {
		if a.time != b.time {
			return cmp.Compare(a.time, b.time)
		}
		return cmp.Or(cmp.Compare(mix(user, a.item), mix(user, b.item)), cmp.Compare(a.item, b.item))
	})
}

// mix is the finalizer of SplitMix64. It is written here because the result
// must not change with a version of Go.
func mix(user int64, item int32) uint64 {
	x := uint64(user)<<32 | uint64(item) //nolint:gosec // only the bits matter
	x += 0x9e3779b97f4a7c15
	x = (x ^ x>>30) * 0xbf58476d1ce4e5b9
	x = (x ^ x>>27) * 0x94d049bb133111eb
	return x ^ x>>31
}
