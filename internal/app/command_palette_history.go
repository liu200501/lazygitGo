package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type paletteHistoryEntry struct {
	ID        uint64                         `json:"id"`
	Kind      string                         `json:"kind"`
	Text      string                         `json:"text"`
	Query     string                         `json:"query,omitempty"`
	Action    int                            `json:"action,omitempty"`
	Commit    *repository.Commit             `json:"commit,omitempty"`
	Command   commandID                      `json:"command,omitempty"`
	CodeQuery *repository.HistoryChangeQuery `json:"codeQuery,omitempty"`
	// Lines is the file and lines of a line history, and the branch it followed.
	Lines     *paletteLineQuery `json:"lines,omitempty"`
	Workspace string            `json:"workspace,omitempty"`
	At        time.Time         `json:"at,omitempty"`
}

// paletteLineQuery is a line history that can be opened again.
type paletteLineQuery struct {
	Path        string `json:"path"`
	First, Last int
	Ref         string `json:"ref,omitempty"`
}

const (
	paletteHistoryLines   = "lines"
	paletteHistorySearch  = "search"
	paletteHistoryCode    = "code"
	paletteHistoryCommand = "command"
	paletteHistoryShell   = "shell"
)

// paletteHistoryLimits are the sizes the Recent list can be kept to. A store
// without a saved limit uses the default.
var paletteHistoryLimits = []int{100, 200, 500, 1000}

const paletteHistoryDefaultLimit = 500

type paletteHistoryStore struct {
	Paused bool `json:"paused"`
	// Limit is how many of the newest entries are kept; zero means the default.
	Limit   int                   `json:"limit,omitempty"`
	Entries []paletteHistoryEntry `json:"entries"`
}

type paletteHistoryState struct {
	paletteHistoryStore
	loaded     bool
	loadFailed bool
	rewrite    bool
	path       string
	nextID     uint64
	open       bool
	filter     string
	// kind narrows the list to one kind of entry, such as the line histories a
	// dialog asked to see; empty shows every kind.
	kind      string
	err       string
	lastQuery string
	multi     bool
	focusList bool
	cursor    int
	selected  map[uint64]bool
	list      listState
}

func (s *shell) loadPaletteHistory(a *app) {
	if a == nil {
		return
	}
	h := &s.palette.history
	dir := a.dataDir()
	if h.loaded {
		return
	}
	h.loaded = true
	if dir != "" {
		h.path = filepath.Join(dir, "command-palette-history.json")
		data, err := os.ReadFile(h.path)
		if err == nil {
			err = h.decode(data)
			if err == nil {
				return
			}
		}
		if !errors.Is(err, os.ErrNotExist) {
			h.loadFailed = true
			h.err = safeError(err)
			return
		}
	}
	h.rewrite = true
	// Older profiles saved recent commands and shell lines without timestamps.
	// Import each list in its original order.
	for _, list := range [][]string{a.settings.ShellHistory, a.settings.RecentCommands} {
		h.nextID += uint64(len(list))
	}
	id := h.nextID
	for _, line := range a.settings.ShellHistory {
		h.Entries = append(h.Entries, paletteHistoryEntry{ID: id, Kind: paletteHistoryShell, Text: line})
		id--
	}
	for _, command := range a.settings.RecentCommands {
		text := command
		for _, spec := range staticCommandSpecs() {
			if spec.ID == commandID(command) {
				text = tr(spec.Label)
				break
			}
		}
		h.Entries = append(h.Entries, paletteHistoryEntry{ID: id, Kind: paletteHistoryCommand, Text: text, Command: commandID(command)})
		id--
	}
	slices.Reverse(h.Entries)
}

// The first JSON record is a snapshot. Subsequent records append one entry
// each so a long history does not have to be rewritten on every search.
func (h *paletteHistoryState) decode(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&h.paletteHistoryStore); err != nil {
		return err
	}
	for _, entry := range h.Entries {
		h.nextID = max(h.nextID, entry.ID)
	}
	for {
		var entry paletteHistoryEntry
		err := decoder.Decode(&entry)
		switch {
		case errors.Is(err, io.EOF):
			return nil
		case errors.Is(err, io.ErrUnexpectedEOF):
			// A crash during an append can leave an incomplete last record.
			h.rewrite = true
			return nil
		case err != nil:
			return err
		}
		h.nextID = max(h.nextID, entry.ID)
		h.Entries = append(h.Entries, entry)
	}
}

