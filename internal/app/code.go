package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/FleetingEcho/flit"
	"github.com/FleetingEcho/flit/textencoding"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

const (
	codeFileTreeScope = "code"
	codeSidebarFiles  = 0
	codeSidebarSearch = 1

	codeSearchDebounceDelay = 300 * time.Millisecond
)

// scheduleCodeSearch is a seam for proving that rapid edits collapse into one
// search without making interaction tests wait for a real timer.
var scheduleCodeSearch = func(delay time.Duration, run func()) {
	safeAfterFunc(delay, run)
}

var runCodeSearch = flit.Search

type codeFileFormKind uint8

const (
	codeFileFormNone codeFileFormKind = iota
	codeFileFormNewFile
	codeFileFormNewFolder
	codeFileFormRename
)

type codeTabCloseKind uint8

const (
	codeTabCloseNone codeTabCloseKind = iota
	codeTabCloseOne
	codeTabCloseOthers
	codeTabCloseRight
	codeTabCloseAll
)

type codeDocument struct {
	// editorConfig is what the file's .editorconfig asks of it, once read.
	editorConfig     editorConfigSettings
	editorConfigRead bool
	// autoSaveVersion is the buffer version an auto-save is waiting for or
	// has already tried, so one edit schedules one save.
	autoSaveVersion uint64
	// diffBaseToken numbers the reads of the index text the gutter compares
	// the file with, so a slow one cannot replace a newer one.
	diffBaseToken uint64
	historyBase   *editor.Snapshot
	editVersion   uint64
	path          string
	diskPath      string
	// language is the one chosen for the document, "" to go by its name.
	language string
	// saving says a Save As dialog is open for it, and saved that a new file
	// was written as its tab closed, so it has nothing left to lose.
	saving, saved bool
	readOnly      bool
	state         *editor.State
	// views are the columns\' editor states while several show the file, state
	// among them. See code_views.go.
	views           map[int]*editor.State
	lineAnnotations []editor.LineAnnotation
	markdown        *codeMarkdownEditor
	// markdownViews are the previews of the columns showing the file, by
	// column, markdown being the last one shown; markdownPlaces are where each
	// is scrolled to, which outlasts a view made anew.
	markdownViews  map[int]*codeMarkdownEditor
	markdownPlaces map[int]ui.TextScrollAnchor
	// discardedVersion is the buffer version the user chose Don't Save for:
	// at that version the buffer is kept out of the recovery file.
	discardedVersion uint64
	discarded        bool
	// loaded says the file's contents, rather than just its persistent
	// editor State, are ready for language services and pending navigation.
	loaded       bool
	generation   uint64
	loading      bool
	binary       bool
	imagePreview *mediaPreview
	// tooLarge is the size of a file over the editor's limit, which was not read.
	tooLarge int64
	// longLine says the file was read and not shown, for a line over the limit.
	longLine             bool
	loadError            string
	saveError            string
	branchNotice         string
	pendingScroll        *float64
	pendingLine          int
	pendingColumn        int
	pendingUTF16         bool
	pendingSelection     bool
	pendingSearchOptions flit.Options
	hoverSeq             uint64
	hoverState           *editor.State
	// hoverBlocks show a mixed hover (code and prose) piece by piece, each code
	// block in its own language's colors.
	hoverBlocks          []hoverBlock
	hoverScroll          *ui.ScrollState
	definitionSeq        uint64
	completionSeq        uint64
	languageActionSeq    uint64
	languageRenameSeq    uint64
	languageReferenceSeq uint64
	signatureSeq         uint64
	// signature is the call's signature on screen, and signatureWanted that one
	// was asked for and has not come.
	signature       languageSignatureCard
	signatureWanted bool
	// languageRequests are the requests still out, by the counter of their
	// kind, and languageTyping says the text is being typed in.
	languageRequests map[*uint64]*languageRequest
	languageTyping   bool
	// formatFailed says the last formatting on saving failed, and was told.
	formatFailed bool
	// languageHighlights are the places of the symbol at the caret, and linked
	// those that change together with the one being typed in.
	languageHighlights  []editor.TextBackground
	linked              languageLinkedRanges
	highlightSeq        uint64
	linkedSeq           uint64
	symbolSeq           uint64
	symbolVersion       uint64
	symbolsRequested    bool
	functionHistorySeq  uint64
	symbolsLoading      bool
	symbols             []languageServerDocumentSymbol
	inlaySeq            uint64
	inlayVersion        uint64
	inlayRequested      bool
	languageInlays      []editor.Inlay
	semanticSeq         uint64
	semanticVersion     uint64
	semanticRequested   bool
	formatSeq           uint64
	formatting          bool
	languageDiagnostics map[string][]editor.Diagnostic
	// languageDiagnosticsSent is each of languageDiagnostics as its server
	// sent it.
	languageDiagnosticsSent map[string][]json.RawMessage
	// languageDiagnosticDetails are the same with what the hover card shows.
	languageDiagnosticDetails map[string][]languageDiagnosticDetail
	// completions is the list of completions last shown, and completionRev
	// counts them.
	completions   *languageCompletions
	completionRev *ui.Signal[int]
	// Bookmarks of the file, kept on their lines through edits.
	bookmarks       []codeBookmark
	bookmarksReady  bool
	bookmarkVersion uint64
	// Error Lens: the inlays it shows and what they were made from.
	lensMarks          []editor.GutterMark
	lensInlays         []editor.Inlay
	lensSource         []editor.Diagnostic
	lensVersion        uint64
	lensOn             bool
	lensMask           errorLensMask
	blameEnabled       bool
	blameLoading       bool
	blameLoaded        bool
	blameError         string
	blameToken         uint64
	blameCancel        context.CancelFunc // ends the blame being read
	blameVersion       uint64
	blameLines         []repository.BlameLine
	blameInlays        []editor.Inlay
	blameOffsets       map[int]int
	blameGutterOffsets map[int]int
	blameGutterWidth   float32
	blameFull          bool
	blameViews         map[*editor.State]bool
	// pendingFullBlame asks for the full-file blame once the file has loaded,
	// for a document opened by the context menu's Blame action.
	pendingFullBlame bool
	// pendingRevisionBlame asks for the blame of the file at a commit once it
	// has loaded: the Blame tab of a commit's file.
	pendingRevisionBlame *codeBlameTarget
	blameRevision        string
	blameRevisionPath    string
	blameNewer           []codeBlameSnapshot
	// blameEntry is the revision a Blame tab opened the document at: the first
	// step, with nothing newer to go back to until a line is followed older.
	blameEntry             string
	blameNavigationToken   uint64
	blameNavigationLoading bool
	blameNavigationError   string
	blameAvatarInvalidate  func()
	blameActiveLine        int
	blameAnnotationSet     bool
	// breadcrumbMemo and stickyMemo cache this frame's symbol-breadcrumb
	// results: both are recomputed only when the buffer version, the anchor
	// offset or the symbols slice changes, never per idle frame.
	breadcrumbMemo  breadcrumbMemo
	stickyMemo      breadcrumbMemo
	localStamp      localFileStamp
	localStampKnown bool
	// encoding is how the file on disk holds the text, which the buffer has as
	// UTF-8. The stamps are of the file's own bytes.
	encoding         textencoding.Encoding
	remoteStamp      remoteFileStamp
	remoteStampKnown bool
	remoteSave       remoteSaveState
}

type codeNavigationLocation struct {
	columnID int
	scroll   float64
	path     string
	line     int
	column   int
}

type shutdownPreparation struct {
	running   bool
	callbacks []func(bool)
}

