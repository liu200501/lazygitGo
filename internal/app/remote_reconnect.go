package app

import (
	"context"
	"errors"
	"net"
	"slices"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

// A computer that slept often wakes to SSH and container connections that are
// gone although nothing said so, and every read over one hangs until the system
// gives up on it. After a wake each connection is asked for an answer. A page
// whose connection gives none gets a new one in place, which keeps its files,
// drafts and selection; where that would take a password or a question about the
// host, the page says that it is disconnected and offers to reconnect.

// connectionAnswerLimit is how long a connection has to answer, and how much
// longer it gets once a new one is ready to replace it. A test makes it short.
var connectionAnswerLimit = 5 * time.Second

const (
	// reconnectLimit bounds a reconnect nobody is waiting at.
	reconnectLimit = 25 * time.Second
	// reconnectPause is the least time between two unasked tries for one page.
	reconnectPause = 30 * time.Second
)

// remoteLink is a page's connection to its host.
type remoteLink interface {
	// Ping returns nil once the other end answers.
	Ping(context.Context) error
	// Done closes when the connection has ended.
	Done() <-chan struct{}
}

// currentRemoteLink is the connection the open workspace uses, nil for a local
// one.
var currentRemoteLink = func(a *app) remoteLink {
	if a.state != stateReady || !a.location.IsRemote() {
		return nil
	}
	client, err := a.remoteSSHClient()
	if err != nil {
		return nil
	}
	return client
}

// remoteReplacement is a workspace opened again over a new connection: a
// repository session, or a plain folder.
type remoteReplacement struct {
	session repository.Session
	plain   *plainRemoteFolder
}

func (r remoteReplacement) close() {
	closeRepositorySession(r.session)
	r.plain.Close()
}

// reopenRemoteWorkspace opens the workspace at location over a new connection
// instead of link. Without ask it fails where the user would have to answer.
var reopenRemoteWorkspace = func(ctx context.Context, a *app, location workspace.Location, plain bool, link remoteLink, ask bool) (remoteReplacement, error) {
	opener, ok := a.opener.(appSSHRepositoryOpener)
	if !ok {
		return remoteReplacement{}, errors.New("this workspace cannot be reconnected")
	}
	stale, _ := link.(*sshworkspace.Client)
	lease, err := opener.acquireInstead(ctx, location, stale, ask)
	if err != nil {
		return remoteReplacement{}, err
	}
	if plain {
		folder, err := openPlainRemoteWith(lease, location)
		return remoteReplacement{plain: folder}, err
	}
	session, err := repository.OpenSSHWorkspace(ctx, lease.Client(), location, lease)
	if err != nil {
		return remoteReplacement{}, err
	}
	return remoteReplacement{session: session}, nil
}

type connectionState uint8

const (
	connectionFine connectionState = iota
	// connectionChecking holds automatic work while the answer is awaited.
	connectionChecking
	// connectionLost stays until a reconnect succeeds.
	connectionLost
)

// remoteConnection is what a page knows of link. It says nothing of another
// connection, so opening something else in the page needs no reset.
type remoteConnection struct {
	state connectionState
	link  remoteLink
	// retry is set when another try may succeed without the user; retryAt is
	// when it may be made.
	retry   bool
	retryAt time.Time
	// told is set once the user was told of the loss, for reason.
	told   bool
	reason string
}

// connectionHeld reports whether the page's connection is in doubt or lost.
func (a *app) connectionHeld() bool {
	c := &a.connection
	return c.state != connectionFine && c.link == currentRemoteLink(a)
}

func (a *app) connectionLost() bool {
	return a.connection.state == connectionLost && a.connectionHeld()
}

// remoteWorkRunning reports whether something the user started is using the
// session. It must end on the session it began with.
func (a *app) remoteWorkRunning() bool {
	if a.actionBusy || a.repositoryDetailsLoading || a.fetching != nil || a.customCommandRunning ||
		a.code.shutdown.running || a.code.languageEditRunning || a.code.remoteFileEdit.save.running ||
		a.conflictState != nil && a.conflictState.remoteSave.running {
		return true
	}
	if done := a.bisectRun.done; done != nil {
		select {
		case <-done:
		default:
			return true
		}
	}
	for _, document := range a.code.documents {
		if document != nil && document.remoteSave.running {
			return true
		}
	}
	if manager := a.remoteTransfers.manager; manager != nil {
		for _, job := range manager.Snapshot().Jobs {
			if !job.Status.Terminal() {
				return true
			}
		}
	}
	return false
}

func (s *shell) cancelConnectionChecks() {
	if s.sleep.checks != nil {
		s.sleep.checks()
		s.sleep.checks = nil
	}
}

// connectionCheck is one round over some pages, one page after another so that
// a wake is no burst of connections. Pages share what was learned of a
// connection they share. Its fields belong to the UI thread.
type connectionCheck struct {
	s   *shell
	ctx context.Context
	// ask lets the round put questions to the user, who started it.
	ask bool
	// alive is what was learned of each connection; failed is why the hosts
	// that could not be reached could not be.
	alive  map[remoteLink]bool
	failed map[string]error
}

// checkConnections looks at every open remote page, the one on screen first.
func (s *shell) checkConnections() {
	s.cancelConnectionChecks()
	active := s.activeApp()
	var pages []*app
	for _, t := range s.tabs {
		if t.app != nil && currentRemoteLink(t.app) != nil {
			pages = append(pages, t.app)
		}
	}
	slices.SortStableFunc(pages, func(x, y *app) int {
		switch {
		case x == active && y != active:
			return -1
		case y == active && x != active:
			return 1
		}
		return 0
	})
	s.startConnectionCheck(pages, false)
}

// retryConnection tries a lost page again when it is on screen and the last try
// is long enough ago.
func (s *shell) retryConnection(a *app) {
	if a == nil || s.sleep.held || s.sleep.checks != nil || !a.connectionLost() ||
		!a.connection.retry || time.Now().Before(a.connection.retryAt) {
		return
	}
	s.startConnectionCheck([]*app{a}, false)
}

// reconnectPage is the user's own Reconnect. It replaces an unasked round, whose
// other pages are looked at after this one.
func (s *shell) reconnectPage(a *app) {
	if s.sleep.closed || currentRemoteLink(a) == nil {
		return
	}
	pages := []*app{a}
	for _, t := range s.tabs {
		if t.app != nil && t.app != a && t.app.connection.state == connectionChecking && t.app.connectionHeld() {
			pages = append(pages, t.app)
		}
	}
	s.cancelConnectionChecks()
	s.startConnectionCheck(pages, true)
}

func (s *shell) startConnectionCheck(pages []*app, ask bool) {
	if len(pages) == 0 || s.sleep.closed {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.sleep.checks = cancel
	for _, a := range pages {
		link := currentRemoteLink(a)
		if a.connection.link != link {
			a.connection = remoteConnection{link: link}
		}
		a.connection.state = connectionChecking
	}
	check := &connectionCheck{s: s, ctx: ctx, ask: ask, alive: map[remoteLink]bool{}, failed: map[string]error{}}
	check.next(pages)
}

func (c *connectionCheck) next(pages []*app) {
	if c.ctx.Err() != nil {
		return
	}
	if len(pages) == 0 {
		c.s.cancelConnectionChecks()
		return
	}
	a, rest := pages[0], pages[1:]
	link := a.connection.link
	if c.s.tabOf(a) == nil || !a.connectionHeld() {
		// Closed, or it opened something else meanwhile.
		c.next(rest)
		return
	}
	alive, known := c.alive[link]
	if known && alive {
		c.answered(a)
		c.next(rest)
		return
	}
	// Only the page the user asked for may put questions.
	ask := c.ask
	c.ask = false
	host := a.location.ProfileID
	job := connectionJob{
		link: link, silent: known, ask: ask, failed: c.failed[host], running: a.remoteWorkRunning(),
	}
	location, plain := a.location, a.session == nil
	job.reopen = func(ctx context.Context) (remoteReplacement, error) {
		return reopenRemoteWorkspace(ctx, a, location, plain, link, ask)
	}
	go func() {
		defer a.recoverBackground()
		result := job.run(c.ctx)
		c.s.postMain(func() {
			if c.ctx.Err() != nil {
				closeReplacement(result.replacement)
				return
			}
			c.alive[link] = result.alive
			if result.err != nil {
				c.failed[host] = result.err
			}
			c.s.updateAppChanged(a, func() bool {
				c.settle(a, link, result, ask)
				return true
			})
			c.next(rest)
		})
	}()
}

// settle gives a page what its check found.
func (c *connectionCheck) settle(a *app, link remoteLink, result connectionResult, ask bool) {
	switch {
	case c.s.tabOf(a) == nil || a.connection.link != link || !a.connectionHeld():
		closeReplacement(result.replacement)
	case result.alive:
		c.answered(a)
	case result.replacement == nil:
		a.disconnected(result, ask)
	case a.remoteWorkRunning():
		// Begun while the host was dialled: it ends on its own connection, and
		// the page is looked at again after it.
		closeReplacement(result.replacement)
		a.disconnected(connectionResult{busy: true}, ask)
	default:
		a.adoptConnection(*result.replacement, link)
		c.answered(a)
	}
}

// answered ends the doubt about a page and reads it if it is on screen. A page
// in the back is read when it is shown.
func (c *connectionCheck) answered(a *app) {
	told := a.connection.told
	a.connection = remoteConnection{}
	if told {
		a.notifyToast(appToast{id: a.connectionToastID(), kind: "success", title: "Reconnected"})
	}
	if a != c.s.activeApp() {
		return
	}
	if c.s.windowActivity == windowForeground {
		c.s.refreshForegroundTab()
	} else {
		a.requestAmbientRefresh()
	}
}

func closeReplacement(r *remoteReplacement) {
	if r != nil {
		// Closing the last user of a connection writes to it.
		go func() {
			defer recoverBackgroundLog()
			r.close()
		}()
	}
}

// adoptConnection puts the page on a session over a new connection and leaves
// everything the user sees where it is.
func (a *app) adoptConnection(replacement remoteReplacement, link remoteLink) {
	old := remoteReplacement{session: a.session, plain: a.plainRemote}
	// A read that hangs on the old connection must neither land nor keep the
	// next one waiting.
	a.refreshToken++
	a.refreshBusy, a.refreshPending = false, false
	a.session, a.plainRemote = replacement.session, replacement.plain
	if session := replacement.session; session != nil {
		if deferrer, ok := session.(interface{ SetDeferCommitStats(bool) }); ok {
			deferrer.SetDeferCommitStats(true)
		}
		if switcher, ok := session.(interface{ SetTopologicalHistory(bool) }); ok && a.historyTopological {
			switcher.SetTopologicalHistory(true)
		}
		if a.commandLog != nil {
			a.commandLog.SetListener(nil)
		}
		a.attachRepositoryCommandLog(session.CommandLog())
	}
	// A terminal may still be on the old connection. It is not cut off: the
	// system ends a connection whose other side is gone.
	go func() {
		defer recoverBackgroundLog()
		<-link.Done()
		old.close()
	}()
}

// disconnected keeps the page as it is, says once why it is not connected, and
// offers the way back.
func (a *app) disconnected(result connectionResult, asked bool) {
	c := &a.connection
	c.state = connectionLost
	_, container := sshworkspace.ContainerProfileFromID(a.location.ProfileID)
	c.retry = result.busy || container || retryableConnectionError(result.err)
	c.retryAt = time.Now().Add(reconnectPause)
	if !asked && (result.busy || c.told) {
		return
	}
	c.reason = safeError(result.err)
	if result.busy {
		c.reason = tr("Something is still running over the old connection. Reconnect once it has ended.")
	} else if errors.Is(result.err, context.DeadlineExceeded) {
		c.reason = tr("The server did not answer. Check the address, the port and the network.")
	} else if hint := sshConnectErrorHint(c.reason); hint != "" {
		c.reason = hint
	}
	c.told = true
	a.tellDisconnected()
}

func (a *app) connectionToastID() string { return "remote-connection:" + a.location.String() }

// tellDisconnected shows the loss the user was told of, again when they come
// back to the page: its notifications close as it leaves the screen.
func (a *app) tellDisconnected() {
	if !a.connectionLost() || !a.connection.told {
		return
	}
	description := tr("The connection to the SSH host was lost.")
	if _, container := sshworkspace.ContainerProfileFromID(a.location.ProfileID); container {
		description = tr("The connection to the container was lost.")
	}
	a.notifyToast(appToast{
		id: a.connectionToastID(), kind: "warning", title: "Disconnected",
		description: description + "\n" + a.connection.reason,
		action:      "Reconnect", onAction: a.reconnect,
		timeout: -1,
	})
}

// reconnect is the user's request to connect the page again.
func (a *app) reconnect() {
	if a.reconnectRemote == nil || a.connection.state == connectionChecking && a.connectionHeld() {
		return
	}
	a.connection.told = true
	a.notifyToast(appToast{id: a.connectionToastID(), kind: "info", title: "Reconnecting…", timeout: -1})
	a.reconnectRemote()
}

// retryableConnectionError tells a network or host that may come back from a
// refusal, which trying again would only repeat against the server.
func retryableConnectionError(err error) bool {
	var network net.Error
	return errors.Is(err, context.DeadlineExceeded) || errors.As(err, &network)
}

// connectionJob is the part of a page's check that runs off the UI thread.
type connectionJob struct {
	link remoteLink
	// silent is set when another page already found the link silent, and failed
	// when the host could not be reached for it.
	silent bool
	failed error
	// ask is set for the user's own Reconnect, which waits as long as they do.
	ask bool
	// running is set while the user's work uses the session: nothing replaces it.
	running bool
	reopen  func(context.Context) (remoteReplacement, error)
}

type connectionResult struct {
	alive       bool
	replacement *remoteReplacement
	err         error
	// busy says that the page is in use and was left alone.
	busy bool
}

func (j connectionJob) run(ctx context.Context) connectionResult {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// The question stays open while a new connection is made: a network that
	// is slow to return can still bring the old one back, with what runs on it.
	answer := make(chan error, 1)
	go func() {
		defer recoverBackgroundLog()
		answer <- j.link.Ping(ctx)
	}()
	answered := func(wait time.Duration) (alive, dead bool) {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case err := <-answer:
			return err == nil, err != nil
		case <-timer.C:
			return false, false
		case <-ctx.Done():
			return false, false
		}
	}
	alive, dead := false, false
	if !j.silent {
		if alive, dead = answered(connectionAnswerLimit); alive {
			return connectionResult{alive: true}
		}
	}
	switch {
	case j.running:
		return connectionResult{busy: true}
	case j.failed != nil:
		return connectionResult{err: j.failed}
	}
	limit := ctx
	if !j.ask {
		bounded, stop := context.WithTimeout(ctx, reconnectLimit)
		defer stop()
		limit = bounded
	}
	replacement, err := reopenBounded(limit, j.reopen)
	if !dead {
		wait := time.Duration(0)
		if err == nil && !j.silent {
			wait = connectionAnswerLimit
		}
		if alive, _ = answered(wait); alive {
			closeReplacement(replacement)
			return connectionResult{alive: true}
		}
	}
	return connectionResult{replacement: replacement, err: err}
}

// reopenBounded returns when ctx ends even if a read on the new connection does
// not, and closes a workspace that opens too late.
func reopenBounded(ctx context.Context, reopen func(context.Context) (remoteReplacement, error)) (*remoteReplacement, error) {
	type opened struct {
		replacement *remoteReplacement
		err         error
	}
	results := make(chan opened)
	go func() {
		result := opened{err: errors.New("the workspace could not be opened again")}
		defer func() {
			select {
			case results <- result:
			case <-ctx.Done():
				closeReplacement(result.replacement)
			}
		}()
		defer recoverBackgroundLog()
		replacement, err := reopen(ctx)
		result.err = err
		if err == nil {
			result.replacement = &replacement
		}
	}()
	select {
	case result := <-results:
		return result.replacement, result.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
