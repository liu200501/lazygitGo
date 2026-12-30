package app

import (
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/workbench"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The Workbench list is a table: one header, and every row (repository,
// worktree or branch) lays its cells out under it. The first column is the
// row's name; the rest are the columns below, dropped from the least useful
// when the list is narrow.

type wbColumn struct {
	id, title string
	width     float32
	// number columns sort largest first.
	number bool
}

var wbColumns = []wbColumn{
	{id: "branch", title: "Branch", width: 150},
	{id: "type", title: "Type", width: 118},
	{id: "status", title: "Status", width: 104},
	{id: "changes", title: "Changes", width: 76, number: true},
	{id: "updown", title: "Upstream", width: 92},
	{id: "wt", title: "Worktrees", width: 84, number: true},
	{id: "br", title: "Branches", width: 84, number: true},
	{id: "last", title: "Last commit", width: 84, number: true},
}

// wbColumnPriority is the order columns earn room in. Status and the last
// commit are always shown.
var wbColumnPriority = []string{"status", "last", "changes", "updown", "branch", "type", "wt", "br"}

const (
	wbColumnGap = 10
	// wbNameReserve is the width kept for the name column and the row's padding.
	wbNameReserve = 330
	wbSplitMin    = 1080
)

func wbColumnOf(id string) wbColumn {
	for _, c := range wbColumns {
		if c.id == id {
			return c
		}
	}
	return wbColumn{}
}

// colShown says whether the column fits the list at a window this wide.
func (w *workbenchState) colShown(id string, window float32) bool {
	avail := window
	if window >= wbSplitMin && w.currentKey().kind != 0 {
		avail = window * w.mem.listPercent / 100
	}
	if w.listSize != nil {
		// The measure only counts under the divider and window it was made for.
		if measured := w.listSize.Get().Width; measured > 0 && w.measuredAt == (wbMeasure{w.mem.listPercent, window}) {
			avail = measured
		}
	}
	// A tree's children sit in by an indent, which the name column gives up: the
	// columns are chosen for the deepest row, or its cells would overflow the
	// right edge and stand off the heading.
	reserve := float32(wbNameReserve)
	if w.mem.view == 0 {
		reserve += wbChildIndent
	}
	budget := avail - reserve
	for n, candidate := range wbColumnPriority {
		c := wbColumnOf(candidate)
		cost := c.width + wbColumnGap
		fits := budget >= cost || n < 2
		if candidate == id {
			return fits
		}
		if !fits {
			// A column that does not fit shuts out the ones after it.
			return false
		}
		budget -= cost
	}
	return false
}

// toggleSort follows a click on a column heading: first the natural order,
// then the reverse, then the search's own order again.
func (w *workbenchState) toggleSort(id string) {
	number := wbColumnOf(id).number
	switch {
	case w.mem.sortBy != id:
		w.mem.sortBy, w.mem.sortDesc = id, number
	case w.mem.sortDesc == number:
		w.mem.sortDesc = !number
	default:
		w.mem.sortBy, w.mem.sortDesc = "", false
	}
	w.search()
}

// ---- Status summary --------------------------------------------------------

// wbSummary is the one word a row's Status column says, worst news first.
type wbSummary struct {
	id         string
	rank       int
	stale      bool
	refreshing bool
	failure    string
}

func wbSummarize(wt *workbench.Worktree, hasTree bool, ahead, behind int32, now int64) wbSummary {
	out := wbSummary{}
	if hasTree && wt != nil {
		out.refreshing = wt.Status.Refreshing
		state := wt.Status.State(now, workbenchTTL)
		out.stale = state == workbench.StateStale
		switch {
		case wt.Missing:
			out.id, out.rank = "Missing", 8
			return out
		case state == workbench.StateFailed || state == workbench.StateTimedOut:
			out.id, out.rank, out.failure = "Error", 7, wt.Status.Err
			if state == workbench.StateTimedOut {
				out.failure = tr("Timed out")
			}
			return out
		case state == workbench.StateUnknown:
			out.id, out.rank = "Unknown", 2
			return out
		case wt.Status.Conflicts > 0:
			out.id, out.rank = "Conflicts", 6
			return out
		case wt.Status.Dirty() > 0:
			out.id, out.rank = "Changed", 5
			return out
		}
	}
	switch {
	case behind > 0:
		out.id, out.rank = "Behind", 4
	case ahead > 0:
		out.id, out.rank = "Ahead", 3
	case hasTree:
		out.id, out.rank = "Clean", 1
	}
	return out
}

func wbSummaryInk(id string) s.Color {
	switch id {
	case "Missing", "Error", "Conflicts":
		return s.Palette.Danger
	case "Changed":
		// Uncommitted changes are the accent; amber is for behind, as everywhere.
		return s.Palette.Accent
	case "Behind":
		return s.Palette.Warning
	case "Ahead":
		return s.Palette.Success
	case "Clean":
		return s.Palette.Success
	}
	return s.Palette.TextMuted
}

func wbAheadBehind(wt *workbench.Worktree, b *workbench.Branch) (ahead, behind int32) {
	if b != nil {
		return b.Ahead, b.Behind
	}
	if wt != nil {
		return wt.Status.Ahead, wt.Status.Behind
	}
	return 0, 0
}

// ---- Sorting ---------------------------------------------------------------

type wbValue struct {
	s string
	n int64
	// none says the row has nothing in this column: it sorts last whichever
	// way the column runs.
	none bool
}

// wbLess orders two values, the empty ones always last.
func wbLess(a, b wbValue, desc bool) bool {
	if a.none != b.none {
		return b.none
	}
	if desc {
		return wbCompare(a, b) > 0
	}
	return wbCompare(a, b) < 0
}

func wbCompare(a, b wbValue) int {
	if a.s != b.s {
		return strings.Compare(a.s, b.s)
	}
	switch {
	case a.n < b.n:
		return -1
	case a.n > b.n:
		return 1
	}
	return 0
}

// wbHasUpstream says whether the row's branch follows a remote one.
func wbHasUpstream(r *workbench.Repo, wt *workbench.Worktree, b *workbench.Branch) bool {
	if b != nil {
		return b.Upstream != "" && !b.Gone
	}
	if wt == nil || wt.Branch == "" {
		return false
	}
	for i := range r.Branches {
		if r.Branches[i].Name == wt.Branch {
			return r.Branches[i].Upstream != "" && !r.Branches[i].Gone
		}
	}
	return false
}

// wbMainWorktree is the folder a repository's own row speaks for.
func wbMainWorktree(r *workbench.Repo) *workbench.Worktree {
	for i := range r.Worktrees {
		if r.Worktrees[i].Main || len(r.Worktrees) == 1 {
			return &r.Worktrees[i]
		}
	}
	return nil
}

// wbColumnValue is what a row is sorted by under a column. wt is the worktree
// the row shows (a repository's own folder, or the one a branch has out), b the
// branch of a branch row.
func wbColumnValue(col string, kind uint8, r *workbench.Repo, wt *workbench.Worktree, b *workbench.Branch, now int64) wbValue {
	switch col {
	case "name":
		switch kind {
		case wbWorktree:
			return wbValue{s: strings.ToLower(wt.Name())}
		case wbBranch:
			return wbValue{s: strings.ToLower(b.Name)}
		}
		return wbValue{s: strings.ToLower(r.DisplayName())}
	case "branch":
		if kind == wbBranch {
			return wbValue{s: strings.ToLower(b.Upstream)}
		}
		if wt != nil {
			return wbValue{s: strings.ToLower(wt.Branch)}
		}
	case "type":
		switch {
		case kind == wbRepo:
			return wbValue{}
		case wt == nil:
			return wbValue{n: 3}
		case wt.Main:
			return wbValue{n: 1}
		}
		return wbValue{n: 2}
	case "status":
		ahead, behind := wbAheadBehind(wt, b)
		return wbValue{n: int64(wbSummarize(wt, wt != nil, ahead, behind, now).rank)}
	case "changes":
		if wt != nil && wt.Status.At != 0 {
			return wbValue{n: int64(wt.Status.Dirty())}
		}
		return wbValue{n: -1}
	case "updown":
		ahead, behind := wbAheadBehind(wt, b)
		if !wbHasUpstream(r, wt, b) {
			return wbValue{none: true}
		}
		return wbValue{n: int64(ahead + behind)}
	case "wt":
		if kind == wbRepo {
			return wbValue{n: int64(linkedWorktrees(r))}
		}
	case "br":
		if kind == wbRepo {
			return wbValue{n: int64(len(r.Branches))}
		}
	case "last":
		switch {
		case kind == wbBranch:
			return wbValue{n: b.Commit}
		case wt != nil:
			return wbValue{n: wt.Commit}
		}
	}
	return wbValue{}
}

// sortResults puts the search's worktrees, branches and repositories in the
// order of the chosen column. Without one the search's own ranking stays.
func (w *workbenchState) sortResults() {
	col := w.mem.sortBy
	if w.index == nil {
		return
	}
	// Whatever the order, a repository's current branch (the one its own folder
	// has checked out) comes first among its branches.
	defer func() {
		if len(w.results.Branches) > 1 {
			sort.SliceStable(w.results.Branches, func(i, j int) bool {
				current := func(pos int32) bool {
					wt := w.index.BranchWorktree(pos)
					return wt != nil && wt.Main
				}
				return current(w.results.Branches[i]) && !current(w.results.Branches[j])
			})
		}
	}()
	if col == "" {
		return
	}
	now := time.Now().Unix()
	less := func(a, b wbValue) bool {
		return wbLess(a, b, w.mem.sortDesc)
	}
	sort.SliceStable(w.results.Worktrees, func(i, j int) bool {
		ri, wi := w.index.Worktree(w.results.Worktrees[i])
		rj, wj := w.index.Worktree(w.results.Worktrees[j])
		return less(wbColumnValue(col, wbWorktree, ri, wi, nil, now), wbColumnValue(col, wbWorktree, rj, wj, nil, now))
	})
	sort.SliceStable(w.results.Branches, func(i, j int) bool {
		ri, bi := w.index.Branch(w.results.Branches[i])
		rj, bj := w.index.Branch(w.results.Branches[j])
		return less(wbColumnValue(col, wbBranch, ri, w.index.BranchWorktree(w.results.Branches[i]), bi, now),
			wbColumnValue(col, wbBranch, rj, w.index.BranchWorktree(w.results.Branches[j]), bj, now))
	})
	w.sortRepoPositions(w.results.Repos)
}

// sortRepoPositions orders repositories, given by their index position, by the
// chosen column.
func (w *workbenchState) sortRepoPositions(list []int32) {
	col := w.mem.sortBy
	if col == "" || w.index == nil {
		return
	}
	now := time.Now().Unix()
	sort.SliceStable(list, func(i, j int) bool {
		ri, rj := w.index.RepoAt(list[i]), w.index.RepoAt(list[j])
		a := wbColumnValue(col, wbRepo, ri, wbMainWorktree(ri), nil, now)
		b := wbColumnValue(col, wbRepo, rj, wbMainWorktree(rj), nil, now)
		return wbLess(a, b, w.mem.sortDesc)
	})
}

// ---- Header ----------------------------------------------------------------

func (a *app) workbenchTableHeader(w *workbenchState) {
	size := ui.Current().Size()
	width := func() float32 { return size.Get().Width }
	heading := func(id string, grow bool, leading float32) {
		column := wbColumnOf(id)
		title := "Name"
		if id != "name" {
			title = column.title
		}
		sortMark := func() {
			ui.Show(live(func() bool { return w.mem.sortBy == id }), func() {
				ui.Icon(live(func() *ui.SVG {
					if w.mem.sortDesc {
						return arrowDownIcon
					}
					return arrowUpIcon
				})).Style(s.FontSize(12), s.TextColor(s.Palette.Accent))
			})
		}
		row := ui.Row().Label(tr(title)).Tooltip(tr("Sort by this column")).
			Style(s.Align(s.Center), s.Gap(4), s.MinWidth(0), s.Padding(3, 4), cornerRadius(4),
				s.Hover(s.Background(s.Palette.SurfaceHover))).
			OnClick(handler(func() { w.toggleSort(id) }))
		if grow {
			row.Style(s.Grow(1))
		} else {
			row.Style(s.Width(column.width), s.NoShrink(true))
		}
		row.Children(func() {
			if leading > 0 {
				// The name starts where a repository's name does, after its icon.
				ui.Box().Style(s.Width(leading), s.Height(1), s.NoShrink(true))
			}
			ui.Text(tr(title)).Style(s.SingleLine(true), smallText(2), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
			sortMark()
		})
	}
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(2, 12, 2, 12)).Children(func() {
			ui.Box().Style(s.Width(3), s.NoShrink(true))
			// The first column is the one that chooses several repositories: its
			// switch is here, and the checkboxes it opens are below it.
			ui.Box().Style(s.Width(wbPickColumn), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				// Selecting: the box checks all or none. Otherwise: the switch into it.
				ui.Show(live(func() bool { return w.multi }), func() {
					ui.Checkbox(bindFunc(w.allRepositoriesPicked, w.pickAll), "").Label(tr("Select all")).Tooltip(tr("Select all"))
				}, func() {
					// A special case: in a table's header this switch is a bare glyph,
					// with none of the frame or fill the app's icon buttons carry (the
					// classic themes' bevel included), which would sit as a box on the
					// header line and out of tune with the column titles beside it.
					bareIconButton("Select multiple repositories", "Show or hide repository checkboxes", selectCommitsIcon,
						func() { a.setWorkbenchMulti(w, true) }).Style(s.Width(18), s.Height(20), s.Padding(1), s.TextColor(s.Palette.TextMuted))
				})
			})
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(wbColumnGap), s.Align(s.Center), themed(func(t *ui.Theme) s.Attr {
				return s.Padding(0, 14+scrollbarGutter(t), 0, 10)
			})).Children(func() {
				// The name starts where a repository's name does: after its chevron
				// and icon in the tree, after the icon alone in a flat list.
				ui.DynamicOn(live(func() bool { return w.mem.view == 0 }), func(tree bool) {
					if tree {
						heading("name", true, 63)
					} else {
						heading("name", true, 26)
					}
				})
				for _, column := range wbColumns {
					id := column.id
					ui.Show(func() bool { return w.colShown(id, width()) }, func() { heading(id, false, 0) })
				}
			})
		})
		wbRule()
	})
}

