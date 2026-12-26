package app

import (
	"context"
	"errors"
	"fmt"
	s "github.com/egoist/mygo/style"
	"os"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

// homeWorktreePickerState owns an on-demand read of one repository from Home.
// Nothing scans every recent repository: the user explicitly chooses a source
// before a session is opened, and the token keeps a closed/replaced picker from
// accepting an older result.
type homeWorktreePickerState struct {
	open      bool
	dropdown  bool
	menuOpen  bool
	source    string
	location  workspace.Location
	worktrees []repository.Worktree
	loading   bool
	err       string
	token     uint64
	cancel    context.CancelFunc
}

func (a *app) openHomeWorktrees(source string) {
	source = strings.TrimSpace(source)
	if source == "" || a.opener == nil {
		return
	}
	state := &a.homeWorktrees
	if state.cancel != nil {
		state.cancel()
	}
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	state.cancel = cancel
	state.token++
	token, generation := state.token, a.generation
	state.open = true
	state.dropdown = false
	state.source = source
	state.location = workspace.Location{}
	state.worktrees = nil
	state.loading = true
	state.err = ""
	go func() {
		defer a.recoverBackground()
		defer cancel()
		session, err := a.opener.Open(ctx, source)
		var snapshot repository.Snapshot
		var location workspace.Location
		if err == nil {
			defer closeRepositorySession(session)
			if lister, ok := session.(repository.WorktreeListSession); ok {
				requested, _ := workspace.Parse(source)
				snapshot.Root = requested.Root
				snapshot.Worktrees, err = lister.ListWorktrees(ctx)
			} else {
				snapshot, err = session.Snapshot(ctx)
			}
			location = openedLocation(session, snapshot, source)
		}
		a.update(func() {
			if token != a.homeWorktrees.token || generation != a.generation || !a.homeWorktrees.open ||
				(a.homeWorktrees.dropdown && !a.homeWorktrees.menuOpen) {
				return
			}
			a.homeWorktrees.loading = false
			a.homeWorktrees.cancel = nil
			if err != nil {
				if a.homeWorktrees.dropdown && errors.Is(err, os.ErrNotExist) {
					a.homeWorktrees.err = tr("Repository folder no longer exists")
					return
				}
				a.homeWorktrees.err = safeError(err)
				return
			}
			// What was just read greys or restores the card's button, which is
			// how an SSH card learns it.
			a.noteRecentWorktrees(source, hasOpenableLinkedWorktree(snapshot.Worktrees))
			a.homeWorktrees.location = location
			a.homeWorktrees.worktrees = append([]repository.Worktree(nil), snapshot.Worktrees...)
		})
	}()
}

func (a *app) closeHomeWorktrees() {
	if a.homeWorktrees.cancel != nil {
		a.homeWorktrees.cancel()
		a.homeWorktrees.cancel = nil
	}
	a.homeWorktrees.open = false
	a.homeWorktrees.dropdown = false
	a.homeWorktrees.menuOpen = false
	a.homeWorktrees.token++
}

// hasOpenableLinkedWorktree distinguishes a useful quick-open menu from a
// repository whose records contain only its main or unavailable worktrees.
func hasOpenableLinkedWorktree(worktrees []repository.Worktree) bool {
	for _, worktree := range worktrees {
		if !worktree.Main && !worktree.Missing && strings.TrimSpace(worktree.Path) != "" {
			return true
		}
	}
	return false
}

// homeWorktreeMenu fills a recent card's compact dropdown. Its first build
// starts the read; later frames replace the busy item with the results while
// the menu stays open. Dismissing and reopening it reads the repository again.
func (a *app) homeWorktreeMenu(m *ui.Menu, source string) {
	state := &a.homeWorktrees
	reopen := !state.menuOpen || !state.dropdown || state.source != source
	state.dropdown = true
	// The first open is temporarily uncontrolled so sibling cards cannot steal
	// the shared binding. Record that their owner's menu is already opening.
	state.menuOpen = true
	if reopen {
		a.openHomeWorktrees(source)
		state.dropdown = true
	}
	m.MaxWidth(460)
	switch {
	case state.loading:
		m.Item(tr("Opening repository")).Disabled(true)
		return
	case state.err != "":
		m.Item(state.err).Disabled(true).Tooltip(state.err)
		return
	case !hasOpenableLinkedWorktree(state.worktrees):
		m.Item(tr("No linked worktrees")).Disabled(true)
		return
	}
	for _, worktree := range state.worktrees {
		worktree := worktree
		name := worktree.Name
		if strings.TrimSpace(name) == "" {
			name = repoName(worktree.Path)
		}
		path := a.homeWorktreePath(worktree)
		item := m.Item(name).ID(path).Tooltip(path).Disabled(worktree.Missing || path == "").OnClick(handler(func() {
			a.openHomeWorktree(worktree)
		}))
		// An icon leads, the name has its folder under it, and badges at the
		// end say which worktree it is and what it has checked out.
		item.Content(func(ui.MenuItemContent) {
			ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Width(s.Fill)).Children(func() {
				ui.Icon(worktreesIcon).Style(s.FontSize(16), s.NoShrink(true))
				ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
					ui.Text(name).Style(s.FontWeight(s.Bold), s.SingleLine(true))
					ui.Text(path).Style(smallText(1), s.SingleLine(true), s.Opacity(0.7))
				})
				if worktree.Main {
					pillBadge(tr("Main")).Style(s.NoShrink(true))
				}
				if worktree.Missing {
					pillBadge(tr("Missing")).Style(s.NoShrink(true))
				} else if worktree.Branch != "" {
					ui.Row().Style(s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Children(func() {
						ui.Icon(branchIcon).Style(s.FontSize(13))
						ui.Text(worktree.Branch).Style(smallText(1), s.SingleLine(true))
					})
				}
			})
		})
	}
}

