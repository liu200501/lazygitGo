package repository

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/FleetingEcho/flit/wsl"
	"github.com/FleetingEcho/lazygitGo/internal/executil"
	"github.com/jesseduffield/lazygit/pkg/app/daemon"
	"github.com/sirupsen/logrus"
)

// Git inside WSL runs this test program as its editor, as it runs the app.
func init() {
	if daemon.InDaemonMode() {
		release := executil.HideChildConsoles()
		daemon.Handle(logrus.New().WithField("component", "git-editor"))
		release()
		os.Exit(0)
	}
}

func TestWSLHistoryRewrite(t *testing.T) {
	share := filepath.VolumeName(os.Getenv("TEST_WSL_REPO"))
	if !isWSLDir(share) {
		t.Skip("set TEST_WSL_REPO to a WSL repository")
	}
	ctx := context.Background()
	base, err := os.MkdirTemp(filepath.Join(share, "tmp"), "lazygitgo-history-")
	if err != nil {
		t.Fatal(err)
	}
	defer RemoveAll(base)
	git := func(args ...string) string {
		t.Helper()
		out, err := GitCommand(ctx, base, args...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "-b", "main")
	git("config", "user.name", "Test")
	git("config", "user.email", "test@example.invalid")
	git("config", "commit.gpgsign", "false")
	for _, name := range []string{"a", "b", "c", "d", "e"} {
		if err := os.WriteFile(filepath.Join(base, name), []byte(name+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		git("add", name)
		git("commit", "-qm", "add "+name)
	}
	// A repository that signs its commits rewrites history too.
	_, linux, _ := wsl.ParsePath(base)
	if out, err := WorkspaceShell(ctx, base, "ssh-keygen -q -t ed25519 -N '' -f .git/signkey").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	git("config", "gpg.format", "ssh")
	git("config", "user.signingkey", linux+"/.git/signkey")
	git("config", "commit.gpgsign", "true")
	session, err := Opener{}.Open(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	s := session.(*gitSession)
	commit := func(subject string) Commit {
		t.Helper()
		snapshot, err := s.Snapshot(ctx)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(snapshot.Commits, func(c Commit) bool { return c.Subject == subject })
		if i < 0 {
			t.Fatalf("no commit %q", subject)
		}
		return snapshot.Commits[i]
	}
	check := func(step string, err error, want string) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}
		if got := strings.ReplaceAll(git("log", "--format=%s"), "\n", ","); got != want {
			t.Fatalf("%s: %s", step, got)
		}
	}
	check("reword", s.RewordCommit(ctx, commit("add b"), "add b2", ""), "add e,add d,add c,add b2,add a")
	check("drop", s.DropCommit(ctx, commit("add c")), "add e,add d,add b2,add a")
	check("move", s.MoveCommit(ctx, commit("add d"), MoveCommitOlder), "add e,add b2,add d,add a")
	if err := os.WriteFile(filepath.Join(base, "a"), []byte("changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git("add", "a")
	check("amend", s.AmendCommit(ctx, commit("add d")), "add e,add b2,add d,add a")
	if got := git("show", "--format=", "--name-only", "HEAD~2"); got != "a\nd" {
		t.Fatalf("amend: %q", got)
	}
	check("squash", s.EditCommitRange(ctx, []Commit{commit("add b2"), commit("add d")}, RangeSquash), "add e,add d,add a")
	check("edit", s.EditCommit(ctx, commit("add d")), "add d,add a")
	git("rebase", "--continue")
	check("continue", nil, "add e,add d,add a")
}
