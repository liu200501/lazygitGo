package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// reflogOperations are the kinds of movement a reflog entry records, in the
// order the filter offers them. Git names an entry by its operation ahead of the
// colon ("checkout: moving from a to b", "commit (amend): fix"), which is what
// reflogOperation reads.
var reflogOperations = []string{
	"Commit", "Amend", "Merge", "Checkout", "Reset", "Rebase",
	"Pull", "Cherry-pick", "Revert", "Branch", "Clone", "Other",
}

// reflogOperation names the operation a reflog subject records.
func reflogOperation(subject string) string {
	text := strings.ToLower(strings.TrimSpace(subject))
	switch {
	case strings.HasPrefix(text, "commit (amend)"):
		return "Amend"
	case strings.HasPrefix(text, "commit (merge)"), strings.HasPrefix(text, "merge"):
		return "Merge"
	case strings.HasPrefix(text, "commit"):
		return "Commit"
	case strings.HasPrefix(text, "checkout"):
		return "Checkout"
	case strings.HasPrefix(text, "reset"):
		return "Reset"
	case strings.HasPrefix(text, "rebase"):
		return "Rebase"
	case strings.HasPrefix(text, "pull"):
		return "Pull"
	case strings.HasPrefix(text, "cherry-pick"):
		return "Cherry-pick"
	case strings.HasPrefix(text, "revert"):
		return "Revert"
	case strings.HasPrefix(text, "branch"):
		return "Branch"
	case strings.HasPrefix(text, "clone"):
		return "Clone"
	}
	return "Other"
}

// reflogFilter narrows the reflog list beyond its quick search: by operation,
// by words in the entry or the ref it names, by author, by hash and by time. A
// field left empty leaves that side open, and the fields all have to hold.
type reflogFilter struct {
	Kinds  map[string]bool
	Text   string
	Author string
	Hash   string
	Since  time.Time
	Until  time.Time
}

func (f reflogFilter) normalized() reflogFilter {
	kinds := map[string]bool{}
	for kind, on := range f.Kinds {
		if on {
			kinds[kind] = true
		}
	}
	return reflogFilter{
		Kinds:  kinds,
		Text:   strings.TrimSpace(f.Text),
		Author: strings.TrimSpace(f.Author),
		Hash:   strings.TrimSpace(f.Hash),
		Since:  commitFilterMinute(f.Since),
		Until:  commitFilterMinute(f.Until),
	}
}

func (f reflogFilter) cloneWithKinds() reflogFilter {
	kinds := map[string]bool{}
	for kind, on := range f.Kinds {
		kinds[kind] = on
	}
	f.Kinds = kinds
	return f
}

func (f reflogFilter) active() bool {
	for _, on := range f.Kinds {
		if on {
			return true
		}
	}
	return f.Text != "" || f.Author != "" || f.Hash != "" || !f.Since.IsZero() || !f.Until.IsZero()
}

// matches reports whether one reflog entry passes every field. A time window
// takes its end to the whole minute, like the commit filter's.
func (f reflogFilter) matches(entry repository.Commit) bool {
	anyKind := false
	for _, on := range f.Kinds {
		anyKind = anyKind || on
	}
	if anyKind && !f.Kinds[reflogOperation(entry.Subject)] {
		return false
	}
	if f.Text != "" && !strings.Contains(strings.ToLower(entry.Subject), strings.ToLower(f.Text)) {
		return false
	}
	if f.Author != "" {
		needle := strings.ToLower(f.Author)
		if !strings.Contains(strings.ToLower(entry.AuthorName), needle) &&
			!strings.Contains(strings.ToLower(entry.AuthorEmail), needle) {
			return false
		}
	}
	if f.Hash != "" && !strings.Contains(strings.ToLower(entry.ReflogID()), strings.ToLower(f.Hash)) {
		return false
	}
	if !f.Since.IsZero() || !f.Until.IsZero() {
		at := time.Unix(entry.UnixTimestamp, 0)
		if !f.Since.IsZero() && at.Before(f.Since) {
			return false
		}
		if !f.Until.IsZero() && at.After(f.Until.Add(time.Minute-time.Second)) {
			return false
		}
	}
	return true
}

