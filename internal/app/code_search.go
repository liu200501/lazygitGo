package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/FleetingEcho/flit"
	"github.com/FleetingEcho/flit/textencoding"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui/editor"
)

// Scoped searches can opt into generated files by naming a path or glob.
// Discover those files separately from the Git-filtered Explorer and index.
func scopedCodeSearchPaths(ctx context.Context, root string, paths []string, options flit.Options, client remoteWorkspaceClient) []string {
	if options.File == "" && options.Folder == "" && len(flit.Globs(options.Include)) == 0 {
		return paths
	}
	args := []string{"ls-files", "-z", "--others", "--ignored", "--exclude-standard"}
	var output []byte
	var err error
	if client == nil {
		command := repository.GitCommand(ctx, root, args...)
		output, err = command.Output()
	} else {
		result, runErr := client.Run(ctx, root, "git", args...)
		output, err = result.Output, runErr
	}
	if err != nil {
		return paths
	}
	seen := make(map[string]bool, len(paths))
	for _, name := range paths {
		seen[name] = true
	}
	for name := range strings.SplitSeq(string(output), "\x00") {
		if ctx.Err() != nil {
			return paths
		}
		if validCodeRelativePath(name) && !seen[name] && options.PathIncluded(name) {
			paths = append(paths, name)
			seen[name] = true
		}
	}
	return paths
}

// codeSearchRequiresIndex is false only in editor tests, which read files directly.
var codeSearchRequiresIndex = true

// codeSearchRow is either a collapsible file heading (match == -1) or one
// match within that file, so the virtualized list can retain keyboard support.
type codeSearchRow struct {
	path    string
	match   int
	matches int
}

func (r codeSearchRow) isFile() bool { return r.match < 0 }

// searchMatchDiff is the diff line a match was found in, for a search of
// changes, and nil for one of files.
func searchMatchDiff(m flit.Match) *editorPatchMatch {
	diff, _ := m.Attached.(*editorPatchMatch)
	return diff
}

// buildCodeSearchRows is the allocation-heavy search projection. It is pure
// so a completed search worker can build even a very large result set before
// publishing one immutable slice to the UI thread.
func buildCodeSearchRows(matches []flit.Match, collapsed map[string]bool) []codeSearchRow {
	var rows []codeSearchRow
	for first := 0; first < len(matches); {
		path := matches[first].Path
		end := first + 1
		for end < len(matches) && matches[end].Path == path {
			end++
		}
		rows = append(rows, codeSearchRow{path: path, match: -1, matches: end - first})
		if !collapsed[path] {
			for match := first; match < end; match++ {
				rows = append(rows, codeSearchRow{path: path, match: match})
			}
		}
		first = end
	}
	return rows
}

// rebuildCodeSearchRows groups consecutive results from the same sorted file.
// The selected match is kept where possible; collapsing its file selects the
// file heading rather than leaving the list pointing at a hidden result.
func (a *app) rebuildCodeSearchRows() {
	selectedFile := ""
	if a.code.searchSelectedRow >= 0 && a.code.searchSelectedRow < len(a.code.searchRows) {
		row := a.code.searchRows[a.code.searchSelectedRow]
		if row.isFile() {
			selectedFile = row.path
		}
	}
	a.code.searchRows = buildCodeSearchRows(a.code.searchResults, a.code.searchCollapsed)
	a.syncCodeSearchSelection(selectedFile)
}

func (a *app) syncCodeSearchSelection(selectedFile string) {
	if len(a.code.searchRows) == 0 {
		a.code.searchSelected, a.code.searchSelectedRow = -1, -1
		return
	}
	if a.code.searchSelected < 0 || a.code.searchSelected >= len(a.code.searchResults) {
		a.code.searchSelected = 0
	}
	a.code.searchSelectedRow = -1
	for row, item := range a.code.searchRows {
		if selectedFile != "" && item.isFile() && item.path == selectedFile {
			a.code.searchSelectedRow = row
			break
		}
		if selectedFile == "" && item.match == a.code.searchSelected {
			a.code.searchSelectedRow = row
			break
		}
	}
	if a.code.searchSelectedRow < 0 {
		path := a.code.searchResults[a.code.searchSelected].Path
		for row, item := range a.code.searchRows {
			if item.isFile() && item.path == path {
				a.code.searchSelectedRow = row
				break
			}
		}
	}
}

