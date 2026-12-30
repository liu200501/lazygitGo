package app

import (
	"fmt"
	"math"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// commitDiffStatBlocks draws a commit row's change statistics, which arrive as
// they are read. selected says whether the row is highlighted; nil is never.
func (a *app) commitDiffStatBlocks(commit repository.Commit, selected func() bool) {
	if commit.IsInternalRecovery() {
		// These are topology/archival nodes, not ordinary user commits. In
		// particular, workspace metadata can contain the full index, worktree and
		// pinned objects; asking Git for its line totals can take seconds and
		// hundreds of megabytes. Keep the row explicit without entering the
		// progressive statistics queue.
		pillBadge(tr("Recovery"))
		return
	}
	a.whereCommitLinesShow(func() { a.commitLineBlocks(commit, selected) })
}

// whereCommitLinesShow makes the squares of a row unless Settings leaves them
// out, and as soon as it no longer does. A row without them asks for no counts.
func (a *app) whereCommitLinesShow(blocks func()) {
	ui.Show(live(func() bool { return !a.settings.HideCommitLines }), blocks)
}

func (a *app) commitLineBlocks(commit repository.Commit, selected func() bool) {
	a.wantCommitLineCounts(commit)
	type stat struct {
		added, deleted int
		ready, skipped bool
	}
	ui.DynamicOn(live(func() stat {
		added, deleted, ready := a.commitLineCounts(commit)
		return stat{added, deleted, ready, ready && a.commitStatsSkipped(commit)}
	}), func(found stat) {
		size := max(float32(6), ui.Untrack(func() float32 { return ui.Current().Theme().FontSize })/2)
		switch {
		case !found.ready:
			pendingDiffStatBlocks(commit.ShortHash, size)
		case found.skipped:
			skippedDiffStatBlocks(commit.ShortHash, size)
		default:
			commitDiffStatBlocksSized(commit.ShortHash, found.added, found.deleted, size, selected)
		}
	})
}

// skippedDiffStatBlocks is the six squares of a commit whose lines were not
// counted: all neutral, with a tooltip that says why, never a count of zero.
func skippedDiffStatBlocks(hash string, size float32) {
	label := trf("The lines of %s are not counted", hash)
	row := ui.Row().Label(label).Description(label).Style(diffStatRow)
	row.Children(func() {
		for i := 0; i < 6; i++ {
			diffStatBlock(size, s.Background(s.Palette.TextMuted.Alpha(0.35)))
		}
	})
	skippedLinesTooltip(row)
}

// skippedLinesTooltip says why a commit shows no line counts.
func skippedLinesTooltip(anchor ui.Element) {
	richTooltip(anchor, richTip{
		Title: tr("Lines not counted"),
		Body:  trf("This commit changes more than %d files, so its added and deleted lines are not counted.", repository.LargeCommitFileLimit),
	})
}

// commitFileDiffStat is the figure at the end of a commit's changed-file row:
// the lines it added and deleted, or, when the commit has too many files to
// count them, a dash that explains itself. A selected row is highlighted, so
// its count text is drawn strong.
func commitFileDiffStat(file repository.CommitFile, strong bool) {
	if !file.LinesSkipped {
		fileDiffStatCounts(file.Path, file.LinesAdded, file.LinesDeleted, strong)
		return
	}
	label := trf("The lines of %s are not counted", file.Path)
	dash := ui.Row().Label(label).Style(s.NoShrink(true), s.Align(s.Center))
	dash.Children(func() {
		ui.Text("—").Style(s.TextColor(s.Palette.TextMuted), smallText(1))
	})
	skippedLinesTooltip(dash)
}

// commitDiffStatBlocksSized is commitDiffStatBlocks with squares of the given
// size, for places where they are the main figure.
func commitDiffStatBlocksSized(hash string, added, deleted int, size float32, selected func() bool) {
	green := 0
	switch {
	case added > 0 && deleted > 0:
		green = min(5, max(1, int(math.Round(6*float64(added)/(float64(added)+float64(deleted))))))
	case added > 0:
		green = 6
	}
	label := trf("Diff statistics for %s: %d additions, %d deletions", hash, added, deleted)
	row := ui.Row().Label(label).Description(label).Style(diffStatRow)
	row.Children(func() {
		for i := 0; i < 6; i++ {
			color, deep, pale := s.Palette.Danger, "#8a0f1f", "#ffe1e1"
			if i < green {
				color, deep, pale = s.Palette.Success, "#1c7c3c", "#d6fbe0"
			}
			fill := s.Background(color)
			if added == 0 && deleted == 0 {
				fill = themed(func(t *ui.Theme) s.Attr {
					if selected != nil && selected() {
						return s.Background(t.AccentText.Alpha(0.55))
					}
					return s.Background(t.TextMuted.Alpha(0.35))
				})
			} else if selected != nil {
				// On a highlighted row the squares take a shade that stands out.
				fill = themed(func(t *ui.Theme) s.Attr {
					if !selected() {
						return s.Background(color)
					}
					// The deep shades on a light theme: pale ones read there as
					// empty boxes, and bright red on a blue highlight seems to
					// float above the green.
					if !t.Dark || lightHighlight(t) {
						return s.Background(s.Hex(deep))
					}
					return s.Background(s.Hex(pale))
				})
			}
			block := diffStatBlock(size, fill).Description(label)
			commitDiffStatTooltip(block, added, deleted)
		}
	})
	commitDiffStatTooltip(row, added, deleted)
}

func commitDiffStatTooltip(anchor ui.Element, added, deleted int) {
	ui.TooltipBase(anchor, "+"+groupedNumber(added)+" −"+groupedNumber(deleted), func(tip ui.Element) {
		tip.Style(s.Padding(6, 9), cornerRadius(5), s.Background(s.Palette.Surface), s.BorderWidth(1),
			s.BorderColor(s.Palette.Border), s.Shadow(s.BoxShadow{Y: 2, Blur: 8, Color: s.RGBA(0, 0, 0, 0.2)}),
			s.Margin(0, 0, 6, 0))
		tip.Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text("+"+groupedNumber(added)).Style(s.TextColor(s.Palette.Success), s.SingleLine(true))
				ui.Text("−"+groupedNumber(deleted)).Style(s.TextColor(s.Palette.Danger), s.SingleLine(true))
			})
		})
	})
}

