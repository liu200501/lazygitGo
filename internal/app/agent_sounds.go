package app

import (
	"bytes"
	_ "embed"
	"errors"
	"io"
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/audio"
)

// The sounds that tell of an agent. Those of the app are made from a few notes,
// but for the frog.

// soundGap keeps several agents that finish together from sounding over each other.
const soundGap = time.Second

const soundRate = 44100

type soundNote struct{ at, pitch, length float64 }

// The sounds to choose from, by the name kept in the settings. The bell is the
// one that sounds until another is chosen.
const (
	soundBell = "bell"
	soundFrog = "frog"
	soundDrop = "drop"
	soundOwn  = "file"
)

var agentSoundChoices = [...]struct{ name, label string }{
	{soundBell, "Bell"}, {soundFrog, "Frog"}, {soundDrop, "Water drop"}, {soundOwn, "Your own…"},
}

// soundChoice is the sound chosen for something: one made here, or a file.
type soundChoice struct{ name, file string }

// agentSoundFields are the settings that keep the sound for news.
func (s *appSettings) agentSoundFields(news agentNews) (name, file *string) {
	if news == newsWaiting {
		return &s.AgentWaitingSound, &s.AgentWaitingSoundFile
	}
	return &s.AgentDoneSound, &s.AgentDoneSoundFile
}

// agentSound is the sound for news. A name that is not known is the bell, and
// so is a file that was not chosen on this computer.
func (s *appSettings) agentSound(news agentNews) soundChoice {
	name, file := s.agentSoundFields(news)
	switch {
	case *name == soundFrog || *name == soundDrop:
		return soundChoice{name: *name}
	case *name == soundOwn && *file != "":
		return soundChoice{soundOwn, *file}
	}
	return soundChoice{name: soundBell}
}

// A question rises, and what is done comes to rest.
var madeSounds = map[string]func(waiting bool) *audio.Sound{
	soundBell: madeSound(bellSamples,
		[]soundNote{{0, 659.26, 0.5}, {0.14, 987.77, 0.8}},
		[]soundNote{{0, 783.99, 0.4}, {0.11, 659.26, 0.4}, {0.22, 523.25, 0.9}}),
	soundFrog: madeSound(croaks,
		[]soundNote{{at: 0}, {at: 0.44}},
		[]soundNote{{at: 0}}),
	soundDrop: madeSound(dropSamples,
		[]soundNote{{0, 430, 0.3}, {0.16, 640, 0.45}},
		[]soundNote{{0, 720, 0.25}, {0.13, 540, 0.25}, {0.27, 400, 0.45}}),
}

func madeSound(make func([]soundNote) []float32, waiting, done []soundNote) func(bool) *audio.Sound {
	of := func(notes []soundNote) func() *audio.Sound {
		return sync.OnceValue(func() *audio.Sound { return audio.NewSound(soundRate, 1, make(notes)) })
	}
	asks, rests := of(waiting), of(done)
	return func(waiting bool) *audio.Sound {
		if waiting {
			return asks()
		}
		return rests()
	}
}

// frogWAV is one croak of a frog, a recording.
//
//go:embed assets/sounds/frog.wav
var frogWAV []byte

// croaks is the recorded croak at each note, as loud as it was recorded.
func croaks(notes []soundNote) []float32 {
	croak, _ := decodeSamples(bytes.NewReader(frogWAV))
	samples := make([]float32, int(notes[len(notes)-1].at*soundRate)+len(croak))
	for _, note := range notes {
		copy(samples[int(note.at*soundRate):], croak)
	}
	return samples
}

func decodeSamples(file io.ReadSeeker) ([]float32, error) {
	decoder, _, err := audio.NewDecoder(file)
	if err != nil {
		return nil, err
	}
	var samples []float32
	chunk := make([]float32, 4096)
	for {
		n, err := decoder.Read(chunk)
		samples = append(samples, chunk[:n]...)
		if errors.Is(err, io.EOF) {
			return samples, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

// bellSamples plays notes with the soft ring of a small bell.
func bellSamples(notes []soundNote) []float32 {
	samples := soundLength(notes)
	for _, note := range notes {
		from := int(note.at * soundRate)
		count := int(note.length * soundRate)
		for i := 0; i < count && from+i < len(samples); i++ {
			t := float64(i) / soundRate
			// It starts and ends at nothing, or it would click.
			edge := min(1, t/0.004, (note.length-t)/0.03)
			ring := math.Sin(2*math.Pi*note.pitch*t)*math.Exp(-5*t) + 0.3*math.Sin(4*math.Pi*note.pitch*t)*math.Exp(-9*t)
			samples[from+i] += float32(edge * ring)
		}
	}
	return level(samples)
}

// playAgentSound is a seam for tests. A file that cannot be played is no reason
// to miss an agent: the bell sounds in its place.
var playAgentSound = func(news agentNews, chosen soundChoice) {
	go func() {
		defer func() { _ = recover() }()
		if chosen.name == soundOwn {
			if sound, err := loadSoundFile(chosen.file); err == nil {
				sound.Play()
				return
			}
			chosen.name = soundBell
		}
		madeSounds[chosen.name](news == newsWaiting).Play()
	}()
}

// soundAgentNews plays the sound for news, unless one has just played.
func (s *shell) soundAgentNews(news agentNews) {
	st, settings := &s.terminals, s.currentSettings()
	if news == newsNone || settings.AgentSoundsOff || news == newsDoneSeen && !settings.AgentSoundsWatched || time.Since(st.sounded) < soundGap {
		return
	}
	st.sounded = time.Now()
	playAgentSound(news, settings.agentSound(news))
}
