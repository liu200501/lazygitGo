package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// commitFilterOwnCommits is the filter's branch and base part: which branch's
// commits to read, and what to leave out of them, so a branch can be compared
// with the ref it was cut from. A branch's own commits are the ones it added
// on top of the base, without the merges. One card holds both refs, the branch
// to show. The base is optional: left empty, the branch's whole history is
// read, and naming one compares the branch with it.
func (a *app) commitFilterOwnCommits(draft *repository.CommitFilter,
	field, popup s.Attr, option func(*ui.ComboboxParts, string) ui.Element) {
	card := func(content func()) ui.Element {
		return ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(12), s.Background(s.Palette.Surface),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(content)
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
		if a.filterTargetBranches() || a.filterTarget == sectionCompare {
			// The Branches page and a side of a comparison read one history
			// already, so there is no branch to choose; the base, the way of walking and the merge switches are
			// the Graph's own.
			card(func() { a.commitFilterBaseField(draft, field, popup, option) })
			card(func() { a.commitFilterWalk(draft) })
			return
		}
		// A revision expression replaces the branch and the base, which dim
		// while one is typed.
		compare := card(func() {
			a.commitFilterBranchCompare(draft, field, popup, option)
			if a.filterTarget == sectionGraph {
				a.commitFilterInternalRefs(draft)
			}
		})
		compare.Style(s.Dynamic(func() s.Attr {
			trackUI()
			if rawRevisions(draft) {
				return s.Of(s.Opacity(0.45))
			}
			return s.Of()
		}))
		card(func() { a.commitFilterWalk(draft) })
		a.commitFilterRawRevisions(draft)
	})
}

// commitFilterInternalRefs is the Graph's switch for private recovery refs,
// which only an all-branches read can show.
func (a *app) commitFilterInternalRefs(draft *repository.CommitFilter) {
	ui.Watch(live(func() bool { return strings.TrimSpace(draft.Branch) != "" }), func(narrowed, _ bool) {
		if narrowed && draft.IncludeInternalRefs {
			draft.IncludeInternalRefs = false
			redraw()
		}
	})
	ui.Show(live(func() bool { return strings.TrimSpace(draft.Branch) == "" }), func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			recordedInput(ui.Checkbox(bind(&draft.IncludeInternalRefs), tr("Include internal recovery refs"))).Style(s.Grow(1))
			tooltip := tr("Off: show only normal branch, tag, remote and HEAD history. On: also show private refs/lazygitgo recovery and safety commits; the graph becomes denser and may load more slowly.")
			info := navButtonBase().Label(tr("About internal recovery refs")).Tooltip(tooltip)
			info.Style(s.Width(22), s.Height(22), cornerRadius(11), s.Align(s.Center), s.Justify(s.Center),
				s.Hover(s.Background(s.Palette.SurfaceHover)))
			info.Children(func() { ui.Icon(infoIcon).Style(s.FontSize(13), s.TextColor(s.Palette.Text)) })
		})
	})
}

// commitFilterOwnCommitsControls is what follows the refs: the switch that
// leaves merges out.
func (a *app) commitFilterOwnCommitsControls(draft *repository.CommitFilter, symmetric bool) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		recordedInput(ui.Checkbox(bind(&draft.NoMerges), tr("Hide merge commits"))).Style(s.Grow(1)).
			Disabled(liveBool(func() bool { return draft.Walk == repository.WalkMerges }))
		if symmetric {
			recordedInput(ui.Checkbox(bind(&draft.Symmetric), tr("Only on one side"))).
				Tooltip(tr("Show the commits that are on only one of the branch and the base")).
				Disabled(liveBool(func() bool { return rawRevisions(draft) || len(strings.Fields(draft.Base)) != 1 }))
		}
	})
}