func (a *app) selectCodeSearchRow(row int) {
	if row < 0 || row >= len(a.code.searchRows) {
		return
	}
	a.code.searchInteracted = true
	a.code.searchSelectedRow = row
	if match := a.code.searchRows[row].match; match >= 0 {
		a.code.searchSelected = match
	}
}

func (a *app) toggleCodeSearchFile(path string) {
	a.code.searchInteracted = true
	if a.code.searchCollapsed == nil {
		a.code.searchCollapsed = make(map[string]bool)
	}
	a.code.searchCollapsed[path] = !a.code.searchCollapsed[path]
	a.code.searchCollapsedSeq++
	a.rebuildCodeSearchRows()
}

func (a *app) revealCodeSearchMatch(match int) {
	a.code.searchInteracted = true
	if match < 0 || match >= len(a.code.searchResults) {
		return
	}
	if a.code.searchCollapsed[a.code.searchResults[match].Path] {
		a.code.searchCollapsedSeq++
	}
	delete(a.code.searchCollapsed, a.code.searchResults[match].Path)
	a.code.searchSelected = match
	a.code.searchSelectedRow = -1
	a.rebuildCodeSearchRows()
	for row, item := range a.code.searchRows {
		if item.match == match {
			a.code.searchSelectedRow = row
			a.code.searchList.ScrollIntoView(row)
			return
		}
	}
}

// codeSearchQueryChanged debounces reactive searches. Clearing the field is
// immediate: it cancels stale work, old results, and option highlights at once.
func (a *app) codeSearchQueryChanged() {
	if strings.TrimSpace(a.code.searchQuery) == "" {
		a.beginCodeSearch()
		return
	}
	// Every edit retires the previous search immediately. Only the replacement
	// search is debounced; an old spinner or result callback must not survive
	// while the user is typing a different query.
	if a.code.searchCancel != nil {
		a.code.searchCancel()
		a.code.searchCancel = nil
	}
	a.code.searchToken++
	a.code.searchRunning = false
	a.code.searchLoadingMore = false
	a.code.searchHasMore = false
	a.code.searchAfterFiles = false
	a.code.searchDebounceSeq++
	sequence := a.code.searchDebounceSeq
	scheduleCodeSearch(codeSearchDebounceDelay, func() {
		a.updateChanged(func() bool {
			if sequence != a.code.searchDebounceSeq {
				return false
			}
			a.beginCodeSearch()
			return a.workspaceTab == sectionCode
		})
	})
}

func (a *app) beginCodeSearch() {
	a.code.searchIndexWanted = true
	// A live index includes pending writes in its candidate snapshot.
	a.ensureCodeSearchIndex()
	a.code.searchHasMore = false
	a.code.searchLoadingMore = false
	a.startCodeSearch(flit.PageSize, false)
}

