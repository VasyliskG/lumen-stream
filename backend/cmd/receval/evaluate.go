package main

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"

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
)

// methods build an algorithm from the training part only.
var methods = map[string]func(t training, p recommendation.Parameters, threads int) method{
	"popular": func(t training, _ recommendation.Parameters, _ int) method {
		return recommendation.NewPopular(t.events, len(t.genres))
	},
	"popular-recent": func(t training, _ recommendation.Parameters, _ int) method {
		return recommendation.NewRecentPopular(t.events, len(t.genres))
	},
	methodItemBased: newItemBased,
	methodContent:   newItemBased,
}

func newItemBased(t training, p recommendation.Parameters, threads int) method {
	return recommendation.NewItemBased(
		recommendation.Similar(t.events, t.genres, p, threads),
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

func evaluate(m method, cases []testCase, items, threads int) (metrics, error) {
	if len(cases) == 0 {
		return metrics{}, errors.New("no user has enough positive interactions")
	}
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
	})
	for i, err := range errs {
		if err != nil {
			return metrics{}, fmt.Errorf("test case %d: %w", i, err)
		}
	}

	var result metrics
	result.Precision, result.Recall, result.NDCG = bootstrap(users, threads)
	var few []scores
	for i, user := range users {
		if len(cases[i].query.Liked) <= smallHistory {
			few = append(few, user)
		}
	}
	if len(few) > 0 {
		result.SmallHistory = &groupMetrics{MaxPositives: smallHistory, Users: len(few)}
		result.SmallHistory.Precision, result.SmallHistory.Recall, result.SmallHistory.NDCG = bootstrap(few, threads)
	}
	for i := range recommended {
		if recommended[i].Load() {
			result.RecommendedItems++
		}
	}
	result.Coverage = float64(result.RecommendedItems) / float64(items)
	return result, nil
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
