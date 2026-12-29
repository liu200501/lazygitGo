package app

import (
	"strings"
	"sync"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// A menu beside the button for another tab starts a coding agent in one.

// startableAgent is an agent, and the command it is started by.
type startableAgent struct {
	agents.Kind
	command string
}

// startable has the known agents that are on this computer, as last looked up.
var startable struct {
	sync.Mutex
	list    []startableAgent
	read    bool
	reading bool
}

// agentProgram finds a program. It is a seam for tests.
var agentProgram = lookPathLanguageServerProgram

func findStartable() []startableAgent {
	var found []startableAgent
	for _, kind := range agents.Kinds() {
		command := agents.StartCommand(kind.ID)
		if _, err := agentProgram(command); command != "" && err == nil {
			found = append(found, startableAgent{kind, command})
		}
	}
	return found
}

// installedAgents are those found the last time, and looks again for the next.
// The first time it finds them at once.
func installedAgents() []startableAgent {
	startable.Lock()
	defer startable.Unlock()
	if !startable.read {
		startable.list, startable.read = findStartable(), true
		return startable.list
	}
	if !startable.reading {
		startable.reading = true
		go func() {
			defer safego.Recover()
			refreshPath()
			found := findStartable()
			startable.Lock()
			startable.list, startable.reading = found, false
			startable.Unlock()
		}()
	}
	return startable.list
}

// agentsToStart are the agents for a new tab of this app. What another system has
// is not known: there it is the most common ones. The programs that the user
// counts as agents follow.
func (a *app) agentsToStart() []startableAgent {
	var list []startableAgent
	elsewhere := a.location.IsRemote()
	if elsewhere {
		for _, kind := range agents.Kinds() {
			switch kind.ID {
			case "claude", "codex", "opencode", "gemini", "copilot", "cursor", "pi":
				list = append(list, startableAgent{kind, agents.StartCommand(kind.ID)})
			}
		}
	} else {
		list = append(list, installedAgents()...)
	}
	for _, name := range agentPrograms(a.settings) {
		if _, err := agentProgram(name); elsewhere || err == nil {
			list = append(list, startableAgent{agents.Kind{Name: name}, name})
		}
	}
	return list
}

// startAgentTab opens a tab and starts an agent there.
func (a *app) startAgentTab(command string) {
	before := len(a.term.sessions)
	a.newTerminalTab()
	if session := a.activeTerminal(); session != nil && len(a.term.sessions) > before {
		a.sendToTerminal(session, command+"\r")
	}
}

func (a *app) startAgentButton() {
	button := quietButton(2).Label(tr("Start an agent")).Tooltip(tr("Start an agent"))
	button.Style(s.NoShrink(true))
	button.PopoverMenuButton(safeEvent(a.startAgentMenu))
	keepStopArrows(button)
	button.Children(func() {
		ui.Icon(chevronDownIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	})
}

func (a *app) startAgentMenu(m *ui.Menu) {
	list := a.agentsToStart()
	if len(list) == 0 {
		m.Item(tr("No coding agents were found on this computer.")).Disabled(true)
		return
	}
	for _, kind := range list {
		item := m.Item(kind.Name).OnClick(handler(func() { a.startAgentTab(kind.command) }))
		if icon := agentMenuIcon(kind.ID); icon != nil {
			item.Icon(icon)
		}
	}
}

func agentMenuIcon(id string) ui.MenuIcon {
	logo, plain := agentLogo(id), true
	if logo == nil {
		logo = sparkIcon
	} else if data, err := agentLogoFiles.ReadFile("assets/agents/" + id + ".svg"); err == nil {
		// In one color a logo on a tile would be the tile alone.
		plain = strings.Contains(string(data), "currentColor")
	}
	if made, err := mygo.NewMenuIconSVG(logo, plain); err == nil {
		return made
	}
	return nil
}
