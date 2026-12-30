package app

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// cockpitCommitHistoryLimit is how many commits the card reads and scrolls;
// the rest scroll inside a fixed viewport.
const (
	cockpitCommitHistoryLimit     = 30
	cockpitCommitHistoryRowHeight = 46
	// cockpitCommitHistoryViewport is a fixed height, not a share of the rows, so
	// the card keeps the height of the tiles beside it however many commits it
	// holds, and the page does not resize when the branch changes.
	cockpitCommitHistoryViewport = 4.5 * cockpitCommitHistoryRowHeight
	// cockpitCommitHistoryMinViewport is the least the list shows when the tiles
	// beside the card are short; the list never asks the card for more room than
	// its row gives it, so it scrolls inside the card instead of spilling out.
	cockpitCommitHistoryMinViewport = 2 * cockpitCommitHistoryRowHeight
)

// cockpitCommitBranch is the branch the card shows when it is not the checked
// out one, and the commits read for it.
type cockpitCommitBranch struct {
	branch  string
	commits []repository.Commit
	loading bool
	err     string
	token   uint64
	scroll  *ui.ScrollState
}

// cockpitHistoryCommits returns the checked-out branch's snapshot or the
// last rows read for the card. The latter stay visible during a branch switch.
func (a *app) cockpitHistoryCommits() []repository.Commit {
	state := &a.cockpit.commitBranch
	if state.branch == "" || state.branch == a.snapshot.Branch {
		return a.snapshot.Commits
	}
	return state.commits
}

func (a *app) chooseCockpitCommitBranch(branch string) {
	state := &a.cockpit.commitBranch
	shown := a.cockpitHistoryCommits()
	state.commits = slices.Clone(shown[:min(len(shown), cockpitCommitHistoryLimit)])
	state.branch, state.err, state.loading = branch, "", false
	state.token++
	if state.scroll != nil {
		state.scroll.ScrollTo(0, 0)
	}
	if branch == "" || branch == a.snapshot.Branch {
		state.commits = nil
		return
	}
	reader, ok := a.session.(branchCommitsSession)
	if !ok {
		state.err = tr("This repository cannot list another branch's commits.")
		return
	}

	generation, token := a.generation, state.token
	ctx := a.repositoryWork.Context()
	state.loading = true
	go func() {
		defer a.recoverBackground()
		read, err := reader.BranchCommits(ctx, branch, cockpitCommitHistoryLimit)
		a.updateChanged(func() bool {
			if generation != a.generation || token != state.token {
				return false
			}
			state.loading = false
			if err != nil {
				state.err = safeError(err)
			} else {
				state.commits = read
			}
			return a.workspaceTab == sectionOverview
		})
	}()
}

// cockpitCommitBranchButton names the branch the card shows and lists the local
// branches to switch to.
func (a *app) cockpitCommitBranchButton() {
	current := func() string {
		if branch := a.cockpit.commitBranch.branch; branch != "" {
			return branch
		}
		return a.snapshot.Branch
	}
	button := navButtonBase().Label(tr("Branch")).Tooltip(live(func() string {
		return tr("Choose the branch whose commits are shown") + " · " + current()
	})).Style(s.Padding(4, 8), s.Gap(6), s.Align(s.Center), cockpitRadius(0),
		s.MinWidth(0), s.Hover(s.Background(s.Palette.SurfaceHover)))
	button.PopoverMenuButton(safeEvent(func(menu *ui.Menu) {
		for _, branch := range a.snapshot.Branches {
			if branch.DetachedHead || branch.Name == "" {
				continue
			}
			menu.Item(branch.Name).Checked(branch.Name == current()).OnClick(handler(func() {
				if branch.Name != current() {
					a.chooseCockpitCommitBranch(branch.Name)
				}
			}))
		}
	}))
	keepStopArrows(button)
	button.Children(func() {
		ui.Icon(branchIcon).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		ui.Text(live(current)).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
	})
}

// cockpitCommitGlyph distinguishes merges, tagged releases, branch tips and
// ordinary commits without inventing activity that is not in Git history.
func cockpitCommitGlyph(commit repository.Commit) (*ui.SVG, s.Color) {
	if len(commit.Tags()) > 0 {
		return tagsIcon, s.Palette.Warning
	}
	for _, ref := range commit.Refs() {
		if ref.Kind == repository.CommitRefTag {
			return tagsIcon, s.Palette.Warning
		}
	}
	if len(commit.Parents) > 1 {
		return mergeIcon, s.Palette.Accent
	}
	for _, ref := range commit.Refs() {
		if ref.Kind == repository.CommitRefBranch {
			return branchIcon, s.Palette.Success
		}
	}
	if strings.HasPrefix(strings.ToLower(commit.Subject), "create") {
		return branchIcon, s.Palette.Success
	}
	return graphIcon, s.Palette.Accent
}

