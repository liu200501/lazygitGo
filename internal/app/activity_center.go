package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	st "github.com/egoist/mygo/style"

	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
	"github.com/egoist/mygo/ui"
)

// The Activity Center is the one place that lists what has happened across
// every open repository: commands, Safety Journal records, transfers and
// notices. It only reads the existing activity
// projection; opening a row goes through activityFeed.Open, the same
// stable-ID navigation the Overview uses.

const activityCenterResultLimit = 200

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
type activityCenterState struct {
	open    bool
	query   string
	search  ui.Element
	scroll  *ui.ScrollState
	reveal  bool
	notice  string
	restore focusRestoreTarget

	selected int
	// sources limits the list to some activity sources; empty means all.
	sources map[activitySource]bool
	// attention limits the list to warnings and errors.
	attention bool
	// repository limits the list to one open repository's location; "" is all.
	repository string
	// view is the feed of activity or the list of contributors.
	view         int
	contributors contributorsState
}

var activityCenterSources = []activitySource{
	activitySourceCommand, activitySourceJournal, activitySourceTransfer, activitySourceNotice,
}

// activityInputs gathers the activity of every open repository tab.
func (s *shell) activityInputs() activityInputs {
	var inputs activityInputs
	for _, tab := range s.tabs {
		if tab == nil {
			continue
		}
		if input, ok := tab.app.activityInput(); ok {
			inputs.Apps = append(inputs.Apps, input)
		}
	}
	return inputs
}

func (s *shell) activityCenterQuery() activityQuery {
	query := activityQuery{
		Repository: s.activity.repository, Text: s.activity.query, Limit: activityCenterResultLimit,
	}
	if len(s.activity.sources) > 0 {
		query.Sources = make(map[activitySource]bool, len(s.activity.sources))
		for source := range s.activity.sources {
			query.Sources[source] = true
		}
	}
	if s.activity.attention {
		query.Severities = map[activitySeverity]bool{activitySeverityWarning: true, activitySeverityError: true}
	}
	return query
}

func (s *shell) activityCenterItems() []activityItem {
	return (activityFeed{}).Project(s.activityInputs(), s.activityCenterQuery())
}

// activityRepositories lists the open repositories by their tab title, keyed
// by the location activity targets use.
func (s *shell) activityRepositories() []struct{ location, title string } {
	var repositories []struct{ location, title string }
	seen := map[string]bool{}
	for _, tab := range s.tabs {
		if tab == nil || tab.app == nil {
			continue
		}
		location := activityLocation(tab.app)
		if location == "" || seen[location] {
			continue
		}
		if _, ok := tab.app.activityInput(); !ok {
			continue
		}
		seen[location] = true
		repositories = append(repositories, struct{ location, title string }{location, tab.title()})
	}
	return repositories
}

func (s *shell) openActivityCenter() { s.openActivityCenterView(activityViewFeed) }

// openActivityCenterView opens the center on its activity feed or its list of
// contributors.
func (s *shell) openActivityCenterView(view int) {
	if s == nil || s.activity.open {
		return
	}
	a := s.activeApp()
	if a != nil && a.modalOpen() {
		return
	}
	if s.palette.open {
		s.closeCommandPalette(false)
	}
	s.activity = activityCenterState{open: true, reveal: true, view: view}
	s.activity.contributors.period = contributorRangeWeek
	if a != nil {
		s.activity.restore = focusRestoreTarget{app: a, pane: a.keyboardLastPane}
	}
	s.invalidate()
}

// openContributorsSearching opens the contributor list already searched for
// query, as when one person is chosen in the overview.
func (s *shell) openContributorsSearching(query string) {
	s.openActivityCenterView(activityViewContributors)
	if s.activity.open {
		s.activity.query = query
		// The list opens as the overview was: its period (and branch) apply.
		if a := s.activeApp(); a != nil {
			s.activity.contributors.period = a.cockpit.contributors.period
		}
	}
}

