package app

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/transfer"
)

// fakeSystem is the Dock icon and the power management of a test.
type fakeSystem struct {
	bars []mygo.ProgressBar
	// held is how many requests to stay awake stand, taken how many were made.
	held, taken int
}

func (f *fakeSystem) SetProgressBar(bar mygo.ProgressBar) { f.bars = append(f.bars, bar) }

func (f *fakeSystem) KeepAwake(string) func() {
	f.held++
	f.taken++
	return func() { f.held-- }
}

func (f *fakeSystem) bar() mygo.ProgressBar {
	if len(f.bars) == 0 {
		return mygo.ProgressBar{}
	}
	return f.bars[len(f.bars)-1]
}

// workClock is a tracker whose time the test sets.
type workClock struct {
	*workTracker
	system *fakeSystem
	at     time.Time
	timers []workTimer
}

type workTimer struct {
	at  time.Time
	run func()
}

func newWorkClock() *workClock {
	c := &workClock{workTracker: newWorkTracker(), system: &fakeSystem{}, at: time.Unix(1000, 0)}
	c.workTracker.bar, c.workTracker.awake, c.colorsFailure = c.system, c.system, false
	c.now = func() time.Time { return c.at }
	c.after = func(delay time.Duration, run func()) { c.timers = append(c.timers, workTimer{c.at.Add(delay), run}) }
	return c
}

func (c *workClock) pass(wait time.Duration) {
	c.at = c.at.Add(wait)
	due := c.timers
	c.timers = nil
	for _, timer := range due {
		if timer.at.After(c.at) {
			c.timers = append(c.timers, timer)
		} else {
			timer.run()
		}
	}
}

func (c *workClock) wantBar(t *testing.T, state mygo.ProgressState, value float64) {
	t.Helper()
	if got := c.system.bar(); got.State != state || got.Value < value-0.001 || got.Value > value+0.001 {
		t.Errorf("the bar is %+v, want %q %v", got, state, value)
	}
}

func TestProgressBarCombinesWork(t *testing.T) {
	c := newWorkClock()
	first, second := &app{work: c.workTracker}, &app{work: c.workTracker}
	quick := first.beginWork(workPush, finishedOperation{})
	c.pass(time.Second)
	quick.finish(nil)
	c.pass(time.Minute)
	if len(c.system.bars) != 0 {
		t.Fatalf("a quick push showed %+v", c.system.bars)
	}
	fetch := first.beginWork(workFetch, finishedOperation{})
	c.pass(workBarDelay)
	c.wantBar(t, mygo.ProgressIndeterminate, 0)
	fetch.progress(0.4, true)
	c.wantBar(t, mygo.ProgressNormal, 0.4)
	// Neither a small change nor one at once goes to the system.
	count := len(c.system.bars)
	fetch.progress(0.9, true)
	c.pass(time.Second)
	fetch.progress(0.405, true)
	if len(c.system.bars) != count {
		t.Errorf("not held back: %+v", c.system.bars[count:])
	}
	copying := second.beginWork(workTransfer, finishedOperation{})
	fetch.progress(0.6, true)
	c.wantBar(t, mygo.ProgressNormal, 0.6) // the copy has only begun
	c.pass(workBarDelay)
	c.wantBar(t, mygo.ProgressIndeterminate, 0)
	copying.progress(0.2, true)
	c.wantBar(t, mygo.ProgressNormal, 0.4)
	// What is not known to be long, and a bisect, have no bar.
	bisect := second.beginWork(workBisect, finishedOperation{})
	other := second.beginWork(workOther, finishedOperation{})
	c.pass(time.Minute)
	c.wantBar(t, mygo.ProgressNormal, 0.4)
	fetch.finish(errors.New("refused"))
	c.wantBar(t, mygo.ProgressNormal, 0.2)
	copying.cancel()
	c.wantBar(t, mygo.ProgressNone, 0)
	bisect.finish(nil)
	other.finish(nil)
	if len(c.works) != 0 || c.system.held != 0 {
		t.Errorf("%d works and %d requests are left", len(c.works), c.system.held)
	}
}

