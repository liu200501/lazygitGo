package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

func TestConflictActionStyleAcrossViewportsAndThemes(t *testing.T) {
	const content = "<<<<<<< HEAD\nours\n||||||| base\ncommon\n=======\ntheirs\n>>>>>>> topic\n"
	originalRead, originalWrite := readWorkingFile, writeWorkingFile
	t.Cleanup(func() { readWorkingFile, writeWorkingFile = originalRead, originalWrite })
	readWorkingFile = func(string) ([]byte, error) { return []byte(content), nil }
	writeWorkingFile = func(string, []byte) error { return nil }

	for _, viewport := range []struct{ width, height int }{{1200, 800}, {960, 640}, {720, 800}} {
		for _, dark := range []bool{false, true} {
			for _, style := range []string{conflictActionStyleIcons, conflictActionStyleIconsLabels, conflictActionStyleGuided} {
				name := fmt.Sprintf("%dx%d/dark=%v/%s", viewport.width, viewport.height, dark, style)
				t.Run(name, func(t *testing.T) {
					h, _ := changesTestAppIn(t, []repository.File{{
						Path: "conflict.txt", Status: "UU", Unstaged: true, Tracked: true, HasMergeConflicts: true,
					}}, viewport.width, viewport.height)
					h.app.settings.Theme = "System"
					h.app.settings.ConflictActionStyle = style
					h.tester.SetDark(dark)
					h.waitFor(t, "the styled conflict", func() bool { return h.app.conflictState != nil })
					h.refresh()

					action, actionVisible := matrixAction(t, h, "Use current", "Conflict apply actions", style, viewport.width, viewport.height)
					if actionVisible && !strings.Contains(action.Description, "Keep the current side's hunk") {
						t.Fatalf("Use current description = %q", action.Description)
					}
					if viewport.width == 960 && actionVisible {
						hoverAction(t, h, action, "Keep the current side's hunk")
					}
					disabled, disabledVisible := matrixAction(t, h, "Previous conflict", "Conflict navigation", style, viewport.width, viewport.height)
					if !disabled.Disabled || !strings.Contains(disabled.Description, "Already at the first conflict.") {
						t.Fatalf("Previous conflict disabled explanation = %+v", disabled)
					}
					if viewport.width == 960 && disabledVisible {
						hoverAction(t, h, disabled, "Already at the first conflict.")
					}
				})
			}
		}
	}
}

func TestChangesHunkActionStyleAcrossViewportsAndThemes(t *testing.T) {
	for _, viewport := range []struct{ width, height int }{{1200, 800}, {960, 640}, {720, 800}} {
		for _, dark := range []bool{false, true} {
			for _, style := range []string{conflictActionStyleIcons, conflictActionStyleIconsLabels, conflictActionStyleGuided} {
				name := fmt.Sprintf("%dx%d/dark=%v/%s", viewport.width, viewport.height, dark, style)
				t.Run(name, func(t *testing.T) {
					h, _ := twoHunkChangesApp(t, unstagedTrackedFile())
					h.app.settings.Theme = "System"
					h.app.settings.ConflictActionStyle = style
					h.tester.Resize(float32(viewport.width), float32(viewport.height))
					h.tester.SetDark(dark)
					h.refresh()
					h.refresh()
					h.waitFor(t, "the resized diff", func() bool {
						return h.app.diffState != nil && !h.app.diffLoading && h.app.cancelDiff == nil
					})
					h.refresh()

					action, actionVisible := matrixAction(t, h, "Stage hunk", "Diff hunk actions", style, viewport.width, viewport.height)
					if actionVisible && !strings.Contains(action.Description, "leaving other hunks unstaged") {
						t.Fatalf("Stage hunk description = %q", action.Description)
					}
					disabled, disabledVisible := matrixAction(t, h, "Previous hunk", "Diff hunk actions", style, viewport.width, viewport.height)
					if !disabled.Disabled || !strings.Contains(disabled.Description, "Already at the first diff hunk.") {
						t.Fatalf("Previous hunk disabled explanation = %+v", disabled)
					}
					if viewport.width == 720 && style == conflictActionStyleGuided && (actionVisible || disabledVisible) {
						t.Fatal("guided hunk actions must use the narrow-window Popover instead of clipping visible labels")
					}
					if viewport.width == 960 && actionVisible {
						hoverAction(t, h, action, "leaving other hunks unstaged")
						if disabledVisible {
							hoverAction(t, h, disabled, "Already at the first diff hunk.")
						}
					}
				})
			}
		}
	}
}