func (s *shell) closeActivityCenter(restore bool) {
	s.closeContributorCommits()
	if s.contributorCardOpen() {
		s.activity.contributors.app.closeAuthorCard()
	}
	if s == nil || !s.activity.open {
		return
	}
	target := s.activity.restore
	s.activity.open = false
	s.activity.query = ""
	s.activity.notice = ""
	s.activity.restore = focusRestoreTarget{}
	if restore && target.app != nil && !target.app.modalOpen() && s.activeApp() == target.app && target.pane != "" {
		target.app.keyboardFocus = target.pane
	}
	s.invalidate()
}

// openActivityItem navigates to what a row describes and leaves the center, so
// the destination is what the user sees.
func (s *shell) openActivityItem(item activityItem) {
	result := (activityFeed{}).Open(s.commandContext(), item.Target)
	if !result.Opened {
		s.activity.notice = tr(result.Reason)
		if s.activity.notice == "" {
			s.activity.notice = tr("This activity has no available navigation target")
		}
		return
	}
	s.closeActivityCenter(false)
}

func activitySeverityGlyph(theme *ui.Theme, severity activitySeverity) (*ui.SVG, st.Color) {
	switch severity {
	case activitySeverityError:
		return conflictIcon, theme.Danger
	case activitySeverityWarning:
		return conflictIcon, theme.Warning
	case activitySeveritySuccess:
		return commandSuccessIcon, theme.Success
	default:
		return historyIcon, theme.TextMuted
	}
}

// activityTimeLabel is the clock time for today's activity and the date with
// the time for older activity.
func activityTimeLabel(at, now time.Time) string {
	if at.IsZero() {
		return ""
	}
	at = at.Local()
	now = now.Local()
	if at.Year() == now.Year() && at.YearDay() == now.YearDay() {
		return at.Format("15:04")
	}
	return i18n.DateTimeLabel(at, currentLanguage)
}

func (s *shell) activityCenterView() {
	modalOverlay(func() bool { return s.activity.open }, s.activityCenterModal)
	modalOverlay(func() bool { return s.activity.open && s.activity.contributors.showCommits }, s.contributorCommitsModal)
	// The author card of a listed contributor covers the center, so it is
	// made here rather than with the page's dialogs.
	ui.DynamicOn(live(func() *app { return s.activity.contributors.app }), func(a *app) {
		if a != nil {
			a.authorCardModal(true)
		}
	})
}

// activityItems is the feed as it is filtered now.
func (s *shell) activityItems() []activityItem {
	if s.activity.view == activityViewContributors {
		return nil
	}
	return s.activityCenterItems()
}

func (s *shell) moveActivity(delta int) {
	if s.activity.view == activityViewContributors {
		s.moveContributor(delta)
		return
	}
	items := s.activityItems()
	if len(items) == 0 {
		return
	}
	s.activity.selected = (s.activity.selected + delta + len(items)) % len(items)
	s.activity.reveal = true
	s.activity.notice = ""
}

func (s *shell) openSelectedActivity() {
	if s.activity.view == activityViewContributors {
		s.toggleSelectedContributor()
		return
	}
	if items := s.activityItems(); s.activity.selected >= 0 && s.activity.selected < len(items) {
		s.openActivityItem(items[s.activity.selected])
	}
}

// activityChip is one of the center's filters.
func (s *shell) activityChip(label string, active bool, toggle func()) {
	button := navButtonBase().Label(label).Selected(active)
	button.Style(st.Padding(3, 10), cornerRadius(999), st.BorderWidth(1), st.BorderColor(st.Palette.Border))
	color := st.Palette.TextMuted
	if active {
		color = st.Palette.Accent
		look := st.Of(st.Background(st.Palette.Accent.Alpha(0.18)), st.BorderColor(st.Palette.Accent.Alpha(0.6)))
		button.Style(look, st.Checked(look))
	} else {
		button.Style(st.Hover(st.Background(st.Palette.SurfaceHover)))
	}
	button.Children(func() { ui.Text(label).Style(smallText(1), st.TextColor(color), st.SingleLine(true)) })
	button.OnClick(handler(func() {
		toggle()
		s.activity.selected = 0
		s.activity.reveal = true
	}))
}

