package app

import (
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The files a journal entry kept are shown with the panel every commit's files
// use: the same list, search, tree, tabs, diff options and divider. What is the
// journal's own is the ticks that take several files back, how a file stands now,
// and a filter for the kinds of file a moment holds.

const fileTreeJournalScope = "journal"

type journalFileView struct {
	// files are the preview's files the filter lets through, as the panel
	// wants them. selected is the open one's place in them.
	files          []repository.CommitFile
	fileRows       []fileTreeRow
	fileList       listState
	fileRow        int
	selected       int
	filesWidth     float32
	filesHeight    float32
	filesCollapsed bool
	show           journalFileFilter

	// A preview brings its files along, so the panel never waits for them.
	filesHash, filesError string
	filesLoading          bool
	message               commitMessageDetailState
}

type journalDiff struct {
	file    repository.PreviewFile
	of      journalMoment
	path    string
	patch   string
	state   *editor.DiffState
	media   *mediaReview
	note    string
	failure string
	loading bool
	token   uint64
}

// journalFileFilter is which of a moment's files the list shows.
type journalFileFilter int

const (
	journalEveryFile journalFileFilter = iota
	journalDifferentFiles
	journalConflictedFiles
	journalStagedFiles
	journalUnstagedFiles
	journalUntrackedFiles
)

var journalFileFilters = []string{"Every file", "Differs from now", "Conflicts", "Staged", "Not staged", "Untracked"}

func (f journalFileFilter) shows(file repository.PreviewFile) bool {
	switch f {
	case journalDifferentFiles:
		return file.State != repository.PreviewSame
	case journalConflictedFiles:
		return file.Group == repository.PreviewConflicted
	case journalStagedFiles:
		return file.Group == repository.PreviewStaged
	case journalUnstagedFiles:
		return file.Group == repository.PreviewChanged || file.Group == repository.PreviewUnstagedThen || file.AlsoChanged
	case journalUntrackedFiles:
		return file.Group == repository.PreviewUntracked
	}
	return true
}

func (a *app) initJournalFileList() {
	v := &a.journal
	v.fileRow, v.selected = -1, -1
	v.filesHeight, v.filesWidth = 180, 300
	v.fileList.Selected = &v.fileRow
	v.fileList.Key = func(row int) any { return fileTreeKey(v.fileRows, row) }
	v.fileList.Label = func(row int) string { return fileTreeLabel(v.fileRows, row) }
}

// journalCommitHash names a moment where the panel wants a commit's hash.
func journalCommitHash(moment journalMoment) string {
	return fmt.Sprintf("journal:%s:%d", moment.id, moment.side)
}

func (v *journalView) chosenFile() string {
	if v.selected >= 0 && v.selected < len(v.files) {
		return v.files[v.selected].Path
	}
	return ""
}

func (a *app) journalFileNamed(path string) (repository.PreviewFile, bool) {
	if preview := a.journal.preview; preview != nil {
		for _, file := range preview.Files {
			if file.Path == path {
				return file, true
			}
		}
	}
	return repository.PreviewFile{}, false
}

func (v *journalView) countFiles(filter journalFileFilter) int {
	count := 0
	if v.preview != nil {
		for _, file := range v.preview.Files {
			if filter.shows(file) {
				count++
			}
		}
	}
	return count
}

// listJournalFiles fills the panel's list from the preview and opens the file
// named, or else the first one that would change, which says the most.
func (a *app) listJournalFiles(open string) {
	v := &a.journal
	if v.countFiles(v.show) == 0 {
		v.show = journalEveryFile
	}
	v.files, v.fileRows, v.fileRow, v.selected = []repository.CommitFile{}, nil, -1, -1
	differs := -1
	if v.preview != nil {
		for _, file := range v.preview.Files {
			if !v.show.shows(file) {
				continue
			}
			if file.Path == open {
				v.selected = len(v.files)
			}
			if differs < 0 && file.State != repository.PreviewSame {
				differs = len(v.files)
			}
			v.files = append(v.files, repository.CommitFile{Path: file.Path, Status: string(file.Status)})
		}
	}
	if len(v.files) == 0 {
		a.dropJournalDiff()
		return
	}
	if v.selected < 0 {
		v.selected = max(0, differs)
	}
	a.requestJournalDiff(v.files[v.selected])
}

func (a *app) showJournalFiles(filter journalFileFilter) {
	v := &a.journal
	v.show = filter
	a.listJournalFiles(v.chosenFile())
}

func (a *app) selectJournalFileRow(row int) {
	v := &a.journal
	chooseFileTreeRow(v.fileRows, row, &v.fileRow, &v.selected)
	if v.selected < 0 {
		a.dropJournalDiff()
	}
}

func (a *app) dropJournalDiff() {
	a.journal.diff = journalDiff{token: a.journal.diff.token + 1}
}

// requestJournalDiff reads what taking the file back would change, unless it is
// already there.
func (a *app) requestJournalDiff(chosen repository.CommitFile) {
	v := &a.journal
	file, ok := a.journalFileNamed(chosen.Path)
	if !ok || v.diff.path == file.Path && v.diff.file == file && v.diff.of == v.previewOf {
		return
	}
	session, ok := a.session.(repository.OperationPreviewSession)
	if !ok {
		return
	}
	token := v.diff.token + 1
	next := journalDiff{file: file, of: v.previewOf, path: file.Path, token: token}
	if file.State == repository.PreviewSame {
		next.note = "This file is the same now."
		v.diff = next
		return
	}
	next.loading = true
	v.diff = next
	moment, ctx := v.previewOf, a.repositoryWork.Context()
	layout, wrap, options, whole := a.diffLayout(), a.diffWrap, a.diffOptions, a.diffWholeFile
	go func() {
		defer a.recoverBackground()
		read := next
		read.loading = false
		used, tooLarge := options, false
		text, err := session.OperationFileText(ctx, moment.id, moment.side, file)
		switch {
		case err != nil:
		case text.TooLarge:
			read.note = "This file is too large to show here. It can still be taken back."
		case text.Binary && isMediaPath(file.Path):
			read.media = &mediaReview{old: journalMedia(text.Now), new: journalMedia(text.Then)}
		case text.Binary:
			read.note = "This is a binary file. It can still be taken back."
		case text.Now == text.Then:
			read.note = "Only the file's mode differs."
		default:
			var diff repository.Diff
			diff, used, tooLarge, err = readWholeDiff(options, whole, func(options repository.DiffOptions) (repository.Diff, error) {
				return repository.TextDiff(ctx, file.Path, text.Now, text.Then, options)
			})
			if err != nil && ctx.Err() == nil {
				// The two texts are at hand, so they show even without Git.
				diff, err = repository.Diff{OldText: text.Now, NewText: text.Then}, nil
			}
			if err == nil {
				read.patch = diff.Patch
				if diff.Patch == "" && diff.OldText == "" && diff.NewText == "" {
					read.note = "Only whitespace differs."
				} else {
					read.state, err = buildDiffState(layout, wrap, repository.File{Path: file.Path}, diff, used)
				}
			}
		}
		if err != nil {
			read.failure = safeError(err)
		}
		a.updateChanged(func() bool {
			if v.diff.token != token {
				return false
			}
			a.showWholeFileResult(read.state, used, tooLarge)
			v.diff = read
			return a.workspaceTab == sectionJournal
		})
	}()
}

func journalMedia(data string) mediaPreview {
	return decodeMediaPreview(repository.MediaBlob{Present: data != "", Data: []byte(data)})
}

func (a *app) journalDetailViewState() commitDetailViewState {
	v := &a.journal
	state := commitDetailViewState{
		scope: fileTreeJournalScope, filesTitle: "Files kept", message: &v.message,
		filesHash: &v.filesHash, filesLoading: &v.filesLoading, filesError: &v.filesError,
		files: &v.files, fileRows: &v.fileRows, fileList: &v.fileList,
		selectedFileRow: &v.fileRow, selectedFile: &v.selected,
		filesHeight: &v.filesHeight, filesWidth: &v.filesWidth, filesCollapsed: &v.filesCollapsed,
		diffLoading: &v.diff.loading, diffError: &v.diff.failure, diffPath: &v.diff.path,
		diffState: &v.diff.state, diffMedia: &v.diff.media,
		requestMessage: func(repository.Commit) {},
		requestDetails: func(repository.Commit) {},
		requestDiff:    func(_ repository.Commit, file repository.CommitFile) { a.requestJournalDiff(file) },
		selectFileRow:  a.selectJournalFileRow,
		fileMenu: func(m *ui.Menu, _ repository.Commit, file repository.CommitFile, services uiServices) {
			a.journalFileMenu(m, file, services)
		},
		fileNote:     func(_ repository.Commit, path string, selected func() bool) { a.journalFileNote(path, selected) },
		filesActions: []headerAction{a.journalFilesFilterAction(), a.journalPickAction()},
		linesUnknown: true,
		diffNote:     func() string { return v.diff.note },
		// Its files are not a commit's, so nothing is read of one.
		otherRepository: true,
	}
	// A conflict comes back as a whole.
	if v.preview != nil && v.preview.Scope != repository.PreviewConflict {
		state.fileLead, state.filesBar = a.journalFileTick, a.journalTickBar
	}
	return state
}

// journalFilesAndDiff is the shared panel over the moment's files.
func (a *app) journalFilesAndDiff(preview *repository.OperationPreview) {
	v, view := &a.journal, a.journalDetailViewState()
	commit := func() (repository.Commit, bool) {
		return repository.Commit{Hash: journalCommitHash(v.previewOf)}, true
	}
	// A band of its own keeps the diff's buttons apart from the file list's,
	// which stand right below them.
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.NoShrink(true), s.Padding(5, 8), s.Background(s.Palette.Surface),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
		a.diffViewOptionsWith(a.commitDetailsLayoutControl, false)
		ui.Text(tr("Now → taken back")).Style(s.Grow(1), s.MinWidth(0), s.TextAlign(s.End), s.SingleLine(true), s.Ellipsis("…"),
			s.TextColor(s.Palette.TextMuted), smallText(1))
		a.expandDiffButton()
	})
	read := func() bool {
		// A moment being read is not the one the files are of.
		if v.preview != preview {
			return false
		}
		shown, _ := commit()
		return a.requestCommitDetailReads(shown, view, false)
	}
	read()
	ui.Watch(uiRevision().Get, func(_, _ int) {
		if read() {
			redraw()
		}
	})
	a.commitFilesAndDiff(commit, view)
	if preview.MoreFiles > 0 {
		ui.Text(trf("%d more files are not shown", preview.MoreFiles)).Style(s.TextColor(s.Palette.TextMuted), smallText(2), s.NoShrink(true))
	}
}

