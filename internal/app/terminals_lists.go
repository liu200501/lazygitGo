package app

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The rows of the Terminals page's two lists, in groups that fold.

// terminalsGroup is some rows under a heading, or without one.
type terminalsGroup struct {
	key, title string
	rows       []string
}

// terminalsGroups draws the rows, by their keys, and a heading for each group.
func (a *app) terminalsGroups(st *terminalsState, groups func() []terminalsGroup, row func(key string)) {
	const heading, item = "#", "="
	ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
		ui.For(live(func() []string {
			var keys []string
			for _, group := range groups() {
				if group.title != "" {
					keys = append(keys, heading+group.key)
					if st.folded[group.key] {
						continue
					}
				}
				for _, key := range group.rows {
					keys = append(keys, item+key)
				}
			}
			return keys
		}), func(key string) string { return key }, func(key string) {
			if rest, ok := strings.CutPrefix(key, item); ok {
				row(rest)
				return
			}
			key = strings.TrimPrefix(key, heading)
			a.terminalsHeading(st, key, func() terminalsGroup {
				for _, group := range groups() {
					if group.key == key {
						return group
					}
				}
				return terminalsGroup{}
			})
		})
	})
}

func (a *app) terminalsHeading(st *terminalsState, key string, group func() terminalsGroup) {
	button := navButtonBase().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Padding(4, 8), cornerRadius(6),
		s.Hover(s.Background(s.Palette.SurfaceHover))).
		Label(live(func() string {
			if st.folded[key] {
				return trf("Expand %s", group().title)
			}
			return trf("Collapse %s", group().title)
		})).
		OnClick(handler(func() {
			if st.folded == nil {
				st.folded = map[string]bool{}
			}
			st.folded[key] = !st.folded[key]
		}))
	button.Children(func() {
		ui.Text(live(func() string { return group().title })).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
		ui.DynamicOn(live(func() bool { return st.folded[key] }), func(folded bool) {
			icon := chevronDownIcon
			if folded {
				icon = chevronRightIcon
				ui.Text(live(func() string { return strconvCount(len(group().rows)) })).Style(smallText(1), s.TextColor(s.Palette.TextMuted))
			}
			ui.Icon(icon).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		})
	})
}

// machineGroups parts the entries by the machine they are on, once there is
// more than this one.
func (st *terminalsState) machineGroups() []terminalsGroup {
	groups := []terminalsGroup{{key: "machine:", title: tr("This computer")}}
	for _, entry := range st.entries() {
		at := 0
		if entry.tab != nil && !entry.free {
			if machine, ok := entry.tab.app.gitMachine(); ok {
				key := "machine:" + machine.key
				if at = slices.IndexFunc(groups, func(group terminalsGroup) bool { return group.key == key }); at < 0 {
					at = len(groups)
					groups = append(groups, terminalsGroup{key: key, title: machine.name})
				}
			}
		}
		groups[at].rows = append(groups[at].rows, entry.key)
	}
	if len(groups) == 1 {
		groups[0].title = ""
	}
	return groups
}

// agentGroups parts the agents by their workspace, or by what they are doing,
// those that need the user first.
func (st *terminalsState) agentGroups() []terminalsGroup {
	var groups []terminalsGroup
	add := func(key, title, row string) {
		if i := slices.IndexFunc(groups, func(group terminalsGroup) bool { return group.key == key }); i >= 0 {
			groups[i].rows = append(groups[i].rows, row)
			return
		}
		groups = append(groups, terminalsGroup{key: key, title: title, rows: []string{row}})
	}
	entries := st.agentEntries()
	if !st.agentsByState {
		for _, entry := range entries {
			add("in:"+entry.terminals, st.entry(entry.terminals).name, entry.key)
		}
		return groups
	}
	for _, mark := range [...]agentMark{markWaiting, markDone, markWorking, markIdle, markRunning} {
		for _, entry := range entries {
			if st.status[entry.pid].mark() == mark {
				add(fmt.Sprintf("state:%d", mark), tr(mark.label()), entry.key)
			}
		}
	}
	return groups
}

// agentAge is how long an agent has been at what it is doing, briefly.
func agentAge(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "<1m"
	case d < time.Hour:
		return fmt.Sprintf("%dm", d/time.Minute)
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", d/time.Hour)
	}
	return fmt.Sprintf("%dd", d/(24*time.Hour))
}

