package app

import (
	"context"
	"crypto/rand"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/FleetingEcho/flit/wsl"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// The agents in terminals of WSL, containers and SSH hosts. This system does not
// see what runs there, so it is asked for on that system, in the background and
// less often: a connection may be slow, and must not hold up the other
// terminals. What the agents are doing is told from the terminal, as here.

const (
	// awayReadEvery is how often another system is asked, and awayReadWait how
	// long it has to answer.
	awayReadEvery = 2 * time.Second
	awayReadWait  = 10 * time.Second
	// awayRetryEvery is how often one is that did not answer, and awayForgotten
	// how long what it said before stands.
	awayRetryEvery = 15 * time.Second
	awayForgotten  = 20 * time.Second
	// awayGivenUp is when a question that has not come back is asked anew.
	awayGivenUp = 3 * awayReadWait
)

// awayShell is a terminal's shell on another system.
type awayShell struct {
	// shell is the number the terminal goes by here: that of its process on this
	// system, or one below zero where it has none (newAwayShell).
	shell int
	// place is the system: a connection, or the name of a WSL distribution.
	place any
	mark  string
	// inner says it was started in a shell of this system, so that a new terminal
	// would not be in it.
	inner bool
	run   func(ctx context.Context, script string) (string, error)
}

// awayPlaces are the systems asked so far.
type awayPlaces struct {
	mu     sync.Mutex
	places map[any]*awayPlace
}

type awayPlace struct {
	finder agents.Away
	busy   bool
	// asked is when it last was, and answered when it last did.
	asked, answered time.Time
	failed          bool
	found           map[string]agents.Running
	marks           []string
}

// find is what runs in the shells as far as it is known, by their numbers, and
// asks again where that is old. It does not wait for an answer.
func (p *awayPlaces) find(shells []awayShell, also []string, held map[int]agents.Held, now time.Time) map[int]agents.Running {
	p.mu.Lock()
	defer p.mu.Unlock()
	byPlace := map[any][]awayShell{}
	for _, shell := range shells {
		if shell.mark != "" {
			byPlace[shell.place] = append(byPlace[shell.place], shell)
		}
	}
	maps.DeleteFunc(p.places, func(at any, _ *awayPlace) bool { return byPlace[at] == nil })
	found := map[int]agents.Running{}
	for at, here := range byPlace {
		place := p.places[at]
		if place == nil {
			if p.places == nil {
				p.places = map[any]*awayPlace{}
			}
			place = &awayPlace{finder: agents.Away{Run: here[0].run}}
			p.places[at] = place
		}
		var marks []string
		var ask []agents.AwayShell
		for _, shell := range here {
			if run, ok := place.found[shell.mark]; ok && now.Sub(place.answered) < awayForgotten {
				found[shell.shell] = run
			}
			marks = append(marks, shell.mark)
			ask = append(ask, agents.AwayShell{Mark: shell.mark, Held: held[shell.shell]})
		}
		slices.Sort(marks)
		if place.busy && now.Sub(place.asked) > awayGivenUp {
			// It hangs in spite of its time being over. What it says is not awaited.
			place = &awayPlace{finder: agents.Away{Run: here[0].run}, found: place.found, answered: place.answered, failed: true, asked: now, marks: marks}
			p.places[at] = place
		}
		every := awayReadEvery
		if place.failed {
			every = awayRetryEvery
		}
		if place.busy || now.Sub(place.asked) < every && slices.Equal(marks, place.marks) {
			continue
		}
		place.busy, place.asked, place.marks = true, now, marks
		safego.Go(func() { p.read(place, ask, also) })
	}
	return found
}

func (p *awayPlaces) read(place *awayPlace, shells []agents.AwayShell, also []string) {
	var found map[string]agents.Running
	answered := false
	defer func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		place.busy, place.failed = false, !answered
		if answered {
			place.found, place.answered = found, time.Now()
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), awayReadWait)
	defer cancel()
	result, err := place.finder.Find(ctx, shells, also)
	found, answered = result, err == nil
}

// awayMark is what a shell on another system is told by.
var awayMark = rand.Text

// awayShellNumber is the last one given to a shell without a process here.
var awayShellNumber struct {
	sync.Mutex
	last int
}

