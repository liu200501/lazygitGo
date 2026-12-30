package app

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// groupedNumber writes n with thousands separators: 12,345.
func groupedNumber(n int) string {
	text := strconv.Itoa(max(n, -n))
	for index := len(text) - 3; index > 0; index -= 3 {
		text = text[:index] + "," + text[index:]
	}
	if n < 0 {
		text = "-" + text
	}
	return text
}

// heatColor is the shade of one heat-map square.
func heatColor(theme *ui.Theme, level int) s.Color {
	switch level {
	case 0:
		return theme.Border.Alpha(0.45)
	case 1:
		return theme.Accent.Alpha(0.30)
	case 2:
		return theme.Accent.Alpha(0.50)
	case 3:
		return theme.Accent.Alpha(0.75)
	}
	return theme.Accent
}

func (a *app) cockpitHeatmapVisible() bool {
	insights := &a.cockpit.insights
	return !a.cockpit.contributors.unavailable && insights.heatErr == "" &&
		(!insights.heatLoaded || insights.heatTotal > 0 && len(insights.heatmap.Weeks) > 0 || insights.heatYear != 0)
}

// cockpitHeatmapCard draws the commits of the last weeks as one square per day,
// a week to a column, with the busiest day and the longest streak beside it.
func (a *app) cockpitHeatmapCard(width func() float32) {
	// The page's arrangement key determines whether this card is mounted.
	if !a.cockpitHeatmapVisible() {
		return
	}
	insights := &a.cockpit.insights
	loaded := live(func() bool { return insights.heatLoaded })
	line := func() bool { return insights.heatmapLine }
	a.cockpitCardWithActions("heatmap", "Commit activity", historyIcon, func() {
		ui.Show(loaded, func() {
			a.cockpitYearButton()
			a.cockpitFlatPicker(branchPickerSpec{
				shown: func() string { return a.branchPickerText(insights.heatSel, insights.heatSelLabel) },
				label: tr("Branch for Commit activity"), placeholder: tr("All branches"),
				choices: a.contributorBranchChoices, choose: a.selectHeatBranch,
			})
			cockpitToggleGroup(func() {
				cockpitViewToggle("Show commits as a grid of days", heatGridIcon, func() bool { return !line() },
					func() { insights.heatmapLine = false })
				cockpitViewToggle("Show commits as a line over the weeks", lineChartIcon, line,
					func() { insights.heatmapLine = true })
			})
		})
	}, func() {
		ui.Show(loaded, func() {
			type chartState struct {
				version time.Time
				fit     int
				line    bool
			}
			ui.DynamicOn(live(func() chartState {
				return chartState{insights.heatLoadedAt, max(13, int((width()-120)/heatCellStep)), line()}
			}), func(chart chartState) {
				heat := insights.heatmap
				weeks := heat.Weeks[max(len(heat.Weeks)-chart.fit, 0):]
				if chart.line {
					a.cockpitHeatLine(weeks, heatCellStep)
					ui.Box().Style(s.Height(cockpitActivityRowExtra), s.NoShrink(true))
				} else {
					a.cockpitHeatGrid(weeks, heat.Max)
				}
				a.cockpitHeatSummary(heat, insights.heatShown, chart.line)
			})
		}, func() {
			cockpitLoading(tr("Reading the history…"), 130)
		})
	})
}

