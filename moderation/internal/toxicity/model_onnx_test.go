//go:build onnx

package toxicity

import (
	"cmp"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/VasyliskG/lumen-stream/moderation/internal/onnx"
)

func testConfig(dir string) onnx.Config {
	return onnx.Config{
		Dir: dir, Library: cmp.Or(os.Getenv("MODERATION_ONNX_RUNTIME"), "/lib/libonnxruntime.so.1.31.0"), Threads: 4, Parallel: 2,
	}
}

func TestOpenBrokenModel(t *testing.T) {
	dir := t.TempDir()
	for file, content := range map[string]string{
		"tokenizer.json": `{"version":"1.0","added_tokens":[],"model":{"type":"WordLevel","vocab":{"<unk>":0},"unk_token":"<unk>"}}`,
		"model.onnx":     "not a model",
	} {
		if _, err := openModel(testConfig(dir)); err == nil {
			t.Errorf("openModel() succeeded without %s", file)
		}
		if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := openModel(testConfig(dir)); err == nil {
		t.Error("openModel() accepted a broken model")
	}
}

// TestRealModel needs the prepared model: make moderation-model-test.
func TestRealModel(t *testing.T) {
	dir := os.Getenv("TEST_TEXT_MODEL")
	if dir == "" {
		t.Skip("TEST_TEXT_MODEL is not set")
	}
	a, err := Load(testConfig(dir))
	if err != nil {
		t.Fatal(err)
	}
	const insult = "Йди нахуй, підарасе"
	calm := strings.Repeat("Сьогодні ми подорожуємо Карпатами і показуємо найкращі маршрути. ", 70)

	t.Run("answers", func(t *testing.T) {
		for name, test := range map[string]struct {
			text  string
			toxic bool
		}{
			"calm":                       {"Дякую за відео, дуже корисно", false},
			"insult":                     {insult, true},
			"long calm":                  {calm, false},
			"insult at the end":          {calm + insult, true},
			"insult after a zero byte":   {"Дякую\x00" + insult, true},
			"insult in the middle lines": {calm + "\n" + insult + "\n" + calm, true},
		} {
			got, err := a.score(t.Context(), test.text)
			if err != nil || (got >= 0.5) != test.toxic {
				t.Errorf("%s: score = %.3f, %v, want toxic: %v", name, got, err, test.toxic)
			}
		}
	})

	t.Run("parallel checks give the same answer", func(t *testing.T) {
		want, err := a.score(t.Context(), insult)
		if err != nil {
			t.Fatal(err)
		}
		var group sync.WaitGroup
		for range 16 {
			group.Go(func() {
				if got, err := a.score(t.Context(), insult); err != nil || got-want > 1e-4 || want-got > 1e-4 {
					t.Errorf("score = %v, %v, want %v", got, err, want)
				}
			})
		}
		group.Wait()
	})

	t.Run("a cancelled check stops", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
		defer cancel()
		started := time.Now()
		_, err := a.score(ctx, strings.Repeat(calm, 4))
		if took := time.Since(started); !errors.Is(err, context.DeadlineExceeded) || took > 200*time.Millisecond {
			t.Errorf("score error = %v after %v, want the deadline at once", err, took)
		}
		if _, err := a.score(t.Context(), insult); err != nil {
			t.Errorf("the next check failed: %v", err)
		}
	})

	t.Run("time", func(t *testing.T) {
		measure := func(name, text string, runs int) time.Duration {
			times := make([]time.Duration, runs)
			for i := range times {
				started := time.Now()
				if _, err := a.score(t.Context(), text); err != nil {
					t.Fatal(err)
				}
				times[i] = time.Since(started)
			}
			slices.Sort(times)
			p95 := times[(runs*95+99)/100-1]
			t.Logf("%s: p50 %v, p95 %v", name, times[runs/2], p95)
			return p95
		}
		if p95 := measure("comment", "Автор, зроби огляд нової версії, будь ласка! Чекаю вже другий тиждень.", 200); p95 > 300*time.Millisecond {
			t.Errorf("95 %% of short texts take up to %v, want at most 300ms", p95)
		}
		measure("description of 4600 characters", calm+insult, 10)
	})
}
