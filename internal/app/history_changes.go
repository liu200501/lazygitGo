package app

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	s "github.com/egoist/mygo/style"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

const historyChangesLabel = "Search code changes"

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
type historyChangesState struct {
	open         bool
	focusPending bool
	focus        ui.Element
	draft        repository.HistoryChangeQuery
	applied      repository.HistoryChangeQuery
	page         repository.HistoryChangePage
	// kept are the hits of the batches before the one on screen: going on into
	// older history adds to them instead of replacing them.
	kept    []repository.HistoryChangeHit
	started bool
	loading bool
	stopped string
	err     string
	cancel  context.CancelFunc
	// carried is how many commits earlier pages of this search already checked
	// without finding anything: a search that finds nothing goes on to older
	// history by itself instead of waiting for a click on every page.
	carried     int
	token       uint64
	showFilters bool
	filterDraft repository.HistoryChangeQuery
	// expanded shows the text in an editor that fills the dialog.
	expanded bool
	scroll   *ui.ScrollState
}

func historyChangesCommandState(ctx commandContext) commandState {
	state := repositoryStateAllowBusy(ctx)
	if state.Enabled && !ctx.App.historyChangesAvailable() {
		state.Enabled = false
		state.DisabledReason = "Code change search requires the History view"
	}
	return state
}

// parseHistoryChangesPalette reads "changed:<text> branch:x path:y". The text
// is searched for exactly, so it is kept as typed, with its runs of spaces and
// its quotation marks; only a pair of quotes around all of it is taken off.
func parseHistoryChangesPalette(text string) (repository.HistoryChangeQuery, bool) {
	rest := strings.TrimLeft(text, " \t")
	const prefix = "changed:"
	if len(rest) < len(prefix) || !strings.EqualFold(rest[:len(prefix)], prefix) {
		return repository.HistoryChangeQuery{}, false
	}
	rest = strings.TrimLeft(rest[len(prefix):], " \t")
	query := repository.HistoryChangeQuery{IgnoreSpace: true}
	var kept strings.Builder
	blank := func(c byte) bool { return c == ' ' || c == '\t' }
	for at := 0; at < len(rest); {
		// The blanks before a word, and the word, which quotes hold together.
		start := at
		for at < len(rest) && blank(rest[at]) {
			at++
		}
		word := at
		for quoted := false; at < len(rest) && (quoted || !blank(rest[at])); at++ {
			if rest[at] == '"' {
				quoted = !quoted
			}
		}
		value := func(name string) (string, bool) {
			typed := rest[word:at]
			if len(typed) < len(name) || !strings.EqualFold(typed[:len(name)], name) {
				return "", false
			}
			return strings.ReplaceAll(typed[len(name):], `"`, ""), true
		}
		if ref, ok := value("branch:"); ok {
			query.Ref = ref
		} else if path, ok := value("path:"); ok {
			query.Path = path
		} else if kept.Len() == 0 {
			kept.WriteString(rest[word:at])
		} else {
			kept.WriteString(rest[start:at])
		}
	}
	// Blanks at the end are those before a filter, or still being typed.
	query.Text = strings.TrimRight(kept.String(), " \t")
	if n := len(query.Text); n > 0 && query.Text[0] == '"' && strings.Count(query.Text, `"`) <= 2 {
		if n > 1 && query.Text[n-1] == '"' {
			query.Text = query.Text[1 : n-1]
		} else if strings.Count(query.Text, `"`) == 1 {
			// The closing quote is not typed yet.
			query.Text = query.Text[1:]
		}
	}
	return query, true
}

func (a *app) historyChangesAvailable() bool {
	_, ok := a.session.(repository.HistoryChangeSession)
	return ok && a.sectionVisible(sectionHistory)
}

