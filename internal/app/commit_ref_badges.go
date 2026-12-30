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
// runs follow, as the Graph's does to highlight that branch, and the name can be
// dragged onto another commit's.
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
		// On the chosen row's accent fill a see-through tint melts into it, so
		// the badge keeps its own color on an opaque face of the page surface.
		look := themed(func(t *ui.Theme) s.Attr {
			c := t.Resolve(color)
			fill, border, text := c.Alpha(0.2), c.Alpha(0.55), c
			if selected != nil && selected() {
				fill, border = t.Surface.Mix(c, 0.22), c.Alpha(0.9)
			}
			return s.Of(s.Background(fill), s.BorderWidth(1), s.BorderColor(border), s.TextColor(text))
		})
		badge := ui.Row().Style(s.Padding(0, 6), cornerRadius(4), s.NoShrink(true), s.Align(s.Center), look).Tooltip(ref.Name)
		if follow != nil && ref.Kind != repository.CommitRefTag {
			badge.Style(s.Cursor(s.CursorPointer)).OnClick(handler(follow))
			badge.DragFrom(func() any {
				if !a.graphDragAllowed() {
					return nil
				}
				return graphBranchDrag{ref: ref, commit: commit.Hash}
			})
			if a.canMutateGitWorkspace() {
				badge.Tooltip(ref.Name + "\n" + tr("Drag it onto another branch to merge or rebase"))
			}
		}
		badge.Children(func() {
			ui.Text(label).Style(smallText(2), s.SingleLine(true), s.FontWeight(s.Bold))
		})
	}
}
