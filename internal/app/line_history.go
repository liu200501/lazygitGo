package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

const lineHistoryLabel = "History of these lines"

const (
	// lineHistoryRowHeight is a commit's row: its subject and, under it, who
	// made it and when.
	lineHistoryRowHeight = 62
	lineHistoryListWidth = 360
)

type lineHistoryState struct {
	open        bool
	path        string
	first, last int
	loading     bool
	listScroll  *ui.ScrollState
	// sinceSplit keeps another branch's search to what it did after it split
	// from this one; off, its whole history of the lines is read.
	sinceSplit bool
	// exhausted says the last read found nothing past what is listed.
	exhausted bool
	cacheKey  string
	err       string
	// notice says why there is no history to show when nothing went wrong,
	// such as a branch without the file.
	notice   string
	changes  []repository.LineChange
	selected int
	// diff is the chosen commit's change to the lines, in the shared viewer.
	diff       *editor.DiffState
	diffHash   string
	diffFault  string
	token      uint64
	generation uint64
	cancel     context.CancelFunc
	// ref is the branch the lines are followed onto; empty reads this branch's
	// own history. refLabel is what the branch picker shows for it.
	ref, refLabel string
	// query narrows the commit list, and listWidth and listCollapsed are the
	// list pane's size and whether it is folded away.
	query string
	// pathDraft, firstDraft and lastDraft are what the file and line fields
	// hold, before Search makes them the lines the dialog is about.
	pathDraft, firstDraft, lastDraft string
	// fileCursor is the file chosen in the list of fuzzy matches.
	fileCursor int
	fileList   listState
	// preview is the read-only editor of the file the form names, and
	// previewPath the file it holds.
	preview     *editor.State
	previewPath string
	// fileChoices caches the fuzzy matches for fileChoicesFor, which fzf spends
	// real time on in a large repository.
	fileChoices    []string
	fileChoicesFor string
	listWidth      float32
	listCollapsed  bool
}

// codeSelectedLines is the lines of document the selection touches, counted
// from 1: the caret's line when nothing is selected. A selection that ends at
// the start of a line does not take that line.
func codeSelectedLines(document *codeDocument) (first, last int) {
	return editorSelectedLines(document.state)
}

// editorSelectedLines is codeSelectedLines of an editor on its own.
func editorSelectedLines(state *editor.State) (first, last int) {
	selection := state.Selection()
	buffer := state.Buffer
	start, end := buffer.Pos(selection.Start()), buffer.Pos(selection.End())
	first, last = start.Line+1, end.Line+1
	if !selection.Empty() && end.Col == 0 && last > first {
		last--
	}
	return first, last
}

func (a *app) lineHistoryAvailable(document *codeDocument) bool {
	if _, ok := a.session.(repository.LineHistorySession); !ok {
		return false
	}
	return document != nil && !document.readOnly && document.state != nil && document.state.Buffer != nil
}

// openLineHistory shows the commits that changed the selected lines.
func (a *app) openLineHistory(document *codeDocument) {
	if !a.lineHistoryAvailable(document) {
		return
	}
	if document.state.Buffer.Modified() {
		// Git reads the file on disk, whose line numbers may differ.
		a.notify("warning", "Save the file first", tr("Line history reads the saved file."))
		return
	}
	first, last := codeSelectedLines(document)
	a.openLineHistoryAt(document.path, first, last, "")
}

// openLineHistoryAt shows the commits that changed lines first to last of the
// file at path, counted as the file in the working tree has them. A ref follows
// them onto that branch.
func (a *app) openLineHistoryAt(path string, first, last int, ref string) {
	a.openLineHistoryWith(path, first, last, ref, true)
}

// lineHistoryCached is a finished line history kept for the next opening.
type lineHistoryCached struct {
	changes   []repository.LineChange
	selected  string
	exhausted bool
}

const lineHistoryCacheLimit = 12

// lineHistoryKey names what a history was read from, or is empty for one that
// is read afresh every time. Line numbers mean what the file holds, so the file
// on disk is part of the name; another branch can move with any fetch, and a
// file over SSH cannot be looked at cheaply, so neither is kept.
func (a *app) lineHistoryKey() string {
	state := &a.lineHistory
	if state.ref != "" || a.location.IsRemote() {
		return ""
	}
	info, err := os.Stat(a.workingFilePath(state.path))
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d|%s|%s|%d-%d|%d|%d", a.generation, a.snapshot.HeadHash, state.path, state.first, state.last,
		info.Size(), info.ModTime().UnixNano())
}

// rememberLineHistory keeps the history just read under key, newest last,
// dropping the oldest beyond lineHistoryCacheLimit.
func (a *app) rememberLineHistory(key string) {
	state := &a.lineHistory
	if key == "" || state.loading || state.err != "" {
		return
	}
	if a.lineHistoryCache == nil {
		a.lineHistoryCache = map[string]lineHistoryCached{}
	}
	if _, kept := a.lineHistoryCache[key]; !kept {
		a.lineHistoryOrder = append(a.lineHistoryOrder, key)
	}
	selected := ""
	if state.selected >= 0 && state.selected < len(state.changes) {
		selected = state.changes[state.selected].Commit.Hash
	}
	a.lineHistoryCache[key] = lineHistoryCached{changes: state.changes, selected: selected, exhausted: state.exhausted}
	for len(a.lineHistoryOrder) > lineHistoryCacheLimit {
		delete(a.lineHistoryCache, a.lineHistoryOrder[0])
		a.lineHistoryOrder = a.lineHistoryOrder[1:]
	}
}