func (a *app) openHistoryChanges(query *repository.HistoryChangeQuery) {
	if !a.historyChangesAvailable() {
		return
	}
	a.closeCommitFilter()
	if query != nil && !a.historyChangesHolds(*query) {
		a.resetHistoryChanges()
		a.historyChanges.draft = *query
	}
	a.historyChanges.open = true
	a.historyChanges.focusPending = true
}

// historyChangesHolds reports whether the search already has results for this
// query, so reopening it brings them back instead of searching again.
func (a *app) historyChangesHolds(query repository.HistoryChangeQuery) bool {
	search := &a.historyChanges
	return search.started && search.applied == query
}

func (a *app) closeHistoryChanges() {
	a.historyChanges.expanded = false
	a.historyChanges.open = false
	a.historyChanges.showFilters = false
	if a.historyChanges.cancel != nil {
		a.historyChanges.cancel()
	}
}

// newHistoryChangesState is the search before anything is chosen. It ignores
// whitespace, so that code is found however it is spaced.
func newHistoryChangesState(token uint64) historyChangesState {
	return historyChangesState{token: token, draft: repository.HistoryChangeQuery{IgnoreSpace: true}}
}

func (a *app) resetHistoryChanges() {
	a.closeHistoryChanges()
	a.historyChanges = newHistoryChangesState(a.historyChanges.token + 1)
}

// clearHistoryChanges empties the text and the results and leaves the dialog
// open, with the scope (path, branch, dates) as it was.
func (a *app) clearHistoryChanges() {
	search := &a.historyChanges
	if search.cancel != nil {
		search.cancel()
		search.cancel = nil
	}
	search.token++
	search.draft.Text = ""
	search.applied = repository.HistoryChangeQuery{}
	search.page = repository.HistoryChangePage{}
	search.kept = nil
	search.carried = 0
	search.started, search.loading = false, false
	search.err, search.stopped = "", ""
	search.focusPending = true
}

func (a *app) startHistoryChanges() {
	search := &a.historyChanges
	if search.loading || search.draft.Text == "" {
		return
	}
	if search.expanded {
		a.collapseHistoryChangesText()
	}
	search.applied = search.draft
	if a.recordHistorySearch != nil {
		a.recordHistorySearch(search.applied)
	}
	search.showFilters = false
	search.kept = nil
	search.carried = 0
	a.readHistoryChanges(repository.HistoryChangeCursor{})
}

// continueHistoryChanges goes on into older history. The hits found so far stay
// on screen, and the new ones are added under them.
func (a *app) continueHistoryChanges() {
	search := &a.historyChanges
	if search.loading || !search.page.More {
		return
	}
	search.kept = append(search.kept, search.page.Hits...)
	search.carried += search.page.Scanned
	a.readHistoryChanges(search.page.Next)
}

func (a *app) readHistoryChanges(cursor repository.HistoryChangeCursor) {
	session, ok := a.session.(repository.HistoryChangeSession)
	if !ok {
		return
	}
	search := &a.historyChanges
	search.token++
	token := search.token
	query := search.applied
	query.Ref = strings.TrimSpace(query.Ref)
	if !query.Until.IsZero() {
		query.Until = query.Until.Truncate(time.Minute).Add(time.Minute - time.Second)
	}
	search.page = repository.HistoryChangePage{}
	search.started, search.loading = true, true
	search.err, search.stopped = "", ""
	if len(search.kept) == 0 {
		scrollToTop(search.scroll)
	}
	if search.cancel != nil {
		// A search started over a running one ends it: its Git processes must
		// not go on reading history for results nobody will see.
		search.cancel()
	}
	// The search ends when it stops making progress, not after a fixed time:
	// a large repository can take minutes and still be moving.
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	var idle atomic.Bool
	timer := safeAfterFunc(historyChangesIdleTimeout, func() { idle.Store(true); cancel() })
	search.cancel = func() { timer.Stop(); cancel() }

	publish := func(page repository.HistoryChangePage, finished bool, err error) {
		a.updateChanged(func() bool {
			if search.token != token {
				return false
			}
			search.page = page
			if finished {
				search.loading = false
				search.cancel = nil
				switch {
				case idle.Load():
					search.stopped = "Search timed out. Results are partial."
				case errors.Is(err, context.Canceled):
					search.stopped = "Search stopped. Results are partial."
				case errors.Is(err, context.DeadlineExceeded):
					search.stopped = "Search timed out. Results are partial."
				case errors.Is(err, repository.ErrSearchTextTooLong):
					search.err = tr("This is too much text to search for. Search a part of it, or turn Ignore whitespace off.")
				case err != nil:
					search.err = safeError(err)
				case page.More && len(page.Hits) == 0:
					a.continueHistoryChanges()
				}
			}
			return search.open
		})
	}
	go func() {
		defer a.recoverBackground()
		defer cancel()
		defer timer.Stop()
		page, err := session.SearchHistoryChanges(ctx, query, cursor, func(progress repository.HistoryChangePage) {
			timer.Reset(historyChangesIdleTimeout)
			publish(progress, false, nil)
		})
		publish(page, true, err)
	}()
}

