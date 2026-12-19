package repository

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestBranchTools(t *testing.T) {
	root := t.TempDir()
	origin, work, other := filepath.Join(root, "origin.git"), filepath.Join(root, "work"), filepath.Join(root, "other")
	git := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	commit := func(dir, name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
		git(dir, "add", name)
		git(dir, "commit", "-m", name)
	}
	git(root, "init", "--bare", "-b", "main", origin)
	git(root, "clone", origin, work)
	commit(work, "one")
	git(work, "push", "-u", "origin", "main")
	for _, name := range []string{"behind", "split"} {
		git(work, "switch", "-c", name, "main")
		git(work, "push", "-u", "origin", name)
	}
	git(work, "switch", "main")
	// The remote gains a commit on every branch; split gains its own too.
	git(root, "clone", origin, other)
	for _, name := range []string{"main", "behind", "split"} {
		git(other, "switch", name)
		commit(other, "remote-"+name)
		git(other, "push", "origin", name)
	}
	git(work, "switch", "split")
	commit(work, "local")
	git(work, "switch", "main")

	session, err := (Opener{}).Open(context.Background(), work)
	if err != nil {
		t.Fatal(err)
	}
	tools := session.(BranchToolsSession)
	ctx := context.Background()

	// An uncommitted file in the way of the checked-out branch is kept.
	if err := os.WriteFile(filepath.Join(work, "remote-main"), []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	report, err := tools.UpdateAllBranches(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(report.Updated, []string{"behind"}) || !slices.Equal(report.Diverged, []string{"split"}) || len(report.Failed) != 1 {
		t.Fatalf("report = %+v", report)
	}
	if data, _ := os.ReadFile(filepath.Join(work, "remote-main")); string(data) != "mine" {
		t.Fatalf("uncommitted file = %q", data)
	}
	if err := os.Remove(filepath.Join(work, "remote-main")); err != nil {
		t.Fatal(err)
	}
	if report, err = tools.UpdateAllBranches(ctx); err != nil || !slices.Equal(report.Updated, []string{"main"}) {
		t.Fatalf("second update = %+v, %v", report, err)
	}

	if err := tools.SetBranchNote(ctx, "behind", "first line\nsecond"); err != nil {
		t.Fatal(err)
	}
	if notes, err := tools.BranchNotes(ctx); err != nil || notes["behind"] != "first line\nsecond" {
		t.Fatalf("notes = %q, %v", notes, err)
	}
	for i := 0; i < 2; i++ {
		if err := tools.SetBranchNote(ctx, "behind", ""); err != nil {
			t.Fatal(err)
		}
	}
	if notes, err := tools.BranchNotes(ctx); err != nil || len(notes) != 0 {
		t.Fatalf("notes after removing = %q, %v", notes, err)
	}
}

func TestSnapshotSaysWhenHeadIsUnborn(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "-b", "main")
	session, err := (Opener{}).Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	unborn := func() bool {
		snapshot, err := session.Snapshot(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return snapshot.Unborn
	}
	if !unborn() {
		t.Fatal("a new repository is not reported unborn")
	}
	runGit(t, dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "first")
	if unborn() {
		t.Fatal("a repository with a commit is still reported unborn")
	}
}

func TestRemoteAddressIsCheckedBeforeItIsSaved(t *testing.T) {
	dir, empty := t.TempDir(), t.TempDir()
	runGit(t, dir, "init", "-b", "main")
	runGit(t, empty, "init", "--bare")
	session, err := (Opener{}).Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	remotes, ok := session.(BranchRemoteSession)
	if !ok {
		t.Fatal("no remote operations")
	}
	ctx, missing := context.Background(), filepath.Join(dir, "no-such-repository")
	configured := func() string {
		out, err := exec.Command("git", "-C", dir, "remote", "-v").Output()
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	if err := remotes.AddRemote(ctx, "origin", missing); err == nil || configured() != "" {
		t.Fatalf("an unreachable remote was added: %v\n%s", err, configured())
	}
	// A repository with no branches yet is reachable.
	if err := remotes.AddRemote(ctx, "origin", empty); err != nil {
		t.Fatal(err)
	}
	before := configured()
	if err := remotes.UpdateRemote(ctx, "origin", "renamed", missing); err == nil || configured() != before {
		t.Fatalf("an unreachable address was saved: %v\n%s", err, configured())
	}
}

func TestFetchProgressNamesTheRemoteAndSize(t *testing.T) {
	var got []FetchProgress
	w := &fetchProgressWriter{report: func(p FetchProgress) { got = append(got, p) }}
	_, _ = w.Write([]byte("Fetching linux\nremote: Counting objects:  10% (1/10)\rReceiving objects:  45% (5/11), 2.30 GiB | 20.00 MiB/s\r"))
	want := FetchProgress{Remote: "linux", Phase: "Receiving objects", Percent: 45, Known: true, Size: "2.30 GiB"}
	if len(got) != 3 || got[2] != want {
		t.Fatalf("progress = %+v", got)
	}
}

func TestFetchWithProgressFetchesAndCancels(t *testing.T) {
	origin, dir := t.TempDir(), t.TempDir()
	runGit(t, origin, "init", "-b", "main")
	runGit(t, origin, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "first")
	runGit(t, dir, "init", "-b", "main")
	runGit(t, dir, "remote", "add", "origin", origin)
	session, err := (Opener{}).Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	fetcher := session.(ProgressFetchSession)
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := fetcher.FetchWithProgress(cancelled, "", false, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled fetch = %v", err)
	}
	if err := fetcher.FetchWithProgress(context.Background(), "origin", false, nil); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command("git", "-C", dir, "rev-parse", "--verify", "refs/remotes/origin/main").Run(); err != nil {
		t.Fatal("the branch was not fetched")
	}
}

// The history read ahead of the first details is used once: later reads see
// what was committed since.
func TestPrefetchedCommitsAreUsedOnce(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "-b", "main")
	commit := func(subject string) {
		runGit(t, dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", subject)
	}
	commit("first")
	session, err := (Opener{}).Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	ahead := session.(*gitSession)
	ahead.PrefetchCommits(context.Background())
	read := ahead.prefetched.Load()
	<-read.done
	commit("second")
	for _, want := range []int{1, 2} {
		commits, err := ahead.openingCommits(context.Background())
		if err != nil || len(commits) != want {
			t.Fatalf("got %d commits, want %d: %v", len(commits), want, err)
		}
	}
}
