package app

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui/editor"
)

func TestMoveBookmarkOffsetFollowsEdits(t *testing.T) {
	tests := []struct {
		name    string
		offset  int
		changes []editor.Change
		want    int
	}{
		{"edit after it leaves it", 20, []editor.Change{{OldStart: 30, OldEnd: 30, NewStart: 30, NewEnd: 35}}, 20},
		{"lines added above push it down", 20, []editor.Change{{OldStart: 5, OldEnd: 5, NewStart: 5, NewEnd: 15}}, 30},
		{"lines removed above pull it up", 20, []editor.Change{{OldStart: 5, OldEnd: 15, NewStart: 5, NewEnd: 5}}, 10},
		{"a line opened right above it pushes it down", 20, []editor.Change{{OldStart: 20, OldEnd: 20, NewStart: 20, NewEnd: 21}}, 21},
		{"deleting its own line lands where the text was", 20, []editor.Change{{OldStart: 15, OldEnd: 30, NewStart: 15, NewEnd: 15}}, 15},
	}
	for _, test := range tests {
		if got := moveBookmarkOffset(test.offset, test.changes); got != test.want {
			t.Errorf("%s: offset %d, want %d", test.name, got, test.want)
		}
	}
}

func TestRelocateBookmarkFindsTheLineByItsText(t *testing.T) {
	lines := []string{"a", "b", "  target ", "c", "target"}
	line := func(i int) string { return lines[i] }
	if got := relocateBookmark(line, len(lines), codeBookmark{Line: 3, Text: "target"}); got != 2 {
		t.Errorf("nearest match = %d, want 2", got)
	}
	if got := relocateBookmark(line, len(lines), codeBookmark{Line: 1, Text: "gone"}); got != 1 {
		t.Errorf("unmatched text keeps its line, got %d", got)
	}
	if got := relocateBookmark(line, len(lines), codeBookmark{Line: 99}); got != 4 {
		t.Errorf("past the end clamps, got %d", got)
	}
}

func TestNormalizeBookmarksKeepsOnePerLine(t *testing.T) {
	got := normalizeBookmarks([]codeBookmark{{Line: 4}, {Line: 2}, {Line: 4, Label: "kept"}})
	if len(got) != 2 || got[0].Line != 2 || got[1].Line != 4 || got[1].Label != "kept" {
		t.Fatalf("normalized = %+v", got)
	}
}

func TestBookmarkStoreRoundTrips(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bookmarks.json")
	store := loadBookmarkStore(path)
	store.set("/work/repo", "a.go", []codeBookmark{{Line: 3, Label: "entry", Text: "func main() {"}})
	again := loadBookmarkStore(path)
	if got := again.get("/work/repo", "a.go"); !reflect.DeepEqual(got, []codeBookmark{{Line: 3, Label: "entry", Text: "func main() {"}}) {
		t.Fatalf("read back %+v", got)
	}
	again.set("/work/repo", "a.go", nil)
	if got := loadBookmarkStore(path).get("/work/repo", "a.go"); len(got) != 0 {
		t.Fatalf("cleared bookmarks came back: %+v", got)
	}
}

func TestNormalizeBookmarksKeepsAStartOverAnEnd(t *testing.T) {
	got := normalizeBookmarks([]codeBookmark{{Line: 4, End: true}, {Line: 4}, {Line: 9, End: true}})
	if len(got) != 2 || got[0].End || !got[1].End {
		t.Fatalf("got %+v", got)
	}
}

func TestRemovingTheLastBookmarkLeavesTheBookmarkedList(t *testing.T) {
	stubCodeWorkspace(t, map[string]string{"a.txt": "one\ntwo\n", "b.txt": "x\n"})
	h := menuTestApp(t)
	openCodePageForTest(t, h, 2)
	h.app.openCodeFile("a.txt", 0)
	doc := waitForCodeDocument(t, h, "a.txt")
	h.refresh()
	h.app.toggleCodeBookmark(doc, 1)
	h.app.setExplorerScope(scopeBookmarked)
	if got := h.app.code.explorer.paths; len(got) != 1 || got[0] != "a.txt" {
		t.Fatalf("bookmarked list = %v", got)
	}
	h.app.toggleCodeBookmark(doc, 1)
	if got := h.app.code.explorer.paths; len(got) != 0 {
		t.Fatalf("the list still shows %v after the bookmark was removed", got)
	}
}
