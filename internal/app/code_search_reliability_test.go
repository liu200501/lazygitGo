//go:build linux || darwin || freebsd || netbsd || openbsd || illumos || windows

package app

import (
	"testing"

	"github.com/FleetingEcho/flit/textencoding"
)

// The editor, its saves, Replace All and its undo all keep a file's encoding.
func TestOtherEncodingsSurviveEditing(t *testing.T) {
	const text = "// 注释\nint x; // 修复错误处理\n"
	const changed = "// 注释\nint x; // 修复问题处理\n"
	files := map[string]string{}
	encodings := map[string]textencoding.Encoding{"a.txt": textencoding.GB18030, "b.txt": textencoding.UTF16LEBOM, "c.txt": textencoding.UTF16BE}
	for name, e := range encodings {
		files[name], files["open-"+name] = encodeText(t, text, e), encodeText(t, text, e)
	}
	h := menuTestApp(t)
	root := useRealCodeWorkspace(t, h, files)
	for name := range encodings {
		if got := openRealCodeDocument(t, h, "open-"+name).state.Buffer.String(); got != text {
			t.Fatalf("%s opened as %q", name, got)
		}
	}
	prepareCodeSearchReplacement(t, h, "错误", "问题")
	if len(h.app.code.searchResults) != len(files) {
		t.Fatalf("results: %+v", h.app.code.searchResults)
	}
	h.app.startCodeSearchReplaceAll()
	h.waitFor(t, "replace", func() bool { return !h.app.code.searchReplaceRunning && !h.app.code.searchRunning })
	for name, e := range encodings {
		for _, name := range []string{name, "open-" + name} {
			if got := readCodeReplacementTestFile(t, root, name); got != encodeText(t, changed, e) {
				t.Fatalf("%s = %q; %s", name, got, h.app.code.searchReplaceError)
			}
		}
		document := h.app.code.documents["open-"+name]
		document.state.Buffer.Undo()
		h.app.saveCodeDocument(document)
		if got := readCodeReplacementTestFile(t, root, "open-"+name); got != files["open-"+name] {
			t.Fatalf("open-%s saved as %q; %s", name, got, document.saveError)
		}
	}
	h.app.undoCodeSearchReplace()
	h.waitFor(t, "undo", func() bool {
		for name := range encodings {
			if readCodeReplacementTestFile(t, root, name) != files[name] {
				return false
			}
		}
		return true
	})
}

func TestSearchAddsUnannouncedChangesByItself(t *testing.T) {
	h := menuTestApp(t)
	h.app.pathCache, h.app.pathUserData = t.TempDir(), t.TempDir()
	root := useRealCodeWorkspace(t, h, map[string]string{"a.txt": "needle", "dir/b.txt": "other"})
	h.waitFor(t, "live index", func() bool { return h.app.code.searchIndex.live != nil && !h.app.code.searchIndex.busy })
	defer h.app.resetCodeSearchIndex()
	h.app.code.searchQuery = "needle"
	h.app.beginCodeSearch()
	h.waitFor(t, "first result", func() bool { return !h.app.code.searchRunning && len(h.app.code.searchResults) == 1 })
	live := h.app.code.searchIndex.live
	writeCodeTestFile(t, root, "dir/b.txt", "needle too")
	live.Verify()
	h.waitFor(t, "the changed file", func() bool { return len(h.app.code.searchResults) == 2 })
	writeCodeTestFile(t, root, "dir/c.txt", "needle three")
	h.app.beginCodeSearch()
	h.waitFor(t, "the new file", func() bool { return len(h.app.code.searchResults) == 3 })
}
