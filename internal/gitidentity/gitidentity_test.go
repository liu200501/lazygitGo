package gitidentity

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// home gives a test a home folder of its own: nothing here may reach the real
// Git configuration.
func home(t *testing.T, config string) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("GIT_CONFIG_GLOBAL", "")
	_ = os.Unsetenv("GIT_CONFIG_GLOBAL")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	if config != "" {
		write(t, filepath.Join(dir, ".gitconfig"), config)
	}
	return dir
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// email is who Git itself would commit as in a new repository.
func email(t *testing.T, dir, remote string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) string {
		command := exec.Command("git", args...)
		command.Dir = dir
		output, err := command.Output()
		if err != nil && args[0] != "config" {
			t.Fatalf("git %v: %v", args, err)
		}
		return strings.TrimSpace(string(output))
	}
	git("init", "-q")
	if remote != "" {
		git("remote", "add", "origin", remote)
	}
	return git("config", "user.email")
}

func load(t *testing.T) Set {
	t.Helper()
	set, err := Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func rule(t *testing.T, kind RuleKind, value string) Rule {
	t.Helper()
	r, err := NewRule(kind, value)
	if err != nil {
		t.Fatalf("rule %q: %v", value, err)
	}
	return r
}

func save(t *testing.T, identity Identity) {
	t.Helper()
	change, err := load(t).Save(context.Background(), identity)
	if err != nil {
		t.Fatal(err)
	}
	if err := change.Apply(filepath.Join(t.TempDir(), "backups")); err != nil {
		t.Fatal(err)
	}
}

func find(t *testing.T, label string) Identity {
	t.Helper()
	for _, identity := range load(t).Identities {
		if identity.Label == label {
			return identity
		}
	}
	t.Fatalf("no identity %q in %+v", label, load(t).Identities)
	return Identity{}
}

const original = "# mine\n[user]\n\tname = Me\n\temail = me@home.example ; keep\n[alias]\n\tst = status\n"

func TestRulesDecideWhoGitCommitsAs(t *testing.T) {
	dir := home(t, original)
	save(t, Identity{Label: "公司", Name: "Me", Email: "me@work.example",
		Rules: []Rule{rule(t, Folder, "~/work"), rule(t, Remote, "gitlab.com"), rule(t, Remote, "github.com/team")}})
	save(t, Identity{Label: "Inner", Name: "Me", Email: "me@inner.example", Rules: []Rule{rule(t, Remote, "git.example.com:8443")}})
	for _, test := range []struct{ folder, remote, want string }{
		{"work/a", "", "me@work.example"},
		{"work/deep/er/b", "https://github.com/me/x.git", "me@work.example"},
		{"other/a", "", "me@home.example"},
		{"other/b", "git@gitlab.com:me/x.git", "me@work.example"},
		{"other/c", "git@gitlab.com:group/sub/x.git", "me@work.example"},
		{"other/d", "https://gitlab.com/me/x.git", "me@work.example"},
		{"other/e", "https://token@gitlab.com/me/x.git", "me@work.example"},
		{"other/f", "ssh://git@gitlab.com/me/x.git", "me@work.example"},
		{"other/g", "ssh://git@gitlab.com:2222/me/x.git", "me@work.example"},
		{"other/h", "git@github.com:me/x.git", "me@home.example"},
		{"other/i", "git@github.com:team/x.git", "me@work.example"},
		{"other/j", "https://github.com/team/x.git", "me@work.example"},
		{"other/k", "https://github.com/teammate/x.git", "me@home.example"},
		{"other/l", "https://notgitlab.com/me/x.git", "me@home.example"},
		{"other/m", "https://git.example.com:8443/me/x.git", "me@inner.example"},
		{"other/n", "http://git.example.com:8443/me/x.git", "me@inner.example"},
		{"other/o", "git@git.example.com:me/x.git", "me@inner.example"},
	} {
		if got := email(t, filepath.Join(dir, test.folder), test.remote); got != test.want {
			t.Errorf("%s with %s commits as %s, not %s", test.folder, test.remote, got, test.want)
		}
	}
	work := find(t, "公司")
	if len(work.Rules) != 3 || work.Rules[0].Value != "~/work" || work.Rules[1].Value != "gitlab.com" || work.Rules[2].Value != "github.com/team" {
		t.Fatalf("the rules read back as %+v", work.Rules)
	}
	if inner := find(t, "Inner"); len(inner.Rules) != 1 || inner.Rules[0].Value != "git.example.com:8443" {
		t.Fatalf("the server with a port reads back as %+v", inner.Rules)
	}
	if got := read(t, filepath.Join(dir, ".gitconfig")); !strings.HasPrefix(got, original) {
		t.Fatalf("what was there changed:\n%s", got)
	}
}

func TestDeletingAnIdentityRestoresTheConfiguration(t *testing.T) {
	dir := home(t, original)
	save(t, Identity{Label: "Work", Name: "Me", Email: "me@work.example",
		Rules: []Rule{rule(t, Folder, "~/work"), rule(t, Remote, "gitlab.com")}})
	work := find(t, "Work")
	change, err := load(t).Delete(context.Background(), work)
	if err != nil {
		t.Fatal(err)
	}
	backups := filepath.Join(t.TempDir(), "backups")
	if err := change.Apply(backups); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(dir, ".gitconfig")); got != original {
		t.Fatalf("left behind:\n%s", got)
	}
	if _, err := os.Stat(work.File); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the identity's file is still there: %v", err)
	}
	if list, _ := os.ReadDir(backups); len(list) != 2 {
		t.Fatalf("%d backups, not of both files", len(list))
	}
}

