package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const languageCallsMethod = "textDocument/prepareCallHierarchy"

// languageCallsTimeout is for a server that reads the whole workspace first.
const languageCallsTimeout = 30 * time.Second

type languageCallItem struct {
	Name           string              `json:"name"`
	Kind           int                 `json:"kind"`
	Detail         string              `json:"detail"`
	URI            string              `json:"uri"`
	SelectionRange languageServerRange `json:"selectionRange"`
}

// languageCallNode is a function in the tree. Those that call it, or that it
// calls, are asked for once it is unfolded, so a recursion has no end to reach.
type languageCallNode struct {
	raw      json.RawMessage // the item as the server sent it, to ask with
	item     languageCallItem
	place    languageServerLocation // where choosing it goes
	label    string
	sites    int // how many times it calls, or is called
	depth    int
	children []*languageCallNode
	expanded bool
	loading  bool
	loaded   bool
}

type languageCallsState struct {
	server   documentLanguageServer
	roots    []*languageCallNode
	outgoing bool
	loading  bool
	sequence uint64
	selected int
	list     listState
}

func newLanguageCallNode(root string, raw json.RawMessage, depth int) (*languageCallNode, bool) {
	node := &languageCallNode{raw: raw, depth: depth}
	if json.Unmarshal(raw, &node.item) != nil || node.item.URI == "" {
		return nil, false
	}
	node.place = languageServerLocation{URI: node.item.URI, Range: node.item.SelectionRange}
	node.label = languageServerLocationLabel(root, node.place)
	return node, true
}

// visible are the rows of the tree as it is unfolded.
func (c *languageCallsState) visible() []*languageCallNode {
	var rows []*languageCallNode
	var add func([]*languageCallNode)
	add = func(nodes []*languageCallNode) {
		for _, node := range nodes {
			rows = append(rows, node)
			if node.expanded {
				add(node.children)
			}
		}
	}
	add(c.roots)
	return rows
}

// keepSelected makes change and keeps the chosen function chosen, or its
// closest one still shown.
func (c *languageCallsState) keepSelected(change func()) {
	before, at := c.visible(), c.selected
	change()
	after := c.visible()
	for at = min(at, len(before)-1); at >= 0; at-- {
		if now := slices.Index(after, before[at]); now >= 0 {
			c.selected = now
			return
		}
	}
	c.selected = 0
}

func (a *app) openLanguageCalls(document *codeDocument) {
	server, params, ok := a.languageServerForCaret(document, languageCallsMethod)
	if !ok {
		return
	}
	a.closeCodeLanguageDialog()
	state := &a.code.languageCalls
	*state = languageCallsState{server: server, loading: true, sequence: state.sequence + 1}
	sequence := state.sequence
	a.code.languageDialog = codeLanguageDialogCalls
	a.code.languageDocument = document
	requestLanguageServerWithin(server.connection, languageCallsTimeout, languageCallsMethod, params, func(raw json.RawMessage, err error) {
		a.updateChanged(func() bool {
			if state.sequence != sequence {
				return false
			}
			state.loading = false
			if err != nil {
				a.code.languageError = safeError(err)
				return true
			}
			var items []json.RawMessage
			if languageServerJSONPresent(raw) && json.Unmarshal(raw, &items) != nil {
				a.code.languageError = tr("The language server could not answer")
				return true
			}
			for _, item := range items {
				if node, ok := newLanguageCallNode(a.snapshot.Root, item, 0); ok {
					state.roots = append(state.roots, node)
				}
			}
			for _, node := range state.roots {
				a.expandLanguageCall(node, true)
			}
			return true
		})
	})
}