func (h *paletteHistoryState) limit() int {
	if h.Limit <= 0 {
		return paletteHistoryDefaultLimit
	}
	return h.Limit
}

// trim drops the oldest entries beyond the limit and reports whether it did.
func (h *paletteHistoryState) trim() bool {
	if extra := len(h.Entries) - h.limit(); extra > 0 {
		h.Entries = slices.Clone(h.Entries[extra:])
		h.rewrite = true
		return true
	}
	return false
}

func (h *paletteHistoryState) save() error {
	if h.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(h.path), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(h.paletteHistoryStore)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(h.path), ".palette-history-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.Write(append(data, '\n'))
	if err := errors.Join(writeErr, tmp.Close()); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), h.path); err != nil {
		return err
	}
	h.rewrite = false
	return nil
}

func (h *paletteHistoryState) appendEntry(entry paletteHistoryEntry) error {
	if h.path == "" {
		return nil
	}
	if h.rewrite {
		return h.save()
	}
	file, err := os.OpenFile(h.path, os.O_WRONLY|os.O_APPEND, 0)
	if errors.Is(err, os.ErrNotExist) {
		return h.save()
	}
	if err != nil {
		h.rewrite = true
		return err
	}
	err = errors.Join(json.NewEncoder(file).Encode(entry), file.Close())
	h.rewrite = err != nil
	return err
}

func (s *shell) recordPaletteHistory(a *app, entry paletteHistoryEntry) {
	s.loadPaletteHistory(a)
	h := &s.palette.history
	if h.Paused || h.loadFailed || entry.Text == "" || a == nil {
		return
	}
	h.nextID++
	entry.ID, entry.At = h.nextID, time.Now()
	entry.Workspace = paletteHistoryWorkspace(a)
	h.Entries = append(h.Entries, entry)
	if h.trim() {
		h.err = safeError(h.save())
		s.syncPaletteHistoryRecents()
		return
	}
	h.err = safeError(h.appendEntry(entry))
}

func (s *shell) rememberPaletteQuery(a *app, query string) {
	query = strings.TrimSpace(query)
	mode, text := commandQueryMode(query)
	if mode == '!' || text == "" || query == s.palette.history.lastQuery {
		return
	}
	if code, ok := parseHistoryChangesPalette(text); mode == '#' && ok {
		// The submitted query is saved from the code-search panel.
		if code.Text != "" {
			s.palette.history.lastQuery = query
		}
		return
	}
	switch strings.ToLower(text) {
	case "by:", "author:", "branch:", "on:":
		return
	}
	s.palette.history.lastQuery = query
	s.recordPaletteHistory(a, paletteHistoryEntry{Kind: paletteHistorySearch, Text: query})
}

// Rebuild the older suggestion and shell recall lists after edits so deleted
// entries do not survive there. Pins are user preferences and stay separate.
func (s *shell) syncPaletteHistoryRecents() {
	h := &s.palette.history
	var commands, shellLines []string
	uses := make(map[commandID]int)
	// The suggestions, the ! recall list and the ranking by use are the active
	// repository's own: another repository's commands are not offered here.
	for _, entry := range s.inThisWorkspace(h.Entries) {
		if entry.Kind == paletteHistoryCommand && entry.Command != "" {
			uses[entry.Command]++
			commands = append(commands, string(entry.Command))
		} else if entry.Kind == paletteHistoryShell {
			shellLines = append(shellLines, entry.Text)
		}
	}
	s.palette.recent = s.palette.recent[:0]
	// Entries are appended chronologically. The imported legacy entries are
	// reversed once by the loader.
	slices.Reverse(commands)
	slices.Reverse(shellLines)
	for _, id := range normalizeCommandList(commands, 20) {
		s.palette.recent = append(s.palette.recent, commandID(id))
	}
	s.palette.shellHistory = normalizeCommandList(shellLines, 50)
	s.palette.uses = uses
	s.trimCommandUses()
}

