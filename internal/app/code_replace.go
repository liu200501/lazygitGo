package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/flit"
	"github.com/FleetingEcho/flit/textencoding"
)

type codeSearchReplaceOpenDocument struct {
	unsaved    bool
	document   *codeDocument
	state      *editor.State
	generation uint64
	version    uint64
	content    string
	changes    flit.Replacement
}

type codeSearchReplaceOutcome struct {
	savedOpen  bool
	changed    []string
	open       []codeSearchReplaceOpenDocument
	pending    map[*codeDocument]int
	client     remoteWorkspaceClient
	count      int
	files      int
	failures   []string
	undo       codeSearchReplaceUndo
	undoOff    bool
	root       string
	generation uint64
}

func (a *app) hasWritableSearchResults() bool {
	for _, m := range a.code.searchResults {
		if !m.InLargeFile() && searchMatchDiff(m) == nil {
			return true
		}
	}
	return false
}

// requestCodeSearchReplaceAll validates the entire scope before opening the
// destructive confirmation. In particular, disk contents must never win over
// an unsaved editor buffer during a bulk replacement.
func (a *app) requestCodeSearchReplaceAll() {
	if a.code.scope.readOnlySearch() {
		return
	}
	if a.code.searchReplaceRunning || a.code.fileOperationBusy || a.code.filesLoading ||
		a.code.searchRunning || a.code.searchSubmitted == "" ||
		a.code.searchSubmitted != strings.TrimSpace(a.code.searchQuery) || !a.hasWritableSearchResults() || a.code.searchError != "" {
		return
	}
	if !a.searchBufferResultsCurrent() {
		return
	}
	detail := tr("Files on disk will change. Unsaved tabs will stay unsaved. Use Undo in each tab to revert its edits.")
	if a.onlyBufferMatches() {
		detail = tr("Only unsaved tabs will change. Use Undo in each tab to revert its edits.")
	}
	if slices.ContainsFunc(a.code.searchResults, func(m flit.Match) bool { return m.InLargeFile() }) {
		detail += "\n" + tr("Large files are read-only. Replace All skips them.")
	}
	searchToken := a.code.searchToken
	a.askConfirm(confirmRequest{
		title: tr("Replace All"), message: tr("Replace all matches in the selected files?"),
		detail:       detail,
		confirmLabel: tr("Replace All"), destructive: true,
		run: func() {
			if searchToken == a.code.searchToken {
				a.startCodeSearchReplaceAll()
			}
		},
	})
}

func (a *app) startCodeSearchReplaceAll() {
	a.startCodeSearchReplaceAllWithClient(nil)
}

