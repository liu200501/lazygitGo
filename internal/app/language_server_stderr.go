package app

import (
	"slices"
	"strings"
	"sync"
)

// A server that cannot start usually says why on stderr only: a toolchain
// without the component, or a missing runtime. The end of it is kept for the
// error shown in the status panel.

const languageServerStderrLimit = 4096

type languageServerStderr struct {
	mu   sync.Mutex
	tail []byte
}

func (w *languageServerStderr) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.tail = append(w.tail, data...)
	if extra := len(w.tail) - languageServerStderrLimit; extra > 0 {
		w.tail = w.tail[:copy(w.tail, w.tail[extra:])]
	}
	return len(data), nil
}

// lastLines are the last few different lines, oldest first. A failing wrapper
// may repeat the same ones many times.
func (w *languageServerStderr) lastLines() string {
	w.mu.Lock()
	lines := strings.Split(strings.ToValidUTF8(string(w.tail), ""), "\n")
	w.mu.Unlock()
	var last []string
	for i := len(lines) - 1; i >= 0 && len(last) < 3; i-- {
		if line := strings.TrimSpace(lines[i]); line != "" && !slices.Contains(last, line) {
			last = append(last, line)
		}
	}
	slices.Reverse(last)
	return strings.Join(last, "\n")
}
