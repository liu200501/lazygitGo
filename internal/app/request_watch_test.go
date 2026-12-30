package app

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// watchedHost answers for the only account that is signed in to.
type watchedHost struct {
	fakeHost
	lock    sync.Mutex
	reviews []forge.InboxItem
	checks  []forge.InboxChecks
	err     error
	calls   int
	// away says that the tool has no sign-in.
	away    bool
	hold    chan struct{}
	entered chan struct{}
	gone    chan struct{}
}

func (h *watchedHost) Inbox(ctx context.Context, kind forge.InboxKind) ([]forge.InboxItem, error) {
	if h.hold != nil {
		h.entered <- struct{}{}
		select {
		case <-h.hold:
		case <-ctx.Done():
			h.gone <- struct{}{}
			return nil, ctx.Err()
		}
	}
	h.lock.Lock()
	defer h.lock.Unlock()
	h.calls++
	if kind != forge.InboxReview {
		return nil, fmt.Errorf("asked for %s", kind)
	}
	return h.reviews, h.err
}

func (h *watchedHost) InboxChecks(context.Context) ([]forge.InboxChecks, error) {
	h.lock.Lock()
	defer h.lock.Unlock()
	h.calls++
	return h.checks, h.err
}

func (h *watchedHost) SignedIn(context.Context, string) bool { return !h.away }

func (h *watchedHost) set(change func()) {
	h.lock.Lock()
	defer h.lock.Unlock()
	change()
}

type watchTest struct {
	*testing.T
	s        *shell
	host     *watchedHost
	notifier *fakeNotifier
	updated  *updates
	now      time.Time
}

func newWatchTest(t *testing.T) *watchTest {
	t.Helper()
	s, _, updated, notifier := noticeShell(t)
	host := &watchedHost{}
	before := newHostingRepositories
	newHostingRepositories = func(provider string, _ []string) hostingRepositories {
		if provider == hostingProviderGitHub {
			return host
		}
		return &fakeHost{err: repository.ErrPullRequestSetup}
	}
	t.Cleanup(func() { newHostingRepositories = before })
	a := s.activeApp()
	a.sshSecretBackend = &fakeSSHKeychain{}
	return &watchTest{t, s, host, notifier, updated, time.Now()}
}

// read lets wait pass and returns what a reading then tells.
func (w *watchTest) read(wait time.Duration) []string {
	w.Helper()
	w.now = w.now.Add(wait)
	w.s.watchRequests(w.now)
	settle(w.T, w.updated, "the reading", func() bool { return !w.s.notices.watch.running && w.s.notices.waiting == 0 })
	return w.notifier.take()
}

func (w *watchTest) want(got []string, want ...string) {
	w.Helper()
	if !slices.Equal(got, want) {
		w.Errorf("told %q, want %q", got, want)
	}
}

func watchedItem(number int, updated time.Time) forge.InboxItem {
	return forge.InboxItem{Repository: "octo/app", ChangeRequest: forge.ChangeRequest{Provider: forge.GitHub, Number: number, Title: "Fix it",
		URL: "https://github.com/octo/app/pull/" + strconv.Itoa(number), UpdatedAt: updated}}
}

func checksOf(number int, commit string, result forge.CheckResult) forge.InboxChecks {
	return forge.InboxChecks{InboxItem: watchedItem(number, time.Unix(1000, 0)), Commit: commit, Result: result}
}

func TestReviewRequestsAreToldOnce(t *testing.T) {
	w := newWatchTest(t)
	old, asked := watchedItem(1, time.Unix(100, 0)), watchedItem(2, time.Unix(200, 0))
	w.host.reviews = []forge.InboxItem{old}
	w.want(w.read(0))
	w.host.set(func() { w.host.reviews = []forge.InboxItem{asked, old} })
	w.want(w.read(requestWatchInterval - time.Second)) // too early
	w.want(w.read(time.Second), "Review requested | octo/app #2 · Fix it")
	w.want(w.read(requestWatchInterval))
	// A search that misses it once does not make it new.
	w.host.set(func() { w.host.reviews = []forge.InboxItem{old} })
	w.want(w.read(requestWatchInterval))
	w.host.set(func() { w.host.reviews = []forge.InboxItem{asked, old} })
	w.want(w.read(requestWatchInterval))
	// Reviewed, and asked for again after a change.
	w.host.set(func() { w.host.reviews = nil })
	w.want(w.read(requestWatchInterval))
	w.host.set(func() { w.host.reviews = []forge.InboxItem{watchedItem(2, time.Unix(300, 0))} })
	w.want(w.read(requestWatchInterval), "Review requested | octo/app #2 · Fix it")
}

