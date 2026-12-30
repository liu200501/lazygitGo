package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jesseduffield/lazygit/pkg/commands/models"
)

// CommitDateFields is which of a commit's two dates a change touches. The
// author date is when the work was written and is what logs show; the
// committer date is when it entered the repository and is what hosting sites,
// `--since` and rebases order by.
type CommitDateFields string

const (
	DatesBoth      CommitDateFields = "both"
	DatesAuthor    CommitDateFields = "author"
	DatesCommitter CommitDateFields = "committer"
)

// CommitDateMode is how the new dates are worked out.
type CommitDateMode string

const (
	// DatesShift moves every chosen date by the same amount, so the gaps
	// between commits stay as they are.
	DatesShift CommitDateMode = "shift"
	// DatesSet gives every commit the same time.
	DatesSet CommitDateMode = "set"
	// DatesSpread gives the oldest commit At and each newer one Step more.
	DatesSpread CommitDateMode = "spread"
)

// CommitDateChange is what to do to the dates of a run of commits.
type CommitDateChange struct {
	Mode   CommitDateMode
	Fields CommitDateFields
	Shift  time.Duration
	At     time.Time
	Step   time.Duration
}

// Dates Git can store and tell apart from a mistake: after the epoch's first
// day and before 2100.
var (
	earliestCommitDate = time.Date(1970, 1, 2, 0, 0, 0, 0, time.UTC)
	latestCommitDate   = time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)
)

// CommitDateLine is one commit's dates before and after.
type CommitDateLine struct {
	Hash, ShortHash, Subject        string
	AuthorBefore, AuthorAfter       time.Time
	CommitterBefore, CommitterAfter time.Time
}

// Changed reports whether the change alters this commit.
func (l CommitDateLine) Changed() bool {
	return !l.AuthorBefore.Equal(l.AuthorAfter) || !l.CommitterBefore.Equal(l.CommitterAfter)
}

// CommitDatePreview is what a date change would do, worked out without
// touching the repository, with everything the person should know first.
type CommitDatePreview struct {
	Lines []CommitDateLine
	// Rewritten is how many commits get a new hash: the chosen ones and all
	// that sit above them.
	Rewritten int
	// RemoteBranches name the remote branches that hold the oldest chosen
	// commit: those histories are published, and the rewrite needs a force push.
	RemoteBranches []string
	// OtherBranches are local branches that hold it too and keep the old history.
	OtherBranches []string
	// Tags hold it and stay on the old commits.
	Tags int
	// Signed counts signed commits among those rewritten; the signatures are
	// lost unless Git is set to sign again. SignaturesUnchecked says the run was
	// too long to look at.
	Signed, SignaturesUnchecked int
	// OutOfOrder is true when a commit would end up dated before its parent and
	// it was not so before.
	OutOfOrder bool
	// InFuture is true when a new date is more than a few minutes ahead.
	InFuture bool
	// Unchanged counts chosen commits the change leaves as they are.
	Unchanged int
}

type commitDatePlan struct {
	commits     []*models.Commit
	first, last int
	preview     CommitDatePreview
	// authors and committers are the new dates, as Git is given them, by the
	// original hash.
	authors, committers map[string]time.Time
}

// PreviewCommitDates works out what ChangeCommitDates would do to the chosen
// run, and what it would disturb, and changes nothing.
func (s *gitSession) PreviewCommitDates(ctx context.Context, selected []Commit, change CommitDateChange) (CommitDatePreview, error) {
	if err := ctx.Err(); err != nil {
		return CommitDatePreview{}, err
	}
	unlock := s.lockWorktreeMutation()
	defer unlock()
	plan, err := s.planCommitDates(selected, change)
	if err != nil {
		return CommitDatePreview{}, err
	}
	return plan.preview, nil
}

