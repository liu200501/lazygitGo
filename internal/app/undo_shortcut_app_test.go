package app

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The whole path a user takes: click Stage on a file, press Ctrl+Z, read what
// the dialog says it will undo, accept, and find the file unstaged again with
// its content untouched.
func TestRealAppCtrlZUndoesAStageFromTheKeyboard(t *testing.T) {
	for _, path := range []string{"a.txt", "new.txt"} {
		t.Run(path, func(t *testing.T) {
			dir, session := newStagingRepo(t)
			before := runGitIn(t, dir, "status", "--porcelain=v1")
			h := newFileRecoveryApp(t, dir, session)
			h.app.confirm = nil
			if path != "a.txt" {
				// Row buttons show on the chosen row, so choose the file first.
				if err := h.tester.Click(path); err != nil {
					t.Fatalf("choose %s: %v", path, err)
				}
				h.settle(t)
				h.refresh()
				h.waitFor(t, path+" chosen", func() bool {
					change, ok := h.app.selectedChange()
					return ok && change.file.Path == path
				})
				h.refresh()
			}
			if err := h.tester.Click("Stage " + path); err != nil {
				t.Fatalf("Stage: %v; texts=%q", err, h.texts())
			}
			h.waitFor(t, "file staged", func() bool {
				if h.app.actionBusy {
					return false
				}
				for _, file := range h.app.snapshot.Files {
					if file.Path == path && file.Staged {
						return true
					}
				}
				return false
			})
			content, _ := os.ReadFile(filepath.Join(dir, path))

			h.tester.Key(ui.Ctrl, ui.KeyZ)
			h.waitFor(t, "Ctrl+Z dialog", func() bool { return h.app.confirm != nil })
			if h.app.confirm == nil || h.app.confirm.message != trf("Undo %s?", "Stage "+path) {
				t.Fatalf("Ctrl+Z dialog = %#v, want it to name %q", h.app.confirm, "Stage "+path)
			}
			h.refresh()
			if err := h.tester.Click("Undo"); err != nil {
				t.Fatalf("confirm Undo: %v; texts=%q", err, h.texts())
			}
			h.waitFor(t, "the file is unstaged again", func() bool {
				if h.app.actionBusy {
					return false
				}
				for _, file := range h.app.snapshot.Files {
					if file.Path == path && file.Staged {
						return false
					}
				}
				return true
			})
			if got := runGitIn(t, dir, "status", "--porcelain=v1"); got != before {
				t.Fatalf("status after Ctrl+Z = %q, want %q", got, before)
			}
			if got, _ := os.ReadFile(filepath.Join(dir, path)); !bytes.Equal(got, content) {
				t.Fatalf("Ctrl+Z changed the file: %q", got)
			}
			// A second Ctrl+Z must not offer the same change again.
			h.refresh()
			if record, ok := h.app.latestUndoableRecord(); ok && record.Summary == "Stage "+path {
				t.Fatalf("the undone stage is still offered: %#v", record)
			}
		})
	}
}

func TestRealAppCtrlZPutsAResolvedConflictBack(t *testing.T) {
	dir, session := newAddAddConflict(t)
	path := "conflict.txt"
	originalFile := readRecoveryFile(t, dir, path)
	originalIndex := runGitIn(t, dir, "ls-files", "--stage", "-z", "--", path)
	h := newFileRecoveryApp(t, dir, session)
	h.app.confirm = nil
	if err := h.tester.Click("Use current " + path); err != nil {
		t.Fatal(err)
	}
	h.confirmAttentionForTest(t)
	h.waitFor(t, "resolved", func() bool {
		return !h.app.actionBusy && h.app.actionError == "" && !hasConflictedFiles(h.app.snapshot.Files) && len(h.app.snapshot.FileRecoveries) == 1
	})

	h.tester.Key(ui.Ctrl, ui.KeyZ)
	h.waitFor(t, "Ctrl+Z dialog", func() bool { return h.app.confirm != nil })
	if h.app.confirm == nil || h.app.confirm.message != path {
		t.Fatalf("Ctrl+Z after Use current = %#v, want the file's restore dialog", h.app.confirm)
	}
	h.refresh()
	if err := h.tester.Click("Restore unresolved"); err != nil {
		t.Fatalf("confirm: %v; texts=%q", err, h.texts())
	}
	h.waitFor(t, "conflict restored", func() bool {
		return !h.app.actionBusy && h.app.actionError == "" && hasConflictedFiles(h.app.snapshot.Files)
	})
	if got := readRecoveryFile(t, dir, path); !bytes.Equal(got, originalFile) {
		t.Fatalf("restored bytes = %q", got)
	}
	if got := runGitIn(t, dir, "ls-files", "--stage", "-z", "--", path); got != originalIndex {
		t.Fatalf("restored index = %q", got)
	}
}