type codeState struct {
	// searchTag is the comment tag the tag scope looks for; empty means any.
	searchTag string
	// bookmarkStore holds every workspace's bookmarks, read when first needed.
	bookmarkStore  *bookmarkStore
	scope          editorScope
	explorer       explorerScopeState
	mainScope      *explorerComparison
	aiFiles        map[string]bool
	navigating     bool
	comparison     *editorComparison
	historyEnabled bool

	lastEdit codeNavigationLocation

	languagePicker      codeLanguagePickerState
	changeMarks         changeMarks
	shutdown            shutdownPreparation
	languageEditSeq     uint64
	languageEditRunning bool
	// languageCommands are those servers run, whose edits may be made.
	languageCommands []*languageServerCommandRun
	// autoSaving is set while auto-save writes a file: such a save leaves the
	// text as typed, and the trailing-space and final-newline rules of
	// .editorconfig wait for a save the user asks for.
	autoSaving        bool
	languageDialog    codeLanguageDialog
	languageDocument  *codeDocument
	languageOffset    int
	languageRename    string
	languageError     string
	languageSymbols   languageSymbolsViewState
	languageActions   []languageServerCodeAction
	shortcutQuery     string
	shortcutRecording string
	// closedTabs are the tabs the user closed, the last one last.
	closedTabs         []closedCodeTab
	shortcutFirst      editor.Binding // the first key recorded of a shortcut of two
	shortcutSlot       int
	shortcutError      string
	languageReferences []languageServerLocation
	// languageReferencesTitle names a list of other places than references.
	languageReferencesTitle string
	workspaceSymbols        workspaceSymbolsState
	languageCalls           languageCallsState
	languagePeekPath        string
	languagePeekState       *editor.State
	languagePeekLine        int
	languagePeekLoading     bool
	recoveryRoot            string
	// remoteEditorConfigs are the .editorconfig files read over SSH by their
	// folder, nil for a folder without one.
	remoteEditorConfigs *sync.Map
	// snippets are the user's snippets as read, nil for one that cannot be.
	snippets             map[editorSnippet]*editor.Snippet
	recoverySignature    localFileStamp
	recoverySeq          uint64
	recoveryLoaded       bool
	recoveryEntries      map[string]codeRecoveryEntry
	recoveryEntriesSeq   uint64
	recoveryInput        []codeRecoveryDocumentInput
	recoveryInputEntries uint64
	recoveryInputValid   bool
	recoveryWrites       *codeRecoveryWriteCoordinator
	paneWidth            float32
	list                 listState
	files                []string
	paletteFiles         paletteFileMatches
	paletteHistoryFiles  paletteFileMatches
	visiblePaths         []string
	rows                 []fileTreeRow
	selectedRow          int
	selectedSource       int
	// treeDirty is set by folder folding. Stable frames retain the already
	// sorted rows instead of rebuilding a large repository tree every frame.
	treeDirty     bool
	appliedFilter string
	filter        string
	filesLoading  bool
	// keepBlame is the full-file blame the user left on in the Editor, which
	// each file opened next shows too.
	keepBlame      bool
	filesLoaded    bool
	filesError     string
	filesTruncated bool
	// lazy says the tree has only the top of the folder, topFiles, and each folder
	// in it as it is opened: in a home folder (listsLazily), and where files
	// is cut short. What is opened is kept as ignoredDirs are.
	lazy     bool
	topFiles []string
	// names are all files of a folder that is cut short (filesByName).
	names folderNames
	// filesMany says a repository has more files than are indexed unasked.
	filesMany bool
	// indexWhole is the user's yes to index such a folder all the same, and
	// wholeFiles what it holds where the list above is only a part of that.
	indexWhole bool
	wholeFiles []string
	filesToken uint64
	// filesOperationRefresh marks the quiet snapshot that belongs to an Editor
	// structural operation whose explicit file-index reload already ran.
	filesOperationRefresh bool
	pendingReveal         string
	// lastFileRestored is set once the file the page last had open was looked for.
	lastFileRestored bool
	// Empty directories are not returned by git ls-files, so newly created
	// ones stay in the explorer until they get a file of their own.
	extraDirectories map[string]bool
	// filesVersion counts the file lists taken; filterCache is the explorer's
	// last filter answer.
	filesVersion uint64
	filterCache  codeFilterCache
	// ignoredFiles and ignoredDirs are what Git ignores (.env, .venv, caches):
	// shown dimmed, as VS Code does, but left out of search and indexing. A
	// folder's entries are read when it is first opened; the value is true once
	// they were.
	ignoredFiles []string
	// ignoredSet is ignoredSetOf as a set, for ignoredFileSet.
	ignoredSet   map[string]bool
	ignoredSetOf []string
	ignoredDirs  map[string]bool
	// smartSkips are folders left out of search and indexing because they are
	// probably other people's code or generated files.
	smartSkips []string
	// remoteAttributes is an SSH repository's root .gitattributes, read with its
	// file list.
	remoteAttributes       []byte
	pendingRevealDirectory string

	fileForm               codeFileFormKind
	fileFormPath           string
	fileFormDirectory      string
	fileFormName           string
	fileFormError          string
	fileOperationBusy      bool
	fileOperationDirectory bool
	fileOperationSeq       uint64

	pendingTabClose     codeTabCloseKind
	pendingTabClosePath string
	pendingMoveSource   string
	pendingMoveTarget   string

	documents map[string]*codeDocument
	// codeColumn is the focused column: its tabs and active file.
	codeColumn
	codeColumns
	// cachedPreviews holds detached preview documents, oldest first.
	cachedPreviews []*codeDocument
	back           []codeNavigationLocation
	forward        []codeNavigationLocation

	sidebar                  int
	searchFocus              ui.Element
	searchFocusWanted        focusRequest
	searchList               listState
	searchSelected           int
	searchSelectedRow        int
	searchRows               []codeSearchRow
	searchCollapsed          map[string]bool
	searchCollapsedSeq       uint64
	searchQuery              string
	searchSubmitted          string
	searchReplaceOpen        bool
	searchReplaceQuery       string
	searchPreserveCase       bool
	searchReplaceFocus       ui.Element
	searchReplaceFocusWanted focusRequest
	searchReplaceRunning     bool
	searchReplaceStatus      string
	// searchReplaceUndo is what the last Replace All changed on disk, so it can
	// be taken back while those files are as it left them.
	searchReplaceUndo      codeSearchReplaceUndo
	searchReplaceError     string
	searchReplaceToken     uint64
	searchReplaceCancel    context.CancelFunc
	searchSubmittedOptions flit.Options
	searchCaseSensitive    bool
	searchWholeWord        bool
	searchRegularExpr      bool
	searchIndex            codeSearchIndexState
	// released says a hidden tab gave up its file list; releaseSeq cancels a
	// pending release. See code_release.go.
	released   bool
	releaseSeq uint64
	// searchIndexWanted is set once the user has entered the Code page or
	// searched code in this repository. Until then nothing builds the search
	// index: opening a repository must not cost the memory and time of indexing
	// a codebase the user may never search.
	searchIndexWanted bool
	// searchIndexActive is installed by the shell. Nil means a standalone
	// window is active; otherwise it checks visibility, focus and tab identity.
	searchIndexActive func() bool
	searchInclude     string
	searchExclude     string
	// searchScopeFolder/File preserve literal context-menu scopes while the
	// include field shows the selected path. Editing that field clears them.
	searchScopeFolder string
	searchScopeFile   string
	// searchFolder is the opened workspace folder. searchFolderDraft is only
	// the editable field until the user submits or picks a different folder.
	searchFolder      string
	searchFolderDraft string
	workspaceFormOpen bool
	// rootCollapsed folds the whole file tree into its root row.
	rootCollapsed            bool
	workspaceFormError       string
	searchFiltersOpen        bool
	searchFolderSelectionSeq uint64
	searchError              string
	// searchNotice is a calm explanation shown in place of results, such as
	// that the index is still being built. It is not a failure.
	searchNotice      string
	searchRunning     bool
	searchLoadingMore bool
	// searchRechecking marks the next search as the one that follows a check of
	// the files, which is not checked again.
	searchRechecking    bool
	searchOrder         flit.Order
	searchSaved         []string
	searchInteracted    bool
	searchVersions      map[string]searchBufferVersion
	searchBuffersOnly   bool
	searchHasMore       bool
	searchAfterFiles    bool
	searchResults       []flit.Match
	searchBackend       flit.Backend
	searchToken         uint64
	largePreviewToken   uint64
	searchDebounceSeq   uint64
	searchCancel        context.CancelFunc
	languageServersOpen bool
	problemsOpen        bool
	scan                *problemScan
	// The problems list's filters: text, the severities left out, and whether
	// it lists only the file in front.
	problemsQuery string
	// problemsApplied is problemsQuery as the list has it: it follows the field
	// a moment after typing stops, so a long list is not filtered on every key.
	problemsApplied string
	problemsSeq     uint64
	// problemsRev counts changes to the files' diagnostics, and problemsCache is
	// the list read at the revision it names.
	problemsRev   uint64
	problemsCache codeProblemCache
	// problemsLimit is how many problems the list draws; the rest wait behind
	// its "Show more" row, since a row costs its widgets.
	problemsLimit               int
	problemsLevel               int
	problemsCurrentOnly         bool
	languageServersHoverBlocked bool
	markdownPreviewPercent      float32
	// markdownShown says, by column, whether a column shows the Markdown
	// preview, and markdownEditing whether it edits in it, where that is not
	// the saved setting.
	markdownShown   map[int]bool
	markdownEditing map[int]bool
	// markdownEditPath and markdownEditEpoch restart the editor's slide, so a
	// change of file never animates.
	markdownEditPath  string
	markdownEditEpoch int
	// remoteFileEdit carries only SSH asynchronous-save state for the Changes
	// editor. Local editing keeps its original synchronous fields and control flow.
	remoteFileEdit struct {
		save       remoteSaveState
		client     remoteWorkspaceClient
		stamp      remoteFileStamp
		stampKnown bool
		closing    bool
	}
}

