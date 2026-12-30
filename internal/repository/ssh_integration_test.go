package repository

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/sshintegration"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"

	"github.com/stefanhaller/git-todo-parser/todo"
)

func TestOpenSSHWorkspaceRealOpenSSH(t *testing.T) {
	server := sshintegration.Start(t)
	connector, err := sshworkspace.NewConnector(server.SecretStore, filepath.Join(t.TempDir(), "known_hosts"), func(sshworkspace.HostKeyInfo) (bool, error) {
		return true, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	client, err := connector.Connect(ctx, server.Profile)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })

	t.Run("Overview statistics", func(t *testing.T) {
		dir := t.TempDir()
		runGit(t, dir, "init", "--initial-branch=main")
		commitFile(t, dir, "main.go", "package main\n", "base", "2026-01-02T00:00:00Z")
		session, err := OpenSSHWorkspace(ctx, client, workspace.Location{Kind: workspace.SSH, ProfileID: server.Profile.ID, Root: dir}, nil)
		if err != nil {
			t.Fatal(err)
		}
		repo := session.(*gitSession)
		stats, err := repo.LanguageStats(ctx)
		if err != nil || stats.TotalBytes != 13 || stats.TotalFiles != 1 {
			t.Fatalf("languages %+v, %v", stats, err)
		}
		summary, err := repo.ContributorSummary(ctx, "main")
		if err != nil || summary.TotalCommits != 1 || len(summary.Contributors) != 1 || summary.Contributors[0].Email != "t@example.com" {
			t.Fatalf("contributors %+v, %v", summary, err)
		}
	})
	t.Run("Git status snapshots", func(t *testing.T) {
		dir := t.TempDir()
		runGit(t, dir, "init", "--initial-branch=main")
		session, err := OpenSSHWorkspace(ctx, client, workspace.Location{Kind: workspace.SSH, ProfileID: server.Profile.ID, Root: dir}, nil)
		if err != nil {
			t.Fatal(err)
		}
		repo := session.(*gitSession)
		counter := &countingSSHExecutor{sshCommandExecutor: repo.remote.client}
		repo.remote.client = counter
		check := func(t *testing.T, branch, head string, files int) {
			t.Helper()
			for range 2 {
				counter.calls.Store(0)
				snapshot, err := repo.CoreSnapshot(ctx)
				if err != nil || snapshot.Branch != branch || snapshot.Head != head || snapshot.HeadHash != head ||
					snapshot.HeadBranch != nil || len(snapshot.Files) != files {
					t.Fatalf("branch=%q head=%q hash=%q headBranch=%+v files=%+v err=%v",
						snapshot.Branch, snapshot.Head, snapshot.HeadHash, snapshot.HeadBranch, snapshot.Files, err)
				}
				if files == 1 && (snapshot.Files[0].LinesAdded != 2 || snapshot.Files[0].LinesDeleted != 1) {
					t.Fatalf("unexpected line counts: %+v", snapshot.Files[0])
				}
				// Dirty tracked files need one additional Git diff for their line counts.
				if want := 1 + files; int(counter.calls.Load()) != want {
					t.Errorf("core snapshot used %d SSH commands, want %d", counter.calls.Load(), want)
				}
			}
		}
		t.Run("unborn", func(t *testing.T) { check(t, "main", "", 0) })

		file := filepath.Join(dir, "tracked")
		if err := os.WriteFile(file, []byte("old\n"), 0600); err != nil {
			t.Fatal(err)
		}
		runGit(t, dir, "add", "tracked")
		t.Run("staged before first commit", func(t *testing.T) {
			snapshot, err := repo.CoreSnapshot(ctx)
			if err != nil || len(snapshot.Files) != 1 || !snapshot.Files[0].Staged ||
				snapshot.Files[0].LinesAdded != 1 || snapshot.Files[0].LinesDeleted != 0 {
				t.Fatalf("unborn branch lost its staged line counts: files=%+v err=%v", snapshot.Files, err)
			}
		})
		runGit(t, dir, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-m", "base")
		t.Run("tracking branch changes", func(t *testing.T) {
			runGit(t, dir, "remote", "add", "team/origin", ".")
			runGit(t, dir, "config", "--replace-all", "remote.team/origin.fetch", "+refs/heads/*:refs/remotes/mirror/*")
			runGit(t, dir, "config", "branch.main.remote", "team/origin")
			runGit(t, dir, "config", "branch.main.merge", "refs/heads/topic/one")
			runGit(t, dir, "update-ref", "refs/remotes/mirror/topic/one", "HEAD")
			check := func(branch, remote, merge string, gone bool) {
				t.Helper()
				got, err := repo.OpeningSnapshot(ctx)
				b := got.HeadBranch
				if err != nil || got.Branch != branch || b == nil || b.Name != branch ||
					b.UpstreamRemote != remote || b.UpstreamBranch != merge || b.UpstreamGone != gone {
					t.Fatalf("branch %q upstream = %+v, err=%v", got.Branch, b, err)
				}
			}
			check("main", "team/origin", "topic/one", false)
			runGit(t, dir, "update-ref", "-d", "refs/remotes/mirror/topic/one")
			check("main", "team/origin", "topic/one", true)
			runGit(t, dir, "switch", "-c", "other", "--track", "main")
			check("other", ".", "main", false)
			runGit(t, dir, "branch", "--unset-upstream")
			check("other", "", "", false)
			runGit(t, dir, "branch", "--unset-upstream", "main")
		})
		runGit(t, dir, "checkout", "--detach")
		head := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
		if err := os.WriteFile(file, []byte("new\nlines\n"), 0600); err != nil {
			t.Fatal(err)
		}
		t.Run("detached", func(t *testing.T) { check(t, head, head, 1) })

		t.Run("failed numstat", func(t *testing.T) {
			runGit(t, dir, "switch", "main")
			runGit(t, dir, "add", "tracked")
			// Status can compare the two blob IDs. Numstat needs the old contents.
			blob := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD:tracked"))
			if err := os.Remove(filepath.Join(dir, ".git", "objects", blob[:2], blob[2:])); err != nil {
				t.Fatal(err)
			}
			opening, err := repo.OpeningSnapshot(ctx)
			if err != nil || len(opening.Files) != 1 || !opening.Files[0].Staged {
				t.Fatalf("opening lost the staged entry: files=%+v err=%v", opening.Files, err)
			}
			counter.calls.Store(0)
			if _, err := repo.CoreSnapshot(ctx); err == nil || !strings.Contains(err.Error(), "load tracked line statistics") {
				t.Fatalf("expected the line statistics reader to report the missing blob, got %v", err)
			}
			if counter.calls.Load() > 3 {
				t.Errorf("handling a failed numstat took %d SSH commands; expected only status, diff and the HEAD check", counter.calls.Load())
			}
		})
	})

	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "lazygitGo Test")
	runGit(t, dir, "config", "user.email", "lazygitgo@example.com")
	binary := []byte{0, 0xff, 0xfe, 'P', 'N', 'G', 0, 1, 2, '\n'}
	if err := os.WriteFile(filepath.Join(dir, "image.bin"), binary, 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "image.bin")
	runGit(t, dir, "commit", "-m", "root")
	for _, name := range []string{"middle", "head"} {
		if err := os.WriteFile(filepath.Join(dir, "history.txt"), []byte(name+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		runGit(t, dir, "add", "history.txt")
		runGit(t, dir, "commit", "-m", name)
	}
	if err := os.WriteFile(filepath.Join(dir, "untracked.bin"), []byte{0, 1, 0xff}, 0o600); err != nil {
		t.Fatal(err)
	}

	// A GUI launched from another checkout must never send its repository
	// location through the SSH environment.
	t.Setenv("GIT_DIR", filepath.Join(t.TempDir(), "not-a-repository"))
	t.Setenv("GIT_WORK_TREE", t.TempDir())
	session, err := openFullRepositorySessionForTest(OpenSSHWorkspace(ctx, client, workspace.Location{
		Kind: workspace.SSH, ProfileID: server.Profile.ID, Root: dir,
	}, nil))
	if err != nil {
		t.Fatal(err)
	}
	defer session.(interface{ Close() error }).Close()
	if session.(interface{ SSHClient() *sshworkspace.Client }).SSHClient() != client {
		t.Fatal("session did not retain its SSH client")
	}
	if got := session.(interface{ Workspace() workspace.Location }).Workspace(); got.ProfileID != server.Profile.ID || got.Root != dir {
		t.Fatalf("Workspace() = %#v", got)
	}

	t.Run("deferred SSH line counts match individual commands", func(t *testing.T) {
		if _, err := exec.LookPath("python3"); err != nil {
			t.Skip("optional SSH batch helper needs Python 3")
		}
		path := filepath.Join(dir, "new\nfile.txt")
		if err := os.WriteFile(path, []byte("staged\n"), 0600); err != nil {
			t.Fatal(err)
		}
		runGit(t, dir, "--git-dir", filepath.Join(dir, ".git"), "--work-tree", dir, "add", "--", filepath.Base(path))
		t.Cleanup(func() {
			runGit(t, dir, "--git-dir", filepath.Join(dir, ".git"), "--work-tree", dir, "reset", "--quiet", "HEAD", "--", filepath.Base(path))
			if err := os.Remove(path); err != nil {
				t.Error(err)
			}
		})
		if err := os.WriteFile(path, []byte("both\nstates\n"), 0600); err != nil {
			t.Fatal(err)
		}
		repo := session.(*gitSession)
		got, err := repo.CoreSnapshot(ctx)
		if err != nil {
			t.Fatal(err)
		}
		opening, err := repo.OpeningSnapshot(ctx)
		if err != nil || !opening.FileStatsDeferred {
			t.Fatalf("opening SSH snapshot deferred = %v; err = %v", opening.FileStatsDeferred, err)
		}
		enriched, err := repo.OpeningFileStats(ctx, opening.Files)
		if err != nil || !reflect.DeepEqual(enriched, got.Files) {
			t.Fatalf("deferred SSH counts differ from the core snapshot: %v", err)
		}
		repo.sshClient.DisablePython3Helper()
		want, err := repo.CoreSnapshot(ctx)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("batched and individual snapshots differ: error %v", err)
		}
		for _, file := range want.Files {
			if file.Path == filepath.Base(path) && file.LinesAdded == 2 && file.LinesDeleted == 0 &&
				file.StagedLinesAdded == 1 && file.StagedLinesDeleted == 0 &&
				file.UnstagedLinesAdded == 2 && file.UnstagedLinesDeleted == 1 {
				return
			}
		}
		t.Fatalf("missing partially staged file or incorrect line counts: %+v", want.Files)
	})

	snapshot, err := session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Branch != "main" || len(snapshot.Commits) != 3 {
		t.Fatalf("snapshot = branch %q, commits %d", snapshot.Branch, len(snapshot.Commits))
	}
	var untracked File
	for _, file := range snapshot.Files {
		if file.Path == "untracked.bin" {
			untracked = file
		}
	}
	patch, err := session.WorkingTreeFilePatch(ctx, untracked)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(patch, "GIT binary patch") || !strings.Contains(patch, "untracked.bin") {
		t.Fatalf("untracked binary patch = %q", patch)
	}

	// Exercise the SSH session's byte stream directly with invalid UTF-8.
	blob, err := session.(*gitSession).gitBlobMedia("HEAD:image.bin")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(blob.Data, binary) {
		t.Fatalf("binary blob = %v, want %v", blob.Data, binary)
	}
	var middle Commit
	for _, commit := range snapshot.Commits {
		if commit.Subject == "middle" {
			middle = commit
		}
	}
	if middle.Hash == "" {
		t.Fatal("middle commit not found")
	}
	if err := session.RewordCommit(ctx, middle, "middle reworded", "remote body"); err != nil {
		t.Fatal(err)
	}
	history, err := session.RecentCommits(ctx, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 3 || history[1].Subject != "middle reworded" {
		t.Fatalf("history after remote reword = %#v", history)
	}

	concrete := session.(*gitSession)
	if err := concrete.runRemoteRebase("HEAD~2", remoteRebaseOptions{
		transform: func(todos []todo.Todo) ([]todo.Todo, error) {
			for i := range todos {
				if todos[i].Commit != "" {
					todos[i].Command = todo.Edit
					break
				}
			}
			return todos, nil
		},
	}); err != nil {
		stdout, stderr, _ := concrete.cmd.New([]string{"git", "status", "--short", "--branch"}).RunWithOutputs()
		t.Fatalf("remote edit rebase: %v; state: %#v; status: %q / %q", err, concrete.workingTreeState(), stdout, stderr)
	}
	if !concrete.workingTreeState().Rebasing {
		t.Fatal("edit stop did not leave a rebase in progress")
	}
	withTodo, err := concrete.recentCommits(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(withTodo) == 0 || !withTodo[0].IsTODO() || withTodo[0].Name != "head" {
		t.Fatalf("remote pending rebase history = %#v", withTodo)
	}
	if err := concrete.finishGitOperation("rebase", "abort"); err != nil {
		t.Fatal(err)
	}
}

type countingSSHExecutor struct {
	sshCommandExecutor
	calls atomic.Int32
}

func (c *countingSSHExecutor) RunStreaming(ctx context.Context, options sshworkspace.ExecOptions, name string, args ...string) (sshworkspace.ExecResult, error) {
	c.calls.Add(1)
	return c.sshCommandExecutor.RunStreaming(ctx, options, name, args...)
}

func TestOpenSSHWorkspaceRecoveryRealOpenSSH(t *testing.T) {
	t.Parallel()
	enableSafetyJournalForTest(t)
	server := sshintegration.Start(t)
	connector, err := sshworkspace.NewConnector(server.SecretStore, filepath.Join(t.TempDir(), "known_hosts"), func(sshworkspace.HostKeyInfo) (bool, error) {
		return true, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	client, err := connector.Connect(ctx, server.Profile)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "lazygitGo Test")
	runGit(t, dir, "config", "user.email", "lazygitgo@example.com")
	if err := os.WriteFile(filepath.Join(dir, "tracked.txt"), []byte("base\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "tracked.txt")
	runGit(t, dir, "commit", "-m", "root")
	if err := os.WriteFile(filepath.Join(dir, "untracked.bin"), []byte{0, 1, 0xff}, 0o600); err != nil {
		t.Fatal(err)
	}

	session, err := openFullRepositorySessionForTest(OpenSSHWorkspace(ctx, client, workspace.Location{
		Kind: workspace.SSH, ProfileID: server.Profile.ID, Root: dir,
	}, nil))
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var untracked File
	for _, file := range snapshot.Files {
		if file.Path == "untracked.bin" {
			untracked = file
		}
	}
	if untracked.Path == "" {
		t.Fatal("untracked recovery fixture was not loaded")
	}
	if err := session.Discard(ctx, untracked); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Stat(filepath.Join(dir, "untracked.bin")); !os.IsNotExist(err) {
		t.Fatalf("remote untracked file still exists, Stat error = %v", err)
	}
	snapshots, err := session.WorkSnapshots(ctx)
	if err != nil || len(snapshots) == 0 {
		t.Fatalf("WorkSnapshots() = %#v, %v", snapshots, err)
	}
	record := onlyOperation(t, session)
	if record.Snapshot == nil {
		t.Fatal("SSH recovery is missing its before snapshot")
	}
	if err := session.RestoreWorkSnapshot(ctx, *record.Snapshot); err != nil {
		t.Fatal(err)
	}
	restored, err := client.ReadFile(filepath.Join(dir, "untracked.bin"))
	if err != nil || !bytes.Equal(restored, []byte{0, 1, 0xff}) {
		t.Fatalf("restored binary = %v, %v", restored, err)
	}

	exclude := filepath.Join(dir, ".git", "info", "exclude")
	if err := client.WriteFileAtomic(exclude, []byte("existing-without-newline"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := session.ExcludeFile(ctx, untracked); err != nil {
		t.Fatal(err)
	}
	excludeContent, err := client.ReadFile(exclude)
	if err != nil || string(excludeContent) != "existing-without-newline\n/untracked.bin\n" {
		t.Fatalf("remote exclude = %q, %v", excludeContent, err)
	}

	// Exercise the remote status replacement's conflict and attribute reads.
	runGit(t, dir, "checkout", "-b", "feature")
	if err := os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("tracked.txt conflict-marker-size=12\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tracked.txt"), []byte("feature\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "tracked.txt", ".gitattributes")
	runGit(t, dir, "commit", "-m", "feature")
	runGit(t, dir, "checkout", "main")
	if err := os.WriteFile(filepath.Join(dir, "tracked.txt"), []byte("main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "tracked.txt")
	runGit(t, dir, "commit", "-m", "main")
	mergeOutput, mergeErr := exec.Command("git", "-C", dir, "merge", "feature").CombinedOutput()
	if mergeErr == nil {
		t.Fatalf("conflicting merge unexpectedly succeeded: %s", mergeOutput)
	}
	conflictSnapshot, err := session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	foundConflict := false
	for _, file := range conflictSnapshot.Files {
		if file.Path == "tracked.txt" && file.HasMergeConflicts && file.HasInlineMergeConflicts && file.ConflictMarkerSize == 12 {
			foundConflict = true
		}
	}
	if !foundConflict {
		t.Fatalf("remote conflict status = %#v", conflictSnapshot.Files)
	}
}
