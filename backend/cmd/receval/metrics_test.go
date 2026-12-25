package main

import (
	"math"
	"testing"
)

func TestScore(t *testing.T) {
	full := []int32{10, 11, 12, 13, 14, 15, 16, 17, 18, 19}
	for _, test := range []struct {
		name                  string
		recommended, relevant []int32
		want                  scores
	}{
		// Hits on places 1 and 3: 1 + 1/log2(4) = 1.5.
		// The best order of three: 1 + 1/log2(3) + 1/log2(4) = 2.1309298.
		{"fewer than 10 relevant", full, []int32{10, 12, 99}, scores{0.2, 2.0 / 3, 0.7039181}},
		{"the only relevant one is first", full, []int32{10}, scores{0.1, 1, 1}},
		// 1/log2(11) = 0.2890648.
		{"the only relevant one is last", full, []int32{19}, scores{0.1, 1, 0.2890648}},
		{"no hits", full, []int32{1, 2}, scores{0, 0, 0}},
		// 12 relevant: ten places are full, and no list could be better.
		{"more than 10 relevant", full, []int32{10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21}, scores{1, 10.0 / 12, 1}},
		// Precision is still divided by 10.
		{"a short list", []int32{10, 11}, []int32{10, 11}, scores{0.2, 1, 1}},
		{"an empty list", nil, []int32{10}, scores{0, 0, 0}},
	} {
		got := score(test.recommended, test.relevant)
		if !near(got.precision, test.want.precision) || !near(got.recall, test.want.recall) ||
			!near(got.ndcg, test.want.ndcg) {
			t.Errorf("%s: got %+v, want %+v", test.name, got, test.want)
		}
	}
}

func TestBootstrap(t *testing.T) {
	// Half of 400 users have 1, the others 0. The mean is 0.5 and its standard
	// error is 0.5/20 = 0.025, so the interval is about 0.5 ± 0.049.
	users := make([]scores, 400)
	for i := range users {
		users[i] = scores{precision: float64(i % 2), recall: 0.25}
	}
	precision, recall, _ := bootstrap(users, 3)
	if precision.Mean != 0.5 || math.Abs(precision.Low-0.451) > 0.01 || math.Abs(precision.High-0.549) > 0.01 {
		t.Errorf("precision = %+v", precision)
	}
	if (recall != interval{0.25, 0.25, 0.25}) {
		t.Errorf("equal values give the interval %+v", recall)
	}
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-7 }
