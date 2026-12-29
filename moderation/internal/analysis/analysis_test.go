package analysis

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"runtime"
	"testing"
	"testing/synctest"
	"time"
)

type fake struct {
	name    string
	kinds   []Kind
	analyze func(ctx context.Context, item Item) ([]Finding, error)
}

func (f fake) Name() string  { return f.name }
func (f fake) Kinds() []Kind { return f.kinds }
func (f fake) Analyze(ctx context.Context, item Item) ([]Finding, error) {
	return f.analyze(ctx, item)
}

func text(name string, analyze func(context.Context, Item) ([]Finding, error)) Analyzer {
	return fake{name, []Kind{KindText}, analyze}
}

func echo(_ context.Context, item Item) ([]Finding, error) {
	return []Finding{{Category: item.Text + string(item.Image), Confidence: 0.5}}, nil
}

func TestAnalyze(t *testing.T) {
	d := NewDispatcher(time.Minute, text("a", echo), fake{"b", []Kind{KindText, KindImage}, echo})
	report, err := d.Analyze(context.Background(), []Item{
		{Kind: KindImage, Image: []byte("0")}, {Kind: KindText, Text: "1"}, {Kind: "sound", Text: "2"},
	})
	got := report.Results
	want := []Result{
		{Finding{"0", 0.5, ""}, 0, "b", nil}, {Finding{"1", 0.5, ""}, 1, "a", nil}, {Finding{"1", 0.5, ""}, 1, "b", nil},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Analyze() = %v, %v, want %v", got, err, want)
	}
	if !d.Covers(KindText) || !d.Covers(KindImage) || d.Covers("sound") {
		t.Error("Covers() must be true only for texts and images")
	}
}

func TestAnalyzeFailures(t *testing.T) {
	finding := func(category string, confidence float32) func(context.Context, Item) ([]Finding, error) {
		return func(context.Context, Item) ([]Finding, error) {
			return []Finding{{Category: category, Confidence: confidence}}, nil
		}
	}
	tests := map[string]func(context.Context, Item) ([]Finding, error){
		"error":           func(context.Context, Item) ([]Finding, error) { return nil, errors.New("no model") },
		"panic":           func(context.Context, Item) ([]Finding, error) { panic("index out of range") },
		"no category":     finding("", 0.5),
		"high confidence": finding("spam", 1.1),
		"not a number":    finding("spam", float32(math.NaN())),
		"late":            func(ctx context.Context, _ Item) ([]Finding, error) { <-ctx.Done(); return nil, ctx.Err() },
		"late without an error": func(ctx context.Context, _ Item) ([]Finding, error) {
			<-ctx.Done()
			return nil, nil
		},
		"ignores the context": func(context.Context, Item) ([]Finding, error) {
			time.Sleep(time.Hour)
			return nil, nil
		},
	}
	for name, analyze := range tests {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				d := NewDispatcher(time.Second, text("good", echo), text("bad", analyze))
				start := time.Now()
				got, err := d.Analyze(t.Context(), []Item{{Kind: KindText, Text: "a"}})
				if !errors.Is(err, ErrFailed) || got.Results != nil {
					t.Errorf("Analyze() = %v, %v, want ErrFailed", got, err)
				}
				if waited := time.Since(start); waited > time.Second {
					t.Errorf("Analyze() took %v, want at most the timeout", waited)
				}
				time.Sleep(2 * time.Hour) // lets the late analyzer end
			})
		})
	}
}

func TestUnreadableItemDoesNotFailTheOthers(t *testing.T) {
	d := NewDispatcher(time.Minute, text("a", func(ctx context.Context, item Item) ([]Finding, error) {
		if item.Text == "broken" {
			return nil, fmt.Errorf("%w: cut off", ErrUnreadable)
		}
		return echo(ctx, item)
	}))
	report, err := d.Analyze(t.Context(), []Item{{Kind: KindText, Text: "broken"}, {Kind: KindText, Text: "1"}})
	got := report.Results
	want := []Result{
		{Finding{"unchecked", 0, "the content cannot be read: cut off"}, 0, "a", nil}, {Finding{"1", 0.5, ""}, 1, "a", nil},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Analyze() = %v, %v, want %v", got, err, want)
	}
}

func TestSlowImagesDoNotHoldTexts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		slow := fake{"images", []Kind{KindImage}, func(context.Context, Item) ([]Finding, error) {
			time.Sleep(time.Minute)
			return nil, nil
		}}
		d := NewDispatcher(time.Hour, slow, text("texts", echo))
		images := make([]Item, 3*runtime.GOMAXPROCS(0))
		for i := range images {
			images[i].Kind = KindImage
		}
		go func() { _, _ = d.Analyze(t.Context(), images) }()
		synctest.Wait()

		start := time.Now()
		if _, err := d.Analyze(t.Context(), []Item{{Kind: KindText, Text: "a"}}); err != nil || time.Since(start) > 0 {
			t.Errorf("the text waited %v, error %v", time.Since(start), err)
		}
		time.Sleep(time.Hour) // lets the images end
	})
}