func TestProgressBarShowsAFailureWhereItHasAColour(t *testing.T) {
	c := newWorkClock()
	c.colorsFailure = true
	a := &app{work: c.workTracker}
	a.beginWork(workPush, finishedOperation{}).finish(errors.New("refused"))
	c.pass(time.Second)
	if len(c.system.bars) != 0 {
		t.Fatal("a failure at once showed a bar")
	}
	push := a.beginWork(workPush, finishedOperation{})
	c.pass(workBarDelay)
	push.finish(errors.New("refused"))
	c.wantBar(t, mygo.ProgressError, 1)
	c.pass(workBarFailure)
	c.wantBar(t, mygo.ProgressNone, 0)
	// Stopped by the user is no failure, and closing leaves nothing.
	for _, err := range []error{context.Canceled, errFetchCancelled} {
		fetch := a.beginWork(workFetch, finishedOperation{})
		c.pass(workBarDelay)
		fetch.finish(err)
		c.wantBar(t, mygo.ProgressNone, 0)
	}
	push = a.beginWork(workPush, finishedOperation{})
	c.pass(workBarDelay)
	push.finish(errors.New("refused"))
	c.close()
	c.wantBar(t, mygo.ProgressNone, 0)
}

func TestComputerStaysAwakeWhileAnyWorkGoesOn(t *testing.T) {
	c := newWorkClock()
	off := false
	c.awakeOff = func() bool { return off }
	first, second := &app{work: c.workTracker}, &app{work: c.workTracker}
	want := func(held, taken int) {
		t.Helper()
		if c.system.held != held || c.system.taken != taken {
			t.Errorf("%d held of %d, want %d of %d", c.system.held, c.system.taken, held, taken)
		}
	}
	first.beginWork(workOther, finishedOperation{})
	want(0, 0)
	push, bisect := first.beginWork(workPush, finishedOperation{}), second.beginWork(workBisect, finishedOperation{})
	want(1, 1)
	push.finish(nil)
	push.finish(errors.New("again"))
	push.cancel()
	want(1, 1)
	bisect.cancel()
	want(0, 1)
	first.beginWork(workClone, finishedOperation{})
	second.beginWork(workFetch, finishedOperation{})
	c.drop(first)
	want(1, 2)
	off = true
	c.sync()
	want(0, 2)
	off = false
	c.sync()
	want(1, 3)
	c.close()
	want(0, 3)
	if second.beginWork(workPush, finishedOperation{}) != nil {
		t.Error("work began after the window closed")
	}
	want(0, 3)
	// An app without a window follows nothing.
	none := (&app{}).beginWork(workPush, finishedOperation{})
	none.progress(1, true)
	none.land()
	none.finish(nil)
}

// Every way an action ends lets the computer sleep again, once.
func TestActionsReleaseTheComputer(t *testing.T) {
	for _, test := range []struct {
		name   string
		result error
		panics bool
		end    func(s *shell, a *app)
		told   int
	}{
		{name: "success", told: 1},
		{name: "failure", result: errors.New("refused"), told: 1},
		{name: "cancelled", result: context.Canceled},
		{name: "panic", panics: true},
		{name: "tab closed", end: func(s *shell, a *app) { s.closeTabConfirmed(s.tabOf(a)) }},
		{name: "another repository", end: func(_ *shell, a *app) { a.generation++ }},
		{name: "window closed", end: func(s *shell, _ *app) { s.shutdown() }},
	} {
		t.Run(test.name, func(t *testing.T) {
			s, _, updated, _ := noticeShell(t)
			system := &fakeSystem{}
			s.work.bar, s.work.awake = system, system
			var told []finishedOperation
			s.work.ended = func(_ *app, op finishedOperation) { told = append(told, op) }
			a, release := s.activeApp(), make(chan struct{})
			a.beginRepositoryActionMessage("Pushed the branch", "", func(context.Context, repository.Session) error {
				<-release
				if test.panics {
					panic("a fault")
				}
				return test.result
			}, nil)
			if system.held != 1 {
				t.Fatalf("%d held during a push", system.held)
			}
			if test.end != nil {
				test.end(s, a)
			}
			close(release)
			settle(t, updated, "the work to end", func() bool { return len(s.work.works) == 0 && system.held == 0 })
			settle(t, updated, "the action", func() bool { return test.end != nil || !a.actionBusy })
			if system.held != 0 || system.taken != 1 || len(told) != test.told {
				t.Errorf("%d held of %d, told %+v", system.held, system.taken, told)
			}
			if test.told == 1 && (told[0].message != "Pushed the branch" || !errors.Is(told[0].err, test.result)) {
				t.Errorf("told %+v", told[0])
			}
		})
	}
}