func (a *app) resetCode() {
	a.code.recoverySeq++
	a.code.remoteFileEdit.save.invalidate()
	a.code.remoteFileEdit.client = nil
	a.code.remoteFileEdit.stampKnown = false
	a.code.remoteFileEdit.closing = false
	a.lsp.resetRepository()
	if a.code.searchCancel != nil {
		a.code.searchCancel()
	}
	a.resetCodeSearchIndex()
	a.code.searchIndexWanted = false
	a.code.filesToken++
	a.code.searchToken++
	a.code.searchDebounceSeq++
	for _, document := range a.code.documents {
		document.generation++
		document.remoteSave.invalidate()
		invalidateCodeBlame(document)
	}
	a.closeCodeBlameDetails()
	a.code.replaceFiles(nil)
	a.code.visiblePaths = nil
	a.code.rows = nil
	a.code.selectedRow, a.code.selectedSource = -1, -1
	a.code.treeDirty = false
	a.code.filter, a.code.appliedFilter = "", ""
	a.code.filesLoading, a.code.filesLoaded = false, false
	a.code.filesTruncated, a.code.lazy, a.code.topFiles = false, false, nil
	a.forgetFolderNames()
	a.code.filesMany, a.code.indexWhole, a.code.wholeFiles = false, false, nil
	a.code.filesError = ""
	a.code.filesOperationRefresh = false
	a.code.pendingReveal = ""
	a.code.extraDirectories = nil
	a.code.ignoredFiles, a.code.ignoredDirs = nil, nil
	a.code.smartSkips = nil
	a.code.pendingRevealDirectory = ""
	a.closeCodeFileForm()
	a.code.fileOperationBusy = false
	a.code.fileOperationSeq++
	a.code.pendingTabClose = codeTabCloseNone
	a.code.pendingTabClosePath = ""
	a.code.pendingMoveSource = ""
	a.code.pendingMoveTarget = ""
	a.code.documents = nil
	a.code.cachedPreviews = nil
	a.code.searchSaved = nil
	a.code.searchVersions = nil
	a.code.searchBuffersOnly = false
	a.code.recoveryRoot = ""
	a.code.remoteEditorConfigs = nil
	a.code.recoverySignature = localFileStamp{}
	a.code.recoveryLoaded = false
	a.code.recoveryEntries = nil
	a.code.recoveryInput = nil
	a.code.recoveryInputValid = false
	a.code.codeColumn, a.code.codeColumns = codeColumn{}, codeColumns{}
	a.code.lastFileRestored = false
	a.code.comparison = nil
	a.code.aiFiles = nil
	a.code.historyEnabled = false
	a.code.explorer = explorerScopeState{}
	a.code.mainScope = nil
	a.code.scope = scopeWorkspace

	a.code.lastEdit = codeNavigationLocation{}
	a.code.closedTabs = nil
	a.code.back = nil
	a.code.forward = nil
	a.code.sidebar = codeSidebarFiles
	a.code.searchSelected, a.code.searchSelectedRow = -1, -1
	a.code.searchQuery, a.code.searchSubmitted = "", ""
	if a.code.searchReplaceCancel != nil {
		a.code.searchReplaceCancel()
	}
	a.code.searchReplaceOpen = false
	a.code.searchReplaceQuery = ""
	a.code.searchPreserveCase = false
	a.code.searchReplaceRunning = false
	a.code.searchReplaceStatus = ""
	a.code.searchReplaceError = ""
	a.code.searchReplaceUndo = codeSearchReplaceUndo{}
	a.code.searchReplaceToken++
	a.code.searchReplaceCancel = nil
	a.code.searchSubmittedOptions = flit.Options{}
	a.code.searchCaseSensitive = false
	a.code.searchWholeWord = false
	a.code.searchRegularExpr = false
	a.code.searchInclude, a.code.searchExclude = "", ""
	a.code.searchScopeFolder, a.code.searchScopeFile = "", ""
	a.code.searchFolder = ""
	a.code.searchFolderDraft = ""
	a.code.searchFiltersOpen = false
	a.code.searchFolderSelectionSeq++
	a.code.searchError = ""
	a.code.searchNotice = ""
	a.code.searchRunning = false
	a.code.searchLoadingMore = false
	a.code.searchHasMore = false
	a.code.searchAfterFiles = false
	a.code.searchResults, a.code.searchRows = nil, nil
	a.code.searchBackend = flit.BackendNone
	a.code.searchCollapsed = nil
	a.code.searchCancel = nil
	a.code.languageServersOpen = false
	a.code.languageServersHoverBlocked = false
}

// refreshCodeAfterCheckout adopts a different branch without resetting the
// workspace. Clean buffers and the index must be read again, while dirty
// buffers remain the user's unsaved work and are never replaced by Git's new
// file contents. The bool reports whether the snapshots represent a checkout.
func (a *app) refreshCodeAfterCheckout(old, current repository.Snapshot) bool {
	if old.Root == "" || old.Root != current.Root {
		return false
	}
	branchChanged := old.Branch != current.Branch
	detachedCheckout := old.Branch == "" && current.Branch == "" && old.Head != current.Head
	if !branchChanged && !detachedCheckout {
		return false
	}

	a.closeCodeBlameDetails()
	if a.code.searchReplaceCancel != nil {
		a.code.searchReplaceCancel()
	}
	a.code.searchReplaceToken++
	a.code.searchReplaceCancel = nil
	a.code.searchReplaceRunning = false
	a.code.searchReplaceError = ""
	a.code.searchReplaceStatus = ""
	reloadFiles := a.code.filesLoaded || a.code.filesLoading || a.workspaceTab == sectionCode || len(a.code.documents) > 0
	a.code.filesToken++
	a.code.filesLoading, a.code.filesLoaded = false, false
	a.code.filesError = ""
	a.code.back, a.code.forward = nil, nil
	a.code.comparison = nil
	a.code.lastEdit = codeNavigationLocation{}

	resubmitSearch := a.code.searchRunning || a.code.searchSubmitted != ""
	if a.code.searchCancel != nil {
		a.code.searchCancel()
	}
	a.code.searchToken++
	a.code.searchCancel = nil
	a.code.searchRunning = false
	a.code.searchLoadingMore = false
	a.code.searchHasMore = false
	a.code.searchAfterFiles = resubmitSearch && strings.TrimSpace(a.code.searchQuery) != ""
	a.code.searchSubmitted = ""
	a.code.searchSubmittedOptions = flit.Options{}
	a.code.searchResults, a.code.searchRows = nil, nil
	a.code.searchBackend = flit.BackendNone
	a.code.searchCollapsed = nil
	a.code.searchSelected, a.code.searchSelectedRow = -1, -1
	for _, document := range a.code.documents {
		if document == nil || document.readOnly || isScratchCodePath(document.path) {
			continue
		}
		invalidateCodeBlame(document)
		if codeDocumentModified(document) {
			document.branchNotice = tr("Unsaved changes kept from previous branch")
			document.generation++
			document.loading = false
			continue
		}
		document.generation++
		document.loading = false
		document.state = nil
		document.loaded = false
		document.binary = false
		document.imagePreview = nil
		document.loadError = ""
		document.saveError = ""
		document.branchNotice = ""
		document.hoverState, document.hoverBlocks = nil, nil
		document.languageDiagnostics, document.languageDiagnosticsSent, document.languageDiagnosticDetails = nil, nil, nil
		a.code.problemsRev++
		a.requestCodeDocument(document)
	}
	if reloadFiles {
		a.requestCodeFiles()
	} else if a.code.searchAfterFiles {
		a.code.searchAfterFiles = false
		a.beginCodeSearch()
	}
	return true
}

func (s *codeState) replaceFiles(paths []string) {
	s.files = paths
	s.filesVersion++
	s.names.read = time.Time{}
	s.paletteFiles = paletteFileMatches{}
	s.paletteHistoryFiles = paletteFileMatches{}
}

