package app

// The author card: clicking a commit's author shows their picture large, with
// what this repository's history says about them.

import (
	"context"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

const authorCardPicture = 300

// authorPeriodCustom counts the days between two chosen dates, where the other
// periods are indexes of contributorRanges.
const authorPeriodCustom = -1

type authorCardState struct {
	open     bool
	coAuthor bool
	// listed marks a card opened from the contributor list, which covers the
	// Activity Center and counts the history that list was read from.
	listed bool
	author repository.Commit
	// seq tells a late read that the card has moved on.
	seq     uint64
	cancel  context.CancelFunc
	loading bool
	stats   authorStats
	// times are the author's commit times, oldest first, which the chosen
	// period counts: period, or from and to, both days included.
	times    []int64
	period   int
	from, to time.Time
	// picking shows the dialog that chooses the period.
	picking bool
}

// authorStats is one author's part in the history of every branch.
type authorStats struct {
	// commits is 0 when the history holds none under this name or email.
	commits, total, rank, contributors int
	first, last                        int64
}

func authorStatsFor(summary repository.ContributorSummary, author repository.Commit) (authorStats, []int64) {
	found := -1
	// The email says who; the name is the fallback for a mailmapped address.
	for i, contributor := range summary.Contributors {
		if author.AuthorEmail != "" && strings.EqualFold(contributor.Email, author.AuthorEmail) {
			found = i
			break
		}
		if found < 0 && author.AuthorName != "" && contributor.Name == author.AuthorName {
			found = i
		}
	}
	if found < 0 {
		return authorStats{}, nil
	}
	contributor := summary.Contributors[found]
	stats := authorStats{
		commits: contributor.Commits, total: summary.TotalCommits,
		rank: found + 1, contributors: len(summary.Contributors),
		first: contributor.FirstCommit, last: contributor.LastCommit,
	}
	return stats, contributor.CommitTimes
}

// inPeriod counts the author's commits in the period chosen on the card.
func (card *authorCardState) inPeriod(now time.Time) int {
	if card.period == authorPeriodCustom {
		day := func(t time.Time) time.Time {
			year, month, date := t.Date()
			return time.Date(year, month, date, 0, 0, 0, 0, time.Local)
		}
		from, to := day(card.from), day(card.to).AddDate(0, 0, 1)
		return max(countTimesBetween(card.times, from.Unix(), to.Unix()), 0)
	}
	contributor := repository.Contributor{CommitTimes: card.times}
	if within := contributorsInPeriod([]repository.Contributor{contributor}, card.period, now); len(within) > 0 {
		return within[0].Commits
	}
	return 0
}

// choosePeriod changes what the card counts. A custom range starts as the last
// week, to be moved from there.
func (card *authorCardState) choosePeriod(period int, now time.Time) {
	if period == authorPeriodCustom && card.period != authorPeriodCustom {
		days := contributorRanges[contributorRangeWeek].days
		if card.period >= 0 && card.period < len(contributorRanges) {
			days = contributorRanges[card.period].days
		}
		card.from, card.to = now.AddDate(0, 0, 1-days), now
	}
	card.period = period
}

func (a *app) openAuthorCard(author repository.Commit, coAuthor bool) {
	a.closeAuthorCard()
	card := &a.authorCard
	card.seq++
	card.open, card.coAuthor, card.author, card.listed = true, coAuthor, author, false
	card.stats, card.times, card.loading = authorStats{}, nil, false
	card.period = contributorRangeWeek
	session, ok := a.session.(contributorSummarySession)
	if !ok {
		return
	}
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	card.cancel, card.loading = cancel, true
	seq := card.seq
	go func() {
		defer a.recoverBackground()
		defer cancel()
		summary, err := session.ContributorSummary(ctx, "")
		a.updateChanged(func() bool {
			if card.seq != seq {
				return false
			}
			card.loading = false
			// The card stands without the figures, so a failed read only
			// leaves them out.
			if err == nil {
				card.stats, card.times = authorStatsFor(summary, author)
			}
			return card.open
		})
	}()
}

func (a *app) closeAuthorCard() {
	card := &a.authorCard
	if card.cancel != nil {
		card.cancel()
		card.cancel = nil
	}
	card.open, card.picking = false, false
}

// openListedAuthorCard shows a card whose figures the caller already has.
func (a *app) openListedAuthorCard(author repository.Commit, stats authorStats, times []int64, period int) {
	a.closeAuthorCard()
	card := &a.authorCard
	card.seq++
	card.open, card.coAuthor, card.author, card.listed = true, false, author, true
	card.stats, card.times, card.loading = stats, times, false
	// The whole history is shown anyway, so the card opens on a week then.
	if period < 0 || period >= len(contributorRanges) || contributorRanges[period].days == 0 {
		period = contributorRangeWeek
	}
	card.period = period
}

// authorIdentity is the author as the row shows them, name and email, so the
// button's name says both.
func authorIdentity(author repository.Commit) string {
	if author.AuthorName != "" && author.AuthorEmail != "" {
		return fmt.Sprintf("%s <%s>", author.AuthorName, author.AuthorEmail)
	}
	return authorLabel(author.AuthorName, author.AuthorEmail)
}

// authorCardTrigger is the row naming an author, lit under the pointer and
// opening their card when pressed.
func (a *app) authorCardTrigger(author repository.Commit, coAuthor bool) ui.Element {
	// A nav button, so Tab and the arrows reach it like the page's others.
	row := navButtonBase().Label(trf("Show details for %s", authorIdentity(author)))
	row.Style(s.Direction(s.Horizontal), s.MinWidth(0), s.MaxWidth(s.Percent(100)), s.Align(s.Center), s.Gap(8), s.Padding(3, 8, 3, 4),
		s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
	row.OnClick(handler(func() { a.openAuthorCard(author, coAuthor) }))
	return row
}

func (a *app) authorCardModal(listed bool) {
	card := &a.authorCard
	// A press in the period dialog is outside this one, and must not close it.
	closeCard := func() {
		if !card.picking {
			a.closeAuthorCard()
		}
	}
	a.actionDialog(func() bool { return card.open && card.listed == listed && a.confirm == nil }, 380, "Author details", closeCard,
		func(_, _ ui.Element) {
			// The heading says who this person is to what the card was opened from.
			role := func() string {
				switch {
				case card.listed:
					return tr("Contributor")
				case card.coAuthor:
					return tr("Co-author")
				}
				return tr("Author")
			}
			a.dialogHeaderWith(personIcon, func() {
				ui.Text(live(role)).Style(s.FontSize(17), s.FontWeight(s.Bold))
			}, "Close author details", closeCard)
			// The header stays put; what is under it scrolls in a short window.
			ui.ScrollView().Style(s.Shrink(1), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(14), s.Padding(0, 12, 0, 12), s.NoShrink(true)).Children(func() {
					// A commit holds slices, so the card is remade by its number.
					ui.DynamicOn(live(func() uint64 { return card.seq }), func(uint64) {
						author := card.author
						ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
							a.authorCardPicture(author)
							ui.Text(authorLabel(author.AuthorName, author.AuthorEmail)).
								Style(s.FontSize(18), s.FontWeight(s.Bold), s.MaxWidth(s.Percent(100)))
							a.authorEmailRow(author.AuthorEmail)
						})
					})
					a.authorCardStats()
				})
			})
		})
	a.authorPeriodDialog(listed)
}

