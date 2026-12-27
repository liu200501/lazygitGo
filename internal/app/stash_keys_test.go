package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The saved file's menu names Space and d; they must act on that file alone.
func TestStashFileKeysActOnTheChosenFile(t *testing.T) {
	for key, want := range map[ui.Key]string{ui.KeySpace: "Replace two.txt with its version from WIP: native stash?", ui.KeyD: "Discard two.txt from WIP: native stash?"} {
		h, calls := stashTestApp(t)
		if err := h.tester.Click("Stash"); err != nil {
			t.Fatal(err)
		}
		h.waitFor(t, "the stash files", func() bool { return calls.has("stash-files:0") && len(h.app.stashFiles) == 2 })
		if err := h.tester.Click("two.txt"); err != nil {
			t.Fatal(err)
		}
		h.settle(t)
		h.press(t, key)
		h.refresh()
		if h.app.confirm == nil || !strings.Contains(h.app.confirm.message, want) {
			t.Fatalf("key %v: confirmation = %+v", key, h.app.confirm)
		}
	}
}