// summary says what the filter narrows to, for the chip beside the list's title.
func (f reflogFilter) summary() string {
	var parts []string
	var kinds []string
	for _, kind := range reflogOperations {
		if f.Kinds[kind] {
			kinds = append(kinds, tr(kind))
		}
	}
	if len(kinds) > 0 {
		parts = append(parts, strings.Join(kinds, ", "))
	}
	if f.Text != "" {
		parts = append(parts, fmt.Sprintf("%q", f.Text))
	}
	if f.Author != "" {
		parts = append(parts, f.Author)
	}
	if f.Hash != "" {
		parts = append(parts, f.Hash)
	}
	if window := commitFilterTimeSummary(repository.CommitFilter{Since: f.Since, Until: f.Until}); window != "" {
		parts = append(parts, window)
	}
	summary := strings.Join(parts, " · ")
	if runes := []rune(summary); len(runes) > 40 {
		return string(runes[:39]) + "…"
	}
	return summary
}

// reflogFilterCache remembers the rows one filter left, so an idle frame does
// not test every entry again.
type reflogFilterCache struct {
	set      bool
	snapshot uint64
	seq      uint64
	length   int
	query    string
	rows     []int
}

// filterReflogRows narrows rows (the quick search's) by the applied filter.
func (a *app) filterReflogRows(rows []int, query string) []int {
	if !a.reflogFilterApplied.active() {
		return rows
	}
	cache := &a.reflogFilterRows
	q := strings.ToLower(strings.TrimSpace(query))
	if cache.set && cache.snapshot == a.snapshotSeq && cache.seq == a.reflogFilterSeq &&
		cache.length == len(a.snapshot.Reflog) && cache.query == q {
		return cache.rows
	}
	kept := make([]int, 0, len(rows))
	for _, source := range rows {
		if source >= 0 && source < len(a.snapshot.Reflog) && a.reflogFilterApplied.matches(a.snapshot.Reflog[source]) {
			kept = append(kept, source)
		}
	}
	*cache = reflogFilterCache{set: true, snapshot: a.snapshotSeq, seq: a.reflogFilterSeq,
		length: len(a.snapshot.Reflog), query: q, rows: kept}
	return kept
}

func (a *app) openReflogFilter() {
	a.reflogFilterDraft = a.reflogFilterApplied.cloneWithKinds()
	a.reflogFilterOpen = true
	a.loadCommitAuthors()
}

func (a *app) closeReflogFilter() { a.reflogFilterOpen = false }

func (a *app) applyReflogFilter() {
	a.reflogFilterApplied = a.reflogFilterDraft.normalized()
	a.reflogFilterDraft = a.reflogFilterApplied.cloneWithKinds()
	a.reflogFilterSeq++
	a.reflogFilterOpen = false
	a.selectReflogRow(0)
	a.reflogList.ScrollTo(0, s.Start)
}

func (a *app) clearReflogFilter() {
	a.reflogFilterApplied = reflogFilter{}
	a.reflogFilterDraft = reflogFilter{}
	a.reflogFilterSeq++
	a.reflogFilterOpen = false
	a.selectReflogRow(0)
	a.reflogList.ScrollTo(0, s.Start)
}

// reflogFilterModal is the reflog's filter dialog, over the page it filters.
func (a *app) reflogFilterModal() {
	a.actionDialog(func() bool { return a.reflogFilterOpen }, 580, "Filter reflog", a.closeReflogFilter,
		func(_, _ ui.Element) {
			draft := &a.reflogFilterDraft
			if draft.Kinds == nil {
				draft.Kinds = map[string]bool{}
			}
			a.dialogHeader(filterIcon, tr("Filter reflog"), func() string {
				return tr("Narrow the reference movements by operation, text, author, hash and time.")
			}, "Close filter", a.closeReflogFilter)
			ui.Divider()
			ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
				a.reflogFilterBody(draft, func() map[string]int {
					counts := map[string]int{}
					for _, entry := range a.snapshot.Reflog {
						counts[reflogOperation(entry.Subject)]++
					}
					return counts
				})
			})
			ui.Divider()
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Spacer()
				dialogSecondaryButton(tr("Clear")).OnClick(handler(a.clearReflogFilter))
				navPrimaryButton(tr("Apply filter")).OnClick(handler(a.applyReflogFilter))
			})
		})
}

