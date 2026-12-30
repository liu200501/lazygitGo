package termhost

import (
	"bytes"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// What the shells show can be kept in files, so that it is there again after
// the computer restarted. It is off unless the user asks for it, as a screen may
// have secrets on it. The hosts write the files, also while no window is open;
// a marker in the folder tells them to, whichever version they are of.

const (
	// historyLines and historyBytes bound what is kept of a shell.
	historyLines = 5000
	historyBytes = 1 << 20
	// historyAge is how long the file of a shell that nobody asked for stays.
	historyAge = 30 * 24 * time.Hour
)

var (
	// historyEvery is how often a shell that showed something new is saved.
	historyEvery = 20 * time.Second
	// historySettles is how long after a shell ended its file goes. Shells also
	// end because the computer shuts down, and then the host has no such time.
	historySettles = 5 * time.Second
)

// Reports is the folder where agents note their conversations.
func (s Store) Reports() string { return filepath.Join(s.Dir, "reports") }

func historyFolder(dir string) string { return filepath.Join(dir, "history") }
func historyMarker(dir string) string { return filepath.Join(historyFolder(dir), "on") }

func historyFile(dir, id string) string {
	if raw, err := hex.DecodeString(id); err != nil || len(raw) == 0 {
		return ""
	}
	return filepath.Join(historyFolder(dir), id+".ansi")
}

// KeepHistory says whether hosts write down what their shells show. Off, what
// was written is removed.
func (s Store) KeepHistory(on bool) error {
	if s.Dir == "" {
		return nil
	}
	if !on {
		// A host that is just writing one adds to the folder as it goes, until
		// the marker is gone.
		_ = os.Remove(historyMarker(s.Dir))
		var err error
		for range 10 {
			if err = os.RemoveAll(historyFolder(s.Dir)); err == nil {
				return nil
			}
			time.Sleep(20 * time.Millisecond)
		}
		return err
	}
	if _, err := os.Stat(historyMarker(s.Dir)); err == nil {
		return nil
	}
	if err := os.MkdirAll(historyFolder(s.Dir), 0o700); err != nil {
		return err
	}
	return os.WriteFile(historyMarker(s.Dir), nil, 0o600)
}

// After has the next shell that is opened begin with what the one of that ID
// showed, if it was kept.
func (s Store) After(id string) Store {
	s.past = id
	return s
}

func (s Store) forgetHistory(id string) {
	if file := historyFile(s.Dir, id); file != "" {
		_ = os.Remove(file)
	}
}

// saveHistories writes down what the shells show that showed something new.
func (h *host) saveHistories() {
	if h.dir == "" {
		return
	}
	if _, err := os.Stat(historyMarker(h.dir)); err != nil {
		return
	}
	h.mu.Lock()
	sessions := make([]*session, 0, len(h.sessions))
	for _, s := range h.sessions {
		sessions = append(sessions, s)
	}
	h.mu.Unlock()
	for _, s := range sessions {
		if !s.fresh.Swap(false) {
			continue
		}
		// Empty while a program has the whole screen: what was before stands.
		shown, err := s.screen.get(screenQuery{Op: askHistory}, 5*time.Second)
		if err != nil {
			s.fresh.Store(true)
			continue
		}
		if text := pastOf(shown); len(text) > 0 {
			if err := writeWhole(historyFile(h.dir, s.info.ID), text); err != nil {
				s.fresh.Store(true)
			}
		}
	}
	entries, _ := os.ReadDir(historyFolder(h.dir))
	for _, entry := range entries {
		if info, err := entry.Info(); err == nil && entry.Name() != "on" && time.Since(info.ModTime()) > historyAge && h.find(strings.TrimSuffix(entry.Name(), ".ansi")) == nil {
			_ = os.Remove(filepath.Join(historyFolder(h.dir), entry.Name()))
		}
	}
}

// writeWhole writes a file whole or not at all. Its folder is not made: it is
// gone once the user has turned this off.
func writeWhole(file string, data []byte) error {
	if file == "" {
		return errors.New("no such terminal")
	}
	next, err := os.CreateTemp(filepath.Dir(file), "next-")
	if err != nil {
		return err
	}
	defer os.Remove(next.Name())
	_, err = next.Write(data)
	if closed := next.Close(); err == nil {
		err = closed
	}
	if err != nil {
		return err
	}
	return os.Rename(next.Name(), file)
}

// pastOf is the end of a text, whole lines of it, without empty ones behind.
func pastOf(text []byte) []byte {
	text = bytes.TrimRight(text, " \r\n")
	if len(text) == 0 {
		return nil
	}
	last, _ := LastLines(string(text), historyLines)
	if over := len(last) - historyBytes; over > 0 {
		at := strings.IndexByte(last[over:], '\n')
		if at < 0 {
			return nil
		}
		last = last[over+at+1:]
	}
	return []byte(last)
}

// showPast shows what an earlier shell showed ahead of the new one's output; mu
// is held.
func (s *session) showPast(text []byte) {
	if text = pastOf(text); len(text) == 0 {
		return
	}
	text = bytes.ReplaceAll(bytes.ReplaceAll(text, []byte("\r\n"), []byte("\n")), []byte("\n"), []byte("\r\n"))
	text = append(text, "\x1b[0m\x1b]8;;\x1b\\\r\n"...)
	if runtime.GOOS == "windows" {
		// Its console begins by clearing the screen, so all of it goes above.
		text = append(text, strings.Repeat("\r\n", max(s.size.rows-1, 0))+"\x1b[H"...)
	}
	s.output(text)
}

func (h *host) forgetHistoryLater(id string) {
	file := historyFile(h.dir, id)
	if h.dir == "" || file == "" {
		return
	}
	if _, err := os.Stat(historyMarker(h.dir)); err != nil {
		return
	}
	stopping.Add(1)
	time.AfterFunc(historySettles, func() {
		defer safego.Recover()
		defer stopping.Add(-1)
		_ = os.Remove(file)
	})
}
