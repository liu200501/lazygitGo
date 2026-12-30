package app

import (
	s "github.com/egoist/mygo/style"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The Branches filter narrows the list the way the commit filter narrows
// commits: by name, scope (local or remote), remote, author, the last commit's
// message and date, upstream and state. Author, message and date are those of
// each branch's tip, read for all branches in one command when the filter needs
// them.

// branchListFilter is what the filter narrows the list to; the zero value
// shows every branch.
type branchListFilter struct {
	Name     string
	Scope    string // "", "local" or "remote"
	Remote   string // a remote's name; it implies remote branches
	Author   string
	Message  string
	Upstream string
	Status   string // "", "unpushed", "behind", "gone", "none" or branchStatusSquashed
	Since    time.Time
	Until    time.Time
}

// branchStatusSquashed keeps the branches whose changes the default branch has by
// a squash merge. What those are is found in the background, not in the branch.
const branchStatusSquashed = "squashed"

func (f branchListFilter) active() bool { return f != branchListFilter{} }

// usesTips says the filter needs the tips' authors, messages or dates.
func (f branchListFilter) usesTips() bool {
	return f.Author != "" || f.Message != "" || !f.Since.IsZero() || !f.Until.IsZero()
}

func containsFold(text, part string) bool {
	return strings.Contains(strings.ToLower(text), strings.ToLower(strings.TrimSpace(part)))
}

// tipMatches applies the filter's fields about the branch's last commit. While
// the tips are still being read they cannot exclude anything.
func (f branchListFilter) tipMatches(tips map[string]repository.BranchTip, name string) bool {
	if !f.usesTips() || tips == nil {
		return true
	}
	tip, ok := tips[name]
	if !ok {
		return false
	}
	if f.Author != "" && !containsFold(tip.Author, f.Author) && !containsFold(tip.Email, f.Author) &&
		!slices.ContainsFunc(tip.CoAuthors, func(person string) bool { return containsFold(person, f.Author) }) {
		return false
	}
	if f.Message != "" && !containsFold(tip.Subject, f.Message) {
		return false
	}
	when := time.Unix(tip.Unix, 0)
	if !f.Since.IsZero() && when.Before(f.Since.Truncate(time.Minute)) {
		return false
	}
	if !f.Until.IsZero() && when.After(f.Until.Truncate(time.Minute).Add(time.Minute-time.Second)) {
		return false
	}
	return true
}

func (f branchListFilter) matchesLocal(branch repository.Branch, tips map[string]repository.BranchTip) bool {
	if f.Scope == "remote" || f.Remote != "" {
		return false
	}
	if f.Name != "" && !containsFold(branch.Name+" "+branch.DisplayName, f.Name) {
		return false
	}
	upstream := ""
	if branch.UpstreamRemote != "" {
		upstream = branch.UpstreamRemote + "/" + branch.UpstreamBranch
	}
	if f.Upstream != "" && !containsFold(upstream, f.Upstream) {
		return false
	}
	ahead, _ := strconv.Atoi(branch.Ahead)
	behind, _ := strconv.Atoi(branch.Behind)
	switch f.Status {
	case "unpushed":
		if ahead == 0 {
			return false
		}
	case "behind":
		if behind == 0 {
			return false
		}
	case "gone":
		if !branch.UpstreamGone {
			return false
		}
	case "none":
		if upstream != "" {
			return false
		}
	}
	return f.tipMatches(tips, branch.Name)
}

func (f branchListFilter) matchesRemote(entry remoteBranchEntry, tips map[string]repository.BranchTip) bool {
	if f.Scope == "local" || f.Status != "" || f.Upstream != "" {
		return false
	}
	if f.Remote != "" && entry.remote.Name != f.Remote {
		return false
	}
	if f.Name != "" && !containsFold(entry.ref(), f.Name) {
		return false
	}
	return f.tipMatches(tips, entry.ref())
}

// summary says what the filter narrows to, for the chip under the title.
func (f branchListFilter) parts() []string {
	var parts []string
	add := func(text string) {
		if text != "" {
			parts = append(parts, text)
		}
	}
	add(f.Name)
	switch f.Scope {
	case "local":
		add(tr("Local"))
	case "remote":
		add(tr("Remote"))
	}
	add(f.Remote)
	add(f.Author)
	add(f.Message)
	add(f.Upstream)
	add(branchStatusLabel(f.Status))
	add(commitFilterTimeSummary(repository.CommitFilter{Since: f.Since, Until: f.Until}))
	return parts
}

func branchStatusLabel(status string) string {
	switch status {
	case "unpushed":
		return tr("Unpushed commits")
	case "behind":
		return tr("Behind upstream")
	case "gone":
		return tr("Upstream gone")
	case "none":
		return tr("No upstream")
	case branchStatusSquashed:
		return tr("Squash merged")
	}
	return ""
}

// openBranchListFilter shows the modal on the filter that is applied.
func (a *app) openBranchListFilter() {
	a.branchListDraft = a.branchListFilterApplied
	a.branchListFilterOpen = true
	a.loadCommitAuthors()
	a.requestBranchTips(false)
}

func (a *app) closeBranchListFilter() { a.branchListFilterOpen = false }

// applyBranchListFilter narrows the list to the draft and closes the modal.
func (a *app) applyBranchListFilter() {
	a.setBranchListFilter(a.branchListDraft)
	a.branchListFilterOpen = false
}

func (a *app) clearBranchListFilter() {
	a.branchListDraft = branchListFilter{}
	a.setBranchListFilter(branchListFilter{})
}

func (a *app) setBranchListFilter(filter branchListFilter) {
	a.branchListFilterApplied = filter
	a.branchRowsVersion++
	if filter.usesTips() {
		a.requestBranchTips(false)
	}
	a.syncBranchRow()
	a.resetBranchCommits()
}

// requestBranchTips reads the branches' tips in the background, once for the
// snapshot on screen unless force asks again. The list rows are made again
// when they arrive.
func (a *app) requestBranchTips(force bool) {
	if a.session == nil || a.branchTipsLoading {
		return
	}
	if !force && a.branchTips != nil && a.branchTipsSeq == a.snapshotSeq {
		return
	}
	reader, ok := a.session.(repository.BranchTipsSession)
	if !ok {
		a.branchTipsError = tr("This repository cannot list its branch tips.")
		return
	}
	a.branchTipsLoading, a.branchTipsError = true, ""
	a.branchTipsToken++
	token, seq, generation := a.branchTipsToken, a.snapshotSeq, a.generation
	ctx := a.branchPageContext()
	go func() {
		defer a.recoverBackground()
		tips, err := reader.BranchTips(ctx)
		a.updateChanged(func() bool {
			if generation != a.generation || token != a.branchTipsToken {
				return false
			}
			a.branchTipsLoading = false
			if err != nil {
				a.branchTipsError = safeError(err)
				return true
			}
			a.branchTips, a.branchTipsSeq = tips, seq
			a.branchRowsVersion++
			return true
		})
	}()
}

// ensureBranchTips reads the tips the applied filter depends on, when they are
// missing or belong to an older snapshot.
func (a *app) ensureBranchTips() {
	if a.branchListFilterApplied.usesTips() || a.branchSortKey() == branchSortRecent {
		a.requestBranchTips(false)
	}
}

// branchListFilterModal is the filter's dialog, in the commit filter's form.
func (a *app) branchListFilterModal() {
	a.actionDialog(func() bool { return a.branchListFilterOpen }, 560, "Filter branches", a.closeBranchListFilter, func(_, _ ui.Element) {
		a.dialogHeader(filterIcon, tr("Filter branches"), func() string {
			return tr("Narrow the list by name, remote, author, last commit and state.")
		}, "Close filter", a.closeBranchListFilter)
		ui.Divider()
		ui.ScrollView().Style(s.MaxHeight(520), s.Width(s.Fill), s.Shrink(1)).Children(func() {
			a.branchListFilterBody(&a.branchListDraft)
		})
		ui.Divider()
		a.branchListFilterFooter()
	})
}

// filterField is one captioned field of the dialog.
func filterField(icon *ui.SVG, caption string, content func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			if icon != nil {
				ui.Icon(icon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			}
			ui.Text(tr(caption)).Style(s.FontWeight(s.Bold), smallText(1))
		})
		content()
	})
}

