package app

import (
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// timeNow is a seam so relative-time formatting is testable.
var timeNow = func() int64 { return time.Now().Unix() }

// hasStagedFiles reports whether the index holds a change that can be
// committed or stashed. A conflicted file is staged while Git records the
// merge, but it is resolved first, so it does not count as a staged change.
func hasStagedFiles(files []repository.File) bool {
	for _, file := range files {
		if file.Staged && !file.HasMergeConflicts {
			return true
		}
	}
	return false
}

// hasUnstagedFiles reports whether a file can be staged as a whole. A
// conflicted file is resolved in its own section instead.
func hasUnstagedFiles(files []repository.File) bool {
	for _, file := range files {
		if file.Unstaged && !file.HasMergeConflicts {
			return true
		}
	}
	return false
}

func conflictedFileCount(files []repository.File) int {
	count := 0
	for _, file := range files {
		if file.HasMergeConflicts {
			count++
		}
	}
	return count
}

func hasConflictedFiles(files []repository.File) bool {
	return conflictedFileCount(files) > 0
}

func statusColor(theme *ui.Theme, file repository.File) s.Color {
	if file.HasMergeConflicts {
		return theme.Danger
	}
	if file.Added {
		return theme.Success
	}
	if file.Deleted {
		return theme.Danger
	}
	return theme.Warning
}

// aheadBehind returns the counts of a branch when Git could determine them.
// Git hands lazygit the placeholder "?" instead of a count when the
// remote-tracking ref is not local yet or the upstream is gone, and that
// placeholder must never appear as a number beside "ahead" or "behind".
func aheadBehind(branch repository.Branch) (ahead string, behind string, known bool) {
	ahead, behind, known = branch.Ahead, branch.Behind, false
	if ahead == "" || ahead == "?" || behind == "" || behind == "?" {
		return "", "", false
	}
	return ahead, behind, true
}

// upstreamName is a branch's upstream as Git writes it, "origin/main", or ""
// when the branch tracks none.
func upstreamName(branch repository.Branch) string {
	if branch.UpstreamRemote == "" {
		return ""
	}
	if branch.UpstreamBranch != "" {
		return branch.UpstreamRemote + "/" + branch.UpstreamBranch
	}
	return branch.UpstreamRemote
}

// upstreamUnknown explains a missing count for the detail pane: why Git has
// no ahead/behind for a branch that does track a remote.
func upstreamUnknown(branch repository.Branch) string {
	upstream := upstreamName(branch)
	if upstream == "" {
		return ""
	}
	if branch.UpstreamGone {
		return trf("Upstream %s no longer exists.", upstream)
	}
	return trf("Git cannot tell ahead or behind until %s is fetched.", upstream)
}

// aheadTooltip explains the up arrow beside a branch: the commits are on
// this branch and not on the branch it tracks, until a push publishes them.
func aheadTooltip(branch repository.Branch) string {
	if upstream := upstreamName(branch); upstream != "" {
		return trf("Commits here are not on %s yet. Push to publish them.", upstream)
	}
	return tr("Commits here are not on the upstream yet. Push to publish them.")
}

// behindTooltip explains the down arrow beside a branch: the tracked branch
// has commits this one does not, until a pull brings them in.
func behindTooltip(branch repository.Branch) string {
	if upstream := upstreamName(branch); upstream != "" {
		return trf("%s has commits this branch does not. Pull to bring them in.", upstream)
	}
	return tr("The upstream has commits this branch does not. Pull to bring them in.")
}

// aheadCountView draws a count ahead of the tracked branch: an up arrow, the
// commits it stands for, and the tooltip that explains them.
func aheadCountView(n string, branch repository.Branch, color s.Attr, size float32) {
	countView(arrowUpIcon, n, aheadTooltip(branch), color, size)
}

// behindCountView draws a count behind the tracked branch: a down arrow, the
// commits it stands for, and the tooltip that explains them.
func behindCountView(n string, branch repository.Branch, color s.Attr, size float32) {
	countView(arrowDownIcon, n, behindTooltip(branch), color, size)
}

// countView is one ahead or behind count, the arrow before the number so the
// pair reads as one mark. color is a text colour attribute.
func countView(icon *ui.SVG, n, tooltip string, color s.Attr, size float32) {
	ui.Row().Style(s.Align(s.Center), s.Gap(2)).Tooltip(tooltip).Children(func() {
		ui.Icon(icon).Style(s.FontSize(size-1), color)
		ui.Text(n).Style(s.FontSize(size), color)
	})
}

// statusLetter is the one letter a changed file wears at the end of its row:
// the first letter of Git's status, with an untracked file's "?" read as U.
// A name-status entry that carries a score, "R100", reads as its R.
func statusLetter(status string) string {
	if status == "" {
		return ""
	}
	if status[0] == '?' {
		return "U"
	}
	return status[:1]
}

// rowStatusColor keeps a status letter's own color at rest, and takes the
// selection's text color on a chosen row, where the accent fill would leave
// the letter hard to read, as the path does.
func rowStatusColor(row ui.ListRow, color s.Color) s.Attr {
	return s.Dynamic(func() s.Attr {
		if row.Selected() {
			return s.TextColor(s.Palette.AccentText)
		}
		return s.TextColor(color)
	})
}

// statusSlot draws a status letter at the end of a list row, right-aligned so
// the letters of a list keep one edge however wide their glyphs are.
func statusSlot(letter string, color s.Attr) {
	ui.Text(letter).Style(color, s.FontWeight(s.Bold), s.TextAlign(s.End),
		themed(func(t *ui.Theme) s.Attr { return s.Width(t.FontSize + 2) }))
}

// scrollbarGutter is the room a scrollable row keeps at its end for the
// list's scroll bar: the bar floats over the rows at the list's right edge
// while the pointer is on them, and without the room it covers the status
// letter at the row's end.
func scrollbarGutter(theme *ui.Theme) float32 {
	width := theme.ScrollbarWidth
	if width <= 0 {
		width = 6
	}
	// The thumb sits three DIPs in from the edge, and dragging widens it.
	return width + 5
}

// count is one branch count for a row: the value and whether it is worth
// showing, that is known and not zero.
func count(value string) (string, bool) {
	if value == "" || value == "?" || value == "0" {
		return "", false
	}
	return value, true
}

// toolbarSeparator groups related icon actions without adding another face.
func toolbarSeparator() {
	ui.Box().Style(s.Width(1), s.Height(16), s.Margin(0, 2), s.Background(s.Palette.Border), s.NoShrink(true))
}

// primaryIconButton is iconButton with the theme's primary look, for the
// action a pane leads with. A nil disabled never disables.
func primaryIconButton(label, tooltip string, icon *ui.SVG, disabled func() bool, run func()) ui.Element {
	button := compactIconButton(navPrimaryButton("")).Style(confirmFace(false))
	button.Label(tr(label)).Tooltip(tr(tooltip)).Disabled(liveBool(disabled)).OnClick(handler(run))
	button.Children(func() {
		ui.Icon(icon).Style(s.FontSize(14))
	})
	return button
}

// compactIconButton gives toolbar glyphs a smaller, consistent frame without
// changing their labels, tooltips, keyboard behavior or button semantics.
func compactIconButton(button ui.Element) ui.Element {
	barMember(button)
	return button.Style(compactIconStyle, iconFrame(), classicBevel(true))
}

// compactTextButton gives labeled actions the same height and vertical rhythm
// as compactIconButton while letting their translated text choose the width.
func compactTextButton(button ui.Element) ui.Element {
	return button.Style(compactTextStyle, classicFrame(), classicBevel(true))
}

// confirmFace is the solid fill every confirming button wears, accent for an
// ordinary action and danger red for one that deletes or discards. It goes on
// after classicFrame, whose plain face would otherwise cover a primary button's.
func confirmFace(danger bool) s.Attr {
	return themed(func(t *ui.Theme) s.Attr {
		face := t.Accent
		if danger {
			face = t.Danger
		}
		return s.Of(s.Background(face), s.TextColor(accentText(face)), s.BorderColor(face), s.Hover(s.BorderColor(face)))
	})
}

// confirmButton is the button that confirms a dialog: solid, a short verb and
// never an icon.
func confirmButton(label string) ui.Element {
	return navPrimaryButton(label).Style(confirmFace(false))
}

// dangerButton is confirmButton for what deletes, discards or cannot be undone.
func dangerButton(label string) ui.Element {
	return navPrimaryButton(label).Style(confirmFace(true))
}

// framedConfirm sizes a confirming button like the toolbar's text buttons while
// keeping its solid fill.
func framedConfirm(label string, danger bool) ui.Element {
	return compactTextButton(navPrimaryButton(label)).Style(confirmFace(danger))
}

// confirmOrDanger is confirmButton, red when the action deletes.
func confirmOrDanger(label string, danger bool) ui.Element {
	if danger {
		return dangerButton(label)
	}
	return confirmButton(label)
}

// confirmTextButton is a confirming button for a dialog's footer: the solid
// face, a short word and no icon. Danger paints it red.
func confirmTextButton(label, tooltip string, danger bool, disabled func() bool, run func()) ui.Element {
	return framedConfirm(tr(label), danger).Tooltip(tr(tooltip)).Disabled(liveBool(disabled)).OnClick(handler(run))
}

// smallIconButton and smallTextButton are one size below the compact pair, for
// a dense strip such as the conflict toolbar.
func smallIconButton(button ui.Element) ui.Element {
	return button.Style(smallIconStyle, iconFrame(), classicBevel(true))
}

func smallTextButton(button ui.Element) ui.Element {
	return button.Style(smallTextStyle, classicFrame(), classicBevel(true))
}

// flatToggleIconButton keeps a view mode's active state visible and exposes
// it as a pressed toggle to assistive technology.
func flatToggleIconButton(label, tooltip string, icon *ui.SVG, size, pad float32, active func() bool, run func()) ui.Element {
	return flatToggleButton(label, tooltip, pad, active, run, func(look s.Attr) {
		ui.Icon(icon).Style(s.FontSize(size), look)
	})
}

// flatToggleButton is flatToggleIconButton with what it shows drawn by
// content, in the color it is given.
func flatToggleButton(label, tooltip string, pad float32, active func() bool, run func(), content func(look s.Attr)) ui.Element {
	button := quietButton(pad)
	on := liveBool(active)
	button.Label(tr(label)).Tooltip(tr(tooltip)).Checked(on).OnClick(handler(run))
	button.Style(selectedButtonLook(on))
	button.Children(func() {
		content(s.Dynamic(func() s.Attr {
			if on() {
				return s.TextColor(s.Palette.AccentText)
			}
			return s.TextColor(s.Palette.Text)
		}))
	})
	return button
}

// selectedButtonLook is how every toggle button shows it is on: filled with the
// accent, its glyph in the accent's own ink. Off, it is left as it is.
func selectedButtonLook(on func() bool) s.Attr {
	return s.Dynamic(func() s.Attr {
		if !on() {
			return s.Attr{}
		}
		return s.Of(s.Background(onFill()), s.BorderColor(onFill()), s.TextColor(s.Palette.AccentText),
			s.Hover(s.Background(onFillHover())))
	})
}

// flatIconButton is a borderless icon button for a pane's header and its
// section bars: it takes no face until hovered, and stays out of the way
// while its action cannot run.
func flatIconButton(label, tooltip string, icon *ui.SVG, size, pad float32, disabled func() bool, run func()) ui.Element {
	button := quietButton(pad)
	button.Label(tr(label)).Tooltip(tr(tooltip)).Disabled(liveBool(disabled)).OnClick(handler(run))
	button.Children(func() {
		// Full text color, not the muted one: a muted icon reads as disabled,
		// and a disabled button is dimmed on top of this.
		ui.Icon(icon).Style(s.FontSize(size), s.TextColor(s.Palette.Text))
	})
	return button
}

const (
	paneToggleSize   float32 = iconButtonWidth
	paneToggleHeight float32 = iconButtonHeight
	// paneToggleTopInset puts a collapsed pane's button level with the buttons
	// of the open panes' headers: past the card's margin, border and padding.
	paneToggleTopInset float32 = islandGap/2 + 1 + 12
	// paneRestoreSize is the button that opens a collapsed pane again. Its rail
	// is no wider than a header's button, so it is smaller than one, with
	// paneRestoreInset of the rail around it.
	paneRestoreSize  float32 = 20
	paneRestoreInset         = (paneToggleSize - paneRestoreSize) / 2
)

// collapsiblePaneSplit is a draggable horizontal split with an always-visible
// pane-state button at its top-right. Hiding the first pane leaves a slim rail
// for its restore button, so the control never covers the remaining content.
func collapsiblePaneSplit(size *float32, collapsed *bool, expandLabel string, first, second func()) {
	collapsiblePaneSplitLane(size, collapsed, expandLabel, first, second)
}

// collapsibleContentPaneSplit is collapsiblePaneSplit for a workspace page,
// whose panes are island cards: its rail spans what those cards do.
func (a *app) collapsibleContentPaneSplit(size *float32, collapsed *bool, expandLabel string, first, second func()) {
	collapsiblePaneSplitWithInset(collapsed, expandLabel, islandGap/2, second,
		paneSplitter{value: size, percent: false, draw: func(v *float32, hide, pad func(func()) func()) { paneSplit(v, hide(first), pad(second)) }})
}

func collapsiblePaneSplitLane(size *float32, collapsed *bool, expandLabel string, first, second func()) {
	collapsiblePaneSplitWithInset(collapsed, expandLabel, 0, second,
		paneSplitter{value: size, percent: false, draw: func(v *float32, hide, pad func(func()) func()) { paneSplit(v, hide(first), pad(second)) }})
}

// collapsiblePaneSplitSidebar is collapsiblePaneSplitLane for the workspace
// sidebar. Its rail is as tall as the rails of the panes beside it, which keep
// half a gap above and below, rather than running the whole lane.
func collapsiblePaneSplitSidebar(size *float32, collapsed *bool, expandLabel string, first, second func()) {
	collapsiblePaneSplitWithAxis(collapsed, expandLabel, false,
		railInset{top: islandGap / 2, bottom: islandGap / 2, button: paneToggleTopInset}, second,
		paneSplitter{value: size, percent: false, draw: func(v *float32, hide, pad func(func()) func()) { paneSplit(v, hide(first), pad(second)) }})
}

// collapsiblePaneSplitNested is collapsiblePaneSplit for a split inside an
// island card: its divider's masked ends take the card's color, not the
// darker backdrop that shows between cards.
func collapsiblePaneSplitNested(size *float32, collapsed *bool, expandLabel string, first, second func()) {
	collapsiblePaneSplitWithInset(collapsed, expandLabel, 0, second,
		paneSplitter{value: size, percent: false, draw: func(v *float32, hide, pad func(func()) func()) { paneSplit(v, hide(first), pad(second)) }})
}

// collapsiblePaneSplitPercent keeps a responsive percentage split while using
// the same slim restore rail as pixel-sized workspace panes.
func collapsiblePaneSplitPercent(percent *float32, collapsed *bool, expandLabel string, first, second func()) {
	collapsiblePaneSplitPercentLane(percent, collapsed, expandLabel, first, second)
}

func (a *app) collapsibleContentPaneSplitPercent(percent *float32, collapsed *bool, expandLabel string, first, second func()) {
	collapsiblePaneSplitWithInset(collapsed, expandLabel, islandGap/2, second,
		paneSplitter{value: percent, percent: true, draw: func(v *float32, hide, pad func(func()) func()) { paneSplitPercent(v, hide(first), pad(second)) }})
}

func collapsiblePaneSplitPercentLane(percent *float32, collapsed *bool, expandLabel string, first, second func()) {
	collapsiblePaneSplitWithInset(collapsed, expandLabel, 0, second,
		paneSplitter{value: percent, percent: true, draw: func(v *float32, hide, pad func(func()) func()) { paneSplitPercent(v, hide(first), pad(second)) }})
}

// shutDividerRoom is how far past the host's edge a shut pane's divider is moved.
const shutDividerRoom float32 = 6

const (
	// paneRailWidth is a collapsed pane's rail: its toggle and its gap.
	paneRailWidth = paneToggleSize + islandGap
	// paneRailShowsBelow is how far open a sliding pane is while its content is
	// hidden behind plain background. A pane opening keeps it hidden until it is
	// this far open, and one closing hides it once it is no further open: the
	// content shows only in the part of the slide where it is wide enough to
	// read, and what slides in between is the background alone.
	paneRailShowsBelow float32 = 0.6
)

// paneCollapseDuration is how long a pane takes to slide shut or open. It is a
// variable so tests, which assert the settled layout, can turn the motion off.
var paneCollapseDuration = 200 * time.Millisecond

const (
	paneResizeGripWidth  float32 = 12
	paneResizeGripLength float32 = 32
	// paneResizeHitWidth is how wide a strip along a divider the pointer
	// takes hold of.
	paneResizeHitWidth  float32 = 8
	paneResizeLineInset float32 = 12
)

// paneSplit keeps MyGo's accessible split control and adds the small,
// centered sash grip used throughout the island workspace. *size is the first
// pane's width, which a drag writes.
func paneSplit(size *float32, first, second func()) ui.Element {
	return paneSplitWithGrip(size, false, false, first, second)
}

func paneSplitPercent(percent *float32, first, second func()) ui.Element {
	return paneSplitWithGrip(percent, false, true, first, second)
}

func paneSplitVertical(size *float32, first, second func()) ui.Element {
	return paneSplitWithGrip(size, true, false, first, second)
}

// paneSplitVerticalReserve keeps a structural minimum height for the second
// pane while the user drags, independently of either pane's content.
func paneSplitVerticalReserve(size *float32, secondMin, inset float32, first, second func()) ui.Element {
	withSpace := func(padding s.Attr, content func()) func() {
		return func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), padding).Children(content)
		}
	}
	// The requested minimum belongs to the second pane's content, not to
	// the breathing room above its divider.
	return paneSplitCore(size, true, false, secondMin+inset,
		withSpace(s.Padding(0, 0, inset, 0), first), withSpace(s.Padding(inset, 0, 0, 0), second))
}