// setLanguageCallDirection shows the callers of the function or what it calls.
func (a *app) setLanguageCallDirection(outgoing bool) {
	state := &a.code.languageCalls
	if state.outgoing == outgoing {
		return
	}
	state.outgoing = outgoing
	state.sequence++
	state.selected = 0
	a.code.languageError = ""
	if state.loading {
		// The function itself has not come: its answer is dropped by the new
		// sequence, so ask again.
		if document := a.code.languageDocument; document != nil {
			a.openLanguageCalls(document)
			a.code.languageCalls.outgoing = outgoing
		}
		return
	}
	for i, node := range state.roots {
		fresh, _ := newLanguageCallNode(a.snapshot.Root, node.raw, 0)
		state.roots[i] = fresh
		a.expandLanguageCall(fresh, true)
	}
}

func (a *app) expandLanguageCall(node *languageCallNode, expanded bool) {
	state := &a.code.languageCalls
	if node.expanded == expanded || (expanded && node.loaded && len(node.children) == 0) {
		return
	}
	state.keepSelected(func() { node.expanded = expanded })
	if !expanded || node.loaded || node.loading {
		return
	}
	if !state.server.valid() {
		node.expanded = false
		a.code.languageError = safeError(errLanguageServerNotRunning)
		return
	}
	node.loading = true
	a.code.languageError = ""
	sequence, outgoing := state.sequence, state.outgoing
	method := "callHierarchy/incomingCalls"
	if outgoing {
		method = "callHierarchy/outgoingCalls"
	}
	requestLanguageServerWithin(state.server.connection, languageCallsTimeout, method, map[string]any{"item": node.raw}, func(raw json.RawMessage, err error) {
		a.updateChanged(func() bool {
			if state.sequence != sequence {
				return false
			}
			node.loading = false
			if err != nil {
				// Folded again, so that unfolding it asks once more.
				state.keepSelected(func() { node.expanded = false })
				a.code.languageError = safeError(err)
				return true
			}
			node.loaded = true
			state.keepSelected(func() { node.children = parseLanguageCalls(a.snapshot.Root, raw, outgoing, node.depth+1) })
			return true
		})
	})
}

// parseLanguageCalls reads the callers of a function, which go to where they
// call it, or the functions it calls, which go to where they are defined.
func parseLanguageCalls(root string, raw json.RawMessage, outgoing bool, depth int) []*languageCallNode {
	var calls []struct {
		From  json.RawMessage       `json:"from"`
		To    json.RawMessage       `json:"to"`
		Sites []languageServerRange `json:"fromRanges"`
	}
	if json.Unmarshal(raw, &calls) != nil {
		return nil
	}
	var nodes []*languageCallNode
	for _, call := range calls {
		item := call.From
		if outgoing {
			item = call.To
		}
		node, ok := newLanguageCallNode(root, item, depth)
		if !ok {
			continue
		}
		node.sites = len(call.Sites)
		if !outgoing && len(call.Sites) > 0 {
			node.place.Range = call.Sites[0]
			node.label = languageServerLocationLabel(root, node.place)
		}
		nodes = append(nodes, node)
	}
	return nodes
}

func (a *app) languageCallsDialogView() {
	state := &a.code.languageCalls
	muted := s.TextColor(s.Palette.TextMuted)
	a.languageNavigationPanel("Call Hierarchy", func() string {
		if len(state.roots) == 0 {
			return tr("Who calls a function, and what it calls")
		}
		return state.roots[0].item.Name
	}, func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			for _, choice := range []struct {
				label    string
				outgoing bool
			}{{"Callers", false}, {"Calls made", true}} {
				active := live(func() bool { return state.outgoing == choice.outgoing })
				button := navButton(tr(choice.label)).Checked(active)
				button.Style(s.Dynamic(func() s.Attr {
					if active() {
						return s.Of(s.BorderColor(s.Palette.Accent), s.TextColor(s.Palette.Accent))
					}
					return s.Of()
				}))
				button.OnClick(handler(func() { a.setLanguageCallDirection(choice.outgoing) }))
			}
		})
		type shape struct {
			rows    int
			loading bool
			alone   bool
			failed  string
		}
		ui.DynamicOn(live(func() shape {
			rows := state.visible()
			return shape{
				rows: min(len(rows), languageSymbolMaxRows), loading: state.loading, failed: a.code.languageError,
				alone: len(rows) == 1 && rows[0].loaded && len(rows[0].children) == 0,
			}
		}), func(current shape) {
			switch {
			case current.rows > 0:
				a.languageCallList(current.rows)
			case current.loading:
				ui.Spinner().Label(tr("Loading…"))
			case current.failed == "":
				ui.Text(tr("No function at the cursor")).Style(muted)
			}
			if current.alone {
				message := "No callers found"
				if ui.Untrack(func() bool { return state.outgoing }) {
					message = "It calls nothing"
				}
				ui.Text(tr(message)).Style(muted)
			}
			if current.failed != "" {
				ui.Text(current.failed).Style(s.TextColor(s.Palette.Danger))
			}
		})
	})
}

