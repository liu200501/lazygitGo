package app

import (
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The list filters of Tags, Stash, Worktrees and Submodules share one dialog,
// opened from a button at the top of the list like the commit pages' filters.
// A page says which fields it has and how an item passes them; the dialog, its
// drafts, its summary chip and its reset are common.

type listFilterKind uint8

const (
	listFilterText listFilterKind = iota
	listFilterChoice
	listFilterTime
)

// listFilterField is one control of a filter dialog. A choice offers options,
// which are translated unless raw (data such as a host name), with a count of
// what each would keep.
type listFilterField struct {
	key         string
	label       string
	placeholder string
	icon        *ui.SVG
	kind        listFilterKind
	options     func() []string
	raw         bool
	count       func(option string) int
	// half puts a text field beside the next half field instead of alone.
	half bool
}

// listFilterValue is what the fields hold: text by key, chosen options by key,
// and one time window.
type listFilterValue struct {
	Texts   map[string]string
	Choices map[string]map[string]bool
	Since   time.Time
	Until   time.Time
}

func (v listFilterValue) text(key string) string { return strings.TrimSpace(v.Texts[key]) }

// chosen reports whether option is on, and whether the field chose anything at
// all: a choice with nothing on leaves that side open.
func (v listFilterValue) chosen(key, option string) (on, any bool) {
	for _, picked := range v.Choices[key] {
		any = any || picked
	}
	return v.Choices[key][option], any
}

func (v listFilterValue) clone() listFilterValue {
	out := listFilterValue{Texts: map[string]string{}, Choices: map[string]map[string]bool{},
		Since: v.Since, Until: v.Until}
	for key, text := range v.Texts {
		out.Texts[key] = text
	}
	for key, options := range v.Choices {
		out.Choices[key] = map[string]bool{}
		for option, on := range options {
			out.Choices[key][option] = on
		}
	}
	return out
}

func (v listFilterValue) normalized() listFilterValue {
	out := v.clone()
	for key, text := range out.Texts {
		if text = strings.TrimSpace(text); text == "" {
			delete(out.Texts, key)
		} else {
			out.Texts[key] = text
		}
	}
	for key, options := range out.Choices {
		for option, on := range options {
			if !on {
				delete(options, option)
			}
		}
		if len(options) == 0 {
			delete(out.Choices, key)
		}
	}
	out.Since, out.Until = commitFilterMinute(v.Since), commitFilterMinute(v.Until)
	return out
}

func (v listFilterValue) active() bool {
	for _, text := range v.Texts {
		if strings.TrimSpace(text) != "" {
			return true
		}
	}
	for _, options := range v.Choices {
		for _, on := range options {
			if on {
				return true
			}
		}
	}
	return !v.Since.IsZero() || !v.Until.IsZero()
}

// inWindow reports whether unix lies inside the window, whose end takes the
// whole minute, like the commit filter's. An item with no time passes only an
// open window.
func (v listFilterValue) inWindow(unix int64) bool {
	if v.Since.IsZero() && v.Until.IsZero() {
		return true
	}
	if unix == 0 {
		return false
	}
	at := time.Unix(unix, 0)
	if !v.Since.IsZero() && at.Before(v.Since) {
		return false
	}
	return v.Until.IsZero() || !at.After(v.Until.Add(time.Minute-time.Second))
}

// slicesKeep returns the rows keep accepts, in order.
func slicesKeep(rows []int, keep func(int) bool) []int {
	kept := make([]int, 0, len(rows))
	for _, row := range rows {
		if keep(row) {
			kept = append(kept, row)
		}
	}
	return kept
}

// listFilterState is one page's dialog: whether it is open, the draft it edits
// and the filter in force.
type listFilterState struct {
	open    bool
	draft   listFilterValue
	applied listFilterValue
}

// listFilterSpec describes a page's filter at the moment it is drawn.
type listFilterSpec struct {
	title    string
	subtitle string
	tooltip  string
	fields   []listFilterField
	// changed runs after the filter changes, so the page chooses its first row.
	changed func()
}

func (s *listFilterState) summary(spec listFilterSpec) string {
	var parts []string
	for _, field := range spec.fields {
		switch field.kind {
		case listFilterText:
			if text := s.applied.text(field.key); text != "" {
				parts = append(parts, fmt.Sprintf("%q", text))
			}
		case listFilterChoice:
			var names []string
			for _, option := range field.options() {
				if on, _ := s.applied.chosen(field.key, option); on {
					if field.raw {
						names = append(names, option)
					} else {
						names = append(names, tr(option))
					}
				}
			}
			if len(names) > 0 {
				parts = append(parts, strings.Join(names, ", "))
			}
		}
	}
	if window := commitFilterTimeSummary(repository.CommitFilter{Since: s.applied.Since, Until: s.applied.Until}); window != "" {
		parts = append(parts, window)
	}
	summary := strings.Join(parts, " · ")
	if runes := []rune(summary); len(runes) > 40 {
		return string(runes[:39]) + "…"
	}
	return summary
}

// listFilterButton is the filter button of a list's heading; it is lit while a
// filter is in force.
func (a *app) listFilterButton(state *listFilterState, spec listFilterSpec) {
	commitFilterButton(spec.tooltip, func() bool { return state.applied.active() }, func() {
		state.draft = state.applied.clone()
		state.open = true
	})
}

// listFilterChip shows what the filter in force narrows to, under the heading.
func (a *app) listFilterChip(state *listFilterState, spec listFilterSpec) {
	ui.Show(live(func() bool { return state.applied.active() }), func() {
		ui.Row().Style(s.Align(s.Center)).Children(func() {
			ui.Badge(live(func() string { return state.summary(spec) }))
		})
	})
}

func (a *app) applyListFilter(state *listFilterState, spec listFilterSpec) {
	state.applied = state.draft.normalized()
	state.draft = state.applied.clone()
	state.open = false
	if spec.changed != nil {
		spec.changed()
	}
}

func (a *app) clearListFilter(state *listFilterState, spec listFilterSpec) {
	state.applied, state.draft = listFilterValue{}, listFilterValue{}
	state.open = false
	if spec.changed != nil {
		spec.changed()
	}
}

// listFilterModal shows a list's filter dialog while state.open.
func (a *app) listFilterModal(state *listFilterState, spec func() listFilterSpec) {
	closeDialog := func() { state.open = false }
	modalOverlay(func() bool { return state.open }, func() {
		if state.draft.Texts == nil {
			state.draft.Texts = map[string]string{}
		}
		if state.draft.Choices == nil {
			state.draft.Choices = map[string]map[string]bool{}
		}
		// The options and their counts are those of the time it opens.
		spec := ui.Untrack(spec)
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.OverlayShortcut(0, ui.KeyEscape, handler(closeDialog))
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr(spec.title))
			panel.Style(s.Width(560), s.MaxWidth(s.Percent(92)), s.MaxHeight(s.Percent(94)), s.Padding(22), s.Gap(16),
				s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 4) }))
			panel.OnPressOutside(handler(closeDialog))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Box().Style(s.Width(34), s.Height(34), s.Radius(9), s.Align(s.Center), s.Justify(s.Center),
						s.Background(s.Palette.Accent.Alpha(0.14))).Children(func() {
						ui.Icon(filterIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
					})
					ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
						ui.Text(tr(spec.title)).Style(s.FontSize(19), s.FontWeight(s.Bold))
						ui.Text(tr(spec.subtitle)).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
					})
					iconButton("Close filter", "Escape", closeIcon, nil, closeDialog)
				})
				ui.Divider()
				ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
					a.listFilterBody(state, spec)
				})
				ui.Divider()
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Spacer().Style(s.Grow(1))
					dialogSecondaryButton(tr("Clear")).OnClick(handler(func() { a.clearListFilter(state, spec) }))
					navPrimaryButton(tr("Apply filter")).OnClick(handler(func() { a.applyListFilter(state, spec) }))
				})
			})
		})
	})
}

