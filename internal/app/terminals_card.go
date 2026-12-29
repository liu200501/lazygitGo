package app

import (
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The card beside the shells of the Terminals page: the Changes and the Editor
// of the repository on show, as two tabs. They are the very pages of the
// repository's own tab, drawn here from its app, so a choice, a staged file or
// a half-written message is the same in both places.

// The card's sizes until the user drags them: the terminals' share of the width
// in percent, then its lists, and the strip the terminals fold to.
const (
	terminalsCardShare    float32 = 42
	terminalsCardListW    float32 = 230
	terminalsCardGraphW   float32 = 300
	terminalsCardStripW   float32 = 34
	terminalsCardIconSize float32 = 14
	// The room in the card's bar for what is not a tab, for a tab with its name,
	// and for one that is its icon alone. The first tabs are named, as many as fit;
	// the chosen one is in all but the narrowest.
	terminalsCardBarW     float32 = 310
	terminalsCardNamedW   float32 = 94
	terminalsCardUnnamedW float32 = 36
	// terminalsCardChosenW is the narrowest with room for the chosen tab's name.
	terminalsCardChosenW float32 = 440
	// terminalsCardUsageW is the narrowest with room for the CPU and memory.
	terminalsCardUsageW float32 = 500
	// terminalsCardNamesW is the narrowest whose status bar has words on the
	// worktree badge and the command log; below it they are icons.
	terminalsCardNamesW float32 = 760
	// terminalsCardButtonW is the narrowest bar of the terminals in which the
	// button that opens the card says what is in it.
	terminalsCardButtonW float32 = 420
)

// cardFocusWait is how long the keyboard waits for a view of the card. Later it
// would be taken from what the user went on to.
const cardFocusWait = 2 * time.Second

type terminalsCard struct {
	shell *shell
	// open is whether the card shows, and zoom whether the terminals have made
	// way for it. rail is how the lists were before that.
	open, zoom, rail bool
	// folded says the terminals alone made way: the lists stay.
	folded bool
	// away is zoom or folded: the terminals slide to their strip.
	away bool
	// closing is set while an open card slides out, and reveal starts that
	// slide, or turns it around. It is nil when the card is not on screen.
	closing bool
	reveal  func(open bool)
	// pinned keeps the card on one repository, whatever the terminals show.
	pinned *tab
	// beside and besideKey are the page, by its number, and the entry whose
	// terminals were last shown.
	beside    uint64
	besideKey string
	// app is the repository in the card, nil for none, and before the section
	// it was on, which it goes back to.
	app    *app
	before int
	// sections are the tab each repository was last on, by its folder.
	sections map[string]int
	// share is the terminals' part of the width in percent; changesW and codeW
	// are the widths of the lists in the card.
	share, changesW, codeW, listW, graphW float32
	// leaving is set while the repository's own tab is about to take over.
	leaving bool
	// takeFocus and toTerminal ask for the keyboard once the views are there.
	takeFocus, toTerminal bool
	// focusSince is when takeFocus was first tried: a view that is still being
	// read gets the keyboard once it is there, within cardFocusWait.
	focusSince time.Time
	view       ui.Element
	// tabs scrolls the card's tabs where they do not all fit.
	tabs *ui.ScrollState
	// folders are those read for the card alone, the last used at the end, and
	// place the last answer of rootOf. file waits for its folder to be read.
	folders []*tab
	place   cardPlace
	file    cardFile
}

// cardSection says a section is one of the card's tabs.
func cardSection(section int) bool { return slices.Contains(cardSections, cardTabOf(section)) }

// cardTabOf is the tab a section is on: the Graph and Commits share one.
func cardTabOf(section int) int {
	if section == sectionHistory {
		return sectionGraph
	}
	return section
}

// cardSections are the card's tabs, in the order they start in. Only the chosen one is drawn, and
// what it alone needs is read then.
var cardSections = []int{sectionChanges, sectionCode, sectionGraph, sectionBranches, sectionWorktrees,
	sectionStash, sectionPullRequests, sectionIssues}

// cardOffers says the card has a tab for the section: a plain folder has only
// its files, jj keeps its workspaces out of Worktrees and has no stash, and the
// issues may be in another tracker, or hidden for the repository.
func (a *app) cardOffers(section int) bool {
	if a.editorOnlyWorkspace() {
		return section == sectionCode
	}
	if a.jjMode() && jjUnsupportedSection(section) || section == sectionIssues && (!a.issuesPageFits() || a.issuesHiddenHere()) {
		return false
	}
	return cardSection(section)
}

// cardTabs are all of the card's tabs in the user's order.
func (s *appSettings) cardTabs() []int {
	tabs := make([]int, 0, len(cardSections))
	for _, id := range s.CardTabOrder {
		if section := slices.Index(workspaceSectionIDs, id); slices.Contains(cardSections, section) && !slices.Contains(tabs, section) {
			tabs = append(tabs, section)
		}
	}
	for _, section := range cardSections {
		if !slices.Contains(tabs, section) {
			tabs = append(tabs, section)
		}
	}
	return tabs
}

func (s *appSettings) cardTabHidden(section int) bool {
	return slices.Contains(s.CardTabsHidden, workspaceSectionIDs[cardTabOf(section)])
}

// showCardTab and moveCardTab make new lists: the settings are shared by value
// with other pages, which may be reading the old ones.
func (s *appSettings) showCardTab(section int, show bool) {
	id := workspaceSectionIDs[section]
	hidden := slices.DeleteFunc(slices.Clone(s.CardTabsHidden), func(other string) bool { return other == id })
	if !show {
		hidden = append(hidden, id)
	}
	s.CardTabsHidden = hidden
}

func (s *appSettings) moveCardTab(source, target string) {
	var order []string
	for _, section := range s.cardTabs() {
		order = append(order, workspaceSectionIDs[section])
	}
	from, to := slices.Index(order, source), slices.Index(order, target)
	if from < 0 || to < 0 || from == to {
		return
	}
	s.CardTabOrder = slices.Insert(slices.Delete(order, from, from+1), to, source)
}

// cardTabsShown are the tabs in the card's bar: those the repository has and the
// user did not hide, and the one on show, which something else may have led to.
func (a *app) cardTabsShown() []int {
	return slices.DeleteFunc(a.settings.cardTabs(), func(section int) bool {
		return !a.cardOffers(section) || a.settings.cardTabHidden(section) && !a.editorOnlyWorkspace() && cardTabOf(a.workspaceTab) != section
	})
}

// firstCardTab is the tab a repository starts on: Changes, or the first there
// is without them.
func (a *app) firstCardTab() int {
	first := sectionCode
	for _, section := range slices.Backward(a.settings.cardTabs()) {
		if a.cardOffers(section) && (!a.settings.cardTabHidden(section) || a.editorOnlyWorkspace()) {
			if first = section; section == sectionChanges {
				break
			}
		}
	}
	return first
}

// leaveHiddenCardTab turns an open card from the tab that was just hidden.
func (a *app) leaveHiddenCardTab() {
	card := a
	if a.onCard == nil {
		card = a.cardApp()
	}
	if card != nil && card.onCard != nil && !card.editorOnlyWorkspace() && card.settings.cardTabHidden(card.workspaceTab) {
		card.openNavSection(card.firstCardTab())
	}
}

func (c *terminalsCard) init(s *shell) {
	c.shell = s
	c.share, c.changesW, c.codeW, c.listW = terminalsCardShare, terminalsCardListW, terminalsCardListW, terminalsCardListW
	c.graphW = terminalsCardGraphW
	c.sections = map[string]int{}
}

// repository is the tab the card shows: the pinned one, or that of the folder
// the terminals are in, which is read behind the card when read is set. It is
// nil where there is none, as for a repository on another computer that is not
// open.
func (c *terminalsCard) repository(read bool) *tab {
	if c.pinned != nil {
		if c.tabOf(c.pinned.app) != nil {
			return c.pinned
		}
		c.pinned = nil
	}
	target := c.shell.terminals.target
	if target == nil {
		return nil
	}
	if dir := c.terminalFolder(); dir != "" {
		return c.folderTab(dir, read)
	}
	if c.shell.indexOf(target) >= 0 && target.repository() {
		return target
	}
	return nil
}

// syncTerminalsCard gives the card the repository it shows, and takes it back
// when the card or the page is left. It runs after each change.
func (s *shell) syncTerminalsCard() {
	c := &s.terminals.card
	defer func() { resourceCardShown.Store(c.app != nil && c.app.cardUsageShown()) }()
	if c.shell == nil || c.leaving {
		return
	}
	var want *app
	if s.activeTab().isTerminals() && c.open {
		if t := c.repository(true); t != nil && t.app.state == stateReady {
			want = t.app
		}
	}
	if want == c.app {
		if want == nil {
			return
		}
		if !cardSection(want.workspaceTab) {
			// What was chosen in the card leads to another section: that is on
			// the repository's own tab.
			s.openCardTab()
			return
		}
		c.sections[want.snapshot.Root] = want.workspaceTab
		c.openWaitingFile()
		return
	}
	c.release(true)
	if want == nil {
		redraw()
		return
	}
	s.pushSettings(want)
	c.app, c.before = want, want.workspaceTab
	want.onCard = c
	section, known := c.sections[want.snapshot.Root]
	if !known || !want.sectionVisible(section) || want.editorOnlyWorkspace() || want.settings.cardTabHidden(section) {
		section = want.firstCardTab()
	}
	want.setWorkspaceTab(section)
	c.openWaitingFile()
	want.resumeCodeSearchIndex()
	s.refreshCard()
	s.syncRepositoryWatches()
	redraw()
}

// release takes the repository off the card, back on the section it was on when
// restore is set.
func (c *terminalsCard) release(restore bool) {
	a := c.app
	if a == nil {
		return
	}
	a.flushEdits()
	c.app, c.view = nil, ui.Element{}
	a.onCard = nil
	if restore {
		a.setWorkspaceTab(c.before)
		a.ensureVisibleSection()
	}
	// It takes the focus afresh wherever it shows next.
	a.keyboardFocus, a.keyboardSectionKnown = "", false
	if c.shell.activeApp() != a {
		a.dropCodeSearch()
		a.hideCodeFiles()
		a.releaseMarkdownPictures()
		a.stopRepositoryWatch()
		// The section it goes back to is not on screen either.
		a.stopSectionReads(a.workspaceTab)
		a.stopGraphReads()
		a.forgetGraphLayout()
		c.shell.syncRepositoryWatches()
	}
}

// refreshCard reads the repository in the card again.
func (s *shell) refreshCard() {
	a := s.terminals.card.app
	if a == nil {
		return
	}
	a.showCodeFiles()
	if a.cancelRepositoryWatch == nil && a.foregroundRepositoryWatcher() != nil {
		a.requestQuietRefresh()
	} else {
		a.requestAmbientRefresh()
	}
}

// openCardTab goes to the repository's own tab as the card has it.
func (s *shell) openCardTab() {
	c := &s.terminals.card
	a := c.app
	t := c.tabOf(a)
	if t == nil || !s.adoptCardFolder(t, false) {
		if a != nil && !cardSection(a.workspaceTab) {
			a.setWorkspaceTab(c.section())
		}
		return
	}
	c.leaving = true
	s.request(func() {
		c.leaving = false
		c.release(false)
		c.setZoom(false)
		a.fromTerminals = true
		s.activateTab(t)
	})
}

// section is the tab the card was last on.
func (c *terminalsCard) section() int {
	if section, ok := c.sections[c.app.snapshot.Root]; ok && !c.app.editorOnlyWorkspace() {
		return section
	}
	return sectionCode
}

// shareCardSettings passes on settings changed in the card or beside it: both
// are on screen, each with a copy of its own.
func (s *shell) shareCardSettings(source *app) {
	card, page := s.terminals.card.app, s.activeApp()
	if card == nil || page == nil || page.terminals == nil || source != card && source != page {
		return
	}
	s.settings, s.settingsLoaded = source.settings, source.settingsLoaded
	for _, other := range []*app{card, page, page.terminalsTarget()} {
		if other != nil && other != source {
			s.pushSettings(other)
		}
	}
}

func (c *terminalsCard) setOpen(open bool) {
	if !open && c.open && c.reveal != nil {
		// It keeps what it shows until it is out of sight.
		c.closing, c.takeFocus = true, false
		c.reveal(false)
		c.goToTerminal()
		return
	}
	c.open = open
	if !open {
		c.goToTerminal()
	} else {
		c.takeFocus = true
		if c.closing {
			c.closing, c.toTerminal = false, false
			c.reveal(true)
		}
	}
	c.shell.syncTerminalsCard()
}

// switched closes the card as the terminals of another workspace or repository
// come up, unless it is pinned or the user has it stay. It is gone at once: a
// slide would show the other repository on its way out.
func (c *terminalsCard) switched(to *tab) {
	key := to.terminalsKey()
	// A repository that opens has a new page for the same terminals, and one that
	// has just been read a new key for the same page.
	other := c.beside != 0 && c.beside != to.id && c.besideKey != key
	c.beside, c.besideKey = to.id, key
	if !other || !c.open || c.pinned != nil || c.shell.currentSettings().CardStaysOpen {
		return
	}
	c.open, c.closing, c.takeFocus = false, false, false
	c.goToTerminal()
}

// setZoom gives the card the terminals' room and the lists' too, or gives both
// back. The shells run on meanwhile.
func (c *terminalsCard) setZoom(zoom bool) {
	if c.zoom == zoom {
		return
	}
	st := &c.shell.terminals
	if zoom {
		c.rail = st.railCollapsed
	}
	c.zoom = zoom
	c.away = c.zoom || c.folded
	st.foldRail(zoom || c.rail)
	if zoom {
		c.takeFocus = true
	}
}

// setFolded folds the terminals away beside the card, or shows them again.
func (c *terminalsCard) setFolded(folded bool) {
	c.folded = folded
	c.away = c.zoom || c.folded
	if folded {
		c.takeFocus = true
	}
}

// goToTerminal shows the terminals and gives them the keyboard.
func (c *terminalsCard) goToTerminal() {
	c.showTerminals()
	c.toTerminal = true
}

// turnTerminalsTo shows the shells of a repository in the card beside it, which
// may be pinned there while the page is on others.
func (c *terminalsCard) turnTerminalsTo(a *app) {
	if t := c.tabOf(a); t != nil {
		c.shell.terminals.selected = t.terminalsKey()
		c.shell.syncTerminalsTarget()
	}
	c.takeFocus = false
	c.goToTerminal()
}

// showTerminals gives the terminals their room back.
func (c *terminalsCard) showTerminals() {
	if c.shell != nil {
		c.setZoom(false)
	}
	c.folded = false
	c.away = c.zoom
}

// hidesTerminals says the card has the terminals' room.
func (c *terminalsCard) hidesTerminals() bool { return c.open && c.away }

// keys is the shortcut that goes between the terminals and the card.
func (c *terminalsCard) keys() {
	switch {
	case !c.open, c.closing:
		c.setOpen(true)
	case c.app != nil && c.app.cardFocused():
		c.goToTerminal()
	default:
		c.takeFocus = true
	}
}

func (c *terminalsCard) zoomKey() {
	if !c.open || c.closing {
		c.setOpen(true)
	}
	c.setZoom(!c.zoom)
}

// back is Escape in the card: out of a diff to the list, then out of the
// enlarged card, then to the terminal.
func (c *terminalsCard) back() {
	a := c.app
	if a == nil {
		return
	}
	a.layoutKeys()
	if parent := a.keyboardParent(a.focusedKeyboardPane()); parent != "" && a.keyboardPaneVisible(parent) {
		a.keyboardBack()
		return
	}
	if c.zoom {
		c.setZoom(false)
		return
	}
	c.goToTerminal()
}

// show turns the card to one of its tabs, on the file the other one shows.
func (c *terminalsCard) show(section int) {
	a := c.app
	if a == nil || cardTabOf(a.workspaceTab) == section {
		return
	}
	c.takeFocus = true
	from := a.workspaceTab
	if section == sectionCode {
		change, ok := a.detailChange()
		if ok && from == sectionChanges && !change.file.Deleted && a.code.active != change.file.Path {
			line, _ := a.changeCaretLines()
			a.openGitFileInBuiltInEditorAt(a.snapshot.Root, change.file.Path, line)
		}
		a.setWorkspaceTab(sectionCode)
		return
	}
	if section != sectionChanges {
		// The Graph opens in the mode it was last left in.
		a.openNavSection(section)
		return
	}
	file := ""
	if from == sectionCode {
		file = a.code.active
	}
	a.setWorkspaceTab(sectionChanges)
	a.syncChangesPane()
	if change, ok := a.detailChange(); file != "" && (!ok || change.file.Path != file) {
		a.revealChangedFile(file)
	}
}

// cardFocused says the keyboard is in the card this app is on.
func (a *app) cardFocused() bool {
	return a.onCard != nil && a.onCard.view.Valid() && a.onCard.view.FocusWithin()
}

// cardApp is the repository in the card of this page, nil on other pages.
func (a *app) cardApp() *app {
	if a.terminals == nil {
		return nil
	}
	return a.terminals.card.app
}

// cardKeysApp is the repository in the card while it has the keyboard, by a
// dialog of its own or by the focus.
func (a *app) cardKeysApp() *app {
	card := a.cardApp()
	if card == nil || a.ownDialogOpen(true, false) {
		return nil
	}
	if target := a.terminalsTarget(); target != nil && target != card && target.confirm != nil {
		return nil
	}
	if card.dialogOpen(true, true) || card.cardFocused() {
		return card
	}
	return nil
}

// cardKeysOf is cardKeysApp for a page that may be missing.
func (a *app) cardKeysOf() *app {
	if a == nil {
		return nil
	}
	return a.cardKeysApp()
}

// cardKeys are the keys of the page in the card. Those that would lead to
// another section or fold what is not here have no place, and those that leave
// the page go to the terminal beside it.
func (c *terminalsCard) cardKeys(bind keyBinder) {
	a := c.app
	c.shortcuts(a, bind)
	a.pageKeys(func(mods ui.Modifiers, key ui.Key, def shortcutDefinition, run func()) {
		switch {
		case strings.HasPrefix(def.id, "workspace/open-section-"), strings.HasPrefix(def.id, "terminal/modal-"):
			return
		case def.id == "terminal/toggle", def.id == "terminal/toggle-shifted":
			if a.dialogOpen(true, true) {
				return
			}
			run = c.goToTerminal
		case def.id == "navigation/back":
			run = c.back
		}
		for id, own := range map[string]func(){
			"global/section-next": func() { c.turn(1) }, "global/section-previous": func() { c.turn(-1) }, "global/toggle-sidebar": nil,
		} {
			if ref, ok := keyCommandRefByID(id); ok && ref.logID == def.id {
				if own == nil {
					return
				}
				run = own
			}
		}
		bind(mods, key, def, run)
	})
}

// shortcuts are the card's own keys, which hold on both sides of it.
func (c *terminalsCard) shortcuts(a *app, bind keyBinder) {
	if a.settings.DisableShortcuts || a.dialogOpen(true, true) {
		return
	}
	a.onGlobalKey(bind, "global/terminal-changes", c.keys)
	a.onGlobalKey(bind, "global/terminal-review", c.zoomKey)
}

// turn goes to the next tab, or the one before.
func (c *terminalsCard) turn(delta int) {
	tabs := c.app.cardTabsShown()
	at := slices.Index(tabs, cardTabOf(c.app.workspaceTab))
	c.show(tabs[(at+delta+len(tabs))%len(tabs)])
}

// changesListWidth and codeListWidth are the width of a page's list, which has
// one of its own in the card.
func (a *app) changesListWidth() *float32 {
	if a.onCard != nil {
		return &a.onCard.changesW
	}
	return &a.changesPaneWidth
}

// sideListWidth is that of the pages that share one.
func (a *app) sideListWidth() *float32 {
	if a.onCard != nil {
		return &a.onCard.listW
	}
	return &a.filePaneWidth
}

func (a *app) requestsListWidth() *float32 {
	if a.onCard != nil {
		return &a.onCard.listW
	}
	return &a.changeRequests.listWidth
}

func (a *app) issuesListWidth() *float32 {
	if a.onCard != nil {
		return &a.onCard.listW
	}
	return &a.issues.listWidth
}

func (a *app) graphListWidth() *float32 {
	if a.onCard != nil {
		return &a.onCard.graphW
	}
	return &a.filePaneWidth
}

func (a *app) codeListWidth() *float32 {
	if a.onCard != nil {
		return &a.onCard.codeW
	}
	return &a.code.paneWidth
}

// ---- View ---------------------------------------------------------------

// terminalsBody is the shown terminals with the card beside them.
func (a *app) terminalsBody(st *terminalsState) {
	c := &st.card
	// One split throughout: the terminals are not made again as the card comes
	// and goes.
	card := func() { a.terminalsCardView(st) }
	collapsiblePaneSplitWithAxis(&c.away, "", false, railInset{}, card, paneSplitter{
		value: &c.share, percent: true, strip: func() { a.terminalsCardStrip(st) }, stripWidth: terminalsCardStripW + islandGap,
		draw: func(share *float32, hide, pad func(func()) func()) {
			c.revealSplit(share, hide, pad, func() { a.terminalsPanel(st) }, card)
		},
	})
	// The keyboard goes where it was asked to once that is on screen.
	ui.AfterFrame(safeEvent0(func() {
		if c.toTerminal {
			if target := a.terminalsTarget(); target == nil {
				c.toTerminal = false
			} else if active := target.activeTerminal(); active == nil {
				c.toTerminal = false
			} else if handle := target.terminalDockHandle; handle.Valid() {
				c.toTerminal = false
				target.showTerminalSession(active.id)
			}
		}
	}))
}

// terminalsCardStrip stands for the terminals while the card has their room:
// what their agent is doing, and the way back.
func (a *app) terminalsCardStrip(st *terminalsState) {
	c := &st.card
	// As it slides it is wider than what is in it, which stays at its left.
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Overflow(s.Clip))).Children(func() {
		ui.Column().Style(s.Width(terminalsCardStripW-2), s.Align(s.Center), s.Padding(10, 0), s.Gap(8)).Children(func() {
			// As the folded lists beside it have theirs (terminalsStrip).
			flatIconButton("Back to the terminal", "Back to the terminal", paneCollapsedIcon, 15, 4, nil, c.goToTerminal)
			agentDot(func() agentMark {
				key := st.shownKey()
				return st.markOf(func(entry agentEntry) bool { return entry.terminals == key })
			})
		})
	})
}

