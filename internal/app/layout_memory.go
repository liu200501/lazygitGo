package app

import (
	"encoding/json"
	"path/filepath"
	"time"
)

// The sizes and folds the user gives the panes are the window's: every page
// shares them, a new page starts with them, and they outlive the app. They live
// beside the settings rather than in them, as the open tabs do, and only what
// the user changed is kept, so a later default still reaches everyone else.

// layoutField is one remembered choice, by where the page holds it. One of
// size, flag and text is set.
type layoutField struct {
	key  string
	size *float32
	flag *bool
	text *string
	// most is the largest size that makes sense: a percentage or DIPs.
	most float32
	// auto says the page set the size itself, so it is not the user's choice.
	auto bool
}

// layoutValue is what a field holds, to tell a change by.
type layoutValue struct {
	size float32
	flag bool
	text string
}

const (
	layoutMaxSize    float32 = 8000
	layoutMaxPercent float32 = 95
	// layoutSizeSlack is less than any drag moves a divider, and more than
	// rounding does.
	layoutSizeSlack float32 = 0.05
	// layoutSaveDelay lets a drag end before the file is written.
	layoutSaveDelay = 400 * time.Millisecond
)

func (f layoutField) value() layoutValue {
	switch {
	case f.size != nil:
		return layoutValue{size: *f.size}
	case f.flag != nil:
		return layoutValue{flag: *f.flag}
	}
	return layoutValue{text: *f.text}
}

func (v layoutValue) same(other layoutValue) bool {
	d := v.size - other.size
	return v.flag == other.flag && v.text == other.text && d < layoutSizeSlack && d > -layoutSizeSlack
}

// valid leaves out a size nothing has set yet and one no window could have.
func (f layoutField) valid(v layoutValue) bool {
	return f.size == nil || v.size > 0 && v.size <= f.most
}

func (f layoutField) encode() json.RawMessage {
	var data []byte
	switch {
	case f.size != nil:
		data, _ = json.Marshal(*f.size)
	case f.flag != nil:
		data, _ = json.Marshal(*f.flag)
	default:
		data, _ = json.Marshal(*f.text)
	}
	return data
}

// decode sets the field from the file, leaving it alone if the value is not
// one it could have written.
func (f layoutField) decode(data json.RawMessage) {
	switch {
	case f.size != nil:
		var size float32
		if json.Unmarshal(data, &size) == nil && f.valid(layoutValue{size: size}) {
			*f.size = size
		}
	case f.flag != nil:
		var flag bool
		if json.Unmarshal(data, &flag) == nil {
			*f.flag = flag
		}
	default:
		var text string
		if json.Unmarshal(data, &text) == nil {
			*f.text = text
		}
	}
}

