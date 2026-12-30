package repository

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// CompareCommitsLimit bounds each side of a comparison, so two distant
// branches of a very large repository cannot return its whole history.
const CompareCommitsLimit = 500

// CommitComparison is what separates two revisions. Ahead holds the commits
// reachable from `to` but not from `from` (what `to` adds), Behind the commits
// reachable from `from` but not from `to`, newest first. MergeBase is their
// common ancestor, or "" for unrelated histories. A side is flagged More when
// it stopped at the limit.
type CommitComparison struct {
	MergeBase  string
	Ahead      []Commit
	Behind     []Commit
	AheadMore  bool
	BehindMore bool
}

// PinRevisions is the objects two revisions name now, so the reads of one
// comparison agree even if a ref moves between them.
func (s *gitSession) PinRevisions(ctx context.Context, from, to string) (string, string, error) {
	if err := ctx.Err(); err != nil {
		return "", "", err
	}
	from, to = strings.TrimSpace(from), strings.TrimSpace(to)
	if from == "" || to == "" || strings.HasPrefix(from, "-") || strings.HasPrefix(to, "-") {
		return "", "", fmt.Errorf("pin revisions: invalid revision")
	}
	if s.jj.enabled() {
		from, to, _, err := s.jjCompareRevisions(ctx, from, to)
		return from, to, err
	}
	for _, ref := range []string{from, to} {
		if err := s.rejectAmbiguousRef(ref); err != nil {
			return "", "", err
		}
	}
	output, err := s.cmd.New([]string{"git", "rev-parse", from, to, "--"}).DontLog().RunWithOutput()
	if err != nil {
		return "", "", fmt.Errorf("pin revisions: %w", err)
	}
	// A range such as a..b prints other lines than one object for each side.
	ids := strings.Fields(strings.TrimSuffix(strings.TrimSpace(output), "--"))
	if len(ids) != 2 || !fullRevisionObjectID(ids[0]) || !fullRevisionObjectID(ids[1]) {
		return "", "", fmt.Errorf("pin revisions: %q and %q do not each name one object", from, to)
	}
	return ids[0], ids[1], nil
}

// CompareCommits lists the commits unique to each of two revisions. Either may
// be a branch, tag, commit or any revision Git accepts. Both reads are plain
// `git log from..to` ranges, so merge commits and all parents are honoured as
// Git itself counts them.
func (s *gitSession) CompareCommits(ctx context.Context, from, to string, limit int) (CommitComparison, error) {
	if err := ctx.Err(); err != nil {
		return CommitComparison{}, err
	}
	from, to = strings.TrimSpace(from), strings.TrimSpace(to)
	if from == "" || to == "" {
		return CommitComparison{}, fmt.Errorf("choose both refs to compare")
	}
	if strings.HasPrefix(from, "-") || strings.HasPrefix(to, "-") {
		return CommitComparison{}, fmt.Errorf("compare commits: invalid revision")
	}
	var err error
	if from, to, _, err = s.jjCompareRevisions(ctx, from, to); err != nil {
		return CommitComparison{}, err
	}
	if err := s.rejectAmbiguousRef(from); err != nil {
		return CommitComparison{}, err
	}
	if err := s.rejectAmbiguousRef(to); err != nil {
		return CommitComparison{}, err
	}
	if limit <= 0 || limit > CompareCommitsLimit {
		limit = CompareCommitsLimit
	}
	var result CommitComparison
	if result.Ahead, result.AheadMore, err = s.compareLog(from, to, 0, limit); err != nil {
		return CommitComparison{}, fmt.Errorf("compare commits: %w", err)
	}
	if result.Behind, result.BehindMore, err = s.compareLog(to, from, 0, limit); err != nil {
		return CommitComparison{}, fmt.Errorf("compare commits: %w", err)
	}
	// Unrelated histories have no merge base; that is a result, not an error.
	if base, baseErr := s.cmd.New([]string{"git", "merge-base", "--end-of-options", from, to}).RunWithOutput(); baseErr == nil {
		result.MergeBase = strings.TrimSpace(base)
	}
	return result, nil
}

// MoreCompareCommits reads the next page of one side of a comparison: the
// commits in `exclude..include` after the first skip of them.
func (s *gitSession) MoreCompareCommits(ctx context.Context, exclude, include string, skip int) ([]Commit, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	if exclude == "" || include == "" || strings.HasPrefix(exclude, "-") || strings.HasPrefix(include, "-") || skip < 0 {
		return nil, false, fmt.Errorf("compare commits: invalid page")
	}
	exclude, include, _, err := s.jjCompareRevisions(ctx, exclude, include)
	if err != nil {
		return nil, false, err
	}
	commits, more, err := s.compareLog(exclude, include, skip, CompareCommitsLimit)
	if err != nil {
		return nil, false, fmt.Errorf("compare commits: %w", err)
	}
	return commits, more, nil
}

