package app

import (
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
)

// $SHELL names the login shell, not what actually runs: a bash that execs fish
// from its rc file leaves $SHELL at bash. A local terminal therefore reads the
// real program from its process, and keeps $SHELL's name only until it is
// known (or where processes cannot be read).

const (
	terminalShellFindEvery  = 150 * time.Millisecond
	terminalShellFindLimit  = 40
	terminalShellWatchEvery = 2 * time.Second
)

// terminalShellCandidates and terminalProcessName are seams for tests.
var (
	terminalShellCandidates = localTerminalShellCandidates
	terminalProcessName     = localTerminalProcessName
)

// terminalShellRegistry hands each new terminal the pty session leader it
// started. The terminal plugin does not expose its process, so a shell is
// recognised as the new session leader with a tty among this process's
// children. Claims are process-wide (every tab shares one process) and made
// in start order so concurrent starts cannot swap each other's shells.
var terminalShellRegistry terminalShellClaims

type terminalShellClaims struct {
	mu      sync.Mutex
	queue   []*terminalShellTracker
	claimed map[int]bool
}

type terminalShellTracker struct {
	in  *terminalShellClaims
	pid atomic.Int64
	// before has the shells there were just before this one was started. That of
	// a closed terminal may take a moment to end, and is not this one's.
	before []int
}

func (t *terminalShellTracker) enqueue() {
	r := t.in
	r.mu.Lock()
	r.queue = append(r.queue, t)
	r.mu.Unlock()
}

// claim gives the oldest waiting terminal the lowest unclaimed candidate.
func (t *terminalShellTracker) claim(candidates []int) int {
	r := t.in
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.queue) == 0 || r.queue[0] != t {
		return 0
	}
	pick := 0
	for _, pid := range candidates {
		if !r.claimed[pid] && !slices.Contains(t.before, pid) && (pick == 0 || pid < pick) {
			pick = pid
		}
	}
	if pick == 0 {
		return 0
	}
	if r.claimed == nil {
		r.claimed = map[int]bool{}
	}
	r.claimed[pick] = true
	r.queue = r.queue[1:]
	t.pid.Store(int64(pick))
	return pick
}

// release forgets the terminal, whether or not it ever found its shell.
func (t *terminalShellTracker) release() {
	r := t.in
	r.mu.Lock()
	defer r.mu.Unlock()
	for i, queued := range r.queue {
		if queued == t {
			r.queue = append(r.queue[:i], r.queue[i+1:]...)
			break
		}
	}
	if pid := int(t.pid.Load()); pid != 0 {
		delete(r.claimed, pid)
	}
}

// trackTerminalShell keeps a local session's shell name equal to the program
// running as its shell, including after `exec fish` or a manual switch. before
// has the candidates there were just before the shell was started.
func (a *app) trackTerminalShell(sessionID, attempt, generation uint64, pane *terminal.Terminal, before []int) {
	if pane == nil {
		return
	}
	tracker := &terminalShellTracker{in: &terminalShellRegistry, before: before}
	tracker.enqueue()
	go func() {
		defer a.recoverBackground()
		defer tracker.release()
		pid, last := 0, ""
		for tick := 0; ; tick++ {
			wait := terminalShellWatchEvery
			if pid == 0 {
				wait = terminalShellFindEvery
			}
			select {
			case <-pane.Done():
				return
			case <-time.After(wait):
			}
			if pid == 0 {
				if tick >= terminalShellFindLimit {
					return
				}
				if pid = tracker.claim(terminalShellCandidates()); pid == 0 {
					continue
				}
				a.updateChanged(func() bool {
					_, current := a.terminalSessionByID(sessionID)
					if generation == a.generation && current != nil && attempt == current.attempt && current.pane == pane {
						current.shellPID = pid
					}
					return false
				})
			}
			if !tracksShellName {
				<-pane.Done()
				return
			}
			name := terminalProcessName(pid)
			if name == "" || name == last {
				continue
			}
			last = name
			a.updateChanged(func() bool {
				_, current := a.terminalSessionByID(sessionID)
				if generation != a.generation || current == nil || attempt != current.attempt ||
					current.pane != pane || current.shell == name {
					return false
				}
				current.shell = name
				return a.terminalVisible()
			})
		}
	}()
}
