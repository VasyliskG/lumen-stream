package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/binary"
	"image"
	"image/jpeg"
	"log/slog"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/VasyliskG/lumen-stream/moderation/internal/analysis"
	"github.com/VasyliskG/lumen-stream/moderation/internal/config"
	"github.com/VasyliskG/lumen-stream/moderation/internal/onnx"
)

// TestVideoWithBothModels needs the prepared models: make moderation-model-test.
func TestVideoWithBothModels(t *testing.T) {
	textModel, imageModel := os.Getenv("TEST_TEXT_MODEL"), os.Getenv("TEST_IMAGE_MODEL")
	if textModel == "" || imageModel == "" {
		t.Skip("TEST_TEXT_MODEL and TEST_IMAGE_MODEL are not set")
	}
	library := cmp.Or(os.Getenv("MODERATION_ONNX_RUNTIME"), "/lib/libonnxruntime.so.1.31.0")
	d, err := loadModels(config.Config{
		TextModel:  onnx.Config{Dir: textModel, Library: library, Threads: 4, Parallel: 1},
		ImageModel: onnx.Config{Dir: imageModel, Library: library, Threads: 4, Parallel: 1},
	}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}

	img := image.NewRGBA(image.Rect(0, 0, 1280, 720))
	for i := range img.Pix {
		img.Pix[i] = uint8(i / 5120 % 256) // a smooth gradient
	}
	var frame bytes.Buffer
	if err := jpeg.Encode(&frame, img, nil); err != nil {
		t.Fatal(err)
	}
	texts := []analysis.Item{
		{Kind: analysis.KindText, Text: "Похід у Карпати"},
		{Kind: analysis.KindText, Text: strings.Repeat("Сьогодні ми подорожуємо Карпатами і показуємо найкращі маршрути. ", 70)},
		{Kind: analysis.KindText, Text: "гори, похід, природа"},
	}
	var frames []analysis.Item
	for range 20 {
		frames = append(frames, analysis.Item{Kind: analysis.KindImage, Image: frame.Bytes()})
	}

	for _, part := range []struct {
		name  string
		items []analysis.Item
	}{{"texts", texts}, {"20 frames", frames}, {"texts and 20 frames", append(texts, frames...)}} {
		started := time.Now()
		report, err := d.Analyze(t.Context(), part.items)
		took := time.Since(started)
		if err != nil || len(report.Results) != 0 {
			t.Errorf("%s: %v, %v, want no findings", part.name, report.Results, err)
		}
		if took > analysisTimeout/3 {
			t.Errorf("%s took %v, want at most a third of %v", part.name, took, analysisTimeout)
		}
		t.Logf("%s: %v", part.name, took)
	}
}

// TestModelsAtTheSameTime needs the prepared models too. The speech model comes with an
// own ONNX Runtime of another version, and both must work side by side: every answer
// under load has to be the same as alone.
func TestModelsAtTheSameTime(t *testing.T) {
	textModel, imageModel, speechModel := os.Getenv("TEST_TEXT_MODEL"), os.Getenv("TEST_IMAGE_MODEL"), os.Getenv("TEST_SPEECH_MODEL")
	if textModel == "" || imageModel == "" || speechModel == "" {
		t.Skip("TEST_TEXT_MODEL, TEST_IMAGE_MODEL and TEST_SPEECH_MODEL are not set")
	}
	library := cmp.Or(os.Getenv("MODERATION_ONNX_RUNTIME"), "/lib/libonnxruntime.so.1.31.0")
	d, err := loadModels(config.Config{
		TextModel:   onnx.Config{Dir: textModel, Library: library, Threads: 4, Parallel: 1},
		ImageModel:  onnx.Config{Dir: imageModel, Library: library, Threads: 4, Parallel: 1},
		SpeechModel: onnx.Config{Dir: speechModel, Threads: 4, Parallel: 1},
	}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}

	picture := image.NewRGBA(image.Rect(0, 0, 640, 360))
	for i := range picture.Pix {
		picture.Pix[i] = uint8(i / 2560 % 256)
	}
	var frame bytes.Buffer
	if err := jpeg.Encode(&frame, picture, nil); err != nil {
		t.Fatal(err)
	}
	said, err := os.ReadFile(speechModel + "/sample.wav")
	if err != nil {
		t.Fatal(err)
	}
	// The sample has another rate. Played slower it is still speech, and the answer
	// only has to stay the same. An excerpt of the platform is a minute long.
	const header, minute = 44, 60 * 16000 * 2
	excerpt := append([]byte{}, said[:header]...)
	for len(excerpt) < header+minute {
		excerpt = append(excerpt, said[header:]...)
	}
	excerpt = excerpt[:header+minute]
	binary.LittleEndian.PutUint32(excerpt[24:], 16000)
	binary.LittleEndian.PutUint32(excerpt[28:], 32000)
	binary.LittleEndian.PutUint32(excerpt[40:], minute)

	kinds := map[string][]analysis.Item{
		"text": {
			{Kind: analysis.KindText, Text: "Йди нахуй, підарасе"},
			{Kind: analysis.KindText, Text: strings.Repeat("Сьогодні ми подорожуємо Карпатами і показуємо найкращі маршрути. ", 70)},
		},
		"image": {{Kind: analysis.KindImage, Image: frame.Bytes()}},
		"audio": {{Kind: analysis.KindAudio, Audio: excerpt}},
	}
	alone := map[string]analysis.Report{}
	for name, items := range kinds {
		if alone[name], err = d.Analyze(t.Context(), items); err != nil {
			t.Fatal(err)
		}
	}
	if len(alone["audio"].Transcripts) != 1 || len(alone["text"].Results) == 0 {
		t.Fatalf("reports = %+v", alone)
	}

	ctx, stop := context.WithTimeout(t.Context(), 20*time.Second)
	defer stop()
	var all sync.WaitGroup
	for name, items := range kinds {
		for range 2 {
			all.Go(func() {
				checks, longest := 0, time.Duration(0)
				for ; ctx.Err() == nil; checks++ {
					started := time.Now()
					// The last check must not fail because the time is up.
					got, err := d.Analyze(t.Context(), items)
					if err != nil || !reflect.DeepEqual(got, alone[name]) {
						t.Errorf("%s: %+v, %v, want %+v", name, got, err, alone[name])
						return
					}
					longest = max(longest, time.Since(started))
				}
				if longest > analysisTimeout*2/3 {
					t.Errorf("%s took %v of %v", name, longest, analysisTimeout)
				}
				t.Logf("%s: %d checks, the longest took %v", name, checks, longest)
			})
		}
	}
	all.Wait()
}
