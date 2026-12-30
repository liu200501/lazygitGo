package app

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Repository history views for the Overview: a heat map of commit days and
// the health of the branches. Their reads run in the background and are cached.

// --- commit heat map -------------------------------------------------------

type heatDay struct {
	Date    time.Time
	Count   int
	InRange bool
}

// commitHeatmap is the commits of the last weeks, one column per week (Monday
// to Sunday), oldest first.
type commitHeatmap struct {
	Weeks [][7]heatDay
	Max   int
	Total int
	// ActiveDays counts days with a commit; LongestStreak the longest run of
	// such days in a row; Busiest is the day with the most commits.
	ActiveDays    int
	LongestStreak int
	Busiest       heatDay
}

const heatmapMaxWeeks = 53

func dayStart(at time.Time) time.Time {
	year, month, day := at.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, at.Location())
}

// weekdayIndex is 0 for Monday through 6 for Sunday.
func weekdayIndex(day time.Time) int { return (int(day.Weekday()) + 6) % 7 }

// buildCommitHeatmap counts commits per local day over the last weeks weeks.
func buildCommitHeatmap(summary repository.ContributorSummary, weeks int, now time.Time) commitHeatmap {
	weeks = max(1, min(weeks, heatmapMaxWeeks))
	today := dayStart(now)
	// The last column is the week of today; the first starts weeks-1 weeks
	// before this week's Monday.
	thisMonday := today.AddDate(0, 0, -weekdayIndex(today))
	start := thisMonday.AddDate(0, 0, -7*(weeks-1))
	counts := map[time.Time]int{}
	for _, contributor := range summary.Contributors {
		for _, at := range contributor.CommitTimes {
			moment := time.Unix(at, 0).In(now.Location())
			if moment.Before(start) {
				continue
			}
			counts[dayStart(moment)]++
		}
	}
	heat := commitHeatmap{Weeks: make([][7]heatDay, weeks)}
	streak := 0
	for week := 0; week < weeks; week++ {
		for index := 0; index < 7; index++ {
			date := start.AddDate(0, 0, 7*week+index)
			day := heatDay{Date: date, InRange: !date.After(today)}
			if day.InRange {
				day.Count = counts[date]
			}
			heat.Weeks[week][index] = day
			if !day.InRange {
				continue
			}
			heat.Total += day.Count
			heat.Max = max(heat.Max, day.Count)
			if day.Count > 0 {
				heat.ActiveDays++
				streak++
				heat.LongestStreak = max(heat.LongestStreak, streak)
				if day.Count > heat.Busiest.Count {
					heat.Busiest = day
				}
			} else {
				streak = 0
			}
		}
	}
	return heat
}

// buildYearHeatmap counts commits per local day over the calendar year, a week
// to a column from the Monday on or before 1 January. The current year stops
// at the week of today; days outside the year, and after today, are not in range.
func buildYearHeatmap(summary repository.ContributorSummary, year int, now time.Time) commitHeatmap {
	loc := now.Location()
	today := dayStart(now)
	first := time.Date(year, time.January, 1, 0, 0, 0, 0, loc)
	last := time.Date(year, time.December, 31, 0, 0, 0, 0, loc)
	if year == today.Year() {
		last = today
	}
	start := first.AddDate(0, 0, -weekdayIndex(first))
	// Count civil days, not elapsed 24-hour periods: DST makes some local
	// weeks shorter or longer, but none removes a calendar week from the grid.
	startCivil := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.UTC)
	lastCivil := time.Date(last.Year(), last.Month(), last.Day(), 0, 0, 0, 0, time.UTC)
	weeks := int(lastCivil.Sub(startCivil).Hours()/24)/7 + 1
	if weeks < 1 {
		weeks = 1
	}
	var counts [367]int // YearDay is one-based and includes leap days.
	for _, contributor := range summary.Contributors {
		for _, at := range contributor.CommitTimes {
			moment := time.Unix(at, 0).In(loc)
			if moment.Year() == year {
				counts[moment.YearDay()]++
			}
		}
	}
	heat := commitHeatmap{Weeks: make([][7]heatDay, weeks)}
	streak := 0
	for week := 0; week < weeks; week++ {
		for index := 0; index < 7; index++ {
			date := start.AddDate(0, 0, 7*week+index)
			day := heatDay{Date: date, InRange: date.Year() == year && !date.After(last)}
			if day.InRange {
				day.Count = counts[date.YearDay()]
			}
			heat.Weeks[week][index] = day
			if !day.InRange {
				continue
			}
			heat.Total += day.Count
			heat.Max = max(heat.Max, day.Count)
			if day.Count > 0 {
				heat.ActiveDays++
				streak++
				heat.LongestStreak = max(heat.LongestStreak, streak)
				if day.Count > heat.Busiest.Count {
					heat.Busiest = day
				}
			} else {
				streak = 0
			}
		}
	}
	return heat
}

