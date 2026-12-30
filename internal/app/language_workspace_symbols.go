package app

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	workspaceSymbolMethod = "workspace/symbol"
	workspaceSymbolDelay  = 150 * time.Millisecond
	workspaceSymbolLimit  = 500
)

// scheduleWorkspaceSymbols waits for a pause in the typing.
var scheduleWorkspaceSymbols = func(delay time.Duration, run func()) { safeAfterFunc(delay, run) }

// workspaceSymbol is a symbol of any file that a language server knows.
type workspaceSymbol struct {
	Name      string                 `json:"name"`
	Container string                 `json:"containerName"`
	Kind      int                    `json:"kind"`
	Location  languageServerLocation `json:"location"`
	label     string                 // its file and line
	inside    bool                   // in the workspace, not in a library
}

// workspaceSymbolsState is the search for a symbol of the whole workspace.
type workspaceSymbolsState struct {
	query    string
	answered string // the query that shown is about
	shown    []workspaceSymbol
	pending  int
	failed   string
	sequence uint64
	selected int
	list     listState
}

func (a *app) openWorkspaceSymbols() {
	if a.snapshot.Root == "" {
		return
	}
	a.closeCodeLanguageDialog()
	sequence := a.code.workspaceSymbols.sequence + 1
	a.code.workspaceSymbols = workspaceSymbolsState{sequence: sequence}
	a.code.languageDialog = codeLanguageDialogWorkspaceSymbols
}

func (a *app) setWorkspaceSymbolQuery(query string) {
	state := &a.code.workspaceSymbols
	if query == state.query {
		return
	}
	state.query = query
	state.sequence++
	state.failed = ""
	query = strings.TrimSpace(query)
	if query == "" {
		state.shown, state.answered, state.pending = nil, "", 0
		return
	}
	// The rows of the last query stay until the new ones come.
	state.pending = 1
	sequence := state.sequence
	scheduleWorkspaceSymbols(workspaceSymbolDelay, func() {
		a.updateChanged(func() bool {
			if state.sequence != sequence || a.code.languageDialog != codeLanguageDialogWorkspaceSymbols {
				return false
			}
			a.searchWorkspaceSymbols(query)
			return true
		})
	})
}

// searchWorkspaceSymbols asks every running server that can.
func (a *app) searchWorkspaceSymbols(query string) {
	state := &a.code.workspaceSymbols
	sequence := state.sequence
	running := a.languageServerConnections()
	connections := slices.DeleteFunc(slices.Clone(running), func(connection languageServerConnection) bool {
		return !languageServerConnectionSupports(connection, workspaceSymbolMethod)
	})
	state.pending = len(connections)
	if len(connections) == 0 {
		state.shown, state.answered = nil, query
		state.failed = tr("Open a source file first, so that its language server starts")
		if len(running) > 0 {
			state.failed = tr("The running language servers cannot search the workspace")
		}
		return
	}
	var found []workspaceSymbol
	root := a.snapshot.Root
	for _, connection := range connections {
		a.syncLanguageServerConnection(connection)
		connection.Request(workspaceSymbolMethod, map[string]any{"query": query}, func(raw json.RawMessage, err error) {
			a.updateChanged(func() bool {
				if state.sequence != sequence || a.code.languageDialog != codeLanguageDialogWorkspaceSymbols {
					return false
				}
				state.pending--
				if err != nil {
					state.failed = safeError(err)
				} else {
					found = append(found, parseWorkspaceSymbols(root, raw)...)
				}
				if len(found) > 0 || state.pending == 0 {
					state.shown, state.answered = rankWorkspaceSymbols(found, query), query
					state.selected = 0
					state.list.ScrollIntoView(0)
				}
				return true
			})
		})
	}
}

func parseWorkspaceSymbols(root string, raw json.RawMessage) []workspaceSymbol {
	var symbols []workspaceSymbol
	if json.Unmarshal(raw, &symbols) != nil {
		return nil
	}
	kept := symbols[:0]
	for _, symbol := range symbols {
		name, ok := languageServerFilePath(symbol.Location.URI)
		if !ok || symbol.Name == "" {
			continue
		}
		if path, inside := languageServerPathWithinRepository(root, name); inside {
			name, symbol.inside = path, true
		}
		symbol.label = fmt.Sprintf("%s:%d", name, symbol.Location.Range.Start.Line+1)
		kept = append(kept, symbol)
	}
	return kept
}

