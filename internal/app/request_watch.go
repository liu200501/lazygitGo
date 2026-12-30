package app

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Unless the user turns it off, the accounts of the pull request inbox are read
// now and then for reviews asked for and results of checks. Each reading costs
// a call or two, and is compared with the one before; the first only sets what
// to compare with, so that starting the app announces nothing.

const (
	requestWatchInterval = 5 * time.Minute
	// requestWatchLongest is the longest wait after failures, and the wait for
	// an account that nobody has signed in to.
	requestWatchLongest = time.Hour
	// requestWatchLimited is the least wait after a server asks for fewer calls.
	requestWatchLimited = 30 * time.Minute
	// requestNoticesAtOnce is how many requests a reading announces one by one.
	requestNoticesAtOnce = 5
)

// checkResultsReader is the optional ability to read the checks of all of an
// account's own requests.
type checkResultsReader interface {
	InboxChecks(context.Context) ([]forge.InboxChecks, error)
}

// signInReader is the optional ability to tell, without asking a server,
// whether gh or glab is signed in.
type signInReader interface {
	SignedIn(ctx context.Context, hostname string) bool
}

// requestWatch is what is known of the accounts. It is the UI thread's.
type requestWatch struct {
	accounts map[string]*watchedAccount
	serial   uint64
	running  bool
	cancel   context.CancelFunc
}

type watchedAccount struct {
	next     time.Time
	failures int
	// setup says that nobody has signed in to it.
	setup   bool
	reviews seenRequests
	checks  seenRequests
}

// seenRequests is a list of requests as last read, by address; nil when it has
// not been read.
type seenRequests struct {
	items map[string]seenRequest
	// oldest is the last change of the last one in a list with no more room.
	// One that is not newer was there before, further down.
	oldest time.Time
}

type seenRequest struct {
	commit string
	result forge.CheckResult
}

// watchedReading is what one account answered.
type watchedReading struct {
	key       string
	reviews   []forge.InboxItem
	checks    []forge.InboxChecks
	reviewErr error
	checksErr error
	// read say which lists were asked for.
	readReviews, readChecks bool
}

// reset gives up a reading under way and forgets the accounts.
func (w *requestWatch) reset() {
	w.serial++
	if w.cancel != nil {
		w.cancel()
	}
	w.cancel, w.running, w.accounts = nil, false, nil
}

// retry reads the accounts again soon, as one may have been signed in to.
func (w *requestWatch) retry() {
	for _, account := range w.accounts {
		if account.setup {
			account.next = time.Time{}
		}
	}
}

// unconnected says that no account could be read for want of a sign-in.
func (w *requestWatch) unconnected() bool {
	for _, account := range w.accounts {
		if !account.setup {
			return false
		}
	}
	return len(w.accounts) > 0
}

// watchRequests starts a reading of the accounts that are due. The refresh
// timer calls it.
func (s *shell) watchRequests(now time.Time) {
	settings, w := s.currentSettings(), &s.notices.watch
	reviews, checks := !settings.NotifyReviewsOff, !settings.NotifyChecksOff
	a := s.activeApp()
	if a == nil || settings.DesktopNotificationsOff || !reviews && !checks || !s.notices.supported() || s.notices.ctx.Err() != nil {
		if w.running || w.accounts != nil {
			w.reset()
		}
		return
	}
	if w.running || s.sleep.held {
		// Read during sleep, or before the network is back, it would only fail.
		return
	}
	accounts, due := map[string]*watchedAccount{}, []hostingSource{}
	for _, source := range a.hostingSources() {
		key := watchedAccountKey(source)
		account := w.accounts[key]
		if account == nil {
			account = &watchedAccount{}
		}
		// One turned off and on again starts from what is there then.
		if !reviews {
			account.reviews = seenRequests{}
		}
		if !checks {
			account.checks = seenRequests{}
		}
		accounts[key] = account
		if !now.Before(account.next) {
			due = append(due, source)
		}
	}
	w.accounts = accounts
	if len(due) == 0 {
		return
	}
	w.running = true
	w.serial++
	serial := w.serial
	ctx, cancel := context.WithCancel(s.notices.ctx)
	w.cancel = cancel
	go func() {
		var readings []watchedReading
		// Last, so that a reading that fails badly still ends.
		defer func() {
			s.update(func() {
				if serial == s.notices.watch.serial {
					s.requestsRead(readings, due, now)
				}
			})
		}()
		defer cancel()
		defer recoverBackgroundLog()
		for _, source := range due {
			if ctx.Err() != nil {
				return
			}
			readings = append(readings, readWatchedAccount(ctx, a, source, reviews, checks))
		}
	}()
}

// watchedAccountKey tells an account that was pointed at another server from
// the one it was.
func watchedAccountKey(source hostingSource) string {
	return source.key + "\n" + source.account.Provider + "\n" + source.account.URL
}

func readWatchedAccount(ctx context.Context, a *app, source hostingSource, reviews, checks bool) watchedReading {
	ctx, cancel := context.WithTimeout(ctx, inboxReadLimit)
	defer cancel()
	host := a.repositoriesOf(source)
	reading := watchedReading{key: watchedAccountKey(source), readReviews: reviews}
	if signIn, ok := host.(signInReader); ok && source.account.ID == "" && !signIn.SignedIn(ctx, hostingHostname(source.account.URL)) {
		// Nobody uses this service here, so its server is not asked at all.
		reading.reviewErr = repository.ErrPullRequestSetup
		return reading
	}
	if reviews {
		reading.reviews, reading.reviewErr = host.Inbox(ctx, forge.InboxReview)
	}
	// What refused the first call would refuse the second.
	if reader, ok := host.(checkResultsReader); ok && checks && reading.reviewErr == nil {
		reading.readChecks = true
		reading.checks, reading.checksErr = reader.InboxChecks(ctx)
	}
	return reading
}

