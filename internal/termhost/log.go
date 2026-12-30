package termhost

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

const (
	// logsKept is how many logs of hosts that are gone stay, the newest.
	logsKept = 5
	// screensLogLimit bounds what one emulators' process adds to the log, which
	// is where in the library it ended, and screensLogAll what all of them do.
	screensLogLimit = 64 << 10
	screensLogAll   = 4 << 20
)

// logPath is a host's own log, which the next host leaves alone: it says why
// this one ended.
func (s Store) logPath(host string) string {
	return filepath.Join(s.Dir, "host-"+strings.TrimSuffix(host, ".sock")+".log")
}

// endedWell is what a host writes that ends as it should.
const endedWell = "lazygitGo terminals: ended"

// Crashed is the log of a host that ended with shells, by a fault or by force,
// and "" for one that ended as it should, or of which that is not known. One
// whose socket is still there has not ended: without shells it waits for the
// next (IdleWait). Asking for the shells removes the socket of a dead one.
func (s Store) Crashed(host string) string {
	if _, err := os.Lstat(s.Path(host)); err == nil {
		return ""
	}
	path := s.logPath(host)
	text, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(text), endedWell) {
		return ""
	}
	return path
}

// openLog makes the log of a host about to start, and removes old ones.
func (s Store) openLog(host string) *os.File {
	files, _ := filepath.Glob(filepath.Join(s.Dir, "host-*.log"))
	type old struct {
		path string
		at   int64
	}
	var gone []old
	running := s.sockets()
	for _, file := range files {
		info, err := os.Stat(file)
		if err != nil || slices.ContainsFunc(running, func(name string) bool { return s.logPath(name) == file }) {
			continue
		}
		gone = append(gone, old{file, info.ModTime().UnixNano()})
	}
	slices.SortFunc(gone, func(a, b old) int { return int(min(max(b.at-a.at, -1), 1)) })
	for i, log := range gone {
		if i >= logsKept {
			_ = os.Remove(log.path)
		}
	}
	log, err := os.OpenFile(s.logPath(host), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil // no reason to go without the host
	}
	return log
}

// boundedLog passes on the first of what is written to it, and takes the rest.
type boundedLog struct {
	to   io.Writer
	left int
}

var (
	screensLogged   int
	screensLoggedMu sync.Mutex
)

func (l *boundedLog) Write(p []byte) (int, error) {
	screensLoggedMu.Lock()
	defer screensLoggedMu.Unlock()
	if n := min(len(p), l.left, screensLogAll-screensLogged); n > 0 {
		l.left -= n
		screensLogged += n
		_, _ = l.to.Write(p[:n])
	}
	return len(p), nil
}
