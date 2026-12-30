package app

import (
	"strconv"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/workbench"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// wbFilters is what the filter dialog narrows the Workbench to, beyond the
// words of the search. Each field is "" for no narrowing. Layout is how the
// result is listed and narrows nothing.
type wbFilters struct {
	layout   string // "", "worktrees" or "branches"
	changes  string // "", "changed" or "clean"
	checkout string // "", "out" or "not"
	upstream string // "", "has", "local" or "gone"
	sync     string // "", "unpushed", "unpulled" or "insync"
	age      string // "", "7", "30" or "old"
}

// filterDraft is the dialog's choices before they are applied: the filters
// and the repository the result is limited to.
type wbFilterDraft struct {
	wbFilters
	repo string
	// repoText is what the repository field holds: a path typed or chosen.
	repoText string
}

// active says that a filter narrows the rows.
func (f wbFilters) active() bool { return f.count() > 0 }

// count is how many fields narrow the rows.
func (f wbFilters) count() (n int) {
	for _, v := range []string{f.changes, f.checkout, f.upstream, f.sync, f.age} {
		if v != "" {
			n++
		}
	}
	return n
}

func (f wbFilters) filter(repoID string, now int64) workbench.Filter {
	out := workbench.Filter{RepoID: repoID, Now: now}
	switch f.changes {
	case "changed":
		out.DirtyOnly = true
	case "clean":
		out.CleanOnly = true
	}
	switch f.checkout {
	case "out":
		out.Checkout = workbench.CheckedOut
	case "not":
		out.Checkout = workbench.NoWorktree
	}
	switch f.upstream {
	case "has":
		out.Upstream = workbench.HasUpstream
	case "local":
		out.Upstream = workbench.LocalOnly
	case "gone":
		out.Upstream = workbench.UpstreamGone
	}
	switch f.sync {
	case "unpushed":
		out.Sync = workbench.Unpushed
	case "unpulled":
		out.Sync = workbench.Unpulled
	case "insync":
		out.Sync = workbench.InSync
	}
	switch f.age {
	case "7":
		out.Age = workbench.Within7Days
	case "30":
		out.Age = workbench.Within30Days
	case "old":
		out.Age = workbench.Older90Days
	}
	return out
}

// view is the list the layout names: zero for the tree.
func (f wbFilters) view() uint8 {
	switch f.layout {
	case "worktrees":
		return wbWorktree
	case "branches":
		return wbBranch
	}
	return 0
}

// openWorkbenchFilter shows the dialog with the filters now in force.
func (a *app) openWorkbenchFilter(w *workbenchState) {
	w.filterDraft = wbFilterDraft{wbFilters: w.mem.flt, repo: w.mem.repoScope}
	if r, ok := w.repoAt(w.mem.repoScope); ok {
		w.filterDraft.repoText = r.Path
	}
	w.filterOpen = true
}

func (a *app) closeWorkbenchFilter(w *workbenchState) { w.filterOpen = false }

// applyWorkbenchFilter puts the dialog's choices to work and closes it.
func (a *app) applyWorkbenchFilter(w *workbenchState) {
	w.mem.flt, w.mem.repoScope = w.filterDraft.wbFilters, w.resolveRepoText(w.filterDraft.repoText)
	w.mem.view = w.mem.flt.view()
	w.filterOpen = false
	w.search()
	if w.sel >= 0 {
		w.list.ScrollIntoView(w.sel)
	}
}

// workbenchFilterButton sits beside the search field: it opens the dialog and
// says how many filters are narrowing the rows.
func (a *app) workbenchFilterButton(w *workbenchState) {
	// Whatever narrows or reshapes the list counts: a filter field, the way it is
	// listed, and a repository it is limited to.
	active := func() int {
		n := w.mem.flt.count()
		if w.mem.flt.layout != "" {
			n++
		}
		if w.mem.repoScope != "" {
			n++
		}
		return n
	}
	on := liveBool(func() bool { return active() > 0 })
	// With a filter set the whole button is tinted, as the batch toggle is while on.
	button := wbControl("Filter", func() { a.openWorkbenchFilter(w) }).Style(s.Height(iconButtonHeight), s.Padding(0, 10), s.BorderWidth(1),
		restyled(func(t *ui.Theme) s.Attr {
			if on() {
				return s.Of(s.Background(t.Accent.Alpha(0.28)), s.TextColor(t.Accent), s.BorderColor(t.Accent),
					s.Hover(s.Background(t.Accent.Alpha(0.38))))
			}
			return s.Of(s.BorderColor(t.Border.Alpha(.7)))
		}))
	button.Tooltip(tr("Filter repositories, worktrees and branches"))
	button.Children(func() {
		ui.Icon(filterIcon).Style(s.FontSize(15), s.Dynamic(func() s.Attr {
			if on() {
				return s.TextColor(s.Palette.Accent)
			}
			return s.Of()
		}))
		ui.Text(tr("Filter")).Style(smallText(1))
		ui.Show(live(func() bool { return active() > 0 }), func() {
			ui.Text(live(func() string { return strconv.Itoa(active()) })).Style(smallText(2), cornerRadius(8), s.Padding(1, 6),
				onBackground(), s.TextColor(s.Palette.AccentText))
		})
	})
}

// workbenchFilterModal is the dialog of fields; its choices apply together.
func (a *app) workbenchFilterModal(w *workbenchState) {
	close := func() { a.closeWorkbenchFilter(w) }
	a.actionDialog(func() bool { return w.filterOpen }, 560, "Filter Workbench", close, func(_, _ ui.Element) {
		a.dialogHeader(filterIcon, tr("Filter Workbench"), func() string {
			return tr("Narrow repositories, worktrees and branches by their state.")
		}, "Close filter", close)
		ui.Divider()
		d := &w.filterDraft
		ui.ScrollView().Style(s.MaxHeight(520), s.Width(s.Fill), s.Shrink(1)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(16), s.Padding(0, 6, 0, 0)).Children(func() {
				filterField(folderIcon, "Repository", func() { a.workbenchRepoCombo(w, d) })
				filterField(worktreesIcon, "List as", func() {
					filterChoice(&d.layout, "How the result is listed", [][2]string{
						{"", "Any"}, {"worktrees", "Worktrees only"}, {"branches", "Branches only"},
					})
				})
				filterField(editIcon, "Changes", func() {
					filterChoice(&d.changes, "Uncommitted changes", [][2]string{
						{"", "Any"}, {"changed", "Has uncommitted changes"}, {"clean", "No uncommitted changes"},
					})
				})
				filterField(branchIcon, "Checked out", func() {
					filterChoice(&d.checkout, "Checked out in a worktree", [][2]string{
						{"", "Any"}, {"out", "Checked out"}, {"not", "Not checked out"},
					})
				})
				filterField(remotesIcon, "Upstream", func() {
					filterChoice(&d.upstream, "Remote branch", [][2]string{
						{"", "Any"}, {"has", "Has an upstream"}, {"local", "Local only"}, {"gone", "Upstream deleted"},
					})
				})
				filterField(arrowUpIcon, "Against upstream", func() {
					filterChoice(&d.sync, "Commits against the upstream", [][2]string{
						{"", "Any"}, {"unpushed", "Has commits to push"}, {"unpulled", "Has commits to pull"}, {"insync", "In sync"},
					})
				})
				filterField(historyIcon, "Last commit", func() {
					filterChoice(&d.age, "Time of the last commit", [][2]string{
						{"", "Any time"}, {"7", "In the last 7 days"}, {"30", "In the last 30 days"}, {"old", "More than 90 days ago"},
					})
				})
			})
		})
		ui.Divider()
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			// Clearing empties the choices; Apply is what puts them to work.
			dialogSecondaryButton(tr("Clear filters")).Tooltip(tr("Show everything again")).OnClick(handler(func() {
				w.filterDraft = wbFilterDraft{}
			}))
			ui.Box().Style(s.Grow(1))
			dialogSecondaryButton(tr("Cancel")).OnClick(handler(close))
			navPrimaryButton(tr("Apply")).OnClick(handler(func() { a.applyWorkbenchFilter(w) }))
		})
	})
}