func paneSplitVerticalPercent(percent *float32, first, second func()) ui.Element {
	return paneSplitWithGrip(percent, true, true, first, second)
}

func paneSplitWithGrip(value *float32, vertical, percent bool, first, second func()) ui.Element {
	return paneSplitWithGripReserve(value, vertical, percent, 0, first, second)
}

// paneSecondMinWidth is the room a side-by-side split always leaves its second
// pane when the window can spare it, so a wide first pane cannot squeeze the
// details beside it into an unusable strip on a narrow window.
const paneSecondMinWidth float32 = 200

// paneMinSize is the least a pane of a split can be dragged to.
const paneMinSize float32 = 40

func paneSplitWithGripReserve(value *float32, vertical, percent bool, secondMin float32, first, second func()) ui.Element {
	return paneSplitCore(value, vertical, percent, secondMin, first, second)
}

// paneSplitVerticalLined is paneSplitVertical with its divider
// drawn at rest too, so the two panes read as two: only the grip at its middle
// waits for the pointer.
func paneSplitVerticalLined(size *float32, first, second func()) ui.Element {
	return paneSplitCore(size, true, false, 0, first, second, true)
}

// paneSplitCore is the split every paneSplit* builds.
func paneSplitCore(value *float32, vertical, percent bool, secondMin float32,
	first, second func(), restLine ...bool) ui.Element {
	return paneSplitLimited(0, 0, value, vertical, percent, secondMin, first, second, restLine...)
}

