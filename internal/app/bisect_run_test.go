package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestBisectRunVerdicts(t *testing.T) {
	for _, tc := range []struct {
		code int
		want string
	}{
		{0, "good"}, {1, "bad"}, {124, "bad"}, {125, "skip"}, {126, ""}, {127, ""}, {128, ""}, {255, ""},
	} {
		got, err := runBisectTest(context.Background(), t.TempDir(), fmt.Sprintf("exit %d", tc.code), "hash", nil)
		if got != tc.want || (err != nil) != (tc.want == "") {
			t.Errorf("exit %d: %q %v", tc.code, got, err)
		}
	}
}

func TestBisectRunFromBanner(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX test commands")
	}
	a, tt, updated := realCommandHarness(t)
	h := &harness{app: a, tester: tt, updates: updated}
	root := a.snapshot.Root
	a.stopRepositoryWatch()
	git := func(args ...string) string {
		t.Helper()
		out, err := gitRun(t, root, "", args...)
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(out)
	}
	for i := 1; i <= 8; i++ {
		if err := os.WriteFile(filepath.Join(root, "file.txt"), []byte(fmt.Sprint(i)), 0600); err != nil {
			t.Fatal(err)
		}
		git("commit", "-qm", fmt.Sprint(i), "--", "file.txt")
	}
	want := git("rev-parse", "HEAD~2")
	a.setWorkspaceTab(sectionHistory)
	a.openBisectStartFromHead()
	a.bisectBadRef, a.bisectGoodRef = "main", "HEAD~8"
	a.confirmBisectStart()
	h.waitFor(t, "bisect checkout", func() bool { return !a.actionBusy })
	h.refresh()
	if a.snapshot.Bisect == nil || !a.snapshot.Bisect.Active {
		t.Fatalf("failed start: %s", a.actionError)
	}
	first := a.snapshot.Bisect.Current
	// Eight commits can be the first bad one.
	if a.snapshot.Bisect.StepsLeft != 3 || !tt.HasText("Steps left: 3") {
		t.Fatalf("steps left = %d, %q", a.snapshot.Bisect.StepsLeft, tt.Texts())
	}
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("%s: %v, %q", label, err, tt.Texts())
		}
		h.refresh()
	}
	click("Automate bisect")
	click("Test command")
	tt.Type("sleep 60")
	h.refresh()
	click("Run tests")
	click("Stop tests")
	h.waitFor(t, "stop tests", func() bool { return !a.actionBusy })
	if a.snapshot.Bisect.Current != first || a.snapshot.Bisect.Done != "" {
		t.Fatal("stop marked a commit")
	}
	a.bisectRun.command = ""
	click("Automate bisect")
	click("Test command")
	tt.Type(`test "$(cat file.txt)" -lt 6`)
	h.refresh()
	click("Run tests")
	h.waitFor(t, "automated bisect", func() bool { return !a.actionBusy })
	h.refresh()
	if a.snapshot.Bisect.Done != want || a.bisectRun.step < 2 || a.bisectRun.cancel != nil {
		t.Fatalf("bisect = %+v, state = %+v, %q", a.snapshot.Bisect, a.bisectRun, tt.Texts())
	}
	if git("rev-parse", "HEAD") == "" || !tt.HasText("Show commit") {
		t.Fatal("no result")
	}
	if a.snapshot.Bisect.StepsLeft != 0 || tt.HasText("Steps left") {
		t.Fatalf("a finished bisect still counts steps: %q", tt.Texts())
	}
	click("Copy hash and title")
	if got := tt.Clipboard(); got != want+" 6" {
		t.Fatalf("copied %q", got)
	}
	for _, entry := range a.commandLogEntries() {
		if strings.Contains(entry.Command, "cat file.txt") && strings.HasPrefix(entry.Output, "bad") {
			requireClean(t, tt)
			return
		}
	}
	t.Fatal("missing bisect verdict in command log")
}

// A branch typed into the form stays in its field, is taken for the branch it
// names, and is said to be missing when there is none.
func TestBisectFormKeepsWhatIsTyped(t *testing.T) {
	h := menuTestApp(t)
	h.app.openBisectStartFromHead()
	h.app.bisectGoodKind, h.app.bisectGoodRef = "Branch", ""
	h.refresh()
	branch := h.app.snapshot.Branches[0].Name
	typeOver := func(text string) {
		t.Helper()
		h.app.bisectGoodRef = ""
		h.refresh()
		// The name's field is the one before the optional commit's.
		if err := h.tester.Focus("Known good revision — Commit on it (optional)"); err != nil {
			t.Fatal(err)
		}
		h.tester.Key(ui.Shift, ui.KeyTab)
		h.tester.Type(text)
		h.refresh()
		h.tester.Key(0, ui.KeyTab)
		h.refresh()
	}
	typeOver("no-such-branch")
	if h.app.bisectGoodRef != "no-such-branch" || !h.tester.HasText("No branch named no-such-branch") {
		t.Fatalf("name %q, %q", h.app.bisectGoodRef, h.texts())
	}
	typeOver(strings.ToUpper(branch))
	if h.app.bisectGoodRef != branch || h.tester.HasText("No branch named") {
		t.Fatalf("name %q, want %q, %q", h.app.bisectGoodRef, branch, h.texts())
	}
}