// filterChoice builds a select over fixed choices, value/label pairs, the first
// of which is the empty value.
func filterChoice(value *string, label string, choices [][2]string) {
	values := make([]string, len(choices))
	names := map[string]string{}
	for i, choice := range choices {
		values[i], names[choice[0]] = choice[0], tr(choice[1])
	}
	selects := ui.SelectBase(bind(value))
	selects.Trigger.Label(tr(label)).Style(s.Grow(1), s.Padding(7, 10), s.Gap(8), s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
	recordedInput(selects.Trigger).Children(func() {
		ui.Text(live(func() string { return names[*value] })).Style(s.Grow(1))
	})
	window := ui.Current()
	selects.Popup(func(panel ui.Element) {
		panel.Style(s.Padding(4), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
		filterPopupList(ui.Untrack(window.Theme), func() {
			for _, choice := range values {
				selects.Item(choice).Style(s.Padding(7, 10), s.Hover(s.Background(s.Palette.SurfaceHover))).Children(func() {
					ui.Text(names[choice]).Style(s.SingleLine(true))
				})
			}
		})
	})
}

func (a *app) branchListFilterBody(draft *branchListFilter) {
	search := func(value *string, placeholder string) *ui.TextInputElement {
		field := searchField(bind(value)).Placeholder(tr(placeholder))
		recordedField(field.Element).Label(tr(placeholder))
		return field
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(16), s.Padding(0, 6, 0, 0)).Children(func() {
		filterField(searchIcon, "Name", func() {
			search(&draft.Name, "Search branch names").OnSubmit(handler(a.applyBranchListFilter))
		})
		filterField(branchesIcon, "Show", func() {
			filterChoice(&draft.Scope, "Local or remote branches", [][2]string{
				{"", "All branches"}, {"local", "Local branches"}, {"remote", "Remote branches"},
			})
		})
		ui.Show(live(func() bool { return draft.Scope != "local" && len(a.snapshot.Remotes) > 0 }), func() {
			filterField(remotesIcon, "Remote", func() {
				choices := [][2]string{{"", "Any remote"}}
				for _, remote := range a.snapshot.Remotes {
					choices = append(choices, [2]string{remote.Name, remote.Name})
				}
				filterChoice(&draft.Remote, "Filter by remote", choices)
			})
		})
		filterField(personIcon, "Author or co-author of the last commit", func() {
			combo := ui.ComboboxBase(bind(&draft.Author))
			combo.Input.Placeholder(tr("Any author"))
			recordedInput(sunken(combo.Input.Element)).Label(tr("Filter by author")).Style(s.Grow(1), s.Padding(7, 10),
				s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
			window := ui.Current()
			combo.Popup(func(panel ui.Element) {
				panel.Style(s.Padding(4), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
				filterPopupList(ui.Untrack(window.Theme), func() {
					ui.DynamicOn(live(func() string {
						return strings.Join(a.filterAuthorChoices(combo.Filter(), combo.Filtering()), "\x00")
					}), func(joined string) {
						if joined == "" {
							return
						}
						for _, author := range strings.Split(joined, "\x00") {
							combo.Item(author).Style(s.Padding(7, 10), s.Hover(s.Background(s.Palette.SurfaceHover))).Children(func() {
								ui.Text(author).Style(s.SingleLine(true)).Tooltip(author)
							})
						}
					})
					comboEmpty(combo, tr("No authors match"))
				})
			})
		})
		filterField(commitIcon, "Last commit message", func() {
			search(&draft.Message, "Search the last commit's message")
		})
		ui.Show(live(func() bool { return draft.Scope != "remote" && draft.Remote == "" }), func() {
			filterField(pullIcon, "Upstream", func() { search(&draft.Upstream, "Search upstream names") })
			filterField(branchIcon, "State", func() {
				filterChoice(&draft.Status, "Filter by state", [][2]string{
					{"", "Any state"}, {"unpushed", "Unpushed commits"}, {"behind", "Behind upstream"},
					{"gone", "Upstream gone"}, {"none", "No upstream"}, {branchStatusSquashed, "Squash merged"},
				})
			})
		})
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Icon(historyIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
				ui.Text(tr("Last commit time")).Style(s.FontWeight(s.Bold), smallText(1))
			})
			commitFilterTimeBound(tr("From"), &draft.Since)
			commitFilterTimeBound(tr("To"), &draft.Until)
		})
	})
}

// branchListFilterFooter says how many branches match, and offers the actions.
func (a *app) branchListFilterFooter() {
	reading := func() bool { return a.branchTipsLoading && a.branchListDraft.usesTips() }
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(live(func() string {
			if reading() {
				return tr("Reading the branches' last commits…")
			}
			return a.branchTipsError
		})).Style(s.Grow(1), smallText(1), restyled(func(t *ui.Theme) s.Attr {
			if !reading() && a.branchTipsError != "" {
				return s.TextColor(t.Danger)
			}
			return s.TextColor(t.TextMuted)
		}))
		iconButton("Clear filters", "Show every branch again", closeIcon, nil, a.clearBranchListFilter)
		primaryIconButton("Filter branches", "Apply the filter", searchIcon, func() bool { return false }, a.applyBranchListFilter)
	})
}