// paneSplitLimited is paneSplitCore with the first pane kept between firstMin
// and firstMax while it is dragged; 0 leaves that side to the usual limits.
func paneSplitLimited(firstMin, firstMax float32, value *float32, vertical, percent bool, secondMin float32,
	first, second func(), restLine ...bool) ui.Element {
	atRest := len(restLine) > 0 && restLine[0]
	if !vertical && !percent && secondMin == 0 {
		secondMin = paneSecondMinWidth
	}
	host := ui.Box().Style(s.Grow(1))
	if vertical {
		host.Style(s.Width(s.Fill))
	} else {
		host.Style(s.Height(s.Fill))
	}
	host.Children(func() {
		size := bind(value)
		var splitter *ui.SplitElement
		switch {
		case vertical && percent:
			splitter = ui.SplitVerticalPercent(size, first, second)
		case vertical:
			splitter = ui.SplitVertical(size, first, second)
		case percent:
			splitter = ui.SplitPercent(size, first, second)
		default:
			splitter = ui.Split(size, first, second)
		}
		if secondMin > 0 && !percent || firstMin > 0 || firstMax > 0 {
			limits := ui.SplitLimits{FirstMin: firstMin, FirstMax: firstMax}
			if !percent {
				limits.SecondMin = secondMin
			}
			splitter.Limits(limits)
		}
		splitter.Style(s.Width(s.Fill), s.Height(s.Fill))
		// The divider takes no room and draws no line at rest: the panes meet,
		// their own margins between them, and the line shows only while the
		// pointer is on it.
		splitter.Gap(0)

		room := host.Size()
		total := func() float32 {
			if vertical {
				return room.Get().Height
			}
			return room.Get().Width
		}
		// shown is where the divider sits, as the split places it.
		shown := func() float32 {
			v, total := size.Get(), total()
			if percent {
				if total > 1 {
					v = min(max(v, 0), 100) * total / 100
				}
			} else if secondMin > 0 && total > 0 {
				v = min(v, max(total-secondMin, paneMinSize))
			}
			if total > 0 {
				v = min(max(v, paneMinSize), max(total-paneMinSize, paneMinSize))
			}
			if firstMin > 0 {
				v = max(v, firstMin)
			}
			if firstMax > 0 {
				v = min(v, firstMax)
			}
			return v
		}
		// The grip lies over the divider and takes its hover, so the line is
		// drawn here too while the pointer is on the grip or drags it, made
		// before the grip so that the button stays above it.
		over := ui.NewSignal(false)
		held := ui.NewSignal(false)
		active := func() bool { return over.Get() || held.Get() }
		ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Dynamic(func() s.Attr {
			if !active() {
				if atRest && vertical {
					return s.Of(s.Top(shown()), s.Left(paneResizeLineInset), s.Right(paneResizeLineInset), s.Height(1), s.Background(s.Palette.Border))
				}
				return s.Of(s.Width(0), s.Height(0))
			}
			at := shown()
			if vertical {
				return s.Of(s.Top(at), s.Left(paneResizeLineInset), s.Right(paneResizeLineInset), s.Height(1), s.Background(s.Palette.Accent))
			}
			return s.Of(s.Left(at), s.Top(paneResizeLineInset), s.Bottom(paneResizeLineInset), s.Width(1), s.Background(s.Palette.Accent))
		}))
		// The grip is the whole divider, so the pointer anywhere along the
		// line brings up the line and the button at its middle.
		grip := ui.Box().Label(tr("Drag to resize")).Tooltip(tr("Drag to resize"))
		grip.Style(s.Position(s.Absolute), s.Dynamic(func() s.Attr {
			at := shown() - paneResizeHitWidth/2
			if vertical {
				return s.Of(s.Left(0), s.Right(0), s.Top(at), s.Height(paneResizeHitWidth), s.Cursor(s.CursorResizeNS))
			}
			return s.Of(s.Left(at), s.Top(0), s.Bottom(0), s.Width(paneResizeHitWidth), s.Cursor(s.CursorResizeEW))
		}))
		grip.OnHover(safeEvent(func(in bool) { over.Set(in) }))
		var from, start float32
		dragging := false
		grip.OnPointer(safeEvent(func(event ui.PointerEvent) {
			along := event.Window.X
			if vertical {
				along = event.Window.Y
			}
			switch event.Kind {
			case ui.PointerPress:
				if event.Button == 0 {
					dragging, from, start = true, ui.Untrack(shown), along
					held.Set(true)
				}
			case ui.PointerMove:
				if !dragging || along == start {
					return
				}
				total := ui.Untrack(total)
				next := from + along - start
				if total > 0 {
					next = min(max(next, paneMinSize), max(total-paneMinSize, paneMinSize))
				}
				if percent {
					if total > 1 {
						size.Set(next * 100 / total)
					}
					return
				}
				if secondMin > 0 && total > 0 {
					next = min(next, max(total-secondMin, paneMinSize))
				}
				if firstMin > 0 {
					next = max(next, firstMin)
				}
				if firstMax > 0 {
					next = min(next, firstMax)
				}
				size.Set(next)
			case ui.PointerRelease, ui.PointerCancel:
				dragging = false
				held.Set(false)
			}
		}))
		grip.Children(func() {
			button := ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(s.Percent(50)), s.Top(s.Percent(50)),
				s.Align(s.Center), s.Justify(s.Center),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }), s.Dynamic(func() s.Attr {
					width, height := paneResizeGripWidth, paneResizeGripLength
					if vertical {
						width, height = height, width
					}
					// Centred by hand: it is wider than the strip it sits on.
					middle := s.Translate(-width/2, -height/2)
					if !active() {
						return s.Of(s.Width(width), s.Height(height), middle, s.Opacity(0))
					}
					return s.Of(s.Width(width), s.Height(height), middle, s.Background(s.Palette.Surface),
						// An outline that takes no room from the dots.
						s.Shadow(s.BoxShadow{Spread: 1, Color: s.Palette.Border}))
				}))
			button.Children(func() {
				icon := ui.Icon(moreIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				if !vertical {
					icon.Style(s.Rotate(90))
				}
			})
		})
	})
	return host
}

// collapsiblePaneSplitWithInset shows split, or while *collapsed a slim rail
// with the restore button beside the second pane. inset is the room the rail
// leaves above and below, as the cards beside it carry.
func collapsiblePaneSplitWithInset(collapsed *bool, expandLabel string, inset float32, second func(), split paneSplitter) {
	collapsiblePaneSplitWithAxis(collapsed, expandLabel, false,
		railInset{side: inset, top: inset, bottom: inset, button: paneToggleTopInset}, second, split)
}

// railInset places a collapsed pane's rail against its host: side is the room
// at the rail's outer edge, top and bottom the room above and below. The host
// clips, so none can be negative. button is where a standard icon button level
// with the headers beside the rail would start; a rail on top of its pane has
// no use for it.
type railInset struct{ side, top, bottom, button float32 }

const (
	// cardRailGap is the room a rail inside a card keeps from the card's border
	// and from the divider above it, enough for its rounded corners to show.
	cardRailGap float32 = 6
	// cardPanePadding is the card's own padding, which such a pane now carries
	// itself so that its rail can run out to the card's edge.
	cardPanePadding float32 = 16
	// cardPaneTop is the room such a pane keeps above its header, below where
	// its rail starts.
	cardPaneTop float32 = 4
)

// collapsiblePaneSplitInCard is collapsiblePaneSplit for panes that fill the
// bottom of an island card whose padding stops at its bottom edge, cardRailGap
// under the divider above them. The panes carry the rest of the padding
// themselves, so the rail beside them runs the card's whole remaining height.
func collapsiblePaneSplitInCard(size *float32, collapsed *bool, expandLabel string, first, second func()) {
	padded := func(content func()) func() {
		return func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(cardPaneTop, 0, cardPanePadding, 0)).Children(content)
		}
	}
	first, second = padded(first), padded(second)
	collapsiblePaneSplitWithAxis(collapsed, expandLabel, false,
		railInset{bottom: cardRailGap, button: cardPaneTop}, second,
		paneSplitter{value: size, percent: false, draw: func(v *float32, hide, pad func(func()) func()) { paneSplit(v, hide(first), pad(second)) }})
}

func collapsiblePaneSplitVertical(size *float32, collapsed *bool, expandLabel string, first, second func()) {
	collapsiblePaneSplitWithAxis(collapsed, expandLabel, true, railInset{}, second,
		paneSplitter{value: size, percent: false, draw: func(v *float32, hide, pad func(func()) func()) { paneSplitVertical(v, hide(first), pad(second)) }})
}

// collapsiblePaneSplitVerticalLined is collapsiblePaneSplitVertical with its
// divider's line always drawn, only the grip waiting for the pointer.
func collapsiblePaneSplitVerticalLined(size *float32, collapsed *bool, expandLabel string, first, second func()) {
	collapsiblePaneSplitWithAxis(collapsed, expandLabel, true, railInset{}, second,
		paneSplitter{value: size, percent: false, draw: func(v *float32, hide, pad func(func()) func()) {
			paneSplitVerticalLined(v, hide(first), pad(second))
		}})
}

// paneSplitter is a split the collapsible panes draw: value is its size in the
// unit it keeps (DIPs, or a percent of the host when percent), and draw makes
// the split over a size it is given, which is value itself while it rests.
type paneSplitter struct {
	value   *float32
	percent bool
	draw    func(value *float32, hide, pad func(func()) func())
	// strip, if set, is what the first of two panes side by side shuts to, in
	// place of the rail with its button, and stripWidth its width. That pane
	// then keeps its open width as it slides, and is cut off instead of laid out
	// again: a shell would wrap its text anew at every width.
	strip      func()
	stripWidth float32
}

// slidingPanes counts the panes that are sliding now. Layouts that choose by
// how wide their room is wait for the last one to stop, as the room they see
// changes every frame of it and would flip back and forth.
var slidingPanes *ui.Signal[int]

func panesSliding() int {
	if slidingPanes == nil {
		slidingPanes = ui.NewSignal(0)
	}
	return slidingPanes.Get()
}

func paneSlideStarted() {
	panesSliding()
	slidingPanes.Set(slidingPanes.Peek() + 1)
}