func (a *app) terminalsCardView(st *terminalsState) {
	c := &st.card
	ui.DynamicOn(live(func() uint64 {
		if t := c.tabOf(c.app); t != nil {
			return t.id
		}
		return 0
	}), func(id uint64) {
		if card := c.app; id != 0 && card != nil {
			card.cardView(c)
			return
		}
		a.terminalsCardEmpty(st)
	})
}

// terminalsCardEmpty is the card while a folder is read, and where there is none.
func (a *app) terminalsCardEmpty(st *terminalsState) {
	c := &st.card
	cardHeaderIsland(c).Children(func() {
		ui.Text(tr("Folder panel")).Style(s.Grow(1), s.TextColor(s.Palette.TextMuted))
		flatIconButton("Hide the folder panel", "Hide the folder panel", closeIcon, terminalsCardIconSize, 5, nil, func() { c.setOpen(false) })
	})
	islandCard(ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Padding(24))).Children(func() {
		closed := live(func() bool {
			entry := st.entry(st.shownKey())
			return !entry.free && !entry.open && entry.path != "" && c.repository(false) == nil
		})
		shown := func() *app {
			if t := c.repository(false); t != nil {
				return t.app
			}
			return nil
		}
		ui.Text(live(func() string {
			if folder := shown(); folder != nil {
				if folder.state == stateError {
					return folder.errMessage
				}
				return tr("Reading the folder…")
			}
			if closed() {
				return tr("Open the repository to see its changes here.")
			}
			return tr("The folder of this terminal cannot be shown here.")
		})).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
		ui.Show(closed, func() {
			navPrimaryButton(tr("Open repository")).OnClick(handler(func() { a.openTerminalsRepository(st, st.shownKey()) }))
		})
	})
}

