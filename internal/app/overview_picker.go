package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"slices"
	"strings"
)

const (
	overviewPickerHeaderHeight = 76
	overviewPickerFooterHeight = 64
	overviewPickerListPadding  = 24
	overviewPickerRowHeight    = 56
	overviewPickerRowGap       = 8
)

// The group manager and header menu use the same live list in both views.
func (a *app) closeOverviewPicker() { a.workbench.manageGroups = false }

// overviewSummary lists the first few repositories and the total.
func overviewSummary(def overviewDef) string {
	if len(def.Repos) == 0 {
		return tr("No repositories")
	}
	const shown = 3
	names := make([]string, 0, shown)
	for i, repo := range def.Repos {
		if i >= shown {
			break
		}
		names = append(names, repo.displayName())
	}
	summary := strings.Join(names, ", ")
	if extra := len(def.Repos) - shown; extra > 0 {
		summary += " " + trf("+%d more", extra)
	}
	count := trf("%d repositories", len(def.Repos))
	if len(def.Repos) == 1 {
		count = tr("1 repository")
	}
	return summary + " · " + count
}

func (a *app) overviewPickerModal() {
	w := a.workbench
	modalOverlay(func() bool { return w != nil && w.manageGroups }, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		closePicker := func() {
			if a.confirm == nil {
				a.closeOverviewPicker()
			}
		}
		a.onOverlayShortcut(back, 0, ui.KeyEscape, shortcut("overview/picker-close", "Escape", tr("Close")), closePicker)
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("Manage groups"))
			panel.Style(s.Width(560), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(90)), s.Background(s.Palette.Background),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Overflow(s.Clip),
				s.Shadow(s.BoxShadow{Y: 18, Blur: 48, Color: s.RGBA(0, 0, 0, 0.32)}),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 8)) }),
				s.Dynamic(func() s.Attr {
					trackUI()
					rows := len(w.groups.config.Overviews)
					list := 2*overviewPickerListPadding + rows*overviewPickerRowHeight + max(0, rows-1)*overviewPickerRowGap
					// Give the scroll viewport a bounded height while keeping short lists compact.
					const chrome = overviewPickerHeaderHeight + overviewPickerFooterHeight + 4 // border and dividers
					return s.Height(float32(chrome + min(list, 376)))
				}))
			panel.OnPressOutside(handler(closePicker))
			panel.Children(func() {
				ui.Row().Style(s.Height(overviewPickerHeaderHeight), s.NoShrink(true), s.Padding(0, 18), s.Align(s.Center), s.Gap(12)).Children(func() {
					ui.Box().Style(s.Width(36), s.Height(36), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
						s.Background(s.Palette.Accent.Alpha(0.15)), themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 3)) })).Children(func() {
						ui.Icon(overviewIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
					})
					ui.Text(tr("Manage groups")).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(18), s.FontWeight(s.Bold))
					iconButton("Close", "Close (Esc)", closeIcon, func() bool { return a.confirm != nil }, a.closeOverviewPicker)
				})
				ui.Divider()
				ui.ScrollView().Label(tr("Repository group")).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Padding(overviewPickerListPadding, 18), s.Gap(overviewPickerRowGap)).Children(func() {
						ui.For(func() []overviewDef { trackUI(); return slices.Clone(w.groups.config.Overviews) },
							func(def overviewDef) string { return def.ID + "\x00" + def.Name + "\x00" + overviewSummary(def) },
							a.overviewPickerRow)
					})
				})
				ui.Divider()
				ui.Row().Style(s.Height(overviewPickerFooterHeight), s.NoShrink(true), s.Padding(0, 18), s.Align(s.Center), s.Justify(s.End)).Children(func() {
					button := navPrimaryButton("").Label(tr("New group")).OnClick(handler(func() { a.closeOverviewPicker(); a.newOverview() }))
					button.Style(s.Height(36), s.Padding(0, 14), s.Gap(8), themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 2)) }))
					button.Children(func() {
						ui.Icon(plusIcon).Style(s.FontSize(15))
						ui.Text(tr("New group")).Style(s.FontSize(12), s.SingleLine(true))
					})
				})
			})
		})
	})
}

// overviewPickerRow keeps opening, editing and deleting in one card with
// separate controls for each action.
func (a *app) overviewPickerRow(def overviewDef) {
	summary := overviewSummary(def)
	confirming := func() bool { return a.confirm != nil }
	show := func() { a.closeOverviewPicker(); a.selectWorkbenchGroup(def.ID) }
	rounded := themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })
	ui.Row().Style(s.Width(s.Fill), s.Height(overviewPickerRowHeight), s.NoShrink(true), s.Align(s.Center), s.Gap(4), s.Padding(5, 8),
		s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 3)) }), s.Hover(s.Background(s.Palette.SurfaceHover))).Children(func() {
		open := navButtonBase().Label(trf("Open %s", def.Name)).Tooltip(def.Name + " · " + summary).OnClick(handler(show))
		open.Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Start), s.Gap(10), s.Padding(0, 8), rounded)
		open.Children(func() {
			ui.Box().Style(s.Width(32), s.Height(32), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.Palette.Accent.Alpha(0.1)), rounded).Children(func() {
				ui.Icon(folderIcon).Style(s.FontSize(17), s.TextColor(s.Palette.Accent))
			})
			ui.Column().Style(s.Gap(3), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(def.Name).Style(s.FontSize(13), s.FontWeight(s.Bold), s.SingleLine(true), s.MinWidth(0))
				ui.Text(summary).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MinWidth(0))
			})
		})
		flatIconButton("Edit "+def.Name, "Edit group", editIcon, 14, 6, confirming,
			func() { show(); a.openOverviewSetup() })
		flatIconButton("Delete "+def.Name, "Delete group", trashIcon, 14, 6, confirming,
			func() { a.confirmDeleteWorkbenchGroup(def) })
		// Open is the last control on the row, at its right edge.
		flatIconButton(trf("Open %s", def.Name), "Open", chevronRightIcon, 14, 6, confirming, show)
	})
}
