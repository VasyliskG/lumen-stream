package main

/*
#cgo LDFLAGS: -lwhisper -lggml -lggml-cpu -lggml-base -lstdc++ -lm -lpthread
#include <stdlib.h>
#include <whisper.h>

static void quiet(enum ggml_log_level level, const char *text, void *data) {}

static struct whisper_context *load(const char *path) {
	whisper_log_set(quiet, NULL);
	struct whisper_context_params params = whisper_context_default_params();
	params.use_gpu = false;
	return whisper_init_from_file_with_params(path, params);
}

// Every segment is one word, so that its time is known.
static int run(struct whisper_context *ctx, const float *samples, int count, int threads) {
	struct whisper_full_params params = whisper_full_default_params(WHISPER_SAMPLING_GREEDY);
	params.n_threads = threads;
	params.language = "uk";
	params.no_context = true;
	params.token_timestamps = true;
	params.max_len = 1;
	params.split_on_word = true;
	params.print_progress = false;
	params.print_realtime = false;
	params.print_timestamps = false;
	return whisper_full(ctx, params, samples, count);
}
*/
import "C"

import (
	"fmt"
	"strings"
	"unsafe"
)

type whisperCpp struct {
	context *C.struct_whisper_context
	threads int
}

func loadWhisperCpp(path string, threads int) (*whisperCpp, error) {
	name := C.CString(path)
	defer C.free(unsafe.Pointer(name))
	context := C.load(name)
	if context == nil {
		return nil, fmt.Errorf("cannot load %s", path)
	}
	return &whisperCpp{context, threads}, nil
}

func (w *whisperCpp) transcribe(samples []float32) (transcript, error) {
	// Shorter input is ignored by the library.
	if least := sampleRate * 11 / 10; len(samples) < least {
		samples = append(append(make([]float32, 0, least), samples...), make([]float32, least-len(samples))...)
	}
	if code := C.run(w.context, (*C.float)(&samples[0]), C.int(len(samples)), C.int(w.threads)); code != 0 {
		return transcript{}, fmt.Errorf("whisper.cpp: error %d", int(code))
	}
	var heard transcript
	var text strings.Builder
	for i := range C.whisper_full_n_segments(w.context) {
		part := C.GoString(C.whisper_full_get_segment_text(w.context, i))
		text.WriteString(part)
		if part = strings.TrimSpace(part); part != "" {
			start := float64(C.whisper_full_get_segment_t0(w.context, i)) / 100
			heard.words = append(heard.words, word{part, start})
		}
	}
	heard.text = strings.TrimSpace(text.String())
	return heard, nil
}

func (w *whisperCpp) close() { C.whisper_free(w.context) }
