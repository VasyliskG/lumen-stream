package main

import (
	"fmt"
	"math"
	"path/filepath"

	sherpa "github.com/k2-fsa/sherpa-onnx-go-linux"
)

// sampleRate is what all models here expect; scripts/prepare.sh converts to it.
const sampleRate = 16000

func readAudio(parts ...string) ([]float32, error) {
	path := filepath.Join(parts...)
	wave := sherpa.ReadWave(path)
	if wave == nil || len(wave.Samples) == 0 {
		return nil, fmt.Errorf("cannot read %s", path)
	}
	if wave.SampleRate != sampleRate {
		return nil, fmt.Errorf("%s has %d Hz, want %d", path, wave.SampleRate, sampleRate)
	}
	return wave.Samples, nil
}

func seconds(samples int) float64 { return float64(samples) / sampleRate }

func silence(duration float64) []float32 { return make([]float32, int(duration*sampleRate)) }

func power(samples []float32) float64 {
	var sum float64
	for _, s := range samples {
		sum += float64(s) * float64(s)
	}
	return sum / float64(max(len(samples), 1))
}

// evenLoudness brings the loudest sample to 0.9. The gain is limited to 40 dB, or
// the noise of an empty recording would become as loud as speech.
func evenLoudness(samples []float32) []float32 {
	var peak float32
	for _, s := range samples {
		peak = max(peak, s, -s)
	}
	if peak == 0 {
		return samples
	}
	gain := min(0.9/peak, 100)
	louder := make([]float32, len(samples))
	for i, s := range samples {
		louder[i] = s * gain
	}
	return louder
}

// addNoise mixes the noise from the given position into the speech, so that the
// speech is louder by snr decibels. The level of the speech is measured without
// the silence around it.
func addNoise(speech, noise []float32, from int, snr float64) []float32 {
	cut := make([]float32, len(speech))
	for i := range cut {
		cut[i] = noise[(from+i)%len(noise)]
	}
	begin, end := voiced(speech)
	gain := math.Sqrt(power(speech[begin:end]) / power(cut) / math.Pow(10, snr/10))
	mixed := make([]float32, len(speech))
	for i := range mixed {
		mixed[i] = speech[i] + cut[i]*float32(gain)
	}
	// Too loud samples would be cut off on the way through a real file.
	var peak float32
	for _, s := range mixed {
		peak = max(peak, s, -s)
	}
	if peak > 1 {
		for i := range mixed {
			mixed[i] /= peak
		}
	}
	return mixed
}

// voiced returns the borders of a clean recording without the silence around it:
// the first and the last 10 ms that are at most 35 dB quieter than the loudest.
func voiced(samples []float32) (int, int) {
	const frame = sampleRate / 100
	var loudest float64
	for i := 0; i+frame <= len(samples); i += frame {
		loudest = max(loudest, power(samples[i:i+frame]))
	}
	begin, end := -1, 0
	for i := 0; i+frame <= len(samples); i += frame {
		if power(samples[i:i+frame]) > loudest*math.Pow(10, -3.5) {
			if begin < 0 {
				begin = i
			}
			end = i + frame
		}
	}
	if begin < 0 {
		return 0, len(samples)
	}
	return begin, end
}