func TestSettingsActionStyleIsImmediatePersistentAndModalSafe(t *testing.T) {
	const content = "<<<<<<< HEAD\nours\n=======\ntheirs\n>>>>>>> topic\n"
	originalRead, originalWrite := readWorkingFile, writeWorkingFile
	t.Cleanup(func() { readWorkingFile, writeWorkingFile = originalRead, originalWrite })
	readWorkingFile = func(string) ([]byte, error) { return []byte(content), nil }
	writeWorkingFile = func(string, []byte) error { return nil }

	for _, dark := range []bool{false, true} {
		for _, target := range []string{conflictActionStyleIcons, conflictActionStyleIconsLabels, conflictActionStyleGuided} {
			t.Run(fmt.Sprintf("dark=%v/target=%s", dark, target), func(t *testing.T) {
				h, _ := changesTestAppIn(t, []repository.File{{
					Path: "conflict.txt", Status: "UU", Unstaged: true, Tracked: true, HasMergeConflicts: true,
				}}, 960, 640)
				h.app.pathUserData = t.TempDir()
				h.app.settings.Theme = "System"
				initial := conflictActionStyleIconsLabels
				targetLabel := "Icons"
				otherLabel := "Icons + labels"
				switch target {
				case conflictActionStyleIconsLabels:
					initial = conflictActionStyleIcons
					targetLabel, otherLabel = otherLabel, targetLabel
				case conflictActionStyleGuided:
					initial = conflictActionStyleIcons
					targetLabel = "Guided"
				}
				h.app.settings.ConflictActionStyle = initial
				h.tester.SetDark(dark)
				h.waitFor(t, "the Settings conflict fixture", func() bool { return h.app.conflictState != nil })
				h.app.openSettingsSection(settingsPageBehavior)
				h.refresh()

				if err := h.tester.Click(targetLabel); err != nil {
					t.Fatalf("choose %s: %v; texts=%q", targetLabel, err, h.texts())
				}
				h.refresh()
				if h.app.settings.ConflictActionStyle != target {
					t.Fatalf("immediate action style = %q, want %q", h.app.settings.ConflictActionStyle, target)
				}
				if got := loadAppSettings(h.app.pathUserData).ConflictActionStyle; got != target {
					t.Fatalf("persisted action style = %q, want %q", got, target)
				}
				if selected, ok := h.tester.AccessByRole(ui.RoleRadio, targetLabel); !ok || !selected.Checked {
					t.Fatalf("%s radio is not selected: %+v, found=%v", targetLabel, selected, ok)
				}

				if err := h.tester.Click("Done"); err != nil {
					t.Fatalf("close Settings: %v", err)
				}
				h.refresh()
				h.refresh()
				if h.app.settingsUI.open {
					t.Fatal("Settings stayed open")
				}
				if _, found := h.tester.AccessByRole(ui.RoleDialog, "Settings"); found {
					t.Fatal("the dismissed Settings dialog stayed in the accessibility tree")
				}
				actionPresentationSize(t, h, "Use current", target, 960, 640)

				// Reopening rebuilds the modal with current state. Selecting the
				// other segment and returning again must not touch a stale element.
				h.app.openSettingsSection(settingsPageBehavior)
				h.refresh()
				if selected, ok := h.tester.AccessByRole(ui.RoleRadio, targetLabel); !ok || !selected.Checked {
					t.Fatalf("reopened %s radio is stale: %+v, found=%v", targetLabel, selected, ok)
				}
				if err := h.tester.Click(otherLabel); err != nil {
					t.Fatalf("switch back to %s: %v", otherLabel, err)
				}
				h.refresh()
				if err := h.tester.Click("Done"); err != nil {
					t.Fatalf("close rebuilt Settings: %v", err)
				}
				h.refresh()
				h.refresh()
				action := actionPresentationSize(t, h, "Use current", initial, 960, 640)
				bounds := action.Bounds
				h.tester.ClickAt(ui.Point{X: bounds.X + bounds.W/2, Y: bounds.Y + bounds.H/2})
				h.refresh()
				if got := h.app.conflictState.text(); got != "ours\n" {
					t.Fatalf("returned conflict action wrote %q, want ours", got)
				}
			})
		}
	}
}