// openLineHistoryWith opens the history of lines. record saves it in Recent;
// opening one from Recent does not save it again. A history read lately shows
// at once, and the refresh button asks Git again.
func (a *app) openLineHistoryWith(path string, first, last int, ref string, record bool) {
	if _, ok := a.session.(repository.LineHistorySession); !ok {
		return
	}
	if record && a.recordLineHistory != nil && path != "" {
		a.recordLineHistory(path, first, last, ref)
	}
	state := &a.lineHistory
	sinceSplit := state.open && state.sinceSplit && ref != "" && state.ref == ref
	a.closeLineHistory()
	// The pane sizes and the fold outlive one opening.
	width, collapsed := state.listWidth, state.listCollapsed
	if width == 0 {
		width = lineHistoryListWidth
	}
	// Submitting new line numbers in the same dialog keeps its branch scope.
	label := strings.TrimPrefix(strings.TrimPrefix(ref, "refs/remotes/"), "refs/heads/")
	*state = lineHistoryState{open: true, path: path, first: first, last: last, ref: ref, refLabel: label, sinceSplit: sinceSplit,
		token: state.token, generation: a.generation, listWidth: width, listCollapsed: collapsed,
		pathDraft: path, firstDraft: lineText(first), lastDraft: lineText(last)}
	if path == "" || first == 0 {
		// Nothing to read yet: the fields ask for the file and the lines.
		return
	}
	state.cacheKey = a.lineHistoryKey()
	if cached, ok := a.lineHistoryCache[state.cacheKey]; ok {
		state.changes, state.exhausted = cached.changes, cached.exhausted
		for i, change := range cached.changes {
			if change.Commit.Hash == cached.selected {
				state.selected = i
			}
		}
		if len(cached.changes) > 0 {
			a.selectLineChange(state.selected)
		}
		return
	}
	a.runLineHistory()
}

func lineText(line int) string {
	if line <= 0 {
		return ""
	}
	return fmt.Sprint(line)
}

// openLineHistoryForm opens the dialog from the command palette: on the lines
// selected in the open file when there are any, otherwise with empty fields for
// the file and the lines to be typed.
func (a *app) openLineHistoryForm() {
	if _, ok := a.session.(repository.LineHistorySession); !ok {
		return
	}
	if document := a.activeCodeDocument(); a.lineHistoryAvailable(document) && !document.state.Buffer.Modified() {
		a.openLineHistory(document)
		return
	}
	path := ""
	if document := a.activeCodeDocument(); document != nil {
		path = document.path
	}
	a.openLineHistoryWith(path, 0, 0, "", false)
}

// lineHistoryFileChoices are the repository's files that the text in the File
// field fuzzily matches, as fzf ranks them: none once the text already names a
// file, or while nothing is typed.
func (a *app) lineHistoryFileChoices() []string {
	const limit = 300
	state := &a.lineHistory
	text := strings.TrimSpace(state.pathDraft)
	if !state.open || text == "" || !a.code.filesLoaded {
		return nil
	}
	key := fmt.Sprintf("%d|%s", len(a.code.files), text)
	if state.fileChoicesFor == key {
		return state.fileChoices
	}
	var matches []string
	if !slices.Contains(a.code.files, strings.TrimPrefix(text, "./")) {
		matches = filterCodePathsFzf(a.code.files, text)
		if len(matches) > limit {
			matches = matches[:limit]
		}
	}
	state.fileChoices, state.fileChoicesFor = matches, key
	return matches
}

// resetLineHistoryForm empties the fields and what they showed, so another file
// can be looked up from nothing.
func (a *app) resetLineHistoryForm() {
	state := &a.lineHistory
	if state.cancel != nil {
		state.cancel()
	}
	state.token++
	state.path, state.first, state.last = "", 0, 0
	state.pathDraft, state.firstDraft, state.lastDraft = "", "", ""
	state.ref, state.refLabel, state.query, state.sinceSplit = "", "", "", false
	state.changes, state.selected, state.diff, state.diffHash, state.diffFault = nil, 0, nil, "", ""
	state.loading, state.err, state.notice, state.fileCursor = false, "", "", 0
	state.preview, state.previewPath = nil, ""
}

// searchLineHistory makes the typed file and lines the ones the dialog is
// about and reads their history.
func (a *app) searchLineHistory() {
	state := &a.lineHistory
	path := strings.TrimSpace(state.pathDraft)
	first, errFirst := strconv.Atoi(strings.TrimSpace(state.firstDraft))
	last := first
	var errLast error
	if text := strings.TrimSpace(state.lastDraft); text != "" {
		last, errLast = strconv.Atoi(text)
	}
	switch {
	case path == "":
		state.err = tr("Type the file to look at.")
		return
	case errFirst != nil || errLast != nil || first < 1 || last < 1:
		state.err = tr("Type the line numbers, such as 12 and 30.")
		return
	}
	if last < first {
		first, last = last, first
	}
	files := a.lineReferenceFiles(path)
	if len(files) == 0 {
		// A fuzzy match must be unambiguous too.
		files = a.lineHistoryFileChoices()
	}
	if len(files) == 1 {
		path = files[0]
	} else if len(files) == 0 {
		state.err = trf("%s is not a file of this repository.", path)
		return
	} else {
		state.err = trf("%s could mean several files. Type more of its path.", path)
		return
	}
	a.openLineHistoryWith(path, first, last, state.ref, true)
}