// historyChangesIdleTimeout ends a search that has made no progress for this
// long.
const historyChangesIdleTimeout = 45 * time.Second

func (a *app) historyChangesModal() {
	search := &a.historyChanges
	modalOverlay(func() bool { return search.open }, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		start := handler(func() {
			if !search.showFilters {
				a.startHistoryChanges()
			}
		})
		back.OnShortcut(ui.Ctrl, ui.KeyEnter, safeEvent0(start))
		back.OnShortcut(ui.Cmd, ui.KeyEnter, safeEvent0(start))
		dismiss := handler(func() {
			switch {
			case search.showFilters:
			case search.expanded:
				a.collapseHistoryChangesText()
			default:
				a.closeHistoryChanges()
			}
		})
		back.OverlayShortcut(0, ui.KeyEscape, dismiss)
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr(historyChangesLabel)).Style(s.MaxWidth(s.Percent(94)),
				s.MaxHeight(s.Percent(94)), s.Padding(18), s.Gap(10),
				s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) }),
				s.Dynamic(func() s.Attr {
					trackUI()
					if search.expanded {
						return s.Of(s.Width(780), s.Height(520))
					}
					return s.Of(s.Width(720), s.Height(460))
				}))
			panel.OnPressOutside(safeEvent0(dismiss))
			panel.Children(func() {
				ui.DynamicOn(live(func() bool { return search.expanded }), func(expanded bool) {
					if expanded {
						a.historyChangesEditor()
						return
					}
					ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Text(tr(historyChangesLabel)).Style(s.Grow(1), s.FontSize(19), s.FontWeight(s.Bold))
						iconButton("Close", "Escape", closeIcon, nil, a.closeHistoryChanges)
					})
					a.historyChangesInput()
					a.historyChangesScope()
					ui.Divider()
					ui.ScrollView().TrackScroll(lazyScroll(&search.scroll)).Style(s.Grow(1), s.MinHeight(0)).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(a.historyChangesResults)
					})
					a.historyChangesFooter()
				})
			})
		})
	})
	a.historyChangesFilterModal()
}

