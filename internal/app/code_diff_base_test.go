package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type indexTextSession struct {
	*codeBlameTestSession
	text string
	err  error
}

func (s indexTextSession) IndexText(context.Context, string) (string, error) { return s.text, s.err }

// The editor compares an open file with the index's text, so its gutter marks
// the lines changed since; a file the index lacks has no marks.
func TestCodeEditorComparesTheFileWithTheIndex(t *testing.T) {
	stubCodeWorkspace(t, map[string]string{"notes.txt": "one\nTWO\nthree\n", "new.txt": "x\n"})
	h, calls := menuTestAppWithCalls(t)
	openCodePageForTest(t, h, 2)
	h.app.openCodeFile("notes.txt", 0)
	document := waitForCodeDocument(t, h, "notes.txt")
	base := &codeBlameTestSession{lines: []repository.BlameLine{{Text: "one"}}}
	base.fakeSession = fakeSession{calls: calls}
	h.app.session = indexTextSession{codeBlameTestSession: base, text: "one\ntwo\nthree\n"}
	h.app.requestCodeBlame(document)
	h.waitFor(t, "the index text", func() bool { return document.state.DiffBase != nil })
	if got := document.state.DiffBase.String(); got != "one\ntwo\nthree\n" {
		t.Fatalf("compared with %q", got)
	}

	h.app.session = indexTextSession{codeBlameTestSession: base, err: errors.New("not in the index")}
	h.app.requestCodeBlame(document)
	h.waitFor(t, "the marks to go", func() bool { return document.state.DiffBase == nil })

	h.app.session = indexTextSession{codeBlameTestSession: base, text: strings.Repeat("x", codeDiffBaseLimit+1)}
	h.app.requestCodeBlame(document)
	h.tester.Frame()
	if document.state.DiffBase != nil {
		t.Fatal("a huge index text was compared")
	}
}
