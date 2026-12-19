package app

import (
	"strings"
	"testing"
)

func TestCompareCommitPrefillsRefsAndStartsImmediately(t *testing.T) {
	tests := []struct {
		name     string
		parent   bool
		wantFrom string
		wantTo   string
		wantCall string
	}{
		{
			name:     "commit against HEAD",
			wantFrom: "c2c2c2c2",
			wantTo:   "HEAD",
			wantCall: "compare-files:c2c2c2c2:HEAD:false:3",
		},
		{
			name:     "first parent against commit",
			parent:   true,
			wantFrom: "c1c1c1c1",
			wantTo:   "c2c2c2c2",
			wantCall: "compare-files:c1c1c1c1:c2c2c2c2:false:3",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h, calls := menuTestAppWithCalls(t)
			h.app.compareCommit(h.app.snapshot.Commits[0], test.parent)

			if h.app.workspaceTab != sectionCompare {
				t.Fatal("the comparison page did not open")
			}
			if h.app.compare.from != test.wantFrom || h.app.compare.to != test.wantTo {
				t.Fatalf("draft refs = %q to %q, want %q to %q",
					h.app.compare.from, h.app.compare.to, test.wantFrom, test.wantTo)
			}
			if h.app.compare.appliedFrom != test.wantFrom || h.app.compare.appliedTo != test.wantTo {
				t.Fatalf("applied refs = %q to %q, want an immediate comparison",
					h.app.compare.appliedFrom, h.app.compare.appliedTo)
			}
			if !h.app.compare.filesLoading {
				t.Fatal("compareCommit returned without starting its file-list read")
			}
			h.waitFor(t, "the immediate comparison", func() bool {
				return calls.has(test.wantCall) && len(h.app.compare.files) > 0 && !h.app.compare.filesLoading
			})
		})
	}
}

func TestCompareRootCommitToParentIsNoOp(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	root := h.app.snapshot.Commits[len(h.app.snapshot.Commits)-1]
	if len(root.Parents) != 0 {
		t.Fatal("test fixture's last commit is not a root commit")
	}

	h.app.compareCommit(root, true)

	if h.app.compare.from != "" || h.app.compare.to != "" || h.app.compare.filesLoading {
		t.Fatalf("root-parent comparison changed comparison state: %#v", h.app.compare)
	}
	for _, call := range calls.all() {
		if strings.HasPrefix(call, "compare-files:") {
			t.Fatalf("root-parent comparison started a read: %q", calls.all())
		}
	}
}