// authorCardPicture is the photo at its largest, with the one the lists already
// hold until it arrives, and the initial where there is none.
func (a *app) authorCardPicture(author repository.Commit) {
	redrawn := a.avatarRedraw()
	ui.DynamicOn(live(func() *ui.Bitmap {
		if large := a.authorPicture(author, true, redrawn); large != nil {
			return large
		}
		return a.authorAvatarBitmap(author, redrawn)
	}), func(bitmap *ui.Bitmap) {
		round := s.Of(s.Width(authorCardPicture), s.Height(authorCardPicture), s.Radius(authorCardPicture/2),
			s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.Overflow(s.Clip))
		row := ui.Row().Label(authorLabel(author.AuthorName, author.AuthorEmail))
		if bitmap != nil {
			row.Style(round).Children(func() {
				ui.Image(bitmap).Fit(ui.Cover).Style(s.Width(authorCardPicture), s.Height(authorCardPicture))
			})
			return
		}
		row.Style(round, s.Background(avatarColor(author.AuthorName, author.AuthorEmail))).Children(func() {
			ui.Text(authorInitial(author.AuthorName, author.AuthorEmail)).
				Style(s.FontSize(authorCardPicture*0.45), s.FontWeight(s.Bold), s.TextColor(avatarTextColor))
		})
	})
}

func (a *app) authorCardStats() {
	card := &a.authorCard
	type shown struct {
		loading bool
		stats   authorStats
	}
	ui.DynamicOn(live(func() shown { return shown{card.loading, card.stats} }), func(now shown) {
		if now.loading {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Spinner().Label(tr("Reading the history…"))
				ui.Text(tr("Reading the history…")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
			})
			return
		}
		if now.stats.commits == 0 {
			return
		}
		ui.Divider().Style(s.Width(s.Fill))
		a.authorCardPeriod()
		ui.Divider().Style(s.Width(s.Fill))
		ui.Text(tr("All history")).Style(s.FontWeight(s.Bold), s.AlignSelf(s.Start))
		authorStatLines(now.stats)
	})
}

