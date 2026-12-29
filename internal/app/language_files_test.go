package app

import (
	"context"
	"fmt"
	"image/png"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func testSourceFiles() repository.SourceFiles {
	return repository.SourceFiles{Tree: "t1", Languages: []string{"Go", "Markdown", "Shell"}, Files: []repository.SourceFile{
		{Path: "README.md", Lines: 50, Bytes: 9000, Language: 1},
		{Path: "internal/app/view.go", Lines: 900, Bytes: 4000, Language: 0},
		{Path: "internal/app/view_test.go", Lines: 300, Bytes: 2000, Language: 0, Test: true},
		{Path: "internal/app/notes.md", Lines: 20, Bytes: 100, Language: 1},
		{Path: "internal/git/run.go", Lines: 400, Bytes: 1000, Language: 0},
		{Path: "main.go", Lines: 30, Bytes: 300, Language: 0},
		{Path: "scripts/Build.sh", Lines: 10, Bytes: 90, Language: 2},
	}}
}

func TestLanguageAnswer(t *testing.T) {
	t.Parallel()
	index := newSourceIndex(testSourceFiles())
	names := func(answer languageAnswer) string {
		var out []string
		for _, entry := range answer.Entries {
			out = append(out, fmt.Sprintf("%s=%d", entry.Name, entry.Lines))
		}
		return strings.Join(out, " ")
	}
	for name, c := range map[string]struct {
		query   languageQuery
		entries string
		scope   int
	}{
		"top":            {languageQuery{}, "internal=1620 README.md=50 main.go=30 scripts=10", 7},
		"by size":        {languageQuery{measure: measureSize}, "README.md=50 internal=1620 main.go=30 scripts=10", 7},
		"by files":       {languageQuery{measure: measureFiles}, "internal=1620 README.md=50 main.go=30 scripts=10", 7},
		"in a folder":    {languageQuery{folder: "internal"}, "app=1220 git=400", 4},
		"without tests":  {languageQuery{folder: "internal", tests: testsLeftOut}, "app=920 git=400", 3},
		"only tests":     {languageQuery{tests: testsAlone}, "internal=300", 1},
		"one language":   {languageQuery{languages: map[string]bool{"Markdown": true}}, "README.md=50 internal=20", 7},
		"two languages":  {languageQuery{languages: map[string]bool{"Markdown": true, "Shell": true}}, "README.md=50 internal=20 scripts=10", 7},
		"searched":       {languageQuery{filter: "APP view"}, "internal=1200", 2},
		"with backslash": {languageQuery{filter: `scripts\build`}, "scripts=10", 1},
		"files": {languageQuery{list: listFiles, measure: measureFiles, folder: "internal"},
			"app/view.go=900 git/run.go=400 app/view_test.go=300 app/notes.md=20", 4},
		"nothing": {languageQuery{filter: "absent"}, "", 0},
	} {
		answer := index.answer(c.query)
		if got := names(answer); got != c.entries || answer.Scope.Files != c.scope {
			t.Errorf("%s: %q of %d files, want %q of %d", name, got, answer.Scope.Files, c.entries, c.scope)
		}
		var sum languageAmount
		for _, entry := range answer.Entries {
			sum.Lines, sum.Bytes, sum.Files = sum.Lines+entry.Lines, sum.Bytes+entry.Bytes, sum.Files+entry.Files
		}
		if sum != answer.Total {
			t.Errorf("%s: the entries hold %+v, the total is %+v", name, sum, answer.Total)
		}
	}
	folder := index.answer(languageQuery{}).Entries[0]
	if len(folder.Languages) != 2 || folder.Languages[0].Name != "Go" || folder.Languages[0].Lines != 1600 || folder.Languages[1].Lines != 20 {
		t.Errorf("a folder's languages are %+v", folder.Languages)
	}
}

func TestLanguageFilesWordsAreTranslated(t *testing.T) {
	for _, choice := range i18n.Choices[1:] {
		for _, word := range []string{"Explore folders and files by language", "Languages", "Close the languages", "Search folders and files",
			"Search folders and files, such as src/app", "What is listed", "Folders", "Files", "Tests", "All code", "Without tests", "Only tests",
			"Count in", "Lines", "Size", "File count", "%s files", "%s lines", "Filter by language", "Clear", "Show all languages", "Folders and files",
			"No source files found", "Reading the files…", "Could not read the languages", "The lines could not be counted, so sizes are shown.",
			"Counts the last commit, with comments and blank lines. Folders such as vendor and node_modules are left out."} {
			if i18n.Catalog(choice.Code)[word] == "" {
				t.Errorf("%s lacks %q", choice.Code, word)
			}
		}
	}
}

type sourceSession struct {
	fakeSession
	files repository.SourceFiles
	err   error
	reads *atomic.Int32
}

func (s sourceSession) SourceFiles(_ context.Context, known string) (repository.SourceFiles, bool, error) {
	if s.err != nil || known == s.files.Tree {
		return repository.SourceFiles{}, s.err == nil, s.err
	}
	s.reads.Add(1)
	return s.files, false, nil
}

func (s sourceSession) LanguageStats(context.Context) (repository.LanguageStats, error) {
	return repository.LanguageStats{Languages: []repository.LanguageShare{{Name: "Go", Bytes: 7300, Files: 4},
		{Name: "Markdown", Bytes: 9100, Files: 2}, {Name: "Shell", Bytes: 90, Files: 1}}, TotalBytes: 16490, TotalFiles: 7}, nil
}

func TestLanguageFilesDialog(t *testing.T) {
	modalMotionEnabled = false
	defer func() { modalMotionEnabled = true }()
	files := testSourceFiles()
	root := "/work/project"
	// LANGUAGE_FILES_REPO names a repository to take pictures of instead, into
	// LANGUAGE_FILES_SHOTS.
	if path := os.Getenv("LANGUAGE_FILES_REPO"); path != "" {
		root = path
		session, err := (repository.Opener{}).Open(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		if files, _, err = session.(sourceFilesSession).SourceFiles(t.Context(), ""); err != nil {
			t.Fatal(err)
		}
	}
	shell, tt, updated := newShellTester(t, repository.Snapshot{Root: root})
	openShellRepo(t, shell, tt, updated, root)
	tt.Resize(1280, 860)
	a := shell.activeApp()
	reads := &atomic.Int32{}
	a.session = sourceSession{files: files, reads: reads}
	a.setWorkspaceTab(sectionOverview)
	a.refreshCockpit()
	frames := func() {
		for range 4 {
			redraw()
			tt.Frame()
		}
	}
	until := func(what string, done func() bool) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); !done(); {
			if time.Now().After(deadline) {
				t.Fatalf("waited for %s: %q", what, tt.Texts())
			}
			updated.waitForUpdate(t)
			frames()
		}
	}
	shot := func(name string) {
		if dir := os.Getenv("LANGUAGE_FILES_SHOTS"); dir != "" {
			f, err := os.Create(dir + "/" + name + ".png")
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
		}
	}
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err, tt.Texts())
		}
		frames()
	}
	until("the card", func() bool { return a.cockpit.insights.langLoaded })
	frames()
	if reads.Load() != 0 {
		t.Fatal("the files were read before the dialog opened")
	}
	shot("card")
	state := &a.languageFiles
	click("Explore folders and files by language")
	until("the files", func() bool { return state.index != nil })
	shot("folders")
	if os.Getenv("LANGUAGE_FILES_REPO") != "" {
		click("Without tests")
		for range 2 {
			a.openLanguageEntry(state.answer.Entries[slices.IndexFunc(state.answer.Entries, func(e languageEntry) bool { return e.Folder })])
			frames()
		}
		shot("inside")
		click("Files")
		shot("files")
		a.askLanguageFiles(func(query *languageQuery) { query.folder, query.filter = "", "nothing like this" })
		frames()
		shot("nothing")
		return
	}
	lists := func(want ...string) {
		t.Helper()
		var got []string
		for _, entry := range state.answer.Entries {
			got = append(got, entry.Name)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("listed %q, want %q", got, want)
		}
		for _, name := range want {
			if _, ok := tt.Find(name); !ok {
				t.Fatalf("%q is not shown: %q", name, tt.Texts())
			}
		}
	}
	lists("internal", "README.md", "main.go", "scripts")
	click("internal")
	lists("app", "git")
	click("app")
	lists("view.go", "view_test.go", "notes.md")
	click("Without tests")
	lists("view.go", "notes.md")
	click("project")
	click("All code")
	click("Search folders and files")
	tt.Type("notes")
	frames()
	if state.query.filter != "notes" {
		t.Fatalf("the search has %q, not what was typed", state.query.filter)
	}
	lists("internal")
	tt.Key(0, ui.KeyEscape)
	frames()
	if state.open {
		tt.Key(0, ui.KeyEscape)
		frames()
	}
	if state.open {
		t.Fatal("Escape left the dialog open")
	}

	// Opened again, for one language: the same commit is not read twice.
	a.openLanguageFiles("Markdown")
	frames()
	lists("README.md", "internal")
	until("the check of the commit", func() bool { return !state.loading })
	if reads.Load() != 1 {
		t.Fatalf("the files were read %d times", reads.Load())
	}
	click("Clear")
	lists("internal", "README.md", "main.go", "scripts")

	// A file opens in the Editor.
	click("main.go")
	if state.open || a.workspaceTab != sectionCode {
		t.Fatalf("open %v, page %v after a file was chosen", state.open, a.workspaceTab)
	}
	a.releaseHidden()
	if state.index != nil || len(state.answer.Entries) != 0 {
		t.Fatal("a hidden repository keeps its files")
	}

	// Without the lines, sizes are shown.
	files.LinesError, files.Tree = fmt.Errorf("no grep"), "t2"
	a.session = sourceSession{files: files, reads: reads}
	a.setWorkspaceTab(sectionOverview)
	a.openLanguageFiles("")
	until("the sizes", func() bool { return state.index != nil })
	lists("README.md", "internal", "main.go", "scripts")
	if _, ok := tt.Find("The lines could not be counted, so sizes are shown."); !ok {
		t.Fatal("nothing tells that the lines are missing")
	}
	a.closeLanguageFiles()
	a.session = sourceSession{err: fmt.Errorf("git is gone"), reads: reads}
	a.openLanguageFiles("")
	until("the failure", func() bool { return state.err != "" })
	if _, ok := tt.Find("Could not read the languages"); !ok {
		t.Fatalf("the failure is not shown: %q", tt.Texts())
	}
}