// workspaceSymbolLastName is what the symbol itself is called: gopls may name
// it with its package, as fmt.Println.
func workspaceSymbolLastName(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	return name[strings.LastIndexAny(name, ".:/#")+1:]
}

// rankWorkspaceSymbols puts the closest names first, the workspace's before
// those of libraries as close, and otherwise keeps the order of the servers.
func rankWorkspaceSymbols(found []workspaceSymbol, query string) []workspaceSymbol {
	wanted := workspaceSymbolLastName(query)
	rank := func(symbol workspaceSymbol) int {
		score, name := 6, workspaceSymbolLastName(symbol.Name)
		switch {
		case name == wanted:
			score = 0
		case strings.HasPrefix(name, wanted):
			score = 2
		case strings.Contains(name, wanted):
			score = 4
		}
		if !symbol.inside {
			score++
		}
		return score
	}
	type identity struct{ name, label string }
	seen := make(map[identity]bool, len(found))
	ranked := make([]workspaceSymbol, 0, len(found))
	for _, symbol := range found {
		id := identity{symbol.Name, symbol.label}
		if !seen[id] {
			seen[id] = true
			ranked = append(ranked, symbol)
		}
	}
	slices.SortStableFunc(ranked, func(x, y workspaceSymbol) int { return rank(x) - rank(y) })
	return ranked[:min(len(ranked), workspaceSymbolLimit)]
}

func (a *app) openWorkspaceSymbol(symbol workspaceSymbol) {
	if a.workspaceTab != sectionCode {
		a.setWorkspaceTab(sectionCode)
	}
	a.openLanguageReference(symbol.Location)
}

// languageNavigationPanel is the dialog the workspace symbols and the call
// hierarchy share.
func (a *app) languageNavigationPanel(title string, subtitle func() string, body func()) {
	dismiss := handler(a.closeCodeLanguageDialog)
	muted := s.TextColor(s.Palette.TextMuted)
	back := modalBackdrop()
	modalEnter(back)
	a.registerTerminalModalShortcuts(back)
	back.OverlayShortcut(0, ui.KeyEscape, dismiss)
	back.Children(func() {
		panel := ui.Column().Role(ui.RoleDialog).Label(tr(title)).Style(s.Width(660), s.MaxWidth(s.Percent(92)),
			s.MaxHeight(s.Percent(88)), s.Padding(18), s.Gap(12), s.Background(s.Palette.Background), s.Overflow(s.Clip),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 5)) }))
		panel.OnPressOutside(safeEvent0(dismiss))
		panel.Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Icon(fileBracesIcon).Style(s.FontSize(17), muted)
				ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Text(tr(title)).Style(s.FontSize(18), s.FontWeight(s.Bold))
					ui.Text(live(subtitle)).Style(muted, smallText(1), s.SingleLine(true), s.Ellipsis("…"))
				})
				iconButton("Close language action", "Escape", closeIcon, nil, a.closeCodeLanguageDialog)
			})
			body()
		})
	})
}

// languageNavigationListHeight shows up to ten rows, fewer in a low window.
func languageNavigationListHeight(rows int) float32 {
	height := float32(min(max(rows, 1), languageSymbolMaxRows)) * languageSymbolRowHeight
	if available := ui.Untrack(ui.Current().Size().Get).Height; available > 0 {
		height = min(height, max(languageSymbolRowHeight*2, available-260))
	}
	return height
}

