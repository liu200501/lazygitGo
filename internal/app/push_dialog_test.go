package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A push opens on what it would send, warns about what the combined change
// hides, and pushes it; a branch behind its remote offers to pull first.
func TestPushDialogShowsAndPushes(t *testing.T) {
	a, tt, updated := realCommandHarness(t)
	h := &harness{app: a, tester: tt, updates: updated}
	root, remote := a.snapshot.Root, t.TempDir()
	a.stopRepositoryWatch()
	git := func(args ...string) string {
		t.Helper()
		out, err := gitRun(t, root, "", args...)
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(out)
	}
	write := func(name, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "--bare", "--initial-branch=main", remote)
	git("remote", "add", "origin", remote)
	git("push", "-q", "-u", "origin", "main")
	write("src/secret.env", "password\n")
	write("src/code.go", "package main\n")
	git("add", "-A")
	git("commit", "-qm", "add the code")
	git("rm", "-q", "src/secret.env")
	git("commit", "-qm", "remove the secret")
	a.beginRefresh()
	h.waitFor(t, "the commits", func() bool { return len(a.snapshot.Commits) == 3 && !a.actionBusy })

	open := func() {
		t.Helper()
		a.confirmPush()
		h.waitFor(t, "the review", func() bool {
			return a.pushReview.open && !a.pushReview.loading && !a.pushReview.fetching
		})
		h.refresh()
	}
	open()
	for _, want := range []string{"main  →  origin/main", "↑2 to push", "All commits", "add the code", "remove the secret",
		"code.go", "added, then removed", "Added and then removed, but still published: src/secret.env"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q in %q", want, tt.Texts())
		}
	}
	// A file opens its diff.
	h.waitFor(t, "the first diff", func() bool { return a.pushReview.detail.diffState != nil })
	// The dialog can take the whole window, and give it back.
	for _, label := range []string{"Maximize dialog", "Restore dialog size"} {
		if err := tt.Click(label); err != nil {
			t.Fatalf("%v", err)
		}
		h.refresh()
	}
	// The commit list folds away and comes back.
	for _, label := range []string{"Collapse commits", "Expand commits"} {
		if err := tt.Click(label); err != nil {
			t.Fatalf("%v", err)
		}
		h.tester.Advance(time.Second)
		h.refresh()
	}
	// A commit of its own lists its own files.
	if err := tt.Click("remove the secret"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.waitFor(t, "its files", func() bool { return len(a.pushReview.detail.files) == 1 })
	if len(a.pushReview.detail.files) != 1 || a.pushReview.detail.files[0].Path != "src/secret.env" {
		t.Fatalf("files of the commit: %+v", a.pushReview.detail.files)
	}
	if err := tt.Click("Push"); err != nil {
		t.Fatalf("%v, %q", err, tt.Texts())
	}
	h.waitFor(t, "the push", func() bool { return !a.actionBusy })
	if got := git("ls-remote", "origin", "main"); !strings.HasPrefix(got, git("rev-parse", "HEAD")) {
		t.Fatalf("remote at %q; %s", got, a.actionError)
	}

	// Someone else pushes, and a commit is made here.
	other := filepath.Join(t.TempDir(), "other")
	git("clone", "-q", remote, other)
	git("-C", other, "-c", "user.name=Other", "-c", "user.email=o@x", "commit", "-q", "--allow-empty", "-m", "from someone else")
	git("-C", other, "push", "-q")
	write("src/more.go", "package main\n")
	git("add", "-A")
	git("commit", "-qm", "more")
	a.beginRefresh()
	h.waitFor(t, "the new commit", func() bool { return a.snapshot.Commits[0].Subject == "more" && !a.actionBusy })
	open()
	// The fetch found the remote's commit.
	if a.pushReview.review.BehindTotal != 1 || !tt.HasText("Pull (rebase) & Push") || !tt.HasText("Force push…") {
		t.Fatalf("behind %d, %q", a.pushReview.review.BehindTotal, tt.Texts())
	}
	if err := tt.Click("Force push…"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if a.confirm == nil || !strings.Contains(a.confirm.detail, "from someone else") {
		t.Fatalf("force push confirmation: %+v", a.confirm)
	}
	a.cancelConfirm()
	h.refresh()
	if err := tt.Click("Pull (rebase) & Push"); err != nil {
		t.Fatalf("%v, %q", err, tt.Texts())
	}
	h.waitFor(t, "pull and push", func() bool { return !a.actionBusy })
	log := git("log", "--format=%s", "origin/main", "-3")
	if log != "more\nfrom someone else\nremove the secret" {
		t.Fatalf("remote log %q; %s", log, a.actionError)
	}

	// With nothing left to send, a short answer takes the dialog's place.
	a.beginRefresh()
	h.waitFor(t, "the refresh", func() bool { return !a.actionBusy })
	// The remote is not asked, which would keep the user waiting, and the
	// dialog never shows while the branch is read.
	git("remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone"))
	a.confirmPush()
	h.refresh()
	if a.confirm == nil && tt.HasText("Reading what will be pushed") {
		t.Fatalf("the dialog showed: %q", tt.Texts())
	}
	h.waitFor(t, "the answer", func() bool { return a.confirm != nil })
	h.refresh()
	if a.pushReview.open || !tt.HasText("All clean. origin/main already has every commit of main.") {
		t.Fatalf("open %v, %q", a.pushReview.open, tt.Texts())
	}
	if a.confirm.icon != pushIcon || a.confirm.detail != "" {
		t.Fatalf("answer: %+v", a.confirm)
	}
	a.cancelConfirm()
	git("remote", "set-url", "origin", remote)

	// A branch the remote lacks, with no commit of its own, can still be made.
	git("switch", "-q", "-c", "topic")
	a.beginRefresh()
	h.waitFor(t, "the branch", func() bool { return a.snapshot.Branch == "topic" && !a.actionBusy })
	a.confirmPush()
	h.waitFor(t, "the question", func() bool { return a.confirm != nil })
	h.refresh()
	if err := tt.Click("Create remote branch"); err != nil {
		t.Fatalf("%v, %q", err, tt.Texts())
	}
	h.waitFor(t, "the new branch", func() bool { return !a.actionBusy })
	if got := git("ls-remote", "origin", "topic"); got == "" {
		t.Fatalf("no branch on the remote; %s", a.actionError)
	}

	// The plain confirmation is still there for who wants it.
	a.settings.SimplePushConfirm = true
	a.confirmPush()
	if a.pushReview.open || a.confirm == nil {
		t.Fatal("no plain confirmation")
	}
}