// cardView draws this repository's Changes or Editor in the card.
func (a *app) cardView(c *terminalsCard) {
	window := ui.Current()
	a.attachUI()
	a.services = currentServices()
	if a.openExternalURL == nil {
		a.openExternalURL = a.services.OpenURL
	}
	ui.Watch(func() int { return uiRevision().Get() }, safeEvent2(func(_, _ int) { a.followState(window) }))
	root := ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Role(ui.RoleGroup).Label(tr("Folder panel"))
	c.view = root
	a.observeClicks(root)
	ui.AfterFrame(safeEvent0(func() {
		if c.app != a || !root.Valid() {
			return
		}
		if c.takeFocus {
			if c.focusSince.IsZero() {
				c.focusSince = time.Now()
			}
			a.keyboardSectionKnown, a.keyboardSection = true, a.workspaceTab
			if a.keyboardFocus == "" {
				a.keyboardFocus = a.pagePrimaryPane()
				if a.workspaceTab == sectionCode && a.code.active != "" {
					a.keyboardFocus = "code-editor"
				}
			}
			defer func() {
				if root.FocusWithin() || c.toTerminal || time.Since(c.focusSince) > cardFocusWait {
					c.takeFocus, c.focusSince = false, time.Time{}
				}
			}()
		} else if !root.FocusWithin() && !a.dialogOpen(true, true) {
			// The keyboard is in a terminal or in the lists, and stays there.
			a.keyboardFocus = ""
			return
		}
		a.keyboardTextFocus = window.FocusTakesText()
		a.afterKeyboardFrame()
	}))
	root.Children(func() {
		a.cardHeader(c)
		ui.DynamicOn(func() bool { trackUI(); return a.crash != "" }, func(crashed bool) {
			if crashed {
				a.crashView(nil)
				return
			}
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Children(func() {
				ui.DynamicOn(live(func() bool { return cardSection(a.workspaceTab) }), func(here bool) {
					if here {
						a.contentView()
					}
				})
			})
			// The status bar of the repository's own tab, as wide as the card.
			a.statusBar()
		})
	})
}

