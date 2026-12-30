package app

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// commitFileFinderQuery is the filter in force: empty while the finder is closed.
func (a *app) commitFileFinderQuery() string {
	if !a.commitFileSearchOpen {
		return ""
	}
	return strings.TrimSpace(a.commitFileSearch)
}

// syncCommitFileRows builds the commit's file rows, narrowed by the finder. A
// narrowed tree is rebuilt from the matching paths, and every file row keeps
// its source index so the diff and the actions still target the right file.
func (a *app) syncCommitFileRows(state commitDetailViewState, files []repository.CommitFile) []fileTreeRow {
	query := a.commitFileFinderQuery()
	if query == "" {
		return a.syncFileTreeRows(state.scope, files, *state.fileRows, state.selectedFileRow, state.selectedFile)
	}
	visible := filteredSourceRows(len(files), query, func(index int) string {
		return files[index].Path + "\n" + files[index].PreviousPath
	})
	paths := make([]string, len(visible))
	for index, source := range visible {
		paths[index] = files[source].Path
	}
	rows := a.fileTreeRows(state.scope, paths)
	for index := range rows {
		if !rows[index].isDirectory() {
			rows[index].source = visible[rows[index].source]
		}
	}
	previous := *state.selectedFile
	keepFileTreeRow(rows, a.pathsForFiles(files), func(source int) bool { return slices.Contains(visible, source) },
		selectedFileTreeDirectory(*state.fileRows, *state.selectedFileRow), state.selectedFileRow, state.selectedFile)
	if *state.selectedFile != previous {
		// The old file was filtered out: the first match takes over, or
		// nothing shows.
		state.selectFileRow(*state.selectedFileRow)
	}
	return rows
}

// commitFileFinderButton is the header icon that opens or closes the finder.
func (a *app) commitFileFinderButton() {
	finderButton(&a.commitFileSearchOpen, &a.commitFileSearch, &a.commitFileSearchFocus, "Find a file", "Search the changed files by path", "Close file finder", "Close the file search and show every file")
}

// commitFileFinderAction is that button in a title row that can run short of
// room.
func (a *app) commitFileFinderAction(rank int) headerAction {
	on := func() bool { return a.commitFileSearchOpen }
	return headerAction{
		rank: rank, keep: on, on: on, icon: searchIcon,
		button: a.commitFileFinderButton,
		menu: menuToggle("Find a file", func() {
			a.commitFileSearchOpen = !a.commitFileSearchOpen
			a.commitFileSearch = ""
		}),
	}
}

// commitFileFinderRow is the search field under the header while the finder is
// open, with the match count and a clear action. Escape closes it.
func (a *app) commitFileFinderRow(files func() []repository.CommitFile) {
	finderRow(&a.commitFileSearchOpen, &a.commitFileSearch, &a.commitFileSearchFocus, "Find a file", "Clear file search", "Show every file", func() (int, int) {
		all := files()
		return a.commitFileMatchCount(all), len(all)
	})
}

// commitFileMatchCount is the number of files the filter keeps.
func (a *app) commitFileMatchCount(files []repository.CommitFile) int {
	return len(filteredSourceRows(len(files), a.commitFileFinderQuery(), func(index int) string {
		return files[index].Path + "\n" + files[index].PreviousPath
	}))
}

// fullscreenFileFinderQuery is the filter of the whole-window file list.
func (a *app) fullscreenFileFinderQuery() string {
	if !a.fullscreenFileSearchOpen {
		return ""
	}
	return strings.TrimSpace(a.fullscreenFileSearch)
}

func (a *app) closeFullscreenFileFinder() {
	a.fullscreenFileSearchOpen = false
	a.fullscreenFileSearch = ""
}

// fullscreenFileFinderButton is the search icon of the whole-window file list.
func (a *app) fullscreenFileFinderButton() {
	finderButton(&a.fullscreenFileSearchOpen, &a.fullscreenFileSearch, &a.fullscreenFileSearchFocus, "Find a file", "Search the changed files by path", "Close file finder", "Close the file search and show every file")
}

func (a *app) fullscreenFileFinderRow(matches, total func() int) {
	finderRow(&a.fullscreenFileSearchOpen, &a.fullscreenFileSearch, &a.fullscreenFileSearchFocus, "Find a file", "Clear file search", "Show every file", func() (int, int) { return matches(), total() })
}