// SetCommitDates changes the dates of a consecutive run of commits of the
// checked-out branch. Commits above the run are replayed on top: they get new
// hashes and a committer date of now, and keep their author dates.
func (s *gitSession) SetCommitDates(ctx context.Context, selected []Commit, change CommitDateChange) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	unlock := s.lockWorktreeMutation()
	defer unlock()
	plan, err := s.planCommitDates(selected, change)
	if err != nil {
		return err
	}
	if plan.preview.Unchanged == len(plan.preview.Lines) {
		return fmt.Errorf("these commits already have those dates")
	}
	amend := func(hash string) error {
		author, ok := plan.authors[hash]
		if !ok {
			return nil
		}
		committer := plan.committers[hash]
		cmd := s.cmd.New([]string{"git", "commit", "--allow-empty", "--allow-empty-message", "--only", "--no-edit",
			"--amend", "--no-verify", "--date=" + author.Format(time.RFC3339)})
		return cmd.AddEnvVars("GIT_COMMITTER_DATE=" + committer.Format(time.RFC3339)).Run()
	}
	summary := fmt.Sprintf("Change the dates of %d commits", len(plan.preview.Lines))
	if len(plan.preview.Lines) == 1 {
		summary = "Change the date of " + plan.preview.Lines[0].ShortHash
	}
	if models.IsHeadCommit(plan.commits, plan.first) && plan.first == plan.last {
		return s.runWorkspaceMutation(ctx, OperationCommit, summary, true, func() error {
			return amend(plan.commits[plan.first].Hash())
		})
	}
	return s.runHistoryRebase(summary, func() error {
		err := s.git.Rebase.GenericAmend(plan.commits, plan.first, plan.last, func(commit *models.Commit) error {
			return amend(commit.Hash())
		})
		if err != nil && s.workingTreeState().Effective().CommandName() == "rebase" {
			// Leave the branch as it was, not stopped half way through.
			if abortErr := s.cmd.New([]string{"git", "rebase", "--abort"}).Run(); abortErr == nil {
				return fmt.Errorf("%w (nothing was changed)", err)
			}
		}
		return err
	})
}

func (s *gitSession) planCommitDates(selected []Commit, change CommitDateChange) (*commitDatePlan, error) {
	if len(selected) == 0 {
		return nil, fmt.Errorf("select commits first")
	}
	if s.sshClient != nil {
		return nil, fmt.Errorf("dates cannot be changed over SSH")
	}
	switch change.Fields {
	case DatesBoth, DatesAuthor, DatesCommitter:
	default:
		return nil, fmt.Errorf("choose which dates to change")
	}
	switch change.Mode {
	case DatesShift:
		if change.Shift == 0 {
			return nil, fmt.Errorf("the shift is zero, so nothing would change")
		}
	case DatesSet, DatesSpread:
		if change.At.IsZero() {
			return nil, fmt.Errorf("choose a date and time")
		}
		if change.Mode == DatesSpread && change.Step < 0 {
			return nil, fmt.Errorf("the step between commits cannot be negative")
		}
	default:
		return nil, fmt.Errorf("choose how to change the dates")
	}
	for _, c := range selected {
		if c.IsInternalRecoveryMetadata() {
			return nil, fmt.Errorf("%s is a recovery commit and cannot be changed", c.ShortHash)
		}
	}
	commits, first, last, err := s.headRangeOf(selected)
	if err != nil {
		return nil, err
	}
	// A merge can be redated only as the tip, where nothing is replayed over it.
	if first == last && commits[first].IsMerge() && !models.IsHeadCommit(commits, first) {
		return nil, fmt.Errorf("merge commits cannot be redated unless they are the latest commit")
	}

	hashes := make([]string, 0, last-first+1)
	for i := last; i >= first; i-- {
		hashes = append(hashes, commits[i].Hash())
	}
	old, err := s.readCommitDates(hashes)
	if err != nil {
		return nil, err
	}

	plan := &commitDatePlan{commits: commits, first: first, last: last,
		authors: map[string]time.Time{}, committers: map[string]time.Time{}}
	wantAuthor := change.Fields != DatesCommitter
	wantCommitter := change.Fields != DatesAuthor
	now := time.Now()
	newest := map[string]time.Time{}
	for n, hash := range hashes { // oldest first
		was := old[hash]
		author, committer := was.author, was.committer
		var target time.Time
		switch change.Mode {
		case DatesShift:
			if wantAuthor {
				author = author.Add(change.Shift)
			}
			if wantCommitter {
				committer = committer.Add(change.Shift)
			}
		case DatesSet:
			target = change.At
		case DatesSpread:
			target = change.At.Add(time.Duration(n) * change.Step)
		}
		if change.Mode != DatesShift {
			if wantAuthor {
				author = target
			}
			if wantCommitter {
				committer = target
			}
		}
		for _, t := range []time.Time{author, committer} {
			if t.Before(earliestCommitDate) || !t.Before(latestCommitDate) {
				return nil, fmt.Errorf("%s would get a date Git cannot keep (%s); use dates between 1970 and 2099",
					shortOf(commits, hash), t.Format("2006-01-02"))
			}
			if t.After(now.Add(5 * time.Minute)) {
				plan.preview.InFuture = true
			}
		}
		plan.authors[hash], plan.committers[hash] = author, committer
		newest[hash] = author
		line := CommitDateLine{Hash: hash, ShortHash: shortOf(commits, hash), AuthorBefore: was.author, AuthorAfter: author,
			CommitterBefore: was.committer, CommitterAfter: committer}
		for _, c := range selected {
			if c.Hash == hash {
				line.Subject = c.Subject
			}
		}
		if !line.Changed() {
			plan.preview.Unchanged++
		}
		plan.preview.Lines = append(plan.preview.Lines, line)
	}
	// Newest first, as the lists show them.
	for i, j := 0, len(plan.preview.Lines)-1; i < j; i, j = i+1, j-1 {
		plan.preview.Lines[i], plan.preview.Lines[j] = plan.preview.Lines[j], plan.preview.Lines[i]
	}

	plan.preview.OutOfOrder = datesOutOfOrder(commits, first, last, newest)
	s.describeRewrite(plan, commits[last].Hash(), last+1)
	return plan, nil
}

