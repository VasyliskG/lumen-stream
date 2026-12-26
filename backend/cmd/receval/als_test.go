package main

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/VasyliskG/lumen-stream/backend/internal/recommendation"
)

func noProgress(int, float64) {}

// When every user liked every item, the best x*y is the same for all pairs. With
// s = x*y and c = 1 + weight the loss is c*n*m*(1-s)^2 + 2*regularization*sqrt(n*m)*s,
// so s = 1 - regularization / (c * sqrt(n*m)).
func TestALSFindsTheKnownMinimum(t *testing.T) {
	const users, items = 9, 4
	var events []recommendation.Event
	for user := range int32(users) {
		for item := range int32(items) {
			events = append(events, recommendation.Event{User: user, Item: item})
		}
	}
	p := alsParameters{Factors: 3, Regularization: 6, Weight: 4, Steps: 200, Seed: 1}
	m := newALS(training{events: events, genres: make([][]int32, items)}, p, 2, noProgress)
	viewer := make([]float64, p.Factors)
	newSolver(p).solve(viewer, m.items, m.gram, []int32{0, 1, 2, 3})
	for item := range int32(items) {
		if got, want := dot(viewer, m.items.row(item)), 1-6/(5*6.0); math.Abs(got-want) > 1e-9 {
			t.Errorf("item %d: x*y = %.12f, want %.12f", item, got, want)
		}
	}
}

// The other way is the formula of the paper as it is written: the full matrix of
// weights, missing interactions too, and elimination by Gauss and Jordan.
func TestSolveAgainstTheFullFormula(t *testing.T) {
	random := rand.New(rand.NewPCG(5, 6))
	for _, factors := range []int{1, 2, 5, 8} {
		for _, liked := range [][]int32{{3}, {0, 2, 4, 6}, {1, 2, 3, 5, 7, 8, 11}} {
			p := alsParameters{Factors: factors, Regularization: 0.7, Weight: 3}
			fixed := newVectors(12, factors)
			for i := range fixed.data {
				fixed.data[i] = random.Float64() - 0.5
			}
			got := make([]float64, factors)
			newSolver(p).solve(got, fixed, gram(fixed, 2), liked)

			system := make([][]float64, factors)
			for i := range system {
				system[i] = make([]float64, factors+1)
				system[i][i] = p.Regularization
				for item := range int32(12) {
					confidence, preference := 1.0, 0.0
					if slices.Contains(liked, item) {
						confidence, preference = 1+p.Weight, 1
					}
					y := fixed.row(item)
					for j := range factors {
						system[i][j] += y[i] * confidence * y[j]
					}
					system[i][factors] += y[i] * confidence * preference
				}
			}
			for i, want := range eliminate(system) {
				if math.Abs(got[i]-want) > 1e-10 {
					t.Errorf("%d factors, liked %v: x[%d] = %v, want %v", factors, liked, i, got[i], want)
				}
			}
		}
	}
}

func eliminate(system [][]float64) []float64 {
	for i := range system {
		for r := range system {
			if r != i {
				factor := system[r][i] / system[i][i]
				for c := range system[r] {
					system[r][c] -= factor * system[i][c]
				}
			}
		}
	}
	result := make([]float64, len(system))
	for i := range system {
		result[i] = system[i][len(system)] / system[i][i]
	}
	return result
}

func randomEvents(users, items int32) []recommendation.Event {
	random := rand.New(rand.NewPCG(9, 10))
	var events []recommendation.Event
	for user := range users {
		for item := range items {
			// Two groups of users with different tastes and some noise.
			if user%2 == item%2 && random.IntN(3) > 0 || random.IntN(10) == 0 {
				events = append(events, recommendation.Event{User: user, Item: item, Time: random.Int64N(1000)})
			}
		}
	}
	return events
}