// ---- Cells -----------------------------------------------------------------

func (a *app) workbenchCells(w *workbenchState, key workbenchKey, d wbInfo, width func() float32) {
	now := time.Now().Unix()
	wt := d.wt
	ahead, behind := wt.Status.Ahead, wt.Status.Behind
	if d.isBranch {
		ahead, behind = d.ahead, d.behind
	}
	selected := live(func() bool { return w.currentKey() == key })
	// ink is a text colour that gives way to the accent's ink on the chosen row.
	ink := func(normal s.Color, strength float32) s.Attr {
		return s.Dynamic(func() s.Attr {
			if selected() {
				return s.TextColor(s.Palette.AccentText.Alpha(strength))
			}
			return s.TextColor(normal)
		})
	}
	cell := func(id string, body func()) {
		column := wbColumnOf(id)
		ui.Show(func() bool { return w.colShown(id, width()) }, func() {
			row := ui.Row().Style(s.Width(column.width), s.NoShrink(true), s.MinWidth(0), s.Align(s.Center))
			row.Children(body)
		})
	}
	muted := func(text string) {
		ui.Text(text).Style(s.SingleLine(true), smallText(1), ink(s.Palette.TextMuted.Alpha(.6), .6))
	}

	cell("branch", func() {
		switch {
		case key.kind == wbBranch:
			colour := s.Palette.TextMuted
			if d.hasUpstream {
				colour = s.Palette.Text
			}
			ui.Text(d.upstream).Style(s.SingleLine(true), smallText(1), s.MinWidth(0), ink(colour, 1)).TooltipTruncated()
		case d.branch != "":
			ui.Icon(branchIcon).Style(s.FontSize(14), s.NoShrink(true), ink(s.Palette.TextMuted, .85))
			ui.Text(d.branch).Style(s.SingleLine(true), smallText(1), s.MinWidth(0)).TooltipTruncated()
		}
	})
	cell("type", func() {
		var text string
		switch {
		case key.kind == wbRepo:
			return
		case d.hasTree:
			text = workbenchCheckoutLabel(d.wt)
		default:
			text = tr("Branch only")
		}
		ui.Text(text).Style(s.SingleLine(true), smallText(1), s.MinWidth(0), ink(s.Palette.TextMuted, .85)).TooltipTruncated()
	})
	cell("status", func() {
		sum := wbSummarize(&wt, d.hasTree, ahead, behind, now)
		if sum.id == "" {
			return
		}
		tone := wbSummaryInk(sum.id)
		label := tr(sum.id)
		if sum.id == "Conflicts" {
			label += " " + strconv.Itoa(int(wt.Status.Conflicts))
		}
		if sum.stale {
			label += " ◷"
			tone = tone.Alpha(.65)
		}
		if sum.refreshing {
			label += " ↻"
		}
		chip := ui.Text(label).Style(s.SingleLine(true), s.MaxWidth(s.Percent(100)), wbInk(selected, tone), wbFill(selected, tone),
			s.Padding(2, 8), cornerRadius(6), smallText(1))
		switch {
		case sum.failure != "":
			chip.Tooltip(sum.failure)
		case sum.stale:
			chip.Tooltip(tr("Stale"))
		}
	})
	cell("changes", func() {
		if !d.hasTree || wt.Status.At == 0 || wt.Missing || wt.Status.Dirty() == 0 {
			muted("–")
			return
		}
		tone := s.Palette.Accent
		if wt.Status.Conflicts > 0 {
			tone = s.Palette.Danger
		}
		ui.Text(strconv.Itoa(int(wt.Status.Dirty()))).Style(s.SingleLine(true), smallText(1), wbInk(selected, tone)).
			Tooltip(trf("%d tracked · %d untracked · %d conflicts", wt.Status.Changed, wt.Status.Untracked, wt.Status.Conflicts))
	})
	cell("updown", func() {
		known := d.hasUpstream
		if !d.isBranch {
			known = d.hasTree && wt.Branch != "" && !wt.Detached && ahead+behind > 0
		}
		if !known {
			muted("–")
			return
		}
		upstream := d.upstream
		if upstream == "" {
			upstream = tr("Upstream")
		}
		wbDivergenceOn(ahead, behind, trf("%d to push, %d to pull from %s", ahead, behind, upstream), selected)
	})
	count := func(n int) {
		if key.kind != wbRepo || n == 0 {
			muted("–")
			return
		}
		ui.Text(strconv.Itoa(n)).Style(smallText(1))
	}
	cell("wt", func() { count(d.trees) })
	cell("br", func() { count(d.branches) })
	cell("last", func() {
		if d.commit == 0 {
			muted("–")
			return
		}
		ui.Text(relTime(d.commit)).Style(smallText(1), ink(s.Palette.TextMuted, .85), s.SingleLine(true))
	})
}