func TestContextHelpExplainsConflictActionsWithoutInventedShortcuts(t *testing.T) {
	a := newApp(fakeOpener{})
	a.settings.ConflictActionStyle = conflictActionStyleGuided
	a.state = stateReady
	a.workspaceTab = sectionChanges
	a.conflictState = newConflictState("conflict.txt", "<<<<<<< HEAD\nours\n=======\ntheirs\n>>>>>>> topic\n", 0)
	a.conflictStageTab = 3
	a.openCurrentKeybindings()
	tester := ui.NewTester(a.keybindingsModal, 960, 640)
	t.Cleanup(tester.Close)
	redraw()
	tester.Frame()
	for _, text := range []string{
		"Undo resolution restores Result to before the last hunk pick. It does not change the index or Git operation history; Undo can also reverse Restore initial conflict.",
		"Restore initial conflict resets Result to the conflict first opened, including markers removed by earlier picks. It does not reset a branch, index, or commit.",
		"Mark resolved stages the file exactly as it is. Combined conflict diffs cannot use Stage hunk or Discard hunk; resolve the conflict or choose a whole-file action instead.",
		"Undo unsaved Result text, or the last hunk resolution when Result has no unsaved edits",
	} {
		if !tester.HasText(text) {
			t.Errorf("conflict Context help is missing %q", text)
		}
	}
	for _, group := range a.visibleKeyBindingGroups() {
		switch group.title {
		case "Everywhere":
			for _, binding := range group.bindings {
				if binding.keys == "Ctrl+Shift+Z" || binding.keys == "z" || binding.keys == "Z" {
					t.Errorf("Result help advertises unavailable Git history key %+v", binding)
				}
			}
		case "Changes":
			keys := 0
			for _, binding := range group.bindings {
				if binding.keys != "" {
					keys++
				}
				if binding.keys == "s" || binding.keys == "d" || binding.keys == "Space" {
					t.Errorf("Result help advertises ordinary Changes key %+v", binding)
				}
			}
			if keys != 4 {
				t.Errorf("Result Changes help has %d shortcuts, want its four real conflict chords", keys)
			}
		}
	}
	for _, binding := range a.changesActionHelp() {
		if binding.keys != "" {
			t.Errorf("explanatory action unexpectedly claims shortcut %q", binding.keys)
		}
	}
}

func TestContextHelpExplainsOrdinaryHunkTargets(t *testing.T) {
	a := newApp(fakeOpener{})
	a.state = stateReady
	a.workspaceTab = sectionChanges
	a.openCurrentKeybindings()
	tester := ui.NewTester(a.keybindingsModal, 960, 640)
	t.Cleanup(tester.Close)
	redraw()
	tester.Frame()
	for _, text := range []string{
		"Stage hunk applies only the current hunk to the index. Unstage hunk reverses only that index hunk and leaves its content in the working tree.",
		"Discard hunk asks for confirmation, removes only the current working-tree hunk, leaves the index untouched, and can be undone with Ctrl+Z.",
	} {
		if !tester.HasText(text) {
			t.Errorf("ordinary Changes Context help is missing %q", text)
		}
	}
	for _, group := range a.visibleKeyBindingGroups() {
		if group.title != "Changes" {
			continue
		}
		for _, binding := range group.bindings {
			switch binding.keys {
			case "F7 / Shift+F7", "Alt+1 / Alt+2", "Alt+3 / Alt+4", "Alt+Z":
				t.Errorf("ordinary Changes help advertises conflict-only key %+v", binding)
			}
		}
	}
}
