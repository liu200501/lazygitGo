package app

import (
	"fmt"

	"github.com/FleetingEcho/flit"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) previewLargeSearchMatch(m flit.Match) {
	root, token := a.snapshot.Root, a.code.searchToken
	seq := a.code.largePreviewToken
	go func() {
		defer a.recoverBackground()
		resolved, err := flit.ResolveRoot(root)
		var before, hit, after string
		if err == nil {
			before, hit, after, err = flit.ReadLargePreview(resolved, m)
		}
		a.updateChanged(func() bool {
			if a.snapshot.Root != root || token != a.code.searchToken || seq != a.code.largePreviewToken {
				return false
			}
			if err != nil {
				a.notify("warning", tr("Large file changed. Search again."), safeError(err))
				return true
			}
			a.askConfirm(confirmRequest{title: "Large file preview (read-only)", message: fmt.Sprintf("%s · %d:%d", m.Path, m.Line, m.Column), informational: true, confirmLabel: "OK", icon: searchIcon, fields: func() {
				ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(320), s.MinHeight(0)).Children(func() {
					ui.RichText(func() {
						ui.Text(before)
						ui.Text(hit).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent))
						ui.Text(after)
					}).Style(s.Width(s.Fill))
				})
			}})
			return true
		})
	}()
}