// startCodeSearchReplaceAllWithClient uses one captured remote session for
// both closed files and the subsequent saves of clean open buffers. Passing
// nil resolves the session normally; the explicit form keeps remote tests
// independent of a live SSH server.
func (a *app) startCodeSearchReplaceAllWithClient(client remoteWorkspaceClient) {
	if a.code.searchReplaceRunning || a.code.fileOperationBusy || a.code.filesLoading || a.code.searchRunning || a.code.searchHasMore || a.code.searchError != "" || (len(a.code.searchResults) == 0 && client == nil) {
		return
	}
	options := a.code.searchSubmittedOptions
	if options.Query == "" || options.Query != strings.TrimSpace(a.code.searchQuery) {
		return
	}
	if !a.searchBufferResultsCurrent() {
		return
	}
	if _, err := options.RegularExpression(); err != nil {
		a.code.searchReplaceError = safeError(err)
		return
	}

	root := a.snapshot.Root
	generation := a.generation
	replacement := a.code.searchReplaceQuery
	preserveCase := a.code.searchPreserveCase
	scope := a.code.scope
	if scope.readOnlySearch() {
		return
	}
	allowed := a.editorReplaceTargets()
	if allowed == nil && len(a.code.searchResults) > 0 {
		allowed = make(map[string]bool)
		for _, m := range a.code.searchResults {
			if searchMatchDiff(m) == nil && !m.InLargeFile() {
				allowed[m.Path] = true
			}
		}
	}
	for _, match := range a.code.searchResults {
		if match.InLargeFile() {
			delete(allowed, match.Path)
		}
	}
	if allowed != nil && len(allowed) == 0 {
		return
	}
	var paths []string
	if allowed == nil {
		paths = append(paths, a.searchableFiles()...)
	} else {
		for name := range allowed {
			if !isScratchCodePath(name) && !a.code.searchBuffersOnly {
				paths = append(paths, name)
			}
		}
		slices.Sort(paths)
	}
	openByPath := make(map[string]codeSearchReplaceOpenDocument)
	pending := make(map[string]*codeDocument)
	readOnly := make(map[string]bool)
	for name, document := range a.code.documents {
		if allowed != nil && !allowed[name] || document == nil || !options.PathIncluded(codePathLabel(name)) {
			continue
		}
		if document.readOnly {
			readOnly[name] = true
			continue
		}
		if document.state != nil && document.state.Buffer != nil {
			openByPath[name] = codeSearchReplaceOpenDocument{
				unsaved:  codeDocumentModified(document),
				document: document, state: document.state, generation: document.generation,
				version: document.state.Buffer.Version(), content: document.state.Buffer.String(),
			}
		} else if document.loading {
			pending[name] = document
		}
	}
	outcome := codeSearchReplaceOutcome{
		pending: make(map[*codeDocument]int), client: client, root: root, generation: generation,
	}
	for name, document := range openByPath {
		changes, err := flit.PlanReplacement(document.content, options, replacement, preserveCase)
		if err != nil {
			a.code.searchReplaceError = safeError(err)
			return
		}
		document.document = a.code.documents[name]
		document.content = ""
		document.changes = changes
		outcome.open = append(outcome.open, document)
	}
	slices.SortFunc(outcome.open, func(left, right codeSearchReplaceOpenDocument) int {
		return strings.Compare(left.document.path, right.document.path)
	})

	if a.code.searchCancel != nil {
		a.code.searchCancel()
		a.code.searchCancel = nil
	}
	a.code.searchToken++
	a.code.searchRunning = false
	a.code.searchLoadingMore = false
	a.code.searchHasMore = false
	a.code.searchReplaceToken++
	token := a.code.searchReplaceToken
	a.code.searchReplaceRunning = true
	a.code.searchReplaceUndo = codeSearchReplaceUndo{}
	a.code.searchReplaceStatus = ""
	a.code.searchReplaceError = ""
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	a.code.searchReplaceCancel = cancel
	remote := a.location.IsRemote()
	var remoteErr error
	if remote && client == nil {
		client, remoteErr = a.remoteWorkspaceClient()
	}
	go func() {
		defer a.recoverBackground()
		if allowed == nil && remoteErr == nil && scope == scopeWorkspace {
			paths = scopedCodeSearchPaths(ctx, root, paths, options, client)
		}
		for _, candidate := range paths {
			if ctx.Err() != nil {
				return
			}
			if _, loaded := openByPath[candidate]; loaded || readOnly[candidate] || !options.PathIncluded(candidate) {
				continue
			}
			count, err := 0, remoteErr
			if remote {
				if err == nil {
					count, err = replaceRemoteWorkspaceFile(ctx, client, root, candidate, options, replacement, preserveCase)
				}
			} else {
				var undo codeSearchReplaceUndoFile
				var undoSize int
				count, undo, undoSize, err = replaceLocalWorkspaceFileRecorded(ctx, root, candidate, options, replacement, preserveCase, !outcome.undoOff)
				if err == nil && count > 0 && !outcome.undoOff {
					outcome.undo.files = append(outcome.undo.files, undo)
					if outcome.undo.bytes += undoSize; outcome.undo.bytes > codeSearchReplaceUndoLimit {
						// Too much to hold: stop keeping it, and keep no undo at all.
						outcome.undo, outcome.undoOff = codeSearchReplaceUndo{}, true
					}
				}
			}
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				outcome.failures = append(outcome.failures, fmt.Sprintf("%s: %s", candidate, safeError(err)))
				continue
			}
			if count > 0 {
				outcome.changed = append(outcome.changed, candidate)
				outcome.count += count
				outcome.files++
				if document := pending[candidate]; document != nil {
					outcome.pending[document] = count
				}
			}
		}
		a.updateChanged(func() bool {
			if token != a.code.searchReplaceToken || generation != a.generation || root != a.snapshot.Root {
				return false
			}
			a.applyCodeSearchReplaceOpenDocuments(ctx, token, remote, outcome)
			return true
		})
	}()
}

