// Package crashlog keeps what went wrong in the app on this computer: the
// crash that ended an earlier run, and the faults this one contained. Nothing
// is sent anywhere.
package crashlog

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	// crashName is the file MyGo has the Go runtime write a fatal crash to.
	crashName    = "crash.log"
	sessionName  = "session.json"
	faultsName   = "faults.log"
	oldFaults    = "faults.1.log"
	crashPattern = "crash-*.log"

	maxCrash     = 1 << 20
	maxFaults    = 1 << 20
	maxStack     = 64 << 10
	keptCrashes  = 5
	sameFaults   = 3   // a fault can come back with every frame
	sessionFault = 200 // faults one run writes at most
)

// Log writes to the app's logs folder. A nil Log does nothing.
type Log struct {
	dir, version string
	redact       func(string) string
	previous     string

	mu    sync.Mutex
	seen  map[string]int
	total int
}

type session struct {
	Version string    `json:"version"`
	Started time.Time `json:"started"`
}

// Start opens the log in dir. Call it before MyGo runs, which appends to
// crash.log and empties a large one: a crash found there is moved to a file of
// its own, with the version that crashed. redact takes secrets out of all that
// is written.
func Start(dir, version string, redact func(string) string) *Log {
	l := &Log{dir: dir, version: version, redact: redact, seen: map[string]int{}}
	l.keepCrash()
	if data, err := json.Marshal(session{Version: version, Started: time.Now()}); err == nil {
		_ = os.WriteFile(filepath.Join(dir, sessionName), data, 0o600)
	}
	return l
}

// Previous is the file of the crash that ended the run before this one, or "".
func (l *Log) Previous() string {
	if l == nil {
		return ""
	}
	return l.previous
}

func (l *Log) keepCrash() {
	path := filepath.Join(l.dir, crashName)
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return
	}
	text, err := readStart(path, maxCrash)
	if err != nil {
		return
	}
	last := session{Version: "unknown"}
	if data, err := os.ReadFile(filepath.Join(l.dir, sessionName)); err == nil {
		_ = json.Unmarshal(data, &last)
	}
	var out strings.Builder
	fmt.Fprintf(&out, "lazygitGo %s (%s/%s) ended unexpectedly at %s\n", last.Version, runtime.GOOS, runtime.GOARCH, stamp(info.ModTime()))
	if !last.Started.IsZero() {
		fmt.Fprintf(&out, "It was started at %s\n", stamp(last.Started))
	}
	out.WriteString("\n" + l.redact(text))
	if info.Size() > maxCrash {
		out.WriteString("\n[the rest was left out]\n")
	}
	target := filepath.Join(l.dir, "crash-"+info.ModTime().Format("20060102-150405")+".log")
	if err := os.WriteFile(target, []byte(out.String()), 0o600); err != nil {
		return // crash.log stays, for the next start
	}
	_ = os.Truncate(path, 0)
	l.previous = target
	crashes := l.crashes()
	for _, old := range crashes[min(len(crashes), keptCrashes):] {
		_ = os.Remove(old)
	}
}

// crashes are the kept crash files, newest first.
func (l *Log) crashes() []string {
	files, _ := filepath.Glob(filepath.Join(escapeGlob(l.dir), crashPattern))
	slices.Sort(files)
	slices.Reverse(files)
	return files
}

// Fault records a panic that was contained. It never panics itself.
func (l *Log) Fault(value any, stack []byte) {
	if l == nil {
		return
	}
	defer func() { _ = recover() }()
	message := fmt.Sprint(value)
	if len(message) > 4<<10 {
		message = message[:4<<10] + "…"
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.seen[message] >= sameFaults || l.total >= sessionFault {
		return
	}
	l.seen[message]++
	l.total++
	entry := fmt.Sprintf("%s lazygitGo %s (%s/%s)\n%s\n", stamp(time.Now()), l.version, runtime.GOOS, runtime.GOARCH, message)
	entry = l.redact(entry + string(stack[:min(len(stack), maxStack)]))
	path := filepath.Join(l.dir, faultsName)
	if info, err := os.Stat(path); err == nil && info.Size() > maxFaults {
		old := filepath.Join(l.dir, oldFaults)
		_ = os.Remove(old)
		_ = os.Rename(path, old)
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer file.Close()
	_, _ = io.WriteString(file, strings.TrimRight(entry, "\n")+"\n\n")
}

// Write adds the kept crashes and the latest faults to a report.
func (l *Log) Write(w io.Writer) error {
	if l == nil {
		_, err := io.WriteString(w, "== Crashes ==\n\nThere is no log folder.\n")
		return err
	}
	var out bytes.Buffer
	out.WriteString("== Crashes ==\n\n")
	crashes := l.crashes()
	for _, path := range crashes {
		text, err := readStart(path, maxCrash+4<<10)
		if err != nil {
			text = "could not be read: " + err.Error()
		}
		fmt.Fprintf(&out, "-- %s --\n%s\n\n", filepath.Base(path), strings.TrimSpace(text))
	}
	if len(crashes) == 0 {
		out.WriteString("None.\n\n")
	}
	out.WriteString("== Contained faults ==\n\n")
	l.mu.Lock()
	text, err := readEnd(filepath.Join(l.dir, faultsName), maxFaults/2)
	l.mu.Unlock()
	switch {
	case errors.Is(err, fs.ErrNotExist), err == nil && strings.TrimSpace(text) == "":
		text = "None."
	case err != nil:
		text = "could not be read: " + err.Error()
	}
	out.WriteString(strings.TrimSpace(text) + "\n")
	_, err = w.Write(out.Bytes())
	return err
}

func stamp(t time.Time) string { return t.Format("2006-01-02 15:04:05 -07:00") }

func readStart(path string, limit int64) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, limit))
	return string(data), err
}

// readEnd reads the last limit bytes, from the start of a line.
func readEnd(path string, limit int64) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", err
	}
	from := max(0, info.Size()-limit)
	if _, err := file.Seek(from, io.SeekStart); err != nil {
		return "", err
	}
	data, err := io.ReadAll(io.LimitReader(file, limit))
	if from > 0 {
		if _, rest, found := bytes.Cut(data, []byte("\n")); found {
			data = rest
		}
	}
	return string(data), err
}

func escapeGlob(dir string) string {
	if runtime.GOOS == "windows" {
		return dir // its separator is the escape character elsewhere
	}
	return strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`).Replace(dir)
}