func (a *app) journalPicking() bool { return a.journal.picking }

func (a *app) toggleJournalPicking() {
	v := &a.journal
	v.picking, v.ticked = !v.picking, map[string]bool{}
}

// journalPickAction shows or hides the boxes that take several files back.
func (a *app) journalPickAction() headerAction {
	const label = "Select several files"
	// The button always stands in its place, off where there is no choice.
	off := func() bool { return a.actionBusy || !a.journal.picking && !a.journalCanPick() }
	return selectionAction(label, 1, a.journalPicking, off, func() {
		batchModeButton(label, "Show or hide the boxes for taking several files back", a.journalPicking, off, a.toggleJournalPicking)
	}, a.toggleJournalPicking)
}

// journalCanPick says there is more than one file to choose from.
func (a *app) journalCanPick() bool {
	v := &a.journal
	return v.preview != nil && v.preview.Scope != repository.PreviewConflict && v.countFiles(journalDifferentFiles) > 1
}

// journalFileTick is the box that takes the file back with the others ticked.
func (a *app) journalFileTick(path string) {
	v := &a.journal
	ui.Show(live(a.journalPicking), func() {
		checked := bindFunc(func() bool { return v.ticked[path] }, func(on bool) { v.ticked[path] = on })
		recordedInput(ui.Checkbox(checked, "")).Label(trf("Take back %s", path)).Style(s.NoShrink(true)).
			Disabled(live(func() bool { return a.actionBusy || !a.journalCanTick(path) }))
	})
}

