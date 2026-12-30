package app

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// heatDayCommitLimit bounds the one Git read behind a day's list. The window it
// reads is two days wide, so a repository that commits this much in two days is
// far past what the list is for.
const heatDayCommitLimit = 1000

// heatDayDetail is the modal that lists the commits of one day of the Commit
// activity grid. Nothing is read until a day is chosen, and then one bounded
// `git log` serves it, so the grid itself stays as cheap as it was.
type heatDayDetail struct {
	open bool
	// date is the first day listed and days how many follow it: one for a grid
	// cell, seven for a point of the weekly line.
	date    time.Time
	days    int
	commits []repository.Commit
	loading bool
	err     string
	token   uint64
}

// openHeatDay opens the list for one local day of the branch the grid follows.
func (a *app) openHeatDay(day time.Time) { a.openHeatRange(day, 1) }

// openHeatRange lists the commits of days local days from first.
func (a *app) openHeatRange(day time.Time, days int) {
	detail := &a.cockpit.insights.day
	*detail = heatDayDetail{open: true, date: day, days: days, token: detail.token + 1}
	if a.session == nil {
		return
	}
	detail.loading = true
	token, generation := detail.token, a.generation
	session := a.session
	ctx := a.repositoryWork.Context()
	// Git can only narrow by committer time, which is never before the author
	// time the grid counts, so the window starts at the day and runs two days on
	// to take in a commit that was committed a little after it was written. The
	// exact day is then picked from the author time, as the grid counted it.
	filter := repository.CommitFilter{
		Branch: a.cockpit.insights.heatBranch,
		Since:  day,
		Until:  day.AddDate(0, 0, days+2).Add(-time.Minute),
		Limit:  heatDayCommitLimit,
	}
	go func() {
		defer a.recoverBackground()
		commits, err := requireCommitSearchSession(session).SearchCommits(ctx, filter)
		a.update(func() {
			current := &a.cockpit.insights.day
			if generation != a.generation || current.token != token {
				return
			}
			current.loading = false
			if err != nil {
				current.err = safeError(err)
				return
			}
			current.commits = commitsInDays(commits, day, days)
		})
	}()
}

// commitsInDays keeps the commits written on days local days from first, in
// the order given.
func commitsInDays(commits []repository.Commit, first time.Time, days int) []repository.Commit {
	end := first.AddDate(0, 0, days)
	kept := make([]repository.Commit, 0, len(commits))
	for _, commit := range commits {
		written := time.Unix(commit.UnixTimestamp, 0).In(first.Location())
		if !written.Before(first) && written.Before(end) {
			kept = append(kept, commit)
		}
	}
	return kept
}

// cockpitHeatDayModal draws the open day's commits; choosing one shows it in
// History.
func (a *app) cockpitHeatDayModal() {
	detail := &a.cockpit.insights.day
	a.repositoryFormModal(&detail.open, 600, "Commit activity", "", historyIcon, func() {
		ui.Text(live(func() string {
			subtitle := detail.date.Format("2006-01-02")
			if detail.days > 1 {
				subtitle += " – " + detail.date.AddDate(0, 0, detail.days-1).Format("2006-01-02")
			}
			if !detail.loading && detail.err == "" {
				subtitle += " · " + contributorCountLabel(len(detail.commits))
			}
			return subtitle
		})).Style(smallText(1), s.TextColor(s.Palette.TextMuted))
		type loadState struct {
			token   uint64
			loading bool
			err     string
		}
		ui.DynamicOn(live(func() loadState {
			return loadState{detail.token, detail.loading, detail.err}
		}), func(status loadState) {
			switch {
			case status.loading:
				cockpitLoading(tr("Reading the history…"), 120)
			case status.err != "":
				ui.Text(status.err).Style(s.TextColor(s.Palette.Danger))
			default:
				a.cockpitHeatDayCommitList(detail)
			}
		})
	})
}

func (a *app) cockpitHeatDayCommitList(detail *heatDayDetail) {
	date, timeFormat := detail.date, "15:04"
	if detail.days > 1 {
		timeFormat = "01-02 15:04"
	}
	const rowHeight = 52
	ui.List(detail.commits, func(commit repository.Commit) string { return commit.Hash }, func(commit repository.Commit, _ ui.ListRow) {
		subject := strings.TrimSpace(commit.Subject)
		if subject == "" {
			subject = commit.ShortHash
		}
		meta := commit.ShortHash + "  " + authorLabel(commit.AuthorName, commit.AuthorEmail) + "  " +
			time.Unix(commit.UnixTimestamp, 0).In(date.Location()).Format(timeFormat)
		navButtonBase().Role(ui.RoleOption).Label(subject).Style(s.Width(s.Fill), s.MinWidth(0),
			s.Height(rowHeight), s.Gap(12), s.Padding(8), s.Align(s.Center), s.Overflow(s.Clip),
			cockpitRadius(0), s.Hover(s.Background(s.Palette.SurfaceHover))).OnClick(handler(func() {
			detail.open = false
			a.showCommitInHistory(commit.Hash)
		})).Children(func() {
			a.authorAvatarSized(commit, a.avatarSize)
			ui.Column().Style(s.Gap(3), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(subject).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
				ui.Text(meta).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.TextColor(s.Palette.TextMuted), smallText(1))
			})
		})
	}).RowHeight(rowHeight).Style(s.Width(s.Fill), s.MinWidth(0),
		s.Height(float32(min(len(detail.commits)*rowHeight, 420))))
}