// cockpitYearButton chooses the calendar year the card shows: this one, and
// each one back to the year of the first commit.
func (a *app) cockpitYearButton() {
	label := tr("Year for Commit activity")
	button := navButtonBase().Label(label).
		Tooltip(live(func() string { return label + " · " + strconv.Itoa(a.heatmapYear()) }))
	button.Style(s.Padding(4, 8), s.Gap(6), s.Align(s.Center), cockpitRadius(0), s.NoShrink(true),
		s.Hover(s.Background(s.Palette.SurfaceHover)))
	button.PopoverMenuButton(safeEvent(func(m *ui.Menu) {
		for _, year := range a.heatmapYears() {
			m.Item(strconv.Itoa(year)).Checked(year == a.heatmapYear()).OnClick(handler(func() { a.selectHeatYear(year) }))
		}
	}))
	keepStopArrows(button)
	button.Children(func() {
		ui.Text(live(func() string { return strconv.Itoa(a.heatmapYear()) })).
			Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		ui.Icon(chevronDownIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	})
}

const (
	heatCell     = 11
	heatCellGap  = 3
	heatCellStep = heatCell + heatCellGap
)

func (a *app) cockpitHeatGrid(weeks [][7]heatDay, most int) {
	dayNames := []string{tr("Mon"), "", tr("Wed"), "", tr("Fri"), "", ""}
	ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Grow(1), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Gap(6),
		s.Padding(cockpitActivityRowExtra/2, 0)).Children(func() {
		ui.Column().Style(s.Gap(heatCellGap), s.Padding(15, 0, 0, 0), s.NoShrink(true)).Children(func() {
			for _, name := range dayNames {
				ui.Box().Style(s.Height(heatCell), s.Width(26)).Children(func() {
					if name != "" {
						ui.Text(name).Style(smallText(3), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
					}
				})
			}
		})
		ui.Column().Style(s.Gap(3)).Children(func() {
			cockpitHeatMonths(len(weeks), func(i int) time.Time { return weeks[i][0].Date }, heatCellStep)
			ui.Row().Style(s.Gap(heatCellGap)).Label(tr("Commits per day")).Children(func() {
				for _, week := range weeks {
					ui.Column().Style(s.Gap(heatCellGap)).Children(func() {
						for _, day := range week {
							box := ui.Box().Style(s.Width(heatCell), s.Height(heatCell), cornerRadius(2))
							if !day.InRange {
								continue
							}
							box.Style(themed(func(t *ui.Theme) s.Attr {
								return s.Background(heatColor(t, heatLevel(day.Count, most)))
							})).Tooltip(day.Date.Format("2006-01-02") + " · " + contributorCountLabel(day.Count))
							if day.Count > 0 {
								box.OnClick(handler(func() { a.openHeatDay(day.Date) }))
							}
						}
					})
				}
			})
		})
	})
}

func cockpitHeatMonths(count int, date func(int) time.Time, step float32) {
	ui.Row().Style(s.Height(12)).Children(func() {
		for start := 0; start < count; {
			day := date(start)
			end := start + 1
			for end < count && date(end).Month() == day.Month() {
				end++
			}
			ui.Box().Style(s.Width(float32(end-start)*step), s.Height(12), s.Overflow(s.Clip)).Children(func() {
				if end-start >= 2 {
					ui.Text(i18n.MonthLabel(day, currentLanguage)).Style(smallText(3), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				}
			})
			start = end
		}
	})
}

func (a *app) cockpitHeatSummary(heat commitHeatmap, year int, line bool) {
	ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
		cockpitChip(trf("%[1]s commits in %[2]d", groupedNumber(heat.Total), year), s.Palette.Success, nil)
		cockpitChip(trf("%d active days", heat.ActiveDays), s.Palette.TextMuted, nil)
		if heat.LongestStreak > 1 {
			cockpitChip(trf("longest streak %d days", heat.LongestStreak), s.Palette.TextMuted, nil)
		}
		if heat.Busiest.Count > 0 {
			busiest := heat.Busiest.Date
			cockpitChipButton(trf("busiest day %s · %d commits", busiest.Format("2006-01-02"), heat.Busiest.Count),
				s.Palette.TextMuted, func() { a.openHeatDay(busiest) })
		}
		if line {
			return
		}
		ui.Spacer()
		// The legend is one piece: a line with no room for it takes all of it
		// to the next one.
		ui.Row().Style(s.NoShrink(true), s.NoWrap(true), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(tr("Less")).Style(smallText(2), s.TextColor(s.Palette.TextMuted))
			for level := 0; level <= 4; level++ {
				ui.Box().Style(s.Width(heatCell), s.Height(heatCell), cornerRadius(2),
					themed(func(t *ui.Theme) s.Attr { return s.Background(heatColor(t, level)) }))
			}
			ui.Text(scaleMoreLabel()).Style(smallText(2), s.TextColor(s.Palette.TextMuted))
		})
	})
}

