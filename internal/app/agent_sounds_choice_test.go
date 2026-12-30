package app

import (
	"bytes"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
)

func writeSound(t *testing.T, length time.Duration) string {
	t.Helper()
	var wav bytes.Buffer
	if err := audio.NewSound(8000, 1, make([]float32, int(length.Seconds()*8000))).WriteWAV(&wav); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "sound.wav")
	if err := os.WriteFile(path, wav.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestMadeSoundsAreLevelAndEndQuietly(t *testing.T) {
	notes := []soundNote{{0, 700, 0.3}, {0.34, 400, 0.4}}
	for name, samples := range map[string][]float32{"drop": dropSamples(notes), "bell": bellSamples(notes)} {
		loudest := float32(0)
		for _, sample := range samples {
			loudest = max(loudest, sample, -sample)
		}
		if last := samples[len(samples)-1]; loudest > 0.96 || math.Abs(loudness(samples)-soundLoudness) > 0.03 || samples[0] != 0 || last > 0.01 || last < -0.01 {
			t.Errorf("%s: loudness %v, peak %v, from %v to %v", name, loudness(samples), loudest, samples[0], last)
		}
	}
	for name, made := range madeSounds {
		for _, waiting := range []bool{true, false} {
			if length := made(waiting).Duration(); length < 150*time.Millisecond || length > 2*time.Second {
				t.Errorf("%s lasts %v", name, length)
			}
		}
	}
	one, two := madeSounds[soundFrog](false).Duration(), madeSounds[soundFrog](true).Duration()
	if one > 250*time.Millisecond || two != one+440*time.Millisecond {
		t.Errorf("the frog croaks for %v and %v", one, two)
	}
	// To be heard by who changes them.
	if dir := os.Getenv("MYGO_SOUNDS"); dir != "" {
		for name, made := range madeSounds {
			for suffix, waiting := range map[string]bool{"needs-you": true, "finished": false} {
				var wav bytes.Buffer
				if err := made(waiting).WriteWAV(&wav); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, name+"-"+suffix+".wav"), wav.Bytes(), 0o600); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

func TestOwnSoundIsShortAndSmall(t *testing.T) {
	path := writeSound(t, time.Second)
	sound, err := loadSoundFile(path)
	if err != nil || sound.Duration() != time.Second {
		t.Fatalf("a second: %v", err)
	}
	if again, _ := loadSoundFile(path); again != sound {
		t.Error("a file that did not change was read again")
	}
	if _, err := loadSoundFile(writeSound(t, 10*time.Second)); err != nil {
		t.Errorf("ten seconds: %v", err)
	}
	if _, err := loadSoundFile(writeSound(t, 11*time.Second)); !errors.Is(err, errSoundLong) {
		t.Errorf("eleven seconds: %v", err)
	}
	big := writeSound(t, time.Second)
	if err := os.Truncate(big, soundFileBytes+1); err != nil {
		t.Fatal(err)
	}
	if _, err := loadSoundFile(big); !errors.Is(err, errSoundLarge) {
		t.Errorf("a large file: %v", err)
	}
	for _, content := range []string{"", "words", "RIFF\x00\x00\x00\x00WAVE", "ID3\x04\x00\x00\x00\x00\x00\x00", "\xff\xfb\x90\x00", "OggS"} {
		if err := os.WriteFile(big, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadSoundFile(big); !errors.Is(err, errSoundFormat) {
			t.Errorf("%q: %v", content, err)
		}
	}
	if _, err := loadSoundFile(filepath.Join(t.TempDir(), "gone.wav")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("no file: %v", err)
	}
	// MyGo's own MP3 and OGG files, where its source is at hand.
	for _, path := range []string{os.Getenv("MYGO_TEST_MP3"), os.Getenv("MYGO_TEST_OGG")} {
		if path != "" {
			if _, err := loadSoundFile(path); err != nil {
				t.Errorf("%s: %v", path, err)
			}
		}
	}
}

func TestSoundsAreChosenInSettings(t *testing.T) {
	s, tt, updated, _ := cardShell(t)
	page := s.activeApp()
	settings := &page.settings
	wait := func(what string, done func() bool) { t.Helper(); terminalsWait(t, tt, updated, what, done) }
	var played []soundChoice
	playing, opening := playAgentSound, openFiles
	playAgentSound = func(_ agentNews, chosen soundChoice) { played = append(played, chosen) }
	t.Cleanup(func() { playAgentSound, openFiles = playing, opening })
	picked := []string{}
	openFiles = func(mygo.OpenDialogOptions) ([]string, error) { return picked, nil }

	if got := settings.agentSound(newsDone); got.name != soundBell {
		t.Fatalf("at first it is %v", got)
	}
	seekSetting("An agent finished")
	page.openSettingsSection(settingsPageTerminal)
	wait("the settings", func() bool {
		at, ok := tt.Find("An agent finished: Frog")
		return ok && at.Y > 0 && at.Y < 700 && soughtSetting == ""
	})
	for range 30 {
		tt.Advance(20 * time.Millisecond)
		tt.Frame()
	}
	click := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
	}
	click("An agent finished: Frog")
	if settings.AgentDoneSound != soundFrog || settings.AgentWaitingSound != "" || len(played) != 1 || played[0].name != soundFrog {
		t.Fatalf("frog: %q, played %v", settings.AgentDoneSound, played)
	}
	// One that is too long leaves what was chosen.
	picked = []string{writeSound(t, 11*time.Second)}
	click("An agent finished: Your own…")
	wait("the refusal", func() bool { return tt.HasText("This sound cannot be used") })
	if settings.AgentDoneSound != soundFrog || settings.AgentDoneSoundFile != "" {
		t.Fatal("a sound that is too long was taken")
	}
	picked = []string{writeSound(t, time.Second)}
	click("An agent finished: Your own…")
	wait("the file", func() bool {
		return settings.AgentDoneSoundFile == picked[0] && len(played) > 1 && tt.HasText("sound.wav")
	})
	if got := settings.agentSound(newsDone); got != (soundChoice{soundOwn, picked[0]}) || played[len(played)-1] != got {
		t.Fatalf("own: %v, played %v", got, played)
	}
	cardShot(t, tt, "settings-sounds")
	// On a computer without the file, or from a later version, it is the bell.
	settings.AgentDoneSoundFile = ""
	if settings.agentSound(newsDone).name != soundBell {
		t.Error("no file is not the bell")
	}
	settings.AgentDoneSound = "trumpet"
	if settings.agentSound(newsDone).name != soundBell {
		t.Error("an unknown name is not the bell")
	}
}
