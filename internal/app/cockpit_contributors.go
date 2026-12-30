package app

import (
	"maps"
	"math"
	"slices"
	"sort"
	"strconv"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The Overview's contributor card answers "who has been working lately" for a
// period the user picks. The history is read once with every contributor's
// commit times; the period is counted here, so switching is instant.

type contributorRange struct {
	label string
	// days is the period; 0 is the whole history.
	days int
	// buckets and bucketSeconds shape the chart: the period is cut into
	// buckets bars, each bucketSeconds long.
	buckets       int
	bucketSeconds int64
}

const (
	contributorRangeWeek = iota
	contributorRangeMonth
	contributorRangeQuarter
	contributorRangeHalf
	contributorRangeYear
	contributorRangeAll
)

const secondsPerDay = int64(24 * 3600)

// overviewContributorDefaultRange is the period the Overview's card opens on.
const overviewContributorDefaultRange = contributorRangeMonth

// contributorRanges are the periods the card offers, in menu order.
var contributorRanges = []contributorRange{
	contributorRangeWeek:    {label: "Last week", days: 7, buckets: 7, bucketSeconds: secondsPerDay},
	contributorRangeMonth:   {label: "Last month", days: 30, buckets: 30, bucketSeconds: secondsPerDay},
	contributorRangeQuarter: {label: "Last 3 months", days: 91, buckets: 13, bucketSeconds: 7 * secondsPerDay},
	contributorRangeHalf:    {label: "Last 6 months", days: 182, buckets: 26, bucketSeconds: 7 * secondsPerDay},
	contributorRangeYear:    {label: "Last year", days: 365, buckets: 12, bucketSeconds: 365 * secondsPerDay / 12},
	contributorRangeAll:     {label: "All time"},
}

// contributorShare is one contributor's commits within the period.
// cockpitTopContributors is how many people the overview names; more crowd it.
const cockpitTopContributors = 4

// cockpitListContributors is how many the card's list names.
const cockpitListContributors = 20

type contributorShare struct {
	Contributor repository.Contributor
	Commits     int
	// ActiveDays and LastCommit, the days they committed on and the newest of
	// their commits, are counted for the few the card draws in full.
	ActiveDays int
	LastCommit int64
	// Buckets are their commits under each bar of the period's chart.
	Buckets []int
}

// contributorRangeStats is everything the card shows for one period.
type contributorRangeStats struct {
	Range int
	// Commits and PreviousCommits count the period and the equal period before
	// it, for the trend; the previous count is 0 for the whole history.
	Commits         int
	PreviousCommits int
	// Active is how many contributors committed in the period; Total how many
	// there are in all.
	Active int
	Total  int
	// Top is everyone active in the period, most commits first.
	Top []contributorShare
	// TopShare is the percentage of the period's commits made by the
	// cockpitTopContributors most active contributors.
	TopShare int
	// Buckets are the commits per chart bar, oldest first; BucketStart is the
	// Unix time of the first bar's start and BucketSeconds the width of a bar.
	Buckets       []int
	BucketStart   int64
	BucketSeconds int64
	// Truncated says that only the newest commits of a longer history were
	// read, so the bars start where those do.
	Truncated bool
}

// countTimesBetween counts the sorted times in [from, to).
func countTimesBetween(times []int64, from, to int64) int {
	low := sort.Search(len(times), func(i int) bool { return times[i] >= from })
	high := sort.Search(len(times), func(i int) bool { return times[i] >= to })
	return high - low
}

// within is the part of the sorted times in [from, to), or all of them.
func within(times []int64, from, to int64, all bool) []int64 {
	if all {
		return times
	}
	low, _ := slices.BinarySearch(times, from)
	high, _ := slices.BinarySearch(times, to)
	return times[low:high]
}

// addToBuckets adds the sorted times to the counts of the bars they fall in,
// the first and last taking what lies outside. It searches for where each bar
// ends rather than reading every time, so a long history costs what its bars
// do.
func addToBuckets(counts []int, times []int64, start, width int64) {
	for len(times) > 0 {
		index := min(max(int((times[0]-start)/width), 0), len(counts)-1)
		n := len(times)
		if index < len(counts)-1 {
			n, _ = slices.BinarySearch(times, start+int64(index+1)*width)
			n = max(n, 1)
		}
		counts[index] += n
		times = times[n:]
	}
}

// activeDays counts the calendar days of the sorted times in [from, to), and
// returns the newest of those times. Like addToBuckets it goes from day to day.
func activeDays(times []int64, from, to int64, zone *time.Location) (days int, last int64) {
	low, _ := slices.BinarySearch(times, from)
	high, _ := slices.BinarySearch(times, to)
	times = times[low:high]
	for len(times) > 0 {
		days++
		last = times[len(times)-1]
		year, month, day := time.Unix(times[0], 0).In(zone).Date()
		next, _ := slices.BinarySearch(times, time.Date(year, month, day+1, 0, 0, 0, 0, zone).Unix())
		times = times[max(next, 1):]
	}
	return days, last
}

// startOfMost is the time all but the oldest hundredth of the commits read
// were made after, to a month. A history cut short has nothing before it, yet
// holds a few commits dated years earlier, which would stretch the bars over
// time that was never read.
func startOfMost(summary repository.ContributorSummary) int64 {
	return startAfterOldest(summary, 100)
}

// startAfterOldest is startOfMost for the oldest 1/outliers of the commits,
// and the first commit's time when that is fewer than one: a history holds a
// few commits dated long before it began, by a patch's author date or a clock
// that was never set (Linux has one at the Unix epoch), which would stretch
// the bars over years in which nothing happened.
func startAfterOldest(summary repository.ContributorSummary, outliers int) int64 {
	const month = 30 * secondsPerDay
	months := map[int64]int{}
	for _, contributor := range summary.Contributors {
		addByMonth(months, contributor.CommitTimes, month)
	}
	older := summary.TotalCommits / outliers
	if older == 0 {
		return summary.FirstCommit
	}
	for _, at := range slices.Sorted(maps.Keys(months)) {
		if older -= months[at]; older < 0 {
			return at * month
		}
	}
	return summary.FirstCommit
}

// addByMonth counts the sorted times under the month each falls in.
func addByMonth(months map[int64]int, times []int64, month int64) {
	for len(times) > 0 {
		at := times[0] / month
		n, _ := slices.BinarySearch(times, (at+1)*month)
		n = max(n, 1)
		months[at] += n
		times = times[n:]
	}
}

// computeContributorRange counts one period of the history ending at now.
func computeContributorRange(summary repository.ContributorSummary, period int, now time.Time) contributorRangeStats {
	if period < 0 || period >= len(contributorRanges) {
		period = contributorRangeWeek
	}
	spec := contributorRanges[period]
	stats := contributorRangeStats{Range: period, Total: len(summary.Contributors)}
	end := now.Unix() + 1
	start := int64(0)
	buckets, bucketSeconds := spec.buckets, spec.bucketSeconds
	if spec.days == 0 {
		// The whole history, drawn as 24 bars of equal width.
		start = summary.FirstCommit
		if stats.Truncated = summary.Truncated; stats.Truncated {
			start = max(start, startOfMost(summary))
		} else {
			// The few commits dated before it count in the first bar.
			start = max(start, startAfterOldest(summary, 10000))
		}
		span := end - start
		buckets = 24
		bucketSeconds = max(span/int64(buckets)+1, secondsPerDay)
	} else {
		// Bars of whole days or weeks are calendar ones, so that the dates
		// under them hold.
		if bucketSeconds%secondsPerDay == 0 {
			year, month, day := now.Date()
			end = time.Date(year, month, day+1, 0, 0, 0, 0, now.Location()).Unix()
		}
		start = end - int64(buckets)*bucketSeconds
	}
	stats.Buckets = make([]int, buckets)
	stats.BucketStart, stats.BucketSeconds = start, bucketSeconds
	for _, contributor := range summary.Contributors {
		inPeriod := countTimesBetween(contributor.CommitTimes, start, end)
		if spec.days == 0 {
			inPeriod = len(contributor.CommitTimes)
		}
		if inPeriod == 0 {
			continue
		}
		stats.Commits += inPeriod
		stats.Active++
		stats.Top = append(stats.Top, contributorShare{Contributor: contributor, Commits: inPeriod})
		addToBuckets(stats.Buckets, within(contributor.CommitTimes, start, end, spec.days == 0), start, bucketSeconds)
		if spec.days != 0 {
			span := int64(buckets) * bucketSeconds
			stats.PreviousCommits += countTimesBetween(contributor.CommitTimes, start-span, start)
		}
	}
	sort.SliceStable(stats.Top, func(i, j int) bool { return stats.Top[i].Commits > stats.Top[j].Commits })
	for i := range stats.Top[:min(len(stats.Top), cockpitListContributors)] {
		share := &stats.Top[i]
		from, to := start, end
		if spec.days == 0 {
			from, to = math.MinInt64, math.MaxInt64
		}
		times := within(share.Contributor.CommitTimes, start, end, spec.days == 0)
		share.ActiveDays, share.LastCommit = activeDays(times, from, to, now.Location())
		share.Buckets = make([]int, buckets)
		addToBuckets(share.Buckets, times, start, bucketSeconds)
	}
	topCommits := 0
	for index, share := range stats.Top {
		if index == cockpitTopContributors {
			break
		}
		topCommits += share.Commits
	}
	if stats.Commits > 0 {
		stats.TopShare = topCommits * 100 / stats.Commits
	}
	return stats
}

// recomputeContributorStats counts the chosen period of the loaded history.
func (a *app) recomputeContributorStats() {
	state := &a.cockpit.contributors
	if !state.loaded {
		return
	}
	now := time.Now()
	state.stats = computeContributorRange(state.summary, state.period, now)
}

func contributorCacheKey(branch string, period int) string {
	return branch + "\x00" + strconv.Itoa(period)
}
