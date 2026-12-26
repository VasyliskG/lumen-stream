package main

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/VasyliskG/lumen-stream/backend/internal/recommendation"
)

// method is what the evaluation needs from an algorithm. Recommend is called
// from several goroutines.
type method interface {
	Recommend(query recommendation.Query, k int) []int32
}

// training is everything that a method may learn from.
type training struct {
	events []recommendation.Event
	genres [][]int32 // of every item of the catalog
}

const (
	methodItemBased = "item-based"
	methodContent   = "item-based-content"
	methodALS       = "als"
)

// settings has the parameters of all methods; each one takes its own.
type settings struct {
	similarity recommendation.Parameters
	als        alsParameters
	threads    int
	// progress gets the loss after every step of ALS.
	progress func(step int, loss float64)
}

// methods build an algorithm from the training part only.
var methods = map[string]func(t training, s settings) method{
	"popular": func(t training, _ settings) method {
		return recommendation.NewPopular(t.events, len(t.genres))
	},
	"popular-recent": func(t training, _ settings) method {
		return recommendation.NewRecentPopular(t.events, len(t.genres))
	},
	methodItemBased: func(t training, s settings) method {
		s.similarity.ContentWeight = 0
		return newItemBased(t, s)
	},
	methodContent: newItemBased,
	methodALS: func(t training, s settings) method {
		return newALS(t, s.als, s.threads, s.progress)
	},
}

func newItemBased(t training, s settings) method {
	return recommendation.NewItemBased(
		recommendation.Similar(t.events, t.genres, s.similarity, s.threads),
		recommendation.NewRecentPopular(t.events, len(t.genres)))
}

// smallHistory is the largest number of known positive interactions of a user
// in the separate group.
const smallHistory = 10

type metrics struct {
	Precision interval `json:"precision"`
	Recall    interval `json:"recall"`
	NDCG      interval `json:"ndcg"`
	// Coverage is the share of the catalog that at least one user got.
	Coverage         float64 `json:"catalogCoverage"`
	RecommendedItems int     `json:"recommendedItems"`
	// Diversity is how different the genres inside one list are, the mean over
	// users: 0 for equal genres, 1 for nothing in common.
	Diversity float64 `json:"genreDiversity"`
	// SmallHistory is only about the users with few known positive interactions.
	SmallHistory *groupMetrics `json:"smallHistory,omitempty"`
}

type groupMetrics struct {
	MaxPositives int      `json:"maxKnownPositives"`
	Users        int      `json:"users"`
	Precision    interval `json:"precision"`
	Recall       interval `json:"recall"`
	NDCG         interval `json:"ndcg"`
}

// evaluate also returns the scores of every user, in the order of the cases.
func evaluate(m method, cases []testCase, genres [][]int32, threads int) (metrics, []scores, error) {
	if len(cases) == 0 {
		return metrics{}, nil, errors.New("no user has enough positive interactions")
	}
	items := len(genres)
	diversities := make([]float64, len(cases))
	users := make([]scores, len(cases))
	errs := make([]error, len(cases))
	recommended := make([]atomic.Bool, items)
	parallel(len(cases), threads, func(i int) {
		// The method gets a copy: a change of the list would hide its mistake
		// from the check below.
		query := cases[i].query
		query.Seen, query.Liked = slices.Clone(query.Seen), slices.Clone(query.Liked)
		list := m.Recommend(query, cutoff)
		if errs[i] = check(list, cases[i].query.Seen, items); errs[i] != nil {
			return
		}
		for _, item := range list {
			recommended[item].Store(true)
		}
		users[i] = score(list, cases[i].relevant)
		diversities[i] = diversity(list, genres)
	})
	for i, err := range errs {
		if err != nil {
			return metrics{}, nil, fmt.Errorf("test case %d: %w", i, err)
		}
	}

	var result metrics
	result.Precision, result.Recall, result.NDCG = bootstrap(users, threads)
	result.SmallHistory = smallHistoryMetrics(users, cases, threads)
	// A list has no diversity when fewer than two of its films have genres.
	lists := 0
	for _, value := range diversities {
		if !math.IsNaN(value) {
			result.Diversity += value
			lists++
		}
	}
	result.Diversity /= float64(max(lists, 1))
	for i := range recommended {
		if recommended[i].Load() {
			result.RecommendedItems++
		}
	}
	result.Coverage = float64(result.RecommendedItems) / float64(items)
	return result, users, nil
}

func smallHistoryMetrics(users []scores, cases []testCase, threads int) *groupMetrics {
	var few []scores
	for i, user := range users {
		if len(cases[i].query.Liked) <= smallHistory {
			few = append(few, user)
		}
	}
	if len(few) == 0 {
		return nil
	}
	group := &groupMetrics{MaxPositives: smallHistory, Users: len(few)}
	group.Precision, group.Recall, group.NDCG = bootstrap(few, threads)
	return group
}

// difference is a method minus another one on the same users. An interval
// without zero means that the difference is not a chance in the choice of users.
type difference struct {
	Baseline     string        `json:"baseline"`
	Precision    interval      `json:"precision"`
	Recall       interval      `json:"recall"`
	NDCG         interval      `json:"ndcg"`
	SmallHistory *groupMetrics `json:"smallHistory,omitempty"`
}

func compare(users, baseline []scores, name string, cases []testCase, threads int) difference {
	paired := make([]scores, len(users))
	for i, user := range users {
		other := baseline[i]
		paired[i] = scores{user.precision - other.precision, user.recall - other.recall, user.ndcg - other.ndcg}
	}
	d := difference{Baseline: name, SmallHistory: smallHistoryMetrics(paired, cases, threads)}
	d.Precision, d.Recall, d.NDCG = bootstrap(paired, threads)
	return d
}

// answerTimes measures single requests one after another: the evaluation runs
// many at once, and they slow each other down.
func answerTimes(m method, cases []testCase) (median, slow time.Duration) {
	const requests = 1000
	times := make([]time.Duration, 0, requests)
	for i := range min(requests, len(cases)) {
		query := cases[i*len(cases)/min(requests, len(cases))].query
		start := time.Now()
		m.Recommend(query, cutoff)
		times = append(times, time.Since(start))
	}
	slices.Sort(times)
	return times[len(times)/2], times[len(times)*99/100]
}

// check finds lists that would make the metrics wrong: a repeated item, for
// example, would be a hit twice.
func check(list, seen []int32, items int) error {
	if len(list) > cutoff {
		return fmt.Errorf("%d recommendations instead of %d", len(list), cutoff)
	}
	for i, item := range list {
		if item < 0 || int(item) >= items {
			return fmt.Errorf("item %d is not in the catalog", item)
		}
		if slices.Contains(list[:i], item) {
			return fmt.Errorf("item %d is recommended twice", item)
		}
		if _, found := slices.BinarySearch(seen, item); found {
			return fmt.Errorf("item %d is already seen", item)
		}
	}
	return nil
}

// parallel calls work for every number from 0 to n-1.
func parallel(n, threads int, work func(i int)) {
	var (
		next  atomic.Int64
		group sync.WaitGroup
	)
	for range threads {
		group.Go(func() {
			for i := int(next.Add(1)) - 1; i < n; i = int(next.Add(1)) - 1 {
				work(i)
			}
		})
	}
	group.Wait()
}