func (a *app) journalCanTick(path string) bool {
	file, ok := a.journalFileNamed(path)
	return ok && file.State != repository.PreviewSame && a.journal.preview.Scope != repository.PreviewConflict
}

// toggleJournalFile ticks the open file, and shows the boxes for it.
func (a *app) toggleJournalFile() {
	v := &a.journal
	if path := v.chosenFile(); a.journalCanPick() && a.journalCanTick(path) && !a.actionBusy {
		v.picking = true
		v.ticked[path] = !v.ticked[path]
	}
}

// journalShownPaths are the files listed, with the filter and the search, that
// can be taken back.
func (a *app) journalShownPaths() []string {
	var paths []string
	for _, i := range filteredSourceRows(len(a.journal.files), a.commitFileFinderQuery(), func(i int) string { return a.journal.files[i].Path }) {
		if path := a.journal.files[i].Path; a.journalCanTick(path) {
			paths = append(paths, path)
		}
	}
	return paths
}

// journalTickBar ticks every file listed at once and counts all that are
// ticked, so none hidden by the filter is forgotten.
func (a *app) journalTickBar() {
	v := &a.journal
	every := bindFunc(func() bool {
		paths := a.journalShownPaths()
		return len(paths) > 0 && !slices.ContainsFunc(paths, func(path string) bool { return !v.ticked[path] })
	}, func(on bool) {
		for _, path := range a.journalShownPaths() {
			v.ticked[path] = on
		}
	})
	ui.Show(live(a.journalPicking), func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(0, 8), s.NoShrink(true)).Children(func() {
			recordedInput(ui.Checkbox(every, "")).Label(tr("Take back every file shown")).Style(s.NoShrink(true)).
				Tooltip(tr("Take back every file shown")).
				Disabled(live(func() bool { return a.actionBusy || len(a.journalShownPaths()) == 0 }))
			ui.Text(live(func() string {
				return trf("%d of %d selected", len(a.journalTicked()), v.countFiles(journalDifferentFiles))
			})).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
		})
	})
}