func paneSlideEnded() {
	panesSliding()
	slidingPanes.Set(max(slidingPanes.Peek()-1, 0))
}

// paneSlide is the slide of a pane shutting or opening. pos eases the split's
// size between its open size and the rail's, and each frame it is written into
// the split's own size, so the split is built once for the whole slide, not
// again as it starts and ends.
type paneSlide struct {
	pos    *ui.Animated
	active *ui.Signal[bool]
	// tick moves the split's size: each frame changes it, not the window.
	tick *ui.Signal[int]
	// begin starts the slide to the state it is given, once.
	begin func(shut bool)
	// open is the size the pane has when open, kept while it slides shut so
	// that opening it again returns to it; rail the size of its rail.
	open, rail float32
	hostWidth  float32
	// firstWidth is the width of the pane when open, in DIPs.
	firstWidth float32
}

// fraction is how open the pane is, from 0 (the rail) to 1.
func (p *paneSlide) fraction() float32 {
	if p.open <= p.rail {
		return 1
	}
	return min(max((p.pos.Get()-p.rail)/(p.open-p.rail), 0), 1)
}

func collapsiblePaneSplitWithAxis(collapsed *bool, expandLabel string, vertical bool, inset railInset, second func(), split paneSplitter) {
	host := ui.Box().Style(s.Grow(1))
	if vertical {
		host.Style(s.Width(s.Fill))
	} else {
		host.Style(s.Height(s.Fill))
	}
	rail := s.Of(s.Position(s.Absolute), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		themed(func(t *ui.Theme) s.Attr {
			return s.Of(s.Background(collapsedRailBackground(t)), s.Radius(chromeRadius(t.Radius+4)))
		}))
	// axisRail is how much of the host's length a shut pane's rail takes.
	const restoreHeight = paneToggleHeight + islandGap
	axisRail := paneRailWidth
	if vertical {
		axisRail = restoreHeight
	}
	if split.strip != nil {
		axisRail = split.stripWidth
	}
	var slide *paneSlide
	var view *float32
	restore := func(position s.Attr) {
		button := paneRestoreButton(expandLabel)
		button.Style(s.Position(s.Absolute), position)
		button.OnClick(handler(func() {
			// The slide starts from the rail before the split is made again, so
			// that it is never drawn at its full size for a frame.
			// It turns the pane around from wherever a slide has got to.
			next := !*collapsed
			if slide != nil {
				slide.begin(next)
			}
			*collapsed = next
		}))
	}
	// Side by side panes slide over when toggled; stacked ones switch at once,
	// as does everything while the desktop asks for less motion or in a test
	// that turns the motion off.
	if paneCollapseDuration > 0 && split.value != nil {
		slide = &paneSlide{active: ui.NewSignal(false)}
		tick := ui.NewSignal(0)
		slide.tick = tick
		// The split draws view, not the size itself: it keeps the rail's size
		// while the pane is shut, so the split stays built as the pane goes and
		// comes, and the size the pane has open is kept in split.value.
		view = new(float32)
		*view = *split.value
		slideTicks[view] = tick
		ui.OnCleanup(safeEvent0(func() { delete(slideTicks, view) }))
		ui.OnCleanup(safeEvent0(func() {
			// A view that goes mid-slide must not keep the others waiting.
			if slide.active.Peek() {
				paneSlideEnded()
			}
		}))
		animation := ui.Animation{Duration: paneCollapseDuration, Ease: ui.EaseInOut}
		slide.pos = ui.NewAnimated(0, animation)
		slide.rail = axisRail
		if split.percent {
			// A percent until the room is measured.
			slide.rail = 4
		}
		room := host.Size()
		last := *collapsed
		var seen float32
		seen = *view
		if *collapsed {
			*view = axisRail
			if split.percent {
				*view = 4
			}
			seen = *view
		}
		slide.begin = func(now bool) {
			if now == last {
				return
			}
			last = now
			width := room.Peek().Width
			if vertical {
				width = room.Peek().Height
			}
			if width <= paneMinSize*2 {
				return
			}
			units := func(px float32) float32 {
				if split.percent {
					return px * 100 / (width - 1)
				}
				return px
			}
			slide.hostWidth = width
			slide.rail = units(axisRail)
			if !slide.active.Peek() {
				slide.open = *split.value
			}
			from, to := *view, slide.rail
			if !now {
				from, to = slide.rail, slide.open
				if slide.active.Peek() {
					from = *view
				}
			}
			slide.firstWidth = slide.open
			if split.percent {
				slide.firstWidth = slide.open * width / 100
			}
			*view = from
			slide.pos.Jump(from)
			if !slide.active.Peek() {
				paneSlideStarted()
			}
			slide.active.Set(true)
			slide.pos.Animate(to, animation)
			slide.tick.Set(slide.tick.Peek() + 1)
		}
		ui.Watch(func() bool { trackUI(); return *collapsed }, func(now, _ bool) { slide.begin(now) })
		finish := func() {
			paneSlideEnded()
			slide.active.Set(false)
			if width := room.Peek().Width; split.strip != nil && split.percent && width > paneMinSize*2 {
				// The room may have changed on the way.
				slide.rail = axisRail * 100 / (width - 1)
			}
			if *collapsed {
				// Shut: the split rests at the rail's size, and the open size
				// waits in split.value for the next time it opens.
				*view = slide.rail
			} else {
				*view, *split.value = slide.open, slide.open
			}
			seen = *view
			redraw()
		}
		ui.Watch(func() float32 { return slide.pos.Get() }, func(v, _ float32) {
			if !slide.active.Peek() {
				return
			}
			// A pane sliding shut is done once it is as narrow as its rail: the
			// slow end of the curve would leave its squeezed content showing
			// beside the rail, which then goes after the rail has arrived.
			if *collapsed && v <= slide.rail+1 {
				slide.pos.Stop()
				finish()
				return
			}
			if width := room.Peek().Width; split.strip != nil && width > paneMinSize*2 {
				slide.hostWidth = width
			}
			*view = v
			slide.tick.Set(slide.tick.Peek() + 1)
		})
		// At rest open, the split and the size it keeps follow each other:
		// dragging the divider moves view, and a size set from outside moves it.
		// At rest shut, the split is held at the rail's size.
		ui.Watch(func() float32 {
			trackUI()
			length := room.Get().Width
			if vertical {
				length = room.Get().Height
			}
			if !split.percent {
				return axisRail
			}
			if length <= 1 {
				// Not measured: the DIPs of the rail are no percent.
				return 0
			}
			return axisRail * 100 / (length - 1)
		}, func(rail, _ float32) {
			if slide.active.Peek() || rail <= 0 {
				return
			}
			slide.rail = rail
			// A split made shut takes the rail's size once that is known.
			if *collapsed && *view != rail {
				*view, seen = rail, rail
				slide.tick.Set(slide.tick.Peek() + 1)
			}
		})
		ui.Watch(func() float32 { trackUI(); return *view + *split.value }, func(_, _ float32) {
			if slide.active.Peek() {
				return
			}
			switch {
			case *collapsed:
				if slide.rail > 0 && *view != slide.rail {
					*view = slide.rail
				}
			case *view != seen:
				*split.value = *view
			case *split.value != *view:
				*view = *split.value
			}
			seen = *view
		})
		ui.Watch(func() bool { return slide.pos.Settled() }, func(settled, _ bool) {
			if settled && slide.active.Peek() {
				finish()
			}
		})
	}
	// The split stays as it is from the start of a slide to its end, so the
	// views in it are not made again in the middle of it.
	type shown struct{ split, shut bool }
	if slide != nil {
		// The split is built once and stays: shutting it only hides the first
		// pane and holds the split at the rail's size, behind the rail drawn
		// over it. Nothing beside it is made again as the pane goes or comes.
		hide := func(first func()) func() {
			if split.strip != nil {
				content := first
				first = func() {
					ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.Overflow(s.Clip)).Children(func() {
						ui.Column().Style(s.Height(s.Fill), s.MinHeight(0), s.NoShrink(true), s.Dynamic(func() s.Attr {
							if slide.active.Get() {
								return s.Width(slide.firstWidth)
							}
							return s.Width(s.Fill)
						})).Children(content)
					})
				}
			}
			return func() {
				ui.Show(liveBool(func() bool { return !*collapsed || slide.active.Get() }), first)
			}
		}
		// The split cannot be narrower than its smallest pane, so a shut pane's
		// rail, which is narrower, is made by moving the split out past the
		// host's edge by the difference, where the host clips it.
		offset := func() float32 {
			px := axisRail
			if slide.active.Get() {
				px = slide.pos.Get()
				if split.percent {
					px = px * (slide.hostWidth) / 100
				}
			} else if !*collapsed {
				return 0
			} else {
				// At rest the divider is moved out of sight too, and the second
				// pane is padded over to where the rail ends.
				return -(paneMinSize + shutDividerRoom)
			}
			return -max(paneMinSize-max(px, axisRail), 0)
		}
		padding := func(second func()) func() {
			return func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0),
					s.Dynamic(func() s.Attr {
						p := max(axisRail+(-offset())-paneMinSize, 0)
						if vertical {
							return s.Padding(p, 0, 0, 0)
						}
						return s.Padding(0, 0, 0, p)
					})).Children(second)
			}
		}
		host.Style(s.Overflow(s.Clip))
		host.Children(func() {
			ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(0), s.Right(0), s.Dynamic(func() s.Attr {
				if vertical {
					return s.Of(s.Top(offset()), s.Left(0), s.Right(0), s.Bottom(0))
				}
				return s.Of(s.Left(offset()), s.Top(0), s.Bottom(0), s.Right(0))
			})).Children(func() { split.draw(view, hide, padding) })
			ui.Show(liveBool(func() bool {
				if slide.active.Get() {
					return slide.fraction() < paneRailShowsBelow
				}
				return *collapsed
			}), func() {
				length := func() float32 {
					if !slide.active.Get() {
						return axisRail
					}
					length := slide.pos.Get()
					if split.percent {
						length = length * (slide.hostWidth) / 100
					}
					return max(length, axisRail)
				}
				if split.strip != nil {
					ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Bottom(0), s.Align(s.Stretch),
						s.Dynamic(func() s.Attr { return s.Width(length()) })).Children(split.strip)
					return
				}
				if vertical {
					ui.Box().PassThrough(true).Style(rail, s.Left(inset.side), s.Right(inset.side), s.Top(inset.top),
						s.Dynamic(func() s.Attr { return s.Height(length() - inset.top) }))
					restore(stackedRestoreAt)
					return
				}
				ui.Box().PassThrough(true).Style(rail, s.Left(inset.side), s.Top(inset.top), s.Bottom(inset.bottom),
					s.Dynamic(func() s.Attr { return s.Width(length() - inset.side) }))
				restore(s.Of(s.Left(islandGap/2+paneRestoreInset), s.Top(inset.button+paneRestoreInset)))
			})
		})
		return
	}
	host.Children(func() {
		ui.DynamicOn(live(func() shown {
			sliding := slide != nil && slide.active.Get()
			return shown{split: !*collapsed || sliding, shut: *collapsed && !sliding}
		}), func(now shown) {
			switch {
			case now.split:
				// However the pane was opened, its slide starts from the rail
				// before it is made, so it never appears at its full size first.
				if slide != nil {
					slide.begin(*collapsed)
				}
				split.draw(split.value, func(first func()) func() { return first }, func(second func()) func() { return second })
				if slide == nil {
					return
				}
				// Narrow, the pane is its rail: drawn over the squeezed content,
				// so it turns into the rail as it shrinks and the rail never pops
				// in at the end.
				ui.Show(liveBool(func() bool { return slide.active.Get() && slide.fraction() < paneRailShowsBelow }), func() {
					length := func() float32 {
						length := slide.pos.Get()
						if split.percent {
							length = length * (slide.hostWidth) / 100
						}
						// Long enough to cover what the split still draws, which
						// is never smaller than its smallest pane.
						return max(length, axisRail)
					}
					if vertical {
						ui.Box().PassThrough(true).Style(rail, s.Left(inset.side), s.Right(inset.side), s.Top(inset.top),
							s.Dynamic(func() s.Attr { return s.Height(length() - inset.top) }))
						restore(stackedRestoreAt)
						return
					}
					ui.Box().PassThrough(true).Style(rail, s.Left(inset.side), s.Top(inset.top), s.Bottom(inset.bottom),
						s.Dynamic(func() s.Attr { return s.Width(length() - inset.side) }))
					restore(s.Of(s.Left(islandGap/2+paneRestoreInset), s.Top(inset.button+paneRestoreInset)))
				})
			case split.strip != nil:
				ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Bottom(0), s.Align(s.Stretch), s.Width(axisRail)).Children(split.strip)
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 0, 0, axisRail)).Children(second)
			case vertical:
				ui.Box().PassThrough(true).Style(rail, s.Left(inset.side), s.Right(inset.side),
					s.Top(inset.top), s.Height(restoreHeight-inset.top))
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(restoreHeight, 0, 0, 0)).Children(second)
				restore(stackedRestoreAt)
			default:
				ui.Box().PassThrough(true).Style(rail, s.Left(inset.side), s.Top(inset.top),
					s.Bottom(inset.bottom), s.Width(paneRailWidth-inset.side))
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 0, 0, paneRailWidth)).Children(second)
				// A collapsed pane has no width. Anchor its restore button to
				// this host's zero edge.
				restore(s.Of(s.Left(islandGap/2+paneRestoreInset), s.Top(inset.button+paneRestoreInset)))
			}
		})
	})
}