func TestIdentitiesTheUserWroteAreReadAndKept(t *testing.T) {
	dir := home(t, original+"[includeIf \"gitdir:~/lab/\"]\n\tpath = .gitconfig-lab\n[includeIf \"onbranch:x\"]\n\tpath = ~/aliases\n[includeIf \"gitdir:~/gone/\"]\n\tpath = ~/gone\n")
	write(t, filepath.Join(dir, ".gitconfig-lab"), "[user]\n\temail = me@lab.example\n[core]\n\tautocrlf = input\n")
	write(t, filepath.Join(dir, "aliases"), "[alias]\n\tx = log\n")
	set := load(t)
	if len(set.Identities) != 2 {
		t.Fatalf("identities %+v", set.Identities)
	}
	lab := find(t, "lab")
	if len(lab.Rules) != 1 || lab.Rules[0].Value != "~/lab" {
		t.Fatalf("rules %+v", lab.Rules)
	}
	lab.Name, lab.Rules = "Me", append(lab.Rules, rule(t, Remote, "lab.example"))
	save(t, lab)
	if got := read(t, filepath.Join(dir, ".gitconfig-lab")); !strings.Contains(got, "autocrlf = input") {
		t.Fatalf("lost another setting:\n%s", got)
	}
	change, err := load(t).Delete(context.Background(), find(t, "lab"))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range change.Files {
		if file.Remove {
			t.Fatal("deletes a file the user wrote")
		}
	}
}

func TestTheCloserFolderWins(t *testing.T) {
	dir := home(t, original)
	save(t, Identity{Label: "Inner", Name: "Me", Email: "inner@x.example", Rules: []Rule{rule(t, Folder, "~/work/oss")}})
	save(t, Identity{Label: "Outer", Name: "Me", Email: "outer@x.example", Rules: []Rule{rule(t, Folder, "~/work")}})
	if got := email(t, filepath.Join(dir, "work/oss/a"), ""); got != "inner@x.example" {
		t.Fatalf("the inner folder commits as %s", got)
	}
	if got := email(t, filepath.Join(dir, "work/a"), ""); got != "outer@x.example" {
		t.Fatalf("the outer folder commits as %s", got)
	}
}

func TestTheDefaultStaysBelowTheRules(t *testing.T) {
	dir := home(t, "")
	save(t, Identity{Label: "Work", Name: "Me", Email: "me@work.example", Rules: []Rule{rule(t, Folder, "~/work")}})
	standard := load(t).Identities[0]
	standard.Name, standard.Email = "Me", "me@home.example"
	save(t, standard)
	if got := email(t, filepath.Join(dir, "work/a"), ""); got != "me@work.example" {
		t.Fatalf("the default won over the rule: %s", got)
	}
	if got := email(t, filepath.Join(dir, "b"), ""); got != "me@home.example" {
		t.Fatalf("the default is %s", got)
	}
}

func TestSigningKeyBringsItsFormat(t *testing.T) {
	home(t, original)
	save(t, Identity{Label: "Work", Name: "Me", Email: "me@work.example", SigningKey: "~/.ssh/id.pub"})
	work := find(t, "Work")
	if got := read(t, work.File); !strings.Contains(got, "format = ssh") {
		t.Fatalf("no format:\n%s", got)
	}
	work.SigningKey = ""
	save(t, work)
	if got := read(t, work.File); strings.Contains(got, "gpg") || strings.Contains(got, "signingkey") {
		t.Fatalf("left behind:\n%s", got)
	}
}

func TestApplyRefusesWhatItDidNotShow(t *testing.T) {
	dir := home(t, original)
	config := filepath.Join(dir, ".gitconfig")
	change, err := load(t).Save(context.Background(), Identity{Label: "Work", Name: "Me", Email: "me@work.example", Rules: []Rule{rule(t, Folder, "~/work")}})
	if err != nil {
		t.Fatal(err)
	}
	if read(t, config) != original {
		t.Fatal("planning wrote the configuration")
	}
	write(t, config+".lock", "")
	if err := change.Apply(filepath.Join(dir, "b")); !errors.Is(err, ErrLocked) {
		t.Fatalf("a locked configuration gives %v", err)
	}
	if err := os.Remove(config + ".lock"); err != nil {
		t.Fatal(err)
	}
	write(t, config, original+"# more\n")
	if err := change.Apply(filepath.Join(dir, "b")); !errors.Is(err, ErrChanged) {
		t.Fatalf("a changed configuration gives %v", err)
	}
	if read(t, config) != original+"# more\n" {
		t.Fatal("wrote over the change")
	}
}

