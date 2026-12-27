package main

import (
	"math"
	"testing"
)

func TestPoolIgnoresPadding(t *testing.T) {
	// Two texts of two tokens, two numbers per token. The second text has one
	// real token.
	hidden := []float32{1, 0, 5, 8, 3, 4, 100, 100}
	got := pool(hidden, []int64{1, 1, 1, 0}, 2)
	want := [][]float64{{0.6, 0.8}, {0.6, 0.8}}
	for i := range want {
		for k := range want[i] {
			if math.Abs(float64(got[i][k])-want[i][k]) > 1e-6 {
				t.Errorf("text %d = %v, want %v", i, got[i], want[i])
			}
		}
	}
}

func TestWithoutPadding(t *testing.T) {
	got, err := withoutPadding([]byte(`{"model":{"vocab":[["<s>",0]]},"padding":{"pad_id":1}}`))
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"model":{"vocab":[["\u003cs\u003e",0]]},"padding":null}`; string(got) != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestDemoVideos(t *testing.T) {
	videos, err := readVideos("demo.tsv")
	if err != nil {
		t.Fatal(err)
	}
	asked := 0
	for _, v := range videos {
		if v.asked {
			asked++
		}
	}
	if len(videos) != 19 || asked != 10 {
		t.Errorf("%d videos, %d of them asked", len(videos), asked)
	}
	// "анімація" and "blender" are common, six features are different in total.
	a := []string{"category:film", "tag:анімація", "tag:blender", "tag:фентезі"}
	b := []string{"category:music", "tag:танець", "tag:анімація", "tag:blender"}
	if got := jaccard(a, b); math.Abs(got-2.0/6) > 1e-9 {
		t.Errorf("jaccard = %v", got)
	}
}