func (s *shell) deletePaletteHistory(clearAll bool) {
	h := &s.palette.history
	if h.loadFailed {
		return
	}
	before := h.Entries
	if clearAll {
		// Clearing empties what this repository shows; another repository's
		// history is its own and stays.
		h.Entries = slices.DeleteFunc(slices.Clone(before), func(entry paletteHistoryEntry) bool {
			return len(s.inThisWorkspace([]paletteHistoryEntry{entry})) == 1
		})
	} else {
		h.Entries = slices.DeleteFunc(slices.Clone(before), func(entry paletteHistoryEntry) bool { return h.selected[entry.ID] })
	}
	if err := h.save(); err != nil {
		h.Entries = before
		h.err = safeError(err)
		return
	}
	h.err, h.multi, h.selected = "", false, nil
	s.syncPaletteHistoryRecents()
	s.savePaletteState()
}

// confirmClearPaletteHistory asks, in a dialog over the palette, before the
// history is emptied. The palette stays open behind it.
func (s *shell) confirmClearPaletteHistory() {
	a := s.activeApp()
	if a == nil {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Clear history",
		message:      "Clear all command palette history?",
		confirmLabel: "Clear",
		destructive:  true,
		run:          func() { s.deletePaletteHistory(true) },
	})
}

func (s *shell) togglePaletteHistory(open bool) {
	h := &s.palette.history
	h.open, h.multi, h.selected, h.kind = open, false, nil, ""
	if open {
		h.filter, h.cursor, h.focusList = "", 0, true
		h.list.ScrollTo(0, st.Start)
		s.rememberPaletteQuery(s.activeApp(), s.palette.query)
	} else {
		s.palette.revealSelection = true
	}
}

func (s *shell) paletteHistoryView() {
	h := &s.palette.history
	ui.Row().Style(st.Gap(8), st.Align(st.Center), st.Wrap(true)).Children(func() {
		input := searchField(bind(&h.filter)).Placeholder(tr("Find in history"))
		field := recordedField(input.Element)
		field.Label(tr("Find in history")).Style(st.Grow(1), st.MinWidth(100))
		field.OnShortcut(0, ui.KeyDown, handler(func() {
			h.focusList = true
			h.cursor = 0
		}))
	})
	ui.Show(liveBool(func() bool { return h.kind != "" }), func() {
		ui.Row().Style(st.Align(st.Center), st.Gap(8)).Children(func() {
			ui.Icon(historyIcon).Style(st.FontSize(14), st.TextColor(st.Palette.TextMuted))
			ui.Text(tr("Showing line histories only")).Style(st.TextColor(st.Palette.TextMuted), st.Grow(1))
			dialogSecondaryButton(tr("Show everything")).OnClick(handler(func() { h.kind = "" }))
		})
	})
	ui.DynamicOn(live(func() bool { return h.multi }), s.paletteHistoryToolbar)
	ui.Show(liveBool(func() bool { return h.err != "" }), func() {
		ui.Text(live(func() string { return h.err })).Style(st.TextColor(st.Palette.Danger))
	})
	ui.Divider()
	ui.DynamicOn(live(func() bool { return len(s.visibleHistory()) == 0 }), func(empty bool) {
		if empty {
			ui.Column().Style(st.Grow(1), st.Align(st.Center), st.Justify(st.Center)).Children(func() {
				ui.Text(tr("No history entries")).Style(st.TextColor(st.Palette.TextMuted))
			})
			return
		}
		s.paletteHistoryList()
	})
}

// paletteHistoryHeader names the view, says whether it is recording and leaves
// it.
func (s *shell) paletteHistoryHeader() {
	h := &s.palette.history
	ui.Row().Style(st.Align(st.Center), st.Gap(10)).Children(func() {
		iconButton("Back to Command Palette", "Back to Command Palette", backIcon, nil, func() { s.togglePaletteHistory(false) })
		ui.Icon(searchIcon).Style(st.FontSize(20), st.TextColor(st.Palette.Accent))
		ui.Column().Style(st.Gap(2), st.Grow(1), st.MinWidth(0)).Children(func() {
			ui.Text(tr("Recent")).Style(st.FontSize(19), st.FontWeight(st.Bold))
		})
		// The badge names what the history is doing now, in the place the
		// workspace badge holds elsewhere, so a click on the switch is answered
		// where the eye already is.
		recording := bindFunc(func() bool { return !h.Paused }, func(on bool) {
			h.Paused = !on
			h.err = safeError(h.save())
		})
		ui.DynamicOn(live(func() bool { return h.Paused }), func(paused bool) {
			status, tip := tr("Recording"), tr("New searches and commands are saved to Recent")
			if paused {
				status, tip = tr("Not recording"), tr("New searches and commands are not saved to Recent")
			}
			pillBadge(status).Tooltip(tip)
		})
		recordedInput(ui.Switch(recording, "")).Label(tr("Record history")).Tooltip(live(func() string {
			if h.Paused {
				return tr("New searches and commands are not saved to Recent")
			}
			return tr("New searches and commands are saved to Recent")
		})).Disabled(liveBool(func() bool { return h.loadFailed }))
		iconButton("Back to Command Palette", "Escape", closeIcon, nil, func() { s.togglePaletteHistory(false) })
	})
}

