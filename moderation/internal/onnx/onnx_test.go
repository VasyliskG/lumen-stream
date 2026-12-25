package onnx

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestVerify(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "model.onnx"), []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	const good = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	for list, ok := range map[string]bool{
		good + "  model.onnx\n":                             true,
		strings.Repeat("0", 64) + "  model.onnx\n":          false,
		good + "  model.onnx\n" + good + "  tokenizer.json": false,
		good + "\n": false,
	} {
		if err := Verify(dir, list); (err == nil) != ok {
			t.Errorf("Verify(%q) = %v, want success: %v", list, err, ok)
		}
	}
}

func TestSlots(t *testing.T) {
	slots := NewSlots(1)
	started, release, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(finished)
		_ = slots.Do(context.Background(), func() error {
			close(started)
			<-release
			return nil
		})
	}()
	<-started

	refuse := func() error {
		t.Error("the work started")
		return nil
	}
	late, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	if err := slots.Do(late, refuse); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Do() without a free slot = %v, want the deadline", err)
	}
	close(release)
	<-finished
	if err := slots.Do(late, refuse); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Do() after the deadline = %v, want the deadline", err)
	}
	broken := errors.New("broken")
	for range 2 { // an error must free the slot
		if err := slots.Do(t.Context(), func() error { return broken }); !errors.Is(err, broken) {
			t.Errorf("Do() = %v, want the error of the work", err)
		}
	}
}