func (a *app) historyChangesInput() {
	search := &a.historyChanges
	draft := &search.draft
	const textLabel = "Text to find in changes"
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(8)).Children(func() {
		ui.DynamicOn(live(func() bool { return strings.Contains(draft.Text, "\n") }), func(lines bool) {
			grow := s.Of(s.Grow(1), s.MinWidth(0))
			expand := func() {
				flatIconButton("Open in a larger editor", "Open in a larger editor", expandIcon, 14, 5, nil,
					func() { search.expanded = true })
			}
			if lines {
				ui.Row().Style(grow, s.Align(s.Start), s.Gap(4)).Children(func() {
					area := textArea(bind(&draft.Text)).Lines(3, 8)
					area.OnSubmit(handler(a.startHistoryChanges))
					area.Ref(&search.focus).Label(tr(textLabel)).Style(grow).AutoFocus()
					expand()
				})
				return
			}
			ui.Row().Style(grow, s.Height(36), s.Align(s.Center), s.Gap(4), s.Padding(0, 4, 0, 10),
				s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				cockpitRadius(0), s.FocusWithin(s.BorderColor(s.Palette.Accent))).Children(func() {
				input := ui.TextInputBase(bind(&draft.Text)).Placeholder(tr("Text to find in changes. You can paste several lines"))
				input.OnSubmit(handler(a.startHistoryChanges))
				// One line would take the line breaks of pasted code for spaces.
				input.OnPaste(safeEventBool(func(pasted string) bool {
					from, to := input.TextSelection()
					return a.pasteHistoryChangesLines(pasted, from, to)
				}))
				recordedField(input.Element).Ref(&search.focus).Label(tr(textLabel)).Style(grow,
					s.Background(s.Transparent), s.BorderWidth(0), s.Padding(0), s.Height(30)).AutoFocus()
				expand()
			})
		})
		ui.Watch(uiRevision().Get, func(_, _ int) {
			if search.focusPending {
				search.focusPending = false
				search.focus.Focus()
			}
		})
		ui.DynamicOn(live(func() bool { return search.loading }), func(loading bool) {
			label, icon, action := "Search", searchIcon, a.startHistoryChanges
			if loading {
				label, icon, action = "Stop search", closeIcon, func() { search.cancel() }
			}
			button := navPrimaryButton("").Label(tr(label)).Tooltip(tr(label)).
				Style(s.Width(40), s.Height(36), s.Padding(0), s.Align(s.Center), s.Justify(s.Center)).
				Disabled(liveBool(func() bool { return !search.loading && draft.Text == "" }))
			button.Children(func() { ui.Icon(icon).Style(s.FontSize(17)) })
			button.OnClick(handler(action))
		})
	})
}

// historyChangesEditor is the text to search for in a room of its own, for
// code too long for the box above the results.
func (a *app) historyChangesEditor() {
	search := &a.historyChanges
	draft := &search.draft
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(tr("Text to find in changes")).Style(s.Grow(1), s.FontSize(19), s.FontWeight(s.Bold))
		iconButton("Back to the search", "Escape", shrinkIcon, nil, a.collapseHistoryChangesText)
	})
	area := textArea(bind(&draft.Text))
	area.OnSubmit(handler(a.startHistoryChanges))
	// Only the count of a text takes in several lines.
	area.OnPaste(safeEventBool(func(pasted string) bool {
		if strings.Contains(strings.TrimRight(pasted, "\r\n"), "\n") {
			draft.Occurrences = true
		}
		return false
	}))
	area.Label(tr("Text to find in changes")).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Font("monospace")).AutoFocus()
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(live(func() string {
			if draft.Text == "" {
				return tr("You can paste several lines of code at once. Line breaks and indentation are kept.")
			}
			return trf("%d lines", strings.Count(draft.Text, "\n")+1)
		})).Style(s.Grow(1), s.MinWidth(0), s.TextColor(s.Palette.TextMuted), smallText(1))
		dialogSecondaryButton(tr("Done")).OnClick(handler(a.collapseHistoryChangesText))
		navPrimaryButton(tr("Search")).Disabled(liveBool(func() bool { return search.loading || draft.Text == "" })).
			OnClick(handler(a.startHistoryChanges))
	})
}

func (a *app) collapseHistoryChangesText() {
	// The line break a copied block ends with is not part of the search, as
	// when it is pasted into the small box.
	a.historyChanges.draft.Text = strings.TrimRight(a.historyChanges.draft.Text, "\n")
	a.historyChanges.expanded = false
	a.historyChanges.focusPending = true
}

