package app

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// openFixture submits the picker's path field with Enter, which is how a
// typed path opens now that the picker has no separate Open button.
func openFixture(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click("Folder path"); err != nil {
		t.Fatalf("focus the repository field: %v", err)
	}
	tt.Key(0, ui.KeyEnter)
}

func TestBuildDiffStateForUntrackedFile(t *testing.T) {
	state, err := buildDiffState(
		editor.DiffUnified,
		false,
		repository.File{Path: "new.go"},
		repository.Diff{NewText: "package new\n", Kind: "Untracked"},
		repository.DiffOptions{ContextLines: 3},
	)
	if err != nil {
		t.Fatal(err)
	}
	if state.Old.String() != "" || state.New.String() != "package new\n" {
		t.Fatalf("unexpected diff texts %q and %q", state.Old.String(), state.New.String())
	}
}

func TestWaitForUpdateRunsPendingCallbackAfterWakeCoalesces(t *testing.T) {
	u := newUpdates()
	run := false
	u.update(func() { run = true })
	<-u.done // Simulate a frame consuming the coalesced wake before the waiter.

	u.waitForUpdate(t)
	if !run {
		t.Fatal("pending update did not run after its coalesced wake was consumed")
	}
}

// The command-line path travels through the same shell startup as the real
// app. Exercise actual Git repositories, including `lazygitgo ./` from inside
// one and a path containing whitespace, without opening a native window.
func TestLaunchPathOpensRealRepository(t *testing.T) {
	for _, test := range []struct {
		name     string
		folder   string
		argument string
		inside   bool
	}{
		{name: "current directory", folder: "current-repo", argument: "./", inside: true},
		{name: "path with spaces", folder: "repository with spaces", argument: "./repository with spaces"},
	} {
		t.Run(test.name, func(t *testing.T) {
			parent := t.TempDir()
			runGitIn(t, parent, "init", "--initial-branch=main", test.folder)
			root := filepath.Join(parent, test.folder)
			if test.inside {
				t.Chdir(root)
			} else {
				t.Chdir(parent)
			}

			s := newShell(repository.Opener{})
			updated := newUpdates()
			s.update = updated.update
			s.invalidate = func() {}
			t.Cleanup(s.shutdown)
			s.start(launchPath([]string{test.argument}))
			tester := ui.NewTester(s.view, 1000, 700)
			t.Cleanup(tester.Close)
			a := s.activeApp()
			for range 20 {
				tester.Frame()
				if a.state == stateReady && !a.repositoryDetailsLoading && len(updated.done) == 0 {
					break
				}
				updated.waitForUpdate(t)
			}
			tester.Frame()
			if a.state != stateReady || !s.activeTab().repository() {
				t.Fatalf("%s did not open directly: state=%v error=%q", test.argument, a.state, a.errMessage)
			}
			want, err := filepath.EvalSymlinks(root)
			if err != nil {
				t.Fatal(err)
			}
			// Git writes a Windows root with forward slashes.
			if filepath.Clean(a.path) != want {
				t.Fatalf("opened root = %q, want %q", a.path, want)
			}
		})
	}
}

func TestHeadlessAgentCommandDispatch(t *testing.T) {
	for _, test := range []struct {
		name     string
		args     []string
		handled  bool
		code     int
		contains string
	}{
		{name: "desktop", args: []string{"/work/repository"}, handled: false},
		{name: "agent help", args: []string{"agent", "help"}, handled: true, code: 0, contains: "lazygitGo agent"},
		{name: "usage error", args: []string{"agent"}, handled: true, code: 2, contains: "lazygitGo agent"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code, handled := runAgentCommand(context.Background(), test.args, strings.NewReader(""), &stdout, &stderr)
			if handled != test.handled || code != test.code {
				t.Fatalf("runAgentCommand() = (%d, %v), want (%d, %v)", code, handled, test.code, test.handled)
			}
			if test.contains != "" && !strings.Contains(stdout.String()+stderr.String(), test.contains) {
				t.Fatalf("output %q does not contain %q", stdout.String()+stderr.String(), test.contains)
			}
		})
	}
}

// A launch from the terminal opens the path it names; flags, such as the
// -psn_… a macOS bundle passes, are not paths and are skipped.
func TestLaunchPath(t *testing.T) {
	t.Chdir(t.TempDir())
	cwd, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	absolute := filepath.Join(cwd, "absolute repository")
	cases := []struct {
		args []string
		want string
	}{
		{nil, ""},
		{[]string{absolute}, absolute},
		{[]string{"./"}, cwd},
		{[]string{"./work/repo"}, filepath.Join(cwd, "work", "repo")},
		{[]string{"./repository with spaces"}, filepath.Join(cwd, "repository with spaces")},
		{[]string{"-psn_0_12345"}, ""},
		{[]string{"-psn_0_12345", absolute}, absolute},
		{[]string{"", absolute}, absolute},
	}
	for _, tt := range cases {
		if got := launchPath(tt.args); got != tt.want {
			t.Errorf("launchPath(%q) = %q, want %q", tt.args, got, tt.want)
		}
	}
}