// layoutFields lists what the page remembers. A maximized pane folds others
// away for the moment: those fields are then read from, and given to, what
// comes back when it is restored. Heights that fit themselves to their content
// (the commit message, the staged files, the branch summary) are not here.
func (a *app) layoutFields() []layoutField {
	fields := make([]layoutField, 0, 64)
	size := func(key string, at *float32) {
		fields = append(fields, layoutField{key: key, size: at, most: layoutMaxSize})
	}
	percent := func(key string, at *float32) {
		fields = append(fields, layoutField{key: key, size: at, most: layoutMaxPercent})
	}
	flag := func(key string, at *bool) { fields = append(fields, layoutField{key: key, flag: at}) }

	size("sidebar.width", &a.navPaneWidth)
	size("list.width", &a.filePaneWidth)
	size("changes.width", &a.changesPaneWidth)
	size("code.width", &a.code.paneWidth)
	percent("code.markdownPreview", &a.code.markdownPreviewPercent)
	size("pullRequests.width", &a.changeRequests.listWidth)
	size("issues.width", &a.issues.listWidth)
	size("compare.width", &a.compare.listWidth)
	size("branches.commitsWidth", &a.branchCommitsWidth)
	size("worktrees.commitsWidth", &a.worktreeCommits.width)
	size("worktrees.commitsHeight", &a.worktreeCommits.height)
	size("branches.commitsHeight", &a.branchCommitsHeight)
	size("branches.filesWidth", &a.branchCommitFilesWidth)
	size("branches.filesHeight", &a.branchCommitFilesHeight)
	size("branches.localHeight", &a.branchLocalHeight)
	size("commit.filesWidth", &a.commitFilesWidth)
	size("commit.filesHeight", &a.commitFilesHeight)
	size("operation.commitsWidth", &a.operationCommitsWidth)
	flag("operation.commitsAbove", &a.operationCommitsAbove)
	size("operation.filesWidth", &a.operationFilesWidth)
	size("operation.filesHeight", &a.operationFilesHeight)
	size("commit.treeWidth", &a.commitTree.width)
	percent("commits.listShare", &a.commitListShare)
	size("stash.filesWidth", &a.stashFilesWidth)
	size("stash.filesHeight", &a.stashFilesHeight)
	size("journal.filesWidth", &a.journal.filesWidth)
	size("journal.filesHeight", &a.journal.filesHeight)
	size("fullscreenDiff.filesWidth", &a.diffFullscreenFilesWidth)
	size("lineHistory.width", &a.lineHistory.listWidth)
	size("push.commitsWidth", &a.pushCommitsWidth)
	size("remotes.width", &a.remoteListWidth)
	size("docs.width", &a.docsNavWidth)
	size("settings.width", &a.settingsUI.navWidth)
	percent("terminal.percent", &a.term.percent)
	percent("fileHistory.commits", &a.fileHistoryCommitPercent)
	percent("fileHistory.files", &a.fileHistoryFilePercent)
	drawer := &a.fileHistoryWidth
	if *drawer >= fileHistoryMaxWidth {
		drawer = &a.fileHistoryRestoreWidth
	}
	fields = append(fields, layoutField{key: "fileHistory.width", size: drawer, most: fileHistoryMaxWidth})

	pane, graph := &a.paneMax, &a.graphMax
	panes := pane.on && !pane.drawer
	nav := &a.navPaneCollapsed
	switch {
	case graph.on:
		nav = &graph.nav
	case panes:
		nav = &pane.nav
	}
	flag("sidebar.collapsed", nav)
	detail := &a.graphDetailCollapsed
	if graph.on {
		detail = &graph.detail
	}
	flag("graph.detailsCollapsed", detail)
	for section, id := range workspaceSectionIDs {
		list := a.listPaneCollapsed(section)
		if panes && pane.section == section && paneMaximizes(section) {
			list = &pane.list
		}
		flag(id+".listCollapsed", list)
	}
	commits := &a.branchCommitsCollapsed
	if panes && pane.section == sectionBranches {
		commits = &pane.commits
	}
	flag("branches.commitsCollapsed", commits)
	historyCommits, historyFiles := &a.fileHistoryCommitsCollapsed, &a.fileHistoryFilesCollapsed
	if pane.on && pane.drawer {
		historyCommits, historyFiles = &pane.drawerCommits, &pane.drawerFiles
	}
	flag("fileHistory.commitsCollapsed", historyCommits)
	flag("fileHistory.filesCollapsed", historyFiles)
	flag("branches.filesCollapsed", &a.branchCommitFilesCollapsed)
	flag("commit.filesCollapsed", &a.commitFilesCollapsed)
	flag("operation.filesCollapsed", &a.operationFilesCollapsed)
	flag("stash.filesCollapsed", &a.stashFilesCollapsed)
	flag("journal.filesCollapsed", &a.journal.filesCollapsed)
	flag("fullscreenDiff.filesCollapsed", &a.diffFullscreenFilesCollapsed)
	flag("lineHistory.collapsed", &a.lineHistory.listCollapsed)
	flag("push.commitsCollapsed", &a.pushCommitsCollapsed)
	flag("remotes.collapsed", &a.remoteListCollapsed)
	flag("docs.collapsed", &a.docsNavCollapsed)
	flag("settings.collapsed", &a.settingsUI.navCollapsed)

	flag("files.tree", &a.fileTreeMode)
	flag("recent.sortByName", &a.recentSortByName)
	flag("recent.sortReversed", &a.recentSortReversed)
	flag("recent.compact", &a.recentCompact)

	if a.terminals != nil {
		size("terminals.railWidth", &a.terminals.railW)
		percent("terminals.listShare", &a.terminals.listShare)
		card, rail := &a.terminals.card, &a.terminals.railCollapsed
		if card.zoom {
			rail = &card.rail
		}
		flag("terminals.railCollapsed", rail)
		flag("terminals.cardOpen", &card.open)
		percent("terminals.cardShare", &card.share)
		size("terminals.cardChangesWidth", &card.changesW)
		size("terminals.cardCodeWidth", &card.codeW)
		size("terminals.cardListWidth", &card.listW)
		size("terminals.cardGraphWidth", &card.graphW)
		flag("terminals.agentsByState", &a.terminals.agentsByState)
	}
	if a.overview != nil {
		size("overview.sidebarWidth", &a.overview.sidebarW)
		if w := a.workbench; w != nil {
			percent("overview.timeline", &w.timelineSplit)
			flag("overview.timelineCollapsed", &w.timelineCollapsed)
		}
	} else if w := a.workbench; w != nil {
		// The dividers slide when a diff opens or closes, and the list gives
		// way to it: neither is a width the user chose.
		if !w.split.active {
			list := &w.mem.listPercent
			if w.listBeforeDiff > 0 {
				list = &w.listBeforeDiff
			}
			fields = append(fields, layoutField{key: "workbench.list", size: list, most: layoutMaxPercent, auto: *list == w.autoPercent})
			percent("workbench.details", &w.mem.diffPercent)
		}
		info := &w.mem.infoCollapsed
		if w.historyMax {
			info = &w.beforeHistoryMax.info
		}
		flag("workbench.infoCollapsed", info)
		flag("workbench.detailsShut", &w.mem.infoShut)
		fields = append(fields, layoutField{key: "workbench.sortBy", text: &w.mem.sortBy})
		flag("workbench.sortDescending", &w.mem.sortDesc)
	}
	return fields
}