// runLineHistory reads the history of the lines the dialog is about, on the
// branch it has chosen, and replaces what it showed.
func (a *app) runLineHistory() { a.readLineHistory(false) }

// readLineHistory reads the lines' history afresh, or with more the next page
// after the commits already listed.
func (a *app) readLineHistory(more bool) {
	state := &a.lineHistory
	reader, ok := a.session.(repository.LineHistorySession)
	if !ok || state.path == "" || state.first < 1 {
		return
	}
	if _, paged := a.session.(repository.LineHistoryPagedSession); more && (!paged || state.loading) {
		return
	}
	if state.cancel != nil {
		state.cancel()
	}
	ctx, cancel := context.WithCancel(a.snapshot.ReadContext(a.repositoryWork.Context()))
	state.token++
	state.loading, state.err, state.notice, state.cancel = true, "", "", cancel
	var listed []repository.LineChange
	if more {
		listed = slices.Clone(state.changes)
	} else {
		state.changes, state.selected, state.diff, state.diffHash, state.diffFault = nil, 0, nil, "", ""
		state.exhausted = false
		scrollToTop(state.listScroll)
	}
	skip := len(listed)
	token, path, first, last, ref, sinceSplit := state.token, state.path, state.first, state.last, state.ref, state.sinceSplit
	current := func() bool { return state.open && state.token == token && state.generation == a.generation }
	show := func(changes []repository.LineChange) { a.showLineChanges(listed, changes) }
	session := a.session
	// Taken before Git reads, so a file saved meanwhile is not filed under it.
	if !more {
		state.cacheKey = a.lineHistoryKey()
	}
	key := state.cacheKey
	next, _ := session.(repository.LineHistoryContinuation)
	resume := more && next != nil && !a.jjMode()
	read := func(publish func([]repository.LineChange)) ([]repository.LineChange, error) {
		if resume {
			return next.LineHistoryAfter(ctx, listed, publish)
		}
		if paged, ok := session.(repository.LineHistoryPagedSession); ok {
			return paged.LineHistoryFrom(ctx, path, first, last, ref, skip, sinceSplit, publish)
		}
		if on, ok := session.(repository.LineHistoryOnSession); ok && ref != "" {
			return on.LineHistoryOn(ctx, path, first, last, ref, publish)
		}
		return reader.LineHistory(ctx, path, first, last, publish)
	}
	go func() {
		defer a.recoverBackground()
		// Git walks the whole history for lines that rarely changed, so what it
		// has found is shown while it looks for more.
		changes, err := read(func(found []repository.LineChange) {
			a.update(func() {
				if current() {
					show(found)
				}
			})
		})
		a.update(func() {
			if !current() {
				return
			}
			state.loading = false
			if err != nil && more {
				// A partial page must not count towards the next Git offset.
				show(nil)
			}
			switch {
			case errors.Is(err, repository.ErrLinesNotCommitted):
				state.notice = tr("These lines are not committed yet.")
			case errors.Is(err, repository.ErrFileNotOnBranch):
				state.notice = trf("No file %s was found on %s.", path, ref)
			case errors.Is(err, repository.ErrLinesGone):
				state.notice = trf("These lines no longer exist on %s.", ref)
			case errors.Is(err, repository.ErrLinesPastEnd):
				state.notice = trf("%s has fewer than %d lines.", path, first)
			case errors.Is(err, repository.ErrBranchGone):
				state.notice = trf("No branch or commit named %s was found.", ref)
			case errors.Is(err, repository.ErrLinesAddedLocally):
				state.notice = trf("These lines were added after your branch split from %s, so it cannot have changed them.", ref)
			case errors.Is(err, repository.ErrNoCommonBase):
				state.notice = trf("%s shares no history with this branch.", ref)
			case errors.Is(err, context.Canceled):
			case err != nil:
				state.err = safeError(err)
			default:
				show(changes)
				state.exhausted = len(changes) < repository.LineHistoryLimit
				a.rememberLineHistory(key)
				a.searchRestOfLineHistory()
			}
		})
	}()
}

// The final page can insert a writer found by blame before the selected
// commit. Follow the hash so the highlight, actions and patch stay together.
func (a *app) showLineChanges(listed, page []repository.LineChange) {
	state := &a.lineHistory
	state.changes = slices.Concat(listed, page)
	a.selectVisibleLineChange()
}

// The right pane and its actions always refer to a visible search result.
func (a *app) selectVisibleLineChange() {
	state := &a.lineHistory
	needle := strings.ToLower(strings.TrimSpace(state.query))
	if state.diffHash != "" {
		for i, change := range state.changes {
			if change.Commit.Hash == state.diffHash {
				if needle == "" || lineChangeMatches(change, needle) {
					state.selected = i
					return
				}
				break
			}
		}
	}
	state.selected, state.diffHash, state.diff, state.diffFault = 0, "", nil, ""
	for i, change := range state.changes {
		if needle == "" || lineChangeMatches(change, needle) {
			a.selectLineChange(i)
			return
		}
	}
}

// searchRestOfLineHistory reads on while something is being searched for: a
// search must cover every commit that changed the lines, not the pages that
// happen to be listed.
func (a *app) searchRestOfLineHistory() {
	state := &a.lineHistory
	if state.open && strings.TrimSpace(state.query) != "" && !state.loading && state.err == "" && a.lineHistoryMayHaveMore() {
		a.readLineHistory(true)
	}
}