// pasteHistoryChangesLines puts several pasted lines in place of the runes
// from a to b of the text, which turns the box into one that shows them. It
// reports false for a paste of one line, which the box takes itself.
func (a *app) pasteHistoryChangesLines(pasted string, from, to int) bool {
	pasted = strings.TrimRight(strings.ReplaceAll(pasted, "\r\n", "\n"), "\n")
	if !strings.Contains(pasted, "\n") {
		return false
	}
	search := &a.historyChanges
	text := []rune(search.draft.Text)
	from, to = max(0, min(from, len(text))), max(0, min(to, len(text)))
	search.draft.Text = string(text[:min(from, to)]) + pasted + string(text[max(from, to):])
	// Only the count of a text takes in several lines, as when code selected
	// in the editor is searched for.
	search.draft.Occurrences = true
	search.focusPending = true
	return true
}

func (a *app) historyChangesScope() {
	search := &a.historyChanges
	draft := &search.draft
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
		mode := bindFunc(func() int {
			if draft.Occurrences {
				return 1
			}
			return 0
		}, func(chosen int) {
			draft.Occurrences = chosen == 1
			// The tab picks what the results mean, so a search that already ran
			// is repeated in the new mode instead of leaving the old results up.
			if search.started && !search.loading && draft.Text != "" {
				a.startHistoryChanges()
			}
		})
		recordedInput(ui.Tabs(mode, tr("Changed lines"), tr("Occurrence count")).Element).Label(tr("Search mode")).
			Tooltip(tr("Find commits where the text became more or less frequent in a file."))
		ui.Spacer()
		ui.Show(live(func() bool { return !draft.Regex }), func() {
			spaceless := bindFunc(func() bool { return draft.IgnoreSpace }, func(on bool) {
				draft.IgnoreSpace = on
				if search.started && !search.loading && draft.Text != "" {
					a.startHistoryChanges()
				}
			})
			settingsSwitchControl("Ignore whitespace", "", spaceless)
		})
		ui.Show(live(func() bool { return draft.Text != "" || search.started }), func() {
			iconButton("Clear search", "Clear the text and the results", closeIcon, nil, a.clearHistoryChanges)
		})
		ui.Show(live(func() bool { return search.started }), func() {
			iconButton("Search again", "Run the search again, for commits made since", refreshIcon,
				func() bool { return search.loading }, a.startHistoryChanges)
		})
		active := func() bool {
			return draft.AllBranches || draft.Path != "" || draft.Regex ||
				(draft.Ref != "" && draft.Ref != "HEAD") || !draft.Since.IsZero() || !draft.Until.IsZero()
		}
		button := compactIconButton(navButtonBase()).Label(tr("Search filters")).Tooltip(tr("Search filters")).
			Checked(liveBool(func() bool { return search.showFilters })).
			Disabled(liveBool(func() bool { return search.loading }))
		button.Style(themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }), s.Dynamic(func() s.Attr {
			trackUI()
			if active() {
				return s.Of(s.Background(onFill()), s.Hover(s.Background(onFillHover())))
			}
			return s.Of(s.Background(s.Palette.Surface), s.Hover(s.Background(s.Palette.SurfaceHover)))
		}))
		button.Children(func() {
			ui.Icon(filterIcon).Style(s.FontSize(16), s.Dynamic(func() s.Attr {
				trackUI()
				if active() {
					return s.TextColor(s.Palette.AccentText)
				}
				return s.Attr{}
			}))
		})
		button.OnClick(handler(func() {
			search.filterDraft = search.draft
			search.showFilters = true
		}))
	})
}