func TestOnlyAFetchByHandIsFollowed(t *testing.T) {
	s, _, updated, _ := noticeShell(t)
	system := &fakeSystem{}
	s.work.awake = system
	a := s.activeApp()
	a.snapshot.Remotes = []repository.Remote{{Name: "origin"}}
	a.fetchRemotes()
	if len(s.work.works) != 0 {
		t.Error("a fetch in the background is followed")
	}
	settle(t, updated, "the fetch", func() bool { return a.fetching == nil })
	a.beginFetch()
	if len(s.work.works) != 1 || s.work.works[0].kind != workFetch || system.held != 1 {
		t.Errorf("a fetch by hand is %+v", s.work.works)
	}
	settle(t, updated, "the fetch", func() bool { return !a.actionBusy })
	if system.held != 0 || system.taken != 1 {
		t.Errorf("%d held of %d", system.held, system.taken)
	}
}

func TestCloneIsFollowed(t *testing.T) {
	for _, test := range []struct {
		name string
		end  func(h *harness, opener *cloneTestOpener)
		told string
	}{
		{"finished", func(_ *harness, opener *cloneTestOpener) { opener.release <- nil }, "Clone finished"},
		{"failed", func(_ *harness, opener *cloneTestOpener) { opener.release <- errors.New("refused") }, "Clone failed"},
		{"cancelled", func(h *harness, _ *cloneTestOpener) { h.app.cancelCloneOperation() }, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			options, _ := cloneOptionsFixture()
			opener := &cloneTestOpener{started: make(chan cloneAttempt, 1), release: make(chan error, 1),
				fakeOpener: fakeOpener{result: openResult{snapshot: repository.Snapshot{Root: options.Destination}}}}
			h := cloneTestApp(t, opener)
			c := newWorkClock()
			told := ""
			c.ended = func(_ *app, op finishedOperation) {
				told = op.message
				if op.err != nil {
					told = op.failure
				}
			}
			h.app.work = c.workTracker
			h.app.openCloneForm()
			h.app.cloneURL, h.app.cloneDestination = options.URL, options.Destination
			h.app.beginClone()
			h.waitFor(t, "the clone", func() bool { return h.app.cloneProgress.Known })
			c.pass(workBarDelay)
			c.wantBar(t, mygo.ProgressNormal, 0.2) // a quarter of the download
			if c.system.held != 1 {
				t.Errorf("%d held", c.system.held)
			}
			test.end(h, opener)
			h.waitFor(t, "the end", func() bool { return len(c.works) == 0 })
			c.wantBar(t, mygo.ProgressNone, 0)
			if c.system.held != 0 || told != test.told {
				t.Errorf("%d held, told %q", c.system.held, told)
			}
		})
	}
}

