package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// restoreSafetyJournal selects the default for this test and restores it
// afterward, so no other test inherits an explicit choice.
func restoreSafetyJournal(t *testing.T) {
	t.Helper()
	repository.SetSafetyJournalEnabled(false)
	t.Cleanup(func() { repository.SetSafetyJournalEnabled(false) })
}

// The Safety Journal page starts at the essential level, and its
// three-part choice changes it, asking first.
func TestJournalPageChoosesTheSafetyJournalLevel(t *testing.T) {
	restoreSafetyJournal(t)
	h, _ := changesTestApp(t, unstagedTrackedFile())
	h.app.pathUserData = t.TempDir()
	openRecoveryForTest(t, h)
	level := func(want repository.SafetyLevel) {
		t.Helper()
		saved := loadAppSettings(h.app.pathUserData)
		if h.app.settings.safetyLevel() != want || repository.CurrentSafetyLevel() != want || saved.safetyLevel() != want {
			t.Fatalf("level: settings %v, in force %v, saved %v; want %v",
				h.app.settings.safetyLevel(), repository.CurrentSafetyLevel(), saved.safetyLevel(), want)
		}
	}
	choose := func(label string) {
		t.Helper()
		if err := h.tester.Click(label); err != nil {
			t.Fatalf("choose %q: %v; texts %q", label, err, h.texts())
		}
		h.refresh()
	}

	if h.app.settings.safetyLevel() != repository.SafetyEssential {
		t.Fatal("the journal should start essential")
	}
	choose("Safety journal: Full")
	// It asks first, saying what it costs, and stays as it was until then.
	if !h.app.showSafetyJournalWarning || h.app.settings.safetyLevel() != repository.SafetyEssential {
		t.Fatalf("choosing full did not ask first: %q", h.texts())
	}
	h.clickButton(t, "Turn it on")
	h.refresh()
	level(repository.SafetyFull)
	choose("Safety journal: Off")
	if !h.app.showSafetyJournalWarning || !h.tester.HasText("Ctrl+Z will not undo staging or discarded changes, and a hard reset cannot be recovered.") {
		t.Fatalf("choosing off did not ask first: %q", h.texts())
	}
	h.clickButton(t, "Turn it off")
	h.refresh()
	level(repository.SafetyOff)
	choose("Safety journal: Essential")
	if !h.app.showSafetyJournalWarning || h.app.settings.safetyLevel() != repository.SafetyOff {
		t.Fatalf("choosing essential did not ask first: %q", h.texts())
	}
	h.clickButton(t, "Switch")
	h.refresh()
	level(repository.SafetyEssential)
}

// Settings has the same choice, on the Behavior page.
func TestBehaviorSettingsChooseTheSafetyJournalLevel(t *testing.T) {
	restoreSafetyJournal(t)
	h := menuTestApp(t)
	h.app.pathUserData = t.TempDir()
	h.app.openSettingsSection(settingsPageBehavior)
	h.refresh()
	scrollSettingIntoView(t, h.tester, h.refresh, "Safety journal")
	if err := h.tester.Click("Safety journal: Full"); err != nil {
		t.Fatalf("choose full in Settings: %v", err)
	}
	h.refresh()
	h.clickButton(t, "Turn it on")
	h.refresh()
	if saved := loadAppSettings(h.app.pathUserData); saved.safetyLevel() != repository.SafetyFull {
		t.Fatal("the Settings choice was not saved")
	}
}

// An entry shows what ran and when without repeating the repository's path on
// every row.
func TestJournalRowsLeaveOutTheRepositoryPath(t *testing.T) {
	h, _ := changesTestApp(t, unstagedTrackedFile())
	h.app.snapshot.Operations = []repository.OperationRecord{
		recoverableJournalRecord("row-one", "Stash WIP on main"),
	}
	h.app.snapshot.Operations[0].Branch = "main"
	h.app.snapshot.Operations[0].Worktree = h.app.snapshot.Root
	openRecoveryForTest(t, h)
	for _, text := range h.texts() {
		if strings.Contains(text, " · main") && strings.Contains(text, h.app.snapshot.Root) {
			t.Fatalf("a row repeats the repository path %q: %q", h.app.snapshot.Root, text)
		}
	}
	if !hasTextContaining(h.texts(), " · main") {
		t.Fatalf("the journal row shows no time and branch: %q", h.texts())
	}
	if !h.tester.HasText("Stash WIP on main") {
		t.Fatalf("the journal row is missing: %q", h.texts())
	}
}

func hasTextContaining(texts []string, part string) bool {
	for _, text := range texts {
		if strings.Contains(text, part) {
			return true
		}
	}
	return false
}

// Leaving the question unanswered, by Not now, Escape or a click outside, leaves
// the journal as it was: the choice is the user's.
func TestTheSafetyJournalStaysUnlessTheQuestionIsAnswered(t *testing.T) {
	for _, dismiss := range []string{"Not now", "Escape", "outside"} {
		t.Run(dismiss, func(t *testing.T) {
			restoreSafetyJournal(t)
			h := menuTestApp(t)
			h.app.pathUserData = t.TempDir()
			h.app.setSafetyJournal(repository.SafetyFull)
			h.refresh()
			if !h.app.showSafetyJournalWarning || (h.app.settings.safetyLevel() != repository.SafetyEssential) {
				t.Fatalf("the journal was not asked about: question=%v on=%v", h.app.showSafetyJournalWarning, (h.app.settings.safetyLevel() != repository.SafetyEssential))
			}
			switch dismiss {
			case "Not now":
				h.clickButton(t, "Not now")
			case "Escape":
				h.press(t, ui.KeyEscape)
			default:
				h.tester.ClickAt(ui.Point{X: 5, Y: 5})
			}
			h.refresh()
			if h.app.showSafetyJournalWarning {
				t.Fatalf("%s did not close the question", dismiss)
			}
			if (h.app.settings.safetyLevel() != repository.SafetyEssential) || repository.SafetyJournalEnabled() {
				t.Fatalf("%s left the journal on", dismiss)
			}
			if saved := loadAppSettings(h.app.pathUserData); saved.safetyLevel() != repository.SafetyEssential {
				t.Fatalf("%s saved the journal as on", dismiss)
			}
		})
	}
}