// commitFilterBranchField is the filter's branch input: which branch's commits
// to read, under the caption naming its role.
func (a *app) commitFilterBranchField(draft *repository.CommitFilter, field, popup s.Attr,
	option func(*ui.ComboboxParts, string) ui.Element) {
	ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Text(tr("Show")).Style(s.Width(62), s.NoShrink(true), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).
			Tooltip(tr("Branch or revision (to show)"))
		// Typing finds the branch among local and remote ones alike: a
		// repository can have thousands, which a plain list could not hold.
		// The field says "All branches" while no branch narrows the filter:
		// the filter's branch stays empty behind it.
		text := bindFunc(func() string {
			if strings.TrimSpace(draft.Branch) == "" {
				return tr("All branches")
			}
			return draft.Branch
		}, func(value string) {
			if strings.TrimSpace(value) == tr("All branches") {
				value = ""
			}
			draft.Branch = value
		})
		combo := ui.ComboboxBase(text)
		combo.Input.Placeholder(tr("All branches, or a branch, tag, commit or HEAD~3"))
		recordedInput(sunken(combo.Input.Element)).Label(tr("Filter by branch")).Style(field).Disabled(liveBool(func() bool { return rawRevisions(draft) }))
		combo.Popup(func(panel ui.Element) {
			panel.Style(popup)
			type choices struct {
				branches string
				every    bool
			}
			filterPopupList(ui.Untrack(ui.Current().Theme), func() {
				ui.DynamicOn(live(func() choices {
					filtering := combo.Filtering()
					return choices{strings.Join(a.filterBranchChoices(combo.Filter(), filtering), "\x00"),
						!filtering || strings.Contains("all branches", strings.ToLower(strings.TrimSpace(combo.Filter())))}
				}), func(now choices) {
					// Every branch, local and remote, is the first choice and in
					// bold. It stands for the empty branch of the filter.
					if now.every {
						option(combo, tr("All branches")).Children(func() {
							ui.Text(tr("All branches")).Style(s.FontWeight(s.Bold), s.SingleLine(true))
						})
					}
					if now.branches == "" {
						return
					}
					for _, name := range strings.Split(now.branches, "\x00") {
						option(combo, name).Children(func() {
							ui.Text(a.filterBranchChoiceLabel(name)).Style(s.SingleLine(true)).Tooltip(name)
						})
					}
				})
				comboEmpty(combo, tr("No branches match"))
			})
		})
	})
}

// commitFilterBaseField is the filter's base input: the ref whose commits are
// left out of the branch's, under the caption naming its role.
func (a *app) commitFilterBaseField(draft *repository.CommitFilter, field, popup s.Attr,
	option func(*ui.ComboboxParts, string) ui.Element) {
	ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Text(tr("Without")).Style(s.Width(62), s.NoShrink(true), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).
			Tooltip(tr("Base (to leave out)"))
		combo := ui.ComboboxBase(bind(&draft.Base))
		combo.Input.Placeholder(tr("origin/main, a tag, HEAD~3"))
		recordedInput(sunken(combo.Input.Element)).Label(tr("Leave out commits already in this branch or ref")).Style(field).Disabled(liveBool(func() bool { return rawRevisions(draft) }))
		combo.Popup(func(panel ui.Element) {
			panel.Style(popup)
			filterPopupList(ui.Untrack(ui.Current().Theme), func() {
				ui.DynamicOn(live(func() string {
					return strings.Join(a.filterBranchChoices(combo.Filter(), combo.Filtering()), "\x00")
				}), func(names string) {
					if names == "" {
						return
					}
					for _, name := range strings.Split(names, "\x00") {
						option(combo, name).Children(func() {
							ui.Text(a.filterBranchChoiceLabel(name)).Style(s.SingleLine(true)).Tooltip(name)
						})
					}
				})
				comboEmpty(combo, tr("No branches match"))
			})
		})
	})
}

// commitFilterBranchCompare is the branch card of the filter: the branch to
// show over the base to leave out, with the swap between them, a line saying
// in words what the two ask for, and the preset for a branch's own commits.
// rawRevisions says a revision expression is typed, which then decides the
// commits in place of the branch and the base.
func rawRevisions(draft *repository.CommitFilter) bool { return strings.TrimSpace(draft.Raw) != "" }

func (a *app) commitFilterBranchCompare(draft *repository.CommitFilter, field, popup s.Attr,
	option func(*ui.ComboboxParts, string) ui.Element) {
	a.commitFilterBranchField(draft, field, popup, option)
	a.commitFilterBaseField(draft, field, popup, option)
	ui.Text(tr("Name several bases with spaces between them.")).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.Padding(0, 0, 0, 72))
	ui.DynamicOn(live(func() string { return a.commitFilterCompareSentence(draft) }), func(sentence string) {
		if sentence == "" {
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Padding(8, 10),
			s.Background(s.Palette.Accent.Alpha(0.1)),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
			ui.Icon(infoIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent), s.NoShrink(true))
			ui.Text(sentence).Style(smallText(1), s.Grow(1), s.MinWidth(0))
		})
	})
}

