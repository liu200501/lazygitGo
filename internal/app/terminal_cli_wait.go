package app

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
)

// The commands that wait: for what an agent does, and for what a terminal shows.

func agentWaitOptions(name string, args cliArgs) (until []string, deadline time.Time, err error) {
	for _, state := range args.values["until"] {
		if !slices.Contains([]string{"idle", "working", "blocked", "done", "unknown"}, state) {
			return nil, deadline, fmt.Errorf("invalid agent status: %s (expected idle, working, blocked, done or unknown)", state)
		}
		until = append(until, state)
	}
	if deadline, err = args.timeout(); err != nil {
		return nil, deadline, err
	}
	if name == "agent prompt" && !args.flags["wait"] && (len(until) > 0 || !deadline.IsZero()) {
		return nil, deadline, errors.New("--until and --timeout need --wait")
	}
	if len(until) == 0 {
		until = []string{"idle", "done", "blocked"}
	}
	return until, deadline, nil
}

// agentWatch follows what an agent does, as the list of agents in the window
// does: a moment without a sign of work is no end of it.
type agentWatch struct {
	status  agentStatus
	settled bool
	calm    time.Time
	scanned time.Time
}

// watch starts to follow an agent that was just looked for.
func (c terminalCLI) watch(pane cliPane) *agentWatch {
	w := &agentWatch{scanned: time.Now()}
	w.take(c.reading(pane.info, pane.run), time.Now())
	return w
}

func (w *agentWatch) take(read agents.Reading, now time.Time) {
	if !w.settled {
		if read.Skip {
			return
		}
		// At rest only for want of a sign: it may be between two of them.
		if read.State == agents.Idle && !read.Visible {
			if w.calm.IsZero() {
				w.calm = now
			}
			if now.Sub(w.calm) < agentCalm {
				return
			}
		}
	}
	w.settled = true
	w.status.take(read, false, now)
}

// matches says whether the agent is in one of the states. Only the window knows
// whether the user has seen that an agent is done, so done and idle are one.
func (w *agentWatch) matches(until []string) bool {
	if !w.settled {
		return false
	}
	state := agentStateName(w.status)
	return slices.Contains(until, state) || w.status.state == agents.Idle && (slices.Contains(until, "idle") || slices.Contains(until, "done"))
}

// look reads the terminal again. It fails once the agent is no longer there.
func (c terminalCLI) look(pane *cliPane, w *agentWatch) error {
	ctx, cancel := context.WithTimeout(c.ctx, cliAsk)
	defer cancel()
	info, err := c.store.Show(ctx, pane.info.Ref)
	if errors.Is(err, termhost.ErrGone) {
		return errAgentGone
	}
	if err != nil {
		return paneFailure(pane.info, err)
	}
	pane.info = info
	if time.Since(w.scanned) >= cliScan {
		w.scanned = time.Now()
		if found := c.find(info.PID); found != nil {
			switch run := found[info.PID]; {
			case run.ID == pane.run.ID && !run.Behind:
				pane.run = run
			case run.ID != "" || !agentRuns(pane.run):
				return errAgentGone
			}
		}
	}
	w.take(c.reading(pane.info, pane.run), time.Now())
	pane.state = agentStateName(w.status)
	return nil
}

var errAgentGone = cliFail("agent_not_running", "agent is no longer running in the target pane")

// waitUntil looks at an agent until it is in one of the states.
func (c terminalCLI) waitUntil(pane *cliPane, w *agentWatch, until []string, deadline time.Time) (reached bool, err error) {
	for !w.matches(until) {
		if !deadline.IsZero() && !time.Now().Before(deadline) {
			return false, nil
		}
		time.Sleep(cliPoll)
		if err := c.look(pane, w); err != nil {
			return false, err
		}
	}
	pane.state = agentStateName(w.status)
	return true, nil
}

