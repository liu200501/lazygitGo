package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// One file of a commit or of saved work is saved as a patch of that file alone,
// binary contents included, which git applies to the state it was made from.
func TestSavingOneFilesDiffGivesAnApplicablePatch(t *testing.T) {
	a, _, updated := realCommandHarness(t)
	root := a.snapshot.Root
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return string(out)
	}
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("file.txt", "committed\n")
	write("blob.bin", "\x00\x01one")
	git("add", "file.txt", "blob.bin")
	git("commit", "-qm", "change")
	write("blob.bin", "\x00\x01two")
	write("new.txt", "untracked\n")
	git("stash", "push", "-q", "--include-untracked")
	a.beginRefresh()
	for end := time.Now().Add(10 * time.Second); len(a.snapshot.Commits) < 2 || len(a.snapshot.Stashes) == 0; {
		if time.Now().After(end) {
			t.Fatal("the repository was not read again")
		}
		time.Sleep(5 * time.Millisecond)
		updated.flushPending()
	}

	saved := filepath.Join(t.TempDir(), "out.patch")
	previous := chooseSavePath
	defer func() { chooseSavePath = previous }()
	var offered string
	chooseSavePath = func(opts mygo.SaveDialogOptions) (string, error) {
		offered = filepath.Base(opts.DefaultPath)
		return saved, nil
	}
	patch := func(save func()) string {
		t.Helper()
		os.Remove(saved)
		save()
		for end := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
			updated.flushPending()
			if text, err := os.ReadFile(saved); err == nil && len(text) > 0 {
				return string(text)
			}
			if time.Now().After(end) {
				t.Fatal("nothing was saved")
			}
		}
	}
	only := func(text, name, base string) {
		t.Helper()
		if offered != name+".patch" || strings.Count(text, "diff --git ") != 1 || !strings.Contains(text, "b/"+name) {
			t.Fatalf("offered %q:\n%s", offered, text)
		}
		git("checkout", "-q", "--detach", base)
		git("apply", "--check", saved)
		git("checkout", "-q", "main")
	}
	var commit repository.Commit
	for _, found := range a.snapshot.Commits {
		if found.Subject == "change" {
			commit = found
		}
	}
	for _, name := range []string{"file.txt", "blob.bin"} {
		file := repository.CommitFile{Path: name}
		only(patch(func() { a.saveCommitFileDiff(commit, file) }), name, commit.Hash+"~1")
	}
	stash := a.snapshot.Stashes[0]
	for _, name := range []string{"blob.bin", "new.txt"} {
		file := repository.CommitFile{Path: name}
		only(patch(func() { a.saveStashFileDiff(stash, file) }), name, "HEAD")
	}
}
