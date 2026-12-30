package repository

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// Contributor is one person who authored commits in the repository's history,
// identified by email (or by name when a commit has none).
type Contributor struct {
	Name  string
	Email string
	// Commits counts the commits they authored across every branch.
	Commits int
	// FirstCommit and LastCommit are Unix timestamps of their oldest and newest
	// authored commit.
	FirstCommit int64
	LastCommit  int64
	// CommitTimes are the Unix timestamps of their commits, oldest first, so
	// any time range can be counted without reading Git again.
	CommitTimes []int64
}

// ContributorSummary is the contributor list with the totals of the history it
// was read from. Each contributor carries their commit times, so the caller can
// count any period itself.
type ContributorSummary struct {
	Contributors []Contributor
	TotalCommits int
	FirstCommit  int64
	LastCommit   int64
	// Truncated says that only the newest ContributorCommitLimit commits were
	// read.
	Truncated bool
}

// ContributorCommitLimit bounds the history read, so a very large repository
// cannot make the contributor list a long scan. ContributorHistory reads past
// it, for someone who asks for all of the history.
const ContributorCommitLimit = 200000

// Contributors lists everyone who authored commits on any branch, most commits
// first. Several names under one email are one contributor, shown under their
// newest name.
func (s *gitSession) Contributors(ctx context.Context) ([]Contributor, error) {
	summary, err := s.ContributorSummary(ctx, "")
	return summary.Contributors, err
}

// ContributorSummary reads the contributors and their commit times in one pass
// over the history of branch, or of every branch when branch is empty. A
// branch's history can be read without checking it out.
func (s *gitSession) ContributorSummary(ctx context.Context, branch string) (ContributorSummary, error) {
	return s.ContributorSummarySince(ctx, branch, 0)
}

// ContributorSummarySince is ContributorSummary limited to commits made at or
// after the Unix time since (0 for the whole history), so a short period of a
// huge history is a short read.
func (s *gitSession) ContributorSummarySince(ctx context.Context, branch string, since int64) (ContributorSummary, error) {
	return s.ContributorSummaryBetween(ctx, branch, since, 0)
}

// ContributorSummaryBetween is ContributorSummarySince that also stops at the
// Unix time until (0 for no end), so one past year of a huge history is a short
// read that its newer commits cannot crowd out.
func (s *gitSession) ContributorSummaryBetween(ctx context.Context, branch string, since, until int64) (ContributorSummary, error) {
	if err := ctx.Err(); err != nil {
		return ContributorSummary{}, err
	}
	branch = strings.TrimSpace(branch)
	if strings.HasPrefix(branch, "-") {
		return ContributorSummary{}, fmt.Errorf("read contributors: invalid branch %q", branch)
	}
	ref := s.qualifyCommitFilterBranch(branch)
	if !s.historyReadable(ref) {
		return ContributorSummary{}, nil
	}
	args := []string{"log", fmt.Sprintf("--max-count=%d", ContributorCommitLimit), contributorFormat}
	if since > 0 {
		args = append(args, fmt.Sprintf("--since=%d", since))
	}
	if until > 0 {
		args = append(args, fmt.Sprintf("--until=%d", until))
	}
	if branch == "" {
		args = append(args, overviewHistoryScope...)
	} else {
		args = append(args, ref)
	}
	args = append(args, "--")
	counted := newContributorCounter()
	records, err := s.readOverviewRecords(ctx, "\n", counted.add, args...)
	if err != nil {
		return ContributorSummary{}, fmt.Errorf("read contributors: %w", err)
	}
	summary := summarizeCounted(counted.contributors())
	summary.Truncated = records >= ContributorCommitLimit
	return summary, nil
}

// contributorFormat is one commit of the log contributors are counted from.
const contributorFormat = "--format=%aN%x1f%aE%x1f%at"

// ContributorHistory is ContributorSummary of the whole history, however long.
// It counts the commits as Git writes them, so that the history is never held
// in memory, and once the newest ContributorCommitLimit are counted it hands
// them to publish, to show while the rest is read.
func (s *gitSession) ContributorHistory(ctx context.Context, branch string, publish func(ContributorSummary)) (ContributorSummary, error) {
	if err := ctx.Err(); err != nil {
		return ContributorSummary{}, err
	}
	branch = strings.TrimSpace(branch)
	if strings.HasPrefix(branch, "-") {
		return ContributorSummary{}, fmt.Errorf("read contributors: invalid branch %q", branch)
	}
	if !s.historyReadable(branch) {
		return ContributorSummary{}, nil
	}
	args := []string{"log", contributorFormat}
	if branch == "" {
		args = append(args, overviewHistoryScope...)
	} else {
		args = append(args, s.qualifyCommitFilterBranch(branch))
	}
	args = append(args, "--")

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	reader, writer := io.Pipe()
	done := make(chan error, 1)
	go func() {
		var err error
		defer func() {
			if recovered := recover(); recovered != nil {
				safego.Report(recovered)
				err = fmt.Errorf("contributor read panic: %v", recovered)
			}
			_ = writer.CloseWithError(err)
			done <- err
		}()
		err = s.changesGitTo(ctx, nil, "", writer, args...)
	}()
	counted := newContributorCounter()
	lines := bufio.NewScanner(reader)
	lines.Buffer(nil, 1<<20)
	for read := 1; lines.Scan(); read++ {
		counted.add(lines.Text())
		if read == ContributorCommitLimit && publish != nil {
			partial := summarizeCounted(counted.contributors())
			partial.Truncated = true
			publish(partial)
		}
	}
	// A line too long ends the scan with Git still writing: stop it.
	reader.CloseWithError(io.ErrClosedPipe)
	err := <-done
	if ctx.Err() != nil {
		return ContributorSummary{}, ctx.Err()
	}
	if scanErr := lines.Err(); scanErr != nil {
		err = scanErr
	}
	if err != nil {
		return ContributorSummary{}, fmt.Errorf("read contributors: %w", err)
	}
	return summarizeCounted(counted.contributors()), nil
}