func (a *app) historyChangesFilterModal() {
	search := &a.historyChanges
	draft := &search.filterDraft
	closeFilters := func() { search.showFilters = false }
	applyFilters := func() {
		search.draft = *draft
		closeFilters()
		if search.started && search.draft != search.applied {
			a.startHistoryChanges()
		}
	}
	modalOverlay(func() bool { return search.open && search.showFilters }, func() {
		back := modalBackdrop().Style(s.Background(s.RGBA(0, 0, 0, 0.48)))
		modalEnter(back)
		back.OverlayShortcut(0, ui.KeyEscape, handler(closeFilters))
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("Search filters")).Style(s.Width(470),
				s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(94)), s.Padding(18), s.Gap(12),
				s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) }))
			panel.OnPressOutside(handler(closeFilters))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(tr("Search filters")).Style(s.Grow(1), s.FontSize(19), s.FontWeight(s.Bold))
					iconButton("Close", "Escape", closeIcon, nil, closeFilters)
				})
				ui.ScrollView().Style(s.MaxHeight(330)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
							ui.Text(tr("File or folder")).Style(s.FontWeight(s.Bold))
							input := textInput(bind(&draft.Path)).Placeholder(tr("Whole repository"))
							recordedField(input.Element).Label(tr("File or folder")).Style(s.Width(s.Fill)).AutoFocus()
						})
						ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
							ui.Text(tr("Branch, tag or range")).Style(s.FontWeight(s.Bold))
							input := textInput(bind(&draft.Ref)).Placeholder(tr("HEAD or v1.0..v2.0"))
							recordedField(input.Element).Label(tr("Branch, tag or range")).Style(s.Width(s.Fill)).
								Disabled(liveBool(func() bool { return draft.AllBranches }))
						})
						ui.Row().Style(s.Gap(14), s.Align(s.Center), s.Wrap(true)).Children(func() {
							settingsSwitchControl("All branches", "", bind(&draft.AllBranches))
							settingsSwitchControl("Regular expression", "", bind(&draft.Regex))
						})
						ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
							commitFilterTimeBound(tr("From"), &draft.Since)
							commitFilterTimeBound(tr("To"), &draft.Until)
						})
					})
				})
				ui.Divider()
				ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
					dialogSecondaryButton(tr("Cancel")).OnClick(handler(closeFilters))
					navPrimaryButton(tr("Apply")).Label(tr("Apply filters")).OnClick(handler(applyFilters))
				})
			})
		})
	})
}

func (a *app) historyChangesResults() {
	search := &a.historyChanges
	type shown struct {
		started, loading, stale bool
		token                   uint64
		hits, scanned           int
		stopped, err            string
	}
	ui.DynamicOn(live(func() shown {
		return shown{search.started, search.loading, search.draft != search.applied, search.token,
			len(search.kept) + len(search.page.Hits), search.carried + search.page.Scanned, search.stopped, search.err}
	}), func(now shown) {
		if !now.started {
			a.historyChangesIntro()
			return
		}
		muted := s.TextColor(s.Palette.TextMuted)
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(0, 0, 3, 0)).Children(func() {
			label := "Search results"
			switch {
			case now.loading:
				label = "Searching Git…"
				ui.Spinner().Label(tr(label))
			case now.stale:
				label = "Previous results"
			}
			ui.Text(tr(label)).Style(s.FontWeight(s.Bold), s.Grow(1))
			ui.Text(trf("%d checked · %d found", now.scanned, now.hits)).Style(muted)
		})
		if now.stopped != "" {
			ui.Text(tr(now.stopped)).Style(muted)
		}
		if now.err != "" {
			ui.Text(now.err).Style(s.TextColor(s.Palette.Danger))
		}
		if !now.loading && now.stopped == "" && now.err == "" && now.hits == 0 {
			ui.Text(tr("No matches in this batch.")).Style(muted)
		}
		for _, hit := range search.kept {
			a.historyChangeHitRow(hit)
		}
		for _, hit := range search.page.Hits {
			a.historyChangeHitRow(hit)
		}
		// A full batch means the text is common: say how to narrow it instead of
		// leaving the user to page through every commit that has it.
		if !now.loading && search.page.More && len(search.page.Hits) >= 50 {
			ui.Text(tr("This text is in many commits. Search a file or folder, an author or a date range to narrow it down.")).
				Style(muted, smallText(1))
		}
	})
}