// requestsRead compares a reading with the one before and tells what is new.
func (s *shell) requestsRead(readings []watchedReading, due []hostingSource, now time.Time) {
	w := &s.notices.watch
	w.running, w.cancel = false, nil
	var notices []desktopNotice
	for _, reading := range readings {
		account := w.accounts[reading.key]
		if account == nil {
			continue
		}
		due = slices.DeleteFunc(due, func(source hostingSource) bool { return watchedAccountKey(source) == reading.key })
		if reading.readReviews && reading.reviewErr == nil {
			for _, item := range account.reviews.newReviews(reading.reviews) {
				notices = append(notices, s.requestNotice(noticeReview, "Review requested", item, item.UpdatedAt.String()))
			}
		}
		if reading.readChecks && reading.checksErr == nil {
			for _, item := range account.checks.newResults(reading.checks, s.forgetChecks) {
				title := "Checks passed"
				if item.Result == forge.ChecksFailed {
					title = "Checks failed"
				}
				notices = append(notices, s.requestNotice(noticeChecks, title, item.InboxItem, item.Commit+" "+string(item.Result)))
			}
		}
		account.answered(errors.Join(reading.reviewErr, reading.checksErr), now)
	}
	// Those a fault kept from being read.
	for _, source := range due {
		if account := w.accounts[watchedAccountKey(source)]; account != nil {
			account.answered(errors.New("not read"), now)
		}
	}
	if more := len(notices) - requestNoticesAtOnce; more > 0 {
		notices = append(notices[:requestNoticesAtOnce:requestNoticesAtOnce], desktopNotice{
			id: noticeInbox, title: tr("Pull request inbox"), body: trf("%d more requests have news", more)})
	}
	for _, notice := range notices {
		s.notices.show(notice)
	}
}

// answered sets when the account is read next.
func (account *watchedAccount) answered(err error, now time.Time) {
	account.setup = errors.Is(err, repository.ErrPullRequestSetup)
	if err == nil {
		account.failures, account.next = 0, now.Add(requestWatchInterval)
		return
	}
	account.failures++
	wait := requestWatchLongest
	if !account.setup && account.failures < 4 {
		wait = requestWatchInterval << account.failures
	}
	var access *forge.AccessError
	if errors.As(err, &access) && access.Hint == forge.HintRateLimit {
		wait = max(wait, requestWatchLimited)
	}
	account.next = now.Add(wait)
}

// requestNotice is the notification of a request, which the click finds again.
func (s *shell) requestNotice(kind, title string, item forge.InboxItem, key string) desktopNotice {
	if len(s.notices.requests) >= noticeMemoryLimit {
		clear(s.notices.requests)
	}
	s.notices.requests[item.URL] = item
	return desktopNotice{id: kind + ":" + item.URL, group: item.Repository, title: tr(title), key: key,
		body: item.Repository + " " + requestNumberText(item.ChangeRequest) + " · " + item.Title}
}

// forgetChecks lets the same result be told again, as the checks run anew.
func (s *shell) forgetChecks(address string) { delete(s.notices.shown, noticeChecks+":"+address) }

// was finds a request in the list as last read. fresh says it was not there and
// would have been, had it existed.
func (r *seenRequests) was(address string, updated time.Time) (seen seenRequest, known, fresh bool) {
	seen, known = r.items[address]
	return seen, known, r.items != nil && !known && (r.oldest.IsZero() || updated.After(r.oldest))
}

// keep makes read the list the next one is compared with.
func (r *seenRequests) keep(items map[string]seenRequest, count int, last time.Time) {
	r.items, r.oldest = items, time.Time{}
	if count >= forge.InboxLimit {
		r.oldest = last
	}
}

// newReviews are the requests that were not in the list before.
func (r *seenRequests) newReviews(read []forge.InboxItem) []forge.InboxItem {
	var found []forge.InboxItem
	items, last := map[string]seenRequest{}, time.Time{}
	for _, item := range read {
		if item.URL == "" {
			continue
		}
		if _, _, fresh := r.was(item.URL, item.UpdatedAt); fresh {
			found = append(found, item)
		}
		items[item.URL], last = seenRequest{}, item.UpdatedAt
	}
	r.keep(items, len(read), last)
	return found
}

// newResults are the requests whose checks came to a result since: another than
// before, or that of another commit. again is told of each whose checks run.
func (r *seenRequests) newResults(read []forge.InboxChecks, again func(address string)) []forge.InboxChecks {
	var found []forge.InboxChecks
	items, last := map[string]seenRequest{}, time.Time{}
	for _, item := range read {
		if item.URL == "" {
			continue
		}
		now := seenRequest{item.Commit, item.Result}
		before, known, fresh := r.was(item.URL, item.UpdatedAt)
		switch item.Result {
		case forge.ChecksRunning:
			again(item.URL)
		case forge.ChecksPassed, forge.ChecksFailed:
			if known && before != now || fresh {
				found = append(found, item)
			}
		}
		items[item.URL], last = now, item.UpdatedAt
	}
	r.keep(items, len(read), last)
	return found
}