func (a *app) listFilterBody(state *listFilterState, spec listFilterSpec) {
	label := func(icon *ui.SVG, text string) {
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			if icon != nil {
				ui.Icon(icon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			}
			ui.Text(tr(text)).Style(s.FontWeight(s.Bold), smallText(1))
		})
	}
	textField := func(field listFilterField, half bool) {
		col := ui.Column().Style(s.Gap(8))
		if half {
			col.Style(s.Grow(1), s.Basis(0), s.MinWidth(0))
		} else {
			col.Style(s.Width(s.Fill))
		}
		col.Children(func() {
			label(field.icon, field.label)
			value := bindFunc(func() string { return state.draft.Texts[field.key] }, func(v string) {
				state.draft.Texts[field.key] = v
			})
			input := ui.TextInput(value).Placeholder(tr(field.placeholder)).OnSubmit(handler(func() {
				a.applyListFilter(state, spec)
			}))
			recordedField(input.Element).Label(tr(field.label)).Style(s.Width(s.Fill))
		})
	}
	const columns = 4
	ui.Column().Style(s.Width(s.Fill), s.Gap(18), s.Padding(0, 6, 0, 0)).Children(func() {
		fields := spec.fields
		for index := 0; index < len(fields); index++ {
			field := fields[index]
			switch field.kind {
			case listFilterText:
				if field.half && index+1 < len(fields) && fields[index+1].kind == listFilterText && fields[index+1].half {
					next := fields[index+1]
					ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
						textField(field, true)
						textField(next, true)
					})
					index++
					continue
				}
				textField(field, false)
			case listFilterChoice:
				options := field.options()
				if len(options) == 0 {
					continue
				}
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
						label(field.icon, field.label)
						ui.Spacer().Style(s.Grow(1))
						any := navButtonBase().Label(tr("Any")).Style(s.Padding(2, 6))
						any.OnClick(handler(func() { state.draft.Choices[field.key] = map[string]bool{} }))
						any.Children(func() {
							ui.Text(tr("Any")).Style(s.TextColor(s.Palette.Accent), smallText(1))
						})
					})
					for start := 0; start < len(options); start += columns {
						ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
							for _, option := range options[start:min(start+columns, len(options))] {
								name := option
								if !field.raw {
									name = tr(option)
								}
								count := 0
								if field.count != nil {
									count = field.count(option)
								}
								on := func() bool { return state.draft.Choices[field.key][option] }
								checked := bindFunc(on, func(v bool) {
									if state.draft.Choices[field.key] == nil {
										state.draft.Choices[field.key] = map[string]bool{}
									}
									state.draft.Choices[field.key][option] = v
								})
								if count >= 0 {
									name = fmt.Sprintf("%s (%d)", name, count)
								}
								ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
									recordedInput(ui.Checkbox(checked, name)).
										Disabled(liveBool(func() bool { return count == 0 && !on() }))
								})
							}
						})
					}
				})
			case listFilterTime:
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
						label(historyIcon, field.label)
						ui.Spacer().Style(s.Grow(1))
						for _, preset := range []struct {
							label string
							days  int
						}{{"Today", 0}, {"7 days", 7}, {"30 days", 30}} {
							button := navButton(tr(preset.label)).Style(s.Padding(3, 9))
							button.OnClick(handler(func() {
								now := time.Now()
								start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
								state.draft.Since = start.AddDate(0, 0, -preset.days)
								state.draft.Until = time.Time{}
							}))
						}
					})
					commitFilterTimeBound(tr("From"), &state.draft.Since)
					commitFilterTimeBound(tr("To"), &state.draft.Until)
				})
			}
		}
	})
}