func (a *app) startCodeSearch(limit int, loadingMore bool) {
	a.code.searchDebounceSeq++
	rechecked := a.code.searchRechecking
	a.code.searchRechecking = false
	query := strings.TrimSpace(a.code.searchQuery)
	tagging := a.code.scope == scopeTags
	if a.code.filesLoading && (query != "" || tagging) {
		a.code.searchAfterFiles = true
		return
	}
	a.code.searchAfterFiles = false
	if a.code.searchCancel != nil {
		a.code.searchCancel()
		a.code.searchCancel = nil
	}
	a.code.searchToken++
	token := a.code.searchToken
	a.code.searchSubmitted = query
	folder, validFolder := normalizedCodeSearchFolder(a.code.searchFolder)
	if !validFolder {
		a.code.searchError = tr("Search folder must stay inside the repository")
		a.code.searchSubmittedOptions = flit.Options{}
		a.code.searchResults, a.code.searchRows = nil, nil
		a.code.searchBackend = flit.BackendNone
		a.code.searchRunning = false
		a.code.searchLoadingMore = false
		a.code.searchHasMore = false
		return
	}
	a.code.searchFolder = folder
	a.code.searchFolderDraft = folder
	if a.code.searchScopeFolder != "" && a.code.searchInclude != a.code.searchScopeFolder {
		a.code.searchScopeFolder = ""
	}
	if a.code.searchScopeFile != "" && a.code.searchInclude != a.code.searchScopeFile {
		a.code.searchScopeFile = ""
	}
	searchScopeFolder := a.code.searchScopeFolder
	if searchScopeFolder == "" {
		searchScopeFolder = folder
	}
	a.code.searchSubmittedOptions = flit.Options{
		Query:               query,
		CaseSensitive:       a.code.searchCaseSensitive,
		WholeWord:           a.code.searchWholeWord,
		RegularExpr:         a.code.searchRegularExpr,
		IndexDirectory:      a.codeSearchIndexDirectory(),
		Include:             a.code.searchInclude,
		Exclude:             a.code.searchExclude,
		Folder:              searchScopeFolder,
		File:                a.code.searchScopeFile,
		ExcludedDirectories: a.searchExclusions(),
	}
	if tagging {
		a.code.searchSubmittedOptions = codeTagSearchOptions(a.code.searchSubmittedOptions, a.code.searchTag)
	}
	a.code.searchError = ""
	a.code.searchNotice = ""
	if !loadingMore {
		a.code.searchResults, a.code.searchRows = nil, nil
		a.code.searchBackend = flit.BackendNone
		if a.code.searchCollapsed != nil {
			a.code.searchCollapsedSeq++
		}
		a.code.searchCollapsed = nil
		a.code.searchSelected, a.code.searchSelectedRow = -1, -1
	}
	a.code.searchVersions = nil
	a.code.searchBuffersOnly = false
	if query == "" && !tagging {
		if query == "" {
			a.code.searchCaseSensitive = false
			a.code.searchWholeWord = false
			a.code.searchRegularExpr = false
			a.code.searchInclude, a.code.searchExclude = "", ""
			a.code.searchScopeFolder, a.code.searchScopeFile = "", ""
			a.code.searchFiltersOpen = false
			// The already captured empty options remain the single source of
			// truth for highlighting; no cleared option can leak into a later run.
			a.code.searchSubmittedOptions = flit.Options{}
		}
		a.code.searchRunning = false
		a.code.searchLoadingMore = false
		a.code.searchHasMore = false
		return
	}
	root := a.snapshot.Root
	var paths []string
	options := a.code.searchSubmittedOptions
	options.Live = a.code.searchIndex.live
	options.Rank = a.searchRanking()
	buffers := a.captureSearchBuffers(options)
	var bufferMatches []flit.Match
	if !loadingMore {
		a.code.searchInteracted = false
	}
	scope := a.code.scope
	var files []repository.File
	reader, _ := a.session.(editorDiffReader)
	compare, _ := a.session.(editorCompareReader)
	if scope == scopeWorkspace || scope == scopeTags {
		paths = append(paths, a.searchableFiles()...)
	} else if scope == scopeMain {
		options.IndexDirectory = ""
	} else {
		files = a.scopedEditorFiles(scope)
		for _, f := range files {
			paths = append(paths, f.Path)
		}
		options.IndexDirectory = ""
	}
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	a.code.searchCancel = cancel
	a.code.searchRunning = true
	a.code.searchLoadingMore = loadingMore
	remote := a.location.IsRemote()
	var remoteClient remoteWorkspaceClient
	var remoteErr error
	if remote {
		remoteClient, remoteErr = a.remoteWorkspaceClient()
	}
	indexReady := a.codeSearchIndexDirectory() != ""
	var remoteIndex *remoteSearchIndex
	if remote && a.code.searchIndex.status == flit.StatusReady && (scope == scopeWorkspace || scope == scopeTags) {
		remoteIndex = a.code.searchIndex.remote
	}
	// An SSH workspace waits for its index like a local one: without it a
	// search would read every file over the connection.
	if remote {
		indexReady = !flit.Supported() || a.code.searchIndex.status == flit.StatusReady
	}
	buffersOnly := root == "" || (codeSearchRequiresIndex && !indexReady && (scope == scopeWorkspace || scope == scopeTags))
	a.code.searchBuffersOnly = buffersOnly
	collapsed := maps.Clone(a.code.searchCollapsed)
	collapsedRevision := a.code.searchCollapsedSeq
	if !loadingMore && options.Live != nil && options.IndexDirectory != "" {
		options.Rank.Preview = func(page []flit.Match) {
			if len(bufferMatches) > 0 {
				n := min(len(bufferMatches), flit.PageSize)
				page = append(append([]flit.Match(nil), bufferMatches[:n]...), page[:min(len(page), flit.PageSize-n)]...)
			}
			page = flit.Rank(page, options)
			rows := buildCodeSearchRows(page, collapsed)
			a.updateChanged(func() bool {
				if token != a.code.searchToken || !a.code.searchRunning || ctx.Err() != nil {
					return false
				}
				a.code.searchResults = page
				a.code.searchRows = rows
				a.code.searchBackend = flit.BackendFlit
				a.code.searchLoadingMore = true
				a.code.searchHasMore = true
				a.code.searchSelected = 0
				a.syncCodeSearchSelection("")
				return a.workspaceTab == sectionCode
			})
		}
	}
	go func() {
		defer a.recoverBackground()
		var matches []flit.Match
		var backend flit.Backend
		var err error
		rebuildRemote := false
		if scope == scopeMain && !buffersOnly {
			paths, err = editorMainPaths(ctx, compare)
		}
		buffers.selectScope(paths, scope)
		if err == nil {
			bufferMatches, err = buffers.search(ctx, options)
		}
		if err == nil && buffersOnly && len(buffers) == 0 && root != "" {
			err = flit.ErrIndexRequired
		}
		if err == nil && !buffersOnly {
			if scope >= scopeAdded {
				matches, err = searchEditorDiff(ctx, reader, files, scope, options, limit)
			} else if remote {
				err = remoteErr
				if err == nil {
					if scope == scopeWorkspace || scope == scopeTags {
						paths = scopedCodeSearchPaths(ctx, root, paths, options, remoteClient)
					}
					disk, narrowed := buffers.diskPaths(paths), false
					if remoteIndex != nil {
						disk, narrowed, rebuildRemote = remoteIndex.narrow(ctx, remoteClient, root, disk, options)
					}
					if rebuildRemote {
						// Too much changed, as after switching branches: wait for
						// the new index instead of reading every file.
						buffersOnly, err = true, flit.ErrIndexRequired
					} else {
						var contents *remoteContents
						if remoteIndex != nil {
							contents = &remoteIndex.contents
						}
						matches, backend, err = searchRemoteWorkspaceFiles(ctx, remoteClient, root, disk, options, limit, contents)
					}
					if narrowed {
						backend = flit.BackendFlit
					}
				}
			} else {
				listed := len(paths)
				if scope == scopeWorkspace || scope == scopeTags {
					paths = scopedCodeSearchPaths(ctx, root, paths, options, nil)
				}
				if len(paths) != listed && options.Live == nil {
					// A live index also handles explicitly scoped, ignored files.
					options.IndexDirectory = ""
				}
				if err == nil {
					matches, backend, err = runCodeSearch(ctx, root, buffers.diskPaths(paths), options, limit)
				}
			}
		}
		more := !options.Rank.Streaming && err == nil && len(matches) == limit
		if errors.Is(err, flit.ErrIndexRequired) && len(buffers) > 0 {
			buffersOnly = true
			err = nil
			matches = nil
		}
		matches = append(matches, bufferMatches...)
		var rows []codeSearchRow
		if ctx.Err() == nil {
			matches = flit.Rank(matches, options)
			rows = buildCodeSearchRows(matches, collapsed)
		}
		a.updateChanged(func() bool {
			if token != a.code.searchToken || ctx.Err() != nil {
				return false
			}
			a.code.searchRunning = false
			a.code.searchLoadingMore = false
			a.code.searchCancel = nil
			if rebuildRemote {
				a.rebuildRemoteSearchIndex()
			}
			if options.Live != nil && options.IndexDirectory != "" && err == nil && !rechecked {
				options.Live.Verify()
			}
			a.code.searchError = safeError(err)
			a.code.searchNotice = ""
			a.code.searchBuffersOnly = buffersOnly
			if options.Rank.LargeTruncated {
				a.code.searchNotice = tr("Showing the first 10,000 large-file matches. Narrow the search to see others.")
			} else if slices.ContainsFunc(matches, func(m flit.Match) bool { return m.InLargeFile() }) {
				a.code.searchNotice = tr("Large files are read-only. Replace All skips them.")
			} else if buffersOnly && err == nil {
				a.code.searchNotice = tr("Searching unsaved tabs only. Workspace search is unavailable.")
			} else if errors.Is(err, flit.ErrIndexRequired) {
				a.code.searchError = ""
				a.code.searchNotice = a.codeSearchIndexNotice()
			}
			if options.Rank.LargeExcluded {
				a.code.searchNotice = strings.TrimSpace(a.code.searchNotice + " " + tr("Some large files exceed the search limits. Check Settings → Cache."))
			}
			if a.code.searchInteracted && a.code.searchSelected >= 0 && a.code.searchSelected < len(a.code.searchResults) {
				// Global ranking may move a file between the first paint and completion.
				selected := a.code.searchResults[a.code.searchSelected]
				for i := range matches {
					m := &matches[i]
					if m.Path == selected.Path && m.Line == selected.Line && m.Column == selected.Column {
						a.code.searchSelected = i
						break
					}
				}
			} else if !loadingMore {
				a.code.searchSelected = 0
			}
			a.code.searchResults = matches
			a.code.searchBackend = backend
			a.code.searchHasMore = more
			selectedFile := ""
			if a.code.searchSelectedRow >= 0 && a.code.searchSelectedRow < len(a.code.searchRows) &&
				a.code.searchRows[a.code.searchSelectedRow].isFile() {
				selectedFile = a.code.searchRows[a.code.searchSelectedRow].path
			}
			if collapsedRevision != a.code.searchCollapsedSeq {
				// The user folded a file while this read was running. Preserve
				// that newer UI action rather than repainting the worker's stale
				// snapshot with the opposite expansion state.
				rows = buildCodeSearchRows(matches, a.code.searchCollapsed)
			}
			a.code.searchRows = rows
			a.syncCodeSearchSelection(selectedFile)
			if !loadingMore && a.code.searchHasMore {
				// Backends without streaming complete the query in one
				// second scan. Repeatedly enlarging a cap would rescan every
				// earlier match once per page and leave the count incomplete
				// until the user reached the end of the result list.
				a.startCodeSearch(flit.AllResults, true)
			}
			return a.workspaceTab == sectionCode
		})
	}()
}

