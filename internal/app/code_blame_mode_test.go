package app

import (
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Full-file blame is a mode of the Editor: the next file opened shows it too,
// until the user turns it off.
func TestFullBlameStaysOnWhenAnotherFileOpens(t *testing.T) {
	session := &codeBlameTestSession{lines: []repository.BlameLine{{Hash: strings.Repeat("a", 40), Author: "Ada", Text: "x"}}}
	stubCodeWorkspace(t, map[string]string{"notes.txt": "x\n", "other.txt": "x\n", "third.txt": "x\n"})
	h, calls := menuTestAppWithCalls(t)
	openCodePageForTest(t, h, 3)
	h.app.openCodeFile("notes.txt", 0)
	first := waitForCodeDocument(t, h, "notes.txt")
	session.fakeSession = fakeSession{calls: calls}
	h.app.session = session
	h.app.requestCodeBlame(first)
	h.waitFor(t, "blame", func() bool { return first.blameLoaded })
	h.clickAndSettle(t, "Git Blame")
	if !first.blameFull || !h.app.code.keepBlame {
		t.Fatalf("blame did not turn on: full %v keep %v", first.blameFull, h.app.code.keepBlame)
	}
	h.app.openCodeFile("other.txt", 0)
	second := waitForCodeDocument(t, h, "other.txt")
	h.waitFor(t, "blame on the next file", func() bool { return second.blameFull })

	h.clickAndSettle(t, "Git Blame")
	if second.blameFull || h.app.code.keepBlame {
		t.Fatalf("blame did not turn off: full %v keep %v", second.blameFull, h.app.code.keepBlame)
	}
	h.app.openCodeFile("third.txt", 0)
	third := waitForCodeDocument(t, h, "third.txt")
	if third.blameFull {
		t.Fatal("blame came back after it was turned off")
	}
}

// Letting go where an entry already is, or inside itself, moves nothing.
func TestCodeMoveIsNoopWhereTheEntryAlreadyIs(t *testing.T) {
	for _, c := range []struct {
		source, destination string
		noop                bool
	}{
		{"src/a.go", "src", true},
		{"a.go", "", true},
		{"src/a.go", "src/a.go", true},
		{"src", "src", true},
		{"src", "src/inner", true},
		{"src/a.go", "docs", false},
		{"src", "srcs", false},
		{"a.go", "src", false},
	} {
		if got := codeMoveIsNoop(c.source, c.destination); got != c.noop {
			t.Errorf("%q into %q: noop %v, want %v", c.source, c.destination, got, c.noop)
		}
	}
}