// heatLevel is the shade of a day, 0 for none and 1 to 4 by its share of the
// busiest day.
func heatLevel(count, most int) int {
	if count <= 0 || most <= 0 {
		return 0
	}
	return max(1, (count*4+most-1)/most)
}

// --- branch health ---------------------------------------------------------

const (
	branchStaleDays      = 90
	branchFarBehindAfter = 200
)

const (
	branchCategoryMerged = iota
	branchCategoryStale
	branchCategoryBehind
)

// branchHealthStats groups the branches that may need care. A branch is in at
// most one group, the first that fits: merged, stale, far behind.
type branchHealthStats struct {
	Default string
	Local   int
	Remote  int
	Groups  [3][]repository.BranchHealthEntry
	// Distances holds every local branch by name, for the Branches page.
	Distances map[string]repository.BranchHealthEntry
}

func classifyBranchHealth(health repository.BranchHealth, now time.Time) branchHealthStats {
	stats := branchHealthStats{Default: health.Default, Distances: map[string]repository.BranchHealthEntry{}}
	staleBefore := now.Add(-branchStaleDays * 24 * time.Hour).Unix()
	for _, branch := range health.Branches {
		if branch.Remote {
			stats.Remote++
		} else {
			stats.Local++
			stats.Distances[branch.Name] = branch
		}
		if branch.Current || branch.Name == health.Default || strings.HasSuffix(branch.Name, "/"+health.Default) {
			continue
		}
		switch {
		case branch.Merged:
			stats.Groups[branchCategoryMerged] = append(stats.Groups[branchCategoryMerged], branch)
		case branch.LastCommit > 0 && branch.LastCommit < staleBefore:
			stats.Groups[branchCategoryStale] = append(stats.Groups[branchCategoryStale], branch)
		case branch.Behind >= branchFarBehindAfter:
			stats.Groups[branchCategoryBehind] = append(stats.Groups[branchCategoryBehind], branch)
		}
	}
	// Oldest first for stale branches; most behind first for the others.
	sort.SliceStable(stats.Groups[branchCategoryStale], func(i, j int) bool {
		return stats.Groups[branchCategoryStale][i].LastCommit < stats.Groups[branchCategoryStale][j].LastCommit
	})
	sort.SliceStable(stats.Groups[branchCategoryBehind], func(i, j int) bool {
		return stats.Groups[branchCategoryBehind][i].Behind > stats.Groups[branchCategoryBehind][j].Behind
	})
	return stats
}

// --- state and reads -------------------------------------------------------

type languageSession interface {
	LanguageStats(ctx context.Context) (repository.LanguageStats, error)
}

type branchHealthSession interface {
	BranchHealth(ctx context.Context) (repository.BranchHealth, error)
}

