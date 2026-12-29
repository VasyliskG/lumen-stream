package recommendation

import (
	"math"
	"testing"
)

func TestChannelFactor(t *testing.T) {
	for _, test := range []struct {
		name              string
		decided, rejected int64
		want              float64
	}{
		{"no decisions", 0, 0, 1},
		{"no rejections", 50, 0, 1},
		{"the only video is rejected", 1, 1, 1},
		{"one rejection of many", 100, 1, 1},
		{"exactly the allowed share", 10, 2, 1},
		{"just above the allowed share", 100, 21, 0.99},
		{"a half", 10, 5, 0.7},
		{"just before the lower limit", 100, 69, 0.51},
		{"exactly the lower limit", 10, 7, 0.5},
		{"everything", 10, 10, 0.5},
		{"the smallest number that counts", 2, 2, 0.5},
	} {
		if got := channelFactor(test.decided, test.rejected); math.Abs(got-test.want) > 1e-9 {
			t.Errorf("%s: %v, want %v", test.name, got, test.want)
		}
	}
}

func TestInterestFactor(t *testing.T) {
	for similarity, want := range map[float64]float64{0: 1, 0.25: 0.8, 1: 0.5, 30: 0.5} {
		if got := interestFactor(similarity); math.Abs(got-want) > 1e-9 {
			t.Errorf("similarity %v: %v, want %v", similarity, got, want)
		}
	}
}