// historyChangesIntro fills the dialog before a search: what the chosen tab
// finds, how the text is matched, and other ways in.
func (a *app) historyChangesIntro() {
	draft := &a.historyChanges.draft
	muted := s.TextColor(s.Palette.TextMuted)
	ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.Padding(6, 0)).Children(func() {
		ui.DynamicOn(live(func() bool { return draft.Occurrences }), func(occurrences bool) {
			icon, title, body := fileCodeIcon, "Changed lines", "Every commit that added or removed a line holding the text, including edits to that line."
			if occurrences {
				icon, title, body = searchIcon, "Occurrence count", "Only commits where the text became more or less frequent, such as where it first appeared. Takes several lines."
			}
			ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(12, 14), s.Background(s.Palette.Surface),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Icon(icon).Style(s.FontSize(15), s.TextColor(s.Palette.Accent))
					ui.Text(tr(title)).Style(s.FontWeight(s.Bold))
				})
				ui.Text(tr(body)).Style(muted, smallText(1))
			})
		})
		ui.DynamicOn(live(func() [2]bool { return [2]bool{draft.IgnoreSpace, draft.Regex} }), func(now [2]bool) {
			match := "The text is matched exactly: spaces, tabs, case and line breaks count."
			switch {
			case now[1]:
				match = "The text is read as a regular expression."
			case now[0]:
				match = "Spacing is ignored: a = 1 also finds a=1 and code wrapped over lines. Case still counts."
			}
			tip := func(icon *ui.SVG, text string) {
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Icon(icon).Style(s.FontSize(14), muted, s.NoShrink(true))
					ui.Text(tr(text)).Style(muted, smallText(1), s.Grow(1), s.MinWidth(0))
				})
			}
			tip(copyIcon, "You can paste several lines of code at once. Line breaks and indentation are kept.")
			tip(editIcon, match)
			tip(fileIcon, "Select code in the editor and right-click to search for it.")
			tip(filterIcon, "Use the filters to search one file or folder, another branch or a date range.")
		})
	})
}

func (a *app) historyChangeHitRow(hit repository.HistoryChangeHit) {
	muted := s.TextColor(s.Palette.TextMuted)
	icon := func(svg *ui.SVG, size float32) { ui.Icon(svg).Style(s.FontSize(size), muted) }
	row := navButtonBase().Label(hit.Commit.ShortHash + " " + hit.Commit.Subject + " " + hit.Path)
	row.Style(s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(8, 10), s.Gap(10), s.Align(s.Center), s.NoShrink(true),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }),
		s.Background(s.Palette.Surface), s.Hover(s.Background(s.Palette.SurfaceHover)))
	row.OnClick(handler(func() { a.openHistoryChangeHit(hit) }))
	row.Children(func() {
		icon(fileCodeIcon, 16)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.MinWidth(0)).Children(func() {
				// A merge is found only for what it changed beyond merging,
				// which its diff against the first parent may not show.
				if len(hit.Commit.Parents) > 1 {
					pillBadge(tr("Changed by the merge")).Style(s.NoShrink(true)).
						Tooltip(tr("This merge did not keep what merging its parents gives. The difference from its first parent may not show it."))
				}
				ui.Text(hit.Commit.Subject).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.MinWidth(0)).Tooltip(hit.Commit.Subject)
			})
			location := hit.Path
			if extra := len(hit.Files) - 1; extra > 0 {
				location = trf("%s and %d more files", hit.Path, extra)
			}
			ui.Row().Style(s.Gap(5), s.Align(s.Center), s.MinWidth(0)).Children(func() {
				icon(fileIcon, 12)
				locationText := ui.Text(location).Style(s.SingleLine(true), muted)
				files := hit.Files
				tip := richTip{Title: trf("%d files", len(files)), Mono: files, Font: a.settings.BufferFont}
				if len(files) > 12 {
					tip.Mono = files[:12]
					tip.Body = trf("and %d more", len(files)-12)
				}
				richTooltip(locationText, tip)
			})
			if hit.Commit.AuthorName != "" || len(hit.Commit.Tags()) > 0 {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					if hit.Commit.AuthorName != "" {
						icon(personIcon, 12)
						ui.Text(hit.Commit.AuthorName).Style(s.SingleLine(true), muted, smallText(1)).Tooltip(hit.Commit.AuthorEmail)
					}
					for _, tag := range hit.Commit.Tags() {
						icon(tagsIcon, 12)
						pillBadge(tag).Tooltip(tr("Tag"))
					}
				})
			}
		})
		ui.Column().Style(s.Align(s.End), s.Gap(2)).Children(func() {
			ui.Text(hit.Commit.ShortHash).Style(muted, s.SingleLine(true))
			if hit.Commit.UnixTimestamp != 0 {
				ui.Text(live(func() string { return relTime(hit.Commit.UnixTimestamp) })).Style(muted, s.SingleLine(true))
			}
		})
		icon(chevronRightIcon, 13)
	})
}

