package repository

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCommitTreeReadsACommitNotTheFolder(t *testing.T) {
	ctx := context.Background()
	dir, full := recoveryRepository(t)
	session := full.(CommitTreeSession)
	write := func(name, content string) {
		t.Helper()
		file := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("src/deep/中文 [a].txt", "then\n")
	write("src/main.go", "package main\n")
	write("picture.bin", "a\x00b")
	write("big.txt", strings.Repeat("x", commitTreeFileLimit+1))
	runGit(t, dir, "add", "-A", "-f")
	// A link, a submodule, and a file whose content was not downloaded.
	write("target", "src/main.go")
	link := strings.TrimSpace(gitOutput(t, dir, "hash-object", "-w", "--no-filters", "target"))
	if err := os.Remove(filepath.Join(dir, "target")); err != nil {
		t.Fatal(err)
	}
	const submodule = "1111111111111111111111111111111111111111"
	runGit(t, dir, "update-index", "--add", "--cacheinfo", "120000,"+link+",link")
	runGit(t, dir, "update-index", "--add", "--cacheinfo", "160000,"+submodule+",module")
	write("lost.txt", "never downloaded\n")
	lost := strings.TrimSpace(gitOutput(t, dir, "hash-object", "-w", "--no-filters", "lost.txt"))
	runGit(t, dir, "add", "-f", "lost.txt")
	runGit(t, dir, "-c", "user.name=T", "-c", "user.email=t@example.com", "commit", "-m", "files")
	object := filepath.Join(dir, ".git", "objects", lost[:2], lost[2:])
	if err := os.Chmod(object, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(object); err != nil {
		t.Fatal(err)
	}
	write("src/deep/中文 [a].txt", "now\n")
	write("src/new.go", "package main\n")

	entries, err := session.CommitTree(ctx, "HEAD", []string{"", "src", "src/deep", "gone"})
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, entry := range entries {
		found[entry.Path] = entry.Folder
	}
	for path, folder := range map[string]bool{"src": true, "src/deep": true, "src/main.go": false, "src/deep/中文 [a].txt": false, "picture.bin": false} {
		if got, ok := found[path]; !ok || got != folder {
			t.Errorf("%s: listed %v, a folder %v", path, ok, got)
		}
	}
	if _, ok := found["src/new.go"]; ok {
		t.Error("a file outside the commit is listed")
	}
	file := func(path string) CommitTreeFile {
		t.Helper()
		got, err := session.CommitTreeFile(ctx, "HEAD", path)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := file("src/deep/中文 [a].txt"); string(got.Data) != "then\n" {
		t.Errorf("the file reads %q", got.Data)
	}
	if got := file("picture.bin"); string(got.Data) != "a\x00b" {
		t.Errorf("the binary file reads %q", got.Data)
	}
	if got := file("big.txt"); !got.TooLarge || got.Data != nil {
		t.Error("a very large file was read")
	}
	for _, path := range []string{"src/new.go", "gone/file", "src"} {
		if !file(path).Missing {
			t.Errorf("%s is said to be a file of the commit", path)
		}
	}
	if got := file("link"); !got.Link || string(got.Data) != "src/main.go" {
		t.Errorf("the link reads %+v", got)
	}
	if got := file("module"); got.Submodule != submodule || got.Missing {
		t.Errorf("the submodule reads %+v", got)
	}
	if got := file("lost.txt"); !got.Absent || got.Missing {
		t.Errorf("a file whose content is not here reads %+v", got)
	}
	paths, err := session.CommitTreePaths(ctx, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"src/deep/中文 [a].txt", "module", "link"} {
		if !slices.Contains(paths, path) {
			t.Errorf("%s is not among all files", path)
		}
	}
	if slices.Contains(paths, "src/new.go") || slices.Contains(paths, "src") {
		t.Errorf("all files are %q", paths)
	}
	if _, err := session.CommitTree(ctx, "--help", []string{""}); err == nil {
		t.Error("an option was taken for a revision")
	}
}