// applyCodeSearchReplaceOpenDocuments verifies each buffer again. A late
// user edit is skipped, never reset or marked saved. Remote saves finish in
// sequence through the same stamp and pending-save machinery as ordinary saves.
func (a *app) applyCodeSearchReplaceOpenDocuments(ctx context.Context, token uint64, remote bool, outcome codeSearchReplaceOutcome) {
	applyNext := func(index int) {}
	applyNext = func(index int) {
		if token != a.code.searchReplaceToken || outcome.generation != a.generation || outcome.root != a.snapshot.Root {
			return
		}
		if index == len(outcome.open) {
			a.finishCodeSearchReplace(token, outcome)
			return
		}
		planned := outcome.open[index]
		document := planned.document
		current := a.code.documents[document.path]
		if current != document || document.readOnly || document.state != planned.state ||
			document.generation != planned.generation || document.state == nil || document.state.Buffer == nil ||
			document.state.Buffer.Version() != planned.version || codeDocumentModified(document) != planned.unsaved {
			outcome.failures = append(outcome.failures, fmt.Sprintf("%s: %s", codePathLabel(document.path), tr("the open file changed during replacement")))
			applyNext(index + 1)
			return
		}
		if planned.changes.Count == 0 {
			applyNext(index + 1)
			return
		}
		edits := make([]editor.Edit, len(planned.changes.Edits))
		for i, edit := range planned.changes.Edits {
			edits[i] = editor.Edit(edit)
		}
		document.state.Buffer.Edit(edits...)
		outcome.count += planned.changes.Count
		outcome.files++
		if planned.unsaved || isScratchCodePath(document.path) {
			// A queued auto-save for the previous version must not save this edit.
			document.autoSaveVersion = document.state.Buffer.Version()
			applyNext(index + 1)
			return
		}
		outcome.savedOpen = true
		if remote {
			a.saveRemoteCodeDocumentWithClient(outcome.client, document, func(ok bool) {
				if !ok {
					outcome.failures = append(outcome.failures, fmt.Sprintf("%s: %s", document.path, document.saveError))
				}
				applyNext(index + 1)
			})
			return
		}
		a.saveCodeDocument(document)
		if codeDocumentModified(document) {
			outcome.failures = append(outcome.failures, fmt.Sprintf("%s: %s", document.path, document.saveError))
		}
		applyNext(index + 1)
	}
	applyNext(0)
}

func (a *app) finishCodeSearchReplace(token uint64, outcome codeSearchReplaceOutcome) {
	if token != a.code.searchReplaceToken || outcome.generation != a.generation || outcome.root != a.snapshot.Root {
		return
	}
	for document := range outcome.pending {
		current := a.code.documents[document.path]
		if current != document || document.state != nil {
			continue
		}
		// Retire reads that started before the disk replacement. A fresh read is
		// the only content now allowed to populate this pending document.
		document.generation++
		document.loading = false
		document.loadError = ""
		document.binary = false
		document.imagePreview = nil
		a.requestCodeDocument(document)
	}
	a.code.searchReplaceRunning = false
	a.code.searchReplaceCancel = nil
	a.code.searchReplaceUndo = codeSearchReplaceUndo{}
	if !outcome.undoOff && len(outcome.undo.files) > 0 {
		outcome.undo.root = outcome.root
		a.code.searchReplaceUndo = outcome.undo
	}
	a.code.searchReplaceStatus = trf("%d replacements in %d files", outcome.count, outcome.files)
	if outcome.count == 0 {
		a.code.searchReplaceStatus = tr("No matches to replace")
	}
	a.code.searchReplaceError = strings.Join(outcome.failures, "; ")
	a.flitChanged(outcome.changed...)
	if a.code.searchSubmitted != "" {
		if a.codeSearchIndexWillRebuild() {
			// The files changed, so the index is out of date and a search now
			// would be refused. The rebuild reruns the search when it is done.
			if a.code.searchCancel != nil {
				a.code.searchCancel()
				a.code.searchCancel = nil
			}
			a.code.searchToken++
			a.code.searchResults, a.code.searchRows = nil, nil
			a.code.searchHasMore, a.code.searchLoadingMore = false, false
			a.code.searchError = ""
			a.code.searchRunning = true
		} else {
			a.beginCodeSearch()
		}
	}
	if len(outcome.changed) > 0 || outcome.savedOpen {
		a.requestQuietRefresh()
	}
}

