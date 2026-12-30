package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
)

func TestJJDeleteOnRemoteInWindow(t *testing.T) {
	remote := t.TempDir()
	h := openJJApp(t, func(dir string) {
		if out, err := exec.Command("git", "init", "--bare", remote).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		runJJIn(t, dir, "git", "remote", "add", "origin", remote)
		runJJIn(t, dir, "git", "push", "--remote", "origin", "-b", "main")
		runJJIn(t, dir, "bookmark", "delete", "main")
	})
	a := h.app
	a.setWorkspaceTab(sectionBranches)
	h.waitFor(t, "the pending deletion", func() bool { h.refresh(); return h.tester.HasText("Pending deletion") })
	h.rightClick(t, "main@origin")
	h.chooseMenuItem(t, "Delete on remote")
	h.waitFor(t, "the dry run", func() bool { return a.confirm != nil && !a.confirm.disabled })
	if notice := a.confirm.notice(); !a.confirm.destructive || !notice.warn || !strings.Contains(notice.text(), "first") {
		t.Fatalf("the dialog does not warn: %+v", notice)
	}
	a.acceptConfirm()
	h.waitFor(t, "the deletion", func() bool {
		out, err := exec.Command("git", "--git-dir="+remote, "branch").Output()
		return err == nil && len(out) == 0 && !a.actionBusy
	})
}

func TestJJMergeAndDivergentInWindow(t *testing.T) {
	h := openJJApp(t, func(dir string) {
		for _, name := range []string{"left", "right"} {
			runJJIn(t, dir, "new", "main", "-m", name)
			if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	})
	a := h.app
	for _, commit := range a.snapshot.Commits {
		if commit.Subject == "left" || commit.Subject == "right" {
			a.toggleCommitForBatch(commit)
		}
	}
	h.refresh()
	if err := h.tester.Click("Batch actions"); err != nil {
		t.Fatalf("%v: %q", err, h.texts())
	}
	h.tester.Frame()
	h.chooseMenuItem(t, "New merge change")
	if a.confirm == nil || !strings.Contains(a.confirm.message, "left") || !strings.Contains(a.confirm.message, "right") {
		t.Fatalf("the dialog does not name the parents: %+v", a.confirm)
	}
	a.acceptConfirm()
	h.waitFor(t, "the merge", func() bool {
		return !a.actionBusy && a.snapshot.Commits[0].WorkingCopy && len(a.snapshot.Commits[0].Parents) == 2
	})
	if len(a.selectedCommitsForBatch()) != 0 {
		t.Error("the merged commits stay checked")
	}
	marks := func() (n int) {
		for _, text := range h.texts() {
			if text == "Divergent" {
				n++
			}
		}
		return n
	}
	if marks() != 0 {
		t.Fatal("an ordinary change is marked divergent")
	}
	a.snapshot.Commits[1].Divergent = true
	h.refresh()
	if marks() != 1 {
		t.Fatalf("no divergent mark: %q", h.texts())
	}
}

func TestJJPublishTextsAreTranslated(t *testing.T) {
	for _, lang := range []string{"zh-Hans", "zh-Hant", "ja", "es", "fr", "ko"} {
		for _, key := range []string{"New merge change", "Push this change", "Delete on remote", "Divergent", "Second parent"} {
			if i18n.Catalog(lang)[key] == "" {
				t.Errorf("%s: %q is not translated", lang, key)
			}
		}
	}
}
