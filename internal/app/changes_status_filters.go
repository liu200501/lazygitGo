package app

import (
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type changesStatusFilter uint8

const (
	changesStatusAll changesStatusFilter = iota
	changesStatusStaged
	changesStatusUnstaged
	changesStatusTracked
	changesStatusUntracked
)

func changesStatusFilters() []changesStatusFilter {
	return []changesStatusFilter{changesStatusStaged, changesStatusUnstaged, changesStatusTracked, changesStatusUntracked, changesStatusAll}
}

func (f changesStatusFilter) label() string {
	switch f {
	case changesStatusStaged:
		return "Show only staged files"
	case changesStatusUnstaged:
		return "Show only unstaged files"
	case changesStatusTracked:
		return "Show only tracked files"
	case changesStatusUntracked:
		return "Show only untracked files"
	default:
		return "No filter"
	}
}

func changesFileMatchesStatus(file repository.File, filter changesStatusFilter) bool {
	switch filter {
	case changesStatusStaged:
		return file.Staged
	case changesStatusUnstaged:
		return file.Unstaged
	case changesStatusTracked:
		return file.Tracked
	case changesStatusUntracked:
		return !file.Tracked
	default:
		return true
	}
}

// changesFilesWithStatus only changes presentation. Working-tree and index
// mutations always retain all files; a filtered list is never a staging set.
func changesFilesWithStatus(files []repository.File, filter changesStatusFilter) []repository.File {
	if filter == changesStatusAll {
		return files
	}
	visible := make([]repository.File, 0, len(files))
	for _, file := range files {
		if changesFileMatchesStatus(file, filter) {
			visible = append(visible, file)
		}
	}
	return visible
}

func (a *app) changesFileFiltersActive() bool {
	return a.ignoreUntracked || a.review.filter || a.fileStatusFilter != changesStatusAll
}

// changesFilterStateChanged rebuilds rows immediately and protects both
// selection and in-flight diff work. Keep a file on the same side when its
// status allows it; otherwise choose the first visible file during rendering.
func (a *app) changesFilterStateChanged() {
	chosen, hadChoice := a.selectedChange()
	a.changeRows = a.changeRowsFrom(a.snapshot.Files)
	if !hadChoice {
		return
	}
	index := changeRowIndex(a.changeRows, chosen.file.Path, chosen.staged)
	if index < 0 {
		a.selectedFile = -1
		a.resetFileDiff()
		return
	}
	a.selectedFile = index
	updated := a.changeRows[index]
	if updated.staged != chosen.staged || updated.merge != chosen.merge {
		a.resetFileDiff()
	}
}

func (a *app) selectChangesStatusFilter(filter changesStatusFilter) {
	a.fileStatusFilter = filter
	a.changesFilterStateChanged()
	a.changesFiltersOpen = false
}

func (a *app) clearChangesFileFilters() {
	a.fileStatusFilter = changesStatusAll
	a.ignoreUntracked = false
	a.review.filter = false
	a.changesFilterStateChanged()
	a.changesFiltersOpen = false
}

// changesFilterPopover keeps quick filters beside the file search, without a
// modal. A status choice closes the menu; checkboxes remain open so they can
// be combined without reopening it.
func (a *app) changesFilterPopover() {
	open := bind(&a.changesFiltersOpen)
	anchor := flatToggleIconButton("File filters", "Show file filters", filterIcon, 14, 5, a.changesFileFiltersActive,
		func() { open.Set(!open.Peek()) })
	anchor.HasPopup(ui.PopupDialog).Expanded(open)
	ui.Popover(anchor, open, func(panel ui.Element) {
		panel.Role(ui.RoleDialog).Label(tr("File filters")).Style(s.Width(268), s.Gap(10), s.Padding(10)).Children(func() {
			ui.Text(tr("File filters")).Style(s.FontWeight(s.Bold))
			for _, filter := range changesStatusFilters() {
				label := tr(filter.label())
				active := live(func() bool { return a.fileStatusFilter == filter })
				navButtonBase().Label(label).Role(ui.RoleRadio).Checked(active).Style(s.Width(s.Fill), s.Align(s.Center),
					s.Gap(8), s.Padding(5, 7), cockpitRadius(0),
					s.Hover(s.Background(s.Palette.SurfaceHover)), s.Checked(s.Background(s.Palette.Accent.Alpha(0.11)))).
					OnClick(handler(func() { a.selectChangesStatusFilter(filter) })).Children(func() {
					ui.Text(func() string {
						if active() {
							return "●"
						}
						return "○"
					}).Style(s.FontSize(12), s.TextColor(func() s.Color {
						if active() {
							return s.Palette.Accent
						}
						return s.Palette.TextMuted
					}))
					ui.Text(label).Style(s.Grow(1))
				})
			}
			ui.Divider()
			ignore := bindFunc(func() bool { return a.ignoreUntracked }, func(value bool) {
				a.ignoreUntracked = value
				a.changesFilterStateChanged()
			})
			review := bindFunc(func() bool { return a.review.filter }, func(value bool) {
				a.review.filter = value
				a.changesFilterStateChanged()
			})
			recordedInput(ui.Checkbox(ignore, tr("Ignore untracked files"))).
				Tooltip(tr("Leave untracked files out of the changes"))
			recordedInput(ui.Checkbox(review, tr("Unreviewed"))).
				Tooltip(tr("Show only files whose current content still needs review"))
			ui.Row().Style(s.Justify(s.End)).Children(func() {
				compactTextButton(navButton(tr("Clear filters"))).Disabled(live(func() bool { return !a.changesFileFiltersActive() })).
					OnClick(handler(a.clearChangesFileFilters))
			})
		})
	})
}

func (a *app) emptyChangesFilterResult() {
	a.changesEmptyPane(ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Padding(18))).Children(func() {
		ui.Icon(filterIcon).Style(s.FontSize(24), s.TextColor(s.Palette.TextMuted))
		ui.Text(live(func() string {
			if strings.TrimSpace(a.fileSearch) != "" {
				return tr("No files match your search or filters")
			}
			return tr("No files match the current filters")
		})).Style(s.TextAlign(s.Center), s.FontWeight(s.Bold))
		navButton(tr("Clear filters")).OnClick(handler(a.clearChangesFileFilters))
	})
}