// repoMatches lists the repositories whose name, nickname or full path holds
// every word of text, ignoring case.
func (w *workbenchState) repoMatches(text string) []*workbench.Repo {
	words := strings.Fields(strings.ToLower(text))
	var out []*workbench.Repo
	for i := range w.repos {
		r := &w.repos[i]
		if !w.inGroup(r.Path) {
			continue
		}
		if member, ok := w.groupPaths[r.Path]; ok && member.Name != "" {
			copy := *r
			copy.Name = member.Name
			r = &copy
		}
		hay := strings.ToLower(r.DisplayName() + "\x00" + r.Nick + "\x00" + r.Path)
		ok := true
		for _, word := range words {
			if !strings.Contains(hay, word) {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, r)
		}
	}
	return out
}

// resolveRepoText is the repository the field names: the one whose path it
// is, or the only one it matches. Empty, or ambiguous, means every repository.
func (w *workbenchState) resolveRepoText(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	for i := range w.repos {
		if w.repos[i].Path == text && w.inGroup(text) {
			return w.repos[i].ID
		}
	}
	if found := w.repoMatches(text); len(found) == 1 {
		return found[0].ID
	}
	return ""
}

// workbenchRepoCombo is a field to type in and a list to choose from at once:
// typing narrows the list by name, nickname or path, and every choice shows its
// whole path.
func (a *app) workbenchRepoCombo(w *workbenchState, d *wbFilterDraft) {
	combo := ui.ComboboxBase(bind(&d.repoText))
	combo.Input.Placeholder(tr("Every repository: type a name, nickname or path"))
	rounded := themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })
	recordedInput(sunken(combo.Input.Element)).Label(tr("Repository")).Style(s.Width(s.Fill), s.MinWidth(0),
		s.Padding(7, 10), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), rounded)
	window := ui.Current()
	combo.Popup(func(panel ui.Element) {
		panel.Style(s.Padding(4), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), rounded)
		filterPopupList(ui.Untrack(window.Theme), func() {
			ui.DynamicOn(live(func() string {
				// Only what the user typed narrows the list, not the path a choice put there.
				text := ""
				if combo.Filtering() {
					text = combo.Filter()
				}
				var paths []string
				for _, r := range w.repoMatches(text) {
					paths = append(paths, r.Path)
				}
				return strings.Join(paths, "\x00")
			}), func(paths string) {
				if paths == "" {
					return
				}
				for _, path := range strings.Split(paths, "\x00") {
					i := w.repoIndexByPath(path)
					if i < 0 {
						continue
					}
					r := &w.repos[i]
					combo.Item(path).Style(s.Padding(6, 10), s.Checked(s.Background(s.Palette.SurfaceHover))).Children(func() {
						ui.Column().Style(s.Gap(1), s.MinWidth(0)).Children(func() {
							title := r.DisplayName()
							if r.Nick != "" {
								title += "  ·  " + r.Nick
							}
							ui.Text(title).Style(s.SingleLine(true), s.FontWeight(s.Semibold))
							ui.Text(path).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).Tooltip(path)
						})
					})
				}
			})
			comboEmpty(combo, tr("No repository matches"))
		})
	})
}
