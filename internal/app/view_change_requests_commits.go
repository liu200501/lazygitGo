package app

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// requestCommitDay is a run of a request's commits written on one day.
type requestCommitDay struct {
	made    time.Time // zero when the site gave no date
	commits []forge.ReviewCommit
}

// requestCommitDays parts commits by day, in the order the site lists them.
func requestCommitDays(commits []forge.ReviewCommit) []requestCommitDay {
	var days []requestCommitDay
	date := func(t time.Time) string {
		if t.IsZero() {
			return ""
		}
		return t.Local().Format(time.DateOnly)
	}
	for _, commit := range commits {
		if n := len(days); n > 0 && date(days[n-1].made) == date(commit.AuthoredAt) {
			days[n-1].commits = append(days[n-1].commits, commit)
			continue
		}
		days = append(days, requestCommitDay{made: commit.AuthoredAt, commits: []forge.ReviewCommit{commit}})
	}
	return days
}

// changeRequestCommits is the Commits page: one framed list for each day.
func (a *app) changeRequestCommits(detail forge.Detail) {
	muted := s.TextColor(s.Palette.TextMuted)
	if len(detail.Commits) == 0 {
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(48, 0)).Children(func() {
			ui.Icon(historyIcon).Style(s.FontSize(26), muted)
			ui.Text(tr("No commits reported")).Style(muted)
		})
		return
	}
	item, _ := a.selectedChangeRequest()
	browse := requestSectionURL(item, "commits")
	ui.Column().Style(s.Width(s.Fill), s.Gap(14),
		themed(func(t *ui.Theme) s.Attr { return s.Padding(0, scrollbarGutter(t), 0, 0) })).Children(func() {
		for i, day := range requestCommitDays(detail.Commits) {
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.MinHeight(iconButtonHeight)).Children(func() {
					title := tr("Commits")
					if !day.made.IsZero() {
						title = overviewDayLabel(day.made.Local(), time.Now())
					}
					ui.Text(title).Style(s.FontWeight(s.Bold), smallText(1))
					pillBadge(strconv.Itoa(len(day.commits)))
					ui.Box().Style(s.Grow(1))
					if i == 0 {
						flatIconButton("All commits in browser", "All commits in browser", externalLinkIcon, 14, 4,
							func() bool { return browse == "" || a.openExternalURL == nil }, func() { a.openExternalURL(browse) })
					}
				})
				ui.Column().Style(s.Width(s.Fill), s.Overflow(s.Clip), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
					themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 2)) })).Children(func() {
					for j, commit := range day.commits {
						if j > 0 {
							ui.Divider()
						}
						a.requestCommitRow(item, commit)
					}
				})
			})
		}
	})
}