// paletteHistoryToolbar is the row above the list: the selection's controls
// while entries are being chosen, else the list's.
func (s *shell) paletteHistoryToolbar(multi bool) {
	h := &s.palette.history
	toolbar := ui.Row().Style(st.Align(st.Center), st.Gap(6))
	if multi {
		// The rows' checkboxes sit inside their buttons' padding; start this
		// one at the same edge so the column of boxes lines up.
		toolbar.Style(st.Padding(0, 0, 0, 10))
	}
	toolbar.Children(func() {
		if multi {
			// In selection mode the sort and count give way to the one control
			// that matters first: choose every entry the search leaves showing.
			all := func() bool {
				shown := s.visibleHistory()
				return len(shown) > 0 && !slices.ContainsFunc(shown, func(e paletteHistoryEntry) bool { return !h.selected[e.ID] })
			}
			// The same checkbox the rows wear, so one box above the list
			// chooses every row the search leaves showing.
			checked := bindFunc(all, func(on bool) {
				if !on {
					for _, entry := range s.visibleHistory() {
						delete(h.selected, entry.ID)
					}
					return
				}
				if h.selected == nil {
					h.selected = map[uint64]bool{}
				}
				for _, entry := range s.visibleHistory() {
					h.selected[entry.ID] = true
				}
			})
			recordedInput(ui.Checkbox(checked, "")).Label(live(func() string {
				if all() {
					return tr("Deselect all")
				}
				return tr("Select all")
			})).Tooltip(live(func() string {
				if all() {
					return tr("Clear the selection of the entries shown")
				}
				return tr("Select every entry shown")
			})).Disabled(liveBool(func() bool { return h.loadFailed || len(s.visibleHistory()) == 0 }))
			ui.Text(live(func() string { return trf("%d selected", len(h.selected)) })).Style(st.TextColor(st.Palette.TextMuted))
		} else {
			selectButton := compactIconButton(navButtonBase()).Label(tr("Select history entries")).Tooltip(tr("Select history entries")).
				Disabled(liveBool(func() bool { return len(h.Entries) == 0 }))
			selectButton.Style(paletteRadius(0), st.Background(st.Palette.Surface))
			selectButton.OnClick(handler(func() {
				h.multi = true
				h.selected = nil
				h.focusList = true
			})).Children(func() { ui.Icon(selectCommitsIcon).Style(st.FontSize(14)) })
			ui.Text(tr("Newest first")).Style(st.TextColor(st.Palette.TextMuted))
			pillBadge(live(func() string { return trf("%d items", len(s.inThisWorkspace(h.Entries))) })).Tooltip(tr("Entries saved in Recent"))
		}
		ui.Spacer()
		if multi {
			iconButton("Delete selected", "Delete selected", trashIcon,
				func() bool { return len(h.selected) == 0 || h.loadFailed }, func() { s.deletePaletteHistory(false) })
			iconButton("Exit selection mode", "Exit selection mode", closeIcon, nil, func() {
				h.multi, h.selected, h.focusList = false, nil, true
			})
			return
		}
		s.paletteHistoryLimitSelect()
		iconButton("Clear history", "Clear history", trashIcon,
			func() bool { return len(h.Entries) == 0 || h.loadFailed }, s.confirmClearPaletteHistory)
	})
}