// listFilterPage names one page's filter for the shell and the repository reset.
type listFilterPage struct {
	state *listFilterState
	spec  func() listFilterSpec
}

func (a *app) listFilterPages() []listFilterPage {
	return []listFilterPage{
		{&a.tagFilterState, a.tagFilterSpec},
		{&a.stashFilterState, a.stashFilterSpec},
		{&a.worktreeFilterState, a.worktreeFilterSpec},
		{&a.submoduleFilterState, a.submoduleFilterSpec},
	}
}

func (a *app) listFilterModals() {
	for _, page := range a.listFilterPages() {
		a.listFilterModal(page.state, page.spec)
	}
}

func (a *app) resetListFilters() {
	for _, page := range a.listFilterPages() {
		*page.state = listFilterState{}
	}
}

func (a *app) listFilterOpen() bool {
	for _, page := range a.listFilterPages() {
		if page.state.open {
			return true
		}
	}
	return false
}

// ---- Tags -----------------------------------------------------------------

var tagKinds = []string{"Annotated", "Lightweight"}

func tagKind(tag repository.Tag) string {
	if tag.Message != "" {
		return "Annotated"
	}
	return "Lightweight"
}

func tagPasses(tag repository.Tag, v listFilterValue) bool {
	if !containsFold(tag.Name, v.text("name")) || !containsFold(tag.Message, v.text("message")) {
		return false
	}
	on, any := v.chosen("kind", tagKind(tag))
	return !any || on
}

