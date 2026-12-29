package speech

const (
	// loudnessPart is how much sound shares one gain. One loud noise would keep the
	// speech of a whole excerpt quiet, and the detector would take it for silence.
	loudnessPart = 5 * SampleRate
	targetPeak   = 0.9
	// maxGain is 40 dB. With more of it the noise of an empty recording would become
	// as loud as speech.
	maxGain = 100
)

// evenLoudness brings the loudest sample of every part close to the target. The
// gain changes smoothly from the middle of one part to the middle of the next, so
// the borders make no clicks.
func evenLoudness(samples []float32) []float32 {
	if len(samples) == 0 {
		return nil
	}
	count := (len(samples) + loudnessPart - 1) / loudnessPart
	gains := make([]float32, count)
	for i := range gains {
		var peak float32
		for _, s := range samples[i*loudnessPart : min((i+1)*loudnessPart, len(samples))] {
			peak = max(peak, s, -s)
		}
		gains[i] = maxGain
		if peak > 0 {
			gains[i] = min(targetPeak/peak, maxGain)
		}
	}
	louder := make([]float32, len(samples))
	for i, s := range samples {
		// The place between the middles of two parts.
		at := (float32(i) - loudnessPart/2) / loudnessPart
		left := min(max(int(at), 0), count-1)
		right := min(left+1, count-1)
		share := min(max(at-float32(left), 0), 1)
		gain := gains[left]*(1-share) + gains[right]*share
		louder[i] = min(max(s*gain, -1), 1)
	}
	return louder
}
