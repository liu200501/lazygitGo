package app

import (
	"strconv"
	"time"
	"unsafe"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// historyFoldCache holds what History needs to group its loaded commits by
// local date: the rows still shown (a folded day keeps its heading commit and
// hides the rest), how many commits each day has, and the heading commit of
// each day. It is rebuilt when the commit page or a fold changes.
type historyFoldCache struct {
	ok         bool
	src        *repository.Commit
	srcLen     int
	firstHash  string
	lastHash   string
	rev        uint64
	generation uint64
	shown      []repository.Commit
	dayCount   map[string]int
	firstByDay map[string]string
}

// historyRowGroup is what a commit row's day heading depends on.
type historyRowGroup struct {
	day       string
	startsDay bool
	folded    bool
	count     int
}

// historyCommitDay is the local calendar day a commit belongs to.
func historyCommitDay(commit repository.Commit) string {
	return time.Unix(commit.UnixTimestamp, 0).In(time.Local).Format("2006-01-02")
}

// historyCommitIdentity names a commit row's place in a day without depending
// on its index, which folding changes.
func historyCommitIdentity(commit repository.Commit) string {
	return commit.Hash + "\x00" + strconv.FormatInt(commit.UnixTimestamp, 10)
}

// historyDayLabel names a day heading, using the words the Overview already
// uses for the two most recent days.
func historyDayLabel(unix int64) string {
	day := time.Unix(unix, 0).In(time.Local)
	now := time.Now().In(time.Local)
	sameDate := func(a, b time.Time) bool {
		y1, m1, d1 := a.Date()
		y2, m2, d2 := b.Date()
		return y1 == y2 && m1 == m2 && d1 == d2
	}
	date := day.Format("2006-01-02")
	switch {
	case sameDate(day, now):
		return tr("Today") + " · " + date
	case sameDate(day, now.AddDate(0, 0, -1)):
		return tr("Yesterday") + " · " + date
	default:
		return date
	}
}

// historyBaseCommits are the commits History would show before any day is
// folded: its filter's matches when narrowed, otherwise the loaded history.
func (a *app) historyBaseCommits() []repository.Commit {
	if a.historyFilter.narrows() {
		return a.historyFilter.matches
	}
	return a.snapshot.Commits
}

// historyFoldedCommits returns the rows History shows after folding: every
// day keeps its first commit as its clickable heading, and only unfolded days
// keep the rest of their commits.
func (a *app) historyFoldedCommits(base []repository.Commit) []repository.Commit {
	cache := &a.historyFoldCache
	src := unsafe.SliceData(base)
	firstHash, lastHash := "", ""
	if len(base) > 0 {
		firstHash, lastHash = base[0].Hash, base[len(base)-1].Hash
	}
	if cache.ok && cache.src == src && cache.srcLen == len(base) &&
		cache.firstHash == firstHash && cache.lastHash == lastHash &&
		cache.rev == a.historyFoldRev && cache.generation == a.generation {
		return cache.shown
	}

	counts := make(map[string]int)
	firsts := make(map[string]string)
	folded := len(a.historyFoldedDays) > 0
	shown := base
	if folded {
		shown = make([]repository.Commit, 0, len(base))
	}
	for i := range base {
		commit := base[i]
		day := historyCommitDay(commit)
		counts[day]++
		id := historyCommitIdentity(commit)
		if _, seen := firsts[day]; !seen {
			firsts[day] = id
			if folded {
				shown = append(shown, commit)
			}
			continue
		}
		if folded && !a.historyFoldedDays[day] {
			shown = append(shown, commit)
		}
	}
	if !folded {
		shown = base
	}
	*cache = historyFoldCache{
		ok: true, src: src, srcLen: len(base), firstHash: firstHash, lastHash: lastHash,
		rev: a.historyFoldRev, generation: a.generation,
		shown: shown, dayCount: counts, firstByDay: firsts,
	}
	return shown
}

// historyRowGroupFor says whether commit opens its day's heading, whether
// that day is folded, and how many commits the day has.
func (a *app) historyRowGroupFor(commit repository.Commit) historyRowGroup {
	a.historyFoldedCommits(a.historyBaseCommits())
	day := historyCommitDay(commit)
	cache := &a.historyFoldCache
	starts := cache.ok && cache.firstByDay[day] == historyCommitIdentity(commit)
	return historyRowGroup{
		day:       day,
		startsDay: starts,
		folded:    starts && a.historyFoldedDays[day],
		count:     cache.dayCount[day],
	}
}

// toggleHistoryDay folds or unfolds one date group, choosing its heading so
// the commit details never point at a hidden row.
func (a *app) toggleHistoryDay(day, headingHash string) {
	if day == "" {
		return
	}
	if a.historyFoldedDays == nil {
		a.historyFoldedDays = make(map[string]bool)
	}
	a.historyFoldedDays[day] = !a.historyFoldedDays[day]
	a.historyFoldRev++
	if a.workspaceTab != sectionHistory {
		return
	}
	commits := a.visibleCommits()
	index := selectedCommitIndex(commits, headingHash)
	if commitHashAt(commits, index) != headingHash {
		return
	}
	a.commitList.Choose(index)
}

// clearHistoryFolds unfolds every day, as a changed filter does so no match
// stays hidden by a fold from the previous list.
func (a *app) clearHistoryFolds() {
	if len(a.historyFoldedDays) == 0 {
		return
	}
	a.historyFoldedDays = nil
	a.historyFoldRev++
}

// revealHistoryDayForHash unfolds the day of hash when it is among History's
// loaded commits, so a jump to that commit lands on a row that is shown.
func (a *app) revealHistoryDayForHash(hash string) bool {
	if hash == "" || len(a.historyFoldedDays) == 0 {
		return false
	}
	base := a.historyBaseCommits()
	if len(a.historyFoldedDays) == 0 {
		return false
	}
	for i := range base {
		if base[i].Hash != hash {
			continue
		}
		day := historyCommitDay(base[i])
		if !a.historyFoldedDays[day] {
			return false
		}
		delete(a.historyFoldedDays, day)
		a.historyFoldRev++
		return true
	}
	return false
}

// historyDayHeader draws a day's clickable heading above its first commit.
func (a *app) historyDayHeader(group historyRowGroup, commit repository.Commit) {
	arrow, action := chevronDownIcon, "Collapse %s"
	if group.folded {
		arrow, action = chevronRightIcon, "Expand %s"
	}
	label := historyDayLabel(commit.UnixTimestamp)
	tip := trf(action, label)
	header := ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Height(32), s.Gap(6), s.Align(s.Center), s.NoShrink(true),
		restyled(func(t *ui.Theme) s.Attr {
			return s.Of(s.Padding(0, 8+scrollbarGutter(t), 0, 8), s.Background(t.Accent.Alpha(0.10)), s.Radius(t.Radius))
		}))
	header.Label(label).Tooltip(tip).OnClick(handler(func() {
		a.toggleHistoryDay(group.day, commit.Hash)
	})).Children(func() {
		ui.Icon(arrow).Style(s.FontSize(12), s.TextColor(s.Palette.Accent), s.NoShrink(true))
		ui.Text(label).Style(s.FontWeight(s.Bold), smallText(2), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
		ui.Badge(strconv.Itoa(group.count))
	})
}