// stackedRestoreAt puts the button of a pane folded above another at the rail's
// right end, under the button that folded it.
var stackedRestoreAt = s.Of(s.Right(cardPaneCollapseMargin+paneRestoreInset), s.Top(islandGap/2+paneRestoreInset))

// cardPaneCollapseMargin is the room a header's collapse button keeps from the
// pane's right edge.
const cardPaneCollapseMargin float32 = 8

// paneCollapseButton is part of the pane's own header action row, not an
// overlay: it cannot cover the filter, create, or overflow actions beside it.
func paneCollapseButton(collapsed *bool, label string) ui.Element {
	button := paneToggle(navButtonBase()).Label(tr(label)).Tooltip(tr(label))
	// Pressed again while the pane is still sliding shut, it turns it back.
	button.OnClick(handler(func() { *collapsed = !*collapsed }))
	button.Children(func() {
		ui.Icon(paneExpandedIcon).Style(s.FontSize(15), s.TextColor(s.Palette.Text))
	})
	return button
}

// paneRestoreButton is the button in a collapsed pane's rail that opens the
// pane again.
func paneRestoreButton(label string) ui.Element {
	button := paneToggle(navButtonBase()).Label(tr(label)).Tooltip(tr(label))
	return button.Style(s.Width(paneRestoreSize), s.Height(paneRestoreSize)).Children(func() {
		ui.Icon(paneCollapsedIcon).Style(s.FontSize(12), s.TextColor(s.Palette.Text))
	})
}

// paneToggle is a quiet header action that lives inside the island card. Its
// rectangular hit target appears only on hover, like the neighbouring icons.
func paneToggle(button ui.Element) ui.Element {
	barMember(button)
	return button.Style(iconButtonSize(),
		themed(func(t *ui.Theme) s.Attr {
			if currentChrome().square {
				return s.Radius(0)
			}
			return s.Radius(min(t.Radius, 4))
		}), iconFrame(), classicBevel(true),
		s.Hover(s.Background(s.Palette.SurfaceHover)))
}

// iconTextButton is a button with an icon and its label, for the picker,
// where the action deserves a word beside its glyph.
func iconTextButton(label, tooltip string, icon *ui.SVG, primary bool, run func()) ui.Element {
	return iconTextButtonState(label, tooltip, icon, primary, nil, run)
}

func iconTextButtonState(label, tooltip string, icon *ui.SVG, primary bool, disabled func() bool, run func()) ui.Element {
	var button ui.Element
	if primary {
		button = navPrimaryButton("")
	} else {
		button = navButton("")
	}
	button = compactTextButton(button)
	if primary {
		button.Style(confirmFace(false))
	}
	button.Label(tr(label)).Tooltip(tr(tooltip)).Disabled(liveBool(disabled)).OnClick(handler(run))
	button.Style(s.Gap(6))
	button.Children(func() {
		ui.Icon(icon).Style(s.FontSize(14))
		ui.Text(tr(label))
	})
	return button
}

// closeAllForms drops every text-entry form the sections open, so leaving a
// repository never leaves one behind for the next.
func (a *app) closeAllForms() {
	a.ssh.reset()
	a.respondSSHHostKey(false)
	a.identity.open, a.identity.formOpen = false, false
	a.closeGitReady()
	a.showCommitForm = false
	a.showCommitPattern = false
	a.showBranchForm = false
	a.branchTools.noteOpen = false
	a.closeBranchMergeCheck()
	a.closeCommitDescription()
	a.showRenameForm = false
	a.showBackupForm = false
	a.backupStashed = backupStashNotice{}
	a.showSafetyJournalWarning = false
	a.remoteManager.open = false
	a.showRemoteForm = false
	a.showForkRemote = false
	a.showRemoteWebURLForm = false
	a.showCheckpointForm = false
	a.showStashForm = false
	a.showStashRenameForm = false
	a.showTagForm = false
	a.showTagPushForm = false
	a.showWorktreeForm = false
	a.showWorktreeMoveForm = false
	a.worktreeSparse.open = false
	a.resetLFS()
	a.showWorktreeLockForm = false
	a.showWorktreeRepairForm = false
	a.showWorktreePruneForm = false
	a.worktreePruneToken++
	a.showSubmoduleForm = false
	a.showSubmoduleEdit = false
	a.showCommitTagForm = false
	a.showCommitBranchForm = false
	a.closeCommitRewordForm()
	a.showRenameRecent = false
	a.closeHomeWorktrees()
	a.closeCodeFileForm()
	a.closeCodeWorkspaceFolderForm()
	a.closeTerminalRename()
	a.cancelCloneOperation()
	a.closeCloneForm()
	a.publish.stop()
	a.publish.open, a.publish.busy = false, false
	a.closePatchPreview()
	a.closeCustomPatchBuilder()
	a.resetChangeCourier()
	a.closeCodeBlameDetails()
	a.filterOpen = false
	a.closeHistoryChanges()
	a.closeCompare()
	a.showTagRemoteDeleteForm = false
	a.showMoveCommitsForm = false
	a.showBisectForm = false
	a.bisectFormError = ""
	a.closePushReview()
	a.showExportPatchForm = false
	a.exportPatchCommits = nil
	a.commandPromptOpen = false
	a.settingsUI.closeCustomCommandForm()
}

// anyFormOpen reports whether a text-entry form is showing. Plain-letter
// shortcuts are registered only while it returns false, so they can never
// swallow keystrokes meant for a text input.
func (a *app) anyFormOpen() bool { return a.formOpen(false) }

// formOpen is anyFormOpen; with inline true it leaves out the surfaces that sit
// in a page rather than over it: the commit message box and the list filter.
func (a *app) formOpen(inline bool) bool { return a.openFormName(inline) != "" }

