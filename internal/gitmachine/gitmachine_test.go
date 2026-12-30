package gitmachine

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
)

func TestStateAndHowToInstallGit(t *testing.T) {
	for _, test := range []struct {
		output, command string
		allowed, ready  bool
	}{
		{"system=Debian GNU/Linux 12\nuser=root\nuid=0\ncontainer=yes\nmanager=apt-get\n", "apt-get update && apt-get install git", true, false},
		{"user=me\nuid=1000\nsudo=yes\nmanager=apt-get\n", "sudo apt-get update && sudo apt-get install git", true, false},
		{"user=node\nuid=1000\nmanager=apk\n", "apk add git", false, false},
		{"user=me\nuid=1000\nsudo=yes\nmanager=dnf\n", "sudo dnf install git", true, false},
		{"user=me\nuid=501\nsudo=yes\nmac=yes\ngit=/usr/bin/git\nproblem=xcrun: error: invalid active developer path\n", "xcode-select --install", true, false},
		{"user=me\nuid=501\nmac=yes\nmanager=brew\n", "brew install git", true, false},
		{"system=BusyBox\nuid=0\n", "", false, false},
		{"uid=0\nmanager=apk\ngit=/usr/bin/git\r\nversion=git version 2.43.0\r\nname=Ada = Lovelace\nemail=\n", "apk add git", true, true},
	} {
		state := parseState(test.output)
		command, allowed := state.InstallCommand()
		if command != test.command || allowed != test.allowed || state.Ready() != test.ready {
			t.Errorf("%q: %q %v %v", test.output, command, allowed, state.Ready())
		}
		if test.ready && (state.Version.String() != "2.43.0" || state.Name != "Ada = Lovelace") {
			t.Errorf("state = %+v", state)
		}
	}
}

func TestPushOutcomes(t *testing.T) {
	const ssh = "remote=origin\nremote=fork\nchosen=origin\nurl=git@github.com:me/a.git\ntried=push\n"
	const https = "remote=origin\nchosen=origin\nurl=https://me:secret@github.com/me/a.git\ntried=push\n"
	const refusal = "fatal: Could not read from remote repository.\n\nPlease make sure you have the correct access rights\nand the repository exists.\nTransferred: sent 1, received 2 bytes, in 0.1 seconds\nBytes per second: sent 1.0, received 2.0\n"
	for name, test := range map[string]struct {
		stdout, stderr string
		code           int
		late           bool
		want           Outcome
	}{
		"pushed":       {ssh, "debug1: Authentication succeeded (publickey).\nTo github.com:me/a.git\n * [new branch] HEAD -> x\n", 0, false, CanPush},
		"no commit":    {strings.Replace(ssh, "tried=push", "tried=read", 1), "", 0, false, CanRead},
		"no remote":    {"", "", 0, false, NoRemote},
		"first":        {ssh, "debug1: Server host key: ssh-ed25519 SHA256:abc\nHost key verification failed.\nfatal: Could not read from remote repository.\n", 128, false, UnknownHost},
		"changed":      {ssh, "@ WARNING: REMOTE HOST IDENTIFICATION HAS CHANGED! @\nHost key verification failed.\n", 128, false, ChangedHost},
		"no key":       {ssh, "debug1: Trying private key: /root/.ssh/id_rsa\ngit@github.com: Permission denied (publickey).\n", 128, false, NoKey},
		"unknown key":  {ssh, "debug1: Offering public key: /root/.ssh/id_ed25519 ED25519 SHA256:x\ngit@github.com: Permission denied (publickey).\n", 128, false, KeyRefused},
		"other ssh":    {ssh, "git@github.com: Permission denied (publickey).\n", 128, false, KeyRefused},
		"locked":       {ssh, "debug1: Server accepts key: /root/.ssh/id_ed25519\ngit@github.com: Permission denied (publickey).\n", 128, false, KeyLocked},
		"no ssh":       {ssh, "error: cannot run ssh: No such file or directory\nfatal: unable to fork\n", 128, false, NoSSH},
		"not mine":     {ssh, "debug1: Authentication succeeded (publickey).\nERROR: Permission to a/a.git denied to me.\nfatal: Could not read from remote repository.\n", 128, false, NoAccess},
		"hidden":       {ssh, "debug1: Authentication succeeded (publickey).\nERROR: Repository not found.\n", 128, false, NotFound},
		"gitea reader": {ssh, "debug1: Authentication succeeded (publickey).\nGitea: User: 2:bob with Key: 1:k is not authorized to write to ada/a.\n" + refusal, 128, false, NoAccess},
		"gitea none":   {ssh, "debug1: Authentication succeeded (publickey).\nGitea: Push to create is not enabled for users.\n" + refusal, 128, false, NotFound},
		"asks":         {https, "fatal: could not read Username for 'https://github.com': terminal prompts disabled\n", 128, false, NoCredentials},
		"refused":      {https, "remote: Invalid username or token.\nfatal: Authentication failed for 'https://me:secret@github.com/me/a.git/'\n", 128, false, CredentialsRefused},
		"forbidden":    {https, "remote: Permission to a/a.git denied to me.\nfatal: unable to access: The requested URL returned error: 403\n", 128, false, NoAccess},
		"offline":      {https, "fatal: unable to access: Could not resolve host: github.com\n", 128, false, Unreachable},
		"certificate":  {https, "fatal: unable to access: server certificate verification failed. CAfile: none\n", 128, false, Certificate},
		"slow":         {https, "", 0, true, Unreachable},
		"other's":      {"", "fatal: detected dubious ownership in repository at '/srv/a'\n", 128, false, Untrusted},
		"no transport": {https, "git: 'remote-https' is not a git command. See 'git --help'.\n", 128, false, Failed},
	} {
		got := readPush(test.stdout, test.stderr, test.code, test.late)
		if got.Outcome != test.want {
			t.Errorf("%s: outcome %d, want %d", name, got.Outcome, test.want)
		}
		if strings.HasPrefix(name, "gitea") && !strings.HasPrefix(got.Detail, "Gitea: ") {
			t.Errorf("%s: the server's words are missing from %q", name, got.Detail)
		}
		if strings.Contains(got.URL+got.Detail, "secret") || strings.Contains(got.Detail, "debug1") {
			t.Errorf("%s: shows %q %q", name, got.URL, got.Detail)
		}
	}
}

