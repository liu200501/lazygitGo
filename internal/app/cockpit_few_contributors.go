package app

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// cockpitFewContributors is the most people the Contributors card draws in
// full, instead of as small cards with room left empty around them.
const cockpitFewContributors = 3

// cockpitFewContributors fills the ranking's half of the card with one to
// three people: a profile for one, a row each with their share for more.
func (a *app) cockpitFewContributors(stats contributorRangeStats, days int, open func(contributorShare)) {
	compact := a.cockpit.width < 1100
	button := func(share contributorShare) ui.Element {
		name := authorLabel(share.Contributor.Name, share.Contributor.Email)
		b := navButtonBase().Role(ui.RoleOption).Label(name + " — " + contributorCountLabel(share.Commits))
		b.Style(s.Width(s.Fill), s.MinWidth(0), cockpitRadius(2), s.Background(s.Palette.SurfaceHover.Alpha(0.22)),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.7)),
			s.Hover(s.Background(s.Palette.SurfaceHover), s.BorderColor(s.Palette.Accent.Alpha(0.45))))
		b.OnClick(handler(func() { open(share) }))
		return b
	}
	avatar := func(share contributorShare, size float32) {
		a.authorAvatar(repository.Commit{AuthorName: share.Contributor.Name, AuthorEmail: share.Contributor.Email}, size)
	}
	percent := func(share contributorShare) string {
		return sharePercent(share.Commits, stats.Commits)
	}
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Grow(1), s.Justify(s.Center), s.Gap(6)).Children(func() {
		if len(stats.Top) == 1 {
			share := stats.Top[0]
			size := float32(48)
			if compact {
				size = 34
			}
			button(share).Style(s.Grow(1), s.MaxHeight(170), s.Padding(0), s.Align(s.Stretch)).Children(func() {
				ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Justify(s.Center)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Grow(1), s.Gap(12), s.Padding(8, 14), s.Align(s.Center)).Children(func() {
						avatar(share, size)
						ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
							ui.Text(authorLabel(share.Contributor.Name, share.Contributor.Email)).Style(s.SingleLine(true), s.Width(s.Fill), s.MinWidth(0))
							ui.Text(trf("%s of the period's commits", percent(share))).Style(smallText(2), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
						})
						contributorTotal(share.Commits, 24)
					})
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(s.Palette.Border.Alpha(0.5)))
					ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.NoShrink(true), s.Padding(8, 8)).Children(func() {
						active := fmt.Sprintf("%d", share.ActiveDays)
						if days > 0 {
							// A year of bars starts partway into a day.
							active = fmt.Sprintf("%d / %d", min(share.ActiveDays, days), days)
						}
						figure := func(value, caption string) {
							ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Gap(2), s.Align(s.Center)).Children(func() {
								ui.Text(value).Style(s.FontSize(16), s.FontWeight(s.Bold), s.SingleLine(true))
								ui.Text(caption).Tooltip(caption).Style(smallText(2), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MinWidth(0))
							})
						}
						figure(active, tr("Active days"))
						figure(lastCommitDay(share.LastCommit), tr("Last commit"))
						figure(fmt.Sprintf("%.1f", float64(share.Commits)/float64(max(share.ActiveDays, 1))), tr("Commits per active day"))
					})
				})
			})
			return
		}
		size := float32(36)
		if compact || len(stats.Top) == 3 {
			size = 28
		}
		for i, share := range stats.Top {
			button(share).Style(s.Grow(1), s.MinHeight(50), s.MaxHeight(84), s.Gap(10), s.Padding(4, 12), s.Align(s.Center)).Children(func() {
				avatar(share, size)
				ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(5), s.Align(s.Center)).Children(func() {
						ui.Text(authorLabel(share.Contributor.Name, share.Contributor.Email)).Style(s.SingleLine(true), s.MinWidth(0))
						rankTrophy(i + 1)
						ui.Spacer().Style(s.Grow(1))
						if !compact {
							ui.Box().Style(s.Width(120), s.NoShrink(true), s.MarginRight(8)).Children(func() {
								contributorTrend(stats, share)
							})
							active := trf("Active %d days", share.ActiveDays)
							if share.ActiveDays == 1 {
								active = tr("Active 1 day")
							}
							ui.Text(active+" · "+lastCommitDay(share.LastCommit)).
								Style(smallText(2), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.NoShrink(true))
						}
					})
					ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Row().Style(s.Width(0), s.Grow(1), s.Height(5), cornerRadius(3), s.Overflow(s.Clip), s.Background(s.Palette.Border.Alpha(0.45))).Children(func() {
							ui.Box().Style(s.Width(0), s.Height(s.Fill), s.Grow(float32(share.Commits)), s.Background(s.Palette.Accent))
							ui.Box().Style(s.Width(0), s.Height(s.Fill), s.Grow(float32(max(stats.Commits-share.Commits, 0))))
						})
						ui.Text(percent(share)).Style(smallText(2), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.NoShrink(true))
					})
				})
				contributorTotal(share.Commits, 18)
			})
		}
	})
}

// sharePercent writes part of whole to two decimals, so that one commit among
// hundreds does not read as none.
func sharePercent(part, whole int) string {
	percent := 100 * float64(part) / float64(max(whole, 1))
	switch {
	case part >= whole && part > 0:
		return "100%"
	case part > 0 && percent < 0.01:
		return "<0.01%"
	}
	return fmt.Sprintf("%.2f%%", percent)
}

// contributorTotal is a person's commits as a large number over its unit.
func contributorTotal(commits int, size float32) {
	unit := tr("commits")
	if commits == 1 {
		unit = tr("commit")
	}
	ui.Column().Style(s.NoShrink(true), s.Gap(1), s.Align(s.End)).Children(func() {
		ui.Text(groupedNumber(commits)).Style(s.FontSize(size), s.FontWeight(s.Bold), s.SingleLine(true))
		ui.Text(unit).Style(smallText(2), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	})
}

// lastCommitDay names the day of a commit, with its year when not this one.
func lastCommitDay(unix int64) string {
	at := time.Unix(unix, 0).Local()
	if at.Year() != time.Now().Year() {
		return contributorDate(unix)
	}
	return i18n.DayLabel(at, currentLanguage)
}