// periodLabel names what the card counts.
func (card *authorCardState) periodLabel() string {
	if card.period >= 0 && card.period < len(contributorRanges) {
		return tr(contributorRanges[card.period].label)
	}
	return card.from.Format(time.DateOnly) + " → " + card.to.Format(time.DateOnly)
}

// authorCardPeriod is the count for the chosen period, whose underlined name
// opens the dialog that changes it.
func (a *app) authorCardPeriod() {
	card := &a.authorCard
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		name := navButtonBase().Label(tr("Contributor period")).OnClick(handler(func() { card.picking = true }))
		name.Style(s.AlignSelf(s.Start), s.Padding(0), s.Cursor(s.CursorPointer), cockpitRadius(0),
			s.Hover(s.Background(s.Palette.SurfaceHover)))
		name.Children(func() {
			ui.Text(live(card.periodLabel)).Style(s.FontWeight(s.Bold), s.Underline(true), s.SingleLine(true))
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
			ui.Text(tr("Commits")).Style(s.TextColor(s.Palette.TextMuted), s.Grow(1))
			ui.Text(live(func() string { return fmt.Sprintf("%d", card.inPeriod(time.Now())) })).Style(s.SingleLine(true))
		})
	})
}

// authorPeriodDialog chooses the card's period: a button for each usual one,
// and two dates for any other.
func (a *app) authorPeriodDialog(listed bool) {
	card := &a.authorCard
	done := func() { card.picking = false }
	shown := func() bool { return card.open && card.picking && card.listed == listed && a.confirm == nil }
	a.actionDialog(shown, 360, "Time range", done, func(_, _ ui.Element) {
		a.dialogHeader(historyIcon, tr("Time range"), func() string {
			return contributorCountLabel(card.inPeriod(time.Now()))
		}, "Close time range", done)
		ui.DynamicOn(live(func() int { return card.period }), func(current int) {
			choice := func(period int, name string) {
				active := period == current
				button := navButtonBase().Label(name).Selected(active)
				button.Style(s.Padding(5, 14), cornerRadius(999), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
				color := s.Palette.TextMuted
				if active {
					color = s.Palette.Accent
					look := s.Of(s.Background(s.Palette.Accent.Alpha(0.18)), s.BorderColor(s.Palette.Accent.Alpha(0.6)))
					button.Style(look, s.Checked(look))
				} else {
					button.Style(s.Hover(s.Background(s.Palette.SurfaceHover)))
				}
				button.Children(func() { ui.Text(name).Style(s.TextColor(color), s.SingleLine(true)) })
				button.OnClick(handler(func() {
					card.choosePeriod(period, time.Now())
					// The dates are still to be set for a range of one's own.
					if period != authorPeriodCustom {
						done()
					}
				}))
			}
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
				for index, spec := range contributorRanges {
					if spec.days != 0 {
						choice(index, tr(spec.label))
					}
				}
				choice(authorPeriodCustom, tr("Custom range"))
			})
			if current != authorPeriodCustom {
				return
			}
			date := func(caption string, value *time.Time) {
				recordedInput(ui.DateInput(bind(value))).Label(trf("%s date", caption)).Tooltip(caption).
					Style(s.Grow(1), s.MinWidth(0))
			}
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				date(tr("From"), &card.from)
				ui.Text("→").Style(s.TextColor(s.Palette.TextMuted))
				date(tr("To"), &card.to)
			})
		})
	})
}

// authorStatLines lists what the history says about one author.
func authorStatLines(stats authorStats) {
	line := func(label, value string) {
		ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
			ui.Text(label).Style(s.TextColor(s.Palette.TextMuted), s.Grow(1))
			ui.Text(value).Style(s.SingleLine(true))
		})
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		share := 100 * float64(stats.commits) / float64(max(stats.total, 1))
		line(tr("Commits"), fmt.Sprintf("%d (%.1f%%)", stats.commits, share))
		line(tr("Contributor rank"), trf("#%d of %d", stats.rank, stats.contributors))
		// The read stops at a limit, so in a longer history the oldest commit
		// found is not the author's first.
		cut := stats.total >= repository.ContributorCommitLimit
		if !cut {
			line(tr("First commit"), contributorDate(stats.first))
		}
		line(tr("Latest commit"), contributorDate(stats.last))
		if cut {
			mutedNote(trf("Counted over the latest %d commits.", repository.ContributorCommitLimit))
		}
	})
}

// authorEmailRow is an author's address and the button that copies it.
func (a *app) authorEmailRow(email string) {
	if email == "" {
		return
	}
	services := currentServices()
	ui.Row().Style(s.MaxWidth(s.Percent(100)), s.Align(s.Center), s.Gap(6)).Children(func() {
		ui.Text(email).Style(s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Shrink(1), s.MinWidth(0)).
			Tooltip(email)
		flatIconButton("Copy author email", "Copy author email", copyIcon, 14, 4, nil,
			func() { a.notifyCopied(services, "author email", email) })
	})
}
