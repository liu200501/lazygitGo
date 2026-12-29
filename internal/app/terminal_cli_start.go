package app

import (
	"errors"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
)

const (
	// agentStartWait is how long an agent has to be ready when nothing is said,
	// and agentStartCalm how long one is given whose state is never known.
	agentStartWait = 30 * time.Second
	agentStartCalm = 3 * time.Second
)

// plainWord is a word that every shell takes as it is.
var plainWord = regexp.MustCompile(`^[\w@%+=:,./\\-]+$`)

// typedWords writes words as one line for a shell. Which shell it is is not
// known, so a word that they would read differently is refused.
func typedWords(words []string) (string, bool) {
	line := make([]string, len(words))
	for i, word := range words {
		switch {
		case plainWord.MatchString(word):
			line[i] = word
		case strings.ContainsAny(word, "'\r\n\x00\x1b"):
			return "", false
		default:
			line[i] = "'" + word + "'"
		}
	}
	return strings.Join(line, " "), true
}

// start runs an agent in a terminal that is at its prompt, names it, and returns
// once it is ready for a prompt of its own.
func (c terminalCLI) start(args cliArgs) (any, error) {
	name := args.operands[0]
	kind, _ := args.last("kind")
	id, _ := args.last("pane")
	deadline, err := args.timeout()
	switch {
	case err != nil:
	case kind == "":
		err = errors.New("missing --kind")
	case id == "":
		err = errors.New("missing --pane")
	}
	if err != nil {
		return nil, errCLIUsage{err}
	}
	if deadline.IsZero() {
		deadline = time.Now().Add(agentStartWait)
	}
	command := agents.StartCommand(kind)
	if command == "" {
		return nil, cliFail("unsupported_agent_kind", "unknown agent %s; known are: %s", kind, strings.Join(agents.KindIDs(), ", "))
	}
	rest, ok := typedWords(args.rest)
	if !ok {
		return nil, cliFail("invalid_agent_arguments", "the arguments must have no apostrophes and no line breaks")
	}
	if !agentNamePattern.MatchString(name) {
		return nil, cliFail("invalid_agent_name", "agent name must start with a lowercase letter and contain only lowercase letters, digits, '-' or '_' (1-32 characters)")
	}
	panes := c.panes()
	at := slices.IndexFunc(panes, func(pane cliPane) bool { return pane.info.ID == id })
	if at < 0 {
		return nil, cliFail("pane_not_found", "pane %s not found", id)
	}
	if slices.ContainsFunc(panes, func(pane cliPane) bool { return pane.name() == name }) {
		return nil, cliFail("agent_name_taken", "agent name %s is already used", name)
	}
	pane := panes[at]
	parent := os.Getenv(termhost.PaneVariable)
	if parent == id {
		parent = ""
	}
	if pane.run.ID != "" || pane.run.Program != "" {
		return nil, cliFail("pane_not_available", "pane %s runs %s, and is not at its prompt", id, pane.run.ID+pane.run.Program)
	}
	if err := c.send(pane.info, termhost.Input{Text: strings.TrimSpace(command + " " + rest), Keys: []string{"enter"}}); err != nil {
		return nil, err
	}
	var seen time.Time
	for {
		time.Sleep(cliPoll * 3)
		if pane, err = c.pane(id); err != nil {
			return nil, err
		}
		if pane.run.ID == kind && !pane.run.Behind {
			if seen.IsZero() {
				seen = time.Now()
				if err := c.name(&pane, name, parent); err != nil {
					return nil, err
				}
			}
			switch {
			case pane.state == "blocked":
				return nil, cliFail("agent_not_ready", "agent %s started and asks for something; read it with \"agent read %s\"", name, name)
			case pane.state == "idle", pane.state == "unknown" && time.Since(seen) > agentStartCalm:
				return map[string]any{"type": "agent_started", "agent": pane.tell()}, nil
			}
		}
		if time.Now().After(deadline) {
			return nil, cliFail("timeout", "agent %s was not ready in time; the terminal shows what happened", kind)
		}
	}
}
