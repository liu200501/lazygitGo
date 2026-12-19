package app

import (
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestIgnoreSelectedFileRoutesOnlyUntrackedUnstagedFiles(t *testing.T) {
	tests := []struct {
		name  string
		file  repository.File
		local bool
		want  string
	}{
		{
			name: "untracked file uses gitignore",
			file: repository.File{Path: "scratch.txt", Status: "??", Unstaged: true, Added: true},
			want: "ignore:scratch.txt",
		},
		{
			name:  "local ignore uses exclude",
			file:  repository.File{Path: "notes.txt", Status: "??", Unstaged: true, Added: true},
			local: true,
			want:  "exclude:notes.txt",
		},
		{
			name: "tracked unstaged file is ineligible",
			file: repository.File{Path: "tracked.txt", Status: " M", Unstaged: true, Tracked: true},
		},
		{
			name: "staged file is ineligible even without tracked flag",
			file: repository.File{Path: "staged.txt", Status: "A ", Staged: true, Added: true},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h, calls := changesTestApp(t, []repository.File{test.file})
			selected := changeRowIndex(h.app.changeRows, test.file.Path, test.file.Staged)
			if selected < 0 {
				t.Fatalf("fixture has no selected row for %#v", test.file)
			}
			h.app.selectedFile = selected

			h.app.ignoreSelectedFile(test.local)

			if test.want == "" {
				if h.app.actionBusy {
					t.Fatal("an ineligible file started a repository action")
				}
				for _, call := range calls.all() {
					if strings.HasPrefix(call, "ignore:") || strings.HasPrefix(call, "exclude:") {
						t.Fatalf("an ineligible file caused %q", call)
					}
				}
				return
			}

			h.waitFor(t, "the ignore operation", func() bool { return calls.has(test.want) })
			other := "exclude:" + test.file.Path
			if test.local {
				other = "ignore:" + test.file.Path
			}
			if test.want == other {
				t.Fatalf("test fixture does not distinguish global and local routing")
			}
			if calls.has(other) {
				t.Fatalf("ignore used the wrong destination: %q", calls.all())
			}
		})
	}
}

func TestRestoreSelectedHistoricalFileWaitsForConfirmationAndUsesSelection(t *testing.T) {
	h, calls := historyHarness(t)
	h.waitFor(t, "the historical files", func() bool { return len(h.app.commitFiles) == 2 })

	// Choose the root commit and its second file directly, so a failure cannot
	// accidentally pass by restoring the fixture's default commit or file.
	h.app.selectedCommit = 1
	h.app.selectedCommitFile = 1
	commit := h.app.snapshot.Commits[1]
	file := h.app.commitFiles[1]
	wantCall := "restore:" + commit.Hash + ":" + file.Path

	h.app.confirmRestoreSelectedHistoricalFile()
	if h.app.confirm == nil {
		t.Fatal("historical restore did not ask for confirmation")
	}
	if !h.app.confirm.destructive || h.app.confirm.confirmLabel != "Restore file" {
		t.Fatalf("unexpected confirmation request: %#v", h.app.confirm)
	}
	if !strings.Contains(h.app.confirm.message, file.Path) || !strings.Contains(h.app.confirm.message, commit.ShortHash) {
		t.Fatalf("confirmation does not identify the selected commit and file: %q", h.app.confirm.message)
	}
	for _, call := range calls.all() {
		if strings.HasPrefix(call, "restore:") {
			t.Fatalf("historical restore ran before confirmation: %q", calls.all())
		}
	}

	h.refresh()
	if err := h.tester.Click("Restore file"); err != nil {
		t.Fatalf("confirm historical restore: %v", err)
	}
	h.waitFor(t, "the selected historical restore", func() bool { return calls.has(wantCall) })
	for _, call := range calls.all() {
		if strings.HasPrefix(call, "restore:") && call != wantCall {
			t.Fatalf("restore used the wrong commit or path: %q, want only %q", calls.all(), wantCall)
		}
	}
}