func (a *app) homeWorktreePath(worktree repository.Worktree) string {
	location := a.homeWorktrees.location
	location.Root = strings.TrimSpace(worktree.Path)
	if location.Valid() {
		return location.String()
	}
	return strings.TrimSpace(worktree.Path)
}

func (a *app) openHomeWorktree(worktree repository.Worktree) {
	path := a.homeWorktreePath(worktree)
	if path == "" || worktree.Missing {
		return
	}
	a.closeHomeWorktrees()
	if a.terminals != nil && a.openTab != nil {
		// The Terminals page stays as it is.
		a.openTab(path, openGitOnly)
		return
	}
	a.openRecent(path)
}

// homeWorktreesModal opens an existing main or linked worktree without first
// replacing Home with its source repository. Remote paths retain their profile.
func (a *app) homeWorktreesModal() {
	state := &a.homeWorktrees
	// A read whose list has been closed is abandoned.
	ui.Watch(uiRevision().Get, func(_, _ int) {
		if state.cancel != nil && (!state.open || (state.dropdown && !state.menuOpen)) {
			a.closeHomeWorktrees()
			redraw()
		}
	})
	ui.Show(live(func() bool { return !state.dropdown }), func() {
		a.repositoryFormModal(&state.open, 720, "Open worktree",
			"Choose a main or linked worktree to open", worktreesIcon, a.homeWorktreesBody)
	})
}

func (a *app) homeWorktreesBody() {
	state := &a.homeWorktrees
	ui.Text(live(func() string { return state.source })).
		Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).Tooltip(live(func() string { return state.source }))
	type shape struct {
		loading     bool
		err, listed string
	}
	ui.DynamicOn(live(func() shape { return shape{state.loading, state.err, fmt.Sprint(state.worktrees)} }), func(now shape) {
		switch {
		case now.loading:
			ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Padding(18)).Children(func() {
				ui.Spinner().Label(tr("Opening repository"))
				ui.Text(tr("Opening repository")).Style(s.TextColor(s.Palette.TextMuted))
			})
		case now.err != "":
			ui.Text(now.err).Style(s.TextColor(s.Palette.Danger)).Selectable()
		case len(state.worktrees) == 0:
			ui.Text(tr("No worktrees found")).Style(s.TextColor(s.Palette.TextMuted))
		default:
			ui.ScrollView().Style(s.Height(300)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					for _, worktree := range state.worktrees {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(10), s.Background(s.Palette.Surface),
							s.BorderWidth(1), s.BorderColor(s.Palette.Border), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).
							Children(func() {
								ui.Icon(worktreesIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
								ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
									ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
										name := worktree.Name
										if strings.TrimSpace(name) == "" {
											name = repoName(worktree.Path)
										}
										ui.Text(name).Style(s.FontWeight(s.Bold), s.SingleLine(true))
										if worktree.Main {
											pillBadge(tr("Main worktree"))
										}
										if worktree.Branch != "" {
											pillBadge(worktree.Branch)
										}
										if worktree.Missing {
											pillBadge(tr("Missing"))
										}
									})
									ui.Text(worktree.Path).Style(smallText(2), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).
										Tooltip(worktree.Path)
								})
								navPrimaryButton(tr("Open")).Label(tr("Open worktree") + " " + worktree.Path).
									Disabled(worktree.Missing || strings.TrimSpace(worktree.Path) == "").
									OnClick(handler(func() { a.openHomeWorktree(worktree) }))
							})
					}
				})
			})
		}
	})
	ui.Row().Style(s.Justify(s.End)).Children(func() {
		dialogSecondaryButton(tr("Cancel")).OnClick(handler(a.closeHomeWorktrees))
	})
}
