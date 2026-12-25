package main

import (
	"bytes"
	"cmp"
	"image"
	"image/jpeg"
	"log/slog"
	"os"
	"strings"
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
	analyzers, err := loadAnalyzers(config.Config{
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

	d := analysis.NewDispatcher(analysisTimeout, analyzers...)
	for _, part := range []struct {
		name  string
		items []analysis.Item
	}{{"texts", texts}, {"20 frames", frames}, {"texts and 20 frames", append(texts, frames...)}} {
		started := time.Now()
		results, err := d.Analyze(t.Context(), part.items)
		took := time.Since(started)
		if err != nil || len(results) != 0 {
			t.Errorf("%s: %v, %v, want no findings", part.name, results, err)
		}
		if took > analysisTimeout/3 {
			t.Errorf("%s took %v, want at most a third of %v", part.name, took, analysisTimeout)
		}
		t.Logf("%s: %v", part.name, took)
	}
}
