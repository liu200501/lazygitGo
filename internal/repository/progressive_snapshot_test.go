package repository

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCoreAndDetailsSnapshotsComposeTheFullSnapshot(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("first\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "file.txt")
	runGit(t, dir, "commit", "-m", "first")
	runGit(t, dir, "tag", "v1.0.0")
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	progressive := session.(ProgressiveSession)
	core, err := progressive.CoreSnapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Clean(core.Root) != filepath.Clean(dir) || core.Branch != "main" || len(core.Files) != 1 {
		t.Fatalf("incomplete core: %+v", core)
	}
	if len(core.Commits) != 0 || len(core.Tags) != 0 || len(core.Branches) != 0 {
		t.Fatalf("core waited for deferred details: %+v", core)
	}
	details, err := progressive.DetailsSnapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	combined := core.WithDetails(details)
	if len(combined.Commits) != 1 || len(combined.Branches) != 1 || len(combined.Tags) != 1 {
		t.Fatalf("combined snapshot is missing details: %+v", combined)
	}
	if combined.Root != core.Root || len(combined.Files) != 1 || combined.Files[0].Path != "file.txt" {
		t.Fatalf("details replaced the working tree: %+v", combined)
	}
}

func TestDetailsSurviveOptionalMetadataFailure(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("first\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "file.txt")
	runGit(t, dir, "commit", "-m", "first")
	// A missing URL is rejected by Git's submodule configuration. That optional
	// restore must not discard the normal commit history already read.
	if err := os.WriteFile(filepath.Join(dir, ".gitmodules"), []byte("[submodule \"broken\"]\n\tpath = nested\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	details, err := session.(ProgressiveSession).DetailsSnapshot(context.Background())
	if err != nil {
		t.Fatalf("optional metadata blocked repository opening: %v", err)
	}
	if len(details.Commits) != 1 {
		t.Fatalf("optional metadata discarded the commit history: %+v", details)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := session.(ProgressiveSession).DetailsSnapshot(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("an optional-data fallback masked cancellation: %v", err)
	}
}

func TestRecentReflogBoundsTheGitRead(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	for _, subject := range []string{"first", "second", "third"} {
		if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte(subject+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		runGit(t, dir, "add", "file.txt")
		runGit(t, dir, "commit", "-m", subject)
	}
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	git := session.(*gitSession)
	entries, err := git.recentReflog(2)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("recentReflog returned %d entries, want 2", len(entries))
	}
	found := false
	for _, entry := range git.CommandLog().Entries() {
		if strings.Contains(entry.Command, "git log -g --max-count=2") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("the reflog limit was not passed to Git: %+v", git.CommandLog().Entries())
	}

	page, err := git.Reflog(context.Background(), 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(page) != 1 || page[0].Hash != entries[1].Hash() {
		t.Fatalf("reflog page = %+v, want the second entry", page)
	}
	found = false
	for _, entry := range git.CommandLog().Entries() {
		if strings.Contains(entry.Command, "git log -g --skip=1 --max-count=1") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("the reflog page bounds were not passed to Git: %+v", git.CommandLog().Entries())
	}
}

func TestWorkspaceDetailsReuseCurrentStatusAndDeferLinkedWorktrees(t *testing.T) {
	t.Parallel()
	dir, full := newThreeCommitHistory(t)
	session := full.(*gitSession)
	ctx := context.Background()
	linked := filepath.Join(t.TempDir(), "linked")
	runGit(t, dir, "worktree", "add", "-b", "linked", linked)
	write := func(root, path, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, path), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(dir, "one.txt", "staged\n")
	runGit(t, dir, "add", "one.txt")
	write(dir, "one.txt", "both\n")
	write(dir, "new", "untracked\n")
	core, err := session.OpeningSnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// A later read of the current index would see a second staged path.
	runGit(t, dir, "add", "new")
	details, err := session.WorkspaceDetails(ctx, core, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(details.Worktrees) != 2 {
		t.Fatalf("unexpected worktrees: %+v", details.Worktrees)
	}
	current, other := details.Worktrees[0], details.Worktrees[1]
	if !current.Current || current.StatusDeferred || current.Staged != 1 || current.Modified != 1 || current.Untracked != 1 || current.LastSubject != "tip" {
		t.Fatalf("current worktree did not reuse the core: %+v", current)
	}
	if !other.StatusDeferred {
		t.Fatalf("linked worktree scanned during open: %+v", other)
	}
	write(linked, "linked-file", "new\n")
	rows, err := session.LoadWorktreeStatuses(ctx, details.Worktrees)
	if err != nil || rows[1].StatusDeferred || rows[1].Untracked != 1 || rows[1].LastSubject != "tip" || !details.Worktrees[1].StatusDeferred {
		t.Fatalf("on-demand worktrees = %+v, err = %v", rows, err)
	}
	eager, err := session.Snapshot(ctx)
	if err != nil || eager.Worktrees[0].Staged != 2 || eager.Worktrees[1].StatusDeferred || eager.Worktrees[1].Untracked != 1 {
		t.Fatalf("full snapshot worktrees = %+v, err = %v", eager.Worktrees, err)
	}
	quiet, err := session.SnapshotQuiet(ctx)
	if err != nil || quiet.Worktrees[0].Untracked != 0 {
		t.Fatalf("quiet worktrees = %+v, err = %v", quiet.Worktrees, err)
	}
	write(dir, "later", "new\n")
	next, err := session.SnapshotQuiet(ctx)
	if err != nil || next.Worktrees[0].Untracked != 1 || quiet.Worktrees[0].Untracked != 0 {
		t.Fatalf("cached details lost live counts or mutated old worktree: %+v, err = %v", next.Worktrees, err)
	}
}

func TestWorktreeStatusIncludesUntrackedWhenChangesHidesThem(t *testing.T) {
	t.Parallel()
	dir, _ := newThreeCommitHistory(t)
	runGit(t, dir, "config", "status.showUntrackedFiles", "no")
	if err := os.WriteFile(filepath.Join(dir, "hidden"), []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	s, err := (Opener{}).Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	session := s.(*gitSession)
	core, err := session.OpeningSnapshot(ctx)
	if err != nil || len(core.Files) != 0 {
		t.Fatalf("core returned %d files, err = %v", len(core.Files), err)
	}
	details, err := session.WorkspaceDetails(ctx, core, nil)
	if err != nil || len(details.Worktrees) != 1 || !details.Worktrees[0].StatusDeferred {
		t.Fatalf("status from filtered Changes presented as complete: %+v, err = %v", details.Worktrees, err)
	}
	rows, err := session.LoadWorktreeStatuses(ctx, details.Worktrees)
	if err != nil || rows[0].Untracked != 1 || rows[0].StatusDeferred {
		t.Fatalf("untracked worktree counts = %+v, err = %v", rows, err)
	}
}