func (a *app) languageCallList(rows int) {
	state := &a.code.languageCalls
	state.list.KeepPlace = true
	state.list.Selected = &state.selected
	state.list.Label = func(index int) string {
		if rows := state.visible(); index >= 0 && index < len(rows) {
			return trf("Go to %s, %s", rows[index].item.Name, rows[index].label)
		}
		return ""
	}
	type entry struct {
		node                      *languageCallNode
		expanded, loading, childy bool
	}
	list := appList(&state.list, func() []entry {
		nodes := state.visible()
		out := make([]entry, len(nodes))
		for i, node := range nodes {
			out[i] = entry{node, node.expanded, node.loading, !node.loaded || len(node.children) > 0}
		}
		return out
	}, func(e entry) entry { return e }, func(e entry, row ui.ListRow) {
		node := e.node
		ui.Row().Style(s.Width(s.Fill), s.Height(languageSymbolRowHeight-2), s.Align(s.Center), s.Gap(2),
			s.Padding(0, 8, 0, float32(4+min(node.depth, 20)*16))).Children(func() {
			switch {
			case e.loading:
				ui.Box().Style(s.Width(20), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Spinner() })
			case e.childy:
				icon, action := chevronRightIcon, "Expand %s"
				if e.expanded {
					icon, action = chevronDownIcon, "Collapse %s"
				}
				button := navButtonBase().Style(s.Width(20), s.Height(languageSymbolRowHeight-2)).Label(trf(action, node.item.Name))
				button.Children(func() { ui.Icon(icon).Style(s.FontSize(12)) })
				button.OnClick(handler(func() { a.expandLanguageCall(node, !node.expanded) }))
			default:
				ui.Box().Style(s.Width(20))
			}
			name := node.item.Name
			if node.sites > 1 {
				name = fmt.Sprintf("%s ×%d", name, node.sites)
			}
			languageNavigationRow(row, node.item.Kind, name, node.item.Detail, node.label)
		})
	})
	list.OnActivate(safeEvent(func(e entry) {
		handler(func() { a.openLanguageReference(e.node.place) })()
	}))
	list.Element.OnKey(safeEventBool(func(key ui.KeyEvent) bool {
		nodes := state.visible()
		if key.Mods != 0 || state.selected < 0 || state.selected >= len(nodes) || (key.Key != ui.KeyRight && key.Key != ui.KeyLeft) {
			return false
		}
		node := nodes[state.selected]
		if key.Key == ui.KeyLeft && !node.expanded {
			// To the function it is under, as in a file tree.
			for i := state.selected - 1; i >= 0; i-- {
				if nodes[i].depth < node.depth {
					state.selected = i
					break
				}
			}
		} else {
			a.expandLanguageCall(node, key.Key == ui.KeyRight)
		}
		redraw()
		return true
	}))
	list.Element.Style(s.Width(s.Fill), s.Height(languageNavigationListHeight(rows))).Label(tr("Call Hierarchy")).AutoFocus()
}