// openFormName names the form that is open, "" when none is: the field it is
// kept in, so a form that stays open by mistake can be found.
func (a *app) openFormName(inline bool) string {
	for _, form := range []struct {
		on   bool
		name string
	}{
		{!inline && a.filterOpen, "filterOpen"},
		{a.historyChanges.open, "historyChanges"},
		{!inline && a.showCommitForm, "showCommitForm"},
		{a.showCommitPattern, "showCommitPattern"},
		{a.showBranchForm, "showBranchForm"},
		{a.branchTools.noteOpen, "branchNote"},
		{a.memoryDetails.terminals, "terminalsUse"},
		{a.mergeCheck.open, "branchMergeCheck"},
		{a.descriptionModal.open, "commitDescription"},
		{a.showRenameForm, "showRenameForm"},
		{a.showBackupForm, "showBackupForm"},
		{a.backupStashed.open, "backupStashed"},
		{a.showSafetyJournalWarning, "safetyJournalWarning"},
		{a.remoteManager.open, "remoteManager"},
		{a.showRemoteForm, "showRemoteForm"},
		{a.showForkRemote, "showForkRemote"},
		{a.showRemoteWebURLForm, "showRemoteWebURLForm"},
		{a.showCheckpointForm, "showCheckpointForm"},
		{a.showStashForm, "showStashForm"},
		{a.reflogFilterOpen, "reflogFilterOpen"},
		{a.listFilterOpen(), "listFilterOpen"},
		{a.showStashRenameForm, "showStashRenameForm"},
		{a.showTagForm, "showTagForm"},
		{a.showTagPushForm, "showTagPushForm"},
		{a.showTagRemoteDeleteForm, "showTagRemoteDeleteForm"},
		{a.showWorktreeForm, "showWorktreeForm"},
		{a.showWorktreeMoveForm, "showWorktreeMoveForm"},
		{a.worktreeSparse.open, "worktreeSparse"},
		{a.lfs.open, "gitLFS"},
		{a.showWorktreeLockForm, "showWorktreeLockForm"},
		{a.showWorktreeRepairForm, "showWorktreeRepairForm"},
		{a.showWorktreePruneForm, "showWorktreePruneForm"},
		{a.showSubmoduleForm, "showSubmoduleForm"},
		{a.showSubmoduleEdit, "showSubmoduleEdit"},
		{a.showCommitTagForm, "showCommitTagForm"},
		{a.showCommitBranchForm, "showCommitBranchForm"},
		{a.showCommitRewordForm, "showCommitRewordForm"},
		{a.commitAttribute.open, "commitAttribute"},
		{a.rebasePlanEditorOpen || a.rebaseModalOpen, "rebase modal"},
		{a.showRenameRecent, "showRenameRecent"},
		{a.homeWorktrees.open && !a.homeWorktrees.dropdown, "homeWorktrees"},
		{a.ssh.profileFormOpen, "ssh profile form"},
		{a.identity.formOpen, "identity form"},
		{a.identity.open, "identity"},
		{a.gitReady.open, "git-ready"},
		{a.cloneOpen, "cloneOpen"},
		{a.cleanFork.open, "cleanForkOpen"},
		{a.languageFiles.open, "languageFiles"},
		{a.publish.open, "publishRepository"},
		{a.code.fileForm != codeFileFormNone, "code file form"},
		{a.code.workspaceFormOpen, "code workspace form"},
		{a.code.languageDialog != codeLanguageDialogNone, "language dialog"},
		{a.term.renameID != 0 || a.term.renameGroup != 0 || a.term.renamingSpace, "terminal rename"},
		{a.settingsUI.open && a.settingsUI.customCommandFormOpen, "custom command form"},
		{a.settingsUI.open && a.lsp.customForm.Open, "custom language server form"},
		{a.settingsUI.open && a.settingsUI.formatterForm.open, "formatter form"},
		{a.settingsUI.open && a.settingsUI.snippetForm.open, "snippet form"},
		{a.settingsUI.open && a.settingsUI.commitTagForm.open, "commit tag form"},
		{a.settingsUI.open && a.settingsUI.commitTagsOpen, "commit tags"},
		{a.settingsUI.open && a.settingsUI.licensesOpen, "licenses"},
		{a.commandPromptOpen, "commandPromptOpen"},
		{a.showBisectForm, "showBisectForm"},
		{a.pushReview.open, "pushReview"},
		{a.showExportPatchForm, "showExportPatchForm"},
	} {
		if form.on {
			return form.name
		}
	}
	return ""
}

// modalOpen reports whether a dialog or a full-window view owns the keyboard,
// so the window's tab shortcuts stand aside while it does.
func (a *app) modalOpen() bool {
	return a.modalOpenIncludingDiffFullscreen(true)
}

// modalOpenExceptDiffFullscreen lets a read-only maximized diff follow new
// commits while preserving the refresh protection every actual dialog has.
func (a *app) modalOpenExceptDiffFullscreen() bool {
	return a.modalOpenIncludingDiffFullscreen(false)
}

func (a *app) modalOpenIncludingDiffFullscreen(includeDiffFullscreen bool) bool {
	return a.dialogOpen(includeDiffFullscreen, false)
}

// paletteBlocked reports whether something that owns the whole window is open,
// so the Command Palette must not open over it. The commit message box, the
// list filter, a line selection and a maximized diff or branch view are part of
// a page, and the palette opens over them.
func (a *app) paletteBlocked() bool { return a.dialogOpen(false, true) }

// paletteBlockReason names what stops the Command Palette opening, for the
// message that says so.
func (a *app) paletteBlockReason() string {
	for _, item := range []struct {
		on   bool
		name string
	}{
		{a.confirm != nil, tr("a confirmation")},
		{a.settingsUI.open, tr("Settings")},
		{a.keybindingsOpen, tr("the keyboard shortcuts")},
		{a.commandLogOpen, tr("the command log")},
		{a.commandPromptOpen, tr("the command line")},
		{a.patchPreviewOpen, tr("the patch preview")},
		{a.stackSync.open, tr("the stack sync")},
		{a.performance.open, tr("Repository performance")},
		{a.customPatch.open, tr("the custom patch")},
		{a.courier.open, tr("the change courier")},
		{a.ssh.workspaceOpen || a.ssh.hostKeyPrompt != nil, tr("the SSH dialog")},
		{a.state == stateCloning, tr("the clone in progress")},
		{a.crash != "", tr("an error report")},
		{a.formOpen(true), tr("a form") + " (" + a.openFormName(true) + ")"},
	} {
		if item.on {
			return item.name
		}
	}
	return ""
}

func (a *app) dialogOpen(includeDiffFullscreen, inline bool) bool {
	target, card := a.terminalsTarget(), a.cardApp()
	return a.ownDialogOpen(includeDiffFullscreen, inline) ||
		target != nil && (target.confirm != nil || target.terminalRenameOpen()) ||
		card != nil && card.ownDialogOpen(includeDiffFullscreen, inline)
}

// ownDialogOpen is dialogOpen without what the Terminals page draws of others.
func (a *app) ownDialogOpen(includeDiffFullscreen, inline bool) bool {
	return a.confirm != nil ||
		a.terminals != nil && a.terminals.peeking() ||
		a.settingsUI.open ||
		a.keybindingsOpen || a.docsOpen || a.whatsNewOpen || a.commandLine.open || a.effectEditor.open || a.effectsManagerOpen ||
		a.commandLogOpen ||
		a.commandPromptOpen ||
		a.patchPreviewOpen ||
		a.stackSync.open ||
		a.performance.open ||
		a.customPatch.open ||
		a.courier.open ||
		a.ssh.workspaceOpen ||
		a.ssh.hostKeyPrompt != nil ||
		a.state == stateCloning ||
		(includeDiffFullscreen && a.diffFullscreen) ||
		(!inline && a.branchFullscreen) ||
		a.formOpen(inline) ||
		(!inline && a.lineSelectMode) ||
		a.crash != ""
}

// commitHeaderButton is a compact icon-only button in a commit list header.
// Its small padding and glyph keep it within the title's line, and only the
// icon shows, so the label and tooltip carry its meaning.
func commitHeaderButton(label, tooltip string, icon *ui.SVG, run func()) ui.Element {
	button := navButton("").Label(tr(label)).Tooltip(tr(tooltip)).OnClick(handler(run))
	button.Style(iconButtonSize(), iconFrame(), classicBevel(true))
	button.Children(func() {
		ui.Icon(icon).Style(s.FontSize(13))
	})
	return button
}

// commitHeaderCountWidth is the title row width below which a commit list
// leaves out its count, which is not a button and so has no "⋯" entry.
const commitHeaderCountWidth = float32(250)

func headerHasRoomForCount(row ui.Reader[ui.Size]) bool {
	width := row.Get().Width
	return width <= 0 || width >= commitHeaderCountWidth
}

// The narrowest title rows that fit the mode switch with its open half named
// beside the "⋯" and collapse buttons.
const (
	graphHeaderNameWidth   = float32(176)
	historyHeaderNameWidth = float32(192)
)

// commitFilterButton opens a commit list's filter. While a filter narrows the
// list it is filled with the accent, so a short list says why it is short at a
// glance, without the filter having to be opened first.
func commitFilterButton(tooltip string, active func() bool, run func()) ui.Element {
	return filterButton("Filter commits", tooltip, 14, 13, 3, active, run)
}

// filterButton is the one filter control of every list and search: filled with
// the accent while a filter is in force, plain otherwise. size is the icon's
// size when lit, rest when not.
func filterButton(label, tooltip string, size, rest, pad float32, active func() bool, run func()) ui.Element {
	on := liveBool(active)
	button := navButton("")
	// The applied state is exposed as a pressed toggle, so assistive
	// technology reports it too, while the name stays the control's own.
	button.Label(tr(label)).Tooltip(tr(tooltip)).Checked(on).OnClick(handler(run))
	button.Style(iconButtonSize(), iconFrame(), classicBevel(true), s.Dynamic(func() s.Attr {
		if on() {
			return s.Of(s.Background(onFill()), s.BorderWidth(1), s.BorderColor(onFill()),
				s.Hover(s.Background(onFillHover())))
		}
		return s.Hover(s.Background(s.Palette.SurfaceHover))
	}))
	button.Children(func() {
		ui.Icon(filterIcon).Style(s.Dynamic(func() s.Attr {
			if on() {
				return s.Of(s.FontSize(size), s.TextColor(s.Palette.AccentText))
			}
			return s.FontSize(rest)
		}))
	})
	return button
}

