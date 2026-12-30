package app

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

type fakePower struct {
	suspend, resume func()
	offs            int
}

func (p *fakePower) OnSuspend(fn func()) func() { p.suspend = fn; return func() { p.offs++ } }
func (p *fakePower) OnResume(fn func()) func()  { p.resume = fn; return func() { p.offs++ } }

// fakeLink is a connection that answers, fails or stays silent.
type fakeLink struct {
	err    error
	silent bool
	done   chan struct{}
	mu     sync.Mutex
	pings  int
}

func newFakeLink(err error) *fakeLink { return &fakeLink{err: err, done: make(chan struct{})} }

func (l *fakeLink) Ping(ctx context.Context) error {
	l.mu.Lock()
	l.pings++
	l.mu.Unlock()
	if l.silent {
		<-ctx.Done()
		return ctx.Err()
	}
	return l.err
}
func (l *fakeLink) Done() <-chan struct{} { return l.done }

func (l *fakeLink) asked() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.pings
}

// closingSession tells when it is closed.
type closingSession struct {
	fakeSession
	closed chan struct{}
}

func newClosingSession() *closingSession { return &closingSession{closed: make(chan struct{})} }

func (c *closingSession) Close() error { close(c.closed); return nil }

func (c *closingSession) isClosed() bool {
	select {
	case <-c.closed:
		return true
	default:
		return false
	}
}

type reopenCall struct {
	path string
	ask  bool
}

// sleepFixture is a window whose clock, connections and dials are the test's.
type sleepFixture struct {
	*shell
	power   *fakePower
	updates *updates
	wakes   []func()
	stops   int
	links   map[*app]remoteLink
	mu      sync.Mutex
	dials   []reopenCall
	reopen  func(reopenCall) (remoteReplacement, error)
}

func newSleepFixture(t *testing.T) *sleepFixture {
	t.Helper()
	f := &sleepFixture{shell: newShell(nil), power: &fakePower{}, updates: newUpdates(), links: map[*app]remoteLink{}}
	f.update = f.updates.update
	f.postMain = f.updates.update
	f.invalidate = func() {}
	f.windowActivity = windowBackground
	previousWake, previousLink, previousReopen := scheduleWake, currentRemoteLink, reopenRemoteWorkspace
	t.Cleanup(func() {
		f.stopSleepWatch()
		scheduleWake, currentRemoteLink, reopenRemoteWorkspace = previousWake, previousLink, previousReopen
	})
	scheduleWake = func(delay time.Duration, fn func()) func() bool {
		if delay != wakeSettleDelay {
			t.Errorf("the wake settles after %v", delay)
		}
		f.wakes = append(f.wakes, fn)
		return func() bool { f.stops++; return true }
	}
	currentRemoteLink = func(a *app) remoteLink { return f.links[a] }
	reopenRemoteWorkspace = func(_ context.Context, _ *app, location workspace.Location, _ bool, _ remoteLink, ask bool) (remoteReplacement, error) {
		call := reopenCall{location.Root, ask}
		f.mu.Lock()
		f.dials = append(f.dials, call)
		f.mu.Unlock()
		return f.reopen(call)
	}
	f.watchSleep(f.power)
	return f
}

// remote adds a page over link. A refresh of it is only noted, as busy.
func (f *sleepFixture) remote(path, profile string, link remoteLink) (*app, *closingSession) {
	a := readyShellTab(f.shell, path).app
	a.location = workspace.Location{Kind: workspace.SSH, ProfileID: profile, Root: path}
	session := newClosingSession()
	a.session = session
	f.links[a] = link
	return a, session
}

func (f *sleepFixture) settle() {
	f.updates.flushPending()
	f.wakes[len(f.wakes)-1]()
	f.updates.flushPending()
}

func (f *sleepFixture) dialed() []reopenCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]reopenCall(nil), f.dials...)
}