func (a *app) requestCodeFiles() {
	if a.snapshot.Root == "" || a.code.filesLoading {
		return
	}
	// The list on screen stays as it is under an open menu.
	if a.menuShowing && a.code.files != nil {
		a.codeFilesDeferred = true
		return
	}
	root := a.snapshot.Root
	a.code.filesToken++
	token := a.code.filesToken
	a.code.filesLoading = true
	a.code.filesError = ""
	remote := a.location.IsRemote()
	plain := a.editorOnlyWorkspace()
	lazy := plain && !remote && listsLazily(root)
	index := codeSearchIndexDirectory(a.pathCache, root)
	var remoteClient remoteWorkspaceClient
	var remoteErr error
	if remote {
		remoteClient, remoteErr = a.remoteWorkspaceClient()
	}
	ctx := a.repositoryWork.Context()
	// Read here, not in the goroutine: tests replace it.
	list := listCodeFiles
	go func() {
		defer a.recoverBackground()
		var paths, topFiles, extraDirectories, ignoredFiles, ignoredDirs []string
		var plainSkipped int
		var attributes []byte
		filesTruncated := false
		var err error
		if remoteErr != nil {
			err = remoteErr
		} else if lazy {
			paths, ignoredDirs, err = listFolderTop(root)
			topFiles = paths
		} else if plain {
			var found plainFileList
			if remote {
				found, err = listPlainRemoteFiles(ctx, remoteClient, root, plainFileLimit)
			} else {
				found, err = listPlainCodeFiles(root)
			}
			paths, extraDirectories = found.Paths, found.ExtraDirectories
			plainSkipped = found.Skipped
			filesTruncated = found.Truncated
			if filesTruncated && !remote && err == nil {
				if top, folders, topErr := listFolderTop(root); topErr == nil {
					lazy, topFiles, ignoredDirs, extraDirectories = true, top, folders, nil
				}
			}
		} else if remote {
			paths, err = listRemoteCodeFiles(ctx, remoteClient, root)
			if err == nil {
				extraDirectories = listRemoteCodeEmptyDirectories(ctx, remoteClient, root)
			}
		} else {
			// Each reads the whole working tree: together they take as long
			// as the slowest.
			var wait sync.WaitGroup
			wait.Go(func() {
				defer a.recoverBackground()
				extraDirectories = listCodeEmptyDirectories(root)
			})
			wait.Go(func() {
				defer a.recoverBackground()
				ignoredFiles, ignoredDirs = listCodeIgnored(root)
			})
			paths, err = list(root)
			wait.Wait()
			if err != nil {
				extraDirectories, ignoredFiles, ignoredDirs = nil, nil, nil
			}
		}
		if remote && err == nil {
			// Says which folders are not the repository's own; most have none.
			attributes, _ = remoteClient.ReadFile(path.Join(root, ".gitattributes"))
		}
		many := !remote && len(paths) > codeIndexUnaskedFiles && !savedCodeSearchIndex(index)
		a.updateChanged(func() bool {
			if token != a.code.filesToken {
				return false
			}
			a.code.filesLoading = false
			a.code.filesLoaded = true
			// A menu opened while the list was read: read it again later.
			if a.menuShowing && a.code.files != nil {
				a.codeFilesDeferred = true
				return false
			}
			if filesTruncated && !a.code.filesTruncated {
				a.resetCodeSearchIndex()
			}
			a.code.filesTruncated, a.code.lazy, a.code.filesMany = filesTruncated, lazy, many
			a.code.topFiles = topFiles
			if err != nil {
				a.code.filesError = safeError(err)
				return a.workspaceTab == sectionCode
			}
			if remote && plain || lazy {
				a.code.extraDirectories = nil
			}
			if live := a.code.searchIndex.live; live != nil && !a.codeFilesPartial() && !slices.Equal(paths, a.code.files) {
				live.SetPaths(slices.Clone(paths))
			}
			a.code.replaceFiles(paths)
			a.checkLanguageServerFiles()
			a.code.remoteAttributes = attributes
			a.syncExplorerScope()
			a.code.ignoredFiles = ignoredFiles
			a.code.ignoredDirs = make(map[string]bool, len(ignoredDirs))
			for _, directory := range ignoredDirs {
				a.code.ignoredDirs[directory] = false
			}
			for _, directory := range extraDirectories {
				if a.code.extraDirectories == nil {
					a.code.extraDirectories = make(map[string]bool)
				}
				a.code.extraDirectories[directory] = true
			}
			if plainSkipped > 0 {
				a.notify("error", "Some files and folders could not be read",
					fmt.Sprintf("%d entries were skipped (permission denied or unreadable)", plainSkipped))
			}
			if !remote {
				a.pruneCodeDirectories(root)
			}
			a.syncCodeTree()
			a.applyPendingCodeReveal()
			// With the file list known, the folders not worth searching are
			// found. The search index starts only once the user has asked for
			// code: the Code page or a code search.
			a.refreshSmartSkips()
			if a.code.searchIndexWanted {
				a.ensureCodeSearchIndex()
			}
			if a.code.searchAfterFiles {
				a.code.searchAfterFiles = false
				a.beginCodeSearch()
			}
			return a.workspaceTab == sectionCode
		})
	}()
}

func (a *app) ensureCodeFiles() {
	if !a.code.filesLoaded && !a.code.filesLoading {
		a.requestCodeFiles()
	}
}