func TestCheckTransitionsAreTold(t *testing.T) {
	w := newWatchTest(t)
	w.s.activeApp().settings.NotifyReviewsOff = true
	const passed, failed = "Checks passed | octo/app #1 · Fix it", "Checks failed | octo/app #1 · Fix it"
	for at, step := range []struct {
		checks []forge.InboxChecks
		want   []string
	}{
		{[]forge.InboxChecks{checksOf(1, "a", forge.ChecksFailed)}, nil}, // the first reading
		{[]forge.InboxChecks{checksOf(1, "a", forge.ChecksFailed)}, nil},
		{[]forge.InboxChecks{checksOf(1, "a", forge.ChecksRunning)}, nil},
		{[]forge.InboxChecks{checksOf(1, "a", forge.ChecksFailed)}, []string{failed}},
		{[]forge.InboxChecks{checksOf(1, "a", forge.ChecksRunning)}, nil},
		{[]forge.InboxChecks{checksOf(1, "a", forge.ChecksFailed)}, []string{failed}}, // run again
		{[]forge.InboxChecks{checksOf(1, "b", forge.ChecksPassed)}, []string{passed}},
		{[]forge.InboxChecks{checksOf(1, "b", forge.ChecksNone)}, nil},
		{[]forge.InboxChecks{checksOf(1, "b", forge.ChecksPassed)}, nil}, // told already
		{[]forge.InboxChecks{checksOf(1, "b", forge.ChecksPassed), checksOf(2, "c", forge.ChecksPassed)}, []string{"Checks passed | octo/app #2 · Fix it"}},
	} {
		w.host.set(func() { w.host.checks = step.checks })
		if got := w.read(requestWatchInterval); !slices.Equal(got, step.want) {
			t.Errorf("step %d told %q, want %q", at, got, step.want)
		}
	}
	if w.host.calls != 10 {
		t.Errorf("%d calls for 10 readings", w.host.calls)
	}
}

func TestManyRequestsAreSummedUp(t *testing.T) {
	w := newWatchTest(t)
	w.want(w.read(0))
	for number := range 9 {
		w.host.reviews = append(w.host.reviews, watchedItem(number+1, time.Unix(100, 0)))
	}
	if got := w.read(requestWatchInterval); len(got) != requestNoticesAtOnce+1 || !slices.Contains(got, "Pull request inbox | 4 more requests have news") {
		t.Errorf("told %q", got)
	}
}

// Of a list with no more room, a request moving up from below is not new.
func TestFullListDoesNotTakeAnOldRequestForNew(t *testing.T) {
	var seen seenRequests
	var full []forge.InboxItem
	for number := range forge.InboxLimit {
		full = append(full, watchedItem(number+1, time.Unix(int64(1000-number), 0)))
	}
	seen.newReviews(full)
	next := append(slices.Clone(full[1:]), watchedItem(99, time.Unix(10, 0)))
	if got := seen.newReviews(next); len(got) != 0 {
		t.Errorf("told of %v", got)
	}
	if got := seen.newReviews(append([]forge.InboxItem{watchedItem(100, time.Unix(2000, 0))}, next[:49]...)); len(got) != 1 {
		t.Errorf("a new one is not told: %v", got)
	}
}