func (s *shell) activityCenterModal() {
	contributorsView := func() bool { return s.activity.view == activityViewContributors }
	dismiss := handler(func() { s.closeActivityCenter(true) })
	up := handler(func() { s.moveActivity(-1) })
	down := handler(func() { s.moveActivity(1) })
	enter := handler(s.openSelectedActivity)
	ui.Watch(uiRevision().Get, func(_, _ int) {
		if contributorsView() {
			s.ensureContributors()
			return
		}
		selected := s.activity.selected
		s.activity.selected = max(min(selected, len(s.activityItems())-1), 0)
		if selected != s.activity.selected {
			redraw()
		}
	})
	back := modalBackdrop()
	modalEnter(back)
	back.OverlayShortcut(0, ui.KeyUp, up)
	back.OverlayShortcut(0, ui.KeyDown, down)
	back.OverlayShortcut(0, ui.KeyEnter, enter)
	back.OverlayShortcut(0, ui.KeyEscape, dismiss)
	back.Children(func() {
		panel := ui.Column().Role(ui.RoleDialog).Label(tr("Activity Center")).Style(st.Width(820), st.MaxWidth(st.Percent(94)),
			st.Height(620), st.MaxHeight(st.Percent(90)), st.Padding(18), st.Gap(12), st.Background(st.Palette.Background),
			st.BorderWidth(1), st.BorderColor(st.Palette.Border), themed(func(t *ui.Theme) st.Attr { return st.Radius(chromeRadius(t.Radius + 4)) }))
		// A press in a dialog over this one is outside this panel too.
		panel.OnPressOutside(handler(func() {
			if !s.activity.contributors.showCommits && !s.contributorCardOpen() {
				s.closeActivityCenter(true)
			}
		}))
		panel.Children(func() {
			muted := st.TextColor(st.Palette.TextMuted)
			ui.Row().Style(st.Align(st.Center), st.Gap(10)).Children(func() {
				ui.Icon(historyIcon).Style(st.FontSize(20), st.TextColor(st.Palette.Accent))
				ui.Column().Style(st.Gap(2), st.Grow(1), st.MinWidth(0)).Children(func() {
					ui.Text(tr("Activity Center")).Style(st.FontSize(19), st.FontWeight(st.Bold))
					ui.Text(live(func() string {
						if contributorsView() {
							return tr("Who contributed to the active repository, how much, and what they committed")
						}
						return tr("Commands, Safety Journal, transfers and notices across open repositories")
					})).Style(muted, smallText(1), st.SingleLine(true))
				})
				iconButton("Close Activity Center", "Escape", closeIcon, nil, func() { s.closeActivityCenter(true) })
			})
			s.activityViewChips(contributorsView)
			input := textInput(bindFunc(func() string { return s.activity.query }, func(query string) {
				s.activity.query = query
				s.activity.contributors.limit = 0
				s.activity.contributors.selected = 0
				s.activity.selected = 0
				s.activity.reveal = true
				s.activity.notice = ""
			})).Placeholder(live(func() string {
				if contributorsView() {
					return tr("Search contributors by name or email")
				}
				return tr("Search activity by title, repository or state")
			}))
			input.OnSubmit(safeEvent0(enter))
			search := recordedField(input.Element).Ref(&s.activity.search).Label(tr("Search activity")).AutoFocus()
			search.OnKey(safeEventBool(func(event ui.KeyEvent) bool {
				if event.Mods != 0 {
					return false
				}
				switch event.Key {
				case ui.KeyEscape:
					dismiss()
				case ui.KeyUp:
					up()
				case ui.KeyDown:
					down()
				default:
					return false
				}
				return true
			}))
			s.activityFilterChips(contributorsView)
			ui.Divider()
			// With nothing to list, the message fills the room and sits in its
			// middle; a scroll view would only be as tall as the message.
			empty := func() bool { trackUI(); return !contributorsView() && len(s.activityItems()) == 0 }
			ui.Show(live(empty), func() {
				ui.Column().Style(st.Grow(1), st.MinHeight(0), st.Align(st.Center), st.Justify(st.Center), st.Gap(8), st.Padding(24)).Children(func() {
					ui.Icon(historyIcon).Style(st.FontSize(25), st.TextColor(st.Palette.TextMuted))
					ui.Text(tr("No activity matches")).Style(st.FontWeight(st.Bold))
					ui.Text(tr("Activity appears here as you run commands, change history and transfer files. Clear a filter to see more.")).
						Style(st.TextColor(st.Palette.TextMuted), st.TextAlign(st.Center), st.MaxWidth(460))
				})
			})
			ui.Show(live(func() bool { return !empty() }), func() {
				ui.ScrollView().TrackScroll(lazyScroll(&s.activity.scroll)).Style(st.Grow(1), st.MinHeight(0)).Children(func() {
					ui.DynamicOn(live(contributorsView), func(people bool) {
						if people {
							s.contributorsList()
							return
						}
						s.activityFeed()
					})
				})
			})
			ui.Divider()
			ui.Row().Style(st.Align(st.Center), st.Gap(10)).Children(func() {
				ui.Text(tr("↑↓ Navigate · Enter Open · Escape Close")).Style(muted, smallText(1), st.Grow(1))
				ui.DynamicOn(live(func() string { return s.activity.notice }), func(notice string) {
					if notice != "" {
						ui.Text(notice).Style(st.TextColor(st.Palette.Warning), smallText(1), st.MaxWidth(420),
							st.SingleLine(true)).Tooltip(notice)
						return
					}
					ui.Text(live(s.activityFooterCount)).Style(muted, smallText(1))
				})
			})
		})
	})
}