// requestCommitRow is one commit of a request. A click shows it in Branches;
// the buttons at its end copy its hash and open it on the hosting site.
func (a *app) requestCommitRow(item forge.ChangeRequest, commit forge.ReviewCommit) {
	sha := commit.SHA
	address := requestCommitURL(item, sha)
	canBrowse := address != "" && a.openExternalURL != nil
	services := currentServices()
	muted := s.TextColor(s.Palette.TextMuted)
	copyHash := func() { a.notifyCopied(services, "commit hash", sha) }
	// The buttons stand beside the row's own button, not in it, so a click on
	// one does not open the commit as well.
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(2), s.Padding(0, 8, 0, 0),
		s.Hover(s.Background(s.Palette.SurfaceHover))).Children(func() {
		open := navButtonBase().Style(s.Grow(1), s.MinWidth(0), s.Gap(10), s.Align(s.Center), s.Padding(8, 10), s.Radius(0)).
			Label(commit.Title).Tooltip(tr("Show this commit in Branches"))
		open.OnClick(handler(func() { a.openRequestCommit(item, sha) }))
		open.PopoverMenu(safeEvent(func(m *ui.Menu) {
			m.Item(tr("Open in Branches")).OnClick(handler(func() { a.openRequestCommit(item, sha) }))
			a.requestCommitMenu(m, item, commit)
			m.Item(tr("Open in browser")).Disabled(!canBrowse).OnClick(handler(func() { a.openExternalURL(address) }))
			m.Separator()
			m.Item(tr("Copy commit hash")).OnClick(handler(copyHash))
		}))
		open.Children(func() {
			a.personAvatar(commit.Author, a.requestAuthorPicture(item, commit.Author))
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.DynamicOn(live(a.commitSubjectsFace), func(commitSubjectsFace) {
					a.taggedSubject(commit.Title, nil, smallText(2), []s.Attr{s.FontWeight(s.Bold), s.Ellipsis("…")})
				})
				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.MinWidth(0)).Children(func() {
					if commit.Author != "" {
						ui.Text(commit.Author).Style(smallText(1), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
					}
					if !commit.AuthoredAt.IsZero() {
						ui.Text(live(func() string { return relativeTime(commit.AuthoredAt) })).
							Style(muted, smallText(1), s.SingleLine(true), s.NoShrink(true)).Tooltip(requestTime(commit.AuthoredAt))
					}
				})
			})
			if sha != "" {
				ui.Text(sha[:min(len(sha), 8)]).Style(s.TextColor(s.Palette.Accent), smallText(1), s.NoShrink(true),
					restyled(func(*ui.Theme) s.Attr { return s.Font(a.settings.BufferFont) })).Tooltip(sha)
			}
		})
		flatIconButton("Copy commit hash", "Copy the full commit hash", copyIcon, 13, 4,
			func() bool { return sha == "" }, copyHash)
		flatIconButton("Open in browser", "Open in browser", externalLinkIcon, 13, 4,
			func() bool { return !canBrowse }, func() { a.openExternalURL(address) })
	})
}

// requestAuthorPicture is the picture of the commit author called name, where
// the request shows that person already: the sites list commits without one.
func (a *app) requestAuthorPicture(item forge.ChangeRequest, name string) string {
	if name == "" {
		return ""
	}
	if strings.EqualFold(item.Author, name) {
		return item.AuthorAvatar
	}
	if detail := a.changeRequests.detail; detail != nil {
		for _, person := range detail.Side.Participants {
			if strings.EqualFold(person.Username, name) || strings.EqualFold(person.Name, name) {
				return person.Avatar
			}
		}
	}
	return ""
}

// openRequestCommit selects, in Branches, a local branch holding the commit,
// the request's own branch first, and the commit in it. A commit only on a
// remote branch is shown in the Graph, which draws those too.
func (a *app) openRequestCommit(item forge.ChangeRequest, sha string) {
	finder, ok := a.session.(branchesContainingSession)
	if !ok || sha == "" {
		return
	}
	var names []string
	a.withRequestCode(item, sha, func(ctx context.Context, _ repository.Session, sha string) {
		names, _ = finder.BranchesContaining(ctx, repository.Commit{Hash: sha})
	}, func(sha string) {
		if len(names) == 0 {
			a.showRequestCommit(item, sha, sectionGraph)
			return
		}
		chosen := names[0]
		if slices.Contains(names, item.SourceBranch) {
			chosen = item.SourceBranch
		}
		// The branch is read afresh and unfiltered, keeping this commit
		// chosen and scrolled to.
		a.branchFilter = repository.CommitFilter{}
		a.revealBranch(chosen)
		a.branchCommitsBranch = ""
		a.branchCommitsKeep, a.branchCommitReveal = sha, sha
	})
}

// showRevealedBranchCommit scrolls to the commit asked for, once read.
func (a *app) showRevealedBranchCommit(commits []repository.Commit) {
	sha := a.branchCommitReveal
	if sha == "" {
		return
	}
	a.branchCommitReveal = ""
	index := slices.IndexFunc(commits, func(c repository.Commit) bool { return c.Hash == sha })
	if index < 0 {
		a.showCommitInSection(sectionGraph, sha)
		return
	}
	a.selectedBranchCommit = index
	scrollAfterFrames(func() { a.branchCommitList.ScrollTo(index, s.Center) })
}
