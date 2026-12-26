package main

import (
	"math"
	"math/rand/v2"
	"slices"
)

const (
	cutoff        = 10
	resamples     = 1000
	bootstrapSeed = 30
)

// scores are the metrics of one user or their means.
type scores struct {
	precision, recall, ndcg float64
}

// interval is a mean over users with its 95 % confidence interval.
type interval struct {
	Mean float64 `json:"mean"`
	Low  float64 `json:"low"`
	High float64 `json:"high"`
}

// score compares recommendations with the relevant items, which are in
// ascending order and never empty.
func score(recommended, relevant []int32) scores {
	hits, gain, ideal := 0, 0.0, 0.0
	for i, item := range recommended {
		if _, found := slices.BinarySearch(relevant, item); found {
			hits++
			gain += discount(i)
		}
	}
	for i := range min(len(relevant), cutoff) {
		ideal += discount(i)
	}
	return scores{
		// A short list is not an excuse: the empty places are misses.
		precision: float64(hits) / cutoff,
		recall:    float64(hits) / float64(len(relevant)),
		ndcg:      gain / ideal,
	}
}

// discount is the weight of a place, the first place is 0.
func discount(place int) float64 {
	return 1 / math.Log2(float64(place+2))
}

// diversity is the mean of 1 - the Jaccard index of genres over the pairs of the
// list. A film without genres says nothing, so its pairs do not count. Without
// any pairs the result is not a number.
func diversity(list []int32, genres [][]int32) float64 {
	sum, pairs := 0.0, 0
	for i, a := range list {
		for _, b := range list[:i] {
			if len(genres[a]) == 0 || len(genres[b]) == 0 {
				continue
			}
			common := 0
			for _, genre := range genres[a] {
				if slices.Contains(genres[b], genre) {
					common++
				}
			}
			sum += 1 - float64(common)/float64(len(genres[a])+len(genres[b])-common)
			pairs++
		}
	}
	return sum / float64(pairs)
}

// bootstrap draws users with replacement and takes the 2.5th and the 97.5th
// percentile of the means. Every resample has its own generator, so the result
// does not depend on the number of threads.
func bootstrap(users []scores, threads int) (precision, recall, ndcg interval) {
	means := make([]scores, resamples)
	parallel(resamples, threads, func(i int) {
		random := rand.New(rand.NewPCG(bootstrapSeed, uint64(i))) //nolint:gosec // statistics must be repeatable
		means[i] = mean(len(users), func(int) scores { return users[random.IntN(len(users))] })
	})
	total := mean(len(users), func(i int) scores { return users[i] })
	summarize := func(metric func(scores) float64) interval {
		values := make([]float64, resamples)
		for i, m := range means {
			values[i] = metric(m)
		}
		slices.Sort(values)
		tail := resamples / 40
		return interval{Mean: metric(total), Low: values[tail-1], High: values[resamples-tail-1]}
	}
	return summarize(func(s scores) float64 { return s.precision }),
		summarize(func(s scores) float64 { return s.recall }),
		summarize(func(s scores) float64 { return s.ndcg })
}

func mean(n int, user func(i int) scores) scores {
	var sum scores
	for i := range n {
		s := user(i)
		sum.precision += s.precision
		sum.recall += s.recall
		sum.ndcg += s.ndcg
	}
	return scores{sum.precision / float64(n), sum.recall / float64(n), sum.ndcg / float64(n)}
}
