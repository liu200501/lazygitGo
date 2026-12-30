package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// What the editor makes of a text, with a word added at the end, keeps the
// blocks nobody touched.
func TestDraftKeepsUntouchedBlocks(t *testing.T) {
	for _, test := range []struct{ name, was, editor, want string }{
		{"list", "* one\n* two\n\nend", "- one\n- two\n\nend.", "* one\n* two\n\nend."},
		{"start", "3. one\n4. two\n\nend", "1. one\n2. two\n\nend.", "3. one\n4. two\n\nend."},
		{"crlf", "__b__\r\n\r\nend", "**b**\n\nend.", "__b__\n\nend."},
		{"picture", "<img src=\"https://x.y/z.png\" width=\"200\">\n\nend", "![image](https://x.y/z.png)\n\nend.", "<img src=\"https://x.y/z.png\" width=\"200\">\n\nend."},
		{"changed", "* one\n* two\n\n* * *\n\nend", "- one\n- too\n\n---\n\nend", "- one\n- too\n\n* * *\n\nend"},
		{"fence", "Title\n=====\n\n```suggestion\na\n\nb\n```\n\nend", "# Title\n\n```suggestion\na\n\nb\n```\n\nend.", "Title\n=====\n\n```suggestion\na\n\nb\n```\n\nend."},
		{"nothing before", "", "- one", "- one"},
		{"all removed", "* one", "", ""},
	} {
		source := draftSource{text: test.was}
		if got := source.keep(test.editor); got != test.want {
			t.Errorf("%s: %q, want %q", test.name, got, test.want)
		}
	}
}

func TestEditingARequestKeepsItsPictures(t *testing.T) {
	const picture = `See <img src="https://x.y/z.png" width="200">`
	w := reviewedWork(t, "me", func(w *hostedWork) { w.host.pulls[0]["body"] = picture + "\r\n\r\n* one\r\n* two\r\n\r\nend" })
	w.click("Edit request")
	edit := &w.app.changeRequests.editor
	w.click("Description")
	if edit.changed() {
		t.Fatalf("changed by looking at it: %q", edit.edit.Body)
	}
	// The end of the text, on macOS and elsewhere.
	w.tester.Key(ui.Cmd, ui.KeyEnd)
	w.tester.Key(ui.Cmd, ui.KeyDown)
	w.tester.Type(".")
	w.until("the text", func() bool { return edit.changed() })
	if got, want := strings.TrimSpace(edit.edit.Body), picture+"\n\n* one\n* two\n\nend."; got != want {
		t.Errorf("wrote %q, want %q", got, want)
	}
}
