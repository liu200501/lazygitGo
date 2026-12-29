package app

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// commitTreeFixture holds README.md, cmd/main.go and, in the newer commit
// only, cmd/new.go.
type commitTreeFixture struct{ fakeSession }

func (f commitTreeFixture) CommitTree(_ context.Context, revision string, folders []string) ([]repository.CommitTreeEntry, error) {
	slices.Sort(folders)
	f.calls.record("tree:" + revision + ":" + strings.Join(folders, ","))
	var entries []repository.CommitTreeEntry
	for _, folder := range folders {
		switch folder {
		case "":
			entries = append(entries, repository.CommitTreeEntry{Path: "README.md"}, repository.CommitTreeEntry{Path: "cmd", Folder: true})
		case "cmd":
			entries = append(entries, repository.CommitTreeEntry{Path: "cmd/main.go"})
			if revision == "c2c2c2c2" {
				entries = append(entries, repository.CommitTreeEntry{Path: "cmd/new.go"})
			}
		}
	}
	return entries, nil
}

func (f commitTreeFixture) CommitTreePaths(_ context.Context, revision string) ([]string, error) {
	f.calls.record("tree-paths:" + revision)
	paths := []string{"README.md", "cmd/main.go"}
	if revision == "c2c2c2c2" {
		paths = append(paths, "cmd/new.go")
	}
	return paths, nil
}

func (f commitTreeFixture) CommitTreeFile(_ context.Context, revision, path string) (repository.CommitTreeFile, error) {
	f.calls.record("tree-file:" + revision + ":" + path)
	if path == "cmd/new.go" && revision != "c2c2c2c2" {
		return repository.CommitTreeFile{Missing: true}, nil
	}
	return repository.CommitTreeFile{Data: []byte("package main // " + revision + " " + path + "\n")}, nil
}

// Each kind of file is told for what it is, and nothing unread passes for text.
func TestCommitTreeTextIsTruthful(t *testing.T) {
	for name, test := range map[string]struct {
		file repository.CommitTreeFile
		text string
		note bool
	}{
		"text":      {file: repository.CommitTreeFile{Data: []byte("a\r\nb")}, text: "a\r\nb"},
		"empty":     {file: repository.CommitTreeFile{}},
		"UTF-16":    {file: repository.CommitTreeFile{Data: []byte("\xff\xfeh\x00i\x00")}, text: "hi"},
		"GB18030":   {file: repository.CommitTreeFile{Data: []byte("\xd6\xd0\xce\xc4\xb2\xe2\xca\xd4\xce\xc4\xbc\xfe\n")}, text: "中文测试文件\n"},
		"binary":    {file: repository.CommitTreeFile{Data: []byte("a\x00b")}, note: true},
		"link":      {file: repository.CommitTreeFile{Data: []byte("target"), Link: true}, note: true},
		"submodule": {file: repository.CommitTreeFile{Submodule: "1111"}, note: true},
		"absent":    {file: repository.CommitTreeFile{Absent: true}, note: true},
		"large":     {file: repository.CommitTreeFile{TooLarge: true}, note: true},
		"missing":   {file: repository.CommitTreeFile{Missing: true}, note: true},
	} {
		text, note, caption := commitTreeText(test.file)
		if string(text) != test.text || (note != "") != test.note || caption != "" {
			t.Errorf("%s: %q, note %q, caption %q", name, text, note, caption)
		}
	}
	if _, _, caption := commitTreeText(repository.CommitTreeFile{Data: []byte("caf\xe9 au lait\n")}); caption == "" {
		t.Error("text in an unknown encoding is shown without a word")
	}
}