type cockpitInsights struct {
	heatmap commitHeatmap
	// The heat map reads the last year of the chosen branch by itself, so the
	// Contributors card's shorter period does not shrink it.
	heatLoading       bool
	heatReadingBranch string
	heatReadingYear   int
	heatLoaded        bool
	heatErr           string
	heatTotal         int
	heatBranch        string
	heatGeneration    uint64
	heatLoadedAt      time.Time
	heatToken         uint64
	// heatmapLine shows the commit activity as a line over the weeks instead
	// of a grid of days.
	heatmapLine bool
	// The Commit activity card's branch is its own: heatSel until the user
	// picks one (heatChosen), the checked-out branch before that.
	heatSel      string
	heatSelLabel string
	heatChosen   bool
	// heatYear is the calendar year shown, 0 for the current one; heatShown is
	// the year the grid was read for. heatFirstYear is the year of the first
	// commit (0 until it is read), which ends the list of years.
	heatYear       int
	heatShown      int
	heatFirstYear  int
	heatFirstFor   string
	heatFirstKnown bool
	// day is the list of one day's commits, opened from the grid.
	day heatDayDetail
	// lineFirst..lineLast is the zoomed window of weeks on the line view.
	lineFirst, lineLast int
	lineZoomed          bool

	langUnavailable bool
	langLoading     bool
	langLoaded      bool
	langErr         string
	languages       repository.LanguageStats
	langGeneration  uint64
	langLoadedAt    time.Time
	langToken       uint64

	healthUnavailable bool
	healthLoading     bool
	healthLoaded      bool
	healthErr         string
	health            branchHealthStats
	healthCategory    int
	healthGeneration  uint64
	healthLoadedAt    time.Time
	healthToken       uint64
}

type insightsCacheEntry[T any] struct {
	value      T
	generation uint64
	loadedAt   time.Time
}

// loadCockpitBranchHealth reads the branches against the default branch, unless
// a recent read of this repository is held.
func (a *app) loadCockpitBranchHealth() {
	insights := &a.cockpit.insights
	if insights.healthLoading || a.session == nil {
		return
	}
	session, ok := a.session.(branchHealthSession)
	if !ok {
		insights.healthUnavailable = true
		return
	}
	insights.healthUnavailable = false
	if insights.healthLoaded && insights.healthGeneration == a.generation && time.Since(insights.healthLoadedAt) < cockpitContributorsMaxAge {
		return
	}
	insights.healthLoading = true
	insights.healthToken++
	token := insights.healthToken
	generation := a.generation
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		health, err := session.BranchHealth(ctx)
		a.update(func() {
			current := &a.cockpit.insights
			if generation != a.generation || current.healthToken != token {
				return
			}
			current.healthLoading = false
			if err != nil {
				current.healthErr = safeError(err)
				return
			}
			current.healthErr = ""
			current.health, current.healthLoaded = classifyBranchHealth(health, time.Now()), true
			current.healthGeneration, current.healthLoadedAt = generation, time.Now()
		})
	}()
}

// loadCockpitLanguages counts the repository's source by language, unless a
// recent read of this repository is held.
func (a *app) loadCockpitLanguages() {
	insights := &a.cockpit.insights
	if insights.langLoading || a.session == nil {
		return
	}
	session, ok := a.session.(languageSession)
	if !ok {
		insights.langUnavailable = true
		return
	}
	insights.langUnavailable = false
	if insights.langLoaded && insights.langGeneration == a.generation && time.Since(insights.langLoadedAt) < cockpitContributorsMaxAge {
		return
	}
	insights.langLoading, insights.langLoaded = true, false
	insights.langToken++
	token := insights.langToken
	generation := a.generation
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		stats, err := session.LanguageStats(ctx)
		a.update(func() {
			current := &a.cockpit.insights
			if generation != a.generation || current.langToken != token {
				return
			}
			current.langLoading = false
			if err != nil {
				current.langErr = safeError(err)
				return
			}
			current.langErr = ""
			current.languages, current.langLoaded = stats, true
			current.langGeneration, current.langLoadedAt = generation, time.Now()
		})
	}()
}