// lineHistoryBranchChoices are the branches the lines can be followed onto:
// this branch's own history first, then the others and the remote branches.
func (a *app) lineHistoryBranchChoices() []contributorBranchChoice {
	choices := []contributorBranchChoice{{label: tr("Current branch")}}
	if a.jjMode() {
		choices[0].label = tr("Working copy")
		for _, b := range a.snapshot.Branches {
			choices = append(choices, contributorBranchChoice{label: b.Name, branch: "refs/heads/" + b.Name})
		}
		for _, r := range a.snapshot.Remotes {
			for _, b := range r.Branches {
				choices = append(choices, contributorBranchChoice{label: b.Name + "@" + r.Name, branch: "refs/remotes/" + r.Name + "/" + b.Name})
			}
		}
		return choices
	}
	for _, branch := range a.snapshot.Branches {
		if !branch.Head && !branch.DetachedHead {
			choices = append(choices, contributorBranchChoice{branch: "refs/heads/" + branch.Name, label: branchDisplay(branch)})
		}
	}
	for _, remote := range a.snapshot.Remotes {
		for _, branch := range remote.Branches {
			name := remote.Name + "/" + branch.Name
			choices = append(choices, contributorBranchChoice{branch: "refs/remotes/" + name, label: name})
		}
	}
	return choices
}

// lineHistoryVisible is the commits that match the search: its words in the
// message, the author or the changed lines, or the start of the hash.
func (a *app) lineHistoryVisible() []int {
	state := &a.lineHistory
	needle := strings.ToLower(strings.TrimSpace(state.query))
	rows := make([]int, 0, len(state.changes))
	for i, change := range state.changes {
		if needle == "" || lineChangeMatches(change, needle) {
			rows = append(rows, i)
		}
	}
	return rows
}

// lineChangeMatches looks for needle, in lower case, in a commit.
func lineChangeMatches(change repository.LineChange, needle string) bool {
	for _, text := range []string{change.Commit.Subject, change.Body, change.Commit.AuthorName, change.Commit.AuthorEmail} {
		if strings.Contains(strings.ToLower(text), needle) {
			return true
		}
	}
	if strings.HasPrefix(strings.ToLower(change.Commit.Hash), needle) {
		return true
	}
	// The patch's headers name the file in every commit, and would match them
	// all: only the lines of its hunks are searched.
	inHunk := false
	for line := range strings.SplitSeq(change.Patch, "\n") {
		switch {
		case strings.HasPrefix(line, "@@"):
			inHunk = true
		case strings.HasPrefix(line, "diff --git "):
			inHunk = false
		case inHunk && len(line) > 0 && (line[0] == '+' || line[0] == '-') && strings.Contains(strings.ToLower(line[1:]), needle):
			return true
		}
	}
	return false
}

// selectLineChange shows the diff of the commit at index.
func (a *app) selectLineChange(index int) {
	state := &a.lineHistory
	if index < 0 || index >= len(state.changes) {
		return
	}
	change := state.changes[index]
	state.selected = index
	if state.diffHash == change.Commit.Hash {
		return
	}
	state.diffHash, state.diff, state.diffFault = change.Commit.Hash, nil, ""
	built, err := buildDiffState(a.diffLayout(), a.diffWrap, repository.File{Path: state.path},
		repository.Diff{Patch: change.Patch + "\n", Kind: "Commit"}, repository.DiffOptions{ContextLines: 3})
	switch {
	case err != nil:
		state.diffFault = safeError(err)
	case built == nil:
		state.diffFault = tr("No text diff here (binary, renamed or empty).")
	default:
		built.Font = selectedBufferFont(a.settings.DiffFont, a.settings.DiffFontSize, a.settings.DiffFontWeight)
		built.LineHeight = float32(a.settings.DiffLineHeight)
		state.diff = built
	}
}

func (a *app) closeLineHistory() {
	if a.lineHistory.cancel != nil {
		a.lineHistory.cancel()
		a.lineHistory.cancel = nil
	}
	a.lineHistory.open = false
}