func replaceLocalWorkspaceFile(ctx context.Context, root, name string, options flit.Options, replacement string, preserveCase bool) (int, error) {
	count, _, _, err := replaceLocalWorkspaceFileRecorded(ctx, root, name, options, replacement, preserveCase, false)
	return count, err
}

// replaceLocalWorkspaceFileRecorded also returns what an undo needs when asked.
func replaceLocalWorkspaceFileRecorded(ctx context.Context, root, name string, options flit.Options, replacement string, preserveCase, record bool) (int, codeSearchReplaceUndoFile, int, error) {
	var undo codeSearchReplaceUndoFile
	undoSize := 0
	fail := func(err error) (int, codeSearchReplaceUndoFile, int, error) { return 0, undo, 0, err }
	cleaned, ok := flit.CleanPath(name)
	if !ok || flit.BinaryExtension(cleaned) || !options.PathIncluded(cleaned) {
		return 0, undo, 0, nil
	}
	resolvedRoot, err := flit.ResolveRoot(root)
	if err != nil {
		return fail(err)
	}
	filename, ok := flit.ResolvePath(resolvedRoot, cleaned)
	if !ok {
		return 0, undo, 0, nil
	}
	before, err := os.Stat(filename)
	if err != nil || !before.Mode().IsRegular() || before.Size() > flit.MaxFileSize {
		return 0, undo, 0, nil
	}
	data, err := readWorkingFile(filename)
	if err != nil {
		return 0, undo, 0, nil
	}
	after, err := os.Stat(filename)
	if err != nil || !sameCodeSearchReplaceFile(before, after) {
		return fail(errors.New("file changed while it was being read"))
	}
	if len(data) == 0 || int64(len(data)) > flit.MaxFileSize || ctx.Err() != nil {
		return 0, undo, 0, nil
	}
	text, encoding := textencoding.Decode(data)
	if bytes.IndexByte(text, 0) >= 0 {
		return 0, undo, 0, nil
	}
	changes, err := flit.PlanReplacement(string(text), options, replacement, preserveCase)
	if err != nil || changes.Count == 0 {
		return 0, undo, 0, err
	}
	encoded, err := textencoding.Encode([]byte(changes.Text), encoding)
	if err != nil {
		return fail(err)
	}
	current, err := os.Stat(filename)
	if err != nil || !sameCodeSearchReplaceFile(after, current) {
		return fail(errors.New("file changed before it could be replaced"))
	}
	if err = ctx.Err(); err != nil {
		return fail(err)
	}
	if err = writeWorkingFile(filename, encoded); err != nil {
		return fail(err)
	}
	if record {
		// Only after a successful write, from the text already in memory.
		undo, undoSize = newCodeSearchReplaceUndoFile(cleaned, string(text), changes)
		undo.encoding = encoding
	}
	return changes.Count, undo, undoSize, nil
}

func sameCodeSearchReplaceFile(left, right os.FileInfo) bool {
	return left != nil && right != nil && right.Mode().IsRegular() &&
		os.SameFile(left, right) && flit.ChangeTime(left) == flit.ChangeTime(right) &&
		left.Size() == right.Size() && left.ModTime().UnixNano() == right.ModTime().UnixNano()
}

func replaceRemoteWorkspaceFile(ctx context.Context, client remoteWorkspaceClient, root, name string, options flit.Options, replacement string, preserveCase bool) (int, error) {
	cleaned, ok := flit.CleanPath(name)
	if !ok || !options.PathIncluded(cleaned) {
		return 0, nil
	}
	data, stamp, err := readRemoteWorkingFile(client, root, cleaned)
	if err != nil {
		return 0, nil
	}
	if len(data) == 0 || len(data) > flit.MaxFileSize || ctx.Err() != nil {
		return 0, nil
	}
	text, encoding := textencoding.Decode(data)
	if bytes.IndexByte(text, 0) >= 0 {
		return 0, nil
	}
	changes, err := flit.PlanReplacement(string(text), options, replacement, preserveCase)
	if err != nil || changes.Count == 0 {
		return 0, err
	}
	encoded, err := textencoding.Encode([]byte(changes.Text), encoding)
	if err != nil {
		return 0, err
	}
	if _, err = writeRemoteWorkingFile(client, root, cleaned, encoded, stamp, true); err != nil {
		return 0, err
	}
	return changes.Count, nil
}
