package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// failingSession is the fixture's session with one action failing, so a test
// can see what a failed Git command reports.
type failingSession struct{ fakeSession }

func (s failingSession) Push(context.Context) error {
	return errors.New("! [rejected] main -> main (non-fast-forward)")
}

func TestNotificationDescriptionTranslationIsExplicit(t *testing.T) {
	const staticDescription = "A static app-authored description"
	const serverDescription = "server payload that resembles a catalog key"
	stubScopedTranslationCatalog(t, map[string]string{
		staticDescription: "translated static description",
		serverDescription: "must not be used",
	})
	a := &app{}
	a.notifyTranslated("info", "Notice", staticDescription)
	a.notify("error", "Notice", serverDescription)
	if got := a.pendingToasts[0].description; got != "translated static description" {
		t.Fatalf("static description = %q", got)
	}
	if got := a.pendingToasts[1].description; got != serverDescription {
		t.Fatalf("dynamic description passed through translation: %q", got)
	}
}

func TestPendingProgressToastsCoalesceWithoutAFrame(t *testing.T) {
	a := &app{}
	a.notifyToast(appToast{id: "transfer-1", title: "Upload", description: "1%", timeout: -1})
	a.notifyToast(appToast{id: "transfer-2", title: "Download", description: "1%", timeout: -1})
	for percent := 2; percent <= 100; percent++ {
		a.notifyToast(appToast{id: "transfer-1", title: "Upload", description: fmt.Sprint(percent, "%"), timeout: -1})
	}
	if len(a.pendingToasts) != 2 {
		t.Fatalf("pending progress toasts = %d, want 2", len(a.pendingToasts))
	}
	if got := a.pendingToasts[0].description; got != "100%" {
		t.Fatalf("coalesced progress = %q, want latest 100%%", got)
	}
	if got := a.pendingToasts[1].id; got != "transfer-2" {
		t.Fatalf("unrelated toast was reordered or replaced: %q", got)
	}
	a.notifyToast(appToast{id: "transfer-1", kind: "success", title: "Upload complete", timeout: time.Second})
	if len(a.pendingToasts) != 3 || a.pendingToasts[0].description != "100%" || a.pendingToasts[2].title != "Upload complete" {
		t.Fatalf("terminal toast replaced or discarded progress: %+v", a.pendingToasts)
	}
}

func TestErrorsAndToastsRedactCredentials(t *testing.T) {
	a := &app{}
	err := errors.New("fetch https://alice:super-secret@example.com/private.git failed: Authorization: Bearer toast-secret")
	a.actionError = safeError(err)
	a.notifyError(err)

	if len(a.pendingToasts) != 1 {
		t.Fatalf("%d error toasts, want 1", len(a.pendingToasts))
	}
	presented := a.actionError + "\n" + a.pendingToasts[0].description
	for _, secret := range []string{"alice", "super-secret", "toast-secret"} {
		if strings.Contains(presented, secret) {
			t.Fatalf("presented error contains %q: %q", secret, presented)
		}
	}
	if !strings.Contains(presented, "[redacted]") || !strings.Contains(presented, "example.com/private.git") {
		t.Fatalf("redaction removed the useful failure context: %q", presented)
	}
}

func TestFailedActionOffersTheCommandLog(t *testing.T) {
	session := failingSession{fakeSession{
		snapshot: repository.Snapshot{
			Root:    "/work/project",
			Branch:  "main",
			Remotes: []repository.Remote{{Name: "origin"}},
			Branches: []repository.Branch{
				{Name: "main", Head: true},
			},
		},
		commandLog: repository.NewCommandLog(),
	}}
	a := newApp(fixedSessionOpener{session: session})
	a.workspaceTab = sectionChanges
	h := &harness{app: a, updates: newUpdates()}
	h.tester = ui.NewTester(a.view, 1280, 800)
	t.Cleanup(h.tester.Close)
	a.update = h.updates.update
	a.path = "/work/project"
	h.open(t)

	if err := h.tester.Click("Push"); err != nil {
		t.Fatal(err)
	}
	h.confirmAttentionForTest(t)
	h.waitFor(t, "the push to fail", func() bool {
		return slices.Contains(h.texts(), "Git action failed")
	})
	if !slices.Contains(h.texts(), "View log") {
		t.Fatalf("the error notification offers no way to the log: %q", h.texts())
	}

	// The command log holds the failure, which is what the notification
	// promises.
	entries := a.commandLogEntries()
	if len(entries) == 0 || !entries[len(entries)-1].Failed {
		t.Fatalf("the command log records no failure: %+v", entries)
	}
	if got := formatCommandLog(entries); !strings.Contains(got, "non-fast-forward") {
		t.Fatalf("the command log does not hold Git's message: %q", got)
	}
}

type rejectedPushSession struct{ fakeSession }

func (s rejectedPushSession) Push(context.Context) error {
	return fmt.Errorf("push: %w: ! [rejected] main -> main (non-fast-forward)", repository.ErrPushRejected)
}

func (s rejectedPushSession) Pull(context.Context) error {
	s.calls.record("pull")
	return nil
}