// commitFilterWalkModes are the ways to walk the history, in the order of the
// switch, each with what it does.
var commitFilterWalkModes = []struct {
	walk        repository.CommitWalk
	label, hint string
}{
	{repository.WalkAll, "All", "Every commit the branch reaches."},
	{repository.WalkFirstParent, "First parent", "Follow the main line only, without going into the branches merged in."},
	{repository.WalkAncestryPath, "Ancestry path", "Only the commits that lie between the base and the branch."},
	{repository.WalkMerges, "Merges only", "Only the merge commits."},
}

// commitFilterWalk is the switch for how the history is walked, with a line
// saying what the chosen way does.
func (a *app) commitFilterWalk(draft *repository.CommitFilter) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		ui.Text(tr("Walk")).Style(s.FontWeight(s.Bold), smallText(1), s.SingleLine(true))
		labels := make([]string, len(commitFilterWalkModes))
		for i, mode := range commitFilterWalkModes {
			labels[i] = tr(mode.label)
		}
		index := bindFunc(func() int {
			for i, mode := range commitFilterWalkModes {
				if mode.walk == draft.Walk {
					return i
				}
			}
			return 0
		}, func(i int) {
			if i >= 0 && i < len(commitFilterWalkModes) {
				draft.Walk = commitFilterWalkModes[i].walk
			}
		})
		recordedInput(ui.Segmented(index, labels...).Element).Label(tr("How the history is walked"))
		ui.Text(live(func() string {
			for _, mode := range commitFilterWalkModes {
				if mode.walk == draft.Walk {
					return tr(mode.hint)
				}
			}
			return ""
		})).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		// A side of a comparison is one side already.
		a.commitFilterOwnCommitsControls(draft, a.filterTarget != sectionCompare)
	})
}

// commitFilterRawRevisions is the folded field for a revision expression of
// Git's own. Typing one greys out the branch and the base above, which it
// replaces; the walk and every other condition still apply.
func (a *app) commitFilterRawRevisions(draft *repository.CommitFilter) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		label, tip, example := "Advanced: raw git revisions", "Type the revisions as git log takes them", "main..feature ^hotfix"
		field, hint := "Raw git revisions", "Anything git log accepts before the \"--\". Author, dates and paths still apply."
		if a.jjMode() {
			label, tip, example = "Advanced: jj revset", "Type the changes as jj log -r takes them", "mine() & ~empty()"
			field, hint = "jj revset", "Anything jj log -r accepts. Author, dates and paths still apply."
		}
		open := func() bool { return a.filterRawOpen || rawRevisions(draft) }
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.Start)).Children(func() {
			toggle := navButtonBase().Label(tr(label)).Tooltip(tr(tip))
			toggle.Style(s.Padding(2, 0), s.Align(s.Center), s.Gap(6),
				s.Hover(s.TextColor(s.Palette.Text)))
			toggle.Children(func() {
				ui.DynamicOn(live(open), func(shown bool) {
					if shown {
						ui.Icon(chevronDownIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					} else {
						ui.Icon(chevronRightIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					}
				})
				ui.Text(tr(label)).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
			})
			toggle.OnClick(handler(func() { a.filterRawOpen = !open() }))
		})
		ui.Show(live(open), func() {
			input := searchField(bind(&draft.Raw)).Placeholder(tr(example))
			recordedField(input.Element).Label(tr(field))
			ui.Text(tr(hint)).
				Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		})
	})
}

// commitFilterCompareSentence says what the branch and base drafts ask for,
// with the names as typed. It is empty while no base narrows the branch.
func (a *app) commitFilterCompareSentence(draft *repository.CommitFilter) string {
	branch, base := strings.TrimSpace(draft.Branch), strings.Join(strings.Fields(draft.Base), " ")
	if rawRevisions(draft) {
		return tr("The raw revisions below decide which commits are read")
	}
	if base == "" {
		return ""
	}
	bases := strings.Fields(base)
	named := strings.Join(bases, ", ")
	if len(bases) > 1 {
		named = strings.Join(bases[:len(bases)-1], ", ") + " " + tr("and") + " " + bases[len(bases)-1]
	}
	if draft.Symmetric && len(bases) == 1 {
		if branch == "" {
			branch = "HEAD"
		}
		return trf("Commits that are on only one of %s and %s", branch, base)
	}
	if branch == "" {
		return trf("Commits of every branch that %s does not have", named)
	}
	return trf("Commits on %s that %s does not have", branch, named)
}
