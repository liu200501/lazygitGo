package app

import (
	"context"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Stashes are checked by their commit hash: stash@{n} moves as entries above
// it come and go.

// selectedStashesForBatch are the checked stashes that are listed, in list
// order: one a search or filter hides is never acted on.
func (a *app) selectedStashesForBatch() []repository.Stash {
	if !a.stashSelectionMode {
		return nil
	}
	var selected []repository.Stash
	for _, source := range a.visibleStashes() {
		if stash := a.snapshot.Stashes[source]; a.stashChecked[stash.Hash] {
			selected = append(selected, stash)
		}
	}
	return selected
}

// cancelStashSelection leaves batch mode and forgets every checked stash.
func (a *app) cancelStashSelection() {
	a.stashList.keepPlace()
	a.stashSelectionMode = false
	a.stashChecked = nil
}

// toggleStashForBatch also enters batch mode, so the context menu works
// without the toolbar button.
func (a *app) toggleStashForBatch(hash string) {
	a.stashSelectionMode = true
	if a.stashChecked == nil {
		a.stashChecked = map[string]bool{}
	}
	a.stashChecked[hash] = !a.stashChecked[hash]
}

func (a *app) stashSelectionModeButton() {
	batchModeButton("Select multiple stashes", "Show or hide stash selection checkboxes",
		func() bool { return a.stashSelectionMode }, func() bool { return a.actionBusy }, a.toggleStashSelectionMode)
}

func (a *app) toggleStashSelectionMode() {
	if a.stashSelectionMode {
		a.cancelStashSelection()
	} else {
		a.stashList.keepPlace()
		a.stashSelectionMode = true
	}
}

func (a *app) stashSelectionCheckbox(hash string) {
	ui.Show(live(func() bool { return a.stashSelectionMode }), func() {
		checked := bindFunc(func() bool { return a.stashChecked[hash] }, func(on bool) {
			if a.stashChecked[hash] != on {
				a.toggleStashForBatch(hash)
			}
		})
		recordedInput(ui.Checkbox(checked, "")).Label(tr("Select stash for batch actions")).
			Disabled(liveBool(func() bool { return a.actionBusy }))
	})
}

func (a *app) stashSelectionBar() {
	ui.Show(live(func() bool { return a.stashSelectionMode }), func() {
		count := func() int { return len(a.selectedStashesForBatch()) }
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Text(live(func() string { return trf("%d selected", count()) })).Style(s.SingleLine(true), s.Grow(1))
			services := currentServices()
			batch := compactTextButton(navButton(tr("Batch actions")))
			batch.PopoverMenuButton(safeEvent(func(m *ui.Menu) { a.stashBatchMenu(m, services) }))
			keepStopArrows(batch)
			batch.Disabled(liveBool(func() bool { return a.actionBusy || count() == 0 }))
			iconButton("Clear selection", "Exit batch selection and clear every selected stash", closeIcon,
				func() bool { return a.actionBusy }, a.cancelStashSelection)
		})
	})
}

func (a *app) stashBatchMenu(m *ui.Menu, services uiServices) {
	selected := a.selectedStashesForBatch()
	if len(selected) == 0 {
		return
	}
	disabled := a.actionBusy || a.session == nil
	m.Item(tr("Apply stashes")).Disabled(disabled).OnClick(handler(func() { a.confirmApplySelectedStashes(selected) }))
	m.Item(tr("Copy stash names")).OnClick(handler(func() {
		names := make([]string, len(selected))
		for i, stash := range selected {
			names[i] = stash.Name
		}
		a.notifyCopied(services, "stash names", strings.Join(names, "\n"))
	}))
	m.Separator()
	m.Item(tr("Drop stashes")).Disabled(disabled).OnClick(handler(func() { a.confirmDropSelectedStashes(selected) }))
}

// oldestStashFirst orders stashes from the bottom of the stack up. Dropping in
// this order leaves the numbers of those still to go as they were.
func oldestStashFirst(stashes []repository.Stash) []repository.Stash {
	ordered := slices.Clone(stashes)
	slices.SortFunc(ordered, func(a, b repository.Stash) int { return b.Index - a.Index })
	return ordered
}

func stashNameList(stashes []repository.Stash) string {
	names := make([]string, len(stashes))
	for i, stash := range stashes {
		names[i] = fmt.Sprintf("stash@{%d}  %s", stash.Index, stash.Name)
	}
	return branchNameList(names)
}

// confirmApplySelectedStashes applies the oldest first and keeps every entry.
// It stops at the first refusal: applying more on top of a conflict would
// only bury it.
func (a *app) confirmApplySelectedStashes(selected []repository.Stash) {
	if len(selected) == 0 || a.actionBusy || a.session == nil {
		return
	}
	stashes := oldestStashFirst(selected)
	a.askConfirm(confirmRequest{
		title:   "Apply Stashes",
		message: trf("Apply %d saved change%s?", len(stashes), pluralS(len(stashes))),
		detail: stashNameList(stashes) + "\n\n" +
			tr("They are applied to the working tree oldest first and stay in the stash list. The first one that cannot be applied stops the rest."),
		confirmLabel: "Apply",
		run: func() {
			a.beginRepositoryActionMessage(trf("Applied %d saved change%s", len(stashes), pluralS(len(stashes))), "",
				func(ctx context.Context, session repository.Session) error {
					for done, stash := range stashes {
						index, err := stashIndexNow(ctx, session, stash)
						if err == nil {
							err = requireStashSession(session).ApplyStash(ctx, index, false)
						}
						if err != nil {
							return fmt.Errorf("applied %d of %d stashes, then %s failed: %w", done, len(stashes), stash.Name, err)
						}
					}
					return nil
				}, a.cancelStashSelection)
		},
	})
}

func (a *app) confirmDropSelectedStashes(selected []repository.Stash) {
	if len(selected) == 0 || a.actionBusy || a.session == nil {
		return
	}
	stashes := oldestStashFirst(selected)
	a.askConfirm(confirmRequest{
		title:        "Drop Stashes",
		message:      trf("Drop %d saved change%s?", len(stashes), pluralS(len(stashes))),
		detail:       stashNameList(stashes) + "\n\n" + tr(discardDetail(stashDropRecoverable, stashDropFinal)),
		confirmLabel: "Drop", destructive: true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Dropped %d saved change%s", len(stashes), pluralS(len(stashes))), "",
				func(ctx context.Context, session repository.Session) error {
					// A failure leaves later numbers unchanged only while the
					// ones below them are gone, so it stops here.
					for done, stash := range stashes {
						index, err := stashIndexNow(ctx, session, stash)
						if err == nil {
							err = requireStashSession(session).DropStash(ctx, index)
						}
						if err != nil {
							return fmt.Errorf("dropped %d of %d stashes, then %s failed: %w", done, len(stashes), stash.Name, err)
						}
					}
					return nil
				}, a.cancelStashSelection)
		},
	})
}