func (a *app) tagFilterSpec() listFilterSpec {
	return listFilterSpec{
		title:    "Filter tags",
		subtitle: "Narrow the tags by name, annotation and kind.",
		tooltip:  "Filter tags by name, annotation and kind",
		fields: []listFilterField{
			{key: "name", label: "Tag name", placeholder: "Any part of a name", kind: listFilterText, half: true},
			{key: "message", label: "Annotation", placeholder: "Words in the tag's message", kind: listFilterText, half: true},
			{key: "kind", label: "Kind", kind: listFilterChoice,
				options: func() []string { return tagKinds },
				count: func(option string) int {
					n := 0
					for _, tag := range a.snapshot.Tags {
						if tagKind(tag) == option {
							n++
						}
					}
					return n
				}},
		},
		changed: func() { a.selectTagRow(0) },
	}
}

// ---- Stash ----------------------------------------------------------------

// stashBranch is the branch a stash was made on: "On master: msg" and
// "WIP on master: msg" both name it before the first colon.
func stashBranch(name string) string {
	head, _, found := strings.Cut(name, ":")
	if !found {
		return ""
	}
	head = strings.TrimSpace(head)
	for _, prefix := range []string{"WIP on ", "On ", "index on "} {
		if strings.HasPrefix(head, prefix) {
			return strings.TrimPrefix(head, prefix)
		}
	}
	return ""
}

func stashPasses(stash repository.Stash, v listFilterValue) bool {
	if !containsFold(stash.Name, v.text("message")) || !containsFold(stashBranch(stash.Name), v.text("branch")) {
		return false
	}
	if author := v.text("author"); author != "" &&
		!containsFold(stash.AuthorName, author) && !containsFold(stash.AuthorEmail, author) {
		return false
	}
	return v.inWindow(stash.UnixTimestamp)
}

func (a *app) stashFilterSpec() listFilterSpec {
	return listFilterSpec{
		title:    "Filter saved work",
		subtitle: "Narrow the stashes by message, branch, author and time.",
		tooltip:  "Filter saved work by message, branch, author and time",
		fields: []listFilterField{
			{key: "message", label: "Message", placeholder: "Words in the stash's name", kind: listFilterText},
			{key: "branch", label: "Branch", placeholder: "Branch it was saved on", icon: branchIcon, kind: listFilterText, half: true},
			{key: "author", label: "Author", placeholder: "Name or email", icon: personIcon, kind: listFilterText, half: true},
			{key: "time", label: "Saved", kind: listFilterTime},
		},
		changed: func() { a.selectStashRow(0) },
	}
}

// ---- Worktrees --------------------------------------------------------------

var worktreeStates = []string{"Current", "Main", "Locked", "Missing", "Stale", "Has changes", "Ahead", "Behind"}

func (v listFilterValue) requiresWorktreeStatus() bool {
	state := v.Choices["state"]
	return state["Has changes"] || state["Ahead"] || state["Behind"] || !v.Since.IsZero() || !v.Until.IsZero()
}