// cockpitCommitHistoryMeta puts the useful ref, compact age and short hash on
// the quiet second line. The current branch names a merge when Git supplied no
// decoration; ordinary commits need only their time and hash.
func cockpitCommitHistoryMeta(commit repository.Commit, currentBranch string) string {
	parts := make([]string, 0, 3)
	if len(commit.Tags()) > 0 {
		parts = append(parts, strings.Join(commit.Tags(), ", "))
	} else {
		decoration := ""
		for _, ref := range commit.Refs() {
			if ref.Kind != repository.CommitRefBranch || ref.Name == "" {
				continue
			}
			decoration = ref.Name
			if ref.Head {
				break
			}
		}
		if decoration == "" && len(commit.Parents) > 1 {
			decoration = currentBranch
		}
		if decoration != "" {
			parts = append(parts, decoration)
		}
	}
	if when := relTime(commit.UnixTimestamp); when != "" {
		parts = append(parts, when)
	}
	shortHash := commit.ShortHash
	if shortHash == "" {
		shortHash = commit.Hash
		if len(shortHash) > 7 {
			shortHash = shortHash[:7]
		}
	}
	if shortHash != "" {
		parts = append(parts, shortHash)
	}
	return strings.Join(parts, " · ")
}

// cockpitCommitHistoryCard brings the repository's real, already-loaded
// History page into the Overview. It does not start another Git history scan.
func (a *app) cockpitCommitHistoryCard() {
	state := &a.cockpit.commitBranch
	loading := live(func() bool {
		return state.branch != a.snapshot.Branch && state.loading
	})
	actions := func() {
		ui.Show(loading, func() {
			afterDelay(func() { ui.Spinner().Label(tr("Reading the history…")) })
		})
		a.cockpitCommitBranchButton()
		ui.Show(live(func() bool { return a.sectionVisible(sectionHistory) }), func() {
			cockpitTextLink(tr("View all"), tr("View all commit history"),
				func() string { return tr("Commit history") }, func() { a.setWorkspaceTab(sectionHistory) })
		})
	}
	a.cockpitCardWithActions("commit-history", "Commit history", historyIcon, actions, func() {
		type cardStatus struct {
			err     string
			empty   bool
			loading bool
		}
		ui.DynamicOn(live(func() cardStatus {
			if state.branch != "" && state.branch != a.snapshot.Branch && state.err != "" {
				return cardStatus{err: state.err}
			}
			if len(a.cockpitHistoryCommits()) == 0 {
				return cardStatus{empty: true, loading: loading() || a.cockpitSummaryNow().Repository.DetailsLoading}
			}
			return cardStatus{}
		}), func(status cardStatus) {
			switch {
			case status.err != "":
				ui.Text(status.err).Style(s.TextColor(s.Palette.Danger), smallText(1))
			case status.loading:
				cockpitLoading(tr("Reading the history…"), 130)
			case status.empty:
				cockpitCentered(true, func() {
					ui.Text(tr("No commits yet")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
				})
			default:
				a.cockpitCommitRows(state)
			}
		})
	})
}

func (a *app) cockpitCommitRows(state *cockpitCommitBranch) {
	type commitRow struct {
		hash, subject, meta string
		icon                *ui.SVG
		color               s.Color
	}
	ui.ScrollView().TrackScroll(lazyScroll(&state.scroll)).Style(s.Width(s.Fill), s.MinWidth(0), s.Grow(1), s.Basis(0),
		s.MinHeight(cockpitCommitHistoryMinViewport), s.MaxHeight(cockpitCommitHistoryViewport)).Children(func() {
		// The rows keep a gap, and the list room above and below, so a focused
		// row's outline is not clipped by the scroll view's edge.
		ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.NoShrink(true), s.Gap(4),
			themed(func(theme *ui.Theme) s.Attr { return s.Padding(3, scrollbarGutter(theme), 3, 3) })).Children(func() {
			ui.For(live(func() []commitRow {
				commits := a.cockpitHistoryCommits()
				commits = commits[:min(len(commits), cockpitCommitHistoryLimit)]
				rows := make([]commitRow, 0, len(commits))
				for _, commit := range commits {
					subject := strings.TrimSpace(commitSubject(commit))
					if subject == "" {
						subject = commit.ShortHash
					}
					icon, color := cockpitCommitGlyph(commit)
					rows = append(rows, commitRow{commit.Hash, subject, cockpitCommitHistoryMeta(commit, a.snapshot.Branch), icon, color})
				}
				return rows
			}), func(row commitRow) commitRow { return row }, func(row commitRow) {
				navButtonBase().Role(ui.RoleOption).Label(row.subject).Style(s.Width(s.Fill), s.MinWidth(0),
					s.Gap(9), s.Padding(3, 4), s.Align(s.Center), s.Overflow(s.Clip), cockpitRadius(0),
					s.Hover(s.Background(s.Palette.SurfaceHover))).OnClick(handler(func() {
					a.showCommitInHistory(row.hash)
				})).Children(func() {
					ui.Icon(row.icon).Style(s.FontSize(16), s.TextColor(row.color), s.NoShrink(true))
					ui.Column().Style(s.Gap(1), s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Text(row.subject).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
						if row.meta != "" {
							ui.Text(row.meta).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.TextColor(s.Palette.TextMuted), smallText(1))
						}
					})
				})
			})
		})
	})
}
