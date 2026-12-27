package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
)

// Agents that can note which conversation runs in a terminal (agents/reporting.go),
// as the settings and the command line show them.

// guideIntegration stands for the guide to the commands, among the agents.
const guideIntegration = "guide"

type cliIntegrationInfo struct {
	Agent string `json:"agent"`
	State string `json:"state"`
	Path  string `json:"path,omitempty"`
}

func integrations() map[string]any {
	var told []cliIntegrationInfo
	for _, r := range agents.Reporters() {
		told = append(told, cliIntegrationInfo{r.ID, string(r.State), r.Path})
	}
	state, files := agents.GuideState()
	for _, file := range files {
		told = append(told, cliIntegrationInfo{guideIntegration, string(state), file})
	}
	return map[string]any{"type": "integration_status", "integrations": told}
}

func setIntegration(name string, on bool) error {
	switch {
	case name == guideIntegration && on:
		return agents.InstallGuide()
	case name == guideIntegration:
		return agents.UninstallGuide()
	case on:
		return agents.InstallReporter(name)
	}
	return agents.UninstallReporter(name)
}

func (c terminalCLI) integrate(name string, on bool) (any, error) {
	if err := setIntegration(name, on); err != nil {
		return nil, cliFail("integration_failed", "%s", err.Error())
	}
	return integrations(), nil
}

// integrationsState is the settings' dialog.
type integrationsState struct {
	open bool
	list []agents.Reporter
	// guide says whether agents have the guide.
	guide agents.ReporterState
}

func (i *integrationsState) read() {
	i.list = agents.Reporters()
	i.guide, _ = agents.GuideState()
}

func (a *app) integrationsModal() {
	state := &a.settingsUI.integrations
	a.settingsListModal("Conversations of other agents",
		"Installing adds a small hook to an agent's own settings, which notes the ID of its conversation, and of some whether it works, asks or is done, while it runs in a terminal of lazygitGo, and nothing else. Agents that already run need a restart. Claude Code, Codex and Grok need none.",
		"Close conversations of other agents", &state.open, func(func()) {
			// The rows change as something is installed or removed.
			ui.DynamicOn(live(func() string { return fmt.Sprint(state.guide, state.list) }), func(string) {
				a.integrationRow(guideIntegration, tr("Skill for the terminal commands"), "", state.guide)
				missing := false
				for _, r := range state.list {
					if r.State == agents.ReporterNoAgent {
						missing = true
						continue
					}
					a.integrationRow(r.ID, r.Name, r.Path, r.State)
				}
				if missing {
					ui.Text(tr("Agents that are not set up on this computer are not listed.")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
				}
			})
		})
}

func (a *app) integrationRow(id, name, detail string, state agents.ReporterState) {
	set := func(on bool) func() {
		return handler(func() {
			if err := setIntegration(id, on); err != nil {
				a.notify("error", name, safeError(err))
			}
			a.settingsUI.integrations.read()
		})
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(12), s.PaddingY(6), s.Width(s.Fill)).Children(func() {
		install := "Install"
		if id == guideIntegration {
			install = "Install skill"
			_, files := agents.GuideState()
			ui.Text(name).Style(s.Shrink(1), s.MinWidth(0))
			infoBadge(name, append([]string{tr("Teaches agents to open splits and tabs, and to work with other agents, with the lazygitgo command. They use it when you ask for that.")}, files...)...)
			ui.Spacer()
		} else {
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(name)
				ui.Text(detail).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.MaxLines(3))
			})
		}
		if state == agents.ReporterOutdated {
			navButton(tr("Update")).Label(tr("Update") + ": " + name).OnClick(set(true))
		}
		if state == agents.ReporterAbsent {
			navButton(tr(install)).Label(tr(install) + ": " + name).OnClick(set(true))
			return
		}
		navButton(tr("Remove")).Label(tr("Remove") + ": " + name).OnClick(set(false))
	})
}