func worktreeHasState(w repository.Worktree, state string) bool {
	switch state {
	case "Current":
		return w.Current
	case "Main":
		return w.Main
	case "Locked":
		return w.Locked
	case "Missing":
		return w.Missing
	case "Stale":
		return w.Prunable
	case "Has changes":
		return w.Staged+w.Modified+w.Untracked > 0
	case "Ahead":
		return w.Ahead > 0
	case "Behind":
		return w.Behind > 0
	}
	return false
}

func worktreePasses(w repository.Worktree, v listFilterValue) bool {
	if !containsFold(w.Name+"\x00"+w.Path, v.text("path")) || !containsFold(w.Branch+"\x00"+w.Head, v.text("branch")) {
		return false
	}
	// A state passes an item that has any chosen one.
	hit, any := false, false
	for _, state := range worktreeStates {
		if on, chose := v.chosen("state", state); chose {
			any = true
			hit = hit || (on && worktreeHasState(w, state))
		}
	}
	if any && !hit {
		return false
	}
	return v.inWindow(w.LastCommitAt)
}

func (a *app) worktreeFilterSpec() listFilterSpec {
	return listFilterSpec{
		title:    "Filter worktrees",
		subtitle: "Narrow the worktrees by name, branch, state and last commit.",
		tooltip:  "Filter worktrees by name, branch, state and last commit",
		fields: []listFilterField{
			{key: "path", label: "Name or path", placeholder: "Any part of a name or path", kind: listFilterText, half: true},
			{key: "branch", label: "Branch or commit", placeholder: "Branch name or hash", icon: branchIcon, kind: listFilterText, half: true},
			{key: "state", label: "State", kind: listFilterChoice,
				options: func() []string { return worktreeStates },
				count: func(option string) int {
					n := 0
					for _, w := range a.displayedWorktrees() {
						if w.StatusDeferred && (option == "Has changes" || option == "Ahead" || option == "Behind") {
							return -1
						}
						if worktreeHasState(w, option) {
							n++
						}
					}
					return n
				}},
			{key: "time", label: "Last commit", kind: listFilterTime},
		},
		changed: func() { a.selectWorktreeRow(0) },
	}
}

// ---- Submodules -------------------------------------------------------------

// submoduleHost is the server a submodule is cloned from: the host of an https
// or ssh URL, or of the scp-like form git@host:path.
func submoduleHost(rawURL string) string {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return ""
	}
	if parsed, err := url.Parse(rawURL); err == nil && parsed.Hostname() != "" {
		return parsed.Hostname()
	}
	if at := strings.Index(rawURL, "@"); at >= 0 {
		rest := rawURL[at+1:]
		if colon := strings.Index(rest, ":"); colon > 0 {
			return rest[:colon]
		}
	}
	return "Local path"
}

func (a *app) submoduleHosts() []string {
	seen := map[string]bool{}
	var hosts []string
	for _, submodule := range a.snapshot.Submodules {
		if host := submoduleHost(submodule.URL); host != "" && !seen[host] {
			seen[host] = true
			hosts = append(hosts, host)
		}
	}
	sort.Strings(hosts)
	return hosts
}

func submodulePasses(s repository.Submodule, v listFilterValue) bool {
	if !containsFold(s.Name+"\x00"+s.Path, v.text("path")) || !containsFold(s.URL, v.text("url")) {
		return false
	}
	on, any := v.chosen("host", submoduleHost(s.URL))
	return !any || on
}

func (a *app) submoduleFilterSpec() listFilterSpec {
	return listFilterSpec{
		title:    "Filter submodules",
		subtitle: "Narrow the submodules by name, path, URL and server.",
		tooltip:  "Filter submodules by name, path, URL and server",
		fields: []listFilterField{
			{key: "path", label: "Name or path", placeholder: "Any part of a name or path", kind: listFilterText, half: true},
			{key: "url", label: "Repository URL", placeholder: "Any part of the URL", kind: listFilterText, half: true},
			{key: "host", label: "Server", kind: listFilterChoice, raw: true,
				options: a.submoduleHosts,
				count: func(option string) int {
					n := 0
					for _, s := range a.snapshot.Submodules {
						if submoduleHost(s.URL) == option {
							n++
						}
					}
					return n
				}},
		},
		changed: func() { a.selectSubmoduleRow(0) },
	}
}