// pullLayout takes in what the user changed on the page since it was given the
// window's layout, and has it written.
func (s *shell) pullLayout(a *app) {
	if a == nil {
		return
	}
	if a.layoutBase == nil {
		a.layoutBase = map[string]layoutValue{}
	}
	changed := false
	for _, field := range a.layoutFields() {
		now := field.value()
		if !field.valid(now) {
			continue
		}
		base, known := a.layoutBase[field.key]
		if known && now.same(base) {
			continue
		}
		a.layoutBase[field.key] = now
		// The first value seen is the page's own default.
		if !known || field.auto {
			continue
		}
		if s.layout == nil {
			s.layout = map[string]json.RawMessage{}
		}
		s.layout[field.key] = field.encode()
		changed = true
	}
	if changed {
		s.layoutDirty = true
		s.scheduleLayoutSave()
	}
}

// pushLayout gives the page the window's layout.
func (s *shell) pushLayout(a *app) {
	if a == nil {
		return
	}
	if a.layoutBase == nil {
		a.layoutBase = map[string]layoutValue{}
	}
	for _, field := range a.layoutFields() {
		if data, saved := s.layout[field.key]; saved {
			field.decode(data)
		}
		if now := field.value(); field.valid(now) {
			a.layoutBase[field.key] = now
		}
	}
}

func (s *shell) layoutPath() string {
	if s.pathUserData == "" {
		return ""
	}
	return filepath.Join(s.pathUserData, "layout.json")
}

// loadLayout reads the remembered layout. A missing or damaged file leaves
// every pane at its default.
func (s *shell) loadLayout() {
	s.layout = nil
	if path := s.layoutPath(); path != "" {
		var layout map[string]json.RawMessage
		if readWorkspaceData(path, &layout) == nil {
			s.layout = layout
		}
	}
}

func (s *shell) scheduleLayoutSave() {
	if s.window == nil {
		return
	}
	if s.layoutTimer != nil {
		s.layoutTimer.Stop()
	}
	s.layoutTimer = safeAfterFunc(layoutSaveDelay, func() { s.postMain(s.saveLayout) })
}

// saveLayout writes the layout if it changed. A failure is silent, as with the
// settings: the choices hold for this run, and the next change tries again.
func (s *shell) saveLayout() {
	path := s.layoutPath()
	if !s.layoutDirty || path == "" {
		return
	}
	if writeWorkspaceData(path, s.layout) == nil {
		s.layoutDirty = false
	}
}
