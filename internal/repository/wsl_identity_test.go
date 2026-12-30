package repository

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/FleetingEcho/flit/wsl"
)

func TestWSLCommandRouting(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows only")
	}
	cmd := exec.Command("git", "status", "--", "a b")
	cmd.Dir = "\\\\wsl.localhost\\Ubuntu\\home\\me\\my repo"
	cmd.Env = []string{"GIT_LITERAL_PATHSPECS=1", "HOME=C:/Windows"}
	routeWSLGit(cmd)
	want := []string{"wsl.exe", "--distribution", "Ubuntu", "--cd", "/home/me/my repo", "--exec", "env", "LC_ALL=C", "GIT_TERMINAL_PROMPT=0", "GIT_LITERAL_PATHSPECS=1", "git", "status", "--", "a b"}
	if !slices.Equal(cmd.Args, want) {
		t.Fatalf("got %q", cmd.Args)
	}
	if got := wslRevParsePaths(cmd.Dir, "/home/me/my repo\n"); got != cmd.Dir+"\n" {
		t.Fatalf("root %q", got)
	}
}

func TestWSLRejectWindowsIndex(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows only")
	}
	cmd := exec.Command("git", "add", "-A")
	cmd.Dir = "//wsl.localhost/Ubuntu/tmp"
	cmd.Env = []string{"GIT_INDEX_FILE=C:/temp/index"}
	routeWSLGit(cmd)
	if cmd.Err == nil {
		t.Fatal("unmapped temporary index was silently dropped")
	}
}

func TestWSLOpen(t *testing.T) {
	path := os.Getenv("TEST_WSL_REPO")
	if path == "" {
		t.Skip("set TEST_WSL_REPO to a WSL repository")
	}
	ctx := context.Background()
	session, err := (Opener{}).Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	s := session.(*gitSession)
	name, email, err := s.UserIdentity(ctx)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := s.Snapshot(ctx)
	t.Log(snap.Root, snap.Branch, name, email, snap.Warnings)
	if err != nil {
		t.Fatal(err)
	}
	if !isWSLDir(snap.Root) {
		t.Fatalf("unexpected root %q", snap.Root)
	}
	distro, dir, _ := wsl.ParsePath(path)
	for key, got := range map[string]string{"user.name": name, "user.email": email} {
		out, err := hidden(exec.Command("wsl.exe", "-d", distro, "--cd", dir, "--exec", "git", "config", "--default", "", "--get", key)).Output()
		if err != nil || strings.TrimSpace(string(out)) != got {
			t.Errorf("%s: got %q, WSL returned %q (%v)", key, got, out, err)
		}
	}
}

func TestWSLWorkflow(t *testing.T) {
	share := filepath.VolumeName(os.Getenv("TEST_WSL_REPO"))
	if !isWSLDir(share) {
		t.Skip("set TEST_WSL_REPO to a WSL repository")
	}
	ctx := context.Background()
	base, err := os.MkdirTemp(filepath.Join(share, "tmp"), "lazygitgo-wsl-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(base)
	run := func(cmd *exec.Cmd) string {
		t.Helper()
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v %s", cmd.Args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git := func(root string, args ...string) string { t.Helper(); return run(GitCommand(ctx, root, args...)) }
	git(base, "init", "-b", "main")
	write := func(root, data string) {
		if err := os.WriteFile(filepath.Join(root, "data"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(base, "initial")
	git(base, "add", "data")
	git(base, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "-m", "initial")
	_, linux, _ := wsl.ParsePath(base)
	root := filepath.Join(base, "clone with spaces")
	if err := cloneRepository(ctx, CloneOptions{URL: "file://" + linux, Destination: root}, nil, true); err != nil {
		t.Fatal(err)
	}
	if got := run(WorkspaceShell(ctx, root, "pwd")); got != linux+"/clone with spaces" {
		t.Fatal(got)
	}
	linked := filepath.Join(base, "linked")
	git(root, "worktree", "add", "-b", "other", linked)
	git(root, "config", "user.name", "WSL Test")
	git(root, "config", "user.email", "wsl@example.invalid")
	git(root, "config", "commit.gpgsign", "false")
	session, err := (Opener{}).Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	s := session.(*gitSession)
	rows, err := s.ListWorktrees(ctx)
	if err != nil || len(rows) != 2 {
		t.Fatalf("%+v %v", rows, err)
	}
	for _, row := range rows {
		if row.Missing || !isWSLDir(row.Path) || row.Current != (row.Path == root) {
			t.Fatalf("%+v", row)
		}
	}
	write(root, "staged")
	git(root, "add", "data")
	write(root, "unstaged")
	hash, err := s.WorktreeStateCommit(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	if git(root, "show", ":data") != "staged" || git(root, "show", hash+":data") != "unstaged" {
		t.Fatal("snapshot index isolation failed")
	}
	cmd := s.cmd.New([]string{"git", "reset", "--soft", "HEAD"}).AddEnvVars("GIT_REFLOG_ACTION=wsl-test")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if got := git(root, "reflog", "-1", "--format=%gs"); !strings.Contains(got, "wsl-test") {
		t.Fatal(got)
	}

	if err := s.Commit(ctx, "staged change", "", false); err != nil {
		t.Fatal(err)
	}
	if git(root, "log", "-1", "--format=%an <%ae>") != "WSL Test <wsl@example.invalid>" {
		t.Fatal("wrong commit identity")
	}
	git(base, "switch", "--detach")
	if err := s.Push(ctx); err != nil {
		t.Fatal(err)
	}
	if git(base, "show", "main:data") != "staged" {
		t.Fatal("push did not update main")
	}
	git(base, "switch", "main")
	git(base, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "upstream")
	if err := s.Pull(ctx); err != nil {
		t.Fatal(err)
	}
	if git(root, "rev-parse", "HEAD") != git(base, "rev-parse", "HEAD") {
		t.Fatal("pull did not update main")
	}
}

func TestWSLGitHookScript(t *testing.T) {
	windows := gitHookScript("pre-push", `C:/it's/lazygitgo.exe`, []string{"a"}, false)
	if strings.Contains(windows, "wslpath") || strings.Contains(windows, "WSLENV") {
		t.Fatal(windows)
	}
	script := gitHookScript("pre-push", `C:/it's/lazygitgo.exe`, []string{"a"}, true)
	for _, want := range []string{`bin="$(wslpath -u 'C:/it'\''s/lazygitgo.exe')"`, "GIT_INDEX_FILE", GitHookJudgedEnv, "${WSLENV:+:$WSLENV}"} {
		if !strings.Contains(script, want) {
			t.Fatalf("missing %s in\n%s", want, script)
		}
	}
}

func TestWSLEditor(t *testing.T) {
	if got := wslEditor("'//wsl.localhost/Ubuntu/tmp/a dir/edit'"); got != "sh '/tmp/a dir/edit'" {
		t.Fatal(got)
	}
	for _, same := range []string{":", "true", "vim", `"C:/not closed.exe`, "'C:/script'"} {
		if got := wslEditor(same); got != same {
			t.Fatal(got)
		}
	}
	want := `f() { "$(wslpath -u 'C:/it'\''s here/app.exe')" "$(wslpath -w "$1")"; }; f`
	if got := wslEditor(`"C:/it's here/app.exe"`); got != want {
		t.Fatal(got)
	}
}
