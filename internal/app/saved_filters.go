package app

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type savedCommitFilter struct {
	Name   string
	Filter repository.CommitFilter
}

type savedFilterUI struct {
	open     bool
	name     string
	deleting string
	items    []savedCommitFilter
}

func (a *app) showSavedFilters() {
	var items []savedCommitFilter
	if err := readWorkspaceData(a.workspaceDataPath("filters"), &items); err != nil {
		a.notify("error", tr("Could not load saved filters"), safeError(err))
		return
	}
	a.savedFilters = savedFilterUI{open: true, items: items, name: a.savedFilters.name}
}

func (a *app) storeFilters(items []savedCommitFilter) bool {
	if err := writeWorkspaceData(a.workspaceDataPath("filters"), items); err != nil {
		a.notify("error", tr("Could not save filters"), safeError(err))
		return false
	}
	a.savedFilters.items = items
	a.savedFilters.deleting = ""
	return true
}

func (a *app) findSavedFilter() int {
	name := strings.TrimSpace(a.savedFilters.name)
	return slices.IndexFunc(a.savedFilters.items, func(f savedCommitFilter) bool { return f.Name == name })
}

// Only user-editable conditions travel between pages. Branches supplies its
// own ref, and only the Graph can display internal recovery refs.
func pageCommitFilter(filter repository.CommitFilter, target int) repository.CommitFilter {
	filter = normalizeCommitFilter(filter)
	filter.Limit = 0
	if target == sectionBranches {
		filter.Branch = ""
	}
	if target == sectionCompare {
		filter.Branch, filter.Raw, filter.Symmetric = "", "", false
	}
	if target != sectionGraph {
		filter.IncludeInternalRefs = false
	}
	return filter
}

func (a *app) saveCommitFilter() {
	name := strings.TrimSpace(a.savedFilters.name)
	if name == "" {
		return
	}
	item := savedCommitFilter{name, pageCommitFilter(*a.commitFilterDraft(), a.filterTarget)}
	items := slices.Clone(a.savedFilters.items)
	if index := a.findSavedFilter(); index >= 0 {
		items[index] = item
	} else {
		items = append(items, item)
	}
	if a.storeFilters(items) {
		a.savedFilters.name = name
		a.savedFilters.open = false
		a.notify("success", tr("Filter saved"), name)
	}
}

func (a *app) loadSavedFilter(item savedCommitFilter) {
	*a.commitFilterDraft() = pageCommitFilter(item.Filter, a.filterTarget)
	a.savedFilters.name = item.Name
	a.savedFilters.open = false
}

func (a *app) savedFilterPanel() {
	ui.Text(tr("Save the current filter or choose one to edit before searching.")).Style(s.TextColor(s.Palette.TextMuted))
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
		input := textInput(bind(&a.savedFilters.name)).Placeholder(tr("Filter name"))
		recordedField(input.Element).Label(tr("Filter name")).AutoFocus().Style(s.Grow(1), s.MinWidth(0))
		ui.DynamicOn(live(func() bool { return a.findSavedFilter() >= 0 }), func(exists bool) {
			label := tr("Save filter")
			if exists {
				label = tr("Update filter")
			}
			navPrimaryButton(label).Disabled(liveBool(func() bool { return strings.TrimSpace(a.savedFilters.name) == "" })).OnClick(handler(a.saveCommitFilter))
		})
	})
	ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(290)).Children(func() {
		ui.DynamicOn(live(func() int { return len(a.savedFilters.items) }), func(n int) {
			for i, item := range a.savedFilters.items {
				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
					button := navButton("").Label(item.Name).Style(s.Grow(1), s.MinWidth(0), s.Justify(s.Start)).OnClick(handler(func() { a.loadSavedFilter(item) }))
					button.Children(func() {
						ui.Column().Style(s.Gap(2), s.MinWidth(0)).Children(func() {
							ui.Text(item.Name).Style(s.SingleLine(true), s.FontWeight(s.Bold))
							if summary := commitFilterSummary(item.Filter); summary != "" {
								ui.Text(summary).Style(s.SingleLine(true), smallText(1), s.TextColor(s.Palette.TextMuted))
							}
						})
					})
					ui.Show(live(func() bool { return a.savedFilters.deleting == item.Name }), func() {
						navButton(tr("Delete filter")).OnClick(handler(func() {
							a.storeFilters(slices.Delete(slices.Clone(a.savedFilters.items), i, i+1))
						}))
						navButton(tr("Cancel")).OnClick(handler(func() { a.savedFilters.deleting = "" }))
					}, func() {
						iconButton("Delete filter", "Delete filter", trashIcon, nil, func() { a.savedFilters.deleting = item.Name })
					})
				})
			}
		})
	})
	navButton(tr("Back to filters")).OnClick(handler(func() { a.savedFilters.open = false }))
}