// commitCountBadge shows how many commits a list holds. When another page is
// waiting below, its tooltip says so, since the number is how far the list has
// loaded, not how many commits there are.
func commitCountBadge(state func() (count int, more bool)) ui.Element {
	return pillBadge(live(func() string {
		count, _ := state()
		return strconv.Itoa(count)
	})).Tooltip(live(func() string {
		count, more := state()
		if more {
			return trf("%d commits loaded so far. Scroll down to load more, or use the filter to search the commit history.", count)
		}
		return trf("%d commits shown.", count)
	}))
}

// clearFilterButton clears every field of a commit list's filter. A list shows
// it beside the filter button only while a filter narrows it.
func clearFilterButton(tooltip string, run func()) ui.Element {
	return commitHeaderButton("Clear all filters", tooltip, closeIcon, run)
}

// listRefresh describes the refresh button of a list header. The zero value
// draws none.
type listRefresh struct {
	label   string
	tooltip string
	busy    func() bool
	run     func()
}

// listRefreshButton is the one refresh control every list page carries. It is an
// icon only, the same size everywhere, and the first button of the header's
// action cluster, so it is where the eye expects it on every page.
func listRefreshButton(r listRefresh) {
	if r.run == nil {
		return
	}
	flatIconButton(r.label, r.tooltip, refreshIcon, 14, 4, r.busy, r.run)
}

// repositoryRefresh is the refresh of a list read from the repository
// snapshot: it re-reads the repository and rests while that read runs.
func (a *app) repositoryRefresh(label, tooltip string) listRefresh {
	return listRefresh{label: label, tooltip: tooltip, busy: func() bool { return a.actionBusy }, run: a.beginRefresh}
}

// commitRefreshButton puts the repository refresh the header offers where the
// commits are, so a list that looks stale can be re-read in place. It rests
// while that refresh runs, like the header button.
func (a *app) commitRefreshButton() {
	listRefreshButton(a.repositoryRefresh("Refresh commits", "Reload the commit list"))
}

// loadingPane centers one spinner and its message in the pane's remaining
// space. Inline progress in toolbars, forms, and footers deliberately stays
// compact instead of using this full-pane placeholder.
// It waits for the read to prove slow: until then the pane is simply empty, so
// switching between quick reads does not flicker.
func loadingPane(label, message string) {
	afterDelay(func() { loadingPaneNow(label, message) }, func() {
		ui.Column().Style(s.Grow(1))
	})
}

// loadingPaneNow is loadingPane for a caller that has already waited.
func loadingPaneNow(label, message string) {
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
		ui.Spinner().Label(tr(label))
		ui.Text(tr(message)).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center), s.AlignSelf(s.Center))
	})
}

// paneTitle is a section column's heading: its icon and its name.
func paneTitle(icon *ui.SVG, title string) {
	ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
		ui.Icon(icon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent))
		ui.Text(tr(title)).Style(s.FontWeight(s.Bold))
	})
}

// dialogSecondaryButton keeps dismissal and alternative actions quiet while
// keeping their button border, hit target, and keyboard focus ring.
func dialogSecondaryButton(label string) ui.Element {
	return navButton(label).Style(s.Background(s.Transparent),
		s.Hover(s.Background(s.Palette.SurfaceHover)), s.Pressed(s.Background(s.Palette.SurfacePressed)))
}

// externalLinkButton makes a button that opens a web page: the arrow says that it
// leaves the app, and the tooltip where to. base is how the button looks.
func externalLinkButton(base func(string) ui.Element, label, address string) ui.Element {
	return webPageButton(base, externalLinkIcon, label, address)
}

// webPageButton is externalLinkButton with the mark of the site it leads to.
func webPageButton(base func(string) ui.Element, icon *ui.SVG, label, address string) ui.Element {
	button := base("").Label(label).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))
	if address != "" {
		button.Tooltip(address)
	}
	return button.Children(func() {
		ui.Icon(icon).Style(s.FontSize(13), s.NoShrink(true))
		ui.Text(label).Style(s.SingleLine(true))
	})
}

// repositoryFormModal gives repository-creation forms one shared dialog
// frame: a recognizable action header, background input blocking, and
// Escape/outside-click dismissal. The caller builds only its specific body.
// The dialog shows while *open is true; body is made each time it opens.
func (a *app) repositoryFormModal(open *bool, width float32, title, subtitle string,
	icon *ui.SVG, body func()) {
	a.repositoryFormModalUnder(open, nil, width, title, subtitle, icon, body, nil, nil)
}

// repositoryFormModalWith is repositoryFormModal with a hook that sees the
// modal's backdrop, for a shortcut the form needs while it is open.
func (a *app) repositoryFormModalWith(open *bool, width float32, title, subtitle string,
	icon *ui.SVG, body func(), onBackdrop func(back ui.Element)) {
	a.repositoryFormModalUnder(open, nil, width, title, subtitle, icon, body, onBackdrop, nil)
}

// repositoryFormModalClosable is repositoryFormModal with onClose called for
// every dismissal (Escape, the close button, a press outside, or Cancel), so a
// dialog that owns background work can stop it and clear its busy state.
func (a *app) repositoryFormModalClosable(open *bool, width float32, title, subtitle string,
	icon *ui.SVG, body func(), onClose func()) {
	a.repositoryFormModalUnder(open, nil, width, title, subtitle, icon, body, nil, onClose)
}

// repositoryFormModalUnder is for a dialog that opens others over itself:
// while covered reports true, a press outside its panel belongs to the one on
// top and does not close it.
func (a *app) repositoryFormModalUnder(open *bool, covered func() bool, width float32, title, subtitle string,
	icon *ui.SVG, body func(), onBackdrop func(back ui.Element), onClose func()) {
	shown := func() bool { return *open }
	closeForm := func() {
		*open = false
		if onClose != nil {
			onClose()
		}
	}
	modalOverlay(shown, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		if onBackdrop != nil {
			onBackdrop(back)
		}
		back.OverlayShortcut(0, ui.KeyEscape, handler(closeForm))
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr(title))
			panel.Style(s.Width(width), s.MaxWidth(s.Percent(92)), s.Padding(22), s.Gap(16),
				s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) }))
			panel.OnPressOutside(handler(func() {
				if covered == nil || !covered() {
					closeForm()
				}
			}))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Box().Style(s.Width(34), s.Height(34), cornerRadius(9), s.Align(s.Center), s.Justify(s.Center),
						s.Background(s.Palette.Accent.Alpha(0.14))).Children(func() {
						ui.Icon(icon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
					})
					ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
						ui.Text(tr(title)).Style(s.FontSize(17), s.FontWeight(s.Bold))
						if subtitle != "" {
							ui.Text(tr(subtitle)).Style(s.TextColor(s.Palette.TextMuted),
								themed(func(t *ui.Theme) s.Attr { return s.FontSize(t.FontSize - 1) }))
						}
					})
					iconButton("Close "+title, "Escape", closeIcon, nil, closeForm)
				})
				body()
			})
		})
	})
}

// repoName is the last element of a repository path, which the picker's cards
// show as their title.
func repoName(path string) string {
	if location, err := workspace.Parse(path); err == nil && location.IsRemote() {
		return location.Base()
	}
	clean := strings.TrimRight(path, string(filepath.Separator))
	name := filepath.Base(clean)
	if name == "." || name == string(filepath.Separator) || name == "" {
		return clean
	}
	return name
}

// clockSkew is how many seconds ahead of this clock a timestamp may be and
// still read "just now"; past that it is said to be in the future.
const clockSkew = 60

// relTime renders a Unix timestamp as a compact age like "3h ago".
func relTime(unix int64) string {
	if unix <= 0 {
		return ""
	}
	age := timeNow() - unix
	switch {
	case age < -clockSkew:
		return tr("in the future")
	case age < 60:
		return tr("just now")
	case age < 3600:
		return humanizeCount(age/60, "min")
	case age < 86400:
		return humanizeCount(age/3600, "h")
	case age < 7*86400:
		return humanizeCount(age/86400, "d")
	case age < 30*86400:
		return humanizeCount(age/(7*86400), "w")
	case age < 365*86400:
		return humanizeCount(age/(30*86400), "mo")
	default:
		return humanizeCount(age/(365*86400), "y")
	}
}

func humanizeCount(value int64, unit string) string {
	// Keep the compact English abbreviations used in dense repository lists.
	// Other languages need complete units and, for Spanish and French, real
	// singular/plural agreement instead of an English-style suffix.
	if currentLanguage == defaultLanguage {
		return trf("%d%s ago", value, tr(unit))
	}
	singular := value == 1
	switch unit {
	case "min":
		if singular {
			return trf("%d minute ago", value)
		}
		return trf("%d minutes ago", value)
	case "h":
		if singular {
			return trf("%d hour ago", value)
		}
		return trf("%d hours ago", value)
	case "d":
		if singular {
			return trf("%d day ago", value)
		}
		return trf("%d days ago", value)
	case "w":
		if singular {
			return trf("%d week ago", value)
		}
		return trf("%d weeks ago", value)
	case "mo":
		if singular {
			return trf("%d month ago", value)
		}
		return trf("%d months ago", value)
	case "y":
		if singular {
			return trf("%d year ago", value)
		}
		return trf("%d years ago", value)
	default:
		return trf("%d%s ago", value, tr(unit))
	}
}

// secondaryRowColor picks the secondary-text color for a list row: dimmed
// normally, and opaque against the accent fill when the row is selected.
func secondaryRowColor(theme *ui.Theme, row ui.ListRow) s.Color {
	if row.Selected() {
		return theme.AccentText
	}
	return theme.TextMuted
}

// commitMetaStyle is the line under or beside a commit's subject: smaller and
// fainter than the subject, so the subjects are what a list is scanned by.
func commitMetaStyle(row ui.ListRow) s.Attr {
	color := themed(func(t *ui.Theme) s.Attr {
		if row.Selected() {
			return s.TextColor(t.AccentText)
		}
		return s.TextColor(t.TextMuted.Alpha(0.72))
	})
	return s.Of(color, smallText(1))
}