// fileDiffStatCounts shows the exact number of added and deleted lines on a
// changed-file row as pure colored text. Zero counts stay visible so every row
// reports both sides of its change, including untracked and binary files whose
// loader has no textual line count. A selected row carries a highlight
// background, so its text is drawn strong (bold) in a shade that stands out
// from that background.
func fileDiffStatCounts(path string, added, deleted int, strong bool) {
	label := trf("Diff statistics for %s: %d additions, %d deletions", path, added, deleted)
	ui.Row().Label(label).Tooltip(label).Style(s.Gap(6), s.NoShrink(true), s.Align(s.Center)).Children(func() {
		additions := ui.Text(fmt.Sprintf("+%d", added)).Style(s.TextColor(s.Palette.Success), smallText(1))
		deletions := ui.Text(fmt.Sprintf("−%d", deleted)).Style(s.TextColor(s.Palette.Danger), smallText(1))
		if strong {
			additions.Style(s.FontWeight(s.Bold), onHighlight("#1c7c3c", "#d6fbe0"))
			deletions.Style(s.FontWeight(s.Bold), onHighlight("#8a0f1f", "#ffe1e1"))
		}
	})
}

// lightHighlight reports whether the theme's highlight is light: it takes
// dark text.
func lightHighlight(t *ui.Theme) bool {
	text := t.AccentText
	return int(text.R)+int(text.G)+int(text.B) < 384
}

// onHighlight colors text on a highlighted row. A theme whose highlight takes
// dark text has a light highlight, so it gets the deep shade, and the other
// way round.
func onHighlight(deep, pale string) s.Attr {
	return themed(func(t *ui.Theme) s.Attr {
		if lightHighlight(t) {
			return s.TextColor(s.Hex(deep))
		}
		return s.TextColor(s.Hex(pale))
	})
}

// pendingDiffStatBlocks runs a light along six blocks while the statistics are
// read. It animates by repainting itself.
func pendingDiffStatBlocks(hash string, size float32) {
	pendingDiffStatBlocksAfter(hash, size, 0)
}

// pendingDiffStatBlocksAfter is pendingDiffStatBlocks with a wait before the
// light: a read that ends within it shows none, which would only flicker.
func pendingDiffStatBlocksAfter(hash string, size float32, delay time.Duration) {
	const count = 6
	const step = 130 * time.Millisecond
	label := trf("Reading the diff statistics of %s", hash)
	began := time.Now()
	ui.Row().Label(label).Description(label).Style(diffStatRow).Children(func() {
		for i := 0; i < count; i++ {
			diffStatBlock(size, s.Attr{}).Draw(safeDraw(func(p *ui.Painter, r ui.Rect) {
				if wait := delay - p.Now().Sub(began); wait > 0 {
					p.RepaintAfter(wait)
					return
				}
				alpha := float32(0.25)
				switch int(p.Now().UnixMilli()/step.Milliseconds())%(count+2) - i {
				case 0:
					alpha = 1
				case 1:
					alpha = 0.6
				}
				p.Fill(r, p.Theme().TextMuted.Alpha(0.2+0.6*alpha), 1)
				p.RepaintAfter(step)
			}))
		}
	})
}

func diffStatBlock(size float32, color s.Attr) ui.Element {
	return ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(chromeRadius(1)), color)
}

var diffStatRow = s.Of(s.Gap(2), s.NoShrink(true), s.Align(s.Center))

// statusOnHighlight colors a file's status letter on a highlighted row: green
// for added, red for deleted or conflicted, amber for the rest, each in the deep
// or the pale shade the highlight calls for.
func statusOnHighlight(file repository.File) s.Attr {
	switch {
	case file.HasMergeConflicts || file.Deleted:
		return onHighlight("#8a0f1f", "#ffe1e1")
	case file.Added:
		return onHighlight("#1c7c3c", "#d6fbe0")
	}
	return onHighlight("#7a4a00", "#fff0c8")
}

// statusLetterOnHighlight is the same for a status letter alone: A and U (new)
// green, D red, the rest amber.
func statusLetterOnHighlight(letter string) s.Attr {
	switch letter {
	case "A", "U":
		return onHighlight("#1c7c3c", "#d6fbe0")
	case "D":
		return onHighlight("#8a0f1f", "#ffe1e1")
	}
	return onHighlight("#7a4a00", "#fff0c8")
}
