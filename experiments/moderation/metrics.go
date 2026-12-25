package main

import (
	"math"
	"math/rand/v2"
	"slices"
)

// judged is a text with its label and the verdict of the service.
type judged struct {
	example
	answer
}

// counts are the numbers behind all metrics. A violation is found when the text
// is not published at once: the verdict is review or reject.
type counts struct {
	violations, clean          int
	found, falseAlarms         int
	reviewed, rejectedClean    int
	reviewedClean, rejectedBad int
}

func count(items []judged) counts {
	var c counts
	for _, i := range items {
		stopped := i.verdict != allow
		if i.verdict == review {
			c.reviewed++
		}
		if i.violation {
			c.violations++
			if stopped {
				c.found++
			}
			if i.verdict == reject {
				c.rejectedBad++
			}
			continue
		}
		c.clean++
		if stopped {
			c.falseAlarms++
		}
		if i.verdict == reject {
			c.rejectedClean++
		}
		if i.verdict == review {
			c.reviewedClean++
		}
	}
	return c
}

func (c counts) f1() float64 {
	return ratio(2*c.found, c.violations+c.found+c.falseAlarms)
}

func ratio(part, whole int) float64 {
	if whole == 0 {
		return math.NaN()
	}
	return float64(part) / float64(whole)
}

const z95 = 1.959964

// wilson returns the 95 % confidence interval of a share.
func wilson(part, whole int) (low, high float64) {
	if whole == 0 {
		return math.NaN(), math.NaN()
	}
	n, p := float64(whole), ratio(part, whole)
	center := (p + z95*z95/(2*n)) / (1 + z95*z95/n)
	half := z95 / (1 + z95*z95/n) * math.Sqrt(p*(1-p)/n+z95*z95/(4*n*n))
	return max(center-half, 0), min(center+half, 1)
}

// bootstrapF1 returns the 95 % interval of F1, which is not a share and has no
// simple formula.
func bootstrapF1(items []judged) (low, high float64) {
	const resamples = 2000
	random := rand.New(rand.NewPCG(42, 0)) // #nosec G404 -- the result must repeat
	values := make([]float64, 0, resamples)
	sample := make([]judged, len(items))
	for range resamples {
		for i := range sample {
			sample[i] = items[random.IntN(len(items))]
		}
		if f1 := count(sample).f1(); !math.IsNaN(f1) {
			values = append(values, f1)
		}
	}
	if len(values) == 0 {
		return math.NaN(), math.NaN()
	}
	slices.Sort(values)
	return percentile(values, 2.5), percentile(values, 97.5)
}

// percentile takes the nearest rank of sorted values.
func percentile(sorted []float64, p float64) float64 {
	rank := int(math.Ceil(p / 100 * float64(len(sorted))))
	return sorted[max(rank, 1)-1]
}

// judge repeats the decision of the service for other thresholds of the model.
func judge(a answer, rules map[string]string, reviewAt, rejectAt float64) string {
	verdict := allow
	switch {
	case a.confidence >= rejectAt:
		verdict = reject
	case a.confidence >= reviewAt:
		verdict = review
	}
	for _, r := range a.rules {
		if rules[r] == reject {
			return reject
		}
		if verdict == allow {
			verdict = review
		}
	}
	return verdict
}