func (a *app) openCodeSearchMatch(match flit.Match) {
	a.openCodeSearchMatchMode(match, false)
}

func (a *app) openCodeSearchMatchMode(match flit.Match, pinned bool) {
	a.code.largePreviewToken++
	if match.InLargeFile() {
		a.previewLargeSearchMatch(match)
		return
	}
	if hit := searchMatchDiff(match); hit != nil {
		state := &editor.DiffState{}
		state.SetPatch(*hit.patch)
		state.GoToHunk(hit.hunk)
		a.code.comparison = &editorComparison{title: hit.kind + " · " + match.Path + " " + hit.sign + fmt.Sprint(match.Line), state: state}
		return
	}
	if v, ok := a.code.searchVersions[match.Path]; ok && !v.current(a.code.documents[match.Path]) {
		a.beginCodeSearch()
		return
	}
	if isScratchCodePath(match.Path) && a.code.documents[match.Path] == nil {
		return
	}
	if !pinned && a.previewCodeSearchReplacement(match.Path) {
		return
	}
	if isScratchCodePath(match.Path) {
		d := a.code.documents[match.Path]
		a.openCodeDocumentLocation(match.Path, d.diskPath, d.readOnly, match.Line, match.Column-1, true)
	} else {
		a.openCodeLocationMode(match.Path, match.Line, match.Column-1, pinned)
	}
	document := a.code.documents[match.Path]
	if document == nil {
		return
	}
	// Keep the submitted options with the pending location: asynchronous file
	// loading must select this result even if another search starts meanwhile.
	document.pendingLine = match.Line
	document.pendingColumn = max(0, match.Column-1)
	document.pendingUTF16 = false
	document.pendingSelection = true
	document.pendingSearchOptions = a.code.searchSubmittedOptions
	a.revealCodeLine(document)
}