func (a *app) lineHistoryModal() {
	state := &a.lineHistory
	shown := func() bool { return state.open && state.generation == a.generation }
	a.actionDialog(shown, 1240, lineHistoryLabel, a.closeLineHistory, func(panel, _ ui.Element) {
		// The panes take what height is left, so the dialog has one of its own.
		panel.Style(s.Height(s.Percent(88)))
		ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Icon(historyIcon).Style(s.FontSize(19), s.TextColor(s.Palette.Accent))
			ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(tr(lineHistoryLabel)).Style(s.FontSize(17), s.FontWeight(s.Bold))
				ui.Text(live(func() string {
					if state.path == "" || state.first == 0 {
						return tr("Type a file and the lines to look at.")
					}
					return trf("%s, lines %d–%d", state.path, state.first, state.last)
				})).
					Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true))
			})
			iconButton("Read again", "Read the history again from Git", refreshIcon,
				func() bool { return state.loading }, a.runLineHistory)
			iconButton("Recent line histories", "Line histories you looked at before", historyIcon, func() bool { return a.showLineHistoryRecent == nil },
				func() { a.showLineHistoryRecent() })
			iconButton("Close", "Escape", closeIcon, func() bool { return a.actionBusy }, a.closeLineHistory)
		})
		ui.Divider()
		muted := s.TextColor(s.Palette.TextMuted)
		// The lines, the branch and the results belong to the file they were
		// found for: naming another file starts from nothing again.
		ui.Watch(live(func() string { return strings.TrimSpace(state.pathDraft) }), func(now, _ string) {
			if state.path == "" || now == state.path {
				return
			}
			draft := state.pathDraft
			a.resetLineHistoryForm()
			state.pathDraft = draft
			redraw()
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
			search := handler(a.searchLineHistory)
			// Enter in the File field takes the chosen match first; a second
			// Enter, with the file named, reads the lines.
			pathEnter := handler(func() {
				if choices := a.lineHistoryFileChoices(); len(choices) > 0 {
					state.pathDraft = choices[min(state.fileCursor, len(choices)-1)]
					state.fileCursor = 0
					return
				}
				a.searchLineHistory()
			})
			move := func(delta int) func() {
				return handler(func() {
					if count := len(a.lineHistoryFileChoices()); count > 0 {
						state.fileCursor = min(max(state.fileCursor+delta, 0), count-1)
						state.fileList.ScrollIntoView(state.fileCursor)
					}
				})
			}
			field := func(value *string, label string, width float32, enter func(), change func()) {
				input := textInput(bind(value)).Placeholder(label)
				if change != nil {
					input.OnChange(handler(change))
				}
				f := recordedField(input.Element).Label(label).Style(s.MinWidth(0), s.Height(32))
				if width > 0 {
					f.Style(s.Width(width))
				} else {
					f.Style(s.Grow(1))
				}
				f.OnShortcut(0, ui.KeyEnter, safeEvent0(enter))
				if enter != nil && value == &state.pathDraft {
					f.OnShortcut(0, ui.KeyDown, safeEvent0(move(1)))
					f.OnShortcut(0, ui.KeyUp, safeEvent0(move(-1)))
				}
			}
			a.branchPickerWith(branchPickerSpec{
				width: 260, height: 32, shown: func() string { return state.refLabel },
				label: tr("Branch to search"), placeholder: tr("Current branch"),
				choices: a.lineHistoryBranchChoices,
				choose: func(branch, label string) {
					if state.ref == branch {
						return
					}
					state.ref, state.refLabel = branch, label
					if state.path != "" {
						a.runLineHistory()
					}
				},
			})
			field(&state.pathDraft, tr("File"), 0, pathEnter, func() { state.fileCursor = 0 })
			a.ensureCodeFiles()
			field(&state.firstDraft, tr("From line"), 90, search, nil)
			field(&state.lastDraft, tr("To line"), 90, search, nil)
			iconButton("Start over", "Clear the file, the lines and the results, and start over", undoIcon, nil, a.resetLineHistoryForm)
			navPrimaryButton(tr("Search")).OnClick(safeEvent0(search))
		})
		// The files the typed text fuzzily matches, best first, in the look of
		// Quick open: a scrolling list of a type mark and the whole path.
		ui.DynamicOn(live(func() bool { return len(a.lineHistoryFileChoices()) > 0 }), func(any bool) {
			if !any {
				return
			}
			a.lineHistoryFileList()
		})
		ui.Show(liveBool(func() bool { return state.ref != "" }), func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(10), s.NoShrink(true), s.Wrap(true)).Children(func() {
				ui.Show(liveBool(func() bool { return state.ref != "" }), func() {
					ui.Text(live(func() string {
						if state.sinceSplit {
							return trf("What %s changed in these lines since it split from this branch. Nothing is checked out.", state.ref)
						}
						return trf("The whole history of these lines on %s. Nothing is checked out.", state.ref)
					})).Style(muted, smallText(1), s.Grow(1), s.MinWidth(0))
					box := ui.Checkbox(bind(&state.sinceSplit), tr("Only since it split from this branch"))
					box.OnChange(handler(func() {
						if state.path != "" {
							a.runLineHistory()
						}
					}))
				})
			})
		})
		ui.Show(liveBool(func() bool { return state.err != "" }), func() {
			ui.Text(live(func() string { return state.err })).Style(s.TextColor(s.Palette.Danger)).Selectable()
		})
		ui.Show(liveBool(func() bool { return state.notice != "" }), func() {
			ui.Text(live(func() string { return state.notice })).Style(muted).Selectable()
		})
		// Before a search, and when nothing changed the lines, the panes have
		// nothing to show: one line of text says why.
		ui.DynamicOn(live(func() int {
			switch {
			case state.path == "" || state.first == 0:
				return 1
			case state.loading && len(state.changes) == 0:
				// The panes wait for the first commit, so they are not shown
				// empty for a moment and then taken away; the rest of a long
				// search follows into the list.
				return 4
			case !state.loading && state.err == "" && state.notice == "" && len(state.changes) == 0:
				return 2
			case !state.loading && len(state.changes) == 0:
				return 3
			}
			return 0
		}), func(kind int) {
			if kind == 0 {
				ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
					collapsiblePaneSplitNested(&state.listWidth, &state.listCollapsed, "Show the commit list",
						a.lineHistoryList, a.lineHistoryDetail)
				})
				return
			}
			if kind == 4 {
				ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
					ui.Spinner().Label(tr("Searching Git…"))
					ui.Text(tr("Searching Git…")).Style(muted)
				})
				return
			}
			if kind == 1 {
				a.lineHistoryPreview(tr("Type a file and the lines to look at, then press Search."))
				return
			}
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				if kind == 2 {
					ui.Text(tr("No commit changed these lines.")).Style(muted)
				}
			})
		})
	})
}