func (s *shell) paletteHistoryList() {
	h := &s.palette.history
	h.list.Selected = &h.cursor
	h.list.Key = nil
	h.list.RowHighlighted = func(int) bool { return false }
	var list *ui.ListElement[paletteHistoryEntry, uint64]
	list = appList(&h.list, s.visibleHistory,
		func(entry paletteHistoryEntry) uint64 { return entry.ID },
		func(entry paletteHistoryEntry, row ui.ListRow) {
			s.paletteHistoryRow(row, entry, func() bool { return list.FocusWithin() })
		})
	list.Label(tr("Recent")).Style(st.Grow(1), st.Width(st.Fill), st.MinHeight(0))
	list.OnActivate(safeEvent(func(entry paletteHistoryEntry) {
		s.activatePaletteHistoryRow(entry)
		redraw()
	}))
	if h.focusList {
		h.focusList = false
		list.Element.AutoFocus()
	}
	// The cursor stays on a row that shows, and takes the keyboard when asked.
	ui.Watch(func() int { trackUI(); return len(s.visibleHistory()) }, func(n, _ int) {
		if cursor := min(max(h.cursor, 0), max(n-1, 0)); cursor != h.cursor {
			h.cursor = cursor
			redraw()
		}
	})
	ui.Watch(func() bool { trackUI(); return h.focusList }, func(asked, _ bool) {
		if asked {
			h.focusList = false
			list.Focus()
		}
	})
}

// paletteHistoryLimitSelect chooses how many of the newest entries Recent keeps.
// Choosing a smaller size removes the older entries at once.
func (s *shell) paletteHistoryLimitSelect() {
	h := &s.palette.history
	labels := make([]string, len(paletteHistoryLimits))
	for index, limit := range paletteHistoryLimits {
		labels[index] = strconv.Itoa(limit)
	}
	chosen := bindFunc(func() string { return strconv.Itoa(h.limit()) }, func(value string) {
		index := slices.Index(labels, value)
		if index < 0 {
			return
		}
		before, beforeLimit := h.Entries, h.Limit
		h.Limit = paletteHistoryLimits[index]
		h.trim()
		if err := h.save(); err != nil {
			h.Entries, h.Limit = before, beforeLimit
			h.err = safeError(err)
			return
		}
		h.err = ""
		s.syncPaletteHistoryRecents()
		s.savePaletteState()
	})
	recordedInput(selectField(chosen, labels)).Label(tr("Entries to keep")).
		Tooltip(live(func() string { return trf("Keep latest %d", h.limit()) })).
		Style(st.Width(76), st.Height(26)).Disabled(liveBool(func() bool { return h.loadFailed }))
}

// paletteHistoryLabel names what a row's action was run on: "Delete this
// branch" alone does not say which.
func paletteHistoryLabel(id commandID, label string, action int) string {
	if action == 0 {
		return label
	}
	for _, prefix := range []string{"branches/checkout/", "branches/remote/", "files/select/", "files/history/", "files/open/"} {
		if name, ok := strings.CutPrefix(string(id), prefix); ok {
			return label + ": " + name
		}
	}
	if hash, ok := strings.CutPrefix(string(id), "history/commit/"); ok {
		return label + ": " + hash[:min(len(hash), 7)]
	}
	return label
}

func paletteHistoryText(entry paletteHistoryEntry) string {
	if path, ok := strings.CutPrefix(string(entry.Command), "files/open/"); ok {
		return trf("Open %s", filepath.Base(path))
	}
	if entry.Text == "history/search-typed-code-changes" {
		return tr(historyChangesLabel)
	}
	return entry.Text
}

func (s *shell) activatePaletteHistoryRow(entry paletteHistoryEntry) {
	h := &s.palette.history
	if h.multi {
		if h.selected == nil {
			h.selected = make(map[uint64]bool)
		}
		if h.selected[entry.ID] {
			delete(h.selected, entry.ID)
		} else {
			h.selected[entry.ID] = true
		}
		return
	}
	s.recallPaletteHistory(entry)
}