// cockpitActivityRowExtra is the height added to the Commit activity and
// Languages row. cockpitActivityRowMinHeight keeps the row tall enough for the
// grid, its header and the chips whatever share of the window it is dealt.
const cockpitActivityRowMinHeight = 215
const cockpitActivityRowExtra = 24

// cockpitBranchHealthCard lists the branches that may need care: merged ones
// that can go, stale ones and ones far behind the default branch.
func (a *app) cockpitBranchHealthCard() {
	insights := &a.cockpit.insights
	actions := func() {
		cockpitTextLink(tr("All"), tr("Open Branches"), func() string { return tr("Open the Branches page") },
			func() { a.setWorkspaceTab(sectionBranches) })
	}
	type shape struct {
		loaded      bool
		err, groups string
		category    int
	}
	ui.Show(live(func() bool { return !insights.healthUnavailable }), func() {
		a.cockpitCardWithActions("branch-health", "Branch health", branchesIcon, actions, func() {
			ui.DynamicOn(live(func() shape {
				now := shape{loaded: insights.healthLoaded, err: insights.healthErr, category: insights.healthCategory}
				var groups strings.Builder
				fmt.Fprint(&groups, insights.health.Default)
				for index, group := range insights.health.Groups {
					for _, branch := range group {
						fmt.Fprintf(&groups, "|%d %s %d %d", index, branch.Name, branch.Behind, branch.LastCommit)
					}
				}
				now.groups = groups.String()
				return now
			}), func(shape) { a.cockpitBranchHealth() })
		})
	})
}

