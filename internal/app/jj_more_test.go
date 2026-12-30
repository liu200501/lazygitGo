package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func writeJJFile(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func jjFile(t *testing.T, a *app, path string) repository.File {
	t.Helper()
	at := slices.IndexFunc(a.snapshot.Files, func(f repository.File) bool { return f.Path == path })
	if at < 0 {
		t.Fatalf("%s is not among %v", path, a.snapshot.Files)
	}
	return a.snapshot.Files[at]
}

func jjCommitNamed(t *testing.T, a *app, subject string) repository.Commit {
	t.Helper()
	for _, c := range a.snapshot.Commits {
		if c.Subject == subject {
			return c
		}
	}
	t.Fatalf("no change %q", subject)
	return repository.Commit{}
}

func TestJJDiscardAndIgnoreInWindow(t *testing.T) {
	h := openJJApp(t, func(dir string) {
		writeJJFile(t, dir, "new.log", "log\n")
		writeJJFile(t, dir, "other.txt", "other\n")
	})
	a := h.app
	a.setWorkspaceTab(sectionChanges)
	h.refresh()
	h.rightClick(t, "new.log")
	h.requireMenuLabels(t, "Add to .gitignore", "Add to .git/info/exclude", "Discard changes")
	h.chooseMenuItem(t, "Add to .gitignore")
	h.waitFor(t, "the ignored file to go", func() bool {
		return !a.actionBusy && !slices.ContainsFunc(a.snapshot.Files, func(f repository.File) bool { return f.Path == "new.log" })
	})
	if _, err := os.Stat(filepath.Join(a.snapshot.Root, "new.log")); err != nil {
		t.Fatal(err)
	}
	a.confirmDiscardChange(changeRow{file: jjFile(t, a, "a.txt")})
	if a.confirm == nil || !a.confirm.destructive {
		t.Fatal("a discard did not ask first")
	}
	a.acceptConfirm()
	h.waitFor(t, "one file discarded", func() bool { return !a.actionBusy && len(a.snapshot.Files) == 2 })
	a.confirmDiscardAllChanges()
	a.acceptConfirm()
	// The ignore file goes too, so the file it hid is a new one again.
	h.waitFor(t, "every file discarded", func() bool {
		return !a.actionBusy && len(a.snapshot.Files) == 1 && a.snapshot.Files[0].Path == "new.log"
	})
}

func TestJJBookmarkMoveBackwardsWarns(t *testing.T) {
	h := openJJApp(t, func(dir string) {
		runJJIn(t, dir, "commit", "-m", "second")
		runJJIn(t, dir, "bookmark", "create", "topic", "-r", "@-")
	})
	a := h.app
	a.offerJJBookmarkMove("Move bookmark here", "topic", jjCommitNamed(t, a, "first").Hash, "first")
	h.waitFor(t, "the commits left behind", func() bool { return a.confirm != nil && !a.confirm.disabled })
	if n := a.confirm.notice(); !n.warn || !strings.Contains(n.text(), "second") {
		t.Fatalf("notice %+v", n)
	}
	a.cancelConfirm()
	a.offerJJBookmarkMove("Move bookmark to @", "main", a.snapshot.HeadHash, "@")
	h.waitFor(t, "the check", func() bool { return a.confirm != nil && !a.confirm.disabled })
	if n := a.confirm.notice(); n.warn {
		t.Fatalf("a move forward warns: %+v", n)
	}
}

func TestJJConflictIsSettledInTheDialog(t *testing.T) {
	h := openJJApp(t, func(dir string) {
		runJJIn(t, dir, "restore")
		for _, side := range []string{"left", "right"} {
			runJJIn(t, dir, "new", "main", "-m", side)
			writeJJFile(t, dir, "a.txt", side+"\n")
		}
		runJJIn(t, dir, "new", `subject(exact:"left")`, `subject(exact:"right")`)
	})
	a := h.app
	a.openJJConflict(jjFile(t, a, "a.txt"))
	h.waitFor(t, "the conflict", func() bool { return a.confirm != nil })
	h.refresh()
	if !a.confirm.disabled || !h.tester.HasText("0 of 1 conflicts settled") {
		t.Fatalf("texts %q", h.texts())
	}
	if err := h.tester.Click("Keep both"); err != nil {
		t.Fatalf("%v: %q", err, h.texts())
	}
	h.refresh()
	if a.confirm.disabled {
		t.Fatal("a settled file cannot be applied")
	}
	a.acceptConfirm()
	h.waitFor(t, "the file to be resolved", func() bool {
		return !a.actionBusy && !slices.ContainsFunc(a.snapshot.Files, func(f repository.File) bool { return f.JJConflict })
	})
	if got, _ := os.ReadFile(filepath.Join(a.snapshot.Root, "a.txt")); string(got) != "left\nright\n" {
		t.Fatalf("file %q", got)
	}
}

func TestJJConflictStateRefusesWhatGitMarkersCannotSay(t *testing.T) {
	for _, text := range []string{"plain\n", "<<<<<<< conflict 1 of 1\n%%%%%%% diff\n+a\n+++++++ side\nb\n>>>>>>> end\n"} {
		if _, err := jjConflictState("a", text); err == nil {
			t.Errorf("%q was taken", text)
		}
	}
	state, err := jjConflictState("a", "<<<<<<<<< a\nx\n<<<<<<<\n=========\ny\n>>>>>>>>> b\n")
	if err != nil || len(state.regions) != 1 {
		t.Fatalf("long markers: %v, %+v", err, state)
	}
}

func TestJJHistoryHunkInWindow(t *testing.T) {
	h := openJJApp(t, func(dir string) {
		lines := strings.Repeat("line\n", 20)
		writeJJFile(t, dir, "a.txt", lines)
		runJJIn(t, dir, "commit", "-m", "base")
		writeJJFile(t, dir, "a.txt", "top\n"+lines+"bottom\n")
		runJJIn(t, dir, "commit", "-m", "both ends")
	})
	a := h.app
	commit := jjCommitNamed(t, a, "both ends")
	if err := h.tester.Click("both ends"); err != nil {
		t.Fatalf("%v: %q", err, h.texts())
	}
	h.waitFor(t, "the change's diff", func() bool {
		return a.commitDiffHash == commit.Hash && a.commitDiffPath == "a.txt" && a.commitDiffPatch != "" && a.commitDiffState != nil
	})
	h.refresh()
	a.offerJJHistoryPiece(repository.JJHunkDiscard, commit, repository.CommitFile{Path: "a.txt", Status: "M"})
	if a.confirm == nil || !strings.Contains(a.confirm.message, "/2") {
		t.Fatalf("the dialog does not name one of two hunks: %+v", a.confirm)
	}
	a.acceptConfirm()
	h.waitFor(t, "the hunk to go", func() bool {
		return !a.actionBusy && a.snapshot.HeadHash != "" && jjCommitNamed(t, a, "both ends").Hash != commit.Hash
	})
	got, err := os.ReadFile(filepath.Join(a.snapshot.Root, "a.txt"))
	if err != nil || strings.Contains(string(got), "top") == strings.Contains(string(got), "bottom") {
		t.Fatalf("file %q, %v", got, err)
	}
}

func TestJJRewriteDialogsInWindow(t *testing.T) {
	h := openJJApp(t, func(dir string) {
		runJJIn(t, dir, "commit", "-m", "second")
		writeJJFile(t, dir, "three.txt", "3\n")
		runJJIn(t, dir, "commit", "-m", "third")
	})
	a := h.app
	h.rightClick(t, "third")
	h.chooseMenuItem(t, "Move edits into another change")
	h.waitFor(t, "the files", func() bool { return a.confirm != nil && !a.confirm.disabled })
	h.refresh()
	if second := jjCommitNamed(t, a, "second"); !h.tester.HasText("A  three.txt") || !h.tester.HasText("Move into") || !h.tester.HasText(second.ShortHash+" · second") {
		t.Fatalf("texts %q", h.texts())
	}
	a.cancelConfirm()
	h.refresh()
	h.rightClick(t, "third")
	h.chooseMenuItem(t, "Rebase change")
	h.waitFor(t, "destinations", func() bool { return a.confirm != nil && h.tester.HasText("Place it") })
	if !h.tester.HasText("Move the whole branch it is on") {
		t.Fatalf("texts %q", h.texts())
	}
	a.cancelConfirm()
	h.refresh()
	third := jjCommitNamed(t, a, "third")
	a.offerJJMetaEdit("third", []repository.Commit{third}, []string{third.Hash})
	h.refresh()
	if a.confirm == nil || !a.confirm.disabled || !h.tester.HasText("Author date") {
		t.Fatalf("texts %q", h.texts())
	}
	h.tester.Type(" Jr")
	h.refresh()
	if a.confirm.disabled {
		t.Fatal("a changed author cannot be applied")
	}
	a.cancelConfirm()
	a.jjCommand = "echo from the command"
	a.offerJJRun("Test with a command", repository.JJRunCheck, []repository.Commit{third})
	h.refresh()
	a.acceptConfirm()
	h.waitFor(t, "the output", func() bool { return !a.actionBusy && a.confirm != nil && h.tester.HasText("from the command") })
	a.cancelConfirm()
	a.showJJInterdiff(jjCommitNamed(t, a, "second"), third)
	h.waitFor(t, "the difference", func() bool { return a.confirm != nil && h.tester.HasText("+3") })
}

func TestJJRewriteFormPlacements(t *testing.T) {
	form := &jjRewriteForm{loaded: true, follow: true, place: jjPlacements()[0]}
	c := repository.Commit{Hash: "c", ShortHash: "c", Subject: "c", Parents: []string{"p"}}
	child := repository.Commit{Hash: "d", ShortHash: "d", Subject: "d", Parents: []string{"c"}}
	parent := repository.Commit{Hash: "p", ShortHash: "p", Subject: "p", Immutable: true}
	other := repository.Commit{Hash: "o", ShortHash: "o", Subject: "o"}
	form.preview.Affected = []repository.JJPushCommit{{Hash: "c"}, {Hash: "d"}}
	form.destinations(c, []repository.Commit{child, c, parent, other}, repository.Snapshot{})
	if got := form.choices(repository.JJRebaseRevision); !slices.Equal(got, []string{"o · o"}) {
		t.Fatalf("onto: %q", got)
	}
	form.follow, form.place = false, jjPlacements()[1]
	if got := form.choices(repository.JJRebaseRevision); !slices.Equal(got, []string{"d · d", "p · p", "o · o"}) {
		t.Fatalf("after: %q", got)
	}
	if got := form.choices(repository.JJSquashInto); !slices.Equal(got, []string{"d · d", "o · o"}) {
		t.Fatalf("squash: %q", got)
	}
}

func TestJJMetaAction(t *testing.T) {
	for _, c := range []struct {
		name, email, date string
		ok                bool
	}{
		{"", "", "", false}, {"Ann", "", "", false}, {"Ann", "a@b.c", "", true},
		{"", "", "2020-01-02 03:04", true}, {"", "", "yesterday", false}, {"A <x>", "a@b.c", "", false},
	} {
		if _, ok := jjMetaAction([]string{"x"}, c.name, c.email, c.date); ok != c.ok {
			t.Errorf("%+v: %v", c, ok)
		}
	}
}

func TestJJRemotesCanBeEditedInWindow(t *testing.T) {
	h := openJJApp(t, func(dir string) { runJJIn(t, dir, "git", "remote", "add", "origin", t.TempDir()) })
	a := h.app
	if !a.canEditRemotes() || a.canMutateGitWorkspace() {
		t.Fatal("jj repositories have remotes of their own to edit")
	}
	a.openRemoteManager()
	h.waitFor(t, "the remotes", func() bool { return h.tester.HasText("origin") && h.tester.HasText("Add remote") })
}

func TestRemoteScriptListsAJJOnlyRepository(t *testing.T) {
	h := openJJApp(t, nil) // for its checks and settings
	_ = h
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	dir := t.TempDir()
	runJJIn(t, dir, "git", "init", "--no-colocate")
	writeJJFile(t, dir, "kept.txt", "x\n")
	command := exec.Command(sh, "-c", remoteJJGitScript+"git ls-files -z --others --exclude-standard")
	command.Dir = dir
	out, err := command.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "kept.txt") {
		t.Fatalf("%q, %v", out, err)
	}
}
