package app

import (
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"
)

func TestHostedMarkdown(t *testing.T) {
	for in, want := range map[string]string{
		"plain\r\ntext":                     "plain\ntext",
		"a <!-- bot --> b":                  "a  b",
		"> [!warning]\n> Careful":           "> [!warning]\n> **Warning**\n> Careful",
		"a\n<br />\n\nb<br>c":               "a\n\n\nb<br>c",
		"see [[page]] and `[[code]]`":       `see \[\[page]] and ` + "`[[code]]`",
		"<img src=\"https://e.com/a.png\">": "![image](<https://e.com/a.png>)",
		"```\n> [!NOTE]\n[[x]]\n```":        "```\n> [!NOTE]\n[[x]]\n```",
	} {
		if got := hostedMarkdown(in, issueRules{}); got != want {
			t.Errorf("%q\n got %q\nwant %q", in, got, want)
		}
	}
}

func TestCommitTextMarkdown(t *testing.T) {
	for in, want := range map[string]string{
		"a List<String> and `Map<K>`":                 `a List\<String> and ` + "`Map<K>`",
		"the <div class=\"x\"> overflows":             `the \<div class="x"> overflows`,
		"<details><summary>a</summary>b</details>":    "<details><summary>a</summary>b</details>",
		"By A <a@b.c>, <https://e.com><br>":           "By A <a@b.c>, <https://e.com><br>",
		"![chart](https://e.com/a.png)":               "[chart](https://e.com/a.png)",
		"[![ci](https://e.com/a.svg)](https://e.com)": "[ci](https://e.com)",
		"see\n\n    List<String>\n":                   "see\n\n    List<String>\n",
		"- a\n    - List<String>":                     "- a\n    - List\\<String>",
	} {
		if got := commitTextMarkdown(in); got != want {
			t.Errorf("%q\n got %q\nwant %q", in, got, want)
		}
	}
}

// A box pressed is found by its number, so the text and what shows of it must
// agree on what is a task.
func TestWrittenTasks(t *testing.T) {
	const text = "- [ ] one\r\n* [x] two\r\n\r\n```\r\n- [ ] code\r\n```\r\n<!--\r\n- [ ] hidden\r\n-->\r\n> 1. [X] three\r\n\r\n- [] none\r\n- [link](u)\r\n  - [ ] nested `- [ ] x`\r\n"
	marks := writtenTasks(text)
	if shown := shownTasks(mdeditor.NewDocument(hostedMarkdown(text, issueRules{}))); len(marks) != 4 || shown != 4 {
		t.Fatalf("%d tasks are written and %d show, want 4", len(marks), shown)
	}
	got, ok := withTask(text, 3, true)
	if !ok || got != strings.Replace(text, "- [ ] nested", "- [x] nested", 1) {
		t.Errorf("ticked %v: %q", ok, got)
	}
	got, ok = withTask(text, 2, false)
	if !ok || got != strings.Replace(text, "[X] three", "[ ] three", 1) {
		t.Errorf("cleared %v: %q", ok, got)
	}
	for _, task := range []int{-1, 1, 4} {
		if got, ok := withTask(text, task, true); ok || got != text {
			t.Errorf("task %d changed the text to %q", task, got)
		}
	}
}

// Pressing the box of a task saves the description with it, and nothing else.
func TestDescriptionTaskIsTicked(t *testing.T) {
	const body = "Before\n\n- [ ] one\n- [ ] two\n"
	w := newHostedWork(t, func(w *hostedWork) {
		feature(w)
		w.git("push", "-q", w.host.bare("octo/app"), "HEAD:refs/heads/feature/add-login")
		w.host.openPull("octo/app", "feature/add-login", "main", "Logging in", body)
	})
	w.app.setWorkspaceTab(sectionPullRequests)
	w.until("the request", func() bool { return w.app.changeRequests.detail != nil && w.app.canEditRequest() })
	w.refresh()
	press := func(line float32) {
		t.Helper()
		written, ok := w.written("Before")
		if !ok {
			t.Fatalf("no description: %q", w.texts())
		}
		at := written.Bounds
		w.tester.ClickAt(ui.Point{X: at.X + 10, Y: at.Y + at.H - line})
	}
	press(9)
	w.until("the change", func() bool { return len(w.host.changes("PATCH", "/1")) > 0 && !w.app.changeRequests.mutationBusy })
	w.until("the new text", func() bool {
		d := w.app.changeRequests.detail
		return d != nil && strings.Contains(d.Description, "- [x] two")
	})
	if got := w.host.pulls[0]["body"]; got != "Before\n\n- [ ] one\n- [x] two" {
		t.Errorf("the server has %q", got)
	}
	w.refresh()
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "description-task", w.tester)
	}
}
