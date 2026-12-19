package app

import "testing"

// The header names how a file's lines end, flags a mix, and converts them all
// to the ending chosen.
func TestCodeHeaderShowsAndConvertsLineEndings(t *testing.T) {
	stubCodeWorkspace(t, map[string]string{"crlf.txt": "a\r\nb\r\n", "mixed.txt": "a\r\nb\nc\n"})
	h, _ := menuTestAppWithCalls(t)
	h.app.settings.ShowLineEndings = true
	openCodePageForTest(t, h, 2)
	h.app.openCodeFile("crlf.txt", 0)
	document := waitForCodeDocument(t, h, "crlf.txt")
	h.tester.Frame()
	if got := codeLineEnding(document); got != "CRLF" || !h.tester.HasText("CRLF") {
		t.Fatalf("a CRLF file shows %q: %q", got, h.texts())
	}
	h.clickAndSettle(t, "Line endings")
	h.clickAndSettle(t, "LF")
	if got := codeLineEnding(document); got != "LF" || !document.state.Buffer.Modified() {
		t.Fatalf("after converting: %q, modified %v", got, document.state.Buffer.Modified())
	}
	if !h.tester.HasText("LF") || h.tester.HasText("CRLF") {
		t.Fatalf("the header still shows the old ending: %q", h.texts())
	}

	h.app.openCodeFile("mixed.txt", 0)
	mixed := waitForCodeDocument(t, h, "mixed.txt")
	h.tester.Frame()
	if got := codeLineEnding(mixed); got != "Mixed" || !h.tester.HasText("Mixed") {
		t.Fatalf("a mixed file shows %q: %q", got, h.texts())
	}
}

// With the setting off the header has no line-ending button, and the palette's
// commands convert the open file all the same.
func TestLineEndingButtonIsHiddenUntilTheSettingIsOn(t *testing.T) {
	stubCodeWorkspace(t, map[string]string{"crlf.txt": "a\r\nb\r\n"})
	h, _ := menuTestAppWithCalls(t)
	openCodePageForTest(t, h, 1)
	h.app.openCodeFile("crlf.txt", 0)
	document := waitForCodeDocument(t, h, "crlf.txt")
	h.tester.Frame()
	if h.tester.HasText("CRLF") {
		t.Fatalf("the line ending shows with the setting off: %q", h.texts())
	}
	h.app.convertCodeLineEndings(document, "\n")
	if got := codeLineEnding(document); got != "LF" {
		t.Fatalf("the command left %q", got)
	}
}
