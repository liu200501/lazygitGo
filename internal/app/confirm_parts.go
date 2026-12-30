package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// confirmChoice is one way of doing what a confirmation asks about: its name
// and a line saying what it does.
type confirmChoice struct {
	label, detail string
}

// confirmNotice is a finding shown in its own box in a confirmation, such as
// the files a merge would conflict on. Its text is already translated.
type confirmNotice struct {
	// title is the finding in one line; items are listed under it.
	title      string
	items      []string
	commitRows bool
	// rows is how many items show at once; 0 shows confirmNoticeRows.
	rows int
	// warn colors the box as a warning rather than as good news.
	warn bool
	// busy shows the title beside a spinner while the finding is looked for.
	busy bool
}

// text is the whole notice, one line each.
func (n confirmNotice) text() string {
	return strings.Join(append([]string{n.title}, n.items...), "\n")
}

// confirmChoiceList is the choices as a column of cards, the chosen one lit.
// A click chooses, and so do Up and Down anywhere in the dialog. The focus
// goes with the choice, so no second card ever looks picked.
func (a *app) confirmChoiceList(back ui.Element, request *confirmRequest) {
	chosen, count := request.choice, len(request.choices)
	rows := make([]ui.Element, count)
	move := func(delta int) func() {
		return handler(func() {
			*chosen = (*chosen + delta + count) % count
			rows[*chosen].Focus()
		})
	}
	back.OnShortcut(0, ui.KeyUp, safeEvent0(move(-1)))
	back.OnShortcut(0, ui.KeyDown, safeEvent0(move(1)))
	if request.choiceChips {
		back.OnShortcut(0, ui.KeyLeft, safeEvent0(move(-1)))
		back.OnShortcut(0, ui.KeyRight, safeEvent0(move(1)))
		choiceChips(request.choiceLabel, request.choices, rows, chosen)
		return
	}
	ui.Column().Role(ui.RoleGroup).Label(tr(request.choiceLabel)).Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		for i, choice := range request.choices {
			on := func() bool { return *chosen == i }
			row := navButtonBase().Label(choice.label)
			rows[i] = row
			row.OnFocus(safeEvent(func(focused bool) {
				if focused {
					*chosen = i
					redraw()
				}
			}))
			row.Style(s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(9, 12), s.Gap(11), s.Align(s.Center),
				s.BorderWidth(1), themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 2)) }),
				restyled(func(t *ui.Theme) s.Attr {
					if on() {
						return s.Of(s.BorderColor(t.Accent), s.Background(t.Accent.Alpha(0.12)))
					}
					return s.Of(s.BorderColor(s.Palette.Border), s.Hover(s.Background(s.Palette.SurfaceHover)))
				}))
			row.OnClick(handler(func() {
				*chosen = i
				row.Focus()
			}))
			row.Children(func() {
				ui.Box().Style(s.Width(16), s.Height(16), cornerRadius(8), s.NoShrink(true), s.BorderWidth(1.5),
					s.Align(s.Center), s.Justify(s.Center), restyled(func(t *ui.Theme) s.Attr {
						if on() {
							return s.BorderColor(t.Accent)
						}
						return s.BorderColor(t.TextMuted)
					})).Children(func() {
					ui.Box().Style(s.Width(8), s.Height(8), cornerRadius(4), s.Background(s.Palette.Accent)).
						Hidden(liveBool(func() bool { return !on() }))
				})
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
					ui.Text(choice.label).Style(s.FontWeight(s.Bold))
					ui.Text(choice.detail).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
				})
			})
		}
	})
}

// confirmNoticeBox draws the notice, again whenever it changes.
func confirmNoticeBox(notice func() confirmNotice) {
	type shown struct {
		text       string
		warn, busy bool
	}
	ui.DynamicOn(live(func() shown {
		now := notice()
		return shown{now.text(), now.warn, now.busy}
	}), func(shown) {
		now := ui.Untrack(notice)
		if now.title == "" && len(now.items) == 0 {
			return
		}
		theme := ui.Untrack(ui.Current().Theme)
		icon, color := checkCircleIcon, theme.Success
		switch {
		case now.busy:
			color = theme.TextMuted
		case now.warn:
			icon, color = conflictIcon, theme.Warning
		}
		ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(7), s.BorderWidth(1), s.BorderColor(color.Alpha(0.35)),
			s.Background(color.Alpha(0.09)), s.Radius(chromeRadius(theme.Radius+2))).Children(func() {
			if now.title != "" {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					if now.busy {
						ui.Spinner().Style(s.TextColor(color)).Label(tr("Working"))
					} else {
						ui.Icon(icon).Style(s.FontSize(15), s.TextColor(color))
					}
					ui.Text(now.title).Style(s.Grow(1), s.MinWidth(0), s.FontWeight(s.Bold), s.TextColor(color))
				})
			}
			if len(now.items) > 0 {
				confirmNoticeItems(now.items, now.commitRows, now.rows)
			}
		})
	})
}

// A notice lists this many items at once and scrolls the rest.
const (
	confirmNoticeRows      = 4
	confirmNoticeRowHeight = 22
)