func (s *shell) activityFooterCount() string {
	if s.activity.view != activityViewContributors {
		return activityCountLabel(len(s.activityItems()))
	}
	all, shown := len(s.visibleContributors()), len(s.shownContributors())
	if shown < all {
		return trf("Showing %d of %d contributors", shown, all)
	}
	return contributorsCountLabel(all)
}

// showActivityView switches between the feed and the contributors. The search
// belongs to one of them: a name typed for people is no filter on the feed, so
// changing views starts it empty.
func (s *shell) showActivityView(view int) {
	if s.activity.view == view {
		return
	}
	s.activity.view = view
	s.activity.query = ""
	s.activity.selected = 0
	s.activity.contributors.selected = 0
	s.activity.contributors.limit = 0
	s.activity.notice = ""
	s.activity.reveal = true
}

func (s *shell) activityViewChips(contributorsView func() bool) {
	ui.Row().Label(tr("Activity views")).Style(st.Align(st.Center), st.Gap(6)).Children(func() {
		ui.DynamicOn(live(func() [2]int { return [2]int{s.activity.view, s.activity.contributors.sortBy} }), func([2]int) {
			people := ui.Untrack(contributorsView)
			s.activityChip(tr("Activity"), !people, func() { s.showActivityView(activityViewFeed) })
			s.activityChip(tr("Contributors"), people, func() { s.showActivityView(activityViewContributors) })
			if !people {
				return
			}
			if a := s.activeApp(); a != nil {
				a.contributorBranchPicker(190)
			}
			cockpitPeriodButton(func() int { return s.activity.contributors.period }, tr("Contributor period"), true, func(index int) {
				s.activity.contributors.period = index
				s.activity.contributors.expanded = ""
				s.activity.contributors.limit = 0
				s.activity.contributors.selected = 0
				s.invalidate()
			})
			ui.Text("·").Style(st.TextColor(st.Palette.TextMuted))
			nameLabel := tr("Name")
			if currentLanguage != defaultLanguage {
				nameLabel = tr("Contributor name")
			}
			// One small menu, not a chip for each order, in the period button's style.
			sorts := []int{contributorSortCommits, contributorSortRecent, contributorSortName}
			names := []string{tr("Most commits"), tr("Most recent"), nameLabel}
			current := func() int {
				if i := slices.Index(sorts, s.activity.contributors.sortBy); i >= 0 {
					return i
				}
				return 0
			}
			button := navButtonBase().Label(tr("Sort contributors")).
				Tooltip(live(func() string { return tr("Sort contributors") + " · " + names[current()] }))
			button.Style(st.Padding(3, 10), st.Gap(6), st.Align(st.Center), cornerRadius(999), st.BorderWidth(1), st.NoShrink(true),
				st.BorderColor(st.Palette.Accent.Alpha(0.6)), st.Background(st.Palette.Accent.Alpha(0.18)),
				st.Hover(st.Background(st.Palette.Accent.Alpha(0.28))))
			button.PopoverMenuButton(safeEvent(func(m *ui.Menu) {
				for i, name := range names {
					m.Item(name).Checked(i == current()).OnClick(handler(func() {
						s.activity.contributors.sortBy = sorts[i]
						s.activity.contributors.limit = 0
					}))
				}
			}))
			button.Children(func() {
				ui.Text(live(func() string { return names[current()] })).Style(smallText(1), st.TextColor(st.Palette.Accent), st.SingleLine(true))
				ui.Icon(chevronDownIcon).Style(st.FontSize(12), st.TextColor(st.Palette.Accent))
			})
		})
	})
}