// journalFileNote says how the file stands now.
func (a *app) journalFileNote(path string, selected func() bool) {
	file, _ := a.journalFileNamed(path)
	// The chosen row is filled with the accent, where only its own text shows.
	look := func(color func(*ui.Theme) s.Color, badge bool) s.Attr {
		return restyled(func(t *ui.Theme) s.Attr {
			on := color(t)
			if selected() {
				on = t.AccentText
			}
			if badge {
				return s.Of(s.TextColor(on), s.Background(on.Alpha(0.16)))
			}
			return s.TextColor(on)
		})
	}
	v := &a.journal
	// A narrow list needs its room for the names: a dot says it was changed,
	// and the tick that cannot be set that the file is the same.
	ui.DynamicOn(live(func() bool {
		beside := a.commitDetailsLayout != commitDetailsTopBottom && !a.commitDetailsNarrow[&v.filesWidth]
		return beside && v.filesWidth < 240
	}), func(narrow bool) {
		warning := func(t *ui.Theme) s.Color { return t.Warning }
		switch {
		case file.State == repository.PreviewNewer && narrow:
			ui.Text("●").Tooltip(tr("Changed since")).Style(s.NoShrink(true), smallText(3), look(warning, false))
		case file.State == repository.PreviewNewer:
			pillBadge(tr("Changed since")).Style(s.NoShrink(true), look(warning, true))
		case file.State == repository.PreviewSame && !narrow:
			ui.Text(tr("Same")).Style(s.NoShrink(true), smallText(2), look(func(t *ui.Theme) s.Color { return t.TextMuted }, false))
		}
	})
}

func (a *app) journalFilesFilterAction() headerAction {
	v := &a.journal
	return headerAction{
		icon: filterIcon, on: func() bool { return v.show != journalEveryFile },
		button: a.journalFilesFilterButton,
		menu: func(m *ui.Menu) *ui.MenuItem {
			return m.Submenu(tr("File filters"), func(sub *ui.Menu) {
				for i, name := range journalFileFilters {
					filter := journalFileFilter(i)
					count := v.countFiles(filter)
					if count == 0 && filter != journalEveryFile {
						continue
					}
					sub.Item(tr(name)).Trailing(fmt.Sprint(count)).Radio(v.show == filter).
						OnClick(handler(func() { a.showJournalFiles(filter) }))
				}
			})
		},
	}
}

// journalFilesFilterButton chooses which of the moment's files are listed.
func (a *app) journalFilesFilterButton() {
	v := &a.journal
	open := ui.NewSignal(false)
	anchor := filterButton("File filters", "Show only some files", 14, 13, 3, func() bool { return v.show != journalEveryFile },
		func() { open.Set(!open.Peek()) })
	anchor.HasPopup(ui.PopupDialog).Expanded(open)
	ui.Popover(anchor, open, func(panel ui.Element) {
		panel.Role(ui.RoleDialog).Label(tr("File filters")).Style(s.Width(230), s.Gap(2), s.Padding(8)).Children(func() {
			for i, name := range journalFileFilters {
				filter := journalFileFilter(i)
				count := v.countFiles(filter)
				if count == 0 && filter != journalEveryFile {
					continue
				}
				choice := navButtonBase().Label(tr(name)).Role(ui.RoleRadio).Checked(live(func() bool { return v.show == filter }))
				choice.Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(5, 8), cockpitRadius(0),
					s.Hover(s.Background(s.Palette.SurfaceHover)), s.Checked(s.Background(s.Palette.Accent.Alpha(0.14))))
				choice.OnClick(handler(func() {
					a.showJournalFiles(filter)
					open.Set(false)
				}))
				choice.Children(func() {
					ui.Text(tr(name)).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
					ui.Text(fmt.Sprint(count)).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
				})
			}
		})
	})
}

func (a *app) journalFileMenu(m *ui.Menu, file repository.CommitFile, services uiServices) {
	if a.journal.preview != nil && a.journal.preview.Scope != repository.PreviewConflict {
		name := "Take back this file"
		if file, ok := a.journalFileNamed(file.Path); ok && a.journal.preview.Scope == repository.PreviewIndex {
			name = "Stage this file again"
			if file.Group == repository.PreviewUnstagedThen {
				name = "Unstage this file"
			}
		}
		m.Item(tr(name)).Disabled(a.actionBusy || !a.journalCanTick(file.Path)).
			OnClick(handler(func() { a.confirmTakeBackOf([]string{file.Path}) }))
		m.Separator()
	}
	a.commitFileMenu(m, nil, file, services)
}