func (a *app) syncCodeTree() {
	a.code.treeDirty = false
	selectedPath := ""
	selectedDirectory := false
	if a.code.selectedRow >= 0 && a.code.selectedRow < len(a.code.rows) {
		item := a.code.rows[a.code.selectedRow]
		selectedPath = item.path
		selectedDirectory = item.isDirectory()
	}
	// Clearing Quick open returns to the document the user is actually viewing,
	// rather than leaving whatever unrelated row the filter last selected.
	clearingFilter := strings.TrimSpace(a.code.appliedFilter) != "" && strings.TrimSpace(a.code.filter) == ""
	revealActive := clearingFilter && a.code.active != "" && !isScratchCodePath(a.code.active)
	if revealActive {
		selectedPath, selectedDirectory = a.code.active, false
		for directory := path.Dir(a.code.active); directory != "." && directory != "/"; directory = path.Dir(directory) {
			if a.fileTreeCollapsed == nil {
				a.fileTreeCollapsed = make(map[string]bool)
			}
			a.fileTreeCollapsed[fileTreeCollapseKey(codeFileTreeScope, directory)] = false
		}
	}
	filter := strings.TrimSpace(a.code.filter)
	scope := a.code.searchFolder
	files := a.code.files
	restricted := a.code.explorer.scope != scopeWorkspace
	if restricted {
		files = a.code.explorer.paths
	} else {
		a.loadOpenedIgnoredDirectories()
		if filter != "" {
			files = a.filesByName()
		} else if a.code.lazy {
			files = a.code.topFiles
		}
	}
	var scopedFiles []string
	switch {
	case filter != "":
		// Ignored entries are browsed, never searched: a filter leaves them out.
		matches, ready := a.codeFilterMatches(scope, filter, files)
		if !ready {
			// The answer is being worked out; the rows stay as they were.
			a.code.treeDirty = true
			return
		}
		scopedFiles = matches
		a.code.visiblePaths = matches
	case restricted:
		for _, p := range files {
			if scope == "" || codePathWithin(p, scope) {
				scopedFiles = append(scopedFiles, p)
			}
		}
		a.code.visiblePaths = scopedFiles
	case scope == "" && len(a.code.ignoredFiles) == 0:
		// The list as it is: nothing to copy or check.
		scopedFiles = files
		a.code.visiblePaths = scopedFiles
	default:
		scopedFiles = make([]string, 0, len(files)+len(a.code.ignoredFiles))
		for _, filename := range slices.Concat(files, a.code.ignoredFiles) {
			if codePathWithin(filename, scope) {
				scopedFiles = append(scopedFiles, filename)
			}
		}
		// The tree builder needs them in path order, as the list itself is.
		sort.Strings(scopedFiles)
		a.code.visiblePaths = scopedFiles
	}
	a.code.appliedFilter = a.code.filter
	extraDirectories := make([]string, 0, len(a.code.extraDirectories))
	if !restricted {
		for directory := range a.code.extraDirectories {
			if codePathWithin(directory, scope) {
				extraDirectories = append(extraDirectories, directory)
			}
		}
		for directory := range a.code.ignoredDirs {
			if filter == "" && codePathWithin(directory, scope) {
				extraDirectories = append(extraDirectories, directory)
			}
		}
	}
	directories := filterCodePathsFzf(extraDirectories, a.code.filter)
	if a.fileTreeCollapsed == nil {
		a.fileTreeCollapsed = make(map[string]bool)
	}
	if filter != "" {
		for _, directory := range append(fileTreeDirectories(scopedFiles), directories...) {
			key := fileTreeCollapseKey(codeFileTreeScope, directory)
			if _, known := a.fileTreeCollapsed[key]; !known {
				a.fileTreeCollapsed[key] = true
			}
		}
	}
	collapsed := a.fileTreeCollapsed
	// Filtering reveals matches without changing the user's folder choices.
	if filter != "" {
		collapsed = nil
	}
	// Ancestors outside the opened workspace must not hide its contents while
	// the tree is built. Keep their repository-wide collapse choices intact;
	// only this scoped, temporary view treats the path to the root as expanded.
	if scope != "" && filter == "" {
		workspaceCollapsed := make(map[string]bool, len(collapsed))
		for key, value := range collapsed {
			workspaceCollapsed[key] = value
		}
		for directory := scope; directory != "." && directory != "/"; directory = path.Dir(directory) {
			workspaceCollapsed[fileTreeCollapseKey(codeFileTreeScope, directory)] = false
		}
		collapsed = workspaceCollapsed
	}
	// An active Quick open query presents fzf's ranked paths directly. Restore
	// the repository tree and its folder choices as soon as the query clears.
	if filter == "" {
		// A folder nobody has opened starts folded. It is settled as the tree
		// reaches it, so a huge repository's folders inside folded ones are
		// never walked.
		sort.Strings(directories)
		a.code.rows = buildFileTreeRowsFast(a.code.visiblePaths, directories, scope == "" && !singleFolderFoldingOff.Load(), func(directory string) bool {
			key := fileTreeCollapseKey(codeFileTreeScope, directory)
			if scope != "" && codePathWithin(scope, directory) {
				// The path to the opened folder is never folded.
				if _, known := a.fileTreeCollapsed[key]; !known {
					a.fileTreeCollapsed[key] = true
				}
				return false
			}
			folded, known := a.fileTreeCollapsed[key]
			if !known {
				a.fileTreeCollapsed[key] = true
				return true
			}
			return folded
		})
	} else {
		a.code.rows = buildFileTreeRowsWithDirectories(a.code.visiblePaths, directories, false, collapsed, codeFileTreeScope)
	}
	if scope != "" && filter == "" {
		// Paths stay repository-relative for Git and filesystem operations, but
		// the opened folder itself and its ancestors are not Explorer rows.
		// Rebasing only their visual depth makes its children the new top level.
		depth := strings.Count(scope, "/") + 1
		rows := a.code.rows[:0]
		for _, item := range a.code.rows {
			if item.isDirectory() && codePathWithin(scope, item.path) {
				continue
			}
			item.depth = max(0, item.depth-depth)
			rows = append(rows, item)
		}
		a.code.rows = rows
	}
	a.code.selectedRow, a.code.selectedSource = -1, -1
	if selectedPath != "" {
		for row, item := range a.code.rows {
			if item.path == selectedPath && item.isDirectory() == selectedDirectory {
				a.code.selectedRow, a.code.selectedSource = row, item.source
				break
			}
		}
	}
	if a.code.selectedRow < 0 && a.code.active != "" {
		for row, item := range a.code.rows {
			if !item.isDirectory() && item.path == a.code.active {
				a.code.selectedRow, a.code.selectedSource = row, item.source
				break
			}
		}
	}
	// The ordinary Explorer starts without a selection. Quick open still
	// prepares its first match so Enter can open it immediately.
	if filter != "" && len(a.code.rows) > 0 && a.code.selectedRow < 0 {
		a.code.selectedRow = firstFileTreeFile(a.code.rows)
		if a.code.selectedRow >= 0 {
			a.code.selectedSource = a.code.rows[a.code.selectedRow].source
		}
	}
	if revealActive && a.code.selectedRow >= 0 && a.code.rows[a.code.selectedRow].path == a.code.active {
		a.code.list.ScrollIntoView(a.code.selectedRow)
	}
}

// pruneCodeDirectories forgets only remembered empty folders that no longer
// exist as real directories. Git's file index cannot report this distinction.
func (a *app) pruneCodeDirectories(root string) {
	for directory := range a.code.extraDirectories {
		info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(directory)))
		if err != nil || !info.IsDir() {
			delete(a.code.extraDirectories, directory)
		}
	}
}

func (a *app) selectedCodePath() string {
	if a.code.selectedRow < 0 || a.code.selectedRow >= len(a.code.rows) {
		return ""
	}
	item := a.code.rows[a.code.selectedRow]
	if item.isDirectory() || item.source < 0 || item.source >= len(a.code.visiblePaths) {
		return ""
	}
	return a.code.visiblePaths[item.source]
}

func (a *app) selectCodeRow(row int) {
	if row < 0 || row >= len(a.code.rows) {
		return
	}
	a.code.selectedRow = row
	a.code.selectedSource = a.code.rows[row].source
}

func (a *app) openSelectedCodeFile() {
	if path := a.selectedCodePath(); path != "" {
		a.openCodeFile(path, 0)
	}
}

func (a *app) activeCodeDocument() *codeDocument {
	if a.code.active == "" {
		return nil
	}
	return a.code.documents[a.code.active]
}

// revealCodeFile makes an externally chosen file visible and selected in the
// explorer, even when a filter or collapsed directory previously hid it.
func (a *app) revealCodeFile(filename string) {
	a.code.sidebar = codeSidebarFiles
	a.code.filter = ""
	a.workspacePaneCollapsed[sectionCode] = false
	if a.fileTreeCollapsed == nil {
		a.fileTreeCollapsed = make(map[string]bool)
	}
	for directory := path.Dir(filename); directory != "." && directory != "/"; directory = path.Dir(directory) {
		a.fileTreeCollapsed[fileTreeCollapseKey(codeFileTreeScope, directory)] = false
	}
	a.code.pendingReveal = filename
	a.ensureCodeFiles()
	a.syncCodeTree()
	a.applyPendingCodeReveal()
}

// applyPendingCodeReveal finishes a reveal whose file index arrived after the
// editor action. The request token and resetCode keep it repository-local.
func (a *app) applyPendingCodeReveal() {
	if a.code.pendingReveal == "" && a.code.pendingRevealDirectory == "" {
		return
	}
	for row, item := range a.code.rows {
		if !item.isDirectory() && item.path == a.code.pendingReveal {
			a.selectCodeRow(row)
			a.code.list.ScrollIntoView(row)
			a.code.pendingReveal = ""
			return
		}
	}
	if a.code.pendingRevealDirectory != "" {
		for row, item := range a.code.rows {
			if item.isDirectory() && item.path == a.code.pendingRevealDirectory {
				a.selectCodeRow(row)
				a.code.list.ScrollIntoView(row)
				a.code.pendingRevealDirectory = ""
				return
			}
		}
	}
}

func (a *app) openCodeFile(path string, line int) {
	a.openCodeLocationMode(path, line, 0, false)
}

func (a *app) openCodeLocation(path string, line, column int) {
	a.openCodeLocationMode(path, line, column, false)
}

func (a *app) openPinnedCodeFile(path string, line int) {
	a.openCodeLocationMode(path, line, 0, true)
}

func (a *app) openCodeLocationMode(path string, line, column int, pinned bool) {
	if a.snapshot.Root == "" || !validCodeRelativePath(path) {
		return
	}
	a.openCodeDocumentLocation(path, "", false, line, column, pinned)
}

