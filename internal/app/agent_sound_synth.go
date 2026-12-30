package app

import "math"

// soundLoudness is how loud every sound made here is where it is loudest, as the
// root mean square of a twentieth of a second. Peaks would not do to compare
// them: one that is all peaks sounds far softer than a bell of the same.
const soundLoudness = 0.32

func loudness(samples []float32) float64 {
	const window = soundRate / 20
	loudest, sum := 0.0, 0.0
	for i, sample := range samples {
		sum += float64(sample) * float64(sample)
		if i >= window {
			sum -= float64(samples[i-window]) * float64(samples[i-window])
		}
		loudest = max(loudest, sum)
	}
	return math.Sqrt(loudest / window)
}

// level brings samples to soundLoudness. What would be too much for the speaker
// is bent below it instead of cut off, and that takes a few rounds to settle.
func level(samples []float32) []float32 {
	const straight, room = 0.6, 0.35
	for range 8 {
		loud := loudness(samples)
		if loud == 0 {
			break
		}
		for i := range samples {
			sample := float64(samples[i]) * soundLoudness / loud
			if over := math.Abs(sample) - straight; over > 0 {
				sample = math.Copysign(straight+room*math.Tanh(over/room), sample)
			}
			samples[i] = float32(sample)
		}
	}
	return samples
}

func soundLength(notes []soundNote) []float32 {
	end := 0.0
	for _, note := range notes {
		end = max(end, note.at+note.length)
	}
	return make([]float32, int(end*soundRate))
}

// dropSamples lets a drop of water fall for each note: a short tone that rises
// from the note's pitch as the bubble closes.
func dropSamples(notes []soundNote) []float32 {
	samples := soundLength(notes)
	for _, note := range notes {
		from, phase := int(note.at*soundRate), 0.0
		for i := 0; i < int(note.length*soundRate) && from+i < len(samples); i++ {
			t := float64(i) / soundRate
			phase += 2 * math.Pi * note.pitch * (1 + 1.4*(1-math.Exp(-14*t))) / soundRate
			edge := min(1, t/0.003, (note.length-t)/0.03)
			samples[from+i] += float32(edge * math.Sin(phase) * math.Exp(-16*t))
		}
	}
	return level(samples)
}