// finishChecks runs the window until the round over the connections has ended.
func (f *sleepFixture) finishChecks(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for f.updates.flushPending(); f.sleep.checks != nil; f.updates.flushPending() {
		if time.Now().After(deadline) {
			t.Fatal("the connection checks did not end")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestWakeSettlesOnceAfterRepeatedEvents(t *testing.T) {
	f := newSleepFixture(t)
	link := newFakeLink(nil)
	a, _ := f.remote("/srv/one", "one", link)
	// Resume alone, without a suspend before it.
	f.power.resume()
	f.power.resume()
	f.updates.flushPending()
	f.power.resume()
	f.updates.flushPending()
	if !a.automaticWorkHeld() || len(f.wakes) != 3 || f.stops != 2 {
		t.Fatalf("held=%v delays=%d stopped=%d", a.automaticWorkHeld(), len(f.wakes), f.stops)
	}
	// A replaced delay that fired all the same does nothing.
	f.wakes[0]()
	f.updates.flushPending()
	if !f.sleep.held || link.asked() != 0 {
		t.Fatal("a replaced delay ended the hold")
	}
	f.settle()
	f.finishChecks(t)
	if f.sleep.held || link.asked() != 1 || a.connectionHeld() {
		t.Fatalf("held=%v pings=%d", f.sleep.held, link.asked())
	}
}

func TestSuspendHoldsBackAutomaticWorkOnly(t *testing.T) {
	f := newSleepFixture(t)
	a := readyShellTab(f.shell, "/work/one").app
	b := readyShellTab(f.shell, "/work/two").app
	automatic, manual := false, false
	a.fetching = &fetchRun{cancel: func() { automatic = true }}
	b.fetching = &fetchRun{manual: true, cancel: func() { manual = true }}
	f.power.suspend()
	f.updates.flushPending()
	if !automatic || manual {
		t.Fatalf("automatic fetch cancelled=%v, the user's=%v", automatic, manual)
	}
	token := a.refreshToken
	a.requestAmbientRefresh()
	if a.refreshToken != token || a.refreshBusy {
		t.Fatal("a refresh began while the computer slept")
	}
	// A sleep that was called off, without a resume, does not hold for good.
	f.recoverMissedWake()
	if len(f.wakes) != 0 {
		t.Fatal("the hold ended at once")
	}
	f.sleep.since = time.Now().Add(-2 * missedWakeAfter)
	f.recoverMissedWake()
	if len(f.wakes) != 1 {
		t.Fatal("a missed resume held the window for good")
	}
}

func TestShutdownEndsTheSleepWatch(t *testing.T) {
	f := newSleepFixture(t)
	f.power.resume()
	f.updates.flushPending()
	f.stopSleepWatch()
	f.wakes[0]()
	f.power.resume()
	f.power.suspend()
	f.updates.flushPending()
	if f.power.offs != 2 || f.stops != 1 || len(f.wakes) != 1 || f.sleep.checks != nil {
		t.Fatalf("offs=%d stops=%d delays=%d", f.power.offs, f.stops, len(f.wakes))
	}
}

func TestWakeReconnectsPagesOnePerConnection(t *testing.T) {
	f := newSleepFixture(t)
	gone := newFakeLink(errors.New("broken pipe"))
	fine := newFakeLink(nil)
	other, _ := f.remote("/srv/other", "other", fine)
	first, firstOld := f.remote("/srv/first", "host", gone)
	second, _ := f.remote("/srv/second", "host", gone)
	f.active = 1
	replacements := map[string]*closingSession{}
	f.reopen = func(call reopenCall) (remoteReplacement, error) {
		replacement := newClosingSession()
		f.mu.Lock()
		replacements[call.path] = replacement
		f.mu.Unlock()
		return remoteReplacement{session: replacement}, nil
	}
	first.refreshBusy = true // a read that hangs on the old connection
	token := first.refreshToken
	f.power.resume()
	f.settle()
	f.finishChecks(t)
	dials := f.dialed()
	if len(dials) != 2 || dials[0] != (reopenCall{"/srv/first", false}) || dials[1] != (reopenCall{"/srv/second", false}) {
		t.Fatalf("dials: %v", dials)
	}
	if fine.asked() != 1 || other.connectionHeld() {
		t.Fatal("a living connection was not simply asked")
	}
	if first.session != replacements["/srv/first"] || second.session != replacements["/srv/second"] {
		t.Fatal("the pages were not moved to the new connection")
	}
	if first.refreshToken == token {
		t.Fatal("the hanging read may still land")
	}
	if firstOld.isClosed() {
		t.Fatal("the old session was closed while its connection may still be used")
	}
	close(gone.done)
	select {
	case <-firstOld.closed:
	case <-time.After(10 * time.Second):
		t.Fatal("the old session was never closed")
	}
}

func TestWakeLeavesARunningOperationAlone(t *testing.T) {
	f := newSleepFixture(t)
	a, session := f.remote("/srv/one", "one", newFakeLink(errors.New("broken pipe")))
	f.reopen = func(reopenCall) (remoteReplacement, error) {
		return remoteReplacement{session: newClosingSession()}, nil
	}
	a.actionBusy = true
	f.power.resume()
	f.settle()
	f.finishChecks(t)
	if len(f.dialed()) != 0 || a.session != session || !a.actionBusy || len(a.pendingToasts) != 0 {
		t.Fatal("a wake disturbed a running operation")
	}
	// Once it has ended, the next look at the page reconnects.
	a.actionBusy = false
	f.retryConnection(a)
	if f.sleep.checks != nil {
		t.Fatal("tried again without a pause")
	}
	a.connection.retryAt = time.Time{}
	f.retryConnection(a)
	f.finishChecks(t)
	if len(f.dialed()) != 1 || a.session == session {
		t.Fatal("the page did not reconnect after the operation")
	}
}

func TestOperationBegunDuringTheDialKeepsItsSession(t *testing.T) {
	f := newSleepFixture(t)
	a, session := f.remote("/srv/one", "one", newFakeLink(errors.New("broken pipe")))
	replacement := newClosingSession()
	dialing, release := make(chan struct{}), make(chan struct{})
	f.reopen = func(reopenCall) (remoteReplacement, error) {
		close(dialing)
		<-release
		return remoteReplacement{session: replacement}, nil
	}
	f.power.resume()
	f.settle()
	<-dialing
	a.actionBusy = true
	close(release)
	f.finishChecks(t)
	if a.session != session {
		t.Fatal("the session was changed under a running operation")
	}
	select {
	case <-replacement.closed:
	case <-time.After(10 * time.Second):
		t.Fatal("the unused connection was left open")
	}
}

func TestConnectionThatNeedsAPasswordShowsDisconnected(t *testing.T) {
	f := newSleepFixture(t)
	gone := newFakeLink(errors.New("broken pipe"))
	a, session := f.remote("/srv/one", "one", gone)
	b, _ := f.remote("/srv/two", "one", gone)
	f.reopen = func(call reopenCall) (remoteReplacement, error) {
		if !call.ask {
			return remoteReplacement{}, errors.New("ssh: unable to authenticate")
		}
		return remoteReplacement{session: newClosingSession()}, nil
	}
	f.power.resume()
	f.settle()
	f.finishChecks(t)
	if dials := f.dialed(); len(dials) != 1 || dials[0].ask {
		t.Fatalf("one host that refuses was dialled %v", dials)
	}
	if !a.connectionLost() || !b.connectionLost() || a.session != session {
		t.Fatal("the pages do not show that they are disconnected")
	}
	if len(a.pendingToasts) != 1 || a.pendingToasts[0].onAction == nil {
		t.Fatalf("notifications: %+v", a.pendingToasts)
	}
	if badge, _ := a.sshConnectionBadge(); !strings.Contains(badge, tr("Disconnected")) {
		t.Fatalf("badge %q", badge)
	}
	// Nothing is read over the dead connection, nor tried again unasked.
	token := a.refreshToken
	a.requestQuietRefresh()
	a.connection.retryAt = time.Time{}
	f.retryConnection(a)
	if a.refreshToken != token || f.sleep.checks != nil {
		t.Fatal("a refused connection was used or tried again")
	}
	// Refresh is the user's request to connect: now questions may be asked.
	a.beginRefresh()
	f.finishChecks(t)
	if dials := f.dialed(); len(dials) != 2 || !dials[1].ask || a.connectionHeld() || !b.connectionLost() {
		t.Fatalf("reconnecting on request: dials %v", dials)
	}
}

func TestConnectionTroubleEndsWithTheConnection(t *testing.T) {
	f := newSleepFixture(t)
	a, _ := f.remote("/srv/one", "one", newFakeLink(nil))
	a.connection = remoteConnection{state: connectionLost, link: f.links[a]}
	f.links[a] = newFakeLink(nil)
	if a.connectionHeld() {
		t.Fatal("another workspace opened in the page is held for the old connection")
	}
}

func TestReconnectIsBounded(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	late := newClosingSession()
	release := make(chan struct{})
	cancel()
	_, err := reopenBounded(ctx, func(context.Context) (remoteReplacement, error) {
		<-release // a read that ignores its context
		return remoteReplacement{session: late}, nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
	close(release)
	select {
	case <-late.closed:
	case <-time.After(10 * time.Second):
		t.Fatal("a workspace that opened too late was left open")
	}
}

// lateLink answers only once its replacement has been dialled.
type lateLink struct {
	*fakeLink
	dialled chan struct{}
}

func (l lateLink) Ping(ctx context.Context) error {
	select {
	case <-l.dialled:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestReconnectToASilentConnection(t *testing.T) {
	previous := connectionAnswerLimit
	t.Cleanup(func() { connectionAnswerLimit = previous })
	connectionAnswerLimit = 50 * time.Millisecond
	replacement := newClosingSession()
	reopen := func(context.Context) (remoteReplacement, error) {
		return remoteReplacement{session: replacement}, nil
	}
	silent := newFakeLink(nil)
	silent.silent = true
	if got := (connectionJob{link: silent, reopen: reopen}).run(t.Context()); got.alive || got.replacement == nil {
		t.Fatalf("a silent connection was not replaced: %+v", got)
	}
	if got := (connectionJob{link: silent, reopen: reopen, running: true}).run(t.Context()); !got.busy || got.replacement != nil {
		t.Fatalf("a silent connection in use: %+v", got)
	}
	// It answers after all: what runs on it goes on, and the new one is closed.
	connectionAnswerLimit = time.Second
	late := lateLink{newFakeLink(nil), make(chan struct{})}
	got := (connectionJob{link: late, reopen: func(ctx context.Context) (remoteReplacement, error) {
		close(late.dialled)
		return reopen(ctx)
	}}).run(t.Context())
	if !got.alive || got.replacement != nil {
		t.Fatalf("a connection that came back was replaced: %+v", got)
	}
	select {
	case <-replacement.closed:
	case <-time.After(10 * time.Second):
		t.Fatal("the unneeded connection was left open")
	}
}

func TestRetryableConnectionErrors(t *testing.T) {
	if !retryableConnectionError(context.DeadlineExceeded) || retryableConnectionError(errors.New("ssh: unable to authenticate")) {
		t.Fatal("a refusal must not be repeated, a timeout may be")
	}
}

func TestUnaskedReconnectNeverPromptsForAHostKey(t *testing.T) {
	a := newApp(nil)
	a.pathUserData = t.TempDir()
	a.update = func(fn func()) { fn() }
	opener := appSSHRepositoryOpener{app: a}
	for _, ask := range []bool{false, true} {
		ctx, err := opener.interactionContext(t.Context(), ask)
		if err != nil {
			t.Fatal(err)
		}
		interaction := ctx.Value(sshInteractionKey{}).(sshInteraction)
		if (interaction.confirm != nil) != ask {
			t.Fatalf("ask=%v: confirm set=%v", ask, interaction.confirm != nil)
		}
	}
	var _ remoteLink = (*sshworkspace.Client)(nil)
}