func (s *shell) paletteHistoryRow(row ui.ListRow, entry paletteHistoryEntry, listFocused func() bool) {
	h := &s.palette.history
	text := paletteHistoryText(entry)
	selected := liveBool(func() bool { return h.selected[entry.ID] })
	button := navButtonBase().Label(text)
	button.Style(st.Direction(st.Horizontal), st.Width(st.Fill), st.Align(st.Center), st.Gap(10), st.Padding(7, 9),
		st.Height(54), st.Margin(0, 0, 4, 0), paletteRadius(0), st.Dynamic(func() st.Attr {
			if row.Selected() && listFocused() {
				return st.Of(st.Background(st.Palette.Accent.Alpha(0.16)), st.BorderWidth(1), st.BorderColor(st.Palette.Accent.Alpha(0.45)))
			}
			if selected() {
				return st.Background(st.Palette.SurfaceHover)
			}
			return st.Hover(st.Background(st.Palette.SurfaceHover))
		}))
	activate := handler(func() {
		h.list.Choose(row.Index())
		s.activatePaletteHistoryRow(entry)
	})
	button.OnClick(safeEvent0(activate)).Children(func() {
		ui.DynamicOn(live(func() bool { return h.multi }), func(multi bool) {
			if multi {
				checked := bindFunc(func() bool { return h.selected[entry.ID] }, func(bool) { activate() })
				recordedInput(ui.Checkbox(checked, "")).Label(tr("Select history entries") + " " + text)
				return
			}
			glyph := searchIcon
			switch entry.Kind {
			case paletteHistoryShell:
				glyph = terminalIcon
			case paletteHistoryCommand:
				glyph = commandIcon
			case paletteHistoryLines:
				glyph = historyIcon
			}
			ui.Icon(glyph).Style(st.FontSize(15), st.TextColor(st.Palette.TextMuted))
		})
		ui.Column().Style(st.Grow(1), st.MinWidth(0), st.Gap(2)).Children(func() {
			ui.Text(text).Style(st.SingleLine(true)).Tooltip(text)
			detail := entry.Workspace
			if path, ok := strings.CutPrefix(string(entry.Command), "files/open/"); ok {
				detail = path
			}
			if detail != "" {
				ui.Text(detail).Style(st.TextColor(st.Palette.TextMuted), st.SingleLine(true)).Tooltip(detail)
			}
		})
		if !entry.At.IsZero() {
			ui.Text(live(func() string { return relTime(entry.At.Unix()) })).Style(st.TextColor(st.Palette.TextMuted), st.SingleLine(true))
		}
		ui.Show(liveBool(func() bool { return !h.multi }), func() {
			ui.Icon(chevronRightIcon).Style(st.FontSize(13), st.TextColor(st.Palette.TextMuted))
		})
	})
}

func paletteHistoryWorkspace(a *app) string {
	if a.location.IsRemote() {
		location := a.location
		if a.snapshot.Root != "" {
			location.Root = a.snapshot.Root
		}
		return location.String()
	}
	return a.snapshot.Root
}

func (s *shell) recallPaletteHistory(entry paletteHistoryEntry) {
	h := &s.palette.history
	a := s.activeApp()
	if a == nil {
		return
	}
	if entry.Workspace != "" && entry.Workspace != paletteHistoryWorkspace(a) {
		for index, tab := range s.tabs {
			if tab != nil && tab.app != nil && paletteHistoryWorkspace(tab.app) == entry.Workspace {
				s.activate(index)
				a = tab.app
				break
			}
		}
		if entry.Workspace != paletteHistoryWorkspace(a) {
			h.err = tr("Open the original workspace to run this again")
			return
		}
	}
	h.err = ""
	switch entry.Kind {
	case paletteHistoryCode:
		if entry.CodeQuery != nil && a.historyChangesAvailable() {
			s.closeCommandPalette(true)
			held := a.historyChangesHolds(*entry.CodeQuery)
			a.openHistoryChanges(entry.CodeQuery)
			if !held {
				a.startHistoryChanges()
			}
		} else {
			h.err = tr("Code change search requires the History view")
		}
	case paletteHistoryLines:
		if entry.Lines != nil {
			s.closeCommandPalette(true)
			a.openLineHistoryWith(entry.Lines.Path, entry.Lines.First, entry.Lines.Last, entry.Lines.Ref, false)
		}
	case paletteHistorySearch:
		s.palette.query, s.palette.selected, s.palette.target = entry.Text, 0, nil
		s.togglePaletteHistory(false)
	case paletteHistoryShell, paletteHistoryCommand:
		s.runPaletteHistoryCommand(a, entry)
	}
}