// cardHeaderIsland is the bar over the card. Its outline and tint are always
// there, so its buttons are not taken for those of the terminals beside it; the
// outline is stronger while the keys go to the card.
func cardHeaderIsland(c *terminalsCard) ui.Element {
	header := islandCard(ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Padding(4, 8)))
	header.Style(themed(func(t *ui.Theme) s.Attr { return s.Background(cardHeaderColor(t)) }), s.Dynamic(func() s.Attr {
		if c.view.Valid() && c.view.FocusWithin() {
			return s.BorderColor(s.Palette.Accent)
		}
		return s.BorderColor(s.Palette.Accent.Alpha(0.55))
	}))
	return header
}

func cardHeaderColor(t *ui.Theme) s.Color { return t.Background.Mix(t.Accent, 0.1) }

// cardPin keeps the card at its folder, or lets it follow the terminals. It leads
// the bar, apart from the tabs: all of them are of the folder it chooses.
func (a *app) cardPin(c *terminalsCard) {
	ui.DynamicOn(live(func() bool { return c.pinned != nil }), func(pinned bool) {
		label := "Keep this folder here"
		if pinned {
			label = "Follow the terminals"
		}
		button := quietButton(5).Label(tr(label)).Tooltip(tr(label)).Checked(pinned).OnClick(handler(func() {
			if c.pinned = nil; !pinned {
				c.pinned = c.tabOf(a)
			}
		}))
		color := s.TextColor(s.Palette.Text)
		if pinned {
			color = s.TextColor(s.Palette.AccentText)
			button.Style(s.Background(s.Palette.Accent), s.Hover(s.Background(s.Palette.Accent)))
		}
		button.Children(func() { ui.Icon(pinIcon).Style(s.FontSize(terminalsCardIconSize), color) })
	})
}

