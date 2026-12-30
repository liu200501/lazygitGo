package app

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	_ "github.com/egoist/mygo/audio/mp3"
	_ "github.com/egoist/mygo/audio/vorbis"
)

// A sound of the user's own is a short file: it is held in memory, and one that
// went on would sound over the next.
const (
	soundFileBytes  = 5 << 20
	soundFileLength = 10 * time.Second
)

var (
	errSoundFormat = errors.New("not a WAV, MP3 or OGG sound that can be played")
	errSoundLarge  = errors.New("the file is larger than 5 MB")
	errSoundLong   = errors.New("the sound is longer than 10 seconds")
)

type soundFile struct {
	size     int64
	modified time.Time
	sound    *audio.Sound
}

var soundFiles = struct {
	sync.Mutex
	read map[string]soundFile
}{read: map[string]soundFile{}}

// loadSoundFile reads the user's own sound, once for as long as the file stays
// as it is.
func loadSoundFile(path string) (*audio.Sound, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errSoundFormat
	}
	if info.Size() > soundFileBytes {
		return nil, errSoundLarge
	}
	soundFiles.Lock()
	defer soundFiles.Unlock()
	if known, ok := soundFiles.read[path]; ok && known.size == info.Size() && known.modified.Equal(info.ModTime()) {
		return known.sound, nil
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	sound, err := decodeShortSound(file)
	if err != nil {
		return nil, err
	}
	soundFiles.read[path] = soundFile{info.Size(), info.ModTime(), sound}
	return sound, nil
}

// decodeShortSound stops at the longest a sound may be, whatever the file says
// of its own length: a small MP3 can hold hours.
func decodeShortSound(file io.ReadSeeker) (sound *audio.Sound, err error) {
	defer func() {
		if recover() != nil {
			sound, err = nil, errSoundFormat
		}
	}()
	decoder, _, err := audio.NewDecoder(file)
	if err != nil {
		return nil, errSoundFormat
	}
	rate, channels := decoder.SampleRate(), decoder.Channels()
	if rate < 1 || rate > 384000 || channels < 1 || channels > 8 {
		return nil, errSoundFormat
	}
	most := int(soundFileLength.Seconds()) * rate * channels
	var samples []float32
	chunk := make([]float32, 4096*channels)
	for idle := 0; idle < 100; {
		n, err := decoder.Read(chunk)
		samples = append(samples, chunk[:n]...)
		if len(samples) > most {
			return nil, errSoundLong
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, errSoundFormat
		}
		if idle++; n > 0 {
			idle = 0
		}
	}
	if len(samples) == 0 {
		return nil, errSoundFormat
	}
	return audio.NewSound(rate, channels, samples), nil
}

// soundFileProblem is why a file cannot be a sound, for the user.
func soundFileProblem(err error) string {
	switch {
	case errors.Is(err, errSoundLarge):
		return tr("The file is larger than 5 MB.")
	case errors.Is(err, errSoundLong):
		return tr("The sound is longer than 10 seconds.")
	case errors.Is(err, os.ErrNotExist):
		return tr("The file is no longer there.")
	case errors.Is(err, errSoundFormat):
		return tr("This is not a WAV, MP3 or OGG sound that can be played.")
	}
	return safeError(err)
}

// chooseSoundFile asks for a file, and takes it if it can be played.
func (a *app) chooseSoundFile(news agentNews) {
	name, file := a.settings.agentSoundFields(news)
	options := mygo.OpenDialogOptions{Parent: a.window, Title: tr("Choose a sound"), DefaultPath: *file,
		Filters: []mygo.FileFilter{{Name: tr("Sounds"), Extensions: []string{"wav", "mp3", "ogg"}}}}
	go func() {
		defer a.recoverBackground()
		paths, err := openFiles(options)
		if err != nil || len(paths) == 0 {
			return
		}
		_, err = loadSoundFile(paths[0])
		a.update(func() {
			if err != nil {
				a.notify("error", tr("This sound cannot be used"), filepath.Base(paths[0])+": "+soundFileProblem(err))
				return
			}
			*name, *file = soundOwn, paths[0]
			a.settingsChanged()
			playAgentSound(news, a.settings.agentSound(news))
		})
	}()
}

// tryAgentSound plays the sound chosen for news, and says why when the user's
// own file cannot be played.
func (a *app) tryAgentSound(news agentNews) {
	chosen := a.settings.agentSound(news)
	playAgentSound(news, chosen)
	if chosen.name != soundOwn {
		return
	}
	go func() {
		defer a.recoverBackground()
		if _, err := loadSoundFile(chosen.file); err != nil {
			a.update(func() {
				a.notify("error", tr("This sound cannot be used"), filepath.Base(chosen.file)+": "+soundFileProblem(err)+" "+tr("The bell is played instead."))
			})
		}
	}()
}