func (a *app) cockpitBranchHealth() {
	insights := &a.cockpit.insights
	theme := ui.Untrack(ui.Current().Theme)
	switch {
	case insights.healthErr != "":
		ui.Text(tr("Could not read the branches")).Style(s.FontWeight(s.Bold), smallText(1))
		ui.Text(insights.healthErr).Style(s.TextColor(s.Palette.Danger), smallText(1))
		return
	case !insights.healthLoaded:
		cockpitLoading(tr("Reading the branches…"), 130)
		return
	}
	health := insights.health
	// Three short tabs: the number and one word. What each group means (and
	// its threshold) is in its tooltip, so the card stays quiet when nothing
	// needs care.
	categories := []struct {
		name    string
		meaning string
		color   s.Color
	}{
		{tr("Merged"), tr("merged — safe to delete"), s.Palette.Success},
		{tr("Stale"), trf("stale (%d+ days)", branchStaleDays), s.Palette.Warning},
		{tr("Far behind"), trf("far behind (%d+ commits)", branchFarBehindAfter), s.Palette.Danger},
	}
	// A group with nothing in it cannot be chosen, and the list never opens on
	// an empty one while another has branches.
	selected := min(max(insights.healthCategory, 0), len(categories)-1)
	first := -1
	for index := range categories {
		if len(health.Groups[index]) > 0 {
			first = index
			break
		}
	}
	if first < 0 {
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(6)).Children(func() {
			ui.Icon(commitIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Success))
			ui.Text(tr("All branches are healthy")).Style(smallText(1), s.TextColor(s.Palette.TextMuted))
		})
		return
	}
	if len(health.Groups[selected]) == 0 {
		selected = first
	}
	// Left: the groups as a vertical tab list. Right: the chosen group's
	// branches, each opening in Branches. A row says only what matters for its
	// group: how old, or how far behind.
	now := time.Now()
	rounded := themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })
	cockpitCentered(false, func() {
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Grow(1), s.Align(s.Stretch), s.Gap(10)).Children(func() {
			ui.Column().Label(tr("Branch groups")).Style(s.Width(150), s.NoShrink(true), s.Gap(2), s.Justify(s.SpaceEvenly)).Children(func() {
				for index, category := range categories {
					count := len(health.Groups[index])
					active := selected == index
					// Every tab has the same layout: dot, name, then the count at the
					// right edge, so the three line up whatever their state.
					tab := navButtonBase().Label(fmt.Sprintf("%d %s", count, category.name)).Tooltip(category.meaning).
						Selected(active).Disabled(count == 0).OnClick(handler(func() { insights.healthCategory = index }))
					tab.Style(s.Width(s.Fill), s.MinWidth(0), s.Height(32), s.Gap(8), s.Padding(0, 10), s.Align(s.Center), rounded)
					switch {
					case active:
						tab.Style(s.Background(category.color.Alpha(0.14)), s.Checked(s.Background(category.color.Alpha(0.14)), s.TextColor(s.Palette.Text)))
					case count > 0:
						tab.Style(s.Hover(s.Background(s.Palette.SurfaceHover)))
					}
					tab.Children(func() {
						dot, label, number := category.color, s.Palette.Text, s.Palette.TextMuted
						if count == 0 {
							dot, label = s.Palette.TextMuted.Alpha(0.35), s.Palette.TextMuted.Alpha(0.6)
						}
						if active {
							number = category.color
						}
						ui.Box().Style(s.Width(8), s.Height(8), cornerRadius(4), s.Background(dot), s.NoShrink(true))
						ui.Text(category.name).Style(smallText(1), s.TextColor(label), s.SingleLine(true), s.Width(0), s.Grow(1), s.MinWidth(0))
						ui.Text(fmt.Sprintf("%d", count)).Style(smallText(1), s.FontWeight(s.Bold), s.TextColor(number), s.SingleLine(true), s.NoShrink(true))
					})
				}
			})
			ui.Box().Style(s.Width(1), s.AlignSelf(s.Stretch), s.Background(s.Palette.Border.Alpha(0.6)), s.NoShrink(true))
			// Keep the card's height independent of the chosen category; the
			// ScrollView shows a scrollbar when the branches do not all fit.
			ui.ScrollView().Label(tr("Branch health branches")).Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(158), s.MaxHeight(158)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.MinWidth(0)).Children(func() {
					for _, branch := range health.Groups[selected] {
						row := navButtonBase().Role(ui.RoleOption).Label(branch.Name).
							OnClick(handler(func() { a.revealBranch(branch.Name) }))
						row.Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(8), s.Padding(4, 6), s.Align(s.Center), s.NoShrink(true), rounded,
							s.Hover(s.Background(s.Palette.SurfaceHover)))
						row.Children(func() {
							ui.Icon(branchIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
							ui.Text(branch.Name).Tooltip(branch.Name).Style(s.SingleLine(true), s.Width(0), s.Grow(1), s.MinWidth(0))
							detail := cockpitBranchAge(branch.LastCommit, now)
							behind := selected == branchCategoryBehind && branch.Behind > 0
							if behind {
								detail = health.Default
							}
							ui.Text(detail).Style(smallText(2), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.NoShrink(true))
							if behind {
								countView(arrowDownIcon, strconv.Itoa(branch.Behind),
									trf("Commits on %s that this branch does not have.", health.Default), s.TextColor(s.Palette.Warning), theme.FontSize-1)
							}
						})
					}
				})
			})
		})
	})
}

func (a *app) localBranch(name string) (repository.Branch, bool) {
	for _, branch := range a.snapshot.Branches {
		if branch.Name == name {
			return branch, true
		}
	}
	return repository.Branch{}, false
}

// cockpitBranchAge says how long ago a branch's newest commit was.
func cockpitBranchAge(unix int64, now time.Time) string {
	if unix <= 0 {
		return ""
	}
	days := int(now.Sub(time.Unix(unix, 0)).Hours() / 24)
	switch {
	case days < 1:
		return tr("today")
	case days < 60:
		return trf("%d days ago", days)
	case days < 730:
		return trf("%d months ago", days/30)
	}
	return trf("%d years ago", days/365)
}

// cockpitToggleGroup frames a card's view toggles as one group, like the
// layout switch in the header, so it is clear they choose between views.
func cockpitToggleGroup(body func()) {
	ui.Row().Style(s.Align(s.Center), s.Gap(2), s.Padding(2), s.NoShrink(true),
		s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), cornerRadius(7)).Children(body)
}

// cockpitViewToggle is a small icon button choosing between views of a card;
// the shown one is marked.
func cockpitViewToggle(label string, icon *ui.SVG, active func() bool, run func()) {
	flatToggleIconButton(label, label, icon, 15, 4, liveBool(active), run)
}