// Many files are counted in the background, and only the last answer shows.
func TestLanguageFilesCountsManyInTheBackground(t *testing.T) {
	files := repository.SourceFiles{Tree: "t", Languages: []string{"Go"}}
	for i := range languageCountInline + 1 {
		files.Files = append(files.Files, repository.SourceFile{Path: fmt.Sprintf("d%d/f%d.go", i%100, i), Lines: 1, Bytes: 1})
	}
	a := newApp(nil)
	updated := newUpdates()
	ran := 0
	a.update = func(fn func()) { updated.update(func() { fn(); ran++ }) }
	a.languageFiles.open, a.languageFiles.index = true, newSourceIndex(files)
	a.askLanguageFiles(func(query *languageQuery) { query.filter = "d1/" })
	a.askLanguageFiles(func(query *languageQuery) { query.filter = "d2/" })
	for ran < 2 {
		updated.waitForUpdate(t)
	}
	if answer := a.languageFiles.answer; a.languageFiles.shown != 1 || len(answer.Entries) != 1 || answer.Entries[0].Name != "d2" {
		t.Fatalf("shown %d times: %+v", a.languageFiles.shown, answer.Entries)
	}
}

func BenchmarkLanguageAnswer(b *testing.B) {
	files := repository.SourceFiles{Languages: []string{"Go", "Markdown", "C"}}
	for i := range 100_000 {
		files.Files = append(files.Files, repository.SourceFile{Path: fmt.Sprintf("drivers/net/d%d/sub%d/file_%d.go", i%300, i%7, i),
			Lines: i % 997, Bytes: int64(i % 9973), Language: uint8(i % 3), Test: i%5 == 0})
	}
	index := newSourceIndex(files)
	for name, query := range map[string]languageQuery{"folders": {folder: "drivers/net"}, "search": {filter: "net file_9"}, "files": {list: listFiles}} {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				index.answer(query)
			}
		})
	}
}