func (a *app) workspaceSymbolDialogView() {
	state := &a.code.workspaceSymbols
	muted := s.TextColor(s.Palette.TextMuted)
	a.languageNavigationPanel("Workspace Symbols", func() string { return tr("Functions, types and other symbols of every file") }, func() {
		input := searchField(bindFunc(func() string { return state.query }, a.setWorkspaceSymbolQuery))
		input.Placeholder(tr("Search workspace symbols"))
		input.OnTextKey(safeEventBool(func(key ui.TextKey) bool {
			enter := key.Key == ui.KeyEnter && key.Mods == 0
			if (key.Key != ui.KeyDown && !enter) || len(state.shown) == 0 {
				return false
			}
			if enter {
				// Rows of an earlier query are not what Enter is for.
				if state.answered == strings.TrimSpace(state.query) {
					a.openWorkspaceSymbol(state.shown[min(max(state.selected, 0), len(state.shown)-1)])
				}
			} else {
				state.list.Focus()
			}
			redraw()
			return true
		}))
		recordedField(input.Element).Label(tr("Search workspace symbols")).AutoFocus().Style(s.Width(s.Fill))
		type shape struct {
			rows            int
			loading, asking bool
			failed          string
		}
		ui.DynamicOn(live(func() shape {
			if rows := len(state.shown); rows > 0 {
				return shape{rows: min(rows, languageSymbolMaxRows)}
			}
			return shape{loading: state.pending > 0, asking: strings.TrimSpace(state.query) != "", failed: state.failed}
		}), func(current shape) {
			if current.rows > 0 {
				a.workspaceSymbolList(current.rows)
				return
			}
			ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(24)).Children(func() {
				switch {
				case current.loading:
					ui.Spinner().Label(tr("Searching…"))
				case current.failed != "":
					ui.Text(current.failed).Style(muted, s.TextAlign(s.Center))
				case current.asking:
					ui.Text(tr("No matching symbols")).Style(muted)
				default:
					ui.Text(tr("Type part of a name")).Style(muted)
				}
			})
		})
	})
}

func (a *app) workspaceSymbolList(rows int) {
	state := &a.code.workspaceSymbols
	state.list.Selected = &state.selected
	state.list.Label = func(index int) string {
		if index < 0 || index >= len(state.shown) {
			return ""
		}
		return trf("Go to %s, %s", state.shown[index].Name, state.shown[index].label)
	}
	list := appList(&state.list, func() []workspaceSymbol { return state.shown },
		func(symbol workspaceSymbol) workspaceSymbol { return symbol },
		func(symbol workspaceSymbol, row ui.ListRow) {
			ui.Row().Style(s.Width(s.Fill), s.Height(languageSymbolRowHeight-2), s.Align(s.Center), s.Padding(0, 8)).Children(func() {
				languageNavigationRow(row, symbol.Kind, symbol.Name, symbol.Container, symbol.label)
			})
		})
	list.OnActivate(safeEvent(func(symbol workspaceSymbol) {
		handler(func() { a.openWorkspaceSymbol(symbol) })()
	}))
	list.Element.Style(s.Width(s.Fill), s.Height(languageNavigationListHeight(rows))).Label(tr("Workspace Symbols"))
}

// languageNavigationRow is a symbol of any file: what it is, its name, what it
// is in and where.
func languageNavigationRow(row ui.ListRow, kind int, name, container, place string) {
	symbol := languageServerDocumentSymbol{Kind: kind}
	theme := ui.Untrack(ui.Current().Theme)
	ink := func(plain s.Color) s.Attr {
		return s.Dynamic(func() s.Attr {
			if row.Selected() {
				return s.TextColor(s.Palette.AccentText)
			}
			return s.TextColor(plain)
		})
	}
	ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(7)).Children(func() {
		ui.Text(languageSymbolGlyph(symbol)).Style(s.Width(16), s.TextAlign(s.Center), smallText(1), s.FontWeight(s.Bold), s.TextColor(languageSymbolColor(symbol)))
		ui.Text(name).Style(s.MaxWidth(s.Percent(50)), s.SingleLine(true), s.Ellipsis("…"), ink(theme.Text)).Tooltip(name)
		ui.Text(container).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"), smallText(1), ink(theme.TextMuted))
		short := place
		if filepath.IsAbs(place) {
			short = filepath.Join("…", filepath.Base(filepath.Dir(place)), filepath.Base(place))
		}
		ui.Text(short).Style(s.MaxWidth(s.Percent(45)), s.SingleLine(true), s.Ellipsis("…"), smallText(1), ink(theme.TextMuted)).Tooltip(place)
	})
}