// heatLineDailyWeeks is how many weeks or fewer a zoomed line shows a point
// per day for.
const heatLineDailyWeeks = 12

// cockpitHeatLine draws the commits of each week as an area under a line, one
// point per week, lined up with the month names the grid would have.
func (a *app) cockpitHeatLine(weeks [][7]heatDay, step float32) {
	if len(weeks) == 0 {
		return
	}
	insights := &a.cockpit.insights
	type weekRange struct{ first, end int }
	ui.DynamicOn(live(func() weekRange {
		if insights.lineZoomed && insights.lineFirst >= 0 && insights.lineFirst < insights.lineLast && insights.lineLast < len(weeks) {
			return weekRange{insights.lineFirst, insights.lineLast + 1}
		}
		return weekRange{0, len(weeks)}
	}), func(shown weekRange) {
		daily := shown.end-shown.first != len(weeks) && shown.end-shown.first <= heatLineDailyWeeks
		points := heatLinePoints(weeks[shown.first:shown.end], daily)
		if len(points) > 0 {
			a.cockpitHeatPlot(points, len(weeks), float32(len(weeks))*step, daily)
		}
	})
}

type heatLinePoint struct {
	date  time.Time
	count int
}

func heatLinePoints(weeks [][7]heatDay, daily bool) []heatLinePoint {
	var points []heatLinePoint
	for _, week := range weeks {
		if daily {
			for _, day := range week {
				if day.InRange {
					points = append(points, heatLinePoint{day.Date, day.Count})
				}
			}
			continue
		}
		total := 0
		for _, day := range week {
			total += day.Count
		}
		points = append(points, heatLinePoint{week[0].Date, total})
	}
	return points
}

func (a *app) cockpitHeatPlot(points []heatLinePoint, weekCount int, width float32, daily bool) {
	const height = 98
	maxCount := 1
	for _, point := range points {
		maxCount = max(maxCount, point.count)
	}
	periodDays := 7
	if daily {
		periodDays = 1
	}
	step := width / float32(len(points))
	insights := &a.cockpit.insights
	ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Justify(s.Center), s.Align(s.Start), s.Gap(6)).Children(func() {
		ui.Column().Style(s.Width(26), s.Height(height), s.Padding(15, 0, 0, 0), s.Justify(s.SpaceBetween), s.NoShrink(true)).Children(func() {
			for _, label := range []string{groupedNumber(maxCount), "0"} {
				ui.Text(label).Style(smallText(3), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			}
		})
		ui.Column().Style(s.Gap(3)).Children(func() {
			cockpitHeatMonths(len(points), func(i int) time.Time { return points[i].date }, step)
			plot := ui.Row().Style(s.Width(width), s.Height(height)).Label(tr("Commits per week"))
			hovered := -1
			zoom := func(x, scale float32) {
				if insights.lineLast >= weekCount {
					insights.lineZoomed = false
				}
				insights.zoomHeatLine(weekCount, x/width, scale)
				redraw()
			}
			plot.OnPinch(safeEvent(func(event ui.Pinch) {
				if event.Scale != 1 {
					zoom(event.X, event.Scale)
				}
			})).OnScroll(safeEventBool(func(event ui.ScrollEvent) bool {
				if event.Mods&(ui.Ctrl|ui.Super) != 0 && event.DY != 0 {
					zoom(event.X, float32(math.Exp(float64(-event.DY)/100)))
					return true
				}
				if insights.lineZoomed && insights.lineLast < weekCount && math.Abs(float64(event.DX)) > math.Abs(float64(event.DY)) {
					insights.panHeatLine(weekCount, event.DX/step*float32(periodDays)/7)
					redraw()
					return true
				}
				return false
			})).Draw(safeDraw(func(p *ui.Painter, r ui.Rect) {
				drawCockpitHeatPlot(p, r, points, maxCount, hovered)
			}))
			plot.Children(func() {
				for i, point := range points {
					tip := point.date.Format("2006-01-02") + " · " + contributorCountLabel(point.count)
					column := ui.Box().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Tooltip(tip)
					column.OnHover(safeEvent(func(in bool) {
						if in {
							hovered = i
						} else if hovered == i {
							hovered = -1
						}
						plot.Repaint()
					}))
					if point.count > 0 {
						column.OnClick(handler(func() { a.openHeatRange(point.date, periodDays) }))
					}
				}
			})
		})
	})
}