func (s *shell) runPaletteHistoryCommand(a *app, entry paletteHistoryEntry) {
	id, query := entry.Command, entry.Query
	if entry.Kind == paletteHistoryShell {
		query = "! " + entry.Text
		if id == "" {
			id = "commands/run-line"
		}
	}
	if id == "history/search-typed-code-changes" {
		id = "history/search-code-changes"
	}
	if path, ok := strings.CutPrefix(string(id), "files/open/"); ok {
		query = "/" + path
		s.palette.filesChangedOnly = false
	} else if strings.HasPrefix(string(id), "branches/checkout/") || strings.HasPrefix(string(id), "branches/remote/") {
		query = "@"
	}
	if hash, ok := strings.CutPrefix(string(id), "history/commit/"); ok {
		switch {
		case entry.Action == 2:
			a.notifyCopied(a.services, "commit hash", hash)
		case entry.Action == 0 && entry.Commit != nil:
			s.openCommitActions(a, *entry.Commit)
			s.togglePaletteHistory(false)
		default:
			s.closeCommandPalette(true)
			a.showCommitInHistory(hash)
		}
		return
	}
	oldQuery, oldTarget := s.palette.query, s.palette.target
	s.palette.query, s.palette.target = query, nil
	if entry.Commit != nil {
		s.palette.target = &paletteCommitTarget{app: a, commit: *entry.Commit}
	}
	s.palette.history.lastQuery = strings.TrimSpace(query)
	result := s.invokeCommandAction(id, entry.Action)
	if !result.Accepted() {
		s.palette.query, s.palette.target = oldQuery, oldTarget
		s.palette.history.err = tr(result.Reason)
		return
	}
	s.togglePaletteHistory(false)
}

// visibleEntries are the history entries the "Find in history" box leaves
// showing, newest first.
func (h *paletteHistoryState) visibleEntries() []paletteHistoryEntry {
	needle := strings.ToLower(strings.TrimSpace(h.filter))
	shown := make([]paletteHistoryEntry, 0, len(h.Entries))
	for i := len(h.Entries) - 1; i >= 0; i-- {
		entry := h.Entries[i]
		if h.kind != "" && entry.Kind != h.kind {
			continue
		}
		if needle == "" || strings.Contains(strings.ToLower(paletteHistoryText(entry)+" "+entry.Text+" "+entry.Workspace), needle) {
			shown = append(shown, entry)
		}
	}
	return shown
}

// paletteRecentPreviewCount is how many of the latest searches the empty
// palette lists itself, before the Recent view has the rest.
const paletteRecentPreviewCount = 3