func TestSignInCommand(t *testing.T) {
	for remote, want := range map[string]string{
		"git@github.com:me/a.git":           "ssh -T git@github.com",
		"ssh://git@host.example:2222/a.git": "ssh -T -p 2222 git@host.example",
		"https://github.com/me/a.git":       "",
		"/srv/a.git":                        "",
		`C:\repos\a`:                        "",
		"git@$(id):a":                       "",
		"-oProxyCommand=x:a":                "",
	} {
		var push Push
		push.Host, push.Port, push.User, push.SSH = address(remote)
		if got := push.SignInCommand(); got != want {
			t.Errorf("%s: %q", remote, got)
		}
	}
}

func TestSetAuthorRefusesWhatIsNoAuthor(t *testing.T) {
	run := func(context.Context, string, string, ...string) (string, string, int, error) {
		return "", "error: could not lock config file /root/.gitconfig: Read-only file system\n", 255, nil
	}
	for _, name := range []string{" ", "a\nb"} {
		if SetAuthor(t.Context(), run, name, "a@b.c") == nil {
			t.Errorf("took %q", name)
		}
	}
	if err := SetAuthor(t.Context(), run, "a", "a@b.c"); err == nil || !strings.Contains(err.Error(), "Read-only") {
		t.Errorf("err = %v", err)
	}
	lost := errors.New("connection lost")
	if _, err := Read(t.Context(), func(context.Context, string, string, ...string) (string, string, int, error) { return "", "", 0, lost }); !errors.Is(err, lost) {
		t.Errorf("err = %v", err)
	}
}

// Run with GITMACHINE_WSL set to a distribution. It works in a folder of its own
// there, with a home of its own.
func TestLiveWSL(t *testing.T) {
	distribution := os.Getenv("GITMACHINE_WSL")
	if distribution == "" {
		t.Skip("GITMACHINE_WSL is not set")
	}
	plain := WSL(distribution)
	made, _, _, err := plain(t.Context(), "", "mktemp", "-d")
	home := strings.TrimSpace(made)
	if err != nil || !strings.HasPrefix(home, "/tmp/") {
		t.Fatalf("home %q: %v", home, err)
	}
	t.Cleanup(func() { _, _, _, _ = plain(context.Background(), "", "rm", "-rf", home) })
	run := Runner(func(ctx context.Context, dir, name string, args ...string) (string, string, int, error) {
		return plain(ctx, dir, "env", append([]string{"HOME=" + home, "SSH_AUTH_SOCK=", name}, args...)...)
	})
	before, err := Read(t.Context(), run)
	if err != nil || !before.Ready() || before.Name != "" {
		t.Fatalf("before = %+v, %v", before, err)
	}
	t.Logf("%+v", before)
	name := `Ada "the $HOME" O'Neil \ 李`
	if err := SetAuthor(t.Context(), run, name, "ada@example.com"); err != nil {
		t.Fatal(err)
	}
	if after, err := Read(t.Context(), run); err != nil || after.Name != name || after.Email != "ada@example.com" {
		t.Fatalf("after = %+v, %v", after, err)
	}
	setup := `cd "$1" && git init -q --bare server.git && git init -q work && cd work && git remote add origin ../server.git`
	if _, stderr, code, err := run(t.Context(), "", "sh", "-c", setup, "sh", home); code != 0 || err != nil {
		t.Fatal(stderr, err)
	}
	check := func(remote string, want Outcome) {
		t.Helper()
		got, err := CheckPush(t.Context(), run, home+"/work", remote)
		if err != nil || got.Outcome != want {
			t.Errorf("%s: %+v, %v", remote, got, err)
		}
	}
	check("", CanRead)
	more := `cd "$1/work" && git commit -q --allow-empty -m a && git remote add gone ../none.git && git remote add ssh git@github.com:git/git.git && git remote add web https://github.com/git/git.git && git remote add nowhere https://nowhere.invalid/a.git`
	if _, stderr, code, err := run(t.Context(), "", "sh", "-c", more, "sh", home); code != 0 || err != nil {
		t.Fatal(stderr, err)
	}
	check("", CanPush)
	if refs, _, _, _ := run(t.Context(), home+"/server.git", "git", "for-each-ref"); refs != "" {
		t.Errorf("the check pushed %q", refs)
	}
	check("gone", NotFound)
	check("ssh", UnknownHost)
	check("web", NoCredentials)
	check("nowhere", Unreachable)
	if _, err := Read(t.Context(), WSL("no-such-distribution")); err == nil {
		t.Error("read a distribution that is not there")
	} else {
		t.Log(err)
	}
}