// lineHistoryMayHaveMore says the list is not known to be whole: the search is
// still running, or the last page was full.
func (a *app) lineHistoryMayHaveMore() bool {
	state := &a.lineHistory
	return state.loading || !state.exhausted && len(state.changes) > 0 && len(state.changes)%repository.LineHistoryLimit == 0
}

// lineHistoryList is the left pane: the search and the commits that changed
// the lines.
func (a *app) lineHistoryList() {
	state := &a.lineHistory
	muted := s.TextColor(s.Palette.TextMuted)
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0), s.Gap(8),
		s.Padding(0, 8, 0, 0)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Children(func() {
			input := textInput(bind(&state.query)).Placeholder(tr("Search these commits"))
			input.OnChange(handler(func() {
				a.selectVisibleLineChange()
				a.searchRestOfLineHistory()
			}))
			recordedField(input.Element).Label(tr("Search these commits")).Style(s.Grow(1), s.MinWidth(0), s.Height(32))
			ui.Show(liveBool(func() bool { return state.query != "" }), func() {
				iconButton("Clear search", "Clear the search", closeIcon, nil, func() {
					state.query = ""
					a.selectVisibleLineChange()
				})
			})
			pillBadge(live(func() string {
				text := strconv.Itoa(len(a.lineHistoryVisible()))
				if a.lineHistoryMayHaveMore() {
					text += "+"
				}
				return text
			})).Label(tr("Commits found")).Tooltip(live(func() string {
				if a.lineHistoryMayHaveMore() {
					return trf("%d commits found so far; there may be more.", len(a.lineHistoryVisible()))
				}
				return trf("%d commits changed these lines.", len(a.lineHistoryVisible()))
			}))
			paneCollapseButton(&state.listCollapsed, "Hide the commit list")
		})
		a.lineHistorySources()
		// What stands in the list's place changes rarely: the wait for the first
		// commit, a word of why there is none, or the scrolling rows. The rows
		// inside are made again as more come, but the scroll view stays, so
		// reading more does not take the user back to the top.
		type shape struct{ waiting, none, nomatch bool }
		ui.DynamicOn(live(func() shape {
			count, visible := len(state.changes), len(a.lineHistoryVisible())
			return shape{
				waiting: state.loading && count == 0,
				none:    count == 0 && !state.loading && state.err == "",
				nomatch: count > 0 && visible == 0 && !state.loading,
			}
		}), func(now shape) {
			switch {
			case now.none:
				ui.Text(live(func() string {
					if state.ref == "" || !state.sinceSplit {
						return tr("No commit changed these lines.")
					}
					return trf("No commit on %s changed these lines since the branches split.", state.ref)
				})).Style(muted)
			case now.nomatch:
				ui.Text(tr("No commit matches the search.")).Style(muted)
			}
			// Until the first commit arrives, the wait is in the middle of the
			// list; after that a small one follows the rows already found.
			if now.waiting {
				ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
					ui.Spinner().Label(tr("Searching Git…"))
					ui.Text(tr("Searching Git…")).Style(muted)
				})
				return
			}
			ui.ScrollView().TrackScroll(lazyScroll(&state.listScroll)).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				type rows struct {
					count, visible int
					more, loading  bool
					query          string
				}
				ui.DynamicOn(live(func() rows {
					more := !state.exhausted && !state.loading && len(state.changes) > 0 && len(state.changes)%repository.LineHistoryLimit == 0
					return rows{len(state.changes), len(a.lineHistoryVisible()), more, state.loading, state.query}
				}), func(now rows) {
					ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
						for _, i := range a.lineHistoryVisible() {
							a.lineHistoryRow(i, state.changes[i])
						}
						if now.more {
							// A history longer than one read goes on from here, as
							// far as the user wants it.
							more := navButton(tr("Load more"))
							more.Label(tr("Load more")).Tooltip(tr("Read the next commits that changed these lines"))
							more.Style(s.Width(s.Fill), s.Height(32), s.NoShrink(true))
							more.OnClick(handler(func() { a.readLineHistory(true) }))
						}
						if now.loading {
							ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(6, 4)).Children(func() {
								ui.Spinner().Label(tr("Searching Git…"))
								ui.Text(tr("Searching Git…")).Style(muted)
							})
						}
					})
				})
			})
		})
	})
}

// lineHistoryDetail is the right pane: the chosen commit and its change to the
// lines.
func (a *app) lineHistoryDetail() {
	state := &a.lineHistory
	type chosen struct {
		hash  string
		token uint64
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0), s.Gap(8),
		s.Padding(0, 0, 0, 8)).Children(func() {
		ui.DynamicOn(live(func() chosen { return chosen{state.diffHash, state.token} }), func(now chosen) {
			if now.hash == "" || state.selected >= len(state.changes) {
				return
			}
			a.lineHistoryChange(state.changes[state.selected])
		})
	})
}

// lineHistoryChange is the chosen commit: its name, the diff toggles and its
// change to the lines.
func (a *app) lineHistoryChange(change repository.LineChange) {
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(change.Commit.Subject).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontWeight(s.Bold))
		a.diffLayoutButton()
		a.diffWrapButton()
		dialogSecondaryButton(tr("Show in History")).OnClick(handler(func() {
			a.closeLineHistory()
			a.showCommitInHistory(change.Commit.Hash)
		}))
	})
	if diff := a.lineHistory.diff; diff != nil {
		a.keyboardDiffViewerWithID(diff, "line-history-diff")
	} else {
		ui.Text(a.lineHistory.diffFault).Style(s.TextColor(s.Palette.TextMuted))
	}
}