// terminalsColorTile is the color of an entry with the first letter of its name.
func (a *app) terminalsColorTile(st *terminalsState, key string, size float32) {
	ui.Row().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), cornerRadius(6), s.Dynamic(func() s.Attr {
		trackUI()
		return s.Background(a.shownColorOf(st, key))
	})).Children(func() {
		ui.Text(live(func() string { return initialOf(st.entry(key).name) })).
			Style(s.FontSize(size*0.55), s.FontWeight(s.Bold), s.TextColor(s.RGBA(255, 255, 255, 1)))
	})
}

// agentTitle is what an agent calls its work. The title a Windows console starts
// with, the path of the program, says nothing of that, nor does the blinking
// notice of a question: the state has a mark of its own.
func agentTitle(title string) string {
	if strings.HasSuffix(strings.ToLower(title), ".exe") && strings.ContainsAny(title, `/\\`) {
		return ""
	}
	return titleQuestion.ReplaceAllString(title, "")
}

var titleQuestion = regexp.MustCompile(`^\[ [!.] \] Action Required(?: \| |$)`)

// initialOf is the letter a name goes by.
func initialOf(name string) string {
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return string(unicode.ToUpper(r))
		}
	}
	return ""
}

// agentColors are the grounds of the agents' icons that have one of their own.
var agentColors = map[string]s.Color{
	"claude": s.Hex("#d97757"), "codex": s.Hex("#5b6ee8"), "opencode": s.Hex("#4b5563"), "pi": s.Hex("#0f766e"), "gemini": s.Hex("#3b82f6"),
}

// agentIcon marks an agent by its color and letter. They are the app's own
// marks, not the agents' logos.
func agentIcon(kind agents.Kind, size float32) {
	color, ok := agentColors[kind.ID]
	if !ok {
		color = overviewHashColor(kind.Name)
	}
	ui.Row().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), cornerRadius(4), s.Background(color)).Children(func() {
		white := s.TextColor(s.RGBA(255, 255, 255, 1))
		switch kind.ID {
		case "claude":
			ui.Icon(sparkIcon).Style(s.FontSize(size*0.75), white)
		case "codex":
			ui.Icon(promptIcon).Style(s.FontSize(size*0.8), white)
		case "pi":
			ui.Text("π").Style(s.FontSize(size*0.75), s.FontWeight(s.Bold), white)
		default:
			ui.Text(initialOf(kind.Name)).Style(s.FontSize(size*0.62), s.FontWeight(s.Bold), white)
		}
	})
}

// terminalKind is the agent in a shell of this page, empty for none.
func (a *app) terminalKind(session *terminalSessionState) agents.Kind {
	if a.agentKindOf == nil || session == nil {
		return agents.Kind{}
	}
	return a.agentKindOf(session.id)
}

// terminalKindIcon is the icon of what runs in a shell.
func (a *app) terminalKindIcon(session func() *terminalSessionState) {
	ui.DynamicOn(live(func() agents.Kind { return a.terminalKind(session()) }), func(kind agents.Kind) {
		if kind.ID != "" {
			agentIcon(kind, 15)
			return
		}
		ui.Icon(terminalIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
	})
}

// terminalPaneName is the name in a pane's header: the user's own, the agent's,
// or the shell's.
func (a *app) terminalPaneName(session *terminalSessionState) string {
	if kind := a.terminalKind(session); kind.Name != "" && session.name == "" {
		return kind.Name
	}
	return terminalSessionLabel(session)
}

// terminalTabName and terminalTabDetail are what a tab says: with an agent in
// front, what it works on.
func (a *app) terminalTabName(group uint64, session *terminalSessionState) string {
	if kind := a.terminalKind(session); kind.Name != "" && a.term.groupNames[group] == "" {
		if title := agentTitle(terminalReportedTitle(session)); title != "" {
			return title
		}
		return kind.Name
	}
	return a.terminalGroupLabel(group, session)
}

func (a *app) terminalTabDetail(group uint64, session *terminalSessionState) string {
	title := terminalReportedTitle(session)
	if a.terminalKind(session).ID != "" {
		title = agentTitle(title)
	}
	if title != a.terminalTabName(group, session) {
		return title
	}
	return ""
}
