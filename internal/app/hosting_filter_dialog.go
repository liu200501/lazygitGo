package app

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// What the filter dialogs of the pull requests and the issues have in common.

type hostingFilterDialog struct {
	id     string // of its shortcuts
	open   func() bool
	title  func() string
	fields func()
	// states are the names of the list's tabs, and state the one to go to.
	states []string
	state  *int
	// loading says that the suggestions are being read.
	loading             func() bool
	problem             func() string
	apply, clear, close func()
}

func (a *app) hostingFilterDialog(d hostingFilterDialog) {
	modalOverlay(d.open, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.OverlayShortcut(0, ui.KeyEscape, handler(d.close))
		back.Children(func() {
			title := tr(d.title())
			panel := ui.Column().Role(ui.RoleDialog).Label(title)
			panel.Style(s.Width(600), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Padding(22), s.Gap(10),
				s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 8)) }))
			panel.OnPressOutside(handler(d.close))
			// Enter first picks a suggestion or presses the focused button.
			a.onKeyShortcut(panel, 0, ui.KeyEnter, shortcut(d.id+"/apply", "Enter", tr("Apply")), nil, d.apply)
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Icon(filterIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
					ui.Text(title).Style(s.FontSize(18), s.FontWeight(s.Bold), s.Grow(1))
					iconButton("Close", "Escape", closeIcon, nil, d.close)
				})
				ui.ScrollView().Style(s.Shrink(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
						ui.Row().Style(s.Height(20), s.Align(s.Center)).Children(func() {
							ui.Show(live(d.loading), func() {
								ui.Text(tr("Loading people and labels…")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
							})
						})
						filterStateRow(d.states, d.state)
						d.fields()
					})
				})
				ui.Show(live(func() bool { return d.problem() != "" }), func() {
					ui.Text(live(d.problem)).Style(s.TextColor(s.Palette.Danger), smallText(1))
				})
				ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
					dialogSecondaryButton(tr("Clear all")).OnClick(handler(d.clear))
					dialogSecondaryButton(tr("Cancel")).OnClick(handler(d.close))
					navPrimaryButton(tr("Apply")).OnClick(handler(d.apply))
				})
			})
		})
	})
}

// filterStateRow chooses the tab of the list to go to.
func filterStateRow(states []string, state *int) {
	hostingSettingRow("State", "Which state to list. Apply switches to its tab.", func() {
		names := make([]string, len(states))
		for i, name := range states {
			names[i] = tr(name)
		}
		chosen := bindFunc(func() string { return names[*state] }, func(v string) {
			if i := slices.Index(names, v); i >= 0 {
				*state = i
			}
		})
		recordedInput(selectField(chosen, names)).Label(tr("State")).Style(s.Grow(1))
	})
}

// filterPersonRow is a field for a username, with a button for the reader's own.
func (a *app) filterPersonRow(label, hint string, value *string, people func() []string, viewer func() string) {
	hostingSettingRow(label, hint, func() {
		a.pickerField(label, value, people, tr("Type or pick a username"))
		ui.Show(live(func() bool { return viewer() != "" }), func() {
			navButton(tr("Me")).Label(tr(label) + ": " + tr("Me")).Tooltip(live(viewer)).
				OnClick(handler(func() { *value = viewer() }))
		})
	})
}

func filterUpdatedRows(afterHint, beforeHint string, after, before *time.Time) {
	hostingSettingRow("Updated after", afterHint, func() {
		filterDateField(tr("Updated after"), after, func() {
			for _, days := range []int{7, 30, 90} {
				navButton(strconv.Itoa(days) + "d").Tooltip(trf("Last %d days", days)).
					OnClick(handler(func() { *after = parseFilterDate(recentDate(days)) }))
			}
		})
	})
	hostingSettingRow("Updated before", beforeHint, func() {
		filterDateField(tr("Updated before"), before, nil)
	})
}

// filterDatesProblem says what is wrong with a pair of dates, or "".
func filterDatesProblem(after, before string) string {
	if !forge.ValidDate(after) || !forge.ValidDate(before) {
		return tr("Dates use the form YYYY-MM-DD.")
	}
	if after != "" && before != "" && after > before {
		return tr("The start date is after the end date.")
	}
	return ""
}

// filterSortRow chooses the order. newestOnly is for a server that has no other
// direction.
func filterSortRow(choices []changeRequestSortChoice, orderBy *forge.SortField, sort *forge.SortDirection, newestOnly bool) {
	hostingSettingRow("Sort by", "Order returned by the hosting provider", func() {
		fields := make([]string, len(choices))
		for i, choice := range choices {
			fields[i] = tr(choice.label)
		}
		chosenField := bindFunc(func() string {
			field := *orderBy
			if field == "" {
				field = forge.SortUpdated
			}
			for _, choice := range choices {
				if choice.field == field {
					return tr(choice.label)
				}
			}
			return tr("Updated date")
		}, func(v string) {
			if i := slices.Index(fields, v); i >= 0 {
				*orderBy = choices[i].field
			}
		})
		recordedInput(selectField(chosenField, fields)).Label(tr("Sort field")).Style(s.Grow(1))
		if newestOnly {
			ui.Text(tr("Newest first")).Style(s.TextColor(s.Palette.TextMuted))
			return
		}
		directions := []string{tr("Descending"), tr("Ascending")}
		direction := bindFunc(func() string {
			if *sort == forge.SortAscending {
				return directions[1]
			}
			return directions[0]
		}, func(v string) {
			*sort = forge.SortDescending
			if v == directions[1] {
				*sort = forge.SortAscending
			}
		})
		recordedInput(selectField(direction, directions)).Label(tr("Sort direction")).Style(s.Width(150))
	})
}

// filterOrderPart names an order other than the usual one, newest update first.
func filterOrderPart(choices []changeRequestSortChoice, field forge.SortField, sort forge.SortDirection) string {
	if field == "" {
		field = forge.SortUpdated
	}
	if field == forge.SortUpdated && sort != forge.SortAscending {
		return ""
	}
	name := string(field)
	for _, choice := range choices {
		if choice.field == field {
			name = tr(choice.label)
		}
	}
	direction := tr("Descending")
	if sort == forge.SortAscending {
		direction = tr("Ascending")
	}
	return tr("Sort by") + ": " + name + " · " + direction
}

// filterPart is a value a filter is set to, and its label.
type filterPart struct{ label, value string }

// filterParts names those that are set, one text for each.
func filterParts(fields ...filterPart) []string {
	var parts []string
	for _, field := range fields {
		if value := strings.TrimSpace(field.value); value != "" {
			parts = append(parts, tr(field.label)+": "+value)
		}
	}
	return parts
}