func (a *app) lineHistoryRow(index int, change repository.LineChange) {
	chosen := func() bool { trackUI(); return a.lineHistory.selected == index }
	// On the chosen row, which takes the accent, the text takes the accent's own.
	ink := func(normal s.Color) s.Attr {
		return s.Dynamic(func() s.Attr {
			if chosen() {
				return s.TextColor(s.Palette.AccentText)
			}
			return s.TextColor(normal)
		})
	}
	muted := ink(s.Palette.TextMuted)
	row := navButtonBase().Label(change.Commit.ShortHash + " " + change.Commit.Subject)
	row.Style(s.Direction(s.Vertical), s.Width(s.Fill), s.Height(lineHistoryRowHeight), s.Padding(8, 12), s.Gap(5),
		s.Align(s.Stretch), s.Justify(s.Center), s.NoShrink(true),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
	// The chosen row is drawn from the selection as it is, so choosing one does
	// not make the list again, which would scroll it back to the top.
	row.Style(s.Dynamic(func() s.Attr {
		trackUI()
		if a.lineHistory.selected == index {
			// Pointing at it does not change it: the text on it is the accent's.
			return s.Of(s.Background(onFill()), s.Hover(s.Background(onFill())))
		}
		return s.Of(s.Background(s.Palette.Surface), s.Hover(s.Background(s.Palette.SurfaceHover)))
	}))
	row.OnClick(handler(func() { a.selectLineChange(index) }))
	services := currentServices()
	// A right click chooses the row first, so the highlight and the menu agree.
	row.ObserveInput(a.rightClickChooses(handler(func() { a.selectLineChange(index) })))
	row.PopoverMenu(safeEvent(func(m *ui.Menu) {
		a.selectLineChange(index)
		a.lineHistoryRowMenu(m, change, services)
		redraw()
	}))
	row.Children(func() {
		// The author's picture is on the left, as in the History list; the
		// subject and, under it, the hash, name and age are beside it.
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Box().Style(s.NoShrink(true)).Children(func() { a.authorAvatarSized(change.Commit, a.avatarSize) })
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
				ui.Text(change.Commit.Subject).Style(s.MinWidth(0), s.SingleLine(true), s.FontWeight(s.Bold), ink(s.Palette.Text)).Tooltip(change.Commit.Subject)
				ui.Row().Style(s.Gap(8), s.MinWidth(0)).Children(func() {
					ui.Text(change.Commit.ShortHash).Style(muted, smallText(1), s.SingleLine(true), s.NoShrink(true))
					lineChangeBadge(change)
					ui.Text(change.Commit.AuthorName).Style(muted, smallText(1), s.SingleLine(true), s.Grow(1), s.MinWidth(0)).
						Tooltip(change.Commit.AuthorEmail)
					ui.Text(relTime(change.Commit.UnixTimestamp)).Style(muted, smallText(1), s.SingleLine(true), s.NoShrink(true))
				})
			})
		})
	})
}

// lineSourceMark is how the commits of one source are marked: a name and a
// fill that stands out on a row, the chosen one too. It reports false for the
// commits that are not marked.
func lineSourceMark(source repository.LineChangeSource) (string, s.Color, bool) {
	switch source {
	case repository.LineFromBeforeMove:
		return tr("Before move"), s.Hex("#7048c6"), true
	case repository.LinePossiblyRelated:
		return tr("Possibly related"), s.Hex("#a35200"), true
	}
	return "", s.Color{}, false
}

func lineSourceBadge[V ui.StringValue](text V, fill s.Color) ui.Element {
	return pillBadge(text).Style(s.Background(fill), s.TextColor(s.Hex("#ffffff")), smallText(1), s.NoShrink(true))
}

// lineChangeBadge marks a commit that Git's line log did not reach, so that a
// change to another file or place does not read as a mistake.
func lineChangeBadge(change repository.LineChange) {
	label, fill, marked := lineSourceMark(change.Source)
	if !marked {
		return
	}
	tip := tr("Git blame names this commit for only a line or two, which may just look alike.")
	if change.Source == repository.LineFromBeforeMove {
		tip = tr("This changed the code before it was moved or copied here.")
		if change.From != "" {
			tip = trf("The code was in %s then, and was moved or copied here later.", change.From)
		}
	}
	lineSourceBadge(label, fill).Label(label).Tooltip(tip)
}

// lineSourceCount is how many of the listed commits have source.
func (a *app) lineSourceCount(source repository.LineChangeSource) int {
	n := 0
	for _, i := range a.lineHistoryVisible() {
		if a.lineHistory.changes[i].Source == source {
			n++
		}
	}
	return n
}

// lineHistorySources counts, under the search, the marked commits listed.
func (a *app) lineHistorySources() {
	sources := []repository.LineChangeSource{repository.LineFromBeforeMove, repository.LinePossiblyRelated}
	marked := func() bool {
		return slices.ContainsFunc(sources, func(source repository.LineChangeSource) bool { return a.lineSourceCount(source) > 0 })
	}
	ui.Show(liveBool(marked), func() {
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.NoShrink(true), s.Align(s.Center), s.Gap(6), s.Wrap(true), s.Padding(6, 8),
			s.Background(s.Palette.Surface),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 2)) })).Children(func() {
			for _, source := range sources {
				ui.Show(liveBool(func() bool { return a.lineSourceCount(source) > 0 }), func() {
					label, fill, _ := lineSourceMark(source)
					lineSourceBadge(live(func() string { return fmt.Sprintf("%s  %d", label, a.lineSourceCount(source)) }), fill)
				})
			}
		})
	})
}