func TestLocalCopyIsFollowed(t *testing.T) {
	original := performLocalTransferDropForUI
	t.Cleanup(func() { performLocalTransferDropForUI = original })
	for _, closing := range []bool{false, true} {
		s, _, updated, _ := noticeShell(t)
		system := &fakeSystem{}
		s.work.awake = system
		a := s.activeApp()
		release := make(chan struct{})
		performLocalTransferDropForUI = func(ctx context.Context, _, _ string, _ []string, report func(localTransferProgress)) ([]string, error) {
			report(localTransferProgress{TotalItems: 1, CompletedBytes: 0, TotalBytes: 4})
			select {
			case <-release:
				return nil, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		a.receiveLocalTransferDrop(localTransferTestData(t, filepath.Join(t.TempDir(), "x")), "")
		settle(t, updated, "the progress", func() bool { return len(s.work.works) == 1 && s.work.works[0].known })
		if system.held != 1 {
			t.Errorf("%d held", system.held)
		}
		if closing {
			s.closeTabConfirmed(s.tabOf(a))
		} else {
			close(release)
		}
		settle(t, updated, "the end", func() bool { return len(s.work.works) == 0 })
		if system.held != 0 || system.taken != 1 {
			t.Errorf("%d held of %d", system.held, system.taken)
		}
	}
}

func TestRemoteTransferIsFollowed(t *testing.T) {
	c := newWorkClock()
	var told []string
	c.ended = func(_ *app, op finishedOperation) {
		if op.err != nil {
			told = append(told, op.failure)
		} else {
			told = append(told, op.message)
		}
	}
	a := newApp(fakeOpener{})
	a.work = c.workTracker
	run := func(status transfer.Status) *remoteTransferJob {
		job := &remoteTransferJob{}
		a.followRemoteTransfer(job, transfer.Result{Status: transfer.StatusQueued}, "Upload")
		if job.work != nil {
			t.Error("a transfer that waits is followed")
		}
		a.followRemoteTransfer(job, transfer.Result{Status: transfer.StatusRunning, CompletedBytes: 1, TotalBytes: 4}, "Upload")
		c.pass(workBarDelay)
		c.wantBar(t, mygo.ProgressNormal, 0.25)
		if status != "" {
			a.followRemoteTransfer(job, transfer.Result{Status: status}, "Upload")
		}
		return job
	}
	run(transfer.StatusSucceeded)
	run(transfer.StatusPartial)
	run(transfer.StatusCancelled)
	if !slices.Equal(told, []string{"Upload complete", "Upload failed"}) || len(c.works) != 0 {
		t.Errorf("told %q, %d left", told, len(c.works))
	}
	a.remoteTransfers.jobs = map[transfer.ID]*remoteTransferJob{1: run("")}
	a.shutdownRemoteTransfers()
	if len(c.works) != 0 || c.system.held != 0 {
		t.Error("a transfer outlives its workspace")
	}
	c.wantBar(t, mygo.ProgressNone, 0)
}

func TestGitProgressCoversTheWhole(t *testing.T) {
	for _, test := range []struct {
		phase   string
		percent int
		known   bool
		want    float64
		ok      bool
	}{
		{"Receiving objects", 50, true, 0.4, true}, {"Resolving deltas", 0, true, 0.8, true}, {"Updating files", 100, true, 1, true},
		{"Receiving objects", 50, false, 0, false}, {"remote: Counting objects", 100, true, 0, false}, {"", 0, true, 0, false},
	} {
		if got, ok := gitProgress(test.phase, test.percent, test.known); ok != test.ok || ok && (got < test.want-0.001 || got > test.want+0.001) {
			t.Errorf("%s %d%%: %v %v", test.phase, test.percent, got, ok)
		}
	}
}

// The kind of an action is told by its message, in any language, so a message
// that names a push, pull or fetch must be known.
func TestRemoteActionsAreKnownByTheirMessages(t *testing.T) {
	language := currentLanguage
	t.Cleanup(func() { currentLanguage = language })
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	set, seen := token.NewFileSet(), 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(set, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			method, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || method.Sel.Name != "beginRepositoryActionMessage" {
				return true
			}
			inner, ok := call.Args[0].(*ast.CallExpr)
			if !ok || len(inner.Args) == 0 {
				return true
			}
			literal, ok := inner.Args[0].(*ast.BasicLit)
			if !ok {
				return true
			}
			format, _ := strconv.Unquote(literal.Value)
			first, _, _ := strings.Cut(format, " ")
			if !slices.Contains([]string{"Pushed", "Pulled", "Fetched", "Force-pushed"}, first) {
				return true
			}
			seen++
			for _, currentLanguage = range []string{"en", "zh-Hans", "zh-Hant", "ja", "ko", "es", "fr"} {
				message := strings.NewReplacer("%s", "x", "%d", "3").Replace(tr(format))
				if workKindOf(message) == workOther {
					t.Errorf("%s: %q is not known in %s", set.Position(call.Pos()), message, currentLanguage)
				}
			}
			return true
		})
	}
	if seen < 8 {
		t.Errorf("only %d messages were found", seen)
	}
}