func (a *app) cardHeader(c *terminalsCard) {
	header := cardHeaderIsland(c)
	size := header.Size()
	header.Children(func() {
		a.cardPin(c)
		toolbarSeparator()
		// They scroll in a bar too narrow for them, so that its buttons stay in it.
		tabs := map[int]ui.Element{}
		strip := tabScrollerOn(&c.tabs, cardHeaderColor).Style(s.Overflow(s.ScrollX), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Shrink(1), s.MinWidth(0)).Children(func() {
			ui.For(live(a.cardTabsShown), func(section int) string { return workspaceSectionIDs[section] }, func(section int) {
				named := func() bool {
					trackUI()
					tabs, width := a.cardTabsShown(), size.Get().Width
					at := float32(slices.Index(tabs, section) + 1)
					return width <= 0 || width >= terminalsCardBarW+at*terminalsCardNamedW+(float32(len(tabs))-at)*terminalsCardUnnamedW
				}
				// GitLab's are merge requests, known once the remotes are read.
				ui.DynamicOn(live(func() string { return a.sectionLabel(section) }), func(name string) {
					roomy := func() bool { width := size.Get().Width; return width <= 0 || width >= terminalsCardChosenW }
					tabs[section] = a.cardTab(c, section, name, sectionIcons[section], named, roomy, func() { a.cardTabMark(section) })
				})
			})
		})
		followChosenTab(strip, c.tabs, func() (int, int, ui.Element) {
			section := cardTabOf(a.workspaceTab)
			return section, slices.Index(a.cardTabsShown(), section), tabs[section]
		})
		// What runs makes way before the tabs do.
		ui.Row().Style(s.Grow(1), s.Shrink(1000), s.MinWidth(0), s.Align(s.Center), s.Justify(s.End), s.Gap(6), s.Padding(0, 4)).Children(func() {
			a.workingBadge()
		})
		// As in the header of a repository's own tab.
		ui.Show(live(func() bool {
			return !a.editorOnlyWorkspace() && a.anyHeaderActionVisible("fetch", "pull", "push", "refresh")
		}), func() {
			a.syncButtons()
			a.refreshButton()
			toolbarSeparator()
		})
		flatIconButton("Open in its own tab", "Open in its own tab", openInTabIcon, terminalsCardIconSize, 5, nil, c.shell.openCardTab)
		ui.DynamicOn(live(func() bool { return c.zoom }), func(zoom bool) {
			label, icon := "Enlarge for review", expandIcon
			if zoom {
				label, icon = "Show the terminals again", shrinkIcon
			}
			flatIconButton(label, label, icon, terminalsCardIconSize, 5, nil, func() { c.setZoom(!zoom) }).
				Tooltip(a.keyedTooltip(label, "global/terminal-review"))
		})
		flatIconButton("Hide the folder panel", "Hide the folder panel", closeIcon, terminalsCardIconSize, 5, nil, func() { c.setOpen(false) })
		a.workingLine()
	})
}