// fileHistoryVisibleCommits maps the commit list's rows to the commits the
// finder keeps, matching subject, author, and hash.
func (a *app) fileHistoryVisibleCommits() []int {
	query := ""
	if a.fileHistorySearchOpen {
		query = a.fileHistorySearch
	}
	return filteredSourceRows(len(a.fileHistoryCommits), query, func(index int) string {
		commit := a.fileHistoryCommits[index]
		return commit.Subject + "\n" + commit.AuthorName + "\n" + commit.Hash
	})
}

// syncFileHistoryRow places the list's selection on the chosen commit's row,
// or on none while the finder hides it.
func (a *app) syncFileHistoryRow() {
	a.fileHistoryRow = -1
	for row, source := range a.fileHistoryRows {
		if source == a.fileHistorySelected {
			a.fileHistoryRow = row
			return
		}
	}
}

func (a *app) fileHistoryFinderButton() {
	finderButton(&a.fileHistorySearchOpen, &a.fileHistorySearch, &a.fileHistorySearchFocus, "Find a commit", "Search the commits by message, author or hash", "Close commit finder", "Close the commit search and show every commit")
}

func (a *app) fileHistoryFinderRow(matches, total func() int) {
	finderRow(&a.fileHistorySearchOpen, &a.fileHistorySearch, &a.fileHistorySearchFocus, "Find a commit", "Clear commit search", "Show every commit", func() (int, int) { return matches(), total() })
}

// fileHistoryVisibleFiles maps the file column's rows to the files the finder keeps.
func (a *app) fileHistoryVisibleFiles() []int {
	query := ""
	if a.fileHistoryFilesSearchOpen {
		query = a.fileHistoryFilesSearch
	}
	return filteredSourceRows(len(a.fileHistoryFiles), query, func(index int) string {
		return a.fileHistoryFiles[index].Path + "\n" + a.fileHistoryFiles[index].PreviousPath
	})
}

func (a *app) syncFileHistoryFileRow() {
	a.fileHistoryFileRow = -1
	for row, source := range a.fileHistoryFileRows {
		if source == a.fileHistorySelectedFile {
			a.fileHistoryFileRow = row
			return
		}
	}
}

func (a *app) fileHistoryFilesFinderButton() {
	finderButton(&a.fileHistoryFilesSearchOpen, &a.fileHistoryFilesSearch, &a.fileHistoryFilesSearchFocus, "Find a file", "Search the changed files by path", "Close file finder", "Close the file search and show every file")
}

func (a *app) fileHistoryFilesFinderRow(matches, total func() int) {
	finderRow(&a.fileHistoryFilesSearchOpen, &a.fileHistoryFilesSearch, &a.fileHistoryFilesSearchFocus, "Find a file", "Clear file search", "Show every file", func() (int, int) { return matches(), total() })
}

// finderButton is a header icon that opens or closes a list's finder.
func finderButton(open *bool, query *string, field *ui.Element, label, tooltip, closeLabel, closeTooltip string) {
	on := liveBool(func() bool { return *open })
	button := compactIconButton(navButton("")).Checked(on).
		Label(func() string {
			if on() {
				return tr(closeLabel)
			}
			return tr(label)
		}).
		Tooltip(func() string {
			if on() {
				return tr(closeTooltip)
			}
			return tr(tooltip)
		})
	button.Style(selectedButtonLook(on), restyled(func(t *ui.Theme) s.Attr {
		if on() {
			return s.Attr{}
		}
		return s.TextColor(t.Text)
	}))
	button.OnClick(handler(func() {
		*open = !*open
		if !*open {
			*query = ""
		}
	}))
	button.Children(func() { ui.Icon(searchIcon).Style(s.FontSize(14)) })
}

// finderRow is the search field under a header while the finder is open, with
// the match count and a clear action. Escape closes it.
func finderRow(open *bool, query *string, focus *ui.Element, label, clearLabel, clearTooltip string, counts func() (matches, total int)) {
	ui.Show(live(func() bool { return *open }), func() {
		row := ui.Row().Style(s.Align(s.Center), s.Gap(7), s.Margin(0, 8, 0, 0))
		row.Children(func() {
			input := searchField(bind(query)).Placeholder(tr(label))
			field := recordedField(input.Element).Label(tr(label)).AutoFocus()
			field.Style(s.Grow(1), s.MinWidth(0))
			*focus = field
			field.OnKey(safeEventBool(func(key ui.KeyEvent) bool {
				if key.Key != ui.KeyEscape || key.Mods != 0 {
					return false
				}
				*open, *query = false, ""
				redraw()
				return true
			}))
			ui.Show(live(func() bool { return strings.TrimSpace(*query) != "" }), func() {
				ui.Text(live(func() string {
					matches, total := counts()
					return trf("%d / %d", matches, total)
				})).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
			})
		})
	})
}
