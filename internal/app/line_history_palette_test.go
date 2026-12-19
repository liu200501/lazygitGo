package app

import (
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestParseLineReference(t *testing.T) {
	tests := []struct {
		text string
		want typedLineReference
		ok   bool
	}{
		{"kernel/user.c:241-261", typedLineReference{path: "kernel/user.c", first: 241, last: 261}, true},
		{"kernel/user.c:241", typedLineReference{path: "kernel/user.c", first: 241, last: 241}, true},
		{"user.c:261-241", typedLineReference{path: "user.c", first: 241, last: 261}, true},
		{"user.c:12:5", typedLineReference{path: "user.c", first: 12, last: 12}, true},
		{"a/b.go#L10-L20", typedLineReference{path: "a/b.go", first: 10, last: 20}, true},
		{"a/b.go#L7", typedLineReference{path: "a/b.go", first: 7, last: 7}, true},
		{`"my dir/a b.txt":3-4`, typedLineReference{path: "my dir/a b.txt", first: 3, last: 4}, true},
		{"a.go:3 branch:origin/main", typedLineReference{path: "a.go", first: 3, last: 3, ref: "origin/main"}, true},
		{"a.go:3 branch:--evil", typedLineReference{}, false},
		{"a.go:3 something", typedLineReference{}, false},
		{"a.go:0", typedLineReference{}, false},
		{"a.go", typedLineReference{}, false},
		{"step three", typedLineReference{}, false},
		{"-x.go:3", typedLineReference{}, false},
	}
	for _, test := range tests {
		got, ok := parseLineReference(test.text)
		if ok != test.ok || got != test.want {
			t.Errorf("parseLineReference(%q) = %+v, %v; want %+v, %v", test.text, got, ok, test.want, test.ok)
		}
	}
}

// A pasted reference to lines of a file offers their history in the palette,
// and a file that is only the end of a path is found.
func TestPaletteOffersTheHistoryOfTypedLines(t *testing.T) {
	h, calls := guardedTestApp(t, nil)
	h.app.code.files = []string{"kernel/user.c", "kernel/sys.c", "lib/user.c"}
	h.app.code.filesLoaded = true
	s := newShell(nil)
	s.tabs = []*tab{{app: h.app}}
	s.active = 0
	s.palette.open = true

	s.palette.query = "kernel/user.c:2-3"
	candidates := s.commandPaletteCandidates()
	var found []commandCandidate
	for _, candidate := range candidates {
		if candidate.Label == lineHistoryLabel {
			found = append(found, candidate)
		}
	}
	if len(found) != 1 || found[0].Detail != "kernel/user.c:2-3" {
		t.Fatalf("candidates for a full path: %+v", found)
	}
	if result := s.invokeCommand(found[0].ID); !result.Accepted() {
		t.Fatalf("invocation: %+v", result)
	}
	h.waitFor(t, "the line history", func() bool { return h.app.lineHistory.open && len(h.app.lineHistory.changes) == 1 })
	if !calls.has("lines:kernel/user.c:2-3") || s.palette.open {
		t.Fatalf("calls %q, palette open %v", calls.all(), s.palette.open)
	}

	s.palette.open = true
	s.palette.query = "user.c:5 branch:origin/main"
	var details []string
	for _, candidate := range s.commandPaletteCandidates() {
		if candidate.Label == lineHistoryLabel {
			details = append(details, candidate.Detail)
		}
	}
	if len(details) != 2 || !strings.HasSuffix(details[0], "· origin/main") {
		t.Fatalf("candidates for the end of a path: %q", details)
	}

	s.palette.query = "nothing/here.c:5"
	for _, candidate := range s.commandPaletteCandidates() {
		if candidate.Label == lineHistoryLabel {
			t.Fatalf("a file that is not in the repository was offered: %+v", candidate)
		}
	}
	_ = repository.ErrLinesGone
}
