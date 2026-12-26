package workbench

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// syncFixture is a clone on main, and a colleague who can push to its origin.
func syncFixture(t *testing.T) (clone, colleague string) {
	t.Helper()
	gitAvailable(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	colleague, clone = filepath.Join(root, "colleague"), filepath.Join(root, "clone")
	newRepo(t, colleague)
	run(t, root, "git", "clone", "-q", "--bare", colleague, "origin.git")
	run(t, colleague, "git", "remote", "add", "origin", filepath.Join(root, "origin.git"))
	run(t, root, "git", "clone", "-q", filepath.Join(root, "origin.git"), clone)
	for _, dir := range []string{clone, colleague} {
		run(t, dir, "git", "config", "core.autocrlf", "false")
	}
	return clone, colleague
}

func syncCommit(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, dir, "git", "add", name)
	run(t, dir, "git", "commit", "-q", "-m", "change "+name)
}

func TestPullMovesACleanBranchForward(t *testing.T) {
	t.Parallel()
	clone, colleague := syncFixture(t)
	syncCommit(t, colleague, "a.txt", "one\n")
	syncCommit(t, colleague, "a.txt", "two\n")
	run(t, colleague, "git", "push", "-q", "origin", "main")
	// A linked worktree is not what is pulled, though it is asked from there.
	linked := clone + " linked"
	run(t, clone, "git", "worktree", "add", "-q", "-b", "side", linked)
	// An untracked file is no reason to skip.
	if err := os.WriteFile(filepath.Join(clone, "note.txt"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	side := run(t, linked, "git", "rev-parse", "HEAD")

	got, err := Git{}.Pull(t.Context(), linked)
	if err != nil || got != (SyncResult{Outcome: SyncUpdated, Commits: 2}) {
		t.Fatalf("pull = %+v, %v", got, err)
	}
	if text, err := os.ReadFile(filepath.Join(clone, "a.txt")); err != nil || string(text) != "two\n" {
		t.Fatalf("the file was not updated: %q, %v", text, err)
	}
	if now := run(t, linked, "git", "rev-parse", "HEAD"); now != side {
		t.Fatal("the linked worktree moved")
	}
	if got, err := (Git{}).Pull(t.Context(), clone); err != nil || got.Outcome != SyncCurrent {
		t.Fatalf("a second pull = %+v, %v", got, err)
	}
}

func TestPullLeavesWhatItCannotMoveForward(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name    string
		want    SyncOutcome
		prepare func(t *testing.T, clone, colleague string)
	}{
		{"own commits", SyncDiverged, func(t *testing.T, clone, _ string) { syncCommit(t, clone, "b.txt", "mine\n") }},
		{"changed file", SyncChanged, func(t *testing.T, clone, _ string) {
			syncCommit(t, clone, "b.txt", "mine\n")
			if err := os.WriteFile(filepath.Join(clone, "b.txt"), []byte("changed\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}},
		{"detached", SyncDetached, func(t *testing.T, clone, _ string) { run(t, clone, "git", "checkout", "-q", "--detach") }},
		{"no upstream", SyncNoUpstream, func(t *testing.T, clone, _ string) { run(t, clone, "git", "checkout", "-q", "-b", "local") }},
		{"upstream gone", SyncUpstreamGone, func(t *testing.T, clone, colleague string) {
			run(t, colleague, "git", "push", "-q", "origin", "main:short")
			run(t, clone, "git", "fetch", "-q")
			run(t, clone, "git", "checkout", "-q", "short")
			run(t, colleague, "git", "push", "-q", "origin", ":short")
			run(t, clone, "git", "config", "fetch.prune", "true")
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			clone, colleague := syncFixture(t)
			syncCommit(t, colleague, "a.txt", "one\n")
			run(t, colleague, "git", "push", "-q", "origin", "main")
			test.prepare(t, clone, colleague)
			head, status := run(t, clone, "git", "rev-parse", "HEAD"), run(t, clone, "git", "status", "--porcelain")
			got, err := Git{}.Pull(t.Context(), clone)
			if err != nil || got.Outcome != test.want || !got.Outcome.Skipped() {
				t.Fatalf("pull = %+v, %v, want %d", got, err, test.want)
			}
			if run(t, clone, "git", "rev-parse", "HEAD") != head || run(t, clone, "git", "status", "--porcelain") != status {
				t.Fatal("a skipped repository was changed")
			}
		})
	}
}

func TestPullKeepsAnUntrackedFileInItsWay(t *testing.T) {
	t.Parallel()
	clone, colleague := syncFixture(t)
	syncCommit(t, colleague, "a.txt", "theirs\n")
	run(t, colleague, "git", "push", "-q", "origin", "main")
	if err := os.WriteFile(filepath.Join(clone, "a.txt"), []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := (Git{}).Pull(t.Context(), clone); err == nil {
		t.Fatalf("pull over an untracked file = %+v", got)
	}
	if text, _ := os.ReadFile(filepath.Join(clone, "a.txt")); string(text) != "mine\n" {
		t.Fatalf("the untracked file was overwritten: %q", text)
	}
}

func TestFetchReadsRemotesWithoutMovingBranches(t *testing.T) {
	t.Parallel()
	clone, colleague := syncFixture(t)
	syncCommit(t, colleague, "a.txt", "one\n")
	run(t, colleague, "git", "push", "-q", "origin", "main")
	head := run(t, clone, "git", "rev-parse", "HEAD")
	if got, err := (Git{}).Fetch(t.Context(), clone); err != nil || got.Outcome != SyncFetched {
		t.Fatalf("fetch = %+v, %v", got, err)
	}
	if run(t, clone, "git", "rev-parse", "HEAD") != head || run(t, clone, "git", "rev-parse", "origin/main") == head {
		t.Fatal("a fetch must move only the remote's branch")
	}
	bare := filepath.Join(filepath.Dir(clone), "origin.git")
	if got, err := (Git{}).Fetch(t.Context(), bare); err != nil || got.Outcome != SyncFetched {
		t.Fatalf("fetch of a bare repository = %+v, %v", got, err)
	}
	if got, err := (Git{}).Pull(t.Context(), bare); err != nil || got.Outcome != SyncBare {
		t.Fatalf("pull of a bare repository = %+v, %v", got, err)
	}
	run(t, clone, "git", "remote", "remove", "origin")
	if got, err := (Git{}).Fetch(t.Context(), clone); err != nil || got.Outcome != SyncNoRemote {
		t.Fatalf("fetch without a remote = %+v, %v", got, err)
	}
}

func TestFetchNeverAsksForAPasswordAndCanBeStopped(t *testing.T) {
	t.Parallel()
	clone, _ := syncFixture(t)
	asked := make(chan struct{}, 8)
	hang := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if filepath.Base(filepath.Dir(filepath.Dir(r.URL.Path))) == "slow" {
			asked <- struct{}{}
			select {
			case <-hang:
			case <-r.Context().Done():
			}
			return
		}
		w.Header().Set("WWW-Authenticate", `Basic realm="test"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(hang) })

	run(t, clone, "git", "config", "credential.helper", "")
	run(t, clone, "git", "remote", "set-url", "origin", server.URL+"/private")
	if _, err := (Git{}).Fetch(t.Context(), clone); !errors.Is(err, repository.ErrAuthentication) {
		t.Fatalf("a remote that wants a password = %v", err)
	}

	run(t, clone, "git", "remote", "set-url", "origin", server.URL+"/slow")
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { _, err := (Git{}).Fetch(ctx, clone); done <- err }()
	select {
	case <-asked:
	case err := <-done:
		t.Fatalf("the slow fetch ended by itself: %v", err)
	case <-time.After(30 * time.Second):
		t.Fatal("the slow fetch did not start")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("a stopped fetch = %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the fetch went on after it was stopped")
	}
}