// cardTabMark is what a tab says beside its name.
func (a *app) cardTabMark(section int) {
	switch section {
	case sectionChanges:
		ui.Show(live(func() bool { return a.sectionCount(sectionChanges) > 0 }), func() {
			ui.Text(live(func() string { return strconvCount(a.sectionCount(sectionChanges)) })).Style(smallText(1))
		})
	case sectionCode:
		ui.Show(live(a.codeUnsaved), func() {
			ui.Box().Label(tr("Unsaved changes")).Style(s.Width(7), s.Height(7), cornerRadius(4), s.NoShrink(true), s.Background(s.Palette.Warning))
		})
	}
}

func (a *app) cardTab(c *terminalsCard, section int, name string, icon *ui.SVG, named, roomy func() bool, mark func()) ui.Element {
	chosen := func() bool { trackUI(); return cardTabOf(a.workspaceTab) == section }
	tab := navButtonBase().Style(s.Align(s.Center), s.Gap(6), s.Padding(4, 9), s.NoShrink(true),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }), s.Dynamic(func() s.Attr {
			if chosen() {
				return s.Of(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
			}
			return s.Hover(s.Background(s.Palette.SurfaceHover))
		})).Label(trf("Show %s", tr(name))).Tooltip(tr(name)).OnClick(handler(func() { c.show(section) }))
	tab.Children(func() {
		ui.Icon(icon).Style(s.FontSize(14))
		ui.Show(func() bool { return named() || chosen() && roomy() }, func() { ui.Text(tr(name)).Style(s.SingleLine(true)) })
		mark()
	})
	return tab
}

