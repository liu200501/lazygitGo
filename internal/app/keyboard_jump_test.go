package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestJumpLabelsAreUniqueAndNoneBeginsAnother(t *testing.T) {
	for _, n := range []int{0, 1, 26, 27, 60, 200, 600} {
		labels := jumpLabels(n)
		if len(labels) != n {
			t.Fatalf("%d labels for %d places", len(labels), n)
		}
		for i, a := range labels {
			for j, b := range labels {
				if i != j && strings.HasPrefix(b, a) {
					t.Fatalf("%q begins %q", a, b)
				}
			}
		}
	}
}

func TestKeyboardJumpMovesTheFocusAndRunsNothing(t *testing.T) {
	h, _ := historyHarness(t)
	a := h.app
	press := func(mods ui.Modifiers, key ui.Key) {
		h.tester.Key(mods, key)
		h.refresh()
		h.refresh()
	}
	a.focusPane(a.pagePrimaryPane())
	h.refresh()
	list := a.focusedKeyboardPane()
	press(0, ui.KeySemicolon)
	if !a.jump.open || len(a.jump.marks) < 5 {
		t.Fatalf("labels open = %v, %d places", a.jump.open, len(a.jump.marks))
	}
	press(0, ui.KeyEscape)
	if a.jump.open || a.focusedKeyboardPane() != list {
		t.Fatalf("Escape: open = %v, focus = %q, want %q", a.jump.open, a.focusedKeyboardPane(), list)
	}
	press(0, ui.KeySemicolon)
	press(0, ui.Key1)
	if a.jump.open || a.focusedKeyboardPane() != "sidebar" {
		t.Fatalf(";1 focused %q", a.focusedKeyboardPane())
	}
	press(0, ui.KeySemicolon)
	press(0, ui.Key2)
	if a.focusedKeyboardPane() != list {
		t.Fatalf(";2 focused %q, want %q", a.focusedKeyboardPane(), list)
	}
	press(ui.Ctrl, ui.KeySemicolon)
	section := a.workspaceTab
	press(0, ui.Key5)
	if !a.focusButtonHad || a.workspaceTab != section || a.dialogOpen(true, false) {
		t.Fatalf(";5: on a button = %v, section %d, want %d", a.focusButtonHad, a.workspaceTab, section)
	}
	// The focus is on a button now: a key that changes the commit waits.
	head := a.snapshot.HeadHash
	press(0, ui.KeyD)
	if a.confirm != nil || a.snapshot.HeadHash != head {
		t.Fatal("d acted on the commit while the focus was on a toolbar button")
	}
}

func TestHeldKeysDoNotAnswerAQuestion(t *testing.T) {
	h, _ := historyHarness(t)
	a, runs := h.app, 0
	a.askConfirm(confirmRequest{title: "Review", confirmLabel: "Proceed", run: func() { runs++ }})
	h.refresh()
	if !h.tester.Focused("Proceed") {
		t.Fatal("a question that loses nothing did not start on its action")
	}
	h.tester.KeyRepeat(0, ui.KeyEnter)
	h.refresh()
	if a.confirm == nil || runs != 0 {
		t.Fatal("a held Enter answered the question")
	}
	h.tester.Key(0, ui.KeyEnter)
	h.refresh()
	if a.confirm != nil || runs != 1 {
		t.Fatalf("Enter: open = %v, runs = %d", a.confirm != nil, runs)
	}
}

func TestCustomCommandCanAskBeforeRunning(t *testing.T) {
	h, _ := historyHarness(t)
	h.app.runCustomCommandByMenu(customCommandSetting{Name: "Deploy", Command: "echo deploy", Confirm: true})
	h.refresh()
	if h.app.confirm == nil || h.app.confirm.detail != "echo deploy" {
		t.Fatal("the command did not ask first")
	}
}
