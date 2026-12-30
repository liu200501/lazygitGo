package repository

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestAuthorSourceSaysWhereTheAuthorComesFrom(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	global, work := filepath.Join(home, "gitconfig"), filepath.Join(home, "work.gitconfig")
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	dir := filepath.Join(home, "repo")
	run := func(args ...string) {
		t.Helper()
		command := exec.Command("git", args...)
		command.Dir = home
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, output)
		}
	}
	for path, text := range map[string]string{
		global: "[user]\n\tname = Me\n\temail = me@home.example\n[includeIf \"gitdir:" + filepath.ToSlash(home) + "/\"]\n\tpath = work.gitconfig\n",
		work:   "[user]\n\temail = me@work.example\n",
	} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-q", dir)
	run("-C", dir, "remote", "add", "fork", "https://github.com/me/x.git")
	run("-C", dir, "remote", "add", "origin", "git@gitlab.com:me/x.git")
	run("-C", dir, "commit", "-q", "--allow-empty", "-m", "first")

	ctx := context.Background()
	opened, err := (Opener{}).Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	s := opened.(*gitSession)
	source, err := s.AuthorSource(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if source.Name != "Me" || source.Email != "me@work.example" || source.Scope != "global" || !sameDirectory(source.File, work) {
		t.Fatalf("source %+v", source)
	}
	if !slices.Equal(source.Remotes, []string{"git@gitlab.com:me/x.git", "https://github.com/me/x.git"}) || filepath.Base(source.GitDir) != ".git" {
		t.Fatalf("repository %+v", source)
	}

	if err := s.SetRepositoryAuthor(ctx, "Me Too", "me@lab.example", "", ""); err != nil {
		t.Fatal(err)
	}
	if source, err = s.AuthorSource(ctx); err != nil || source.Name != "Me Too" || source.Email != "me@lab.example" ||
		source.Scope != "local" || source.Accepted != "me@lab.example" {
		t.Fatalf("after setting it here: %+v, %v", source, err)
	}
	if err := s.ClearRepositoryAuthor(ctx); err != nil {
		t.Fatal(err)
	}
	if source, err = s.AuthorSource(ctx); err != nil || source.Email != "me@work.example" || source.Accepted != "" {
		t.Fatalf("after clearing it: %+v, %v", source, err)
	}
	if text, _ := os.ReadFile(filepath.Join(dir, ".git", "config")); strings.Contains(string(text), "[user]") {
		t.Fatalf("left behind:\n%s", text)
	}
	if err := s.AcceptAuthor(ctx, "me@work.example"); err != nil {
		t.Fatal(err)
	}
	if source, err = s.AuthorSource(ctx); err != nil || source.Accepted != "me@work.example" || source.Scope != "global" {
		t.Fatalf("after accepting it: %+v, %v", source, err)
	}
}