// codeUnsaved says an open file has edits that are not saved.
func (a *app) codeUnsaved() bool {
	for _, document := range a.code.documents {
		if codeDocumentModified(document) {
			return true
		}
	}
	return false
}

// terminalsCardButton opens the card, from the terminals' own bar. Once that is
// open, terminalsFoldButton takes over, at the very end of the bar.
func (a *app) terminalsCardButton(bar ui.Reader[ui.Size]) {
	if a.cardOf == nil {
		return
	}
	c := a.cardOf()
	ui.Show(live(func() bool { return !c.open }), func() {
		label := "Show the folder panel"
		button := compactTextButton(navButtonBase()).Style(s.NoShrink(true), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }), s.Hover(s.Background(s.Palette.SurfaceHover))).
			Label(tr(label)).Tooltip(a.keyedTooltip(label, "global/terminal-changes")).OnClick(handler(func() { c.setOpen(true) }))
		button.Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Icon(cardPanelIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Text))
				ui.Show(func() bool { width := bar.Get().Width; return width <= 0 || width >= terminalsCardButtonW }, func() {
					ui.Text(live(func() string {
						if c.filesOnly() {
							return tr("Files")
						}
						return tr("Files & Changes")
					})).Style(s.SingleLine(true))
				})
			})
		})
	})
}