func TestCommitTreeSearch(t *testing.T) {
	h, calls := historyHarness(t)
	a := h.app
	a.pathUserData = t.TempDir()
	a.session = commitTreeFixture{a.session.(fakeSession)}
	h.refresh()
	if err := h.tester.Click("Files at this commit"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the root", func() bool { return h.tester.HasText("README.md") })
	if calls.has("tree-paths:c2c2c2c2") {
		t.Fatal("every file was listed before a search")
	}
	search := func(text string) {
		t.Helper()
		if err := h.tester.Click("Search the files at this commit"); err != nil {
			t.Fatal(err)
		}
		h.tester.Key(ui.Ctrl, ui.KeyA)
		if text == "" {
			h.tester.Key(0, ui.KeyBackspace)
		} else {
			h.tester.Type(text)
		}
		h.refresh()
	}
	search("cnw")
	h.waitFor(t, "the match", func() bool { return a.commitTree.rowsFilter == "cnw" })
	if rows := a.commitTree.rows; len(rows) != 1 || rows[0].path != "cmd/new.go" {
		t.Fatalf("the search found %v", rows)
	}
	h.tester.Key(0, ui.KeyEnter)
	h.waitFor(t, "the best match", func() bool { return a.commitTree.shown == "cmd/new.go" && a.commitTree.state != nil })
	h.refresh()
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "tree-search", h.tester)
	}
	search("zzz")
	h.waitFor(t, "no match", func() bool { return h.tester.HasText("No files match this filter") })

	// The search is of the commit on screen, never of the last one.
	search("new")
	h.waitFor(t, "the match again", func() bool { return len(a.commitTree.rows) == 1 })
	h.clickAndSettle(t, "Initial commit")
	h.waitFor(t, "the older commit", func() bool {
		return a.commitTree.hash == "c1c1c1c1" && a.commitTree.rowsFilter == "new" && len(a.commitTree.rows) == 0
	})
	h.clickAndSettle(t, "Second commit")
	h.waitFor(t, "the newer commit", func() bool { return a.commitTree.hash == "c2c2c2c2" && len(a.commitTree.rows) == 1 })

	// The tree comes back open at the chosen file.
	search("")
	h.waitFor(t, "the tree", func() bool {
		row := a.commitTree.selected
		return a.commitTree.rowsFilter == "" && row >= 0 && a.commitTree.rows[row].path == "cmd/new.go" && len(a.commitTree.rows) == 4
	})
}

// Beside the list the details have the same tab, and moving them keeps it.
func TestCommitFileTreeBesideTheList(t *testing.T) {
	h, calls := historyHarness(t)
	a := h.app
	a.pathUserData = t.TempDir()
	a.session = commitTreeFixture{a.session.(fakeSession)}
	h.refresh()
	if calls.has("tree:c2c2c2c2:") {
		t.Fatal("the tree was read before its tab was shown")
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		h.waitFor(t, "the changed files", func() bool { return h.tester.HasText("one.txt") })
		saveScreenshot(t, dir, "beside-changes", h.tester)
	}
	if err := h.tester.Click("Files at this commit"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the root", func() bool { return h.tester.HasText("README.md") })
	h.clickAndSettle(t, "README.md")
	h.waitFor(t, "the file", func() bool { return a.commitTree.state != nil })
	h.refresh()
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "beside-tree", h.tester)
	}
	a.toggleCommitsStacked()
	h.refresh()
	h.waitFor(t, "the tree below", func() bool { return a.commitDetailTab == commitTabFiles && h.tester.HasText("README.md") })
	a.toggleCommitsStacked()
	h.refresh()
	h.waitFor(t, "the tree beside", func() bool { return a.commitFilesTab == 1 && h.tester.HasText("README.md") })
	a.focusPane("commit-files")
	h.refresh()
	h.waitFor(t, "the changed files", func() bool { return a.commitTree.rows == nil && h.tester.HasText("one.txt") })
}