func (s *shell) activityFilterChips(contributorsView func() bool) {
	ui.DynamicOn(live(func() string {
		if contributorsView() {
			return ""
		}
		return fmt.Sprintf("%t %v %q %v", s.activity.attention, s.activity.sources, s.activity.repository, s.activityRepositories())
	}), func(key string) {
		if key == "" {
			return
		}
		ui.Row().Label(tr("Activity filters")).Style(st.Align(st.Center), st.Gap(6), st.Wrap(true)).Children(func() {
			s.activityChip(tr("Needs attention"), s.activity.attention, func() { s.activity.attention = !s.activity.attention })
			for _, source := range activityCenterSources {
				s.activityChip(activitySourceLabel(source), s.activity.sources[source], func() {
					if s.activity.sources == nil {
						s.activity.sources = map[activitySource]bool{}
					}
					if s.activity.sources[source] {
						delete(s.activity.sources, source)
					} else {
						s.activity.sources[source] = true
					}
				})
			}
		})
		repositories := s.activityRepositories()
		if len(repositories) <= 1 {
			return
		}
		ui.Row().Label(tr("Repository filter")).Style(st.Align(st.Center), st.Gap(6), st.Wrap(true)).Children(func() {
			s.activityChip(tr("All repositories"), s.activity.repository == "", func() { s.activity.repository = "" })
			for _, repository := range repositories {
				s.activityChip(repository.title, s.activity.repository == repository.location, func() {
					if s.activity.repository == repository.location {
						s.activity.repository = ""
					} else {
						s.activity.repository = repository.location
					}
				})
			}
		})
	})
}

// activityFeed lists what happened across the open repositories.
func (s *shell) activityFeed() {
	ui.DynamicOn(live(func() string {
		var key strings.Builder
		fmt.Fprintf(&key, "%d", s.activity.selected)
		for _, item := range s.activityItems() {
			fmt.Fprintf(&key, "|%s %v %s", item.ID.String(), item.State, item.Title)
		}
		return key.String()
	}), func(string) {
		items := s.activityItems()
		if len(items) == 0 {
			ui.Column().Style(st.Grow(1), st.Align(st.Center), st.Justify(st.Center), st.Gap(8), st.Padding(24)).Children(func() {
				ui.Icon(historyIcon).Style(st.FontSize(25), st.TextColor(st.Palette.TextMuted))
				ui.Text(tr("No activity matches")).Style(st.FontWeight(st.Bold))
				ui.Text(tr("Activity appears here as you run commands, change history and transfer files. Clear a filter to see more.")).
					Style(st.TextColor(st.Palette.TextMuted), st.TextAlign(st.Center), st.MaxWidth(460))
			})
			return
		}
		repositories := s.activityRepositories()
		titleOf := func(location string) string {
			for _, repository := range repositories {
				if repository.location == location {
					return repository.title
				}
			}
			return ""
		}
		now := time.Now()
		reveal := s.activity.reveal
		s.activity.reveal = false
		ui.Column().Role(ui.RoleList).Label(tr("Activity")).Style(st.Width(st.Fill), st.Gap(4)).Children(func() {
			for index, item := range items {
				s.activityCenterRow(item, titleOf(item.Target.RepositoryID), now, index == s.activity.selected, reveal,
					len(repositories) > 1, func() {
						s.activity.selected = index
						s.openActivityItem(item)
					})
			}
		})
	})
}