// paletteRecentPreview lists the last few searches and runs under the palette's
// field, so the usual ones are a click away, with a link to all of them.
func (s *shell) paletteRecentPreview() {
	h := &s.palette.history
	latest := func() []paletteHistoryEntry {
		var shown []paletteHistoryEntry
		seen := map[string]bool{}
		newest := make([]paletteHistoryEntry, 0, len(h.Entries))
		for i := len(h.Entries) - 1; i >= 0; i-- {
			newest = append(newest, h.Entries[i])
		}
		for _, entry := range s.inThisWorkspace(newest) {
			if len(shown) == paletteRecentPreviewCount {
				break
			}
			// The same thing run again is listed once, at its latest time.
			if key := paletteHistoryKey(entry); !seen[key] {
				seen[key] = true
				shown = append(shown, entry)
			}
		}
		return shown
	}
	ui.DynamicOn(live(func() string {
		var ids []string
		for _, entry := range latest() {
			ids = append(ids, fmt.Sprint(entry.ID))
		}
		return strings.Join(ids, ",")
	}), func(string) {
		entries := ui.Untrack(latest)
		ui.Column().Style(st.Width(st.Fill), st.Gap(2), st.NoShrink(true)).Children(func() {
			// The bar is the Commands bar's: the same height, face and chevron, with
			// the buttons for the list at its end.
			ui.Row().Style(st.Width(st.Fill), st.Align(st.Center), st.Gap(6), st.Padding(0, 6), st.Height(paletteBarHeight), paletteRadius(0),
				st.Hover(st.Background(st.Palette.SurfaceHover))).Children(func() {
				toggle := navButtonBase().Label(tr("Recent")).Tooltip(tr("Show or hide this section")).
					Expanded(liveBool(func() bool { return s.palette.recentOpen }))
				toggle.Style(st.Direction(st.Horizontal), st.Align(st.Center), st.Justify(st.Start), st.Grow(1), st.Gap(4), st.Padding(0))
				toggle.OnClick(handler(func() { s.palette.recentOpen = !s.palette.recentOpen }))
				toggle.Children(func() {
					ui.Icon(live(func() *ui.SVG {
						if !s.palette.recentOpen {
							return chevronRightIcon
						}
						return chevronDownIcon
					})).Style(st.FontSize(14), st.TextColor(st.Palette.TextMuted))
					ui.Text(tr("Recent")).Style(st.FontWeight(st.Bold))
				})
				if len(entries) > 0 {
					link := compactTextButton(navButtonBase()).Label(tr("All")).Tooltip(tr("Show everything run or searched here")).
						Style(st.Gap(4), iconFrame(), classicBevel(true), smallText(1),
							themed(func(t *ui.Theme) st.Attr { return st.Radius(t.Radius) }),
							// As tall as the icon button beside it, so the two read as a pair.
							themed(func(t *ui.Theme) st.Attr { return st.Of(st.Height(rowIconButtonHeight(t)), st.Padding(0, 6)) }))
					link.OnClick(handler(func() { s.togglePaletteHistory(true) }))
					link.Children(func() {
						ui.Text(tr("All")).Style(st.SingleLine(true))
						ui.Icon(chevronRightIcon).Style(st.FontSize(11))
					})
				}
				if len(entries) > 0 {
					rowIconButton("Clear history", "Clear history", trashIcon, s.confirmClearPaletteHistory)
				}
			})
			ui.Show(liveBool(func() bool { return s.palette.recentOpen }), func() {
				if len(entries) == 0 {
					ui.Text(tr("No recent history")).Style(st.Width(st.Fill), st.TextAlign(st.Center), st.TextColor(st.Palette.TextMuted), st.Padding(10, 0))
				}
				for _, entry := range entries {
					text := paletteHistoryText(entry)
					glyph := searchIcon
					switch entry.Kind {
					case paletteHistoryShell:
						glyph = terminalIcon
					case paletteHistoryCommand:
						glyph = commandIcon
					case paletteHistoryLines:
						glyph = historyIcon
					}
					row := navButtonBase().Label(text)
					row.Style(st.Direction(st.Horizontal), st.Width(st.Fill), st.Align(st.Center), st.Gap(8), st.Padding(0, 8), st.Height(paletteBarHeight),
						paletteRadius(0), st.Hover(st.Background(st.Palette.SurfaceHover)))
					row.OnClick(handler(func() { s.recallPaletteHistory(entry) }))
					row.Children(func() {
						ui.Icon(glyph).Style(st.FontSize(13), st.TextColor(st.Palette.TextMuted))
						ui.Text(text).Style(st.Grow(1), st.MinWidth(0), st.SingleLine(true)).Tooltip(text)
						if !entry.At.IsZero() {
							ui.Text(relTime(entry.At.Unix())).Style(st.TextColor(st.Palette.TextMuted), smallText(1), st.SingleLine(true))
						}
					})
				}
			})
		})
	})
}

// paletteHistoryKey is what makes two history entries the same search or run:
// everything but when and which one.
func paletteHistoryKey(entry paletteHistoryEntry) string {
	hash := ""
	if entry.Commit != nil {
		hash = entry.Commit.Hash
	}
	return fmt.Sprintf("%s|%s|%s|%d|%s|%s|%+v|%+v|%s", entry.Kind, entry.Text, entry.Query, entry.Action, entry.Command, hash,
		entry.Lines, entry.CodeQuery, entry.Workspace)
}

// visibleHistory is visibleEntries of the repository the active tab shows: what
// was run in another repository could not run here. An entry with no
// repository, from before they were kept, shows everywhere.
func (s *shell) visibleHistory() []paletteHistoryEntry {
	return s.inThisWorkspace(s.palette.history.visibleEntries())
}

// inThisWorkspace keeps the entries of the repository the active tab shows. An
// entry that names no workspace was made with no repository open (Home), or
// before entries named one, and belongs to that same no-repository context
// rather than to every repository.
func (s *shell) inThisWorkspace(all []paletteHistoryEntry) []paletteHistoryEntry {
	a := s.activeApp()
	if a == nil {
		return all
	}
	workspace := paletteHistoryWorkspace(a)
	shown := all[:0:0]
	for _, entry := range all {
		if entry.Workspace == workspace {
			shown = append(shown, entry)
		}
	}
	return shown
}
