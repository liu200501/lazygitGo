package app

import (
	"strconv"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// commitRefBadges draws a commit's branches and tags in its row. selected
// reports whether the row is chosen; nil never is.
func (a *app) commitRefBadges(commit repository.Commit, selected func() bool) {
	a.commitRefBadgesFollowing(commit, selected, nil)
}

// commitRefBadgesFollowing is commitRefBadges where a click on a branch's name
// runs follow, as the Graph's does to highlight that branch.
func (a *app) commitRefBadgesFollowing(commit repository.Commit, selected func() bool, follow func()) {
	const shown = 3
	refs := commit.Refs()
	for index, ref := range refs {
		if index == shown {
			ui.Text("+"+strconv.Itoa(len(refs)-shown)).Style(smallText(2), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			return
		}
		color := s.Palette.Accent
		switch {
		case ref.Head:
			color = s.Palette.Success
		case ref.Kind == repository.CommitRefRemote:
			color = s.Hex("#a78bfa")
		case ref.Kind == repository.CommitRefTag:
			color = s.Palette.Warning
		}
		label := ref.Name
		if ref.Head && ref.Kind == repository.CommitRefBranch {
			label = "HEAD · " + ref.Name
		}
		// On the chosen row's accent fill, the label's own color would melt
		// into it: the text color the row itself uses reads on any accent.
		look := themed(func(t *ui.Theme) s.Attr {
			c := t.Resolve(color)
			fill, border, text := c.Alpha(0.2), c.Alpha(0.55), c
			if selected != nil && selected() {
				fill, border, text = t.AccentText.Alpha(0.16), t.AccentText.Alpha(0.75), t.AccentText
			}
			return s.Of(s.Background(fill), s.BorderWidth(1), s.BorderColor(border), s.TextColor(text))
		})
		badge := ui.Row().Style(s.Padding(0, 6), s.Radius(4), s.NoShrink(true), s.Align(s.Center), look).Tooltip(ref.Name)
		if follow != nil && ref.Kind != repository.CommitRefTag {
			badge.Style(s.Cursor(s.CursorPointer)).OnClick(handler(follow))
		}
		badge.Children(func() {
			ui.Text(label).Style(smallText(2), s.SingleLine(true), s.FontWeight(s.Bold))
		})
	}
}