// A pull does not cure what a rule of the server forbids, nor does force.
func TestRefusedPushDoesNotOfferAPull(t *testing.T) {
	h := menuTestApp(t)
	h.app.notifyError(fmt.Errorf("push: %w: ! [remote rejected] main -> main (protected branch hook declined)", repository.ErrPushRefused))
	h.refresh()
	texts := h.texts()
	if !slices.Contains(texts, "The server refused the push") || slices.Contains(texts, "Pull now") || slices.Contains(texts, "Force push with lease") {
		t.Errorf("the page says %q", texts)
	}
}

func TestRejectedPushOffersPullBeforeRetry(t *testing.T) {
	calls := &callRecorder{}
	session := rejectedPushSession{fakeSession{
		snapshot: repository.Snapshot{
			Root:    "/work/project",
			Branch:  "main",
			Remotes: []repository.Remote{{Name: "origin"}},
			Branches: []repository.Branch{
				{Name: "main", Head: true, UpstreamRemote: "origin", UpstreamBranch: "main"},
			},
		},
		calls:      calls,
		commandLog: repository.NewCommandLog(),
	}}
	a := newApp(fixedSessionOpener{session: session})
	a.workspaceTab = sectionChanges
	h := &harness{app: a, updates: newUpdates()}
	h.tester = ui.NewTester(a.view, 1280, 800)
	t.Cleanup(h.tester.Close)
	a.update = h.updates.update
	a.path = "/work/project"
	h.open(t)

	if err := h.tester.Click("Push"); err != nil {
		t.Fatal(err)
	}
	h.confirmAttentionForTest(t)
	h.waitFor(t, "the pull-first notification", func() bool {
		return slices.Contains(h.texts(), "Pull first, then push")
	})
	for _, want := range []string{
		"The remote branch has changes you do not have locally. Pull and resolve any conflicts, then push again.",
		"Pull now",
		"View log",
	} {
		if !slices.Contains(h.texts(), want) {
			t.Errorf("rejected-push notification is missing %q: %q", want, h.texts())
		}
	}
	if calls.has("pull") {
		t.Fatal("the rejected push pulled without the user's approval")
	}
	entries := a.commandLogEntries()
	if got := formatCommandLog(entries); !strings.Contains(got, "non-fast-forward") {
		t.Fatalf("the command log lost Git's rejection details: %q", got)
	}

	a.settings.PullWithoutAsking = false
	if err := h.tester.Click("Pull now"); err != nil {
		t.Fatal(err)
	}
	h.tester.Frame()
	if a.confirm == nil || a.confirm.title != "Pull" {
		t.Fatalf("Pull now did not open the normal Pull confirmation: %+v", a.confirm)
	}
	h.confirmAttentionForTest(t)
	h.waitFor(t, "the pull", func() bool { return calls.has("pull") })
}

type divergedPullSession struct{ fakeSession }

func (s divergedPullSession) Pull(context.Context) error {
	return fmt.Errorf("pull: %w: fatal: Need to specify how to reconcile divergent branches", repository.ErrPullDiverged)
}

func (s divergedPullSession) PullWithStrategy(_ context.Context, strategy repository.PullStrategy) error {
	s.calls.record(fmt.Sprintf("pull-strategy:%d", strategy))
	return nil
}

func TestDivergedPullOffersMergeAndRebaseRecovery(t *testing.T) {
	for _, test := range []struct {
		name     string
		action   string
		title    string
		strategy repository.PullStrategy
	}{
		{name: "merge", action: "Merge", title: "Pull with merge", strategy: repository.PullMerge},
		{name: "rebase", action: "Rebase", title: "Pull with rebase", strategy: repository.PullRebase},
	} {
		t.Run(test.name, func(t *testing.T) {
			calls := &callRecorder{}
			session := divergedPullSession{fakeSession{
				snapshot: repository.Snapshot{
					Root:    "/work/project",
					Branch:  "main",
					Remotes: []repository.Remote{{Name: "origin"}},
					Branches: []repository.Branch{
						{Name: "main", Head: true, UpstreamRemote: "origin", UpstreamBranch: "main"},
					},
				},
				calls:      calls,
				commandLog: repository.NewCommandLog(),
			}}
			a := newApp(fixedSessionOpener{session: session})
			a.workspaceTab = sectionChanges
			h := &harness{app: a, updates: newUpdates()}
			h.tester = ui.NewTester(a.view, 1280, 800)
			t.Cleanup(h.tester.Close)
			a.update = h.updates.update
			a.path = "/work/project"
			// Opening would fetch, and the test counts the calls.
			a.settings.AutoFetchInterval = 0
			h.open(t)

			if err := h.tester.Click("Pull"); err != nil {
				t.Fatal(err)
			}
			h.waitFor(t, "the divergence recovery notification", func() bool {
				return slices.Contains(h.texts(), "Choose how to pull")
			})
			for _, want := range []string{
				"Your local and remote branches have diverged. Merge preserves both histories; rebase replays your local commits on top of the remote tip.",
				"Merge",
				"Rebase",
				"View log",
			} {
				if !slices.Contains(h.texts(), want) {
					t.Errorf("divergence notification is missing %q: %q", want, h.texts())
				}
			}
			if len(calls.all()) != 0 {
				t.Fatalf("divergence recovery ran before a strategy was chosen: %v", calls.all())
			}

			if err := h.tester.Click(test.action); err != nil {
				t.Fatal(err)
			}
			h.tester.Frame()
			if a.confirm == nil || a.confirm.title != test.title {
				t.Fatalf("%s did not open its confirmation: %+v", test.action, a.confirm)
			}
			h.confirmAttentionForTest(t)
			wantCall := fmt.Sprintf("pull-strategy:%d", test.strategy)
			h.waitFor(t, "the strategy-specific pull", func() bool { return calls.has(wantCall) })
		})
	}
}

