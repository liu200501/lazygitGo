package app

import (
	"path/filepath"

	"github.com/egoist/mygo/ui"

	s "github.com/egoist/mygo/style"
)

// workbenchRecentPick is the recent repositories not yet in Workbench, listed
// for the user to confirm before they are added.
type workbenchRecentPick struct {
	choices  []*scanChoice
	existing int
}

func (p *workbenchRecentPick) selected() int {
	n := 0
	for _, c := range p.choices {
		if c.selected {
			n++
		}
	}
	return n
}

func (a *app) workbenchRecentDialog(w *workbenchState) {
	close := func() { w.recentPick = nil }
	a.actionDialog(func() bool { return w.recentPick != nil }, 700, "Add recent repositories", close, func(panel, back ui.Element) {
		pick := w.recentPick
		a.dialogHeader(historyIcon, tr("Add recent repositories"), func() string { return tr("These repositories are not in Workbench yet.") }, "Close", close)
		ui.Text(trf("To add: %d   ·   Already in Workbench: %d", len(pick.choices), pick.existing)).Style(s.TextColor(s.Palette.TextMuted))
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Checkbox(bindFunc(func() bool { return pick.selected() == len(pick.choices) }, func(v bool) {
				for _, c := range pick.choices {
					c.selected = v
				}
			}), tr("Select all"))
			ui.Box().Style(s.Grow(1))
			ui.Text(live(func() string { return trf("%d selected", pick.selected()) })).Style(smallText(1), s.TextColor(s.Palette.TextMuted))
		})
		ui.List(live(func() []*scanChoice { return pick.choices }), func(c *scanChoice) string { return c.path }, func(c *scanChoice, _ ui.ListRow) {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(14), s.Padding(6, 4)).Children(func() {
				ui.Checkbox(bind(&c.selected), filepath.Base(c.path))
				ui.Text(c.path).Style(s.SingleLine(true), s.MinWidth(0), smallText(1), s.TextColor(s.Palette.TextMuted)).TooltipTruncated()
			})
		}).Style(s.Height(float32(min(len(pick.choices), 10)*38)), s.MinHeight(0))
		wbRule()
		ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.NoShrink(true), s.Gap(10)).Children(func() {
			dialogSecondaryButton(tr("Cancel")).OnClick(handler(close))
			navPrimaryButton(tr("Add")).Label(tr("Add selected")).Tooltip(tr("Add selected repositories to Workbench")).
				Disabled(liveBool(func() bool { return pick.selected() == 0 })).OnClick(handler(func() {
				var paths []string
				for _, c := range pick.choices {
					if c.selected {
						paths = append(paths, c.path)
					}
				}
				close()
				w.mem.view, w.mem.query, w.mem.repoScope = 0, "", ""
				a.addWorkbenchPaths(w, paths)
			}))
		})
	})
}