func TestWatchBacksOff(t *testing.T) {
	w := newWatchTest(t)
	w.read(0)
	if got := w.host.calls; got != 2 {
		t.Fatalf("a reading takes %d calls", got)
	}
	key := ""
	for candidate := range w.s.notices.watch.accounts {
		if strings.HasPrefix(candidate, "cli/github") {
			key = candidate
		}
	}
	wait := func() time.Duration { return w.s.notices.watch.accounts[key].next.Sub(w.now) }
	last := wait()
	w.host.set(func() { w.host.err = fmt.Errorf("no answer") })
	for _, want := range []time.Duration{10 * time.Minute, 20 * time.Minute, 40 * time.Minute, time.Hour, time.Hour} {
		calls := w.host.calls
		w.read(last)
		if last = wait(); last != want {
			t.Errorf("waits %v, want %v", last, want)
		}
		if w.host.calls != calls+1 {
			t.Errorf("a failing server got %d calls", w.host.calls-calls)
		}
	}
	// It answers again: what came meanwhile is told, and the pace is back.
	w.host.set(func() { w.host.err, w.host.reviews = nil, []forge.InboxItem{watchedItem(1, time.Unix(100, 0))} })
	w.want(w.read(last), "Review requested | octo/app #1 · Fix it")
	if wait() != requestWatchInterval {
		t.Errorf("waits %v after an answer", wait())
	}
	w.host.set(func() { w.host.err = &forge.AccessError{Hint: forge.HintRateLimit, Err: fmt.Errorf("429")} })
	w.read(requestWatchInterval)
	if wait() != requestWatchLimited {
		t.Errorf("waits %v after a rate limit", wait())
	}
}

func TestWatchDoesNothingUnlessAsked(t *testing.T) {
	w := newWatchTest(t)
	settings := &w.s.activeApp().settings
	settings.NotifyReviewsOff, settings.NotifyChecksOff = true, true
	w.read(time.Hour)
	settings.NotifyChecksOff, settings.DesktopNotificationsOff = false, true
	w.read(time.Hour)
	settings.DesktopNotificationsOff, w.notifier.missing = false, true
	w.read(time.Hour)
	if w.host.calls != 0 || w.s.notices.watch.accounts != nil {
		t.Fatalf("%d calls while turned off", w.host.calls)
	}
}

func TestWatchWithoutAnAccount(t *testing.T) {
	w := newWatchTest(t)
	w.host.away = true
	w.read(0)
	if w.host.calls != 0 {
		t.Errorf("%d calls to a service that nobody uses", w.host.calls)
	}
	w.s.notices.watch.reset()
	w.host.away, w.host.err = false, fmt.Errorf("%w: authenticate gh", repository.ErrPullRequestSetup)
	w.read(0)
	if !w.s.notices.watch.unconnected() || !strings.HasPrefix(w.s.activeApp().notificationStatus(), "No account is signed in") {
		t.Error("it does not say that an account is missing")
	}
	calls := w.host.calls
	w.read(requestWatchLongest - time.Minute)
	if w.host.calls != calls {
		t.Error("it asks again too soon")
	}
	w.host.set(func() { w.host.err = nil })
	w.s.spreadHostingAccess(w.s.activeApp())
	w.read(0)
	if w.host.calls == calls || w.s.notices.watch.unconnected() {
		t.Error("a changed sign-in is not tried")
	}
}

func TestReadingsDoNotOverlapAndStop(t *testing.T) {
	w := newWatchTest(t)
	w.host.hold, w.host.entered, w.host.gone = make(chan struct{}), make(chan struct{}, 4), make(chan struct{}, 4)
	w.s.watchRequests(w.now)
	<-w.host.entered
	serial := w.s.notices.watch.serial
	w.s.watchRequests(w.now.Add(time.Hour))
	if watch := &w.s.notices.watch; !watch.running || watch.serial != serial {
		t.Fatal("a second reading began over the first")
	}
	// Turned off meanwhile, its answer no longer counts.
	w.s.activeApp().settings.DesktopNotificationsOff = true
	w.s.watchRequests(w.now)
	if w.s.notices.watch.running {
		t.Fatal("the reading goes on after it was turned off")
	}
	w.s.activeApp().settings.DesktopNotificationsOff = false
	w.s.watchRequests(w.now)
	<-w.host.entered
	w.s.shutdown()
	w.s.watchRequests(w.now)
	if w.s.notices.watch.running || w.s.notices.ctx.Err() == nil {
		t.Fatal("the reading outlives the window")
	}
	// Both readings end by themselves then.
	for range 2 {
		select {
		case <-w.host.gone:
		case <-time.After(10 * time.Second):
			t.Fatal("a reading that was given up goes on")
		}
	}
}
