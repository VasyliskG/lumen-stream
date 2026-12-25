package recommendation

import (
	"cmp"
	"math"
	"slices"
	"sync"
	"sync/atomic"
)

// minCommon is the smallest number of common users that counts. One user is
// chance, and a list made from one user would show what this person watches.
const minCommon = 2

// Parameters of the similarity of items.
type Parameters struct {
	// Neighbours is how many similar items every item keeps.
	Neighbours int `json:"neighbours"`
	// Shrinkage lowers the similarity that few common users support.
	Shrinkage float64 `json:"shrinkage"`
	// ContentWeight is the share of common features in the similarity, from 0
	// to 1. The rest is the share of common users.
	ContentWeight float64 `json:"contentWeight"`
	// UserLimit is how many latest events of one user count. The work grows
	// with the square of this number.
	UserLimit int `json:"userLimit"`
}

// DefaultParameters were chosen on MovieLens before the test, see
// experiments/recommendations/README.md.
var DefaultParameters = Parameters{Neighbours: 800, Shrinkage: 0, ContentWeight: 0.05, UserLimit: 500}

// Neighbour is an item similar to another one.
type Neighbour struct {
	Item  int32
	Score float32
}

// Similar finds the neighbours of every item, the most similar first. The
// features of an item are different numbers from 0, for example its tags; the
// length of features is the size of the catalog. The number of threads does not
// change the result.
func Similar(events []Event, features [][]int32, p Parameters, threads int) [][]Neighbour {
	items := len(features)
	users := groupByUser(events, p.UserLimit)
	usersOf := invert(users, items)
	var itemsWith [][]int32
	if p.ContentWeight > 0 {
		itemsWith = invert(features, 0)
	}

	result := make([][]Neighbour, items)
	var (
		next  atomic.Int64
		group sync.WaitGroup
	)
	for range threads {
		group.Go(func() {
			common, shared := newCounter(items), newCounter(items)
			for item := int(next.Add(1)) - 1; item < items; item = int(next.Add(1)) - 1 {
				for _, user := range usersOf[item] {
					common.add(users[user])
				}
				if p.ContentWeight > 0 {
					for _, feature := range features[item] {
						shared.add(itemsWith[feature])
					}
				}
				best := newTop(p.Neighbours)
				consider := func(other int32) {
					if int(other) == item {
						return
					}
					score := (1-p.ContentWeight)*commonUsers(common.of[other], len(usersOf[item]), len(usersOf[other]), p.Shrinkage) +
						p.ContentWeight*commonFeatures(shared.of[other], len(features[item]), len(features[other]))
					if score > 0 {
						best.add(candidate{item: other, score: float32(score), popularity: len(usersOf[other])})
					}
				}
				for _, other := range common.touched {
					consider(other)
				}
				for _, other := range shared.touched {
					if common.of[other] == 0 {
						consider(other)
					}
				}
				found := best.sorted()
				result[item] = make([]Neighbour, len(found))
				for i, c := range found {
					result[item][i] = Neighbour{Item: c.item, Score: c.score}
				}
				common.reset()
				shared.reset()
			}
		})
	}
	group.Wait()
	return result
}

// commonUsers is the cosine of two items as sets of users, multiplied by
// common / (common + shrinkage).
func commonUsers(common int32, a, b int, shrinkage float64) float64 {
	if common < minCommon {
		return 0
	}
	n := float64(common)
	return n / math.Sqrt(float64(a)*float64(b)) * n / (n + shrinkage)
}

// commonFeatures is the Jaccard index: common features / all features of both.
func commonFeatures(shared int32, a, b int) float64 {
	if shared == 0 {
		return 0
	}
	return float64(shared) / float64(a+b-int(shared))
}

// groupByUser returns the items of every user, at most limit of the latest.
func groupByUser(events []Event, limit int) [][]int32 {
	sorted := slices.Clone(events)
	slices.SortFunc(sorted, func(a, b Event) int {
		return cmp.Or(cmp.Compare(a.User, b.User), cmp.Compare(b.Time, a.Time), cmp.Compare(a.Item, b.Item))
	})
	all := make([]int32, 0, len(sorted))
	var users [][]int32
	for start := 0; start < len(sorted); {
		end := start
		first := len(all)
		for ; end < len(sorted) && sorted[end].User == sorted[start].User; end++ {
			if end-start < limit {
				all = append(all, sorted[end].Item)
			}
		}
		users = append(users, all[first:])
		start = end
	}
	return users
}

// invert turns "values of every row" into "rows of every value". The result has
// at least size values.
func invert(rows [][]int32, size int) [][]int32 {
	counts := make([]int, size)
	total := 0
	for _, row := range rows {
		for _, value := range row {
			for int(value) >= len(counts) {
				counts = append(counts, 0)
			}
			counts[value]++
			total++
		}
	}
	all := make([]int32, total)
	result := make([][]int32, len(counts))
	start := 0
	for value, count := range counts {
		result[value] = all[start : start : start+count]
		start += count
	}
	for i, row := range rows {
		for _, value := range row {
			result[value] = append(result[value], int32(i)) //nolint:gosec // rows are items or users, both int32
		}
	}
	return result
}

// counter counts items and remembers which ones to clear.
type counter struct {
	of      []int32
	touched []int32
}

func newCounter(items int) *counter {
	return &counter{of: make([]int32, items)}
}

func (c *counter) add(items []int32) {
	for _, item := range items {
		if c.of[item] == 0 {
			c.touched = append(c.touched, item)
		}
		c.of[item]++
	}
}

func (c *counter) reset() {
	for _, item := range c.touched {
		c.of[item] = 0
	}
	c.touched = c.touched[:0]
}

type candidate struct {
	item       int32
	score      float32
	popularity int
}

// compareCandidates puts the best first. No two items are equal, so the result
// does not depend on the order in which they come.
func compareCandidates(a, b candidate) int {
	return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(b.popularity, a.popularity), cmp.Compare(a.item, b.item))
}

// top keeps the best candidates. It sorts only when it has twice as many as
// needed, because most candidates are worse than the last one that stays.
type top struct {
	size  int
	items []candidate
	full  bool
	worst candidate
}

func newTop(size int) *top {
	return &top{size: size, items: make([]candidate, 0, 2*size)}
}

func (t *top) add(c candidate) {
	if t.full && compareCandidates(c, t.worst) > 0 {
		return
	}
	t.items = append(t.items, c)
	if len(t.items) == 2*t.size {
		t.items = t.sorted()
		t.full, t.worst = true, t.items[t.size-1]
	}
}

func (t *top) sorted() []candidate {
	slices.SortFunc(t.items, compareCandidates)
	return t.items[:min(len(t.items), t.size)]
}