func (a *app) navigateCodeSearch(direction int) {
	match, ok := wrappedSearchRow(a.code.searchSelected, len(a.code.searchResults), direction)
	if !ok {
		return
	}
	a.revealCodeSearchMatch(match)
	a.openCodeSearchMatch(a.code.searchResults[match])
}

// codeSearchReplacePreviewMaxBytes keeps a click from planning a replacement
// across a huge file on the interface thread.
const codeSearchReplacePreviewMaxBytes = 4 << 20

// previewCodeSearchReplacement opens a diff of one file as Replace All would
// leave it, while the replace field is open. A double click still opens the
// file. It reports false when there is nothing to preview, so the click opens
// the file as usual.
func (a *app) previewCodeSearchReplacement(name string) bool {
	if !a.code.searchReplaceOpen || a.code.scope.readOnlySearch() || (a.location.IsRemote() || a.snapshot.Root == "") && !codeDocumentModified(a.code.documents[name]) {
		return false
	}
	options := a.code.searchSubmittedOptions
	if options.Query == "" {
		return false
	}
	var content string
	if document := a.code.documents[name]; document != nil && document.state != nil && document.state.Buffer != nil {
		content = document.state.Buffer.String()
	} else {
		data, err := readWorkingFile(a.workingFilePath(name))
		if err != nil {
			return false
		}
		text, _ := textencoding.Decode(data)
		content = string(text)
	}
	if len(content) > codeSearchReplacePreviewMaxBytes || strings.IndexByte(content, 0) >= 0 {
		return false
	}
	plan, err := flit.PlanReplacement(content, options, a.code.searchReplaceQuery, a.code.searchPreserveCase)
	if err != nil || plan.Count == 0 {
		return false
	}
	a.compareEditorText(codePathLabel(name)+" ("+tr("Replace Preview")+")", content, plan.Text)
	return true
}

// codeSearchIndexNotice says why search cannot run yet and what happens next.
func (a *app) codeSearchIndexNotice() string {
	state := a.code.searchIndex
	switch {
	case a.codeIndexHeld() && !a.location.IsRemote():
		return tr("This folder has a lot of files, so it is not indexed unless you ask. Click the index button to index it.")
	case a.codeSearchIndexStopped():
		return tr("Indexing is stopped, so search is unavailable. Click the index button to start it.")
	case state.status == flit.StatusUnavailable:
		return tr("This repository is over the index size limit, so it cannot be searched. You can raise the limit in Settings → Cache.")
	case state.opening && !a.location.IsRemote():
		return tr("Checking the code search index. Your search will run as soon as it is ready.")
	case state.opening:
		return tr("Loading the saved code search index. Your search will run as soon as it is ready.")
	case state.busy || state.status == flit.StatusChecking || state.status == flit.StatusStale || state.requested:
		return tr("Building the code search index. Your search will run as soon as it is ready.")
	}
	return tr("This repository is not indexed yet. Click the index button to build it; your search will then run.")
}
