package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func writeJournalFile(t *testing.T, dir, name, text string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The files of a moment have the panel of a commit's files: tabs, a search, a
// filter and patches that follow the diff options.
func journalPanelWorksLikeACommits(t *testing.T, h *harness) {
	t.Helper()
	v := &h.app.journal
	ready := func() bool { return !v.diff.loading && v.diff.path == v.chosenFile() }
	if !strings.Contains(v.diff.patch, "@@") || v.diff.state == nil {
		t.Fatalf("no patch of %s: %+v", v.diff.path, v.diff)
	}
	source, ok := h.app.diffFileSource()
	if !ok || source.count != len(v.preview.Files) {
		t.Fatalf("the tabs know %d files of %d", source.count, len(v.preview.Files))
	}
	if paths := h.app.journalTicked(); len(paths) != 0 {
		t.Errorf("%q are ticked before anyone asked", paths)
	}
	first := v.chosenFile()
	if open := h.app.journalToTakeBack(); v.picking || !slices.Equal(open, []string{first}) {
		t.Errorf("without selecting, %q would be taken back, want the open %s", open, first)
	}
	h.app.toggleJournalPicking()
	if len(h.app.journalToTakeBack()) != 0 {
		t.Error("selecting starts with files selected")
	}
	h.app.toggleJournalFile()
	other := slices.IndexFunc(v.files, func(file repository.CommitFile) bool { return file.Path != first })
	source.choose(other)
	h.refresh()
	h.waitFor(t, "the other file", func() bool { return ready() && v.diff.path == v.files[other].Path })
	h.app.commitFileSearchOpen, h.app.commitFileSearch = true, "search.go"
	redraw()
	h.refresh()
	h.waitFor(t, "the file found", func() bool { return ready() && strings.HasSuffix(v.chosenFile(), "search.go") })
	if paths := h.app.journalShownPaths(); len(paths) != 1 {
		t.Errorf("the search lists %q", paths)
	}
	h.app.commitFileSearchOpen, h.app.commitFileSearch = false, ""
	h.app.showJournalFiles(journalUntrackedFiles)
	h.refresh()
	if len(v.files) == 0 || len(v.files) == len(v.preview.Files) || !slices.Equal(h.app.journalTicked(), []string{first}) {
		t.Errorf("untracked files = %+v, ticked %q", v.files, h.app.journalTicked())
	}
	h.app.showJournalFiles(journalEveryFile)
	h.app.toggleDiffWhitespace()
	h.refresh()
	h.waitFor(t, "the diff read again", func() bool { return ready() && v.diff.path != "" })
	h.app.toggleDiffWhitespace()
	h.refresh()
	h.waitFor(t, "the diff as it was", func() bool { return ready() && v.diff.path != "" })
}

// A reset by mistake: the journal shows what it threw away, and after more work
// one file can still be taken back while undoing it all cannot.
func TestJournalPreviewTakesOneFileBackAfterNewWork(t *testing.T) {
	const before = "package index\n\nfunc (i *Index) Search(q string) []Hit {\n\treturn i.scan(q)\n}\n"
	const work = "package index\n\nfunc (i *Index) Search(q string) []Hit {\n\tterms := tokenize(q)\n\tif len(terms) == 0 {\n\t\treturn nil\n\t}\n\treturn i.rank(i.lookup(terms))\n}\n"
	ctx := context.Background()
	dir := t.TempDir()
	runGitIn(t, dir, "init", "--initial-branch=main")
	runGitIn(t, dir, "config", "user.name", "Ada")
	runGitIn(t, dir, "config", "user.email", "ada@example.com")
	runGitIn(t, dir, "config", "core.autocrlf", "false")
	writeJournalFile(t, dir, "internal/index/search.go", before)
	writeJournalFile(t, dir, "README.md", "# Index\n")
	runGitIn(t, dir, "add", ".")
	runGitIn(t, dir, "commit", "-m", "Start")
	base := strings.TrimSpace(runGitIn(t, dir, "rev-parse", "HEAD"))
	writeJournalFile(t, dir, "config.yaml", "size: 1\n")
	runGitIn(t, dir, "add", ".")
	runGitIn(t, dir, "commit", "-m", "Read the size from a file")
	writeJournalFile(t, dir, "internal/index/search.go", work)
	writeJournalFile(t, dir, "internal/index/search_test.go", "package index\n")
	runGitIn(t, dir, "add", ".")
	writeJournalFile(t, dir, "README.md", "# Index\n\nSearch is ranked.\n")
	writeJournalFile(t, dir, "config.yaml", "size: 2\n")
	writeJournalFile(t, dir, "notes.txt", "try it\n")

	opened, err := (repository.Opener{}).Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	session := opened.(repository.FullSession)
	if err := session.ResetToCommit(ctx, repository.Commit{Hash: base, ShortHash: base[:7]}, repository.ResetHard); err != nil {
		t.Fatal(err)
	}
	h := newFileRecoveryApp(t, dir, opened)
	shots := os.Getenv("LAZYGITGO_JOURNAL_SHOTS")
	shot := func(name string) {
		h.refresh()
		if shots != "" {
			saveScreenshot(t, shots, name, h.tester)
		}
	}
	ready := func() bool {
		v := &h.app.journal
		// The indicator stays a moment after the read, so as not to blink.
		return v.preview != nil && !v.loading && !v.diff.loading && v.previewOf.id == v.id && !h.tester.HasText("Reading the recovery point…")
	}
	h.app.openActivityRecovery()
	h.refresh()
	h.waitFor(t, "the preview", ready)
	h.refresh()
	shot("journal-reset")
	for _, want := range []string{"search.go", "notes.txt", "1 commit to regain", "Undo it all"} {
		if !hasTextContaining(h.texts(), want) {
			t.Errorf("the preview does not say %q: %q", want, h.texts())
		}
	}
	id := h.app.journal.id
	if err := h.tester.RightClick(h.app.journalRows()[h.app.journal.row].title); err != nil {
		t.Fatal(err)
	}
	h.requireMenuLabels(t, "Undo it all", "New branch here…", "Copy title", "Delete")
	shot("journal-menu")
	h.tester.CloseMenu()
	journalPanelWorksLikeACommits(t, h)

	writeJournalFile(t, dir, "internal/index/search.go", before+"\n// newer\n")
	writeJournalFile(t, dir, "other.txt", "x\n")
	runGitIn(t, dir, "add", "other.txt")
	runGitIn(t, dir, "commit", "-m", "Later work")
	h.app.beginRepositoryAction("", func(context.Context, repository.Session) error { return nil }, nil)
	h.waitFor(t, "the preview after new work", func() bool { return ready() && h.app.journal.preview.UndoBlocked != "" })
	shot("journal-blocked")
	if err := h.tester.Click("Undo " + id); err == nil && h.app.confirm != nil {
		t.Fatal("undoing it all is offered over newer commits")
	}
	h.refresh()
	if h.app.journal.ticked["internal/index/search.go"] {
		t.Fatal("a file with newer work is ticked without being asked for")
	}
	if !h.app.journal.picking {
		h.app.toggleJournalPicking()
	}
	h.app.journal.ticked = map[string]bool{"internal/index/search.go": true}
	shot("journal-picking")
	h.app.confirmTakeBack()
	h.refresh()
	shot("journal-confirm")
	h.app.acceptConfirm()
	h.waitFor(t, "the file taken back", func() bool {
		data, _ := os.ReadFile(filepath.Join(dir, "internal", "index", "search.go"))
		return string(data) == work && !h.app.actionBusy
	})
	if got := strings.TrimSpace(runGitIn(t, dir, "log", "-1", "--format=%s")); got != "Later work" {
		t.Fatalf("HEAD moved to %q", got)
	}
	// Taking back is an entry of its own, which undoes it.
	h.waitFor(t, "the entry of taking back", func() bool {
		return len(h.app.snapshot.Operations) == 2 && h.app.snapshot.Operations[0].CanUndo() && ready()
	})
	h.refresh()
	shot("journal-taken-back")
	h.app.confirmUndoOperation(h.app.snapshot.Operations[0])
	h.app.acceptConfirm()
	h.waitFor(t, "the newer text again", func() bool {
		data, _ := os.ReadFile(filepath.Join(dir, "internal", "index", "search.go"))
		return string(data) == before+"\n// newer\n" && !h.app.actionBusy
	})
	h.waitFor(t, "the preview to follow", func() bool {
		return ready() && h.app.journal.preview.Files[0].State == repository.PreviewNewer
	})
	// A checkpoint is shown as it is made, beside the operations.
	h.app.openCheckpointForm()
	h.refresh()
	shot("journal-checkpoint-form")
	h.app.checkpointName = "Before the search rewrite"
	h.app.createCheckpoint()
	h.waitFor(t, "the checkpoint", func() bool {
		entry, ok := h.app.journalEntry()
		return ok && entry.kind == journalCheckpoint && ready() && !h.app.actionBusy
	})
	h.refresh()
	shot("journal-checkpoint")
	if h.app.showCheckpointForm || !h.tester.HasText("Before the search rewrite") {
		t.Fatalf("the new checkpoint is not shown: %q", h.texts())
	}
	if shots == "" {
		return
	}
	h.app.settings.Theme = "System"
	h.tester.SetDark(false)
	t.Cleanup(func() { currentLanguage = defaultLanguage })
	currentLanguage = "zh-Hans"
	redraw()
	h.waitFor(t, "the preview in Chinese", ready)
	h.app.journal.id = id
	h.app.syncJournal()
	h.waitFor(t, "the reset again", ready)
	shot("journal-light-zh")
	h.app.journal.filesWidth = 170
	redraw()
	shot("journal-narrow-files")
	h.app.journal.filesWidth = 300
	h.tester.Resize(900, 680)
	h.refresh()
	shot("journal-narrow")
}

// The buttons say what they do to the staging area, and to how many files.
func TestJournalButtonsNameTheirEffect(t *testing.T) {
	file := func(path string, group repository.PreviewGroup) repository.PreviewFile {
		return repository.PreviewFile{Path: path, Status: 'M', Group: group}
	}
	staged, not, other := file("a", repository.PreviewStaged), file("b", repository.PreviewUnstagedThen), file("c", repository.PreviewUnstagedThen)
	for _, c := range []struct {
		name  string
		files []repository.PreviewFile
		tick  []string
		want  []string
		never string
	}{
		{"one file", []repository.PreviewFile{not}, nil, []string{"Undo it all (1)"}, "Unstage (1)"},
		{"the open file", []repository.PreviewFile{not, other}, nil, []string{"Unstage (1)", "Undo it all (2)"}, ""},
		{"none ticked", []repository.PreviewFile{staged, not}, []string{}, []string{"Restore staging (0)", "Undo it all (2)"}, ""},
		{"one ticked", []repository.PreviewFile{staged, not}, []string{"a"}, []string{"Stage again (1)"}, ""},
		{"both ticked", []repository.PreviewFile{staged, not}, []string{"a", "b"}, []string{"Restore staging (2)"}, ""},
	} {
		a := newApp(nil)
		v := &a.journal
		preview := repository.OperationPreview{Scope: repository.PreviewIndex, Files: c.files}
		record := repository.OperationRecord{ID: "op", Kind: repository.OperationStage, Status: repository.OperationSucceeded, UndoKind: repository.UndoRestoreIndex, IndexBefore: "x", IndexAfter: "y"}
		v.preview, v.ticked, v.picking = &preview, map[string]bool{}, c.tick != nil
		a.listJournalFiles("")
		for _, path := range c.tick {
			v.ticked[path] = true
		}
		if !record.CanUndo() {
			t.Fatal("the entry cannot be undone")
		}
		tester := ui.NewTester(func() { a.journalActions(journalRow{id: "op", record: record}, &preview) }, 900, 80)
		tester.Frame()
		for _, want := range c.want {
			if !tester.HasText(want) {
				t.Errorf("%s: no %q in %q", c.name, want, tester.Texts())
			}
		}
		if c.never != "" && tester.HasText(c.never) {
			t.Errorf("%s: %q repeats what undoing it all does", c.name, c.never)
		}
		tester.Close()
	}
}