func shortOf(commits []*models.Commit, hash string) string {
	for _, c := range commits {
		if c.Hash() == hash {
			if len(hash) > 7 {
				return hash[:7]
			}
			return hash
		}
	}
	return hash
}

type commitDates struct{ author, committer time.Time }

// readCommitDates reads the author and committer dates of commits with the
// time zones they were written in.
func (s *gitSession) readCommitDates(hashes []string) (map[string]commitDates, error) {
	args := append([]string{"log", "--no-walk=unsorted", "--format=%H %aI %cI"}, hashes...)
	output, err := s.gitText(args...)
	if err != nil {
		return nil, fmt.Errorf("read the commit dates: %w", err)
	}
	out := map[string]commitDates{}
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 3 {
			continue
		}
		author, err1 := time.Parse(time.RFC3339, fields[1])
		committer, err2 := time.Parse(time.RFC3339, fields[2])
		if err1 != nil || err2 != nil {
			return nil, fmt.Errorf("read the date of %s", fields[0][:7])
		}
		out[fields[0]] = commitDates{author, committer}
	}
	for _, h := range hashes {
		if _, ok := out[h]; !ok {
			return nil, fmt.Errorf("read the date of %s", h[:7])
		}
	}
	return out, nil
}

// datesOutOfOrder reports whether the change leaves a commit dated before its
// first parent, where it was not before. Pairs the change does not touch are
// left alone: a history that was already out of order is not the change's doing.
func datesOutOfOrder(commits []*models.Commit, first, last int, authors map[string]time.Time) bool {
	chosen := func(hash string) bool { _, ok := authors[hash]; return ok }
	after := func(c *models.Commit) time.Time {
		if t, ok := authors[c.Hash()]; ok {
			return t
		}
		return time.Unix(c.UnixTimestamp, 0)
	}
	byHash := map[string]*models.Commit{}
	top := first - 1
	if top < 0 {
		top = 0
	}
	for i := top; i <= last+1 && i < len(commits); i++ {
		byHash[commits[i].Hash()] = commits[i]
	}
	for i := top; i <= last && i < len(commits); i++ {
		child := commits[i]
		if len(child.Parents()) == 0 {
			continue
		}
		parent, ok := byHash[child.Parents()[0]]
		if !ok || (!chosen(child.Hash()) && !chosen(parent.Hash())) {
			continue
		}
		wasBad := child.UnixTimestamp < parent.UnixTimestamp
		if after(child).Before(after(parent)) && !wasBad {
			return true
		}
	}
	return false
}

// describeRewrite fills in what rewriting from the oldest chosen commit up to
// HEAD disturbs. Every read is cheap on a repository with a commit graph; a
// failing one only leaves its warning out.
func (s *gitSession) describeRewrite(plan *commitDatePlan, oldest string, depth int) {
	notParents := oldest + "^@"
	if count, err := s.gitText("rev-list", "--count", "HEAD", "--not", notParents); err == nil {
		fmt.Sscanf(count, "%d", &plan.preview.Rewritten)
	}
	if plan.preview.Rewritten == 0 {
		plan.preview.Rewritten = depth
	}
	lines := func(args ...string) []string {
		out, err := s.gitText(args...)
		if err != nil || out == "" {
			return nil
		}
		return strings.Split(out, "\n")
	}
	for _, ref := range lines("for-each-ref", "--contains="+oldest, "--format=%(refname:short)", "refs/remotes") {
		if !strings.HasSuffix(ref, "/HEAD") && ref != "" {
			plan.preview.RemoteBranches = append(plan.preview.RemoteBranches, ref)
		}
	}
	current := ""
	if branch, err := s.currentBranch(); err == nil && branch != nil {
		current = branch.Name
	}
	for _, ref := range lines("for-each-ref", "--contains="+oldest, "--format=%(refname:short)", "refs/heads") {
		if ref != "" && ref != current {
			plan.preview.OtherBranches = append(plan.preview.OtherBranches, ref)
		}
	}
	plan.preview.Tags = len(lines("for-each-ref", "--contains="+oldest, "--format=%(refname)", "refs/tags"))
	if plan.preview.Rewritten > 2000 {
		plan.preview.SignaturesUnchecked = plan.preview.Rewritten
		return
	}
	for _, status := range lines("log", "--format=%G?", "HEAD", "--not", notParents) {
		if status != "N" && status != "" {
			plan.preview.Signed++
		}
	}
}
