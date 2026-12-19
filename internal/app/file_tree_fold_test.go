package app

import (
	"strings"
	"testing"
)

func foldedRows(paths []string, collapsed map[string]bool) []string {
	var out []string
	for _, row := range buildFileTreeRowsCompact(paths, nil, true, collapsed, "t", true) {
		kind := "f"
		if row.isDirectory() {
			kind = "d"
		}
		out = append(out, strings.Repeat(" ", row.depth)+kind+":"+row.name+"|"+row.path)
	}
	return out
}

func equalRows(t *testing.T, got, want []string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("rows:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestSingleFolderChainsShareOneRow(t *testing.T) {
	paths := []string{
		"web/static/js/react_apps/hooks/useToolbar.jsx",
		"web/static/js/react_apps/hooks/useOther.jsx",
		"src/daemon/autod/autod",
		"src/daemon/service/jsonrpc",
		"README.md",
	}
	equalRows(t, foldedRows(paths, nil), []string{
		"d:src/daemon|src/daemon",
		" d:autod|src/daemon/autod",
		"  f:autod|src/daemon/autod/autod",
		" d:service|src/daemon/service",
		"  f:jsonrpc|src/daemon/service/jsonrpc",
		"d:web/static/js/react_apps/hooks|web/static/js/react_apps/hooks",
		" f:useOther.jsx|web/static/js/react_apps/hooks/useOther.jsx",
		" f:useToolbar.jsx|web/static/js/react_apps/hooks/useToolbar.jsx",
		"f:README.md|README.md",
	})
}

func TestAFolderWithAFileOrTwoFoldersDoesNotFold(t *testing.T) {
	// a holds a file as well as b; b holds two folders: neither folds.
	paths := []string{"a/x.txt", "a/b/c/1.txt", "a/b/d/2.txt"}
	equalRows(t, foldedRows(paths, nil), []string{
		"d:a|a",
		" d:b|a/b",
		"  d:c|a/b/c",
		"   f:1.txt|a/b/c/1.txt",
		"  d:d|a/b/d",
		"   f:2.txt|a/b/d/2.txt",
		" f:x.txt|a/x.txt",
	})
}

func TestFoldingFollowsTheDeepestFolderWhenCollapsed(t *testing.T) {
	paths := []string{"a/b/c/1.txt", "a/b/c/2.txt", "z.txt"}
	// The folded row is keyed by the deepest folder; collapsing it hides the files.
	collapsed := map[string]bool{fileTreeCollapseKey("t", "a/b/c"): true}
	equalRows(t, foldedRows(paths, collapsed), []string{
		"d:a/b/c|a/b/c",
		"f:z.txt|z.txt",
	})
	// A stale fold state of a folder that is now part of a row changes nothing.
	stale := map[string]bool{fileTreeCollapseKey("t", "a"): true, fileTreeCollapseKey("t", "a/b"): true}
	if got := foldedRows(paths, stale); len(got) != 4 {
		t.Fatalf("a stale fold hid rows: %v", got)
	}
}

func TestUnfoldedRowsAreUnchangedWhenFoldingIsOff(t *testing.T) {
	paths := []string{"a/b/c/1.txt"}
	rows := buildFileTreeRowsCompact(paths, nil, true, nil, "t", false)
	if len(rows) != 4 || rows[0].name != "a" || rows[2].name != "c" || rows[3].depth != 3 {
		t.Fatalf("plain rows = %+v", rows)
	}
}

func TestChangesRowsUseTheFoldedNameAndKeepTheSourceIndex(t *testing.T) {
	singleFolderFoldingOff.Store(false)
	paths := []string{"a/b/c/1.txt"}
	rows := buildFileTreeRows(paths, true, nil, "t")
	if len(rows) != 2 || rows[0].name != "a/b/c" || rows[1].source != 0 || rows[1].depth != 1 {
		t.Fatalf("rows = %+v", rows)
	}
	row := changeRow{directory: rows[0].path, dirName: rows[0].name}
	if got := changeLabel([]changeRow{row}, 0); got != "a/b/c" {
		t.Fatalf("changeLabel = %q", got)
	}
}

// withoutFolderFolding shows every folder on its own row for a test about the
// rows themselves rather than about folding.
func withoutFolderFolding(t *testing.T) {
	t.Helper()
	singleFolderFoldingOff.Store(true)
	t.Cleanup(func() { singleFolderFoldingOff.Store(false) })
}