// A notification shows at the window's top right, under the tab bar and its
// divider, where a new one is noticed: not at the bottom over the work, and
// never over the window's own controls. The newest sits highest, so it
// always appears in the same place.
func TestNotificationsShowAtTheTopRight(t *testing.T) {
	s, tt, _ := newShellTester(t, repository.Snapshot{})
	s.activeApp().notify("success", "Copied commit hash", "9f2c1ab4e7d8c3f0")
	s.activeApp().notify("error", "Git action failed", "fatal: could not read")
	redraw()
	tt.Frame()
	width, height := tt.Image().Bounds().Dx(), tt.Image().Bounds().Dy()
	newest, ok := tt.Find("Git action failed")
	if !ok {
		t.Fatalf("the notification did not show: %v", tt.Texts())
	}
	if newest.Y < titleBarHeight+1 {
		t.Fatalf("the notification covers the window's chrome at y=%v", newest.Y)
	}
	if newest.Y > float32(height)/2 {
		t.Fatalf("the notification sits low, at y=%v", newest.Y)
	}
	if newest.X < float32(width)/2 {
		t.Fatalf("the notification is not at the right edge: x=%v", newest.X)
	}
	older, ok := tt.Find("Copied commit hash")
	if !ok {
		t.Fatalf("the second notification did not show: %v", tt.Texts())
	}
	if newest.Y > older.Y {
		t.Fatalf("the newest notification is below the older one: %v then %v", newest.Y, older.Y)
	}
}

func TestRichNotificationReplacesProgressAndRunsSecondaryAction(t *testing.T) {
	s, tt, _ := newShellTester(t, repository.Snapshot{})
	a := s.activeApp()
	a.notifyToast(appToast{
		id: "workspace-transfer:test", title: "Uploading", description: "1 of 3 files", timeout: -1,
	})
	redraw()
	tt.Frame()
	revealed := false
	a.notifyToast(appToast{
		id: "workspace-transfer:test", kind: "success", title: "Upload complete", description: "3 files",
		timeout: 4 * time.Second, moreActions: []appToastAction{{label: "Reveal", onAction: func() { revealed = true }}},
	})
	redraw()
	tt.Frame()
	if slices.Contains(tt.Texts(), "Uploading") || !slices.Contains(tt.Texts(), "Upload complete") {
		t.Fatalf("progress notification was not replaced: %q", tt.Texts())
	}
	if records := a.notificationRecords(); len(records) != 1 || records[0].title != "Upload complete" {
		t.Fatalf("notification history did not replace the progress entry: %+v", records)
	}
	if count := strings.Count(strings.Join(tt.Texts(), "\n"), "3 files"); count != 1 {
		t.Fatalf("updated notification appears %d times, want once", count)
	}
	if err := tt.Click("Reveal"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if !revealed {
		t.Fatal("secondary notification action did not run")
	}
}

// verboseFailingSession fails a push the way a fetch can: with pages of
// output and Git's fatal line buried at the end.
type verboseFailingSession struct{ fakeSession }

func (s verboseFailingSession) Push(context.Context) error {
	return errors.New("fetch: +--------------------------------------------------+\n" +
		"       | REMOTE REPOSITORY ACCESS NOTICE                 |\n" +
		"       +--------------------------------------------------+\n" +
		"       | Source code stored on this server is private.     |\n" +
		"       | Access is limited to authorized contributors.     |\n" +
		"       +--------------------------------------------------+\n" +
		"remote: ==========================================\n" +
		"remote: OTP verification is required to access the repository.\n" +
		"remote: Use: ssh git@git.example.com verify_device\n" +
		"remote: ==========================================\n" +
		"fatal: Could not read from remote repository.\n" +
		"\n" +
		"Please make sure you have the correct access rights\n" +
		"and the repository exists.")
}

// The window's chrome shows no usage hints: the sidebar's sections and the
// rows speak for themselves, and the status bar keeps only what acts, the
// command log button.
func TestChromeShowsNoUsageHints(t *testing.T) {
	h := menuTestApp(t)
	for _, hint := range []string{"1–9 and 0 switch section", "Right-click rows for actions"} {
		if containsText(h.texts(), hint) {
			t.Errorf("the chrome still shows the hint %q", hint)
		}
	}
	if !containsText(h.texts(), "Command log") {
		t.Fatalf("the status bar lost its command log button: %q", h.texts())
	}
}
