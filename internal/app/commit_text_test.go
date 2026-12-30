package app

import (
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

const commitTextSample = "Keep **every** line\nas its author broke it, a List<String> too.\n\n" +
	"- one `flag`\n- two\n\n| Name | Time |\n|---|---|\n| list | 3 ms |\n\n" +
	"```go\nfunc main() {}\n```\n\n![chart](https://example.com/chart.png)\n\n" +
	"Fixes #12\nCo-authored-by: Ada <ada@example.com>"

// Pressing a commit's description selects in it and leaves the shortcuts of a
// single key alone, and the lines of the message stay as they were written.
func TestCommitTextIsForReading(t *testing.T) {
	h, _ := historyHarness(t)
	h.waitFor(t, "the commit diff", func() bool { return h.app.commitDiffState != nil && !h.app.commitDiffLoading })
	h.app.commitDetailMessage.message.Description = commitTextSample
	h.refresh()
	h.refresh()
	shot := func(name string) {
		h.refresh()
		if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
			saveScreenshot(t, dir, "commit-text-"+name, h.tester)
		}
	}
	shot("details")
	text, ok := h.written("Keep every line")
	if !ok {
		t.Fatalf("the description is not shown: %q", h.texts())
	}
	first, _, _ := strings.Cut(text.Value, "as its author")
	if strings.HasSuffix(first, " ") || !strings.Contains(text.Value, "chart") || !strings.Contains(text.Value, "List<String>") {
		t.Errorf("the description reads %q", text.Value)
	}
	h.tester.ClickAt(ui.Point{X: text.Bounds.X + 12, Y: text.Bounds.Y + 8})
	h.refresh()
	if c := h.app.keyWindow; c.FocusTakesText() || !c.FocusSelectsText() {
		t.Errorf("the description pressed: takes text %v, selects %v", c.FocusTakesText(), c.FocusSelectsText())
	}
	h.app.openCommitDescription(repository.Commit{Hash: strings.Repeat("c", 40), Subject: "Subject"}, commitTextSample, false)
	shot("dialog")
	if !h.reads("Keep every line") {
		t.Errorf("the dialog does not show the description: %q", h.texts())
	}
}