// loadCockpitInsights starts the independent reads for the Overview.
func (a *app) loadCockpitInsights() {
	a.loadCockpitHeatmap()
	a.loadCockpitLanguages()
	a.loadCockpitBranchHealth()
}

// revealBranch shows a local branch in the Branches section.
func (a *app) revealBranch(name string) {
	a.setWorkspaceTab(sectionBranches)
	// The local group is unfolded and unsearched, so the branch has a row.
	a.branchGroupCollapsed[0] = false
	a.branchSearch = ""
	if prefix := branchPrefix(name); a.branchTools.closed[prefix] {
		a.setBranchFolderClosed(prefix, false)
	}
	for row, source := range a.branchLists().locals {
		if source >= 0 && a.snapshot.Branches[source].Name == name {
			a.selectBranchRow(row)
			scrollAfterFrames(func() { a.branchList.ScrollIntoView(row) })
			return
		}
	}
}

// invalidateCockpit drops everything the Overview has read and abandons reads
// still in flight; nothing is read again until the page asks for it.
func (a *app) invalidateCockpit() {
	contributors := &a.cockpit.contributors
	contributors.cache = nil
	contributors.loading, contributors.loaded = false, false
	contributors.token++
	if contributors.cancel != nil {
		contributors.cancel()
	}
	insights := &a.cockpit.insights
	insights.healthLoading, insights.healthLoaded = false, false
	insights.healthToken++
	insights.langLoading, insights.langLoaded = false, false
	insights.langToken++
	insights.heatLoading, insights.heatLoaded, insights.heatFirstKnown = false, false, false
	insights.heatToken++
}

// refreshCockpit reads everything on the Overview again. The toolbar's refresh
// calls it while the Overview is open, so that one button reloads the page too.
func (a *app) refreshCockpit() {
	if a == nil || a.state != stateReady || a.editorOnlyWorkspace() {
		return
	}
	a.invalidateCockpit()
	a.prepareCockpit()
}

// cockpitRepositoryMoved keeps the Overview in step with the repository: when
// the checked-out branch or its commit changes underneath it (a checkout in a
// terminal, a pull, another tool), what it read is stale. The open Overview
// reads again at once, and a hidden one when it is next opened. The branch it
// follows changes with the checked-out one unless the user picked another.
func (a *app) cockpitRepositoryMoved(old repository.Snapshot) {
	if a == nil || a.state != stateReady || a.editorOnlyWorkspace() {
		return
	}
	if old.Branch == a.snapshot.Branch && old.HeadHash == a.snapshot.HeadHash {
		return
	}
	a.invalidateCockpit()
	if a.workspaceTab == sectionOverview {
		a.prepareCockpit()
	}
}

// heatmapYear is the calendar year the Commit activity card shows.
func (a *app) heatmapYear() int {
	if year := a.cockpit.insights.heatYear; year != 0 {
		return year
	}
	return time.Now().Year()
}

// heatmapYears lists the years the card can show, the current one first and
// back to the year of the first commit, or just the current one while that is
// not known or when the history began this year.
func (a *app) heatmapYears() []int {
	current := time.Now().Year()
	years := []int{current}
	for year := current - 1; year >= a.cockpit.insights.heatFirstYear && a.cockpit.insights.heatFirstYear > 0; year-- {
		years = append(years, year)
	}
	return years
}

// selectHeatYear shows another calendar year on the Commit activity card.
func (a *app) selectHeatYear(year int) {
	insights := &a.cockpit.insights
	if year == time.Now().Year() {
		year = 0
	}
	if insights.heatYear == year {
		return
	}
	insights.heatYear = year
	insights.heatLoaded = false
	a.loadCockpitHeatmap()
}

// syncHeatBranch makes the Commit activity card follow the checked-out branch
// until the user picks another one in its own menu.
func (a *app) syncHeatBranch() string {
	insights := &a.cockpit.insights
	if current, known := a.cockpitCurrentBranch(); !insights.heatChosen && known {
		insights.heatSel, insights.heatSelLabel = current, ""
		if current != "" {
			insights.heatSelLabel = current + " (" + tr("current") + ")"
		}
	}
	return insights.heatSel
}