func (c terminalCLI) waitForAgent(target string, pane cliPane, w *agentWatch, until []string, deadline time.Time) (any, error) {
	reached, err := c.waitUntil(&pane, w, until, deadline)
	if err != nil {
		return nil, err
	}
	if !reached {
		return nil, cliFail("timeout", "timed out waiting for agent status")
	}
	return map[string]any{"type": "agent_info", "agent": pane.tell()}, nil
}

func (c terminalCLI) prompt(target string, pane cliPane, text string, wait bool, until []string, deadline time.Time) (any, error) {
	switch {
	case pane.state == "blocked":
		return nil, cliFail("agent_blocked", "agent %s is blocked and requires interactive input", target)
	case pane.run.Behind:
		return nil, cliFail("agent_not_ready", "agent %s is no longer the pane foreground process", target)
	}
	// An Enter that comes with a paste may be taken for a part of it.
	in := termhost.Input{Text: text, Wait: promptEnter, Keys: []string{"enter"}}
	switch pane.run.ID {
	case "copilot":
		// It takes no paste before it knows that it has the focus.
		in.Before = []byte("\x1b[I")
	case "codex":
		if runtime.GOOS == "windows" {
			in.After = []byte("\x1b[C")
		}
	}
	started := pane.state == "working"
	if err := c.send(pane.info, in); err != nil {
		return nil, err
	}
	if wait {
		w := &agentWatch{}
		if err := c.look(&pane, w); err != nil {
			return nil, err
		}
		if !started {
			effect, stalled := time.Now().Add(promptEffect), true
			if !deadline.IsZero() && !deadline.After(effect) {
				effect, stalled = deadline, false
			}
			reached, err := c.waitUntil(&pane, w, []string{"working", "blocked"}, effect)
			switch {
			case err != nil:
				return nil, err
			case !reached && stalled:
				return nil, cliFail("agent_prompt_stalled", "agent prompt produced no observed working or blocked state within %d ms; current status is %s", promptEffect.Milliseconds(), pane.state)
			case !reached:
				return nil, cliFail("timeout", "timed out waiting for agent status")
			}
		}
		if _, err := c.waitForAgent(target, pane, w, until, deadline); err != nil {
			return nil, err
		}
		pane.state = agentStateName(w.status)
	}
	return map[string]any{"type": "agent_prompted", "agent": pane.tell()}, nil
}

// outputSearch is what `pane wait-output` waits for.
type outputSearch struct {
	text     string
	pattern  *regexp.Regexp
	deadline time.Time
	wrong    error
}

func outputSearchOf(args cliArgs) (search outputSearch, err error) {
	text, plain := args.last("match")
	pattern, regular := args.last("regex")
	if plain == regular {
		return search, errors.New("one of --match and --regex is needed")
	}
	search.text = text
	if regular {
		if search.pattern, err = regexp.Compile(pattern); err != nil {
			search.wrong = cliFail("invalid_regex", "%s", err.Error())
		}
	}
	search.deadline, err = args.timeout()
	return search, err
}

// line is the first line with a match.
func (s outputSearch) line(text string) (string, bool) {
	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, "\r\n")
		if s.pattern != nil && s.pattern.MatchString(line) || s.pattern == nil && strings.Contains(line, s.text) {
			return line, true
		}
	}
	return "", false
}

func (c terminalCLI) waitForOutput(pane cliPane, want textWanted, search outputSearch) (any, error) {
	if search.wrong != nil {
		return nil, search.wrong
	}
	for {
		text, more, err := c.text(pane.info, want)
		if err != nil {
			return nil, err
		}
		if line, found := search.line(text); found {
			format := "text"
			if want.ansi {
				format = "ansi"
			}
			return map[string]any{"type": "output_matched", "pane_id": pane.info.ID, "matched_line": line, "read": map[string]any{
				"pane_id": pane.info.ID, "workspace_id": pane.info.Root, "source": want.source, "format": format, "text": text, "truncated": more}}, nil
		}
		if !search.deadline.IsZero() && !time.Now().Before(search.deadline) {
			return nil, cliFail("timeout", "timed out waiting for output match")
		}
		time.Sleep(cliPoll)
	}
}