// lineHistoryRowMenu is the menu of a commit in the list: where to see it, what
// to copy from it and how to compare it. What opens another view closes the
// dialog first, so the view is not left behind it.
func (a *app) lineHistoryRowMenu(m *ui.Menu, change repository.LineChange, services uiServices) {
	commit := change.Commit
	state := &a.lineHistory
	leave := func(run func()) func() {
		return func() {
			a.closeLineHistory()
			run()
		}
	}
	item := func(menu *ui.Menu, label string, disabled bool, run func()) {
		menu.Item(label).Disabled(disabled).OnClick(handler(run))
	}
	item(m, tr("Show in History"), !a.sectionVisible(sectionHistory), leave(func() { a.showCommitInSection(sectionHistory, commit.Hash) }))
	item(m, tr("Show in Graph"), !a.sectionVisible(sectionGraph), leave(func() { a.showCommitInSection(sectionGraph, commit.Hash) }))
	item(m, tr("Show in Branches"), a.session == nil || !a.sectionVisible(sectionBranches), leave(func() { a.showCommitInBranches(commit) }))
	m.Separator()
	item(m, tr("Open in built-in editor"), a.session == nil || !a.sectionVisible(sectionCode), leave(func() {
		a.setWorkspaceTab(sectionCode)
		a.openCodeFile(state.path, state.first)
	}))
	a.openInExternalEditorMenu(m, state.path, state.first)
	webURL := a.commitWebURL(commit)
	m.Separator()
	m.Submenu(tr("Copy"), func(sub *ui.Menu) {
		item(sub, tr("Copy commit hash"), false, func() { a.notifyCopied(services, "commit hash", commit.Hash) })
		item(sub, tr("Copy short hash"), false, func() { a.notifyCopied(services, "short hash", commit.ShortHash) })
		item(sub, tr("Copy subject"), false, func() { a.notifyCopied(services, "subject", commit.Subject) })
		item(sub, tr("Copy commit message"), a.session == nil, func() { a.copyCommitMessage(services, commit) })
		item(sub, tr("Copy author"), commit.AuthorName == "" && commit.AuthorEmail == "", func() {
			a.notifyCopied(services, "author", strings.TrimSpace(commit.AuthorName+" <"+commit.AuthorEmail+">"))
		})
		item(sub, tr("Copy author email"), commit.AuthorEmail == "", func() { a.notifyCopied(services, "author email", commit.AuthorEmail) })
		sub.Separator()
		item(sub, tr("Copy change to these lines"), change.Patch == "", func() { a.notifyCopied(services, "patch", change.Patch+"\n") })
		item(sub, tr("Copy whole commit patch"), a.session == nil, func() { a.copyCommitPatch(services, commit) })
		item(sub, tr("Copy line reference"), false, func() {
			a.copyLineReference(services, state.path, state.first, state.last)
		})
		item(sub, tr("Copy line reference at this commit"), false, func() {
			a.notifyCopied(services, "line reference", lineReference(state.path, state.first, state.last)+"@"+commit.ShortHash)
		})
		item(sub, tr("Copy web URL"), webURL == "", func() { a.notifyCopied(services, "web URL", webURL) })
		a.copyDeepLinkItem(sub, services, a.commitDeepLink(commit))
	})
	m.Separator()
	m.Submenu(tr("Compare"), func(sub *ui.Menu) {
		item(sub, tr("Compare commit with HEAD"), a.session == nil, leave(func() { a.compareCommit(commit, false) }))
		item(sub, tr("Compare first parent with commit"), a.session == nil || len(commit.Parents) == 0, leave(func() { a.compareCommit(commit, true) }))
	})
}

// lineHistoryFileList is the scrolling list of files the File field matches.
// The keyboard stays in the field: its arrows move the chosen row, which the
// list keeps in view.
func (a *app) lineHistoryFileList() {
	state := &a.lineHistory
	state.fileList.Selected = &state.fileCursor
	state.fileList.Key = nil
	list := appList(&state.fileList, a.lineHistoryFileChoices, func(file string) string { return file },
		func(file string, row ui.ListRow) {
			chosen := func() bool { trackUI(); return state.fileCursor == row.Index() }
			button := navButtonBase().Label(tr("Choose") + " " + file)
			button.Style(s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(6, 8), s.Gap(8), s.Align(s.Center),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }),
				s.Dynamic(func() s.Attr {
					if chosen() {
						return s.Background(onFill())
					}
					return s.Hover(s.Background(s.Palette.SurfaceHover))
				}))
			button.OnClick(handler(func() { state.pathDraft, state.fileCursor = file, 0 }))
			button.Tooltip(file)
			button.Children(func() {
				fileTypeMark(file, 13, chosen)
				foundPathLabel(file, s.Dynamic(func() s.Attr {
					if chosen() {
						return s.TextColor(s.Palette.AccentText)
					}
					return s.TextColor(s.Palette.Text)
				}))
			})
		})
	// The rows draw which is chosen themselves; the list's own paint of it would
	// be a second highlight, on the row it last held.
	list.SelectionColor(s.RGBA(0, 0, 0, 0)).SelectionTextColor(s.RGBA(0, 0, 0, 0))
	list.Label(tr("Matching files")).Style(s.Width(s.Fill), s.Height(280), s.NoShrink(true), s.Padding(4), s.Margin(0, 0, 6, 0),
		s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
}
