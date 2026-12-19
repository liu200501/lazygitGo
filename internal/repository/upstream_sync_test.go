package repository

import (
	"context"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func upstreamTestGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	command := exec.Command("git", append([]string{"-C", dir}, args...)...)
	command.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com",
		"GIT_CONFIG_NOSYSTEM=1",
	)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v: %s", args, dir, err, output)
	}
	return strings.TrimSpace(string(output))
}

func upstreamTestFileURL(t *testing.T, dir string) string {
	t.Helper()
	absolute, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	return (&url.URL{Scheme: "file", Path: filepath.ToSlash(absolute)}).String()
}

func upstreamTestWrite(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func upstreamTestRead(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestUpstreamCleanForkAndSync(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	upstream := filepath.Join(base, "official")
	if err := os.MkdirAll(upstream, 0o755); err != nil {
		t.Fatal(err)
	}
	upstreamTestGit(t, upstream, "init", "-b", "main")
	upstreamTestWrite(t, upstream, "a.txt", "official-a\n")
	upstreamTestWrite(t, upstream, "b.txt", "base-b\n")
	upstreamTestGit(t, upstream, "add", "-A")
	upstreamTestGit(t, upstream, "commit", "-m", "official 1")
	upstreamTestGit(t, upstream, "tag", "v1")
	upstreamTestGit(t, upstream, "checkout", "-b", "side")
	upstreamTestWrite(t, upstream, "side.txt", "side\n")
	upstreamTestGit(t, upstream, "add", "-A")
	upstreamTestGit(t, upstream, "commit", "-m", "side 1")
	upstreamTestGit(t, upstream, "checkout", "main")
	up1 := upstreamTestGit(t, upstream, "rev-parse", "HEAD")

	fork := filepath.Join(base, "fork")
	result, err := cleanFork(ctx, CleanForkOptions{URL: upstreamTestFileURL(t, upstream), Destination: fork}, true, nil)
	if err != nil {
		t.Fatalf("cleanFork: %v", err)
	}
	if result.Branch != "main" || result.Base != up1 {
		t.Fatalf("unexpected clean fork result: %+v", result)
	}
	if got := upstreamTestGit(t, fork, "rev-list", "--count", "HEAD"); got != "1" {
		t.Fatalf("clean fork should have one commit, got %s", got)
	}
	if got := upstreamTestGit(t, fork, "branch", "--format=%(refname:short)"); got != "main" {
		t.Fatalf("clean fork branches = %q", got)
	}
	if got := upstreamTestGit(t, fork, "tag"); got != "" {
		t.Fatalf("clean fork tags = %q", got)
	}
	if got := upstreamTestGit(t, fork, "remote"); got != "" {
		t.Fatalf("clean fork remotes = %q", got)
	}
	if _, err := exec.Command("git", "-C", fork, "cat-file", "-e", up1+"^{commit}").CombinedOutput(); err == nil {
		t.Fatal("clean fork contains the official commit")
	}
	info, err := ReadUpstreamInfo(fork)
	if err != nil || info.URL != upstreamTestFileURL(t, upstream) || info.Branch != "main" || info.Base != up1 {
		t.Fatalf("upstream info = %+v, %v", info, err)
	}
	if _, err := cleanFork(ctx, CleanForkOptions{URL: upstreamTestFileURL(t, upstream), Destination: fork}, true, nil); err == nil {
		t.Fatal("cleanFork should refuse a non-empty destination")
	}

	upstreamTestWrite(t, upstream, "b.txt", "upstream-b\n")
	upstreamTestWrite(t, upstream, "c.txt", "new-c\n")
	upstreamTestGit(t, upstream, "add", "-A")
	upstreamTestGit(t, upstream, "commit", "-m", "official 2")
	up2 := upstreamTestGit(t, upstream, "rev-parse", "HEAD")

	preview, err := PreviewUpstream(ctx, fork)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if preview.UpToDate || preview.Incoming != 1 || len(preview.Conflicts) != 0 {
		t.Fatalf("unexpected preview: %+v", preview)
	}
	if upstreamRefExists(ctx, fork) {
		t.Fatal("preview left the temporary upstream ref behind")
	}
	if _, err := exec.Command("git", "-C", fork, "cat-file", "-e", up2+"^{commit}").CombinedOutput(); err == nil {
		t.Fatal("preview left official commits in the object database")
	}

	upstreamTestWrite(t, fork, "mine.txt", "mine\n")
	upstreamTestGit(t, fork, "add", "-A")
	upstreamTestGit(t, fork, "commit", "-m", "my work")

	synced, err := SyncUpstream(ctx, fork)
	if err != nil {
		t.Fatalf("sync: %v", err)
	}
	if !synced.Clean || synced.Commit == "" || synced.NewBase != up2 {
		t.Fatalf("unexpected sync result: %+v", synced)
	}
	if upstreamRefExists(ctx, fork) {
		t.Fatal("sync left the temporary upstream ref behind")
	}
	if _, err := exec.Command("git", "-C", fork, "cat-file", "-e", up2+"^{commit}").CombinedOutput(); err == nil {
		t.Fatal("sync left official commits in the object database")
	}
	if _, err := exec.Command("git", "-C", fork, "merge-base", "--is-ancestor", up2, "HEAD").CombinedOutput(); err == nil {
		t.Fatal("official commit became an ancestor of the fork")
	}
	if got := upstreamTestGit(t, fork, "rev-list", "--count", "HEAD"); got != "3" {
		t.Fatalf("expected 3 commits after sync, got %s", got)
	}
	if got := upstreamTestGit(t, fork, "rev-list", "--merges", "HEAD"); got != "" {
		t.Fatalf("sync should not create a merge commit, got %q", got)
	}
	if got := upstreamTestRead(t, fork, "b.txt"); got != "upstream-b\n" {
		t.Fatalf("b.txt = %q", got)
	}
	if got := upstreamTestRead(t, fork, "c.txt"); got != "new-c\n" {
		t.Fatalf("c.txt = %q", got)
	}
	if got := upstreamTestRead(t, fork, "mine.txt"); got != "mine\n" {
		t.Fatalf("mine.txt = %q", got)
	}
	if upToDate, err := PreviewUpstream(ctx, fork); err != nil || !upToDate.UpToDate {
		t.Fatalf("expected up to date after sync: %+v, %v", upToDate, err)
	}

	// Conflict flow.
	upstreamTestWrite(t, upstream, "a.txt", "official-a-2\n")
	upstreamTestGit(t, upstream, "add", "-A")
	upstreamTestGit(t, upstream, "commit", "-m", "official 3")
	up3 := upstreamTestGit(t, upstream, "rev-parse", "HEAD")
	upstreamTestWrite(t, fork, "a.txt", "my-a\n")
	upstreamTestGit(t, fork, "add", "-A")
	upstreamTestGit(t, fork, "commit", "-m", "my a change")

	conflictPreview, err := PreviewUpstream(ctx, fork)
	if err != nil {
		t.Fatalf("conflict preview: %v", err)
	}
	if len(conflictPreview.Conflicts) != 1 || conflictPreview.Conflicts[0] != "a.txt" {
		t.Fatalf("conflict preview = %+v", conflictPreview)
	}

	conflicted, err := SyncUpstream(ctx, fork)
	if err == nil || !strings.Contains(err.Error(), "conflicts") {
		t.Fatalf("expected conflict error, got %v", err)
	}
	if len(conflicted.Conflicts) != 1 || conflicted.Conflicts[0] != "a.txt" {
		t.Fatalf("conflicted result = %+v", conflicted)
	}
	pendingInfo, err := ReadUpstreamInfo(fork)
	if err != nil || pendingInfo.Pending != up3 {
		t.Fatalf("pending info = %+v, %v", pendingInfo, err)
	}
	if _, err := SyncUpstream(ctx, fork); err == nil {
		t.Fatal("unresolved conflicts should still report conflicts")
	}
	upstreamTestWrite(t, fork, "a.txt", "merged-a\n")
	upstreamTestGit(t, fork, "add", "-A")
	upstreamTestGit(t, fork, "commit", "-m", "resolve upstream conflict")

	finalized, err := SyncUpstream(ctx, fork)
	if err != nil {
		t.Fatalf("finalize: %v", err)
	}
	if !finalized.Finalized || finalized.NewBase != up3 {
		t.Fatalf("finalized result = %+v", finalized)
	}
	finalInfo, err := ReadUpstreamInfo(fork)
	if err != nil || finalInfo.Base != up3 || finalInfo.Pending != "" {
		t.Fatalf("final info = %+v, %v", finalInfo, err)
	}
	if upstreamRefExists(ctx, fork) {
		t.Fatal("finalize left the temporary upstream ref behind")
	}
	if _, err := exec.Command("git", "-C", fork, "cat-file", "-e", up3+"^{commit}").CombinedOutput(); err == nil {
		t.Fatal("finalize left official commits in the object database")
	}
	if got := upstreamTestRead(t, fork, "a.txt"); got != "merged-a\n" {
		t.Fatalf("a.txt = %q", got)
	}
}
