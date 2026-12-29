package app

import (
	"cmp"
	"fmt"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// An agent that starts another one (`lazygitgo agent start`) has it below itself
// in the list of agents. A click shows such a one over the page, without leaving
// what is on it. Both are as in herdr's app.

// agentIndent is how far an agent is set in below the one that started it.
const agentIndent = 18

// agentNode is an agent among those that agents started.
type agentNode struct {
	parent  string // its key, "" for one the user started
	helpers []string
}

// parentOf is the key of the agent that started this one, "" for none that is
// still there.
func (st *terminalsState) parentOf(entry agentEntry) string { return st.agentTree()[entry.key].parent }

// agentTree says which agent has started which, by their keys. It is nil while
// none has.
func (st *terminalsState) agentTree() map[string]agentNode {
	started := false
	for _, info := range st.running {
		started = started || info.Parent != ""
	}
	if !started {
		return nil
	}
	entries := st.agentEntries()
	keys := make(map[string]string, len(entries)) // by the shell
	for _, entry := range entries {
		if entry.ref.ID != "" {
			keys[entry.ref.ID] = entry.key
		}
	}
	tree := make(map[string]agentNode, len(entries))
	for _, entry := range entries {
		info, ok := st.infoOf(entry.ref)
		// What was noted of an agent does not hold for the next in its shell.
		if !ok || info.Parent == "" || info.NamePID != entry.run.PID {
			continue
		}
		parent := keys[info.Parent]
		for at := parent; at != "" && parent != ""; at = tree[at].parent {
			if at == entry.key {
				parent = "" // each started the other: one of them comes first
			}
		}
		if parent == "" {
			continue
		}
		node := tree[entry.key]
		node.parent = parent
		tree[entry.key] = node
		if st.pinned(entry) {
			continue // it is at the top instead
		}
		above := tree[parent]
		above.helpers = append(above.helpers, entry.key)
		tree[parent] = above
	}
	return tree
}

func (st *terminalsState) agentDepth(key string) int {
	tree, depth := st.agentTree(), 0
	for at := key; tree[at].parent != "" && !st.pinnedKey(at); at = tree[at].parent {
		depth++
	}
	return depth
}

func helpersFold(key string) string { return "helpers:" + key }

// shownHelpers are the agents below one, in the order of the rows, without
// those that are folded away.
func (st *terminalsState) shownHelpers(tree map[string]agentNode, key string) []string {
	if st.folded[helpersFold(key)] {
		return nil
	}
	var rows []string
	for _, helper := range tree[key].helpers {
		rows = append(append(rows, helper), st.shownHelpers(tree, helper)...)
	}
	return rows
}

// helpersMark is the most pressing mark of the agents below one. That one of them
// is done is no news: the agent that started it goes on from there.
func (st *terminalsState) helpersMark(tree map[string]agentNode, key string) agentMark {
	mark := markNone
	for _, helper := range tree[key].helpers {
		entry, _ := st.agentEntry(helper)
		own := st.status[entry.pid].mark()
		if own == markDone {
			own = markIdle
		}
		mark = max(mark, own, st.helpersMark(tree, helper))
	}
	return mark
}

// helpersBelow counts the agents below one, those of its own among them too.
func (st *terminalsState) helpersBelow(tree map[string]agentNode, key string) int {
	count := len(tree[key].helpers)
	for _, helper := range tree[key].helpers {
		count += st.helpersBelow(tree, helper)
	}
	return count
}

// subAgentName is what the agent that started this one called it.
func (st *terminalsState) subAgentName(entry agentEntry) string {
	if info, ok := st.infoOf(entry.ref); ok && info.Parent != "" && info.NamePID == entry.run.PID {
		return info.Name
	}
	return ""
}

// agentLabel is the name an agent goes by in the list.
func (st *terminalsState) agentLabel(entry agentEntry) string {
	return cmp.Or(st.subAgentName(entry), agentTitle(entry.title), entry.run.Name, entry.where)
}

// subAgentsToggle folds the agents below one. Folded, it has their number, in the
// color of the most pressing of them.
func (a *app) subAgentsToggle(st *terminalsState, key string) {
	count := func() int { return len(st.agentTree()[key].helpers) }
	ui.Show(liveBool(func() bool { return count() > 0 }), func() {
		toggle := navButtonBase().Style(s.Align(s.Center), s.Gap(3), s.Padding(2, 3), s.NoShrink(true), cornerRadius(4), s.Hover(s.Background(s.Palette.SurfaceHover))).
			Label(live(func() string {
				entry, _ := st.agentEntry(key)
				if st.folded[helpersFold(key)] {
					return trf("Show the sub-agents of %s", st.agentLabel(entry))
				}
				return trf("Hide the sub-agents of %s", st.agentLabel(entry))
			})).
			OnClick(handler(func() {
				if st.folded == nil {
					st.folded = map[string]bool{}
				}
				st.folded[helpersFold(key)] = !st.folded[helpersFold(key)]
			}))
		toggle.Children(func() {
			type face struct {
				folded bool
				mark   agentMark
			}
			ui.DynamicOn(live(func() face { return face{st.folded[helpersFold(key)], st.helpersMark(st.agentTree(), key)} }), func(shown face) {
				if !shown.folded {
					ui.Icon(chevronDownIcon).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					return
				}
				ui.Icon(chevronRightIcon).Style(s.FontSize(11), s.TextColor(shown.mark.color()))
				ui.Text(live(func() string { return strconvCount(st.helpersBelow(st.agentTree(), key)) })).Style(smallText(1), s.TextColor(shown.mark.color()))
			})
		})
	})
}

// ---- Peek ---------------------------------------------------------------

// terminalPeek is a shell shown over the page.
type terminalPeek struct {
	key string
	app *app
	id  uint64
}

// openAgent is a click on an agent: one that another agent started shows over the
// page, unless it is on the page already.
func (st *terminalsState) openAgent(key string) {
	entry, ok := st.agentEntry(key)
	if !ok || st.parentOf(entry) == "" || st.onPage(entry) || !st.startPeek(entry) {
		st.showAgent(key)
	}
}

// onPage says the shell is among those that the page shows now.
func (st *terminalsState) onPage(entry agentEntry) bool {
	if entry.tab == nil || entry.tab != st.target || st.card.hidesTerminals() {
		return false
	}
	_, session := entry.tab.app.terminalSessionByID(entry.session)
	return session != nil && session.groupID == entry.tab.app.activeTerminalGroup()
}

func (st *terminalsState) startPeek(entry agentEntry) bool {
	if entry.tab == nil {
		// Its repository is not open: this connects to its shells.
		if st.shell.loadTerminals(entry.terminals) == nil {
			return false
		}
		key := entry.key
		if entry, _ = st.shellEntry(key); entry.tab == nil {
			return false
		}
	}
	st.endPeek()
	target := entry.tab.app
	st.shell.pushSettings(target)
	st.peek = terminalPeek{key: entry.key, app: target, id: entry.session}
	target.term.peeked = entry.session
	return true
}

func (st *terminalsState) endPeek() {
	if st.peek.app != nil {
		st.peek.app.term.peeked = 0
	}
	st.peek = terminalPeek{}
}

// peeking says a shell is shown over the page. One that has ended is not.
func (st *terminalsState) peeking() bool {
	if st.peek.app == nil {
		return false
	}
	_, session := st.peek.app.terminalSessionByID(st.peek.id)
	return session != nil && session.ended == "" && session.err == ""
}

func (st *terminalsState) peeksAt(entry agentEntry) bool {
	return st.peeking() && entry.tab != nil && entry.tab.app == st.peek.app && entry.session == st.peek.id
}

func (a *app) terminalsPeekModal(st *terminalsState) {
	modalOverlay(st.peeking, func() {
		// A terminal named in the one on show may take its place.
		ui.DynamicOn(live(func() string { return st.peek.key }), func(string) { a.terminalsPeekPanel(st) })
	})
}

func (a *app) terminalsPeekPanel(st *terminalsState) {
	peek, window := st.peek, ui.Current()
	if peek.app == nil {
		return
	}
	shown := peek.app
	shown.attachUI()
	shown.keyWindow = window
	entry := func() agentEntry { found, _ := st.shellEntry(peek.key); return found }
	back := modalBackdrop()
	modalEnter(back)
	back.Children(func() {
		title := "Terminal"
		if st.parentOf(entry()) != "" {
			title = "Sub-agent"
		}
		panel := ui.Column().Role(ui.RoleDialog).Label(tr(title))
		panel.Style(s.Width(s.Percent(80)), s.Height(s.Percent(82)), s.Padding(8), s.Gap(6), s.Background(s.Palette.Background),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Overflow(s.Clip), s.Shadow(s.BoxShadow{Y: 24, Blur: 64, Color: s.RGBA(0, 0, 0, 0.3)}),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 10)) }))
		panel.OnPressOutside(handler(st.endPeek))
		panel.Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(2, 4, 2, 8), s.NoShrink(true)).Children(func() {
				ui.DynamicOn(live(func() agents.Kind { return entry().run.Kind }), func(kind agents.Kind) {
					if kind.ID != "" {
						agentIcon(kind, 18)
					}
				})
				ui.Text(live(func() string { return st.agentLabel(entry()) })).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.MinWidth(0))
				agentBadge(func() agentMark { return st.status[entry().pid].mark() })
				ui.Text(live(func() string {
					if parent, ok := st.agentEntry(st.parentOf(entry())); ok {
						return trf("Started by %s", st.agentLabel(parent))
					}
					return ""
				})).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
				navButton(tr("Go to its terminal")).OnClick(handler(func() { st.showAgent(peek.key) }))
				// Escape is the agent's, which stops at it.
				iconButton("Close the preview of the terminal", "Close the preview of the terminal", closeIcon, nil, st.endPeek)
			})
			ui.DynamicOn(live(func() bool {
				_, session := shown.terminalSessionByID(peek.id)
				return session != nil && session.pane != nil
			}), func(ready bool) {
				_, session := shown.terminalSessionByID(peek.id)
				if !ready || session == nil {
					loadingPane("Starting the shell", "Starting the shell…")
					return
				}
				ui.Box().Label(fmt.Sprintf("%s %d", tr(title), peek.id)).Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), shown.terminalGround()).
					Children(func() { shown.mountTerminal(peek.id, session.pane) })
			})
		})
	})
}