// FirstCommitTime is the Unix time of the oldest commit in the history of
// branch (every branch when empty), 0 when there is none: the first of the
// root commits, which are few even in a huge history.
func (s *gitSession) FirstCommitTime(ctx context.Context, branch string) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	branch = strings.TrimSpace(branch)
	if strings.HasPrefix(branch, "-") {
		return 0, fmt.Errorf("read first commit: invalid branch %q", branch)
	}
	ref := s.qualifyCommitFilterBranch(branch)
	if !s.historyReadable(ref) {
		return 0, nil
	}
	args := []string{"git", "log", "--max-parents=0", "--format=%at"}
	if branch == "" {
		args = append(args, overviewHistoryScope...)
	} else {
		args = append(args, ref)
	}
	args = append(args, "--")
	output, err := s.cmd.New(args).RunWithOutput()
	if err != nil {
		return 0, fmt.Errorf("read first commit: %w", err)
	}
	var first int64
	for _, line := range strings.Split(output, "\n") {
		at, err := strconv.ParseInt(strings.TrimSpace(line), 10, 64)
		if err == nil && at > 0 && (first == 0 || at < first) {
			first = at
		}
	}
	return first, nil
}

// summarizeContributors aggregates `git log` output into the summary.
func summarizeContributors(output string) ContributorSummary {
	return summarizeCounted(parseContributors(output))
}

// summarizeCounted adds up the totals of the contributors.
func summarizeCounted(contributors []Contributor) ContributorSummary {
	summary := ContributorSummary{Contributors: contributors}
	for _, contributor := range summary.Contributors {
		summary.TotalCommits += contributor.Commits
		if contributor.LastCommit > summary.LastCommit {
			summary.LastCommit = contributor.LastCommit
		}
		if contributor.FirstCommit != 0 && (summary.FirstCommit == 0 || contributor.FirstCommit < summary.FirstCommit) {
			summary.FirstCommit = contributor.FirstCommit
		}
	}
	return summary
}

// parseContributors aggregates `git log` lines of name, email and timestamp,
// newest first, into contributors.
func parseContributors(output string) []Contributor {
	counted := newContributorCounter()
	for line := range strings.SplitSeq(output, "\n") {
		counted.add(line)
	}
	return counted.contributors()
}

// contributorCounter counts commits by their author, a line at a time.
type contributorCounter struct {
	byKey map[string]*contributorEntry
	order []*contributorEntry
}

type contributorEntry struct {
	Contributor
	nameAt int64
}

func newContributorCounter() *contributorCounter {
	return &contributorCounter{byKey: map[string]*contributorEntry{}}
}

// add counts one commit. It keeps copies of what it keeps: a field cut from
// line would hold all that line was cut from.
func (c *contributorCounter) add(line string) {
	name, rest, ok := strings.Cut(strings.TrimRight(line, "\r"), "\x1f")
	email, stamp, both := strings.Cut(rest, "\x1f")
	if !ok || !both || strings.Contains(stamp, "\x1f") {
		return
	}
	name, email = strings.TrimSpace(name), strings.TrimSpace(email)
	at, _ := strconv.ParseInt(strings.TrimSpace(stamp), 10, 64)
	// jj writes this into Git for an author nobody configured.
	if name == "JJ_EMPTY_STRING" {
		name = ""
	}
	if email == "JJ_EMPTY_STRING" {
		email = ""
	}
	if name == "" && email == "" {
		return
	}
	key := strings.ToLower(email)
	if key == "" {
		key = "name:" + strings.ToLower(name)
	}
	current, ok := c.byKey[key]
	if !ok {
		current = &contributorEntry{Contributor: Contributor{Name: strings.Clone(name), Email: strings.Clone(email), FirstCommit: at, LastCommit: at}, nameAt: at}
		c.byKey[strings.Clone(key)] = current
		c.order = append(c.order, current)
	}
	current.Commits++
	current.CommitTimes = append(current.CommitTimes, at)
	if at > current.LastCommit {
		current.LastCommit = at
	}
	if at != 0 && (current.FirstCommit == 0 || at < current.FirstCommit) {
		current.FirstCommit = at
	}
	if name != "" && at >= current.nameAt {
		if name != current.Name {
			current.Name = strings.Clone(name)
		}
		current.nameAt = at
	}
}

// contributors are those counted so far, most commits first. Their times are
// their own, so counting may go on after.
func (c *contributorCounter) contributors() []Contributor {
	contributors := make([]Contributor, 0, len(c.order))
	for _, entry := range c.order {
		contributor := entry.Contributor
		// Git wrote the newest first, so turning them round nearly sorts them.
		contributor.CommitTimes = slices.Clone(contributor.CommitTimes)
		slices.Reverse(contributor.CommitTimes)
		slices.Sort(contributor.CommitTimes)
		contributors = append(contributors, contributor)
	}
	sort.SliceStable(contributors, func(i, j int) bool {
		if contributors[i].Commits != contributors[j].Commits {
			return contributors[i].Commits > contributors[j].Commits
		}
		return strings.ToLower(contributors[i].Name) < strings.ToLower(contributors[j].Name)
	})
	return contributors
}

// unsetJJAuthor blanks the placeholder jj writes into Git for an author
// nobody configured, so it never reaches the screen as a name.
func unsetJJAuthor(s string) string {
	if s == "JJ_EMPTY_STRING" {
		return ""
	}
	return s
}
