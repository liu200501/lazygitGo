package app

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// hookHistory is the Hooks tab of the command log: every run of the push
// hooks, newest first, from a push and from a test.
func (a *app) hookHistory() {
	a.syncGitHookRuns()
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		ui.DynamicOn(live(func() string {
			if len(a.hooksRun.log) == 0 {
				return "0"
			}
			return fmt.Sprintf("%d|%s|%s", len(a.hooksRun.log), a.hooksRun.log[0].when, a.hooksRun.log[0].outcome)
		}), func(string) {
			if len(a.hooksRun.log) == 0 {
				ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(28)).Children(func() {
					ui.Text(tr("No hook has run yet.")).Style(s.TextColor(s.Palette.TextMuted))
				})
				return
			}
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				for _, run := range a.hooksRun.log {
					run := run
					ui.Column().Style(s.Width(s.Fill), s.Gap(3), s.Padding(9, 6)).Selectable().Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(10), s.MinWidth(0)).Children(func() {
							ui.Text(run.when.Format(commandLogTimestampLayout)).
								Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
							hookChip(tr(run.source), s.Palette.Accent)
							hookChip(hookOutcomeName(run.outcome), hookTestColor(run.outcome))
							ui.Text(run.branch).Style(smallText(1), s.SingleLine(true), s.NoShrink(true))
							if len(run.hooks) > 0 {
								ui.Text(strings.Join(run.hooks, ", ")).
									Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MinWidth(0))
							}
						})
						for _, line := range run.lines {
							ui.Text(line).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.Padding(0, 0, 0, 8))
						}
					})
					ui.Divider()
				}
			})
		})
	})
	ui.Divider()
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		a.downloadLogButton()
		ui.Text(live(func() string {
			if n := len(a.hooksRun.log); n != 1 {
				return trf("%d runs", n)
			}
			return tr("1 run")
		})).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.Grow(1))
		navPrimaryButton(tr("Done")).OnClick(handler(a.closeCommandLog))
	})
}