// SearchCompareCommits reads the commits in `exclude..include` that match the
// filter, one page after the first skip of them. The filter's base leaves out
// further commits; its branch and raw revisions give way to the range.
func (s *gitSession) SearchCompareCommits(ctx context.Context, exclude, include string, filter CommitFilter, skip int) ([]Commit, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	if exclude == "" || include == "" || strings.HasPrefix(exclude, "-") || strings.HasPrefix(include, "-") || skip < 0 {
		return nil, false, fmt.Errorf("compare commits: invalid page")
	}
	exclude, include, _, err := s.jjCompareRevisions(ctx, exclude, include)
	if err != nil {
		return nil, false, err
	}
	filter.Branch, filter.Base = include, strings.TrimSpace(exclude+" "+filter.Base)
	filter.Raw, filter.Symmetric, filter.IncludeInternalRefs, filter.OnlyCommit = "", false, false, false
	filter.Skip, filter.Limit = skip, CompareCommitsLimit+1
	// The range is Git's own in a jj repository too, as in CompareCommits.
	commits, err := s.gitSearchCommits(ctx, filter, nil)
	if err != nil {
		return nil, false, err
	}
	if len(commits) > CompareCommitsLimit {
		return commits[:CompareCommitsLimit], true, nil
	}
	return commits, false, nil
}

// EquivalentCommits is the commits on either side of two revisions whose
// change the other side also has as a commit of its own, as a cherry-pick
// leaves it. Git compares the patches; merges have none.
func (s *gitSession) EquivalentCommits(ctx context.Context, from, to string) (map[string]bool, error) {
	if from == "" || to == "" || strings.HasPrefix(from, "-") || strings.HasPrefix(to, "-") {
		return nil, fmt.Errorf("find equivalent commits: invalid revision")
	}
	from, to, _, err := s.jjCompareRevisions(ctx, from, to)
	if err != nil {
		return nil, err
	}
	command, err := s.commandContext(ctx, []string{"git", "rev-list", "--cherry-mark", "--left-right", "--no-merges",
		"--end-of-options", from + "..." + to, "--"})
	if err != nil {
		return nil, err
	}
	output, err := s.runWithOutputContext(ctx, command)
	if err != nil {
		return nil, fmt.Errorf("find equivalent commits: %w", err)
	}
	found := make(map[string]bool)
	for line := range strings.Lines(output) {
		if hash, ok := strings.CutPrefix(strings.TrimSpace(line), "="); ok {
			found[hash] = true
		}
	}
	return found, nil
}

// compareLog reads the commits in `exclude..include` after the first skip, at
// most limit of them.
func (s *gitSession) compareLog(exclude, include string, skip, limit int) ([]Commit, bool, error) {
	args := []string{
		"git", "log", "--no-color", fmt.Sprintf("--max-count=%d", limit+1), fmt.Sprintf("--skip=%d", skip),
		"--format=%x1e%H%x1f%h%x1f%an%x1f%ae%x1f%at%x1f%P%x1f%s",
		"--end-of-options", exclude + ".." + include, "--",
	}
	output, err := s.cmd.New(args).RunWithOutput()
	if err != nil {
		return nil, false, err
	}
	commits := parseCompareLog(output)
	more := len(commits) > limit
	if more {
		commits = commits[:limit]
	}
	return commits, more, nil
}

// parseCompareLog reads records of hash, short hash, author name and email,
// author time, parents and subject, as compareLog formats them.
func parseCompareLog(output string) []Commit {
	var commits []Commit
	for _, record := range strings.Split(output, "\x1e") {
		record = strings.TrimSpace(record)
		if record == "" {
			continue
		}
		fields := strings.SplitN(record, "\x1f", 7)
		if len(fields) < 7 {
			continue
		}
		at, _ := strconv.ParseInt(fields[4], 10, 64)
		commit := Commit{
			Hash: fields[0], ShortHash: fields[1],
			AuthorName: unsetJJAuthor(fields[2]), AuthorEmail: unsetJJAuthor(fields[3]),
			UnixTimestamp: at, Subject: fields[6],
		}
		if parents := strings.Fields(fields[5]); len(parents) > 0 {
			commit.Parents = parents
		}
		commits = append(commits, commit)
	}
	return commits
}