// terminalsFoldButton folds the terminals away, beside an open card.
func (a *app) terminalsFoldButton() {
	if a.cardOf == nil {
		return
	}
	c := a.cardOf()
	flatIconButton("Collapse the terminals", "Collapse the terminals", paneExpandedIcon, 15, 5, nil, func() { c.setFolded(true) })
}

// terminalsCardDialogs are the dialogs of the repository in the card.
func (a *app) terminalsCardDialogs(topInset s.Attr) {
	st := a.terminals
	if st == nil {
		return
	}
	ui.DynamicOn(live(func() uint64 {
		if t := st.card.tabOf(st.card.app); t != nil {
			return t.id
		}
		return 0
	}), func(id uint64) {
		if card := st.card.app; id != 0 && card != nil {
			card.attachUI()
			card.keyWindow = ui.Current()
			card.fileHistoryDrawer(topInset)
			card.pageDialogs(topInset)
		}
	})
}

// backToTerminalsButton is the way back after the card led to this tab.
func (a *app) backToTerminalsButton() {
	ui.Show(live(func() bool { return a.fromTerminals && a.openTerminalsPage != nil }), func() {
		iconTextButton("Back to the terminal", "Back to the terminal", terminalIcon, false, func() {
			a.fromTerminals = false
			a.openTerminalsPage()
		})
	})
}