func TestALinkedConfigurationStaysALink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need a privilege on Windows")
	}
	dir := home(t, "")
	real := filepath.Join(dir, "dotfiles", "gitconfig")
	write(t, real, original)
	if err := os.Chmod(real, 0o600); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(dir, ".gitconfig")
	if err := os.Symlink(real, config); err != nil {
		t.Fatal(err)
	}
	save(t, Identity{Label: "Work", Name: "Me", Email: "me@work.example", Rules: []Rule{rule(t, Folder, "~/work")}})
	if info, err := os.Lstat(config); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("the link was replaced")
	}
	if info, err := os.Stat(real); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the permissions changed: %v", info.Mode())
	}
	if !strings.Contains(read(t, real), "includeIf") {
		t.Fatal("the linked file was not written")
	}
}

func TestNewRuleReadsWhatPeopleType(t *testing.T) {
	dir := home(t, "")
	for _, test := range []struct {
		kind        RuleKind
		typed, want string
	}{
		{Folder, "~/work/", "~/work"},
		{Folder, filepath.Join(dir, "work"), "~/work"},
		{Folder, "work", ""},
		{Folder, "", ""},
		{Folder, "~/a*", ""},
		{Remote, "GitLab.com", "gitlab.com"},
		{Remote, "gitlab.com/team/", "gitlab.com/team"},
		{Remote, "https://gitlab.com/team/app.git", "gitlab.com/team"},
		{Remote, "git@gitlab.com:team/app.git", "gitlab.com/team"},
		{Remote, "ssh://git@git.example.com:2222/team/app.git", "git.example.com/team"},
		{Remote, "https://git.example.com:8443", "git.example.com:8443"},
		{Remote, "", ""},
		{Remote, "two words", ""},
		{Remote, "gitlab.com/*", ""},
	} {
		got, err := NewRule(test.kind, test.typed)
		if got.Value != test.want || (err == nil) != (test.want != "") {
			t.Errorf("%q reads as %q (%v), not %q", test.typed, got.Value, err, test.want)
		}
	}
}

func TestTwoIdentitiesCannotShareARule(t *testing.T) {
	home(t, original)
	save(t, Identity{Label: "A", Name: "Me", Email: "a@x.example", Rules: []Rule{rule(t, Remote, "gitlab.com")}})
	_, err := load(t).Save(context.Background(), Identity{Label: "B", Name: "Me", Email: "b@x.example", Rules: []Rule{rule(t, Remote, "gitlab.com")}})
	if !errors.Is(err, ErrTaken) {
		t.Fatalf("got %v", err)
	}
}

func TestMismatch(t *testing.T) {
	hub := Identity{Label: "hub", Email: "me@hub.example", Rules: []Rule{{Kind: Remote, Value: "github.com"}}}
	lab := Identity{Label: "lab", Email: "me@lab.example", Rules: []Rule{{Kind: Remote, Value: "gitlab.com"}}}
	team := Identity{Label: "team", Email: "me@team.example", Rules: []Rule{{Kind: Remote, Value: "gitlab.com/team"}}}
	folder := Identity{Label: "folder", Email: "me@folder.example", Rules: []Rule{{Kind: Folder, Value: "~/x"}}}
	set := Set{Identities: []Identity{{Default: true, Email: "me@home.example"}, hub, lab, team, folder}}
	const github, gitlab, other = "git@github.com:me/x.git", "https://gitlab.com/me/x.git", "https://codeberg.org/me/x.git"
	for _, test := range []struct {
		email   string
		remotes []string
		label   string
		wrong   bool
	}{
		{"me@hub.example", []string{github}, "", false},
		{"ME@hub.example", []string{github}, "", false},
		{"me@hub.example", []string{gitlab}, "lab", true},
		{"me@lab.example", []string{"git@gitlab.com:team/x.git"}, "team", true},
		{"me@team.example", []string{"git@gitlab.com:team/x.git"}, "", false},
		{"me@home.example", []string{gitlab}, "lab", true},
		{"me@home.example", []string{other}, "", false},
		{"me@hub.example", []string{other}, "", true},
		{"me@folder.example", []string{other}, "", false},
		{"unknown@x.example", []string{other}, "", false},
		{"me@hub.example", []string{gitlab, github}, "", false},
		{"me@lab.example", []string{gitlab, github}, "", false},
		{"me@hub.example", nil, "", false},
		{"me@hub.example", []string{"/srv/x.git"}, "", false},
	} {
		found, wrong := set.Mismatch(test.email, test.remotes)
		if found.Label != test.label || wrong != test.wrong {
			t.Errorf("%s at %v gives %q, %v", test.email, test.remotes, found.Label, wrong)
		}
	}
}