// rowActionIconSize sizes a row's action glyphs to fit within a line of text.
// The glyphs appear on hover, so one taller than the line would grow the row
// the moment the pointer landed on it, and shrink it again on the way out.
// Scaling with the font keeps every row the same height at any font size the
// settings offer.
func rowActionIconSize(theme *ui.Theme) float32 {
	return min(max(theme.FontSize-1, 8), 13)
}

// rowActionIconSizeCompact is rowActionIconSize for the commit rows, whose
// action bar is denser and sits on the subject's line.
func rowActionIconSizeCompact(theme *ui.Theme) float32 {
	return min(max(theme.FontSize-2, 7), 12)
}

// collapsedRailBackground is the face of the slim rail a collapsed pane leaves
// behind. In a dark theme the islands' backdrop is half black, which made the
// rail read as a hole in the window; here it stays nearer the theme's own color.
func collapsedRailBackground(theme *ui.Theme) s.Color {
	// On a classic desktop the backdrop is the teal of the desktop itself: the
	// rail is a bar of the window, so it takes the panels' own face.
	if classicDesktop(theme) {
		return theme.Background
	}
	if theme.Dark {
		return theme.Background.Mix(black, 0.15)
	}
	return islandBackdrop(theme)
}

// bareIconButton is an icon button with no border and no face at all, until the
// pointer is over it: a cancel beside a line of status text.
func bareIconButton(label, tooltip string, icon *ui.SVG, run func()) ui.Element {
	button := navButtonBase().Label(tr(label)).Tooltip(tr(tooltip)).OnClick(handler(run))
	button.Style(s.Padding(3), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius)) }),
		s.Hover(s.Background(s.Palette.SurfaceHover)))
	button.Children(func() { ui.Icon(icon).Style(s.FontSize(12), s.TextColor(s.Palette.Text)) })
	return button
}

// tabIconButton is flatIconButton without the frame and face the classic
// themes give a quiet button: only the glyph, with a tint under the pointer. A
// tab's own rename, search and close buttons wear it, so a row of tabs does not
// read as a row of boxed buttons.
func tabIconButton(label, tooltip string, icon *ui.SVG, size float32, disabled func() bool, run func()) ui.Element {
	button := navButtonBase().Style(iconButtonSize(),
		themed(func(t *ui.Theme) s.Attr {
			if currentChrome().square {
				return s.Radius(0)
			}
			return s.Radius(t.Radius)
		}),
		s.Hover(s.Background(s.Palette.SurfaceHover)))
	button.Label(tr(label)).Tooltip(tr(tooltip)).Disabled(liveBool(disabled)).OnClick(handler(run))
	button.Children(func() {
		ui.Icon(icon).Style(s.FontSize(size), s.TextColor(s.Palette.Text))
	})
	return button
}

// quietButton is a borderless button that takes a face only under the pointer.
func quietButton(pad float32) ui.Element {
	button := navButtonBase()
	// Every quiet button has the same footprint whatever its glyph, so a bar of
	// them lines up; the classic themes also give it the frame of a framed one.
	button.Style(iconButtonSize(),
		themed(func(t *ui.Theme) s.Attr {
			if currentChrome().square {
				return s.Radius(0)
			}
			return s.Radius(t.Radius)
		}),
		iconFrame(), classicBevel(true), s.Hover(s.Background(s.Palette.SurfaceHover)))
	return button
}

// modalOverlay shows an overlay while the app's state says so.
func modalOverlay(shown func() bool, content func()) {
	ui.Show(live(shown), func() { ui.Overlay(content) })
}

// modalBackdrop is the dimmed, input-blocking ground a dialog centers on.
func modalBackdrop() ui.Element {
	return smoothBackdrop(ui.Row()).Modal().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
		s.Justify(s.Center), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35)))
}

// iconButton is a compact panel button showing an icon, with an accessible
// label and the same Tooltip in enabled and disabled states.
func iconButton(label, tooltip string, icon *ui.SVG, disabled func() bool, run func()) ui.Element {
	return renderActionControl(actionControl{
		label: label, tooltip: tooltip, icon: icon, disabledWhen: disabled, run: run,
	}, false)
}

// syncIconButton is iconButton for a fetch, pull or push. Its icon stays as it is
// while that runs: the header already tells of it.
func syncIconButton(label, tooltip string, icon *ui.SVG, disabled func() bool, run func()) ui.Element {
	return renderActionControl(actionControl{
		label: label, tooltip: tooltip, icon: icon, disabledWhen: disabled, still: true, run: run,
	}, false)
}

// busyIconButton is iconButton whose icon turns while busy says so.
func busyIconButton(label, tooltip string, icon *ui.SVG, disabled, busy func() bool, run func()) ui.Element {
	return renderActionControl(actionControl{
		label: label, tooltip: tooltip, icon: icon, disabledWhen: disabled, busyWhen: busy, run: run,
	}, false)
}

// rowIconButton is a small action in a panel's heading.
func rowIconButton(label, tooltip string, icon *ui.SVG, run func()) ui.Element {
	// The same button as the toolbar's icon buttons, only smaller: its face,
	// border and raised edge follow the theme's settings.
	button := navButton("").Label(tr(label)).Tooltip(tr(tooltip)).OnClick(handler(run))
	button.Style(s.Padding(rowIconButtonPadding), iconFrame(), classicBevel(true))
	button.Children(func() {
		ui.Icon(icon).Style(themed(func(t *ui.Theme) s.Attr { return s.FontSize(rowActionIconSize(t)) }))
	})
	return button
}

// listRowActions keeps a list row's buttons together, nearer each other than to
// the rest of the row.
func listRowActions(buttons func()) {
	ui.Row().Style(s.Align(s.Center), s.Gap(2), s.NoShrink(true)).Children(buttons)
}

// listRowButton is a list row's action: a bare glyph in the row's own ink, so
// that the row's name stays what is read first, with a face only under the
// pointer. An action that loses work turns red there. selected reports whether
// the row is chosen.
func listRowButton(label, tooltip string, icon *ui.SVG, selected func() bool, loses bool, run func()) ui.Element {
	button := navButtonBase().Label(tr(label)).Tooltip(tr(tooltip)).OnClick(handler(run))
	button.Style(s.Padding(listRowButtonPadding), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
		themed(func(t *ui.Theme) s.Attr {
			ink, over := t.Text.Alpha(0.8), t.Text
			if selected() {
				ink, over = t.AccentText, t.AccentText
			}
			face, pressed := over.Alpha(0.16), over.Alpha(0.28)
			if loses {
				face = t.Resolve(t.Danger)
				pressed = face.Mix(s.Hex("#000000"), 0.2)
				over = readableOnFace(face)
			}
			return s.Of(s.Radius(chromeRadius(5)), s.TextColor(ink),
				s.Hover(s.Background(face), s.TextColor(over)), s.Pressed(s.Background(pressed), s.TextColor(over)))
		}))
	button.Children(func() {
		// Bare and thin, a glyph faded into a colored row: it is larger and
		// bolder than a framed button's.
		ui.Icon(boldIcon(icon)).Style(themed(func(t *ui.Theme) s.Attr { return s.FontSize(rowActionIconSize(t) + 2) }))
	})
	return button
}

// listRowButtonPadding leaves the face room around the glyph; the button still
// fits the line of a row that keeps rowIconButtonHeight for it.
const listRowButtonPadding = 2

var (
	compactIconStyle = iconButtonSize()
	compactTextStyle = s.Of(s.Height(26), s.Padding(2, 8), s.Align(s.Center), s.Justify(s.Center))
	smallIconStyle   = iconButtonSize()
	smallTextStyle   = s.Of(s.Height(24), s.Padding(1, 6), s.Align(s.Center), s.Justify(s.Center))
)

// pressOnBackdrop runs dismiss for a press on a dialog's backdrop. Unlike
// OnPressOutside on the panel, a press in a context menu opened from inside the
// dialog is not one: such a menu is drawn above the window, attached to
// nothing.
func pressOnBackdrop(back, panel ui.Element, dismiss func()) {
	inPanel := false
	panel.OnPressInside(safeEvent0(func() { inPanel = true }))
	back.OnPressInside(safeEvent0(func() {
		if !inPanel {
			dismiss()
		}
		inPanel = false
	}))
}

// actionSpinnerDelay is how long an action runs before its button swaps its
// icon for a spinner: a quick action never flickers, a slow one, such as
// staging thousands of files, shows that it is working.
const actionSpinnerDelay = 250 * time.Millisecond

// flatActionButton is flatIconButton for a button that starts a repository
// action. While that action runs past actionSpinnerDelay, a spinner takes the
// icon's place on this button, so the click visibly did something.
func (a *app) flatActionButton(label, tooltip string, icon *ui.SVG, size, pad float32, disabled func() bool, run func()) ui.Element {
	button := quietButton(pad)
	button.Label(tr(label)).Tooltip(tr(tooltip)).Disabled(liveBool(disabled))
	button.OnClick(handler(func() {
		run()
		if a.actionBusy {
			a.actionSource, a.actionSourceStart = label, a.actionStarted
			// Nothing else changes when the delay passes, so ask for a repaint.
			safeAfterFunc(actionSpinnerDelay+10*time.Millisecond, func() { a.update(func() {}) })
		}
	}))
	working := live(func() bool {
		trackUI()
		return a.actionBusy && a.actionSource == label && a.actionStarted.Equal(a.actionSourceStart) &&
			time.Since(a.actionStarted) >= actionSpinnerDelay
	})
	button.Children(func() {
		ui.DynamicOn(working, func(busy bool) {
			if busy {
				ui.Spinner().Style(s.FontSize(size), s.TextColor(s.Palette.Text)).Label(tr("Working"))
				return
			}
			ui.Icon(icon).Style(s.FontSize(size), s.TextColor(s.Palette.Text))
		})
	})
	return button
}