func TestLossGoesDownAndIsRight(t *testing.T) {
	events := randomEvents(60, 25)
	usersOf, itemsOf := groupEvents(events, 25)
	p := alsParameters{Factors: 6, Regularization: 0.5, Weight: 8, Steps: 15, Seed: 2}
	var losses []float64
	newALS(training{events: events, genres: make([][]int32, 25)}, p, 3, func(_ int, l float64) { losses = append(losses, l) })
	if len(losses) != p.Steps {
		t.Fatalf("%d losses, want %d", len(losses), p.Steps)
	}
	for i := 1; i < len(losses); i++ {
		if losses[i] > losses[i-1] {
			t.Errorf("step %d: the loss grew from %v to %v", i+1, losses[i-1], losses[i])
		}
	}

	random := rand.New(rand.NewPCG(1, 1))
	users, items := newVectors(60, p.Factors), newVectors(25, p.Factors)
	for _, v := range []vectors{users, items} {
		for i := range v.data {
			v.data[i] = random.Float64() - 0.5
		}
	}
	full := func() float64 {
		want := 0.0
		for user := range int32(60) {
			for item := range int32(25) {
				confidence, preference := 1.0, 0.0
				if slices.Contains(itemsOf[user], item) {
					confidence, preference = 1+p.Weight, 1
				}
				want += confidence * math.Pow(preference-dot(users.row(user), items.row(item)), 2)
			}
		}
		return want + p.Regularization*(dot(users.data, users.data)+dot(items.data, items.data))
	}
	fast := func() float64 {
		return loss(users, items, gram(users, 2), gram(items, 2), itemsOf, p, 2)
	}
	before := full()
	if got := fast(); math.Abs(got-before) > 1e-8 {
		t.Errorf("loss = %v, the sum over all pairs is %v", got, before)
	}
	// Each half of a step must lower it, not only the whole one.
	solveAll(users, items, gram(items, 2), itemsOf, p, 2)
	afterUsers := full()
	solveAll(items, users, gram(users, 2), usersOf, p, 2)
	if afterItems := full(); afterUsers >= before || afterItems >= afterUsers {
		t.Errorf("the loss goes %v, %v, %v", before, afterUsers, afterItems)
	}
}

func TestALSDoesNotDependOnThreads(t *testing.T) {
	// More users than one block of the gram matrix has.
	data := training{events: randomEvents(9000, 30), genres: make([][]int32, 30)}
	p := alsParameters{Factors: 5, Regularization: 1, Weight: 5, Steps: 3, Seed: 3}
	one, many := newALS(data, p, 1, noProgress), newALS(data, p, 7, noProgress)
	if !slices.Equal(one.items.data, many.items.data) {
		t.Error("the vectors depend on the number of threads")
	}
	p.Seed++
	if slices.Equal(one.items.data, newALS(data, p, 1, noProgress).items.data) {
		t.Error("the seed changes nothing")
	}
}

func TestALSRecommend(t *testing.T) {
	events := randomEvents(60, 24)
	// Item 24 has no interactions, item 25 has them only from a user with no
	// other interests.
	events = append(events, recommendation.Event{User: 60, Item: 25})
	m := newALS(training{events: events, genres: make([][]int32, 26)},
		alsParameters{Factors: 4, Regularization: 1, Weight: 5, Steps: 10, Seed: 1}, 2, noProgress)

	// The viewer is new: the training has no such user.
	even := m.Recommend(recommendation.Query{Seen: []int32{0, 2, 4, 5}, Liked: []int32{0, 2, 4}}, 5)
	if len(even) != 5 {
		t.Fatalf("%d items, want 5", len(even))
	}
	for i, item := range even {
		if item%2 != 0 || item <= 4 || slices.Contains(even[:i], item) {
			t.Errorf("the lover of even items got %v", even)
		}
	}
	popular := recommendation.NewRecentPopular(events, 26)
	guest := recommendation.Query{Seen: []int32{1}}
	if got, want := m.Recommend(guest, 5), popular.Recommend(guest, 5); !slices.Equal(got, want) {
		t.Errorf("a viewer without likes got %v, want popular %v", got, want)
	}
	// There are fewer items with a positive score than places.
	all := m.Recommend(recommendation.Query{Seen: []int32{0}, Liked: []int32{0}}, 25)
	slices.Sort(all)
	if len(all) != 25 || len(slices.Compact(all)) != 25 {
		t.Errorf("the empty places are not filled: %v", all)
	}
}

// The search stops early, so it is compared with the scores of all items.
func TestBestLosesNothing(t *testing.T) {
	const items = 300
	m := newALS(training{events: randomEvents(200, items), genres: make([][]int32, items)},
		alsParameters{Factors: 8, Regularization: 2, Weight: 5, Steps: 3, Seed: 4}, 4, noProgress)
	random := rand.New(rand.NewPCG(11, 12))
	for range 200 {
		viewer := make([]float64, 8)
		for i := range viewer {
			viewer[i] = random.Float64() - 0.5
		}
		var seen []int32
		var want []scored
		for item := range int32(items) {
			if random.IntN(4) == 0 {
				seen = append(seen, item)
			} else if score := dot(viewer, m.items.row(item)); score > 0 {
				want = append(want, scored{item, score})
			}
		}
		slices.SortFunc(want, compareScored)
		if got := m.best(viewer, seen, 10); !slices.Equal(got, want[:min(len(want), 10)]) {
			t.Fatalf("got %v, want %v", got, want[:min(len(want), 10)])
		}
	}
}
