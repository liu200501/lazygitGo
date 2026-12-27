package app

import (
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/audio"
)

// The sounds that tell of an agent. They are made here from a few notes, so
// there is no file to ship.

// soundGap keeps several agents that finish together from sounding over each other.
const soundGap = time.Second

const soundRate = 44100

type soundNote struct{ at, pitch, length float64 }

var (
	// A question rises, and what is done comes to rest.
	needsYouSound = sync.OnceValue(func() *audio.Sound {
		return bellSound(soundNote{0, 659.26, 0.5}, soundNote{0.14, 987.77, 0.8})
	})
	doneSound = sync.OnceValue(func() *audio.Sound {
		return bellSound(soundNote{0, 783.99, 0.4}, soundNote{0.11, 659.26, 0.4}, soundNote{0.22, 523.25, 0.9})
	})
)

// bellSound plays notes with the soft ring of a small bell.
func bellSound(notes ...soundNote) *audio.Sound {
	return audio.NewSound(soundRate, 1, bellSamples(notes))
}

func bellSamples(notes []soundNote) []float32 {
	end := 0.0
	for _, note := range notes {
		end = max(end, note.at+note.length)
	}
	samples := make([]float32, int(end*soundRate))
	for _, note := range notes {
		from := int(note.at * soundRate)
		count := int(note.length * soundRate)
		for i := 0; i < count && from+i < len(samples); i++ {
			t := float64(i) / soundRate
			// It starts and ends at nothing, or it would click.
			edge := min(1, t/0.004, (note.length-t)/0.03)
			ring := math.Sin(2*math.Pi*note.pitch*t)*math.Exp(-5*t) + 0.3*math.Sin(4*math.Pi*note.pitch*t)*math.Exp(-9*t)
			samples[from+i] += float32(0.2 * edge * ring)
		}
	}
	return samples
}

// playAgentSound is a seam for tests.
var playAgentSound = func(news agentNews) {
	go func() {
		defer func() { _ = recover() }()
		if news == newsWaiting {
			needsYouSound().Play()
		} else {
			doneSound().Play()
		}
	}()
}

// soundAgentNews plays the sound for news, unless one has just played.
func (s *shell) soundAgentNews(news agentNews) {
	st, settings := &s.terminals, s.currentSettings()
	if news == newsNone || settings.AgentSoundsOff || news == newsDoneSeen && !settings.AgentSoundsWatched || time.Since(st.sounded) < soundGap {
		return
	}
	st.sounded = time.Now()
	playAgentSound(news)
}
