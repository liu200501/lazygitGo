package app

import (
	"context"
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
	"regexp"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/container"
	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/mdeditor"
)

type app struct {
	uiState

	// commitTags is what commitTagMatcher made of the rules in Settings.
	commitTags *commitTagMatcher
	// spinnerGates time the loading indicators that wait before they appear.
	spinnerGates   map[string]*spinnerGate
	markdownImages *markdownImages // pictures of the Markdown preview
	// largeCommits is what each capped file list knows about its commit.
	largeCommits           map[string]*largeCommitState
	largeCommitsGeneration uint64
	// memoryDetails is the panel the status bar's memory readout opens.
	memoryDetails memoryDetailsState
	// undoHintTimerFor is the journal record whose hint expiry is already scheduled.
	undoHintTimerFor string
	// Keyboard state belongs to the UI thread; only stable handles survive builds.
	keyboardDiffCanSelect      bool
	keyboardDiffCanMutateHunks bool
	keyboardTextFocus          bool
	keyboardFocusVisible       bool
	// focusChromeAbove, set by the window, moves the focus from the page's
	// top row of buttons up to the window's tab strip; button is the one it
	// left, which Down on the strip comes back to.
	focusChromeAbove func(button int)
	// regionMemory is where the focus last was in each row of buttons, by
	// the row's place (rowMemoryKey): the arrows and Tab coming back to the
	// row land there. regionFocused is the region that has the focus at the
	// end of the frame, and regionOverlay draws the regions over the page.
	regionMemory  map[string]float32
	regionFocused string
	regionOverlay bool
	// rowButtonRects are the places of the buttons buttonRows index.
	rowButtonRects []ui.Rect
	// homeListRect is where the Home page's list of recent repositories sat.
	homeListRect ui.Rect
	// commandLine is the dialog with what the lazygitgo command can do.
	commandLine        commandLineState
	languageFiles      languageFilesState
	terminalInstalling bool
	// installTerminalCommand installs the macOS terminal command, asking for
	// a password where needed (installCLICommandFromPalette).
	installTerminalCommand func()
	// chromeReturnPane is the pane Up left for the tab strip, when it was
	// not a button: Down from the strip goes back to it.
	chromeReturnPane string
	// focusButtonHad and focusButtonRect are the button that had the focus at
	// the end of the last frame, so the focus is not lost with it when what it
	// did takes it away (trackFocusedButton).
	focusButtonHad     bool
	focusButtonElement ui.Element
	focusButtonRect    ui.Rect
	// paneMaxRefocus asks the maximize button to take the focus again once
	// the layout it changed is drawn (maximizePaneButton).
	paneMaxRefocus          bool
	paneMaxRing             bool // the press came from the keyboard, so the button is ringed
	keyboardLastPaneElement ui.Element
	keyboardLastPane        string
	// keyboardHadChangesList is the Changes list that held the keyboard at
	// the last frame, to take it back if its rows moved away with it.
	keyboardHadChangesList string
	// narrowDiffs holds the diff panes too narrow for two columns.
	narrowDiffs          map[diffPane]bool
	keyboardCurrentGroup string
	keybindingsScope     string
	keybindingsReveal    string
	// refUses counts the refs each short name could mean, for snapshot refUsesSeq.
	refUses            map[string]int
	refUsesSeq         uint64
	keyboardLastList   *listState
	keyboardLineAnchor int
	keyboardCopied     []repository.Commit
	keyboardPanes      []keyboardPane
	keyboardHandles    map[string]*ui.Element
	keyboardFocus      string
	// focusOptions are how focusPendingPane focuses; see focusPaneInPlace.
	focusOptions   []ui.FocusOptions
	keyboardOrigin map[string]string
	// The panes and stops where they sat when last read (layoutKeys): each
	// run of buttons side by side is one keyboard stop. paneEntries are the
	// panes the views made, and keyWindow their window.
	paneEntries    []*paneEntry
	keyWindow      *ui.Context
	buttons        []buttonRec
	buttonRows     []buttonRow
	listPaneIDs    map[string]bool
	keyboardRects  map[string]ui.Rect
	clickPending   bool
	clickX, clickY float32
	quietStop      ui.Element
	// blankFocus is the text-taking control a click on plain space focused
	// only to choose where Tab continues. It keeps ? available until the user
	// types, clicks elsewhere or moves the focus away.
	blankFocus       ui.Element
	recentRowHandles map[string]*ui.Element
	// homeRowStop is the chosen recent repository's row.
	homeRowStop          ui.Element
	keyboardSection      int
	keyboardSectionKnown bool

	opener repositoryOpener
	// gitAvailable is captured by background folder creation and replaceable by
	// deterministic picker tests.
	gitAvailable func() bool
	// detectGit reads the installed Git's presence and version off the UI
	// thread; tests replace it.
	detectGit func(context.Context) repository.GitInfo
	update    func(func())
	// updateChanged applies a background read on the UI thread without
	// repainting when its callback reports that nothing visible changed.
	updateChanged func(func() bool)
	window        *mygo.Window
	// services is refreshed from the active window so keyboard-only actions
	// can use the same clipboard and browser services as pointer actions.
	services uiServices

	path string
	// location is the stable local/SSH identity used by tabs and recents.
	// snapshot.Root remains the native root used by repository operations.
	location       workspace.Location
	state          openState
	snapshot       repository.Snapshot
	session        repository.Session
	repositoryWork repositoryScope
	// connection is what a wake found of the page's connection to its host;
	// sleeping and reconnectRemote are the window's, nil without one.
	connection      remoteConnection
	sleeping        func() bool
	reconnectRemote func()
	// windowShortcut is the window's global shortcut, shared by its pages.
	windowShortcut *windowShortcut
	loginStart     loginStartState
	errMessage     string
	generation     uint64
	cancelOpen     context.CancelFunc
	// clone fields belong to Home's remote-clone form and progress view. The
	// generation invalidates native-picker, progress and completion callbacks.
	cloneOpen              bool
	clonePicker            clonePickerState
	picker                 hostingPicker
	newRequest             newRequestForm
	lookingForRequest      bool // for that of a branch
	requestInbox           requestInboxState
	publish                publishState
	cloneURL               string
	cloneBranch            string
	cloneDestination       string
	cloneParent            string
	cloneDestinationManual bool
	cloneValidationShown   bool
	cloneURLError          string
	cloneBranchError       string
	cloneDestinationError  string
	// cloneModeChoice is the translated label of the chosen clone mode; the
	// depth, single-branch and sparse fields only apply to some modes.
	cloneModeChoice   string
	cloneDepth        string
	cloneSingleBranch bool
	cloneJJ           bool
	cloneSparse       string
	cloneDepthError   string
	cloneSparseError  string
	cloneError        string
	cloneProblem      cloneProblem
	cloneProgress     repository.CloneProgress
	// cloneElapsed is how long the clone has run, renewed each second.
	cloneElapsed string
	// cloneOutput is what Git wrote, a line for each phase and its progress.
	cloneOutput     []repository.CloneProgress
	cloneOutputOpen bool
	cloneGeneration uint64
	cancelClone     context.CancelFunc
	// cleanFork belongs to the Clean Fork form (upstream code copied into a new
	// repository with one root commit, with the upstream source remembered).
	cleanFork       cleanForkFormState
	pickerStacked   bool
	pickerPathFocus ui.Element
	// offerInitPath is the folder the picker offers to initialize, because
	// it holds no Git repository yet.
	offerInitPath string
	// plainRemote is the SSH folder open without Git, while this tab shows one.
	plainRemote *plainRemoteFolder
	// createdFolderGitOfferPath is a just-created empty local folder. Once its
	// Editor workspace opens, a notification offers to initialize Git there.
	createdFolderGitOfferPath string
	// The tab hooks connect the app to the window around it, and are nil
	// when it runs on its own (tests), which hides the tab controls.
	//
	// openTab opens a repository in a page of its own. openTerminalTab also
	// reveals that page's integrated terminal once its repository is ready.
	// openHomeTab shows the picker in one, claimOpen reports that an open was
	// taken over by an existing page or the window's cap, and closeTab gives
	// this app's page up.
	openTab               func(path string, policy openPolicy)
	openOverviewCommitTab func(path string, commit repository.Commit)
	overviewCommitTarget  repository.Commit
	// openRequestTab shows a request in its repository's tab. requestTarget is
	// the one the next opened repository starts on.
	openRequestTab  func(path string, item forge.ChangeRequest)
	requestTarget   *forge.ChangeRequest
	linkTarget      *deepLinkTarget // what a lazygitgo:// link leads to
	openTerminalTab func(path string)
	// openTabRunning opens a repository in a page and runs command in its
	// terminal; runOnReady holds that command until the page is open.
	openTabRunning func(path, command string)
	runOnReady     string
	// noticeOnReady tells something once the page is open: a change of page
	// closes the notices of the one before.
	noticeOnReady func()
	// openEditorTab opens a repository in a page of its own, on its editor.
	openEditorTab func(path string)
	// openEditorFile opens a file of another repository in its tab's editor.
	openEditorFile func(repository, file string)
	openHomeTab    func()
	claimOpen      func(path string) bool
	closeTab       func()
	// Legacy Overview requests open Timeline in the single Workbench tab.
	// overview points at workbench.groups only while Timeline is selected.
	openOverviewTab func(id string, intent overviewIntent)
	overview        *overviewState
	// openWorkbenchTab shows the Workbench page. workbench is non-nil only on
	// that tab's app, which is what marks the page as Workbench rather than the
	// picker. workbenchRemember hands the shell what to reopen it with, and
	// workbenchIsOpen says whether a tab already shows a worktree.
	openWorkbenchTab func()
	workbench        *workbenchState
	// openTerminalsPage shows the Terminals page; terminals is non-nil only on
	// that tab. terminalsRunning counts the shells of every repository.
	openTerminalsPage func()
	// terminalAddress says that a text is the ID of a terminal that runs, and
	// shows that one if asked to.
	terminalAddress func(id string, show bool) bool
	// renameSpace names the terminal workspace this app holds.
	renameSpace      func(string)
	terminals        *terminalsState
	terminalsRunning func() int
	// otherTerminals are the shells on every page that the given ones, kept in
	// the background, leave out, and what ends them.
	otherTerminals func(kept []termhost.Info) (count int, end func())
	// terminalsEnded takes the shells that the user ended all at once off every
	// page.
	terminalsEnded func([]termhost.Info)
	// bringBackTerminals opens the terminals of a copy that are missing.
	bringBackTerminals func(terminalBackup) int
	// terminalPrefixDoes runs what follows the prefix key and is the window's.
	terminalPrefixDoes func(name string)
	// terminalsLeft says a page still has terminals of the repository.
	terminalsLeft func(root string) bool
	// agentMarkOf is the most pressing mark of the page's shells that match, and
	// terminalNotifies takes a notification a program in one asks for.
	agentMarkOf func(func(*terminalSessionState) bool) agentMark
	// agentKindOf is the agent in a shell of the page.
	agentKindOf func(session uint64) agents.Kind
	// terminalShells are the terminals of every repository, to measure.
	terminalShells   func() []terminalShell
	terminalNotifies func(session uint64, title, body string)
	// onCard is set while the Terminals page's card shows this repository, and
	// cardOf is that card. fromTerminals is set after the card led to this tab.
	onCard        *terminalsCard
	cardOf        func() *terminalsCard
	fromTerminals bool
	// cardOnly is set while the repository is read for the card alone, without
	// a tab of its own (terminals_card_folder.go).
	cardOnly bool
	// shareSettings passes saved settings on to what shows beside this app.
	shareSettings func()
	// showOwnTab brings this app's tab forward.
	showOwnTab func()
	// releaseTerminals takes a repository's shells back from the Terminals page.
	releaseTerminals  func(root string)
	workbenchRemember func(workbenchMemory)
	workbenchIsOpen   func(path string) bool
	// Shell-owned workflows are hooked rather than stored MyGo elements or
	// contexts, keeping standalone app tests independent of window chrome.
	shellOverlayOpen   func() bool
	showActivityCenter func()
	showContributors   func(query string)
	showCommandPalette func()
	showFileSearch     func()
	// flitRoot is flitRootOf with its links resolved.
	flitRootOf, flitRoot string
	recordHistorySearch  func(repository.HistoryChangeQuery)
	// recordLineHistory saves a line history in the palette's Recent list, and
	// showLineHistoryRecent opens that list on the line histories.
	recordLineHistory     func(path string, first, last int, ref string)
	showLineHistoryRecent func()
	// lineHistoryCache keeps the line histories read lately, so opening one
	// again does not ask Git again.
	lineHistoryCache   map[string]lineHistoryCached
	lineHistoryOrder   []string
	invokeCommand      func(commandID) commandInvokeResult
	resolveCommand     func(commandID) commandState
	openActivityTarget func(activityTarget) activityOpenResult
	// onRecentRenamed carries a name given to one page's repository to the
	// window's other pages, so a pill, a card, and the next opening agree.
	onRecentRenamed func(path, name string)
	// onRecentInMore does so for a card moved under More, or out of it.
	onRecentInMore func(path string, inMore bool)
	// onRecentTabColor does so for the color of a repository's tab.
	onRecentTabColor func(path, hex string)
	// onHostingAccessChanged shares edited named profiles and bindings across
	// open tabs without writing tokens into their settings.
	onHostingAccessChanged func()
	// onIssueTrackersChanged shares the issue trackers and choices likewise.
	onIssueTrackersChanged func()
	// jjPathEdited is set by the settings until they are closed.
	jjPathEdited bool
	// onGitToolsChanged shares the git-lfs location with every tab and has
	// them reload, so a new path works on any page at once.
	onGitToolsChanged func()
	// onSettingsReplaced shares settings that were changed as a whole with every
	// tab, and latestSettings are those of the tab on screen.
	onSettingsReplaced func(languageServers bool)
	latestSettings     func() appSettings
	// externalRefresh lets the shell limit filesystem-triggered reads to the
	// page the user can see. Nil means a standalone app refreshes directly.
	externalRefresh func()
	// repositoryWatchActive lets the shell retire the watcher of a background
	// page. An app outside the shell watches its repository while open.
	repositoryWatchActive func() bool
	// cacheOpenRoots reports every open tab's repository root, so reclaiming
	// caches for a forgotten card never deletes data another tab is using.
	cacheOpenRoots func() []string
	// forgetRepositoryRecords removes the palette history and settings entries
	// kept for repositories that left the recent list; the shell sets it.
	forgetRepositoryRecords func(paths []string)
	// onCachesCleared lets the shell cancel and invalidate every tab's index
	// when the user clears cache, before or after the affected files are removed.
	onCachesCleared func()
	// onFlitPreferenceChanged cancels every tab's builders for the same local
	// repository before its cache is deleted, including non-visible tabs.
	onFlitPreferenceChanged func(canonicalRoot string)

	// term owns the shared dock's shells, tabs, splits, edge and restored size.
	term terminalState
	// terminalApplied is what the open terminals last received from the
	// terminal settings, so a change retunes them once.
	terminalApplied terminalAppliedSettings
	// termPreview is the Settings page's static terminal sample.
	termPreview terminalPreviewState
	// openTerminalOnReady belongs to this tab only. A new open or failed open
	// cancels it so an earlier worktree request cannot target another root.
	openTerminalOnReady bool
	// filesToOpenOnReady are files dropped before there was a repository to
	// open them in.
	filesToOpenOnReady []string

	// remoteTransfers owns this page's lazy transfer manager and all of its
	// callbacks. The shell closes it before replacing or shutting down a page.
	remoteTransfers remoteTransferUIState
	// localTransfers tracks independent cancellable native-drop imports.
	localTransfers localTransferUIState

	// pathUserData caches the per-user directory the history is stored in,
	// "" until a window exists to resolve it from. pathCache holds reproducible
	// data such as Flit shards outside every repository working tree.
	pathUserData       string
	pathCache          string
	cacheCleanupBusy   bool
	cacheCleanupSerial uint64
	cacheUsage         cacheUsageState
	cacheRepositories  cacheRepositoriesState
	authorAvatars      *authorAvatarStore
	// notices are the system's notifications and work what goes on, which the
	// tabs share. actionWork is the running action's part of it, and
	// actionKind what the next one is when its message does not tell.
	notices            *desktopNotices
	work               *workTracker
	actionWork         *longWork
	actionKind         workKind
	recentRepositories []recentRepository
	// historyLoading and historyLoaded keep filesystem reads away from
	// picker creation and rendering. Results join the UI-owned history only
	// through update, preserving renames and openings made while it reads.
	// recentNameOverrides also retains a cross-tab rename whose target card has
	// not arrived from that tab's delayed history read yet.
	historyLoading bool
	historyLoaded  bool
	// recentStored are the cards as they were saved, which hold the list's
	// place on Home from historyStarted until the read is over.
	recentStored        []recentRepository
	historyStarted      time.Time
	historyRevision     uint64
	recentNameOverrides map[string]string
	// recentMoreOverrides does the same for the cards moved under More, and
	// recentMoreOpen says More is unfolded.
	recentMoreOverrides map[string]bool
	recentMoreOpen      bool
	// recentFilter narrows the rows by their display name or path.
	// visibleRecent holds original history indices for the filtered list, so
	// opening, renaming, and removing a match always affect the right entry.
	recentFilter string
	// recentSortByName and recentSortReversed order the list as its
	// options say. The zero values are the original order: last opened, newest
	// first.
	// startSectionOnce is the section the next opened repository starts on, as
	// section+1, 0 for none: the Open in editor buttons use it once to land on
	// the Code page instead of the start page the settings choose.
	startSectionOnce int
	// startFileOnce is the file the next opened repository shows in the editor.
	startFileOnce string
	// newWorktreeOnce shows the form for a new worktree once the repository is open.
	newWorktreeOnce bool
	// menuShowing is set while a context menu is open. A refresh landing then
	// would rebuild the row the menu belongs to and close it, so refreshes
	// wait; codeFilesDeferred says the file list is owed one.
	menuShowing        bool
	codeFilesDeferred  bool
	recentSortByName   bool
	recentSortReversed bool
	// recentCompact is the recent list's view of a line per repository, and
	// recentMarked says the arrows have chosen one, which is marked from then on.
	recentCompact  bool
	recentMarked   bool
	visibleRecent  []int
	selectedRecent int
	revealRecent   bool
	homeWorktrees  homeWorktreePickerState

	// settings is the persisted preferences the settings modal edits.
	settings       appSettings
	settingsLoaded bool
	settingsUI     settingsUIState
	ssh            sshUIState
	lsp            languageServerUIState

	// SSH profiles persist in settings, but their credentials never do. These
	// dependencies and session secrets outlive any individual picker or form.
	sshCreateEntry    func(context.Context, sshworkspace.Profile, string, string, bool) (sshFolderListing, error)
	sshDeleteEntry    func(context.Context, sshworkspace.Profile, string, string) (sshFolderListing, error)
	sshBrowseFolder   func(context.Context, sshworkspace.Profile, string, bool) (sshFolderListing, error)
	sshSecretBackend  sshKeychain
	sshSessionSecrets map[string]string
	sshSecretsMu      sync.RWMutex
	sshTestConnection func(context.Context, sshworkspace.Profile, sshProfileSecrets) error
	// The shell supplies the process-wide updater to each tab. Tests and
	// standalone app views keep harmless defaults.
	checkForUpdates func()
	updateInfo      func() appUpdateInfo
	// keybindingsOpen shows the shortcut reference, with the switch that
	// turns every shortcut off; keybindingFilter narrows its list.
	keybindingsOpen bool
	// whatsNewOpen shows the features worth a try.
	whatsNewOpen bool
	// effectEditor adds or changes a background effect of the user's own.
	effectEditor effectEditorState
	// effectsManagerOpen is the list of those effects on show.
	effectsManagerOpen bool
	// homeCleared leaves only the background of Home on screen.
	homeCleared bool
	newsIntro   newsMotion
	// docsOpen shows the documentation, at docsPage, in docsLanguage (empty
	// follows the interface). The rest is the state of its chapter list.
	docsOpen  bool
	docsGuide int
	docsPage  docsPage
	// docsDocument is the chapter's text on screen.
	docsDocument           *mdeditor.Document
	docsLanguage           string
	docsQuery              string
	docsNavWidth           float32
	docsNavCollapsed       bool
	keybindingsCurrentOnly bool
	// keybindingsFocusFilter takes the keyboard into the list's filter as it
	// opens, from the Home folder path, whose focus would else stay behind it.
	keybindingsFocusFilter bool
	keybindingFilter       string
	keyEdit                keyEditState
	// lastInputPointer is true while the latest key or click in a pane was a
	// click, so a click that activates something is not logged as a key press.
	lastInputPointer bool
	// keyServices are the toolkit services of the latest frame, for keyboard
	// commands that need the clipboard.
	keyServices uiServices
	// commandLogOpen shows every Git command the session ran and what it
	// printed; commandLog is that record, nil until a repository opens.
	// openExternalURL launches external URLs in the user's desktop browser,
	// never on an SSH server. Header capture binds this to a live UI service.
	openExternalURL func(string)
	// webReachable remembers hosts whose web page answered, by host, for a few
	// minutes, so repeated Open on remote clicks do not probe every time.
	webReachable      map[string]time.Time
	commandLogOpen    bool
	commandLog        *repository.CommandLog
	commandLogVisible atomic.Bool
	// paletteOutputVisible is set while the command palette shows this app's
	// shell-command output, which then needs the same live repaints as the log.
	paletteOutputVisible atomic.Bool
	// commandLogFramePending coalesces output bursts into one queued UI
	// publication, which checks tab and modal visibility when it runs.
	commandLogFramePending atomic.Bool
	// Custom shell jobs have one owner and a real context so closing a
	// repository cannot leave a job running against a different checkout.
	customCommandSeq     uint64
	customCommandRunning bool
	// hooksRun is what the push hooks keep while the app runs.
	hooksRun            hooksRuntime
	customCommandCancel context.CancelFunc
	customCommandDone   chan struct{}
	// commandLogUser selects the user's commands instead of background Git.
	// Query, status, source and time range narrow that section independently.
	// The clock is replaceable only by deterministic real-geometry tests.
	commandLogUser bool
	// commandLogKeys narrows the user section to the keys pressed.
	commandLogKeys          bool
	commandLogNotifications bool
	// commandLogHooks shows the history of the push hooks in the command log.
	commandLogHooks   bool
	notificationQuery string
	commandLogQuery   string
	commandLogStatus  string
	commandLogSource  string
	commandLogRange   string
	commandLogClock   func() time.Time
	// Pagination controls only how many already-recorded matches are rendered.
	// Expansion is user-scroll driven and never performs I/O in a frame.
	commandLogLimit     int
	commandLogList      listState
	commandLogExpanded  map[uint64]bool
	commandLogCollapsed map[uint64]bool
	// commandLogScroll belongs to the document, not one command entry.
	// commandLogReveal is a one-shot, identity-bound scroll request.
	commandLogScroll *ui.ScrollState
	commandLogReveal *commandLogFailureTarget
	// commandPromptOpen shows the one-off shell command line that ':' opens;
	// commandPromptText holds what the user typed into it.
	commandPromptOpen bool
	commandPromptText string
	// lastAutoFetch throttles background fetches per app instance.
	lastAutoFetch time.Time
	// lastFetched is when every remote was last fetched successfully.
	lastFetched time.Time
	// confirm is the question a destructive action asked, drawn over the
	// window until the user answers it.
	confirm *confirmRequest
	// pendingToasts are the notifications queued by actions, shown on the
	// next frame. The shell keeps a separate history for each workspace.
	pendingToasts         []appToast
	activeToasts          map[string]int
	notificationHistories map[string]*notificationHistory
	// activityNotices is an explicit, bounded session projection for important
	// events with no canonical command/journal/agent/transfer record.
	activityNotices   []activityNotice
	activityNoticeSeq uint64
	// pendingForget is a repository whose entry the picker's context menu
	// removed, applied at the top of the next build pass: a menu must not
	// rewrite the list a pass is reading.
	pendingForget string
	// recentMulti shows a checkbox on every recent folder; recentPicked holds
	// the ones checked, for removing them together.
	recentMulti             bool
	recentPicked            map[recentHistoryKey]bool
	pendingForgetEditorOnly bool
	// pendingRename is the name a card was given, and the repository it
	// belongs to, applied at the top of the next build pass for the same
	// reason.
	pendingRename     bool
	pendingRenamePath string
	pendingRenameName string
	// showRenameRecent and its fields are the modal that names a card of the
	// picker, or a page's repository: the repository's own label, not its
	// folder. renameRecentFromTab tells the modal which of the two asked.
	showRenameRecent    bool
	renameRecentPath    string
	renameRecentName    string
	renameRecentFromTab bool
	// crash is the message of a fault caught while building a frame. While
	// it is set the window draws the safe screen instead of the app, so a
	// fault in one pane leaves a way out rather than closing the window.
	crash string

	selectedFile  int
	filePaneWidth float32
	// changesPaneWidth is the Changes page's own list width, which starts as
	// wide as the Editor's file list.
	changesPaneWidth float32
	// filePaneCollapsed hides the Changes list so its selected file can use
	// the full workspace. A narrow restore rail remains at the left edge.
	filePaneCollapsed bool
	// workspacePaneCollapsed independently remembers the primary list state
	// of every other workspace page; collapsing History must not also hide
	// Graph's list when the user switches pages.
	workspacePaneCollapsed [workspaceSectionCount]bool
	// The Changes list as built this frame: a section header, then the files
	// of that section. selectedFile indexes it, so it may point at a header
	// until the next frame moves it to the first file. mergeRows, stagedRows
	// and changesRows are the sections the lists below show; the sections
	// scroll on their own so each header stays fixed while its files move.
	changeRows  []changeRow
	mergeRows   []changeRow
	stagedRows  []changeRow
	changesRows []changeRow
	// mergeList, stagedList and fileList are the section lists; their
	// selected indices are local to the section, and filesView keeps
	// selectedFile, the index into changeRows every action reads, in step
	// with whichever list the user moved.
	mergeList       listState
	stagedList      listState
	fileList        listState
	mergeSelected   int
	stagedSelected  int
	changesSelected int
	// fileSearch filters the Changes list by file path, and ignoreUntracked
	// leaves untracked files out of it.
	fileSearch         string
	ignoreUntracked    bool
	changesFiltersOpen bool
	// startSectionChoice is the text of the Settings selector for the page a
	// repository opens on.
	startSectionChoice string
	fileStatusFilter   changesStatusFilter
	changeRowsMemo     changeRowsMemo
	changeGuidesMemo   [3]changeGuidesMemo
	changeSectionsMemo changeSectionsMemo
	// review owns content-current review marks, filtering and asynchronous
	// publication identity as one feature state.
	review       reviewUIState
	fileTreeMode bool
	// fileTreeCollapsed scopes directory folds by pane, so the same path in
	// Changes and a commit can be expanded independently.
	fileTreeCollapsed map[string]bool
	mergeExpanded     bool
	stagedExpanded    bool
	changesExpanded   bool
	// changesTopHeight is the room the merge and staged lists take above the
	// changes, which the line under them drags. Until the user drags it, the
	// height follows the sections' files; after, it keeps where the user left
	// it as files come and go.
	changesTopHeight float32
	changesTopAuto   bool
	// mergeHeight is the room the Merge Changes section takes within that
	// top room, with a line under it the user drags. Until the user drags it,
	// it follows the conflicted files; after, it keeps where the user left
	// it as files come and go.
	mergeHeight  float32
	mergeAuto    bool
	mergeCheck   branchMergeCheck
	navPaneWidth float32
	// navPaneCollapsed hides the workspace section list while keeping the
	// active section on screen and a narrow restore rail within reach.
	navPaneCollapsed bool
	// layoutBase is the layout as this page last shared it with the window, so
	// that only what the user changes here is remembered.
	layoutBase     map[string]layoutValue
	workspaceTab   int
	resume         workspaceResume
	cockpit        cockpitUIState
	changeRequests changeRequestsUIState
	actions        githubActionsUIState
	releases       githubReleasesUIState
	issues         issuesUIState
	// lastRemoteContainers is the tab of the remote dialog used last.
	lastRemoteContainers bool
	// listPlaces and listContainersAt replace the engines' contexts in tests.
	listPlaces       func(context.Context) []container.Place
	listContainersAt func(context.Context, container.Place) ([]container.Container, error)
	// containersAfterSettings lists the containers again once Settings closes.
	containersAfterSettings bool
	// listContainers replaces asking Docker and Podman, in tests.
	listContainers func(context.Context) ([]container.Container, error)
	// draftEditors are the writing boxes' block editors, by box, and
	// writingSource says they show the Markdown instead.
	draftEditors  map[string]*draftEditor
	writingSource bool
	// draftFiles are the files added to drafts not yet posted.
	draftFiles draftFileStore
	// uploadKinds is what the server takes in a draft, and hostingAccessRevision
	// counts the changes to the access it is asked with.
	uploadKinds           uploadKindsState
	hostingAccessRevision int
	commentPictures       pictureCache
	// smallToolbarActions makes the buttons drawn through renderActionControl
	// smaller while the conflict toolbar is being built.
	smallToolbarActions bool
	hostingAccess       hostingAccessUIState
	issueTrackerEdit    issueTrackerEditState
	hostingToolPaths    hostingToolPathsUIState
	gitLFSPathDialog    gitLFSPathUIState
	lfs                 lfsUIState
	jjPathDialog        jjPathUIState
	sudo                sudoUIState
	// detailPin is the last file the detail pane showed, kept while a folder is
	// selected so folding folders does not clear the diff.
	// detailHidden says the file the detail pane keeps showing is in a section
	// folded shut, so no row is chosen at all.
	detailHidden bool
	detailPin    *changeRow
	// changedPaths caches the set of changed paths for one snapshot.
	changedPaths    map[string]bool
	changedPathsSeq uint64
	// actionSource and actionSourceStart name the header button that started the
	// action running now, so that button can show a spinner while it works.
	actionSource      string
	actionSourceStart time.Time
	gitLFSNoticeShown bool
	wslNoticeShown    bool
	// code owns the repository explorer, persistent editor documents and
	// workspace search independently of the diff-specific file editor.
	code codeState
	// remoteWrites orders physical saves independently of editor lifetime, so
	// a retired request cannot overwrite its replacement after a reopen.
	remoteWrites remoteWriteCoordinator
	// navSelected is the sidebar row the active section shows, which differs
	// from workspaceTab once sections are hidden.
	navSelected  int
	navList      listState
	commitList   listState
	commitPlaces map[int]commitPlace
	// commitFallback is the commit chosen for the user on entering a commit
	// mode that lacks the one chosen in the other.
	commitFallback string
	selectedCommit int
	// History's Rebase mode reads OperationState.Steps directly. A marked
	// base is session-local UI state and always stores Git's full commit ID.
	rebaseModalOpen      bool
	markedBaseCommit     repository.Commit
	rebaseStepList       listState
	selectedRebaseStep   int
	rebaseTargetRef      string
	rebaseDraft          *repository.RebasePlan
	rebasePlan           *repository.RebasePlan
	rebasePlanText       string
	rebasePlanEditorOpen bool
	rebasePlanLoading    bool
	rebasePlanError      string
	rebasePlanToken      uint64
	commitSelectionMode  bool
	commitSelectionScope string
	tagSelectionMode     bool
	tagSelection         map[string]bool
	stashSelectionMode   bool
	stashChecked         map[string]bool
	commitSelection      map[string]bool
	// Batch selection on the Branches page: the local branch names and the
	// remote branches (as origin/main) that are checked.
	branchSelectionMode   bool
	branchSelection       map[string]bool
	remoteBranchSelection map[string]bool
	// commitsMore says the commit list has another page below it; loading
	// and error are that read's own state, and token drops one a newer
	// snapshot or page replaced.
	commitsMore    bool
	commitsLoading bool
	commitsError   string
	commitsToken   uint64
	commitsCancel  context.CancelFunc
	// The History filter narrows the commit list with Git's own search: what
	// the list shows, the draft the modal edits, and the matches, which page
	// in by asking for a larger limit as the list reaches its end. The Graph
	// keeps its own, so narrowing one page leaves the other whole.
	historyFilter commitQuery
	graphFilter   commitQuery
	// historyFoldedDays folds a day's commits in History down to its heading;
	// historyFoldRev invalidates the cached rows after a heading is toggled.
	historyFoldedDays map[string]bool
	historyFoldRev    uint64
	historyFoldCache  historyFoldCache
	graphLayoutCache  graphLayoutCacheState
	// changeReveal is the changes list to scroll to the chosen file.
	changeReveal *listState
	// fileStatsCancel stops the counting of changed lines under way.
	fileStatsCancel context.CancelFunc
	// historyTopological is set once the Graph has asked the session to read
	// commits parents-after-children; it lasts as long as the session.
	historyTopological bool
	// graphHeadSeen is the HEAD commit the Graph last selected and scrolled to,
	// so a checkout moves the selection once and the user's own choices stay.
	graphHeadSeen string
	// graphHeadWanted is the HEAD commit it is to go to, and graphHeadMoves how
	// often the user had scrolled by then: once they scroll, it does not.
	graphHeadWanted string
	graphHeadMoves  uint64
	// graphTrace is the commit whose line the Graph highlights, if any.
	graphTrace graphTraceState
	// graphPan and graphPaneSize place the Graph's window onto its lanes,
	// and graphFocused is what it last panned to show.
	graphPan      float32
	graphPaneSize ui.Reader[ui.Size]
	graphFocused  graphFocus
	// graphReordered says the next Graph rows come in a newly chosen order.
	graphReordered bool
	// terminalDockHandle identifies the terminal dock's root control across
	// frames, so the app can tell whether the dock owns the keyboard.
	terminalDockHandle ui.Element
	branchVisibleCache filteredCache
	reflogVisibleCache filteredCache
	// The reflog filter dialog: the draft it edits, the filter in force, a
	// counter that tells the cache the filter changed, and the rows it left.
	reflogFilterOpen bool
	worktreeChanges  worktreeChangesState
	worktreeCommits  worktreeCommitsState
	worktreeStatuses *worktreeStatusRead
	// diffThemeFor and diffTheme keep the softened diff colors between frames, so
	// the viewers see one theme rather than a new one each time.
	diffThemeFor string
	// syntaxCached is the code theme of the palette whose signature is syntaxCachedFor.
	syntaxCached    *editor.Theme
	syntaxCachedFor string
	diffTheme       *editor.Theme
	// effectThemes are the see-through variants of code themes, by theme.
	effectThemes map[*editor.Theme]*editor.Theme
	// The filters of the tag, stash, worktree and submodule lists.
	// jsonEditors are the editors behind the JSON fields, one for each field.
	jsonEditors          map[*string]*jsonEditorState
	tagFilterState       listFilterState
	stashFilterState     listFilterState
	worktreeFilterState  listFilterState
	submoduleFilterState listFilterState
	reflogFilterDraft    reflogFilter
	reflogFilterApplied  reflogFilter
	reflogFilterSeq      uint64
	reflogFilterRows     reflogFilterCache
	remoteVisibleCache   filteredCache
	filePathsMemo        map[filePathsMemoKey][]string
	fileTreeRowsMemo     map[fileTreeRowsMemoKeyType][]fileTreeRow
	// filterOpen is the commit filter modal, for History, the Graph, or a
	// branch's commit list; filterTarget is the section it was opened from.
	historyChanges historyChangesState
	lineHistory    lineHistoryState
	absorb         absorbState
	commitSplit    commitSplitUIState
	health         healthUIState
	rangeDiff      rangeDiffState
	filterOpen     bool
	// filterRawOpen unfolds the filter's raw revisions field.
	filterRawOpen bool
	savedFilters  savedFilterUI
	filterTarget  int
	// authors are the repository's commit authors the filter offers, read
	// when the modal opens or is refreshed.
	authors           []string
	authorsLoading    bool
	authorsError      string
	authorsToken      uint64
	branchList        listState
	branchSearch      string
	selectedBranchRow int
	// selectedRemoteRef is the remote branch chosen on the Branches page, as
	// origin/main, or "" while a local branch is.
	selectedRemoteRef string
	// branchRowsCache holds the Branches list rows; branchGroupCollapsed says
	// which group is folded: 0 the local branches, 1 the remote ones.
	branchGroupsCache branchGroups
	branchRemoteList  listState
	branchRemoteSel   int
	branchLocalHeight float32
	// The Branches filter (view_branch_filter.go): its dialog, the filter in
	// force, and the tips of the branches it filters by.
	branchListFilterOpen    bool
	branchListDraft         branchListFilter
	branchListFilterApplied branchListFilter
	branchRowsVersion       int
	branchTools             branchToolsState
	descriptionModal        commitDescriptionModalState
	branchTips              map[string]repository.BranchTip
	branchTipsSeq           uint64
	branchTipsLoading       bool
	branchTipsError         string
	branchTipsToken         uint64
	branchGroupCollapsed    [2]bool
	selectedBranch          int
	// sectionSearch gives the window-wide / shortcut a stable focus target
	// for the active panel. remoteBranchSearch is the second search in Remotes.
	sectionSearch      [workspaceSectionCount]ui.Element
	remoteBranchSearch ui.Element

	// Selecting a branch reads its commits without checking it out, then the
	// files and diff of the commit chosen from them.
	branchCommits            []repository.Commit
	branchCommitsBranch      string
	branchCommitsLoading     bool
	branchCommitsLoadingMore bool
	branchCommitsError       string
	branchCommitsMoreError   string
	branchCommitsMore        bool
	branchCommitsLimit       int
	branchCommitsToken       uint64
	// branchPage is what the Branches page reads in, ended as it is left.
	branchPage           branchPageWork
	branchFilter         repository.CommitFilter
	branchFilterDraft    repository.CommitFilter
	branchCommitList     listState
	selectedBranchCommit int
	// branchCommitsKeep is the commit a quiet refresh keeps chosen when it
	// reads the branch's commits again, and branchCommitFilesKeepPath the
	// file it keeps chosen within that commit. They are empty otherwise.
	branchCommitsKeep string
	// branchCommitReveal is a commit to scroll to once the branch is read.
	branchCommitReveal          string
	branchCommitFilesKeepPath   string
	branchCommitDetailMessage   commitMessageDetailState
	branchCommitFiles           []repository.CommitFile
	branchCommitFileRows        []fileTreeRow
	branchCommitFileList        listState
	selectedBranchCommitFileRow int
	selectedBranchCommitFile    int
	// Branch details use the same two layouts as History, with independent
	// divider positions and collapse state for this separate commit selection.
	branchCommitFilesHeight    float32
	branchCommitFilesWidth     float32
	branchCommitFilesCollapsed bool
	branchCommitFilesLoading   bool
	branchCommitFilesError     string
	branchCommitFilesHash      string
	branchCommitDiffState      *editor.DiffState
	branchCommitDiffMedia      *mediaReview
	branchCommitDiffLoading    bool
	branchCommitDiffError      string
	branchCommitDiffHash       string
	branchCommitDiffPath       string
	branchCommitDiffPatch      string
	branchCommitToken          uint64
	branchCommitPanePercent    float32
	branchCommitsWidth         float32
	branchCommitsCollapsed     bool
	branchCommitsHeight        float32
	branchCommitsStacked       bool
	stackSync                  stackSyncUIState
	performance                performanceUIState
	branchFullscreen           bool
	branchHeaderHeight         float32
	// branchHeaderAuto is the height the summary last fitted itself to; a height
	// that differs is one the user dragged to, which is then left alone.
	branchHeaderAuto        float32
	branchHeaderManual      bool
	remoteList              listState
	remoteFilter            string
	selectedRemoteRow       int
	selectedRemote          int
	remoteBranches          listState
	remoteBranchFilter      string
	selectedRemoteBranchRow int
	selectedRemoteBranch    int
	stashList               listState
	journal                 journalView
	jump                    keyboardJump
	journalReveal           string
	journalNotice           string
	stashFilter             string
	selectedStashRow        int
	selectedStash           int
	stashFiles              []repository.CommitFile
	stashFileRows           []fileTreeRow
	stashFilesHash          string
	stashFilesHeight        float32
	stashFilesWidth         float32
	stashFilesCollapsed     bool
	stashDetailMessage      commitMessageDetailState
	stashFilesLoading       bool
	stashFilesError         string
	stashFileList           listState
	selectedStashFileRow    int
	selectedStashFile       int
	tagList                 listState
	tagFilter               string
	selectedTagRow          int
	selectedTag             int
	tagDetails              tagDetailsUIState
	worktreeList            listState
	worktreeFilter          string
	// worktreeSizes is what each worktree folder weighed when last measured,
	// worktreeSizing the folders being measured now.
	worktreeSizes        map[string]worktreeSize
	worktreeSizing       map[string]bool
	selectedWorktreeRow  int
	selectedWorktree     int
	submoduleList        listState
	submoduleFilter      string
	selectedSubmoduleRow int
	selectedSubmodule    int
	reflogList           listState
	reflogFilter         string
	selectedReflogRow    int
	selectedReflog       int
	operationDetail      operationDetail
	// An operation's commits beside their files and diff, or above them.
	operationCommitsWidth float32
	operationCommitsAbove bool
	// The files of an operation's commit beside, or above, their diff.
	operationFilesWidth     float32
	operationFilesHeight    float32
	operationFilesCollapsed bool
	// Reflog pages are appended from Git only after the list reaches its end.
	reflogMore    bool
	reflogLoading bool
	reflogError   string
	reflogToken   uint64

	diffState *editor.DiffState
	diffMedia *mediaReview
	diffKey   string
	diffKind  string
	// diffPatch is the diff the pane shows, kept so a selection of its lines
	// can be turned into the partial patch that stages or unstages them.
	diffPatch string
	// diffWhole is diffPatch with its whole file, when the viewer shows that.
	diffWhole   string
	diffLoading bool
	// diffStale is the diff last on screen, shown while the next one is read
	// so choosing a file does not flash a spinner (keepStaleDiff).
	diffStale           *editor.DiffState
	diffStaleGeneration uint64
	diffError           string
	diffResumeHunk      *int
	keepPending         *pendingKeep
	// actionDetail is the second line of the next repository action's success
	// notice; the action takes it when it starts.
	actionDetail string
	// typedCounts are the added and deleted lines of the file being edited in
	// the diff, counted from the typed text a moment after typing pauses.
	typedCounts map[string]typedCount
	typedTimer  *time.Timer
	// compare is the independent, read-only ref-comparison dialog. Its
	// requests keep their own refs and options so changing the form cannot
	// change a read already in flight.
	compare        comparisonState
	diffGeneration uint64
	cancelDiff     context.CancelFunc
	// conflictState is the conflicted file the pane shows, and conflictView
	// the read-only editor that draws it. The conflict markers are resolved
	// in place, so the pane needs the file's text rather than a diff.
	conflictState *conflictState
	conflictView  *editor.State
	// conflictStages are immutable index-stage buffers. conflictStageTab is
	// 0 Base, 1 Current, 2 Incoming, 3 editable working-tree Result.
	conflictStages     repository.ConflictStages
	conflictStageViews [3]*editor.State
	conflictStageTab   int
	// conflictSides is the conflict Git wrote without markers, where one side
	// deleted the file and the pane shows the side it kept instead of a merge.
	conflictSides *conflictSides
	// conflictScrollTo is the line to bring into view on the next frame, or
	// -1 when the view should stay where the user left it.
	conflictScrollTo int
	// conflictWrite is the latest background save of a local conflict.
	conflictWrite *localConflictWrite
	// conflictSaveError is the last failed write of an edited conflict, and
	// conflictSaveVersion the buffer version it failed on, so the pane tries
	// again when the text changes rather than on every frame.
	conflictSaveError   string
	conflictSaveVersion uint64
	// conflictReview shows the two sides of the conflict as a diff instead
	// of the editable merge text, so the change between this branch and the
	// incoming one can be read side by side or unified and saved.
	conflictReview bool
	// Guided help visibility is transient view state only. Workflow progress
	// always comes from the live operation, index and conflict buffers.
	guidedOperationGuideHidden bool
	// conflictDiffState is that review, and conflictDiffPatch the combined
	// diff Git prints for the conflicted file, kept so the review can be
	// saved as the other diffs are.
	conflictDiffState *editor.DiffState
	conflictDiffPatch string
	// conflictResolver is the resolver's viewer (conflict_resolver.go); the
	// fields after it say which version its left side was last built from.
	conflictResolver         *editor.DiffState
	conflictResolverOldTitle string
	conflictResolverOldValue string
	conflictResolverPath     string
	// fileEditing swaps the selected file's diff for an editor of the file
	// itself. fileEditState is that editor's buffer, fileEditKey the file it
	// was read from, and the loading, binary, preview, error and save fields say what
	// the pane should draw around it. fileEditToken drops a read the choice
	// replaced.
	fileEditing          bool
	fileEditKey          string
	fileEditState        *editor.State
	fileEditLoading      bool
	fileEditBinary       bool
	fileEditPreview      *mediaPreview
	fileEditError        string
	fileEditSaveError    string
	fileEditTriedVersion uint64
	fileEditToken        uint64
	// diffEdit is the Changes page editing a file in its diff.
	diffEdit diffEditState
	// diffFullscreen shows the active diff over the whole window.
	diffFullscreen bool
	// diffZen makes the full-window diff a focused modal: only the diff, its
	// open files, and a way out. It rides on diffFullscreen.
	diffZen bool
	// diffZenFiles shows the page's file list beside zen mode's diff.
	diffZenFiles bool
	// paneMax is the details pane given the whole content area.
	paneMax paneMaximize
	// graphMax is the Graph given the whole content area, and
	// graphDetailCollapsed folds the Graph's commit details away.
	graphMax             graphMaximize
	graphDetailCollapsed bool
	// diffTabs are the files open above the diff of the page in front.
	diffTabs diffTabsState
	// diffFullscreenDetailsHeight starts at the title card's compact
	// height and grows when its middle divider is dragged down. The details
	// scroll keeps metadata reachable when that chosen height is short.
	diffFullscreenDetailsHeight float32
	// commitDetailsNarrow marks the detail panes (keyed by their file-pane width
	// field) too narrow for the side-by-side layout; they stack instead.
	commitDetailsNarrow         map[*float32]bool
	diffFullscreenDetailsScroll *ui.ScrollState
	diffFullscreenMessageScroll *ui.ScrollState
	// The whole-window diff lists the files of the pane it reads, so another
	// file can be read without leaving it. diffFullscreenFile is the row
	// chosen, diffFullscreenRows the rows the frame built (the list's key and
	// label read them), and diffFullscreenFilesWidth the room the list takes,
	// which the line beside it drags. The list can collapse into a restore
	// rail while the selected file and its diff stay loaded.
	diffFullscreenFileList       listState
	diffZenFileTree              listState
	diffZenTreeMemo              zenTreeMemo
	diffFullscreenFile           int
	diffFullscreenRows           []fullscreenFile
	diffFullscreenFilesWidth     float32
	diffFullscreenFilesCollapsed bool
	// lineSelectMode adds independently clicked lines to lineSelectRanges;
	// adjacent ones coalesce, while gaps stay unselected. lineSelectRange and
	// lineSelectHas retain the viewer's latest range as the Shift-click anchor.
	lineSelectMode bool
	// hunkMode shows the diff's hunk actions (stage, discard, previous and
	// next hunk); the toolbar otherwise keeps to a single button for it.
	hunkMode         bool
	lineSelectRange  editor.DiffLineRange
	lineSelectHas    bool
	lineSelectRanges []editor.DiffLineRange
	actionBusy       bool
	actionError      string
	fileMutation     fileMutationState
	actionFailure    *commandLogFailureTarget
	// patchPreviewOpen owns the read-only patch import dialog. Its token
	// invalidates a native pick or preview that finishes after cancellation or
	// after another repository opens; the repository revalidates before apply.
	patchPreviewOpen    bool
	patchPreviewLoading bool
	patchPreview        *repository.PatchPreview
	patchPreviewError   string
	patchPreviewToken   uint64
	// customPatch is a session-local basket of canonical historical patches.
	// Its previews use the same immutable, repository-bound workflow as imports.
	customPatch customPatchState
	// courier copies frozen canonical patch bytes to another worktree. Its
	// preview and target session always belong to the chosen destination.
	courier changeCourierState
	// repositoryDetailsLoading is the deferred history/ancillary read of a
	// progressive open. refreshBusy is a quiet refresh reading the repository
	// in the background; there is one at a time, and refreshToken rejects an
	// obsolete read after shutdown. snapshotSeq names the snapshot the app
	// holds, so no older read can land after an action and restore it.
	openingPreview *openingWorkspace
	// openPlainNext says the folder about to open is known not to be a Git
	// repository (the remote folder browser has just listed it), so its opening
	// view is the Editor's.
	openPlainNext bool
	// errMissingPath is the folder the last open found gone, so the error can
	// offer to forget it. Empty for any other failure.
	errMissingPath string
	// recentGone holds the Home cards whose folder was found gone, by cleaned
	// path. It is filled off the UI thread after the history loads.
	recentGone map[string]bool
	// recentNoWorktrees are cards whose repository has no linked worktree.
	recentNoWorktrees        map[string]bool
	repositoryDetailsLoading bool
	sectionDetails           sectionDetails
	refreshBusy              bool
	refreshPending           bool
	refreshToken             uint64
	snapshotSeq              uint64
	cancelRepositoryWatch    context.CancelFunc
	// repositoryWatchRetryAt holds off another attempt after a watch could not
	// start. Zero means none has failed.
	repositoryWatchRetryAt time.Time
	// repositoryWatchWarnedRoot is the repository the user was last told has no
	// live updates, so retries do not repeat it.
	repositoryWatchWarnedRoot string

	showCommitForm bool
	// showCommitPattern is the modal that sets the commit format check; the
	// draft is what it edits, and the compiled pattern is kept for the frames.
	showCommitPattern   bool
	commitPatternDraft  string
	commitPatternSource string
	commitPatternRe     *regexp.Regexp
	// mergeSeededFor is the merge (by its incoming commit) whose message was put
	// in the commit box already.
	mergeSeededFor string
	// mergeSeededText is that message as it was filled in.
	mergeSeededText string
	// rewriteFrom and rewriteRow are the commit a history action rewrites and
	// the row where the choice belongs once it has a new hash.
	rewriteFrom string
	// wantTag is a tag just created, chosen as soon as the list that has it
	// arrives: the action's own read comes before the tags are listed.
	wantTag    string
	rewriteRow int
	// autoFetchStopped holds automatic fetching back after a failure, until a
	// fetch by hand succeeds.
	autoFetchStopped bool
	// fetching is the fetch in progress, and fetchAgain asks for another once
	// it ends, for a remote added meanwhile.
	fetching   *fetchRun
	fetchAgain bool
	// stoppedRemote names whose fetch stopped, and stoppedByFailure says it
	// was not the user who stopped it.
	stoppedRemote    string
	stoppedByFailure bool
	// fetchError is what the failed fetch said, for the Fetch button's tooltip.
	fetchError string
	// fetchNoticeClosed hides the stopped-fetch line until the next fetch.
	fetchNoticeClosed bool
	// fetchWhenShown holds a restored background tab's fetch until it is on
	// screen: restoring many repositories must not fetch them all at once.
	fetchWhenShown bool
	// commitKeys are the list keys of the commits on screen (commitRowKey),
	// made again when the list is another slice.
	commitKeys    []string
	commitKeysFor unsafe.Pointer
	commitSummary string
	jjDraft       jjDraft
	// jjCommand is the command last run on jj changes.
	jjCommand   string
	commitBody  string
	commitAmend bool
	// commitChecking holds a second commit back while the staged changes are
	// being looked over for the first.
	commitChecking bool
	// reviewWidth is how wide the viewer with the buttons on its changes is.
	reviewWidth float32
	// actionStep is the step the running action is in, and actionPlan what
	// the action about to begin does, when its message does not say.
	actionStep repository.ActionStep
	actionPlan string
	// latestChange is what Ctrl+Z is expected to reverse.
	latestChange latestChange
	// actionUndoable marks the action about to begin as one Ctrl+Z reverses.
	actionUndoable bool
	// stageNext is the row the keyboard moves to after staging a file.
	stageNext      *stageNext
	showBranchForm bool
	newBranchName  string
	newBranchBase  string
	// newBranchStay creates the branch without checking it out.
	newBranchStay       bool
	showMoveCommitsForm bool
	moveCommitsName     string
	showRenameForm      bool
	showBackupForm      bool
	backupSource        string
	backupName          string
	backupPlain         bool
	// backupStashed is the notice after backing up the current branch took its
	// uncommitted changes into a stash: the branch, the backup and the stash.
	backupStashed backupStashNotice
	// pendingStashSelect is a stash message the Stash page is to choose once
	// the stash is in the list.
	pendingStashSelect string
	// showSafetyJournalWarning is the question asked before the journal is turned on.
	showSafetyJournalWarning bool
	// safetyJournalAsked is the level that question asks about.
	safetyJournalAsked repository.SafetyLevel
	// actionStarted and actionTitle describe the repository action running now,
	// for the header and the status bar: actionDoing says what it does, and
	// actionVerb is the English message it ends with.
	actionStarted time.Time
	actionTitle   string
	actionVerb    string
	actionDoing   string
	workingLast   string
	renameBranch  string
	remoteManager remoteManager
	// remoteListWidth and remoteListCollapsed are the Manage Remotes list
	// pane, kept while the app runs.
	remoteListWidth       float32
	remoteListCollapsed   bool
	showRemoteForm        bool
	showForkRemote        bool
	forkRemoteOwner       string
	forkRemoteBase        string
	remoteOriginalName    string
	remoteOriginalURL     string
	remoteName            string
	remoteURL             string
	showRemoteWebURLForm  bool
	remoteWebOriginalName string
	// remoteWebHomePath is the repository the web address form edits when it
	// opens from Home's list, where no repository is open; "" otherwise.
	remoteWebHomePath string
	// commitCounts holds the line counts read for commits the session listed
	// without them; the queue and flag drive that read (commit_stats_loader.go).
	commitCounts            map[string]commitLineCount
	commitCountQueue        []repository.Commit
	commitCountsBusy        bool
	commitCountOrder        []string            // the hashes counted, oldest first
	commitCountRows         map[string]int      // the rows showing each commit's counts
	commitCountBatch        []repository.Commit // being read
	commitCountCancel       context.CancelFunc  // stops that read
	commitCountTimer        *time.Timer
	commitCountsSettling    bool // the rows changed within commitCountSettle
	commitCountsGeneration  uint64
	remoteWebURL            string
	remoteWebURLError       string
	remoteLocalBranch       string
	showStashForm           bool
	prSetupBusy             bool
	stashSelection          []repository.File
	stashPatch              string
	stashRemovalPatch       string
	stashMessage            string
	stashIncludeUntracked   bool
	showCheckpointForm      bool
	fileRecoveryRefreshSeq  uint64
	checkpointName          string
	showStashRenameForm     bool
	authorCard              authorCardState
	stashRenameTarget       repository.Stash
	stashRename             string
	stashDiffState          *editor.DiffState
	stashDiffMedia          *mediaReview
	stashDiffHash           string
	stashDiffPath           string
	stashDiffOptions        repository.DiffOptions
	stashDiffPatch          string
	stashDiffLoading        bool
	stashDiffError          string
	showTagForm             bool
	showTagRemoteDeleteForm bool
	tagName                 string
	tagRef                  string
	tagMessage              string
	tagAnnotated            bool
	showTagPushForm         bool
	tagRemote               string
	showWorktreeForm        bool
	worktreePath            string
	worktreeBase            string
	worktreeBranch          string
	worktreeDetach          bool
	worktreeForce           bool
	worktreeTrack           bool
	worktreeGuessRemote     bool
	worktreeLock            bool
	worktreeLockReason      string
	worktreeOrphan          bool
	worktreeNoCheckout      bool
	worktreeSparsePaths     string
	worktreeCopy            string
	worktreeCommand         string
	worktreeCarry           int
	worktreeAdvanced        bool
	// worktreeOpenAfter opens the worktree the New Worktree form makes.
	worktreeOpenAfter      bool
	worktreeTemporary      bool
	showWorktreeMoveForm   bool
	worktreeSparse         worktreeSparseState
	userBanner             userBannerState
	identity               gitIdentityState
	gitReady               gitReadyState
	worktreeMovePath       string
	worktreeMoveForce      bool
	showWorktreeLockForm   bool
	worktreeLockTarget     string
	worktreeLockTargetName string
	showWorktreeRepairForm bool
	worktreeRepairPaths    string
	showWorktreePruneForm  bool
	worktreePruneExpire    string
	worktreePrunePreview   []string
	worktreePruneError     string
	worktreePruneLoading   bool
	worktreePruneToken     uint64
	showSubmoduleForm      bool
	submoduleName          string
	submodulePath          string
	submoduleURL           string
	showSubmoduleEdit      bool
	// changesBatch and stagedBatch are the files checked in the Changes and
	// the Staged Changes sections.
	changesBatch changeBatch
	stagedBatch  changeBatch
	// branchDetailIsHead is whether the Branches page is showing commits of the
	// checked-out branch, set as its detail is drawn.
	branchDetailIsHead bool
	submoduleEditPath  string
	submoduleEditURL   string

	// The commit actions that need a name: a tag or a branch created at a
	// commit picked from the history, opened as a small modal.
	showCommitTagForm    bool
	commitTagCommit      repository.Commit
	commitTagName        string
	commitTagAnnotated   bool
	commitTagMessage     string
	showCommitBranchForm bool
	commitBranchCommit   repository.Commit
	commitBranchName     string
	// Reword has its own modal because, unlike amending HEAD from Changes, it
	// edits only the message of the selected historical commit. The token drops
	// a slower message read after the form closes or switches to another commit.
	showCommitRewordForm bool
	showBisectForm       bool
	pushReview           pushReviewState
	// pushMaximized keeps the push dialog at the whole window, once chosen.
	pushMaximized bool
	// pushCommitsWidth and pushCommitsCollapsed are the dialog\'s commit list.
	pushCommitsWidth     float32
	pushCommitsCollapsed bool
	bisectRun            bisectRunUI
	bisectBadCommit      repository.Commit
	bisectBadRef         string
	bisectStash          bool
	bisectStashed        bool
	bisectBadKind        string
	bisectBadTip         string
	bisectGoodKind       string
	bisectGoodTip        string
	showExportPatchForm  bool
	exportPatchDir       string
	exportPatchCommits   []repository.Commit
	bisectGoodRef        string
	bisectFormError      string
	commitRewordCommit   repository.Commit
	commitRewordSummary  string
	commitRewordBody     string
	commitRewordLoading  bool
	commitAttribute      commitAttributeState
	commitDate           commitDateState
	commitRewordError    string
	commitRewordToken    uint64
	blameState           *editor.State
	blameLoading         bool
	// blameNewFile says the blame on screen is of a file HEAD does not have yet,
	// whose every line is new work.
	blameNewFile bool
	// blamePath is the file the blame on screen, or being read, is of.
	blamePath       string
	blameError      string
	blameGeneration uint64
	// blameTabPath is the file whose Blame tab is open beside its diff in
	// Changes, and blameTabShown says the tab, not the diff, is on screen.
	blameTabPath  string
	blameTabShown bool
	// blameTabScope names the page the tab belongs to, as the diff tabs do, and
	// blameTabCommit the commit whose file it shows ("" for the working tree).
	blameTabScope  string
	blameTabCommit string
	// blameReturn is where a jump out of a blame came from, for the Go back
	// button; blameTabPending is the Blame tab to bring back once that page has
	// chosen its commit and file again.
	blameReturn     *blameReturnPoint
	blameTabPending *blameTabSnapshot
	// revealChosenCommit asks the next commit list read to scroll the chosen
	// commit into view instead of to the top.
	revealChosenCommit bool
	codeBlameHover     codeBlameHoverState
	historyDiffTarget  *historyDiffTarget

	commitDetailMessage commitMessageDetailState
	commitSignatures    commitSignatureState
	commitFiles         []repository.CommitFile
	commitFileRows      []fileTreeRow
	// commitFileSearch filters the commit's changed files; the finder row is
	// shown while commitFileSearchOpen, and it is shared by every commit pane.
	commitFileSearch          string
	fullscreenFileSearch      string
	fullscreenFileSearchOpen  bool
	fullscreenFileSearchFocus ui.Element
	commitFileSearchOpen      bool
	commitFileSearchFocus     ui.Element
	commitFileList            listState
	selectedCommitFileRow     int
	selectedCommitFile        int
	// commitFilesHeight and commitFilesWidth are the room the commit's files
	// take above or beside its diff, which the line between them drags.
	// commitDetailsLayout chooses those two arrangements.
	commitFilesHeight    float32
	commitFilesWidth     float32
	commitFilesCollapsed bool
	commitDetailsLayout  int
	// commitListShare is the percent of the page the commit list takes above
	// its details, and commitDetailTab the tab they are on there.
	commitListShare float32
	commitDetailTab int
	// commitFilesTab is the tab while the details are beside the list: the
	// changed files, or every file.
	commitFilesTab     int
	commitTree         commitTreeState
	commitFilesHash    string
	commitFilesLoading bool
	commitFilesError   string
	// File and diff reads have independent cancellation and request tokens.
	// Tokens, not only the selected hash/path, reject an A-B-A completion.
	cancelCommitFiles     context.CancelFunc
	commitFilesGeneration uint64
	commitDiffHash        string
	commitDiffPath        string
	commitDiffOptions     repository.DiffOptions
	cancelCommitDiff      context.CancelFunc
	commitDiffGeneration  uint64
	// commitDiffPatch is the diff the pane shows, kept so it can be saved.
	commitDiffPatch   string
	commitDiffWhole   string
	commitDiffLoading bool
	commitDiffError   string
	commitDiffState   *editor.DiffState
	commitDiffMedia   *mediaReview

	// diffSplit shows diffs side by side instead of unified, and diffWrap
	// wraps long diff lines instead of scrolling them sideways; both are
	// what the header buttons toggle. diffOptions controls the patches every
	// ordinary diff read asks Git for; Compare keeps independent options.
	diffSplit   bool
	diffWrap    bool
	diffOptions repository.DiffOptions
	// diffWholeFile reads the Changes diff with the whole file around its
	// changes. It is not saved, and no other page follows it.
	diffWholeFile bool
	// diffPlace is the place to return to once the diff has been read again.
	diffPlace *diffPlace
	// leftPlaces are where the reader was in the diffs of pages that gave
	// theirs up when they were left, by section.
	leftPlaces map[int]*diffPlace

	// graphListPercent is the Graph list's share of the workspace width.
	// The splitter keeps whatever percentage the user drags it to.
	graphListPercent float32

	// fileHistory is the drawer in the commits pane: the commits that
	// changed fileHistoryPath, read when a file's menu asks for them, then
	// the files of the commit chosen from them and the diff of the file
	// chosen from those.
	fileHistoryOpen     bool
	fileHistoryPath     string
	fileHistoryOrigin   repository.Commit
	fileHistoryCommits  []repository.Commit
	fileHistoryList     listState
	fileHistorySelected int
	// fileHistoryRow is the selected row of the (possibly filtered) commit list;
	// fileHistoryRows maps rows to indices of fileHistoryCommits.
	fileHistoryRow         int
	fileHistoryRows        []int
	fileHistorySearch      string
	fileHistorySearchOpen  bool
	fileHistorySearchFocus ui.Element
	fileHistoryLoading     bool
	fileHistoryError       string
	fileHistoryToken       uint64
	// fileHistoryCloseIfEmpty closes the drawer, with a notice, when the file
	// turns out to have no commits.
	fileHistoryCloseIfEmpty bool
	// fileHistoryFollowing is set while the history is read again with its
	// renames followed, after the quick read without them has been shown.
	fileHistoryFollowing bool
	// more says the last page filled, so scrolling to the end reads another;
	// loadingMore and moreError are that read's own state. read counts rows
	// fetched from Git, including duplicates dropped from the keyed list.
	fileHistoryMore        bool
	fileHistoryLoadingMore bool
	// fileHistoryNames are the names the file has gone by, once read, and
	// fileHistoryRenameError why they could not be.
	fileHistoryNames       []string
	fileHistoryRenameError string
	fileHistoryMoreError   string
	fileHistoryReadContext context.Context
	fileHistoryRead        int

	fileHistoryFiles            []repository.CommitFile
	fileHistoryFileRow          int
	fileHistoryFileRows         []int
	fileHistoryFilesSearch      string
	fileHistoryFilesSearchOpen  bool
	fileHistoryFilesSearchFocus ui.Element
	fileHistoryFileList         listState
	fileHistorySelectedFile     int
	fileHistoryFilesLoading     bool
	fileHistoryFilesError       string
	fileHistoryFilesHash        string
	fileHistoryFilesToken       uint64

	fileHistoryDiffState   *editor.DiffState
	fileHistoryDiffMedia   *mediaReview
	fileHistoryDiffLoading bool
	fileHistoryDiffError   string
	fileHistoryDiffHash    string
	fileHistoryDiffPath    string
	fileHistoryDiffPatch   string
	fileHistoryDiffToken   uint64

	// The drawer's width and its two inner dividers, all draggable and in
	// percentages of the room they share. The commit and file columns fold
	// independently into restore rails without disturbing the loaded diff.
	fileHistoryWidth            float32
	fileHistoryRestoreWidth     float32
	fileHistoryCommitPercent    float32
	fileHistoryFilePercent      float32
	fileHistoryCommitsCollapsed bool
	fileHistoryFilesCollapsed   bool
}