func (a *app) openCodeDocumentLocation(path, diskPath string, readOnly bool, line, column int, pinned bool) {
	a.code.comparison = nil
	if !a.code.navigating {
		source := a.currentCodeNavigationLocation()
		if source.path != path || line > 0 && (source.line != line || source.column != column) {
			a.recordEditorJump(source)
		}
	}
	a.pinModifiedCodePreview()
	// A file open in another column is shown there.
	if !slices.Contains(a.code.tabs, path) {
		a.code.setFocus(a.code.tabColumn(path))
	}
	if a.code.documents == nil {
		a.code.documents = make(map[string]*codeDocument)
	}
	document := a.code.documents[path]
	if document == nil {
		document = &codeDocument{path: path, diskPath: diskPath, readOnly: readOnly, blameEnabled: !readOnly && !isScratchCodePath(path), state: newCodeEditorState(path, nil)}
		document.state.Label = codePathLabel(path)
		a.code.documents[path] = document
	}
	a.forgetCachedCodePreview(document)
	if pinned && a.code.preview == path {
		a.code.preview = ""
	}
	if slices.Index(a.code.tabs, path) < 0 {
		// Keep the replaced preview within the cache budget so revisiting a
		// recent file can pick up its buffer and its place in the file.
		if !pinned && a.code.preview != "" {
			previewPath := a.code.preview
			previewDocument := a.code.documents[previewPath]
			if previewDocument != nil {
				a.closeCodeBlameDetailsFor(previewDocument)
				invalidateCodeBlame(previewDocument)
			}
			replaced := false
			for index, tab := range a.code.tabs {
				if tab == previewPath {
					a.code.tabs[index] = path
					if previewDocument != nil {
						a.code.cachedPreviews = append(a.code.cachedPreviews, previewDocument)
					}
					replaced = true
					break
				}
			}
			if !replaced {
				a.code.tabs = append(a.code.tabs, path)
			}
			a.code.preview = path
		} else {
			a.code.tabs = append(a.code.tabs, path)
			if !pinned {
				a.code.preview = path
			}
		}
	}
	// A newer ordinary navigation supersedes any queued search selection.
	document.pendingScroll = nil
	document.pendingSelection = false
	document.pendingSearchOptions = flit.Options{}
	a.code.active = path
	// A jump to a line goes to the view in this column.
	a.adoptFocusedCodeView()
	if diskPath == "" && !readOnly && !isScratchCodePath(path) {
		a.rememberCodeFile(path)
	}
	a.trimCodePreviewCache()
	for index, tab := range a.code.tabs {
		if tab == path {
			a.code.activeTab = index
			break
		}
	}
	if line > 0 {
		document.pendingLine = line
		document.pendingColumn = max(0, column)
		document.pendingUTF16 = false
	}
	// Blame is a mode of the Editor: once the user turned it on, the next file
	// opens with it showing, and it is on again when that file has loaded.
	keepBlame := a.code.keepBlame && !document.readOnly && !isScratchCodePath(path) && !document.blameFull && len(document.views) == 0
	if document.loaded {
		a.revealCodeLine(document)
		if keepBlame {
			a.showFullCodeBlame(document)
		}
		return
	}
	if keepBlame {
		document.pendingFullBlame = true
	}
	if !document.loading {
		a.requestCodeDocument(document)
	}
}

// newCodeEditorState creates the editor before a file's asynchronous read.
// Only its buffer changes when the contents arrive, keeping the editor and
// everything connected to it in the pane throughout the read.
func newCodeEditorState(name string, content []byte) *editor.State {
	buffer := editor.NewBuffer(string(content))
	buffer.SetLanguage(editor.LanguageFor(name))
	return &editor.State{BracketColors: true, Buffer: buffer, SoftWrap: true, LineNumbers: editor.LineNumbersOn, Label: name}
}

func (a *app) requestCodeDocument(document *codeDocument) {
	if document == nil || document.loading || a.snapshot.Root == "" || isUntitledCodePath(document.path) {
		return
	}
	if document.state == nil {
		document.state = newCodeEditorState(document.path, nil)
		document.state.Label = codePathLabel(document.path)
	}
	// The index's text is read after the file: the room for its change marks
	// is kept from the start, so the code does not move as it arrives.
	_, compares := a.session.(repository.IndexTextSession)
	document.state.ChangeColumn = compares && !document.readOnly && document.diskPath == ""
	if uri, ok := languageServerClassFileURI(document.diskPath); ok {
		a.requestClassFileDocument(document, uri)
		return
	}
	if a.location.IsRemote() && !isExternalCodePath(document.path) {
		a.requestRemoteCodeDocument(document)
		return
	}
	invalidateCodeBlame(document)
	root := a.snapshot.Root
	path := document.path
	onDisk := document.diskPath
	if onDisk == "" {
		onDisk = filepath.Join(root, filepath.FromSlash(path))
	}
	document.generation++
	token := document.generation
	document.loading = true
	document.binary, document.tooLarge, document.longLine = false, 0, false
	document.imagePreview = nil
	document.loadError = ""
	document.saveError = ""
	document.localStampKnown = false
	go func() {
		defer a.recoverBackground()
		// A binary file that is no image is told by its name or its first bytes,
		// and is not read: an archive or an image can be gigabytes.
		var content []byte
		var stamp localFileStamp
		var encoding textencoding.Encoding
		binary, unread := false, false
		onDisk := repository.ResolveWSLLink(onDisk)
		tooLarge, err := editorFileSize(onDisk, editorLimit(path))
		if err != nil || tooLarge > 0 {
			unread = true
		} else if !isMediaPath(path) && sniffBinaryFile(onDisk) {
			binary, unread = true, true
		} else {
			content, err = readWorkingFile(onDisk)
			stamp = stampLocalFile(content)
			if !isMediaPath(path) {
				content, encoding = textencoding.Decode(content)
			}
			binary = err == nil && bytes.IndexByte(content, 0) >= 0
		}
		longLine := err == nil && !unread && !binary && !isMediaPath(path) && hasHugeLine(content)
		var preview *mediaPreview
		if err == nil && !unread {
			if binary || isMediaPath(path) {
				decoded := decodeMediaData(content)
				if decoded.bitmap != nil {
					preview = &decoded
					binary = true
				}
			}
		}
		a.updateChanged(func() bool {
			current := a.code.documents[path]
			if current != document || token != document.generation {
				return false
			}
			defer a.trimCodePreviewCache()
			document.loading = false
			if err != nil && errors.Is(err, os.ErrNotExist) && document.pendingRevisionBlame != nil {
				// A file the commit had and the working tree no longer has:
				// its blame at that commit needs no current copy, so the
				// document stands in empty for the version to step back to.
				document.state.Buffer.Reset("")
				document.state.Buffer.SetLanguage(editor.LanguageFor(path))
				document.loaded = true
				// A blame read begun before the file answered is of nothing now.
				invalidateCodeBlame(document)
				a.applyPendingRevisionBlame(document)
				return a.codeDocumentShown(document)
			}
			if err != nil {
				document.loadError = safeError(err)
				return a.codeDocumentShown(document)
			}
			if !unread {
				document.localStamp, document.encoding = stamp, encoding
				document.localStampKnown = true
			}
			if tooLarge > 0 {
				// Shown like a binary file: nothing to edit, search or blame.
				binary, document.tooLarge = true, tooLarge
			}
			if longLine {
				binary, document.longLine = true, true
			}
			if binary {
				document.binary = true
				document.imagePreview = preview
				document.loaded = true
				return a.codeDocumentShown(document)
			}
			if binaryByName(document.path) || isLFSPointer(content) {
				// A binary type, or the text that stands in for one, is shown and not edited.
				document.readOnly, document.state.ReadOnly = true, true
			}
			position, scrollY := document.state.CursorPos(), document.state.ScrollY()
			document.state.Buffer.Reset(string(content))
			document.historyBase = editorHistoryBase(document)
			document.state.Buffer.SetLanguage(codeDocumentLanguage(document))
			document.state.GoTo(position)
			document.state.SetScrollY(scrollY)
			document.loaded = true
			a.restoreCodeRecoveryEntry(document)
			a.configureGoLanguageDocument(document)
			a.configureCodeBlame(document)
			a.revealCodeLine(document)
			a.requestCodeBlame(document)
			a.applyPendingFullBlame(document)
			return a.codeDocumentShown(document)
		})
	}()
}

func (a *app) revealCodeLine(document *codeDocument) {
	if document == nil || !document.loaded || document.state == nil || document.pendingLine <= 0 {
		return
	}
	line := document.pendingLine - 1
	column := document.pendingColumn
	selectMatch := document.pendingSelection
	searchOptions := document.pendingSearchOptions
	document.pendingLine, document.pendingColumn = 0, 0
	document.pendingSelection = false
	document.pendingSearchOptions = flit.Options{}
	if document.pendingUTF16 {
		column = languageServerUTF16ColumnToByte(document.state.Buffer.Line(line), column)
	}
	document.pendingUTF16 = false
	document.state.GoTo(editor.Pos{Line: line, Col: column})
	if selectMatch && line >= 0 && line < document.state.Buffer.LineCount() {
		text := document.state.Buffer.Line(line)
		if column >= 0 && column <= len(text) {
			start, end := flit.FirstRange(text[column:], searchOptions)
			if start == 0 {
				offset := document.state.Buffer.Offset(editor.Pos{Line: line, Col: column})
				document.state.Select(offset, offset+end)
			}
		}
	}
	document.state.ScrollTo(codeRevealTopLine(document.state, line))
	if document.pendingScroll != nil {
		document.state.SetScrollY(*document.pendingScroll)
		document.pendingScroll = nil
	}
}

