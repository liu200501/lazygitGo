package gitidentity

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func repositoryAt(t *testing.T, dir, remote, own string) string {
	t.Helper()
	email(t, dir, remote)
	if own != "" {
		for _, setting := range [][2]string{{"user.name", "Ada"}, {"user.email", own}} {
			if out, err := exec.Command("git", "-C", dir, "config", setting[0], setting[1]).CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
		}
	}
	return dir
}

func TestGlobalAuthorIsEmptyOnANewComputer(t *testing.T) {
	home(t, "")
	if author, err := GlobalAuthor(context.Background()); err != nil || author != (Author{}) {
		t.Fatalf("author = %+v, %v", author, err)
	}
	home(t, "[user]\n\tname = Ada Lovelace\n\temail = ada@home.org\n")
	if author, err := GlobalAuthor(context.Background()); err != nil || author.Name != "Ada Lovelace" || author.Email != "ada@home.org" {
		t.Fatalf("author = %+v, %v", author, err)
	}
}

func TestSuggestGroupsWhatRepositoriesSetThemselves(t *testing.T) {
	dir := home(t, "[user]\n\tname = Ada\n\temail = ada@home.org\n")
	code := filepath.Join(dir, "code")
	folders := []string{
		repositoryAt(t, filepath.Join(code, "a"), "git@gitlab.com:team/a.git", "ada@work.com"),
		repositoryAt(t, filepath.Join(code, "b"), "https://gitlab.com/other/b.git", "Ada@work.com"),
		// GitHub has both authors, under different owners.
		repositoryAt(t, filepath.Join(code, "c"), "git@github.com:work-inc/c.git", "ada@work.com"),
		repositoryAt(t, filepath.Join(code, "d"), "git@github.com:ada/d.git", ""),
		filepath.Join(code, "gone"),
		dir,
	}
	repositories := ReadRepositories(context.Background(), folders)
	if len(repositories) != 4 {
		t.Fatalf("read %d repositories: %+v", len(repositories), repositories)
	}
	got := load(t).Suggest(repositories)
	if len(got) != 1 || len(got[0].Folders) != 3 || got[0].Identity.Label != "work.com" || got[0].Identity.Name != "Ada" {
		t.Fatalf("suggestions = %+v", got)
	}
	var values []string
	for _, rule := range got[0].Added {
		values = append(values, rule.Value)
	}
	if strings.Join(values, " ") != "gitlab.com github.com/work-inc" {
		t.Fatalf("rules = %q", values)
	}
	// Once saved, there is nothing left to say, and Git agrees.
	save(t, got[0].Identity)
	if again := load(t).Suggest(ReadRepositories(context.Background(), folders)); len(again) != 0 {
		t.Fatalf("suggested again: %+v", again)
	}
	if who := email(t, filepath.Join(code, "new"), "git@gitlab.com:team/new.git"); who != "ada@work.com" {
		t.Fatalf("a new repository commits as %q", who)
	}
}

func TestSuggestNeverProposesARuleThatChangesAnotherRepository(t *testing.T) {
	dir := home(t, "[user]\n\tname = Ada\n\temail = ada@home.org\n")
	// The same owner and the same folder hold both authors.
	repositories := ReadRepositories(context.Background(), []string{
		repositoryAt(t, filepath.Join(dir, "code", "a"), "git@github.com:ada/a.git", "ada@work.com"),
		repositoryAt(t, filepath.Join(dir, "code", "b"), "git@github.com:ada/b.git", ""),
	})
	got := load(t).Suggest(repositories)
	if len(got) != 1 || len(got[0].Added) != 0 {
		t.Fatalf("suggestions = %+v", got)
	}
}

func TestExplainSaysWhy(t *testing.T) {
	dir := home(t, "[user]\n\tname = Ada\n\temail = ada@home.org\n")
	save(t, Identity{Label: "Work", Name: "Ada", Email: "ada@work.com", Rules: []Rule{rule(t, Remote, "gitlab.com")}})
	set := load(t)
	explain := func(folder string) Explanation {
		t.Helper()
		got, err := set.Explain(context.Background(), folder)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	work := explain(repositoryAt(t, filepath.Join(dir, "a"), "git@gitlab.com:team/a.git", ""))
	if !work.ByRule || work.Identity.Label != "Work" || work.Rule.Value != "gitlab.com" {
		t.Errorf("by rule: %+v", work)
	}
	if plain := explain(repositoryAt(t, filepath.Join(dir, "b"), "", "")); plain.ByRule || !plain.Known || !plain.Identity.Default {
		t.Errorf("default: %+v", plain)
	}
	if own := explain(repositoryAt(t, filepath.Join(dir, "c"), "", "ada@else.org")); !own.Own || own.Email != "ada@else.org" {
		t.Errorf("own: %+v", own)
	}
	if _, err := set.Explain(context.Background(), t.TempDir()); !errors.Is(err, ErrNotRepository) {
		t.Errorf("a plain folder gives %v", err)
	}
}

func TestAnIdentityBringsItsSSHKey(t *testing.T) {
	dir := home(t, "[user]\n\tname = Ada\n\temail = ada@home.org\n")
	save(t, Identity{Label: "Work", Name: "Ada", Email: "ada@work.com", SSHKey: "~/.ssh/id_work.pub", Rules: []Rule{rule(t, Remote, "gitlab.com")}})
	work := find(t, "Work")
	if work.SSHKey != "~/.ssh/id_work" {
		t.Fatalf("key = %q", work.SSHKey)
	}
	repo := filepath.Join(dir, "a")
	email(t, repo, "git@gitlab.com:team/a.git")
	out, _ := exec.Command("git", "-C", repo, "config", "core.sshCommand").Output()
	if got := strings.TrimSpace(string(out)); got != `ssh -i "~/.ssh/id_work" -o IdentitiesOnly=yes` {
		t.Fatalf("Git runs %q", got)
	}
	work.SSHKey = ""
	save(t, work)
	if out, err := exec.Command("git", "-C", repo, "config", "core.sshCommand").Output(); err == nil {
		t.Fatalf("the key stays: %s", out)
	}
	for _, bad := range []string{"relative/key", "~/.ssh/$(touch x)", "~/a\"b"} {
		work.SSHKey = bad
		if _, err := load(t).Save(context.Background(), work); !errors.Is(err, ErrSSHKey) {
			t.Errorf("%q gives %v", bad, err)
		}
	}
}

// A command the user wrote is theirs: saving something else must not touch it.
func TestAnSSHCommandOfTheUsersOwnStays(t *testing.T) {
	dir := home(t, "[includeIf \"gitdir:~/work/\"]\n\tpath = ~/.gitconfig-work\n")
	write(t, filepath.Join(dir, ".gitconfig-work"), "[user]\n\tname = Ada\n\temail = ada@work.com\n[core]\n\tsshCommand = ssh -F ~/special\n")
	work := find(t, "work")
	if work.SSHKey != "" {
		t.Fatalf("key = %q", work.SSHKey)
	}
	work.Name = "Ada L"
	save(t, work)
	if text := read(t, filepath.Join(dir, ".gitconfig-work")); !strings.Contains(text, "ssh -F ~/special") {
		t.Fatalf("the command is gone:\n%s", text)
	}
}