func (a *app) historyChangesFooter() {
	search := &a.historyChanges
	type shown struct {
		visible, next, stopped bool
	}
	ui.DynamicOn(live(func() shown {
		now := shown{next: search.page.More && search.err == "", stopped: search.stopped != ""}
		now.visible = !search.loading && search.started && search.draft == search.applied && now.next
		return now
	}), func(now shown) {
		if !now.visible {
			return
		}
		ui.Row().Style(s.Wrap(true), s.Justify(s.End), s.Align(s.Center), s.Gap(8)).Children(func() {
			if now.next {
				label := "Continue into older history"
				if now.stopped {
					label = "Resume search"
				}
				navPrimaryButton(tr(label)).OnClick(handler(a.continueHistoryChanges))
			}
		})
	})
}

func (a *app) openHistoryChangeHit(hit repository.HistoryChangeHit) {
	query := a.historyChanges.applied
	// Leaving for the commit keeps the results, and a search still running
	// keeps filling them, so reopening the search shows them again.
	a.historyChanges.open = false
	a.historyChanges.showFilters = false
	a.showCommitInHistory(hit.Commit.Hash)
	a.resetCommitDetails()
	a.historyDiffTarget = &historyDiffTarget{hash: hit.Commit.Hash, path: hit.Path, change: &query}
}

// A multiline literal can span changed and context lines. Use its first
// changed line when available and still reveal the file for binary matches.
func scrollToHistoryChange(state *editor.DiffState, query repository.HistoryChangeQuery) {
	match := func(line string) bool {
		return strings.Contains(line, query.Text)
	}
	expression := ""
	if query.Regex {
		expression = query.Text
	} else if query.IgnoreSpace {
		expression = repository.SpacelessPattern(query.Text)
	}
	if expression != "" {
		pattern, err := regexp.CompilePOSIX(expression)
		if err != nil {
			return
		}
		match = pattern.MatchString
	} else if parts := strings.Split(query.Text, "\n"); len(parts) > 1 {
		match = func(line string) bool {
			for _, part := range parts {
				if part != "" && strings.Contains(line, part) {
					return true
				}
			}
			return false
		}
	}
	for _, hunk := range state.Hunks() {
		for line := hunk.OldStart; line < hunk.OldEnd; line++ {
			if match(state.Old.Line(line)) {
				state.SetScrollY(state.LineTop(editor.DiffOld, line))
				return
			}
		}
		for line := hunk.NewStart; line < hunk.NewEnd; line++ {
			if match(state.New.Line(line)) {
				state.SetScrollY(state.LineTop(editor.DiffNew, line))
				return
			}
		}
	}
}