func (a *app) saveCodeDocument(document *codeDocument) {
	a.saveCodeDocumentWithOverwrite(document, false)
}

func (a *app) saveCodeDocumentWithOverwrite(document *codeDocument, overwrite bool) {
	if document != nil && isUntitledCodePath(document.path) {
		a.saveUntitledCodeDocument(document, false, nil)
		return
	}
	if document != nil && isExternalCodePath(document.path) {
		a.saveExternalCodeDocument(document, overwrite)
		return
	}
	if a.location.IsRemote() {
		a.saveRemoteCodeDocument(document, nil)
		return
	}
	if document != nil && document.readOnly {
		return
	}
	// Structural file operations rename or remove paths off the UI thread.
	// Saving during one could recreate the source after it has moved.
	if a.code.fileOperationBusy || document == nil || document.state == nil || document.state.Buffer == nil || !document.state.Buffer.Modified() {
		return
	}
	a.applyEditorConfigOnSave(document)
	var content bytes.Buffer
	if _, err := document.state.Buffer.WriteTo(&content); err != nil {
		document.saveError = safeError(err)
		return
	}
	path := a.workingFilePath(document.path)
	encoded, err := textencoding.Encode(content.Bytes(), document.encoding)
	if err != nil {
		document.saveError = safeError(err)
		return
	}
	if err := writeWorkingFileChecked(path, encoded, document.localStamp, document.localStampKnown && !overwrite); err != nil {
		document.saveError = safeError(err)
		if errors.Is(err, errLocalFileModified) {
			a.confirmCodeDocumentConflict(document)
		}
		return
	}
	a.advanceEditorHistory(document, "Save")
	saved := slices.DeleteFunc(a.code.searchSaved, func(p string) bool { return p == document.path })
	a.code.searchSaved = append(saved[max(0, len(saved)-11):], document.path)
	document.state.Buffer.MarkSaved()
	document.localStamp = stampLocalFile(encoded)
	document.localStampKnown = true
	document.saveError = ""
	document.branchNotice = ""
	if filepath.Base(document.path) == ".editorconfig" {
		a.forgetEditorConfigs()
	}
	a.languageServersDocumentSaved(document)
	a.requestCodeBlame(document)
	a.flitChanged(document.path)
}

// languageServersDocumentSaved tells the servers of a document that it is on
// disk as they have it.
func (a *app) languageServersDocumentSaved(document *codeDocument) {
	if a.lsp.goServer != nil && strings.EqualFold(filepath.Ext(document.path), ".go") {
		a.syncGoLanguageServerDocument(document.path, document)
		a.lsp.goServer.DidSave(languageServerFileURI(a.workingFilePath(document.path)))
	}
	for _, server := range a.additionalLanguageServersForDocument(document) {
		a.syncManagedLanguageServerDocument(server, document.path, document)
		server.connection.DidSave(languageServerFileURI(a.workingFilePath(document.path)))
	}
}

func (a *app) confirmCodeDocumentConflict(document *codeDocument) {
	if document == nil || document.state == nil || document.state.Buffer == nil {
		return
	}
	version := document.state.Buffer.Version()
	a.askConfirm(confirmRequest{
		title:            "File changed on disk",
		message:          "This file changed on disk after it was opened.",
		detail:           "Reload discards your unsaved changes. Overwrite replaces the file on disk.",
		confirmLabel:     "Overwrite",
		alternativeLabel: "Reload",
		compare:          a.compareSavedChoice(document),
		destructive:      true,
		run: func() {
			if a.code.documents[document.path] == document && document.state != nil &&
				document.state.Buffer != nil && document.state.Buffer.Version() == version {
				a.saveCodeDocumentWithOverwrite(document, true)
			}
		},
		alternative: func() {
			if a.code.documents[document.path] == document {
				a.reloadCodeDocument(document)
			}
		},
	})
}

// refreshCleanCodeDocuments reads the open files again after the repository
// changed under them: discarding changes, a stash, a pull or another program
// rewrites a file the editor still shows. A document with unsaved edits is the
// user's work and is never replaced; its save notices the change instead. A
// clean one takes the new text in place, keeping the caret and the scroll, and
// the Markdown preview follows its buffer.
func (a *app) refreshCleanCodeDocuments() {
	remote := a.location.IsRemote()
	for path, document := range a.code.documents {
		if document == nil || remote && !isExternalCodePath(path) || document.readOnly || document.loading || !document.loaded ||
			document.binary || document.state == nil || document.state.Buffer == nil ||
			!document.localStampKnown || codeDocumentModified(document) {
			continue
		}
		onDisk := document.diskPath
		if onDisk == "" {
			onDisk = filepath.Join(a.snapshot.Root, filepath.FromSlash(path))
		}
		stamp, version := document.localStamp, document.state.Buffer.Version()
		read := readWorkingFile
		limit := editorLimit(path)
		go func() {
			defer a.recoverBackground()
			// A file that has grown past the limit keeps the text it had.
			if tooLarge, err := editorFileSize(onDisk, limit); err != nil || tooLarge > 0 {
				return
			}
			data, err := read(onDisk)
			if err != nil {
				return
			}
			changed := stampLocalFile(data)
			content, encoding := textencoding.Decode(data)
			if changed == stamp || bytes.IndexByte(content, 0) >= 0 || hasHugeLine(content) {
				return
			}
			a.updateChanged(func() bool {
				// Anything typed, saved or reloaded since the read wins.
				if a.code.documents[path] != document || document.loading || document.state == nil ||
					document.state.Buffer == nil || document.state.Buffer.Version() != version ||
					document.localStamp != stamp || codeDocumentModified(document) {
					return false
				}
				position, scrollY := document.state.CursorPos(), document.state.ScrollY()
				document.localStamp, document.encoding = changed, encoding
				document.localStampKnown = true
				document.state.Buffer.Reset(string(content))
				a.advanceEditorHistory(document, "External")
				document.state.GoTo(position)
				document.state.SetScrollY(scrollY)
				document.saveError = ""
				invalidateCodeBlame(document)
				a.requestCodeBlame(document)
				a.trimCodePreviewCache()
				return a.workspaceTab == sectionCode
			})
		}()
	}
}

func (a *app) reloadCodeDocument(document *codeDocument) {
	if document == nil || document.readOnly || a.location.IsRemote() && !isExternalCodePath(document.path) || a.code.documents[document.path] != document {
		return
	}
	if document.state != nil {
		position := document.state.CursorPos()
		document.pendingLine = position.Line + 1
		document.pendingColumn = position.Col
	}
	document.generation++
	document.loading = false
	document.state = nil
	document.loaded = false
	document.binary = false
	document.imagePreview = nil
	document.loadError = ""
	document.saveError = ""
	document.branchNotice = ""
	document.hoverState, document.hoverBlocks = nil, nil
	document.languageDiagnostics, document.languageDiagnosticsSent, document.languageDiagnosticDetails = nil, nil, nil
	a.code.problemsRev++
	document.localStampKnown = false
	document.editorConfigRead = false
	a.requestCodeDocument(document)
}

func (a *app) saveCodeEdits() {
	var untitled []*codeDocument
	for _, path := range a.code.allTabs() {
		if document := a.code.documents[path]; isUntitledCodePath(path) && codeDocumentModified(document) && !slices.Contains(untitled, document) {
			untitled = append(untitled, document)
		}
	}
	for _, document := range a.code.documents {
		if !isUntitledCodePath(document.path) {
			a.saveCodeDocumentByUser(document)
		}
	}
	a.saveUntitledInTurn(untitled)
}

func codeDocumentModified(document *codeDocument) bool {
	if document == nil || document.readOnly || document.state == nil || document.state.Buffer == nil {
		return false
	}
	// A new file is unsaved for as long as it holds anything, as in VS Code.
	// One written as its tab closed, in a close that then stopped, is as any
	// saved file until it is typed in again.
	if isUntitledCodePath(document.path) && !document.saved {
		return document.state.Buffer.Len() > 0
	}
	return document.state.Buffer.Modified()
}

func (a *app) pinModifiedCodePreview() {
	for i := range a.code.columnCount() {
		if column := a.code.columnAt(i); codeDocumentModified(a.code.documents[column.preview]) {
			column.preview = ""
		}
	}
}