// selectHeatBranch reads another branch's commit days for the Commit activity
// card alone ("" is every branch).
func (a *app) selectHeatBranch(branch, label string) {
	insights := &a.cockpit.insights
	if insights.heatChosen && insights.heatSel == branch {
		return
	}
	insights.heatSel, insights.heatSelLabel, insights.heatChosen = branch, label, true
	insights.heatLoaded = false
	a.loadCockpitHeatmap()
}

// loadCockpitHeatmap reads the last year of commit days of the chosen branch,
// unless a recent read of it is held.
func (a *app) loadCockpitHeatmap() {
	insights := &a.cockpit.insights
	if a.session == nil {
		return
	}
	// The branch is only read, so loading this card never resets another.
	session, ok := a.session.(contributorSummarySession)
	if !ok {
		return
	}
	branch := a.syncHeatBranch()
	year := a.heatmapYear()
	if insights.heatLoaded && insights.heatBranch == branch && insights.heatGeneration == a.generation &&
		insights.heatShown == year && time.Since(insights.heatLoadedAt) < cockpitContributorsMaxAge {
		return
	}
	if insights.heatLoading && insights.heatReadingBranch == branch && insights.heatReadingYear == year {
		return
	}
	insights.heatReadingBranch, insights.heatReadingYear = branch, year
	insights.heatLoading, insights.heatLoaded = true, false
	insights.heatToken++
	token := insights.heatToken
	generation := a.generation
	ctx := a.repositoryWork.Context()
	loc := time.Now().Location()
	// A day of slack each side keeps commits near New Year, in any time zone.
	since := time.Date(year, time.January, 1, 0, 0, 0, 0, loc).AddDate(0, 0, -1).Unix()
	until := time.Date(year+1, time.January, 1, 0, 0, 0, 0, loc).AddDate(0, 0, 1).Unix()
	// The year menu needs a full walk to the roots. The grid only needs
	// one year, so neither result should wait for the other.
	if !insights.heatFirstKnown || insights.heatFirstFor != branch {
		insights.heatFirstKnown, insights.heatFirstYear = false, 0
		if finder, ok := session.(firstCommitSession); ok {
			go func() {
				defer a.recoverBackground()
				at, err := finder.FirstCommitTime(ctx, branch)
				if err != nil || ctx.Err() != nil {
					return
				}
				firstYear := 0
				if at > 0 {
					firstYear = time.Unix(at, 0).In(loc).Year()
				}
				a.update(func() {
					current := &a.cockpit.insights
					if generation == a.generation && current.heatToken == token {
						current.heatFirstYear, current.heatFirstFor, current.heatFirstKnown = firstYear, branch, true
					}
				})
			}()
		}
	}
	go func() {
		defer a.recoverBackground()
		var summary repository.ContributorSummary
		var err error
		if between, ok := session.(contributorBetweenSession); ok {
			summary, err = between.ContributorSummaryBetween(ctx, branch, since, until)
		} else {
			summary, err = readContributorSummary(ctx, session, branch, since)
		}
		var heat commitHeatmap
		if ctx.Err() != nil {
			return
		}
		if err == nil {
			heat = buildYearHeatmap(summary, year, time.Now())
		}
		a.update(func() {
			current := &a.cockpit.insights
			if generation != a.generation || current.heatToken != token {
				return
			}
			current.heatLoading = false
			if err != nil {
				current.heatErr = safeError(err)
				return
			}
			now := time.Now()
			current.heatErr = ""
			current.heatmap = heat
			current.heatShown = year
			current.heatTotal, current.heatLoaded = current.heatmap.Total, true
			current.heatBranch, current.heatGeneration, current.heatLoadedAt = branch, generation, now
		})
	}()
}