func newAwayShell() int {
	awayShellNumber.Lock()
	defer awayShellNumber.Unlock()
	awayShellNumber.last--
	return awayShellNumber.last
}

// awayShell is the connection's shell, for finding what runs in it.
func (c *remoteTerminalConn) awayShell() awayShell {
	client := c.client
	return awayShell{shell: newAwayShell(), place: client, mark: c.mark, run: func(ctx context.Context, script string) (string, error) {
		result, err := client.Run(ctx, "/", "sh", "-c", script)
		return string(result.Output), err
	}}
}

// wslShell is a shell in WSL with a process here.
func wslShell(shell int, distribution, mark string) awayShell {
	return awayShell{shell: shell, place: "wsl:" + strings.ToLower(distribution), mark: mark, run: func(ctx context.Context, script string) (string, error) {
		if result, ran := wsl.Run(ctx, distribution, "/", false, []string{"sh", "-c", script}, ""); ran {
			return string(result.Stdout), result.Err()
		}
		output, err := repository.WorkspaceShell(ctx, `\\wsl.localhost\`+distribution+`\`, script).Output()
		return string(output), err
	}}
}

// awayShells are the terminals on SSH hosts and in containers.
func (st *terminalsState) awayShells() []awayShell {
	var shells []awayShell
	for _, entry := range st.entries() {
		if entry.tab == nil {
			continue
		}
		for _, session := range entry.tab.app.term.sessions {
			if session.away.shell != 0 && session.ended == "" {
				shells = append(shells, session.away)
			}
		}
	}
	return shells
}

// addAway puts what runs on other systems into found, which has what runs here.
func (st *terminalsState) addAway(found map[int]agents.Running, shells []int, remote []awayShell, also []string, held map[int]agents.Held) {
	all := append(slices.Clone(remote), wslShells(found, shells)...)
	maps.Copy(found, st.away.find(all, also, held, time.Now()))
	for _, shell := range all {
		if run := found[shell.shell]; shell.inner && run.Conversation != "" {
			run.Conversation = ""
			found[shell.shell] = run
		}
	}
}

// wslShells are those of shells that show one of WSL, where this system sees
// only wsl.exe, which it takes out of found.
func wslShells(found map[int]agents.Running, shells []int) []awayShell {
	var all []awayShell
	for _, shell := range shells {
		if run := found[shell]; run.ID == "" {
			if distribution, mark, ok := agents.WSLShell(shell, run); ok {
				// It is no command that runs until WSL says what does.
				delete(found, shell)
				if distribution != "" {
					one := wslShell(shell, distribution, mark)
					one.inner = run.PID != 0 && run.PID != shell
					all = append(all, one)
				}
			}
		}
	}
	return all
}

// awayNow finds what runs in shells of WSL for a command, which has no window to
// show the answer in later and so waits for it.
type awayNow struct {
	finders map[any]*agents.Away
	// known is what was last said of a shell, by its mark. It stands while its
	// system does not answer.
	known map[string]agents.Running
}

func (n *awayNow) add(ctx context.Context, found map[int]agents.Running, shells []awayShell, also []string) {
	if n.finders == nil {
		n.finders, n.known = map[any]*agents.Away{}, map[string]agents.Running{}
	}
	byPlace := map[any][]agents.AwayShell{}
	for _, shell := range shells {
		if shell.mark == "" {
			continue
		}
		byPlace[shell.place] = append(byPlace[shell.place], agents.AwayShell{Mark: shell.mark})
		if n.finders[shell.place] == nil {
			n.finders[shell.place] = &agents.Away{Run: shell.run}
		}
	}
	var wait sync.WaitGroup
	var mu sync.Mutex
	for at, here := range byPlace {
		finder := n.finders[at]
		wait.Go(func() {
			defer safego.Recover()
			said, err := finder.Find(ctx, here, also)
			if err != nil {
				return
			}
			mu.Lock()
			defer mu.Unlock()
			for _, shell := range here {
				delete(n.known, shell.Mark)
			}
			maps.Copy(n.known, said)
		})
	}
	wait.Wait()
	for _, shell := range shells {
		if run, ok := n.known[shell.mark]; ok {
			found[shell.shell] = run
		}
	}
}