// Turned off in Settings, the details are the diff alone in both layouts, and
// nothing of the tree is read.
func TestCommitTreeTurnedOff(t *testing.T) {
	h, calls := historyHarness(t)
	a := h.app
	a.pathUserData = t.TempDir()
	a.session = commitTreeFixture{a.session.(fakeSession)}
	h.refresh()
	if err := h.tester.Click("Files at this commit"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the tree", func() bool { return h.tester.HasText("README.md") })
	a.showCommitTree(false)
	h.refresh()
	h.waitFor(t, "the diff alone", func() bool { return h.tester.HasText("one.txt") && a.commitTree.rows == nil })
	if _, ok := h.tester.AccessByRole(ui.RoleTab, "Changes"); ok || h.tester.HasText("Files at this commit") {
		t.Fatal("the tabs are still there")
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "tree-off", h.tester)
	}
	a.toggleCommitsStacked()
	h.refresh()
	h.clickAndSettle(t, "Initial commit")
	if _, ok := h.tester.AccessByRole(ui.RoleTab, "Changes"); !ok || h.tester.HasText("Files at this commit") {
		t.Fatal("below the list there should be the Commit and Changes tabs only")
	}
	if calls.has("tree:c1c1c1c1:") {
		t.Fatal("the tree was read while it is off")
	}
	a.showCommitTree(true)
	h.refresh()
	if !h.tester.HasText("Files at this commit") {
		t.Fatal("the tab did not come back")
	}
}

func TestCommitFileTree(t *testing.T) {
	h, calls := historyHarness(t)
	a := h.app
	a.pathUserData = t.TempDir()
	a.session = commitTreeFixture{a.session.(fakeSession)}
	a.settings.CommitsStacked = true
	h.refresh()
	if calls.has("tree:c2c2c2c2:") {
		t.Fatal("the tree was read before its tab was shown")
	}
	if err := h.tester.Click("Files at this commit"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the root", func() bool { return h.tester.HasText("README.md") })
	if h.tester.HasText("main.go") || calls.has("tree:c2c2c2c2:cmd") {
		t.Fatal("a closed folder was read")
	}
	if a.commitTree.rows[0].path != "cmd" {
		t.Fatalf("the folders do not come first: %v", a.commitTree.rows)
	}
	if err := h.tester.Click("Expand directory cmd"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the folder", func() bool { return h.tester.HasText("new.go") })
	h.clickAndSettle(t, "new.go")
	if a.commitTree.shown != a.commitTree.path {
		t.Fatal("the chosen file is not the one being read")
	}
	h.waitFor(t, "the file", func() bool { return a.commitTree.state != nil })
	if text := a.commitTree.state.Buffer.String(); !strings.Contains(text, "c2c2c2c2") || !a.commitTree.state.ReadOnly {
		t.Fatalf("the file reads %q", text)
	}
	h.refresh()
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "stacked-tree", h.tester)
	}

	// Nothing is read or laid out again while nothing changes.
	reads, rows := a.commitTree.version, &a.commitTree.rows[0]
	h.refresh()
	h.refresh()
	if a.commitTree.version != reads || &a.commitTree.rows[0] != rows {
		t.Fatal("an idle refresh worked on the tree again")
	}

	// Another commit keeps the folder open and says that it lacks the file.
	h.clickAndSettle(t, "Initial commit")
	h.waitFor(t, "the other commit", func() bool {
		return a.commitTree.hash == "c1c1c1c1" && h.tester.HasText("main.go") && a.commitTree.note != ""
	})
	if h.tester.HasText("new.go") || !h.tester.HasText("This commit does not have the file.") {
		t.Fatalf("the older commit shows %q", h.texts())
	}
	if !calls.has("tree:c1c1c1c1:,cmd") {
		t.Fatal("the open folder was not read with the root")
	}

	// The files are let go of with the tab.
	tab, _ := h.tester.AccessByRole(ui.RoleTab, "Commit")
	h.tester.ClickAt(ui.Point{X: tab.Bounds.X + tab.Bounds.W/2, Y: tab.Bounds.Y + tab.Bounds.H/2})
	h.refresh()
	if a.commitTree.inside != nil || a.commitTree.rows != nil || a.commitTree.state != nil {
		t.Fatal("the tree is still held")
	}
}