// confirmNoticeItems lists a notice's items, building only the rows in view: a
// merge can conflict on thousands of files.
func confirmNoticeItems(items []string, commits bool, shownRows int) {
	if shownRows <= 0 {
		shownRows = confirmNoticeRows
	}
	icon := fileIcon
	if commits {
		icon = commitIcon
	}
	rows := make([]int, len(items))
	for i := range rows {
		rows[i] = i
	}
	ui.List(rows, func(row int) int { return row }, func(row int, _ ui.ListRow) {
		ui.Row().Style(s.Width(s.Fill), s.Height(confirmNoticeRowHeight), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			ui.Text(items[row]).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"), smallText(1)).Tooltip(items[row])
		})
	}).RowHeight(confirmNoticeRowHeight).Label(tr("Details")).Style(s.Width(s.Fill), s.NoShrink(true),
		s.Height(float32(min(len(items), shownRows)*confirmNoticeRowHeight)))
}

// confirmSectionLabel is the small heading over a group of controls.
func confirmSectionLabel(text string) {
	ui.Text(tr(text)).Style(smallText(1), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
}

var confirmTickIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3.5 8.5l3 3 6-7"/></svg>`))

// confirmOptionCard is one opt-in as a card: a tick box and its name, and under
// it what ticking it does. The whole card is the control, so a click anywhere
// on it toggles, and it lights up while it is ticked.
func confirmOptionCard(checked *bool, title string, detail func() string) {
	on := func() bool { trackUI(); return *checked }
	card := navButtonBase().Role(ui.RoleCheckBox).Checked(liveBool(on)).Label(tr(title))
	card.Style(s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(10, 12), s.Gap(11), s.Align(s.Start), s.BorderWidth(1),
		restyled(func(t *ui.Theme) s.Attr {
			if on() {
				return s.Of(s.Radius(chromeRadius(t.Radius+2)), s.BorderColor(t.Accent.Alpha(0.5)), s.Background(t.Accent.Alpha(0.09)))
			}
			return s.Of(s.Radius(chromeRadius(t.Radius+2)), s.BorderColor(t.Border), s.Background(t.Surface.Alpha(0.4)),
				s.Hover(s.Background(t.SurfaceHover)))
		}))
	card.OnClick(handler(func() { *checked = !*checked }))
	card.Children(func() {
		ui.Box().Style(s.Width(18), s.Height(18), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.BorderWidth(1.5),
			restyled(func(t *ui.Theme) s.Attr {
				if on() {
					return s.Of(s.Radius(chromeRadius(4)), s.BorderColor(t.Accent), s.Background(t.Accent))
				}
				return s.Of(s.Radius(chromeRadius(4)), s.BorderColor(t.TextMuted))
			})).Children(func() {
			ui.Icon(confirmTickIcon).Style(s.FontSize(13), s.TextColor(s.Palette.Background)).
				Hidden(liveBool(func() bool { return !on() }))
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Text(tr(title)).Style(s.FontWeight(s.Bold))
			ui.Text(live(detail)).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		})
	})
}

// choiceChips is one segmented control: the choices share a single frame and
// the chosen one is filled. What it means stands under it. rows, if given, gets
// the elements, one for each choice.
func choiceChips(label string, choices []confirmChoice, rows []ui.Element, chosen *int) {
	ui.Column().Role(ui.RoleGroup).Label(tr(label)).Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		confirmSectionLabel(label)
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Padding(3), s.Gap(2), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Background(s.Palette.Surface.Alpha(0.6)),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 3)) })).Children(func() {
			for i, choice := range choices {
				on := func() bool { trackUI(); return *chosen == i }
				segment := navButtonBase().Role(ui.RoleRadio).Checked(liveBool(on)).Label(choice.label).Tooltip(choice.detail)
				if rows != nil {
					rows[i] = segment
				}
				// Each is as wide as its label and shares what is left over;
				// labels too long for one row wrap rather than being cut.
				segment.Style(s.Grow(1), s.Basis(s.Auto), s.NoShrink(true), s.Height(34), s.Padding(4, 10), s.Align(s.Center), s.Justify(s.Center),
					restyled(func(t *ui.Theme) s.Attr {
						if on() {
							return s.Of(s.Radius(chromeRadius(t.Radius+1)), s.Background(t.Accent.Alpha(0.2)), s.TextColor(t.Accent), s.FontWeight(s.Bold))
						}
						return s.Of(s.Radius(chromeRadius(t.Radius+1)), s.TextColor(t.TextMuted), s.Hover(s.Background(t.SurfaceHover)))
					}))
				segment.OnFocus(safeEvent(func(focused bool) {
					if focused {
						*chosen = i
						redraw()
					}
				}))
				// The choice follows the focus, so a press that does not move
				// it, as VoiceOver's does not, moves it here.
				segment.OnClick(handler(func() {
					*chosen = i
					segment.Focus()
				}))
				segment.Children(func() { ui.Text(choice.label).Style(s.SingleLine(true)) })
			}
		})
		ui.Text(live(func() string { return choices[min(*chosen, len(choices)-1)].detail })).
			Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.Padding(0, 2))
	})
}