// Discarding is the change a user most fears losing: Ctrl+Z must bring the
// file back exactly, tracked edit or untracked file alike.
func TestRealAppCtrlZBringsBackADiscardedFile(t *testing.T) {
	for _, path := range []string{"a.txt", "new.txt"} {
		t.Run(path, func(t *testing.T) {
			dir, session := newStagingRepo(t)
			before := runGitIn(t, dir, "status", "--porcelain=v1")
			content, _ := os.ReadFile(filepath.Join(dir, path))
			h := newFileRecoveryApp(t, dir, session)
			h.app.confirm = nil
			if path != "a.txt" {
				if err := h.tester.Click(path); err != nil {
					t.Fatal(err)
				}
				h.settle(t)
				h.refresh()
				h.waitFor(t, path+" chosen", func() bool {
					change, ok := h.app.selectedChange()
					return ok && change.file.Path == path
				})
				h.refresh()
			}
			if err := h.tester.Click("Discard " + path); err != nil {
				t.Fatalf("Discard: %v; texts=%q", err, h.texts())
			}
			h.waitFor(t, "discard confirmation", func() bool { return h.app.confirm != nil })
			h.refresh()
			if err := h.tester.Click("Discard"); err != nil {
				t.Fatalf("confirm Discard: %v", err)
			}
			h.waitFor(t, "file discarded", func() bool {
				if h.app.actionBusy {
					return false
				}
				for _, file := range h.app.snapshot.Files {
					if file.Path == path {
						return false
					}
				}
				return true
			})
			if _, err := os.Stat(filepath.Join(dir, path)); path == "new.txt" && err == nil {
				t.Fatal("untracked file was not discarded")
			}

			h.tester.Key(ui.Ctrl, ui.KeyZ)
			h.waitFor(t, "Ctrl+Z dialog", func() bool { return h.app.confirm != nil })
			want := trf("Undo %s?", "Discard "+path)
			if h.app.confirm == nil || h.app.confirm.message != want {
				t.Fatalf("Ctrl+Z dialog = %#v, want %q", h.app.confirm, want)
			}
			h.refresh()
			if err := h.tester.Click("Undo"); err != nil {
				t.Fatalf("confirm Undo: %v", err)
			}
			h.waitFor(t, "file back", func() bool {
				if h.app.actionBusy {
					return false
				}
				got, err := os.ReadFile(filepath.Join(dir, path))
				return err == nil && bytes.Equal(got, content)
			})
			if got := runGitIn(t, dir, "status", "--porcelain=v1"); got != before {
				t.Fatalf("status after Ctrl+Z = %q, want %q", got, before)
			}
		})
	}
}

// Staging says so, and the notice carries an Undo button that opens the same
// dialog as Ctrl+Z, so the shortcut does not have to be discovered.
func TestStageNoticeOffersUndoThatOpensTheCtrlZDialog(t *testing.T) {
	dir, session := newStagingRepo(t)
	h := newFileRecoveryApp(t, dir, session)
	h.app.confirm = nil
	if err := h.tester.Click("Stage a.txt"); err != nil {
		t.Fatal(err)
	}
	label := tr("Undo") + " (Ctrl+Z)"
	h.waitFor(t, "the Staged notice with its Undo button", func() bool {
		h.refresh()
		return slices.Contains(h.texts(), trf("Staged %s", "a.txt")) && slices.Contains(h.texts(), label)
	})
	if err := h.tester.Click(label); err != nil {
		t.Fatalf("notice Undo: %v; texts=%q", err, h.texts())
	}
	h.waitFor(t, "the undo dialog", func() bool { return h.app.confirm != nil })
	if want := trf("Undo %s?", "Stage a.txt"); h.app.confirm.message != want {
		t.Fatalf("dialog = %q, want %q", h.app.confirm.message, want)
	}
}