// toggleCodeTabPreview keeps the temporary tab, or makes a kept tab the
// temporary one that the next file replaces. There is one temporary tab at most,
// so the one there was closes. A file with unsaved text stays kept.
func (a *app) toggleCodeTabPreview(path string) {
	// A new file, or one from outside the workspace, is not to be found again
	// in the explorer: its tab is never a preview, which another file replaces.
	if isScratchCodePath(path) {
		return
	}
	if !slices.Contains(a.code.tabs, path) {
		a.code.setFocus(a.code.tabColumn(path))
	}
	if a.code.preview == path {
		a.code.preview = ""
		return
	}
	a.pinModifiedCodePreview()
	if a.code.fileOperationBusy || !slices.Contains(a.code.tabs, path) || codeDocumentModified(a.code.documents[path]) {
		return
	}
	previous := a.code.preview
	a.code.preview = path
	index := slices.Index(a.code.tabs, previous)
	if index < 0 {
		return
	}
	a.code.tabs = slices.Delete(a.code.tabs, index, index+1)
	if document := a.code.documents[previous]; document != nil {
		a.closeCodeBlameDetailsFor(document)
		invalidateCodeBlame(document)
		a.code.cachedPreviews = append(a.code.cachedPreviews, document)
		a.trimCodePreviewCache()
	}
	if a.code.active == previous {
		a.code.active = path
	}
	a.code.activeTab = max(0, slices.Index(a.code.tabs, a.code.active))
}

// confirmCodeChanges never writes implicitly: Save, Don't Save and Cancel are
// explicit choices. The continuation owns removal of the approved documents.
func (a *app) confirmCodeChanges(paths []string, run func()) {
	var dirty []*codeDocument
	for _, path := range paths {
		if document := a.code.documents[path]; codeDocumentModified(document) {
			dirty = append(dirty, document)
		}
	}
	if len(dirty) == 0 {
		run()
		return
	}
	names := make([]string, len(dirty))
	for i, document := range dirty {
		names[i] = codePathLabel(document.path)
	}
	a.askConfirm(confirmRequest{
		title: "Unsaved changes", message: "Save your changes before closing?",
		detail: strings.Join(names, "\n"), confirmLabel: "Save", alternativeLabel: "Don't Save",
		alternative: func() {
			a.discardCodeRecovery(dirty)
			run()
		},
		compare: a.compareSavedChoice(dirty...),
		run: func() {
			a.saveUntitledThen(dirty, func(rest []*codeDocument, ok bool) {
				if ok {
					a.saveCodeDocumentsThen(rest, run)
				}
			})
		},
	})
}

// saveCodeDocumentsThen saves documents that have a file, and runs run once all
// of them are written.
func (a *app) saveCodeDocumentsThen(documents []*codeDocument, run func()) {
	// Files outside the workspace are on this computer even over SSH.
	if a.location.IsRemote() {
		var remote []*codeDocument
		for _, document := range documents {
			if !isExternalCodePath(document.path) {
				remote = append(remote, document)
				continue
			}
			if a.saveCodeDocument(document); codeDocumentModified(document) {
				return
			}
		}
		a.saveRemoteCodeDocuments(remote, func(ok bool) {
			if ok {
				run()
			}
		})
		return
	}
	for _, document := range documents {
		if a.code.documents[document.path] != document {
			return
		}
		a.saveCodeDocument(document)
		if codeDocumentModified(document) {
			return
		}
	}
	run()
}

func (a *app) dirtyCodePaths() []string {
	var paths []string
	for _, path := range a.code.allTabs() {
		if codeDocumentModified(a.code.documents[path]) {
			paths = append(paths, path)
		}
	}
	return paths
}

func (a *app) closeCodeFiles(paths []string) {
	if a.code.fileOperationBusy {
		return
	}
	// A file another column also holds only loses this column's tab: nothing of
	// it is lost, so there is nothing to ask.
	var last []string
	for _, path := range paths {
		if holding := a.codeColumnsHolding(path); len(holding) > 1 && slices.Contains(a.code.tabs, path) {
			a.rememberClosedCodeTab(path, a.code.id)
			a.closeCodeTab(path, a.code.id)
		} else {
			last = append(last, path)
		}
	}
	a.confirmCodeChanges(last, func() {
		for _, path := range last {
			for _, column := range a.codeColumnsHolding(path) {
				a.rememberClosedCodeTab(path, column)
			}
			a.removeCodeDocument(path)
		}
	})
}

func (a *app) closeCodeFile(path string) { a.closeCodeFiles([]string{path}) }

// discardCodeDocument removes a document after its on-disk file was deleted.
// It deliberately does not autosave: doing so could recreate a deleted file.
func (a *app) discardCodeDocument(path string) {
	if a.code.documents[path] != nil {
		a.removeCodeDocument(path)
	}
}

func (a *app) removeCodeDocument(path string) {
	delete(a.code.aiFiles, path)
	document := a.code.documents[path]
	if document == nil {
		return
	}
	a.forgetCachedCodePreview(document)
	document.generation++
	document.remoteSave.invalidate()
	a.closeCodeBlameDetailsFor(document)
	invalidateCodeBlame(document)
	_, listed := a.code.searchVersions[path]
	delete(a.code.documents, path)
	for _, column := range a.codeColumnsHolding(path) {
		a.dropCodeTab(path, column)
	}
	if listed && a.code.searchSubmitted != "" && !a.code.searchReplaceRunning {
		// Its matches came from the unsaved text, which is gone: search again
		// so the list shows what is on disk.
		a.beginCodeSearch()
	}
}

// closeCodeTab takes a file's tab out of one column, leaving the file open in
// the others.
func (a *app) closeCodeTab(path string, column int) {
	a.dropCodeTab(path, column)
	a.trimCodeViews(path)
	a.adoptFocusedCodeView()
	redraw()
}

func (a *app) dropCodeTab(path string, column int) {
	index := a.code.columnIndex(column)
	if index < 0 {
		return
	}
	held := a.code.columnAt(index)
	held.dropTab(path)
	if len(held.tabs) > 0 {
		return
	}
	a.code.removeColumn(index)
	if len(a.code.allTabs()) == 0 {
		// Nothing is open: the next visit starts at the folder, not at a file.
		a.rememberCodeFile("")
	}
}

// breadcrumbMemo memoizes one symbol-breadcrumb computation per frame key.
type breadcrumbMemo struct {
	ok      bool
	version uint64
	offset  int
	symbols *languageServerDocumentSymbol
	length  int
	value   string
}

// lookup reports the cached breadcrumb for the current frame, when the
// buffer version, the anchor offset and the symbols all match what was
// computed for.
func (m *breadcrumbMemo) lookup(version uint64, offset int, symbols []languageServerDocumentSymbol) (string, bool) {
	if !m.ok || m.version != version || m.offset != offset || m.length != len(symbols) {
		return "", false
	}
	var first *languageServerDocumentSymbol
	if len(symbols) > 0 {
		first = &symbols[0]
	}
	if first != m.symbols {
		return "", false
	}
	return m.value, true
}

// store remembers the breadcrumb computed for the current frame.
func (m *breadcrumbMemo) store(version uint64, offset int, symbols []languageServerDocumentSymbol, value string) {
	var first *languageServerDocumentSymbol
	if len(symbols) > 0 {
		first = &symbols[0]
	}
	m.ok = true
	m.version = version
	m.offset = offset
	m.symbols = first
	m.length = len(symbols)
	m.value = value
}

// cachedSymbolBreadcrumb computes languageServerSymbolBreadcrumb once per
// (buffer version, offset, symbols) combination. Callers must treat the
// symbols slice as immutable between edits; LSP replaces it wholesale on
// every refresh, which is what the pointer comparison detects.
func (m *breadcrumbMemo) cachedSymbolBreadcrumb(buffer *editor.Buffer, symbols []languageServerDocumentSymbol, offset int) string {
	version := buffer.Version()
	if value, ok := m.lookup(version, offset, symbols); ok {
		return value
	}
	value := languageServerSymbolBreadcrumb(symbols, buffer.String(), offset)
	m.store(version, offset, symbols, value)
	return value
}

// codeRevealTopLine is the line to scroll to the top so that line shows with
// some code above it. Putting the line itself first would leave it under the
// scope headers sticky scroll pins there, and hide it.
func codeRevealTopLine(state *editor.State, line int) int {
	margin := 8
	if first, last := state.VisibleLines(); last-first > 2*margin {
		margin = (last - first) / 3
	}
	return max(0, line-margin)
}