// reflogFilterBody lays the fields out in sections of one label over one
// control, on a grid: operations four to a row, author and hash side by side.
func (a *app) reflogFilterBody(draft *reflogFilter, counts func() map[string]int) {
	label := func(icon *ui.SVG, text string) {
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			if icon != nil {
				ui.Icon(icon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			}
			ui.Text(tr(text)).Style(s.FontWeight(s.Bold), smallText(1))
		})
	}
	field := s.Of(s.Grow(1), s.Padding(7, 10), s.Background(s.Palette.Surface), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
	popup := s.Of(s.Padding(4), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
	window := ui.Current()
	const columns = 4
	ui.Column().Style(s.Width(s.Fill), s.Gap(18), s.Padding(0, 6, 0, 0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				label(nil, "Operation")
				ui.Spacer()
				any := navButtonBase().Style(s.Padding(2, 6)).Label(tr("Any operation")).
					OnClick(handler(func() { draft.Kinds = map[string]bool{} }))
				any.Children(func() {
					ui.Text(tr("Any operation")).Style(s.TextColor(s.Palette.Accent), smallText(1))
				})
			})
			for start := 0; start < len(reflogOperations); start += columns {
				ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					for _, kind := range reflogOperations[start:min(start+columns, len(reflogOperations))] {
						ui.Row().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
							on := bindFunc(func() bool { return draft.Kinds[kind] }, func(v bool) { draft.Kinds[kind] = v })
							ui.DynamicOn(live(func() int { return counts()[kind] }), func(count int) {
								recordedInput(ui.Checkbox(on, fmt.Sprintf("%s (%d)", tr(kind), count))).
									Disabled(liveBool(func() bool { return count == 0 && !draft.Kinds[kind] }))
							})
						})
					}
				})
			}
		})
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			label(nil, "Message or branch")
			input := ui.SearchField(bind(&draft.Text)).Placeholder(tr("Words in the entry, such as a branch name"))
			input.OnSubmit(handler(a.applyReflogFilter))
			recordedField(input.Element).Label(tr("Words in the entry, such as a branch name"))
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
			column := s.Of(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(8))
			ui.Column().Style(column).Children(func() {
				label(personIcon, "Author")
				combo := ui.ComboboxBase(bind(&draft.Author))
				combo.Input.Placeholder(tr("Any author"))
				recordedInput(combo.Input.Element).Label(tr("Filter by author")).Style(field)
				combo.Popup(func(panel ui.Element) {
					panel.Style(popup)
					filterPopupList(ui.Untrack(window.Theme), func() {
						ui.DynamicOn(live(func() string {
							return strings.Join(a.filterAuthorChoices(combo.Filter(), combo.Filtering()), "\x00")
						}), func(authors string) {
							if authors == "" {
								return
							}
							for _, author := range strings.Split(authors, "\x00") {
								combo.Item(author).Style(s.Padding(7, 10), s.Checked(s.Background(s.Palette.SurfaceHover))).
									Children(func() { ui.Text(author).Style(s.SingleLine(true)).Tooltip(author) })
							}
						})
						comboEmpty(combo, tr("No authors match"))
					})
				})
			})
			ui.Column().Style(column).Children(func() {
				label(nil, "Commit hash")
				input := ui.TextInput(bind(&draft.Hash)).Placeholder(tr("Any part of a hash"))
				recordedField(input.Element).Label(tr("Commit hash")).Style(s.Width(s.Fill))
			})
		})
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				label(historyIcon, "Time range")
				ui.Spacer()
				for _, preset := range []struct {
					label string
					days  int
				}{{"Today", 0}, {"7 days", 7}, {"30 days", 30}} {
					navButton(tr(preset.label)).Style(s.Padding(3, 9)).OnClick(handler(func() {
						now := time.Now()
						start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
						draft.Since = start.AddDate(0, 0, -preset.days)
						draft.Until = time.Time{}
					}))
				}
			})
			commitFilterTimeBound(tr("From"), &draft.Since)
			commitFilterTimeBound(tr("To"), &draft.Until)
		})
	})
}
