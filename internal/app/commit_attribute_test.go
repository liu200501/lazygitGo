package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestChangeAuthorFormPrefillsValidatesAndRuns(t *testing.T) {
	h, calls := historyHarness(t)
	h.rightClick(t, "Second commit")
	h.chooseMenuItem(t, "Change author")
	h.refresh()
	if !h.app.commitAttribute.open || h.app.commitAttribute.commit.Hash != "c2c2c2c2" {
		t.Fatal("the menu opened no author form for the chosen commit")
	}

	h.app.commitAttribute.value = "not an identity"
	h.refresh()
	if h.app.commitAttributeProblem() == "" {
		t.Fatal("a name without an email was accepted")
	}
	h.app.beginCommitAttribute()
	h.refresh()
	if calls.has("set-author:c2c2c2c2:not an identity") {
		t.Fatal("an invalid identity reached the session")
	}

	h.app.commitAttribute.value = " Ada Lovelace <ada@example.com> "
	h.refresh()
	if err := h.tester.Click("Change author"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the author to change", func() bool {
		return calls.has("set-author:c2c2c2c2:Ada Lovelace <ada@example.com>")
	})
	h.waitFor(t, "the form to close", func() bool { return !h.app.commitAttribute.open })
}

func TestAddCoAuthorFormStartsEmptyAndRuns(t *testing.T) {
	h, calls := historyHarness(t)
	h.rightClick(t, "Second commit")
	h.chooseMenuItem(t, "Add co-author")
	h.refresh()
	if !h.app.commitAttribute.open || h.app.commitAttribute.value != "" {
		t.Fatalf("co-author form open=%v value=%q, want an empty open form", h.app.commitAttribute.open, h.app.commitAttribute.value)
	}
	h.app.commitAttribute.value = "Grace Hopper <grace@example.com>"
	h.refresh()
	if err := h.tester.Click("Add co-author"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the co-author to be added", func() bool {
		return calls.has("co-author:c2c2c2c2:Grace Hopper <grace@example.com>")
	})
}

func TestResetAuthorAsksFirstAndEscapeClosesTheAuthorForm(t *testing.T) {
	h, calls := historyHarness(t)
	h.rightClick(t, "Second commit")
	h.chooseMenuItem(t, "Reset author to me")
	h.refresh()
	if h.app.confirm == nil || calls.has("reset-author:c2c2c2c2") {
		t.Fatal("resetting the author must ask before it rewrites anything")
	}
	if err := h.tester.Click("Reset author"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the author reset", func() bool { return calls.has("reset-author:c2c2c2c2") })
	// Menu items stay disabled until the action finishes.
	h.waitFor(t, "the action to finish", func() bool { return !h.app.actionBusy })

	h.rightClick(t, "Second commit")
	h.chooseMenuItem(t, "Change author")
	h.refresh()
	h.press(t, ui.KeyEscape)
	if h.app.commitAttribute.open {
		t.Fatal("Escape left the author form open")
	}
}