func activityCountLabel(count int) string {
	if count == 1 {
		return tr("1 item")
	}
	if count >= activityCenterResultLimit {
		return fmt.Sprintf(tr("Showing the latest %d items"), count)
	}
	return fmt.Sprintf(tr("%d items"), count)
}

func (s *shell) activityCenterRow(item activityItem, repositoryTitle string, now time.Time, selected, reveal, showRepository bool, open func()) {
	label := item.Title + " — " + activityStateLabel(item.State)
	row := activityOptionRow(label, selected, reveal)
	theme := ui.Untrack(ui.Current().Theme)
	muted := st.TextColor(st.Palette.TextMuted)
	row.Children(func() {
		glyph, color := activitySeverityGlyph(theme, item.Severity)
		ui.Icon(glyph).Style(st.FontSize(16), st.TextColor(color), st.NoShrink(true))
		ui.Column().Style(st.Gap(2), st.Grow(1), st.MinWidth(0)).Children(func() {
			ui.Text(item.Title).Style(st.FontWeight(st.Bold), st.SingleLine(true))
			if item.Description != "" {
				ui.Text(item.Description).Style(smallText(1), st.SingleLine(true), st.MinWidth(0), muted).Tooltip(item.Description)
			}
			meta := []string{activitySourceLabel(item.Source), activityPersistenceLabel(item.Persistence)}
			if showRepository && repositoryTitle != "" {
				meta = append([]string{repositoryTitle}, meta...)
			}
			ui.Text(strings.Join(meta, " · ")).Style(smallText(2), st.SingleLine(true), muted)
		})
		ui.Column().Style(st.Gap(2), st.NoShrink(true), st.Align(st.End)).Children(func() {
			ui.Text(activityStateLabel(item.State)).Style(smallText(2), st.TextColor(color), st.SingleLine(true))
			if when := activityTimeLabel(activityTimestamp(item.OccurredAt, item.UpdatedAt), now); when != "" {
				ui.Text(when).Style(smallText(2), muted, st.SingleLine(true))
			}
		})
		ui.Icon(chevronRightIcon).Style(st.FontSize(12), muted, st.NoShrink(true))
	})
	row.OnClick(handler(open))
}

// activityOptionRow is one choice of the center's lists, brought into view when
// the keyboard moves to it.
func activityOptionRow(label string, selected, reveal bool) ui.Element {
	row := navButtonBase().Role(ui.RoleListItem).Label(label).Selected(selected)
	row.Style(st.Direction(st.Horizontal), st.Width(st.Fill), st.MinWidth(0), st.Align(st.Center), st.Gap(10),
		st.Padding(8, 10), st.NoShrink(true), themed(func(t *ui.Theme) st.Attr { return st.Radius(t.Radius) }))
	if selected {
		// A selected row otherwise takes the theme's solid accent.
		look := st.Of(st.Background(st.Palette.Accent.Alpha(0.12)), st.BorderWidth(1), st.BorderColor(st.Palette.Accent.Alpha(0.55)))
		row.Style(look, st.Checked(look, st.TextColor(st.Palette.Text)))
		if reveal {
			row.ScrollIntoView(ui.ScrollIntoViewOptions{})
		}
	} else {
		row.Style(st.Hover(st.Background(st.Palette.SurfaceHover)))
	}
	return row
}

func contributorsCountLabel(count int) string {
	if count == 1 {
		return tr("1 contributor")
	}
	return trf("%d contributors", count)
}
