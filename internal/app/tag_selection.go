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

// selectedTagsForBatch are the checked tags that are listed, in list order: a
// tag a search or filter hides is never acted on.
func (a *app) selectedTagsForBatch() []repository.Tag {
	if !a.tagSelectionMode {
		return nil
	}
	var selected []repository.Tag
	for _, row := range a.visibleTags() {
		if a.tagSelection[row.tag.Name] {
			selected = append(selected, row.tag)
		}
	}
	return selected
}

// cancelTagSelection leaves batch mode and forgets every checked tag.
func (a *app) cancelTagSelection() {
	a.tagList.keepPlace()
	a.tagSelectionMode = false
	a.tagSelection = nil
}

// toggleTagForBatch also enters batch mode, so the context menu works without
// the toolbar button.
func (a *app) toggleTagForBatch(name string) {
	a.tagSelectionMode = true
	if a.tagSelection == nil {
		a.tagSelection = map[string]bool{}
	}
	a.tagSelection[name] = !a.tagSelection[name]
}

func (a *app) tagSelectionModeButton() {
	batchModeButton("Select multiple tags", "Show or hide tag selection checkboxes",
		func() bool { return a.tagSelectionMode }, func() bool { return a.actionBusy }, a.toggleTagSelectionMode)
}

func (a *app) toggleTagSelectionMode() {
	if a.tagSelectionMode {
		a.cancelTagSelection()
	} else {
		a.tagList.keepPlace()
		a.tagSelectionMode = true
	}
}

func (a *app) tagSelectionCheckbox(name string) {
	ui.Show(live(func() bool { return a.tagSelectionMode }), func() {
		checked := bindFunc(func() bool { return a.tagSelection[name] }, func(on bool) {
			if a.tagSelection[name] != on {
				a.toggleTagForBatch(name)
			}
		})
		recordedInput(ui.Checkbox(checked, "")).Label(tr("Select tag for batch actions")).
			Disabled(liveBool(func() bool { return a.actionBusy }))
	})
}

func (a *app) tagSelectionBar() {
	ui.Show(live(func() bool { return a.tagSelectionMode }), func() {
		count := func() int { return len(a.selectedTagsForBatch()) }
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Text(live(func() string { return trf("%d selected", count()) })).Style(s.SingleLine(true), s.Grow(1))
			services := currentServices()
			batch := compactTextButton(navButton(tr("Batch actions")))
			batch.PopoverMenuButton(safeEvent(func(m *ui.Menu) { a.tagBatchMenu(m, services) }))
			keepStopArrows(batch)
			batch.Disabled(liveBool(func() bool { return a.actionBusy || count() == 0 }))
			iconButton("Clear selection", "Exit batch selection and clear every selected tag", closeIcon,
				func() bool { return a.actionBusy }, a.cancelTagSelection)
		})
	})
}

func (a *app) tagBatchMenu(m *ui.Menu, services uiServices) {
	selected := a.selectedTagsForBatch()
	if len(selected) == 0 {
		return
	}
	names := make([]string, len(selected))
	for i, tag := range selected {
		names[i] = tag.Name
	}
	offline := a.actionBusy || !a.canFetchAndTag()
	remoteless := offline || len(a.snapshot.Remotes) == 0
	// One item for the only remote, or a choice among several.
	perRemote := func(label, into string, run func(remote string)) {
		if len(a.snapshot.Remotes) < 2 {
			remote := ""
			if len(a.snapshot.Remotes) == 1 {
				remote = a.snapshot.Remotes[0].Name
			}
			m.Item(tr(label)).Disabled(remoteless).OnClick(handler(func() { run(remote) }))
			return
		}
		m.Submenu(tr(into), func(sub *ui.Menu) {
			for _, remote := range a.snapshot.Remotes {
				sub.Item(remote.Name).Disabled(remoteless).OnClick(handler(func() { run(remote.Name) }))
			}
		})
	}
	perRemote("Push tags", "Push tags to", func(remote string) { a.confirmPushSelectedTags(remote, names) })
	m.Item(tr("Copy tag names")).OnClick(handler(func() {
		a.notifyCopied(services, "tag names", strings.Join(names, "\n"))
	}))
	m.Separator()
	m.Item(tr("Delete tags")).Disabled(offline).OnClick(handler(func() { a.confirmDeleteSelectedTags(names) }))
	perRemote("Delete tags from the remote", "Delete tags from", func(remote string) {
		a.confirmDeleteSelectedRemoteTags(remote, names)
	})
}

// tagBatch runs one Git command for each tag. One refusal does not stop the
// rest, and each is reported with its own reason.
func tagBatch(names []string, verb string, run func(name string) error) error {
	var failures []string
	for _, name := range names {
		if err := run(name); err != nil {
			failures = append(failures, name+": "+safeError(err))
		}
	}
	if len(failures) == 0 {
		return nil
	}
	return fmt.Errorf("could not %s %d of %d tags:\n%s", verb, len(failures), len(names), strings.Join(failures, "\n"))
}

func (a *app) confirmDeleteSelectedTags(names []string) {
	if len(names) == 0 || a.actionBusy || a.session == nil || !a.canFetchAndTag() {
		return
	}
	names = slices.Clone(names)
	a.askConfirm(confirmRequest{
		title:        "Delete Tags",
		message:      trf("Delete %d local tag%s?", len(names), pluralS(len(names))),
		detail:       branchNameList(names) + "\n\n" + tr("Tags already published to a remote are not removed from that remote."),
		confirmLabel: "Delete", destructive: true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Deleted %d tag%s", len(names), pluralS(len(names))), "",
				func(ctx context.Context, session repository.Session) error {
					return tagBatch(names, "delete", func(name string) error { return session.DeleteTag(ctx, name) })
				}, a.cancelTagSelection)
		},
	})
}

func (a *app) confirmPushSelectedTags(remote string, names []string) {
	if remote == "" || len(names) == 0 || a.actionBusy || a.session == nil || !a.canFetchAndTag() {
		return
	}
	names = slices.Clone(names)
	a.askConfirm(confirmRequest{
		title:   "Push Tags",
		message: trf("Push %d tag%s to %s?", len(names), pluralS(len(names)), remote),
		detail: branchNameList(names) + "\n\n" +
			tr("This publishes a tag to the selected remote. Other users may rely on this published reference."),
		confirmLabel: "Push",
		run: func() {
			a.beginRepositoryActionMessage(trf("Pushed %d tag%s to %s", len(names), pluralS(len(names)), remote), "",
				func(ctx context.Context, session repository.Session) error {
					return tagBatch(names, "push", func(name string) error { return session.PushTag(ctx, remote, name) })
				}, a.cancelTagSelection)
		},
	})
}

func (a *app) confirmDeleteSelectedRemoteTags(remote string, names []string) {
	if remote == "" || len(names) == 0 || a.actionBusy || a.session == nil || !a.canFetchAndTag() {
		return
	}
	names = slices.Clone(names)
	a.askConfirm(confirmRequest{
		title:        "Delete Remote Tags",
		message:      trf("Delete %d tag%s from %s?", len(names), pluralS(len(names)), remote),
		detail:       branchNameList(names) + "\n\n" + tr("The tags are deleted only on the remote. Your local tags remain."),
		confirmLabel: "Delete", destructive: true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Deleted %d tag%s from %s", len(names), pluralS(len(names)), remote), "",
				func(ctx context.Context, session repository.Session) error {
					return tagBatch(names, "delete", func(name string) error { return session.DeleteRemoteTag(ctx, remote, name) })
				}, a.cancelTagSelection)
		},
	})
}
