package app

import "github.com/egoist/mygo/ui"

import s "github.com/egoist/mygo/style"

// toggleRecentPicked checks or unchecks a recent folder for removal.
func (a *app) toggleRecentPicked(key recentHistoryKey) {
	if a.recentPicked == nil {
		a.recentPicked = map[recentHistoryKey]bool{}
	}
	if a.recentPicked[key] {
		delete(a.recentPicked, key)
	} else {
		a.recentPicked[key] = true
	}
	redraw()
}

// pickedRecent is the checked folders that are still listed.
func (a *app) pickedRecent() []recentRepository {
	var out []recentRepository
	for _, r := range a.recentRepositories {
		if a.recentPicked[recentKey(r.Path, r.EditorOnly)] {
			out = append(out, r)
		}
	}
	return out
}

// recentPickBar is the bar over the list while folders are being chosen: a box
// that checks every listed folder or none, how many are checked, and the
// removal, which asks first.
func (a *app) recentPickBar() {
	ui.Show(live(func() bool { return a.recentMulti }), func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(recentPickBarHeight), s.NoShrink(true), s.Align(s.Center), s.Gap(8),
			s.Padding(0, recentPanelPadding, 0, 16)).Children(func() {
			all := func() bool {
				a.syncRecent()
				if len(a.visibleRecent) == 0 {
					return false
				}
				for _, i := range a.visibleRecent {
					r := a.recentRepositories[i]
					if !a.recentPicked[recentKey(r.Path, r.EditorOnly)] {
						return false
					}
				}
				return true
			}
			ui.Checkbox(bindFunc(all, func(on bool) {
				a.recentPicked = nil
				if on {
					a.recentPicked = map[recentHistoryKey]bool{}
					for _, i := range a.visibleRecent {
						r := a.recentRepositories[i]
						a.recentPicked[recentKey(r.Path, r.EditorOnly)] = true
					}
				}
				redraw()
			}), "").Label(tr("Select all")).Tooltip(tr("Select all"))
			ui.Text(live(func() string { return trf("%d selected", len(a.pickedRecent())) })).Style(s.SingleLine(true), s.Grow(1))
			// Back to the list when all that is checked is under More.
			back := liveBool(func() bool {
				picked := a.pickedRecent()
				return len(picked) > 0 && len(shownRecent(picked)) == 0
			})
			ui.DynamicOn(back, func(back bool) {
				label := "Move to More"
				if back {
					label = "Move back to the list"
				}
				dialogSecondaryButton(tr(label)).Disabled(liveBool(func() bool { return len(a.pickedRecent()) == 0 || a.confirm != nil })).
					OnClick(handler(func() {
						var paths []string
						for _, r := range a.pickedRecent() {
							paths = append(paths, r.Path)
						}
						a.recentPicked, a.recentMulti = nil, false
						a.moveRecentToMore(paths, !back)
					}))
			})
			dialogSecondaryButton(tr("Remove from list")).Disabled(liveBool(func() bool { return len(a.pickedRecent()) == 0 || a.confirm != nil })).
				Style(restyled(func(t *ui.Theme) s.Attr {
					return s.Of(s.TextColor(t.Danger), s.BorderColor(t.Danger.Alpha(.6)), s.Hover(s.Background(t.Danger.Alpha(.14))))
				})).OnClick(handler(func() {
				picked := a.pickedRecent()
				if len(picked) == 0 {
					return
				}
				a.askConfirm(confirmRequest{
					title:        "Remove folders",
					message:      trf("Remove %d folders from the list?", len(picked)),
					detail:       "Their caches are cleared. The folders themselves stay on disk.",
					confirmLabel: "Remove",
					destructive:  true,
					run: func() {
						for _, r := range picked {
							a.forgetRecent(r.Path, r.EditorOnly)
						}
						a.recentPicked, a.recentMulti = nil, false
						if a.selectedRecent >= len(a.recentRepositories) {
							a.selectedRecent = len(a.recentRepositories) - 1
						}
						redraw()
					},
				})
			}))
			dialogSecondaryButton(tr("Done")).OnClick(handler(func() { a.toggleRecentMulti(); redraw() }))
		})
	})
}
