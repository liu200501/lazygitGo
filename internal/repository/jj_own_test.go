package repository

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func TestJJOwnRepositoryReadsAndWrites(t *testing.T) {
	dir := newJJRepository(t)
	// Start again as a repository with no .git beside it.
	dir = t.TempDir()
	runJJ(t, dir, "git", "init", "--no-colocate")
	writeFile(t, filepath.Join(dir, "a.txt"), "a\n")
	runJJ(t, dir, "commit", "-m", "first")
	runJJ(t, dir, "bookmark", "create", "main", "-r", "@-")
	writeFile(t, filepath.Join(dir, "new.txt"), "n\n")

	// The switch that turns jj off cannot apply where Git alone cannot write.
	session := openJJ(t, dir, false)
	ctx := context.Background()
	snapshot, err := session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !session.(*gitSession).JJ() || session.(*gitSession).JJColocated() || len(snapshot.Files) != 1 || snapshot.Files[0].Path != "new.txt" {
		t.Fatalf("jj=%v files=%+v warnings=%v", session.(*gitSession).JJ(), snapshot.Files, snapshot.Warnings)
	}
	if len(snapshot.Commits) < 2 || snapshot.Commits[1].Subject != "first" {
		t.Fatalf("commits = %+v", snapshot.Commits)
	}
	files, err := session.CommitFiles(ctx, snapshot.Commits[1])
	if err != nil || len(files) != 1 || files[0].Path != "a.txt" {
		t.Fatalf("files of the first commit = %+v, %v", files, err)
	}
	listed, err := GitCommand(ctx, snapshot.Root, "ls-files", "--stage").Output()
	if err != nil || !strings.Contains(string(listed), "a.txt") || strings.Contains(string(listed), "new.txt") {
		t.Fatalf("index = %q, %v", listed, err)
	}

	writer := session.(JJWriteSession)
	if err := writer.JJCommit(snapshot.ReadContext(ctx), "second"); err != nil {
		t.Fatal(err)
	}
	if err := session.CreateTag(ctx, "v1", "main", "", false); err != nil {
		t.Fatal(err)
	}
	snapshot, err = session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	listed, err = GitCommand(ctx, snapshot.Root, "ls-files", "--stage").Output()
	if err != nil || !strings.Contains(string(listed), "new.txt") {
		t.Fatalf("index after commit = %q, %v", listed, err)
	}
	var names []string
	for _, tag := range snapshot.Tags {
		names = append(names, tag.Name)
	}
	if !slices.Contains(names, "v1") {
		t.Fatalf("tags = %v", names)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); !os.IsNotExist(err) {
		t.Fatalf("a .git appeared: %v", err)
	}
	if RepositoryGone(ctx, dir) {
		t.Fatal("the repository counts as gone")
	}

	// A second workspace shares the store and opens the same way.
	other := filepath.Join(t.TempDir(), "second")
	runJJ(t, dir, "workspace", "add", other)
	linked := openJJ(t, other, true)
	linkedSnapshot, err := linked.Snapshot(ctx)
	if err != nil || !linked.(*gitSession).JJ() || len(linkedSnapshot.Commits) < 2 {
		t.Fatalf("second workspace: %v %+v", err, linkedSnapshot.Commits)
	}
}

func TestJJColocatedOpensWithGitWhenChosen(t *testing.T) {
	dir := newJJRepository(t)
	first := openJJ(t, dir, true)
	snapshot, err := first.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !first.(*gitSession).JJColocated() {
		t.Fatal("a colocated repository is not marked as one")
	}
	// An abandoned change stays reachable through jj's keep refs.
	writeFile(t, filepath.Join(dir, "gone.txt"), "g\n")
	runJJ(t, dir, "describe", "-m", "gone")
	runJJ(t, dir, "abandon", "@")
	SetJJGitRepositories([]string{snapshot.Root})
	t.Cleanup(func() { SetJJGitRepositories(nil) })
	session := openJJ(t, dir, true).(*gitSession)
	if session.JJ() || !session.JJColocatedGit() {
		t.Fatalf("jj=%v chosen=%v", session.JJ(), session.JJColocatedGit())
	}
	chosen, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, commit := range chosen.Commits {
		if commit.Subject == "gone" {
			t.Fatalf("Git history lists an abandoned jj change: %+v", chosen.Commits)
		}
	}
}

// A workspace added to a colocated repository has no .git and borrows the main
// one, whose HEAD and index belong to the main worktree.
func TestJJWorkspaceOfColocatedRepositoryLeavesTheMainCheckoutAlone(t *testing.T) {
	dir := newJJRepository(t)
	runJJ(t, dir, "util", "snapshot")
	other := filepath.Join(t.TempDir(), "second")
	runJJ(t, dir, "workspace", "add", other)
	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join(dir, ".git", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	head, index := read("HEAD"), read("index")
	writeFile(t, filepath.Join(other, "there.txt"), "t\n")
	session := openJJ(t, other, true)
	ctx := context.Background()
	snapshot, err := session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !session.(*gitSession).JJ() || len(snapshot.Files) != 1 || snapshot.Files[0].Path != "there.txt" {
		t.Fatalf("files = %+v warnings = %v", snapshot.Files, snapshot.Warnings)
	}
	if read("HEAD") != head || read("index") != index {
		t.Fatal("the main worktree's HEAD or index changed")
	}
	// A folder inside the workspace finds it too.
	sub := filepath.Join(other, "deep")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	inside := openJJ(t, sub, true)
	if !inside.(*gitSession).JJ() {
		t.Fatal("a subfolder did not open the workspace")
	}
}

// jjRemoteTree is an SSH host's files, by path: a nil content is a folder.
type jjRemoteTree map[string][]byte

func (f jjRemoteTree) ReadFile(name string) ([]byte, error) {
	if content := f[name]; content != nil {
		return content, nil
	}
	return nil, os.ErrNotExist
}

func (f jjRemoteTree) Stat(name string) (os.FileInfo, error) {
	content, ok := f[name]
	if !ok {
		return nil, os.ErrNotExist
	}
	mode := fs.FileMode(0o644)
	if content == nil {
		mode = fs.ModeDir | 0o755
	}
	return fs.Stat(fstest.MapFS{"x": {Data: content, Mode: mode}}, "x")
}

func TestJJRemoteRepositoryIsFoundWithoutGitBesideIt(t *testing.T) {
	tree := jjRemoteTree{
		"/srv/app/.jj": nil, "/srv/app/.jj/repo": nil, "/srv/app/.jj/repo/store/git": nil,
		"/srv/app/.jj/repo/store/git_target": []byte("git"),
		"/srv/two/.jj":                       nil, "/srv/two/.jj/repo": []byte("../../app/.jj/repo"),
		"/srv/git/.git": nil, "/srv/git/.jj": nil,
	}
	for _, dir := range []string{"/srv/app", "/srv/app/deep/folder", "/srv/two"} {
		own := findRemoteJJOwnGit(tree, dir)
		if own == nil || own.gitDir != "/srv/app/.jj/repo/store/git" || !own.internal {
			t.Fatalf("%s: %+v", dir, own)
		}
		if env := own.env(); env[2] != "GIT_INDEX_FILE="+own.root+"/.jj/lazygitgo.index" {
			t.Fatalf("env %q", env)
		}
	}
	for _, dir := range []string{"/srv/git", "/srv", "/"} {
		if own := findRemoteJJOwnGit(tree, dir); own != nil {
			t.Fatalf("%s: %+v", dir, own)
		}
	}
}
