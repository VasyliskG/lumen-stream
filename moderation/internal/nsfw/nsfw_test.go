package nsfw

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/VasyliskG/lumen-stream/moderation/internal/analysis"
	"github.com/VasyliskG/lumen-stream/moderation/internal/imageprep"
	"github.com/VasyliskG/lumen-stream/moderation/internal/onnx"
)

// frame is a JPEG with smooth colors.
func frame(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			i := img.PixOffset(x, y)
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = uint8(x*255/width), uint8(y*255/height), 90, 255
		}
	}
	var file bytes.Buffer
	if err := jpeg.Encode(&file, img, nil); err != nil {
		t.Fatal(err)
	}
	return file.Bytes()
}

func fake(confidence float64, err error) model {
	return func(_ context.Context, pixels []float32) (float64, error) {
		if len(pixels) != 3*imageprep.Size*imageprep.Size {
			return 0, errors.New("wrong input")
		}
		return confidence, err
	}
}

func TestAnalyze(t *testing.T) {
	good := frame(t, 64, 36)
	broken := errors.New("broken model")
	tests := map[string]struct {
		file    []byte
		model   model
		want    []analysis.Finding
		wantErr error
	}{
		"neutral":      {good, fake(0.05, nil), nil, nil},
		"explicit":     {good, fake(0.75, nil), []analysis.Finding{{Category: "nsfw", Confidence: 0.75}}, nil},
		"model fails":  {good, fake(0, broken), nil, broken},
		"cut off":      {good[:len(good)/2], fake(0, nil), nil, analysis.ErrUnreadable},
		"only a start": {[]byte("\x89PNG\r\n\x1a\n"), fake(0, nil), nil, analysis.ErrUnreadable},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			item := analysis.Item{Kind: analysis.KindImage, Image: test.file}
			got, err := newAnalyzer(test.model, 1).Analyze(t.Context(), item)
			if !errors.Is(err, test.wantErr) || !reflect.DeepEqual(got, test.want) {
				t.Errorf("Analyze() = %v, %v, want %v, %v", got, err, test.want, test.wantErr)
			}
		})
	}
}

func TestNotANumberIsAFailure(t *testing.T) {
	d := analysis.NewDispatcher(time.Minute, newAnalyzer(fake(math.NaN(), nil), 1))
	got, err := d.Analyze(t.Context(), []analysis.Item{{Kind: analysis.KindImage, Image: frame(t, 8, 8)}})
	if !errors.Is(err, analysis.ErrFailed) {
		t.Errorf("Analyze() = %v, %v, want ErrFailed", got, err)
	}
}

func TestLoadRefusesAnotherModel(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "model.onnx"), []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(onnx.Config{Dir: dir}); err == nil {
		t.Error("Load() accepted a wrong model")
	}
}