func drawCockpitHeatPlot(p *ui.Painter, r ui.Rect, points []heatLinePoint, most, hovered int) {
	base, height := r.Y+r.H-3, r.H-9
	point := func(index int) (float32, float32) {
		x := r.X + (float32(index)+0.5)*r.W/float32(len(points))
		return x, base - height*float32(points[index].count)/float32(most)
	}
	for _, share := range []float32{0, 0.5, 1} {
		var grid ui.Path
		y := base - height*share
		grid.MoveTo(r.X, y).LineTo(r.X+r.W, y)
		p.StrokePath(&grid, 1, s.Palette.Border.Alpha(0.5))
	}

	var area, stroke ui.Path
	firstX, firstY := point(0)
	lastX, _ := point(len(points) - 1)
	area.MoveTo(firstX, base).LineTo(firstX, firstY)
	stroke.MoveTo(firstX, firstY)
	for i := 1; i < len(points); i++ {
		x, y := point(i)
		area.LineTo(x, y)
		stroke.LineTo(x, y)
	}
	area.LineTo(lastX, base).Close()
	p.FillPath(&area, s.Palette.Accent.Alpha(0.2))
	p.StrokePath(stroke.Join(ui.RoundJoin), 1.75, s.Palette.Accent)
	if hovered >= 0 && hovered < len(points) {
		x, y := point(hovered)
		var rule, dot ui.Path
		rule.MoveTo(x, r.Y).LineTo(x, r.Y+r.H).Dash(0, 4, 3)
		p.StrokePath(&rule, 1, s.Palette.TextMuted.Alpha(0.8))
		p.FillPath(dot.Circle(x, y, 3.5), s.Palette.Accent)
	}
	for i, sample := range points {
		if sample.count == most {
			x, y := point(i)
			var dot ui.Path
			p.FillPath(dot.Circle(x, y, 3), s.Palette.Accent)
		}
	}
}

// zoomHeatLine shows 1/scale of the weeks it showed, around the fraction at of
// the plot's width, never fewer than four and back to all of them when it
// reaches the whole.
func (in *cockpitInsights) zoomHeatLine(total int, at, scale float32) {
	if scale <= 0 || total < 2 {
		return
	}
	first, last := 0, total-1
	if in.lineZoomed {
		first, last = in.lineFirst, in.lineLast
	}
	shown := last - first + 1
	next := int(math.Round(float64(float32(shown) / scale)))
	if next == shown {
		// A small pinch still moves by one week.
		if scale > 1 {
			next--
		} else if scale < 1 {
			next++
		}
	}
	next = max(4, min(next, total))
	if next >= total {
		in.lineZoomed = false
		return
	}
	at = max(0, min(at, 1))
	centre := float32(first) + at*float32(shown)
	start := int(math.Round(float64(centre - at*float32(next))))
	start = max(0, min(start, total-next))
	in.lineFirst, in.lineLast, in.lineZoomed = start, start+next-1, true
}

// panHeatLine moves the zoomed window by weeks, which may be a fraction.
func (in *cockpitInsights) panHeatLine(total int, weeks float32) {
	if !in.lineZoomed {
		return
	}
	shift := int(math.Round(float64(weeks)))
	if shift == 0 && weeks != 0 {
		shift = 1
		if weeks < 0 {
			shift = -1
		}
	}
	shown := in.lineLast - in.lineFirst + 1
	start := max(0, min(in.lineFirst+shift, total-shown))
	in.lineFirst, in.lineLast = start, start+shown-1
}

// scaleMoreLabel is the "More" across from "Less" on a scale, which other
// languages tell from a "More" that opens a menu.
func scaleMoreLabel() string {
	const key = "More (scale)"
	if label := tr(key); label != key {
		return label
	}
	return tr("More")
}
