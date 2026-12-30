package repository

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jesseduffield/lazygit/pkg/commands/models"

	"github.com/FleetingEcho/lazygitGo/internal/hooks"
)

// PushHookRequest says which facts the enabled hooks need beyond the commits.
type PushHookRequest struct {
	// Branch is the local branch to check, "" for the one checked out.
	Branch            string
	Force, FollowTags bool
	Behind, Diff      bool
	// Body asks for each commit's message after the subject; Paths for the
	// files the push changes.
	Body, Paths bool
	// Sizes asks for the size of each of those files.
	Sizes bool
	// History asks for the lines each commit adds, HistoryPaths for the files
	// each one adds or changes, even when a later commit takes them away.
	History, HistoryPaths bool
	// Remote and Target, when both are set, are where the push goes, as Git
	// says in its own pre-push hook. Without them they come from the branch's
	// settings, which is where the app's own push sends it.
	Remote, Target string
	// Head is the commit being sent when it is not named by a local branch, as
	// in "git push origin HEAD". Branch is then only what the hooks are scoped
	// by, and Target says where it goes.
	Head string
}

// PushHookSession reads the facts a push is judged by, for the app's own
// pre-push hooks. It is lighter than PushReview: one log of the outgoing
// commits and nothing per file, and the rest only when a hook asks.
type PushHookSession interface {
	PushHookFacts(context.Context, PushHookRequest) (hooks.Facts, error)
}

var (
	// PushHookCommitLimit is the most outgoing commits a hook reads; the push's
	// whole count is still known.
	PushHookCommitLimit = 2000
	// PushHookDiffBytes is the most added text one check reads. The read stops
	// there and says so, and the hooks then ask instead of passing.
	PushHookDiffBytes = 32 << 20
)

const pushHookFormat = "--format=%x01%H%x00%P%x00%an%x00%ae%x00%cn%x00%ce%x00%s%x00" +
	"%(trailers:key=Co-authored-by,valueonly,unfold,separator=%x1f)%x00"

// pushHookBodyFormat adds the message body, which only some hooks read.
const pushHookBodyFormat = pushHookFormat + "%b%x00"

func (s *gitSession) PushHookFacts(ctx context.Context, req PushHookRequest) (hooks.Facts, error) {
	var f hooks.Facts
	if err := ctx.Err(); err != nil {
		return f, err
	}
	var branch *models.Branch
	var err error
	if req.Head != "" {
		branch = &models.Branch{Name: req.Branch}
	} else if branch, err = s.hookBranch(req.Branch); err != nil {
		return f, err
	}
	to := pushDestination{remote: req.Remote, target: req.Target}
	if req.Head == "" && (req.Remote == "" || req.Target == "") {
		if to, err = s.pushDestinationOf(branch.Name, branch.PushRemote, branch.PushBranch, branch.UpstreamRemote); err != nil {
			return f, err
		}
	}
	f.Branch, f.Remote, f.Target = branch.Name, to.remote, to.target
	f.Force, f.FollowTags = req.Force, req.FollowTags
	tip := "refs/heads/" + branch.Name
	if req.Head != "" {
		tip = req.Head
	}
	if f.Head, err = s.gitText("rev-parse", "--verify", tip); err != nil {
		return f, errors.New("the branch has no commits yet")
	}
	f.RemoteHead, _ = s.gitText("rev-parse", "--verify", "--quiet", "refs/remotes/"+f.Remote+"/"+f.Target)
	f.NewBranch = f.RemoteHead == ""
	outgoing := []string{f.Head, "^" + f.RemoteHead}
	if f.NewBranch {
		outgoing = []string{f.Head, "--not", "--remotes=" + f.Remote}
	} else if main := s.remoteDefaultRef(f.Remote); main != "" && main != "refs/remotes/"+f.Remote+"/"+f.Target {
		// Bringing the main branch in does not make its commits this push's.
		outgoing = append(outgoing, "^"+main)
	}
	// Who Git would commit as. A missing identity leaves it empty, which the
	// checks that compare against it take as nothing to compare.
	if ident, err := s.gitText("var", "GIT_AUTHOR_IDENT"); err == nil {
		f.User = parseIdent(ident)
	}

	format := pushHookFormat
	if req.Body {
		format = pushHookBodyFormat
	}
	args := append([]string{"git", "log", "--max-count=" + strconv.Itoa(PushHookCommitLimit), "--no-show-signature",
		"--topo-order", format}, outgoing...)
	command, err := s.commandContext(ctx, append(args, "--"))
	if err != nil {
		return f, err
	}
	output, err := s.runWithOutputContext(ctx, command.DontLog())
	if err != nil {
		return f, fmt.Errorf("read the outgoing commits: %w", err)
	}
	f.Commits = parsePushHookLog(output)
	f.Total = len(f.Commits)
	if f.Total >= PushHookCommitLimit {
		count, err := s.gitText(append(append([]string{"rev-list", "--count"}, outgoing...), "--")...)
		if err == nil {
			f.Total, _ = strconv.Atoi(count)
		}
	}
	if err := ctx.Err(); err != nil {
		return f, err
	}
	if req.Behind && !f.NewBranch {
		if count, err := s.gitText("rev-list", "--count", f.Head+".."+f.RemoteHead, "--"); err == nil {
			f.Behind, _ = strconv.Atoi(count)
		}
	}
	if (req.Diff || req.Paths) && f.Total > 0 {
		revs, err := s.hookDiffRevs(f.Head, outgoing)
		if err != nil {
			return f, err
		}
		if req.Diff {
			if f.Added, f.AddedTruncated, err = s.addedLines(ctx, revs...); err != nil {
				return f, err
			}
		}
		if req.Paths {
			if f.Paths, err = s.hookPaths(ctx, revs...); err != nil {
				return f, err
			}
			if req.Sizes {
				f.Sizes = s.hookSizes(ctx, f.Head, f.Paths)
			}
		}
	}
	if (req.History || req.HistoryPaths) && f.Total > 0 {
		// What a branch of the remote already has is not new to it, as after a
		// merge of the main branch.
		revs := []string{f.Head}
		if f.RemoteHead != "" {
			revs = append(revs, "^"+f.RemoteHead)
		}
		revs = append(revs, "--not", "--remotes="+f.Remote)
		if req.History {
			if f.History, f.HistoryTruncated, err = s.historyLines(ctx, revs...); err != nil {
				return f, err
			}
		}
		if req.HistoryPaths {
			if f.HistoryPaths, err = s.historyPaths(ctx, revs...); err != nil {
				return f, err
			}
		}
	}
	return f, ctx.Err()
}

// hookBranch is the branch named, or the one checked out.
func (s *gitSession) hookBranch(name string) (*models.Branch, error) {
	if name == "" {
		branch, err := s.currentBranch()
		if err != nil {
			return nil, err
		}
		if branch.DetachedHead {
			return nil, errors.New("no branch is checked out")
		}
		return branch, nil
	}
	branches, err := s.localBranches()
	if err != nil {
		return nil, err
	}
	for _, branch := range branches {
		if branch.Name == name && !branch.DetachedHead {
			return branch, nil
		}
	}
	return nil, fmt.Errorf("no branch named %s", name)
}

// remoteDefaultRef is the tracking ref of the remote's main branch, "" when it
// is not known.
func (s *gitSession) remoteDefaultRef(remote string) string {
	prefix := "refs/remotes/" + remote + "/"
	if ref, err := s.gitText("symbolic-ref", "--quiet", prefix+"HEAD"); err == nil && ref != "" {
		if _, err := s.gitText("rev-parse", "--verify", "--quiet", ref); err == nil {
			return ref
		}
	}
	for _, name := range []string{"main", "master"} {
		if _, err := s.gitText("rev-parse", "--verify", "--quiet", prefix+name); err == nil {
			return prefix + name
		}
	}
	return ""
}

// hookDiffRevs are the revisions git diff compares to show what the outgoing
// commits come to: where they start, and head. When they start from several
// places, as after a merge of the main branch, head comes first and git shows
// only what is new to every one of them.
func (s *gitSession) hookDiffRevs(head string, outgoing []string) ([]string, error) {
	output, err := s.gitText(append(append([]string{"rev-list", "--boundary"}, outgoing...), "--")...)
	if err != nil {
		return nil, fmt.Errorf("read where the outgoing commits start: %w", err)
	}
	var starts []string
	for line := range strings.Lines(output) {
		if hash, ok := strings.CutPrefix(strings.TrimSpace(line), "-"); ok {
			starts = append(starts, hash)
		}
	}
	if len(starts) > 1 {
		// Those that lie behind another add nothing.
		tips, err := s.gitText(append([]string{"merge-base", "--independent"}, starts[:min(len(starts), 500)]...)...)
		if err != nil {
			return nil, fmt.Errorf("read where the outgoing commits start: %w", err)
		}
		starts = strings.Fields(tips)
	}
	switch len(starts) {
	case 0:
		return []string{emptyTreeHash, head}, nil
	case 1:
		return []string{starts[0], head}, nil
	}
	return append([]string{head}, starts...), nil
}

// parsePushHookLog reads the log of pushHookFormat.
func parsePushHookLog(output string) []hooks.Commit {
	var commits []hooks.Commit
	for record := range strings.SplitSeq(output, "\x01") {
		fields := strings.Split(record, "\x00")
		if len(fields) < 8 || strings.TrimSpace(fields[0]) == "" {
			continue
		}
		hash := strings.TrimSpace(fields[0])
		commit := hooks.Commit{
			Hash: hash, Parents: len(strings.Fields(fields[1])), Subject: fields[6],
			Author:    hooks.Person{Name: fields[2], Email: fields[3]},
			Committer: hooks.Person{Name: fields[4], Email: fields[5]},
		}
		if len(fields) > 8 {
			commit.Body = strings.TrimSpace(fields[8])
		}
		for co := range strings.SplitSeq(fields[7], "\x1f") {
			if person, ok := parsePerson(co); ok {
				commit.CoAuthors = append(commit.CoAuthors, person)
			}
		}
		commits = append(commits, commit)
	}
	return commits
}

// parsePerson reads "Name <email>", the form of a Co-authored-by trailer.
func parsePerson(text string) (hooks.Person, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return hooks.Person{}, false
	}
	open := strings.LastIndex(text, "<")
	close := strings.LastIndex(text, ">")
	if open < 0 || close < open {
		return hooks.Person{Name: text}, true
	}
	return hooks.Person{Name: strings.TrimSpace(text[:open]), Email: strings.TrimSpace(text[open+1 : close])}, true
}

// parseIdent reads the output of git var GIT_AUTHOR_IDENT: Name <email> time zone.
func parseIdent(text string) hooks.Person {
	end := strings.LastIndex(text, ">")
	if end < 0 {
		return hooks.Person{}
	}
	person, _ := parsePerson(text[:end+1])
	return person
}

// CommitHookRequest is what the hooks that run before a commit need.
type CommitHookRequest struct {
	// Subject is the first line of the message being committed.
	Subject string
	// Body is the rest of the message, for the trailers and rules over it.
	Body string
	// Diff asks for the staged changes' added lines, for a secrets check;
	// Paths for the files they change.
	Diff, Paths bool
	// Sizes asks for the size of each of those files.
	Sizes bool
	// History and HistoryPaths are asked for as in PushHookRequest. A commit
	// being made has one step of history: the staged changes.
	History, HistoryPaths bool
}

// CommitHookSession reads the facts a commit is judged by, for the app's own
// pre-commit hooks: the branch, who commits, the message and, when a hook asks,
// the lines the staged changes add.
type CommitHookSession interface {
	CommitHookFacts(context.Context, CommitHookRequest) (hooks.Facts, error)
}

func (s *gitSession) CommitHookFacts(ctx context.Context, req CommitHookRequest) (hooks.Facts, error) {
	f := hooks.Facts{Event: hooks.EventPreCommit}
	if err := ctx.Err(); err != nil {
		return f, err
	}
	// A detached HEAD has no branch; the checks that name one then find none.
	if branch, err := s.hookBranch(""); err == nil {
		f.Branch, f.Target = branch.Name, branch.Name
	}
	if ident, err := s.gitText("var", "GIT_AUTHOR_IDENT"); err == nil {
		f.User = parseIdent(ident)
	}
	f.Commits = []hooks.Commit{{Subject: req.Subject, Body: req.Body, Author: f.User, Committer: f.User,
		CoAuthors: hooks.CoAuthorsOf(req.Body)}}
	f.Total = 1
	var err error
	if req.Diff || req.History {
		if f.Added, f.AddedTruncated, err = s.addedLines(ctx, "--cached"); err != nil {
			return f, err
		}
		f.History, f.HistoryTruncated = f.Added, f.AddedTruncated
	}
	if req.HistoryPaths {
		if f.HistoryPaths, err = s.hookPaths(ctx, "--diff-filter=AMT", "--cached"); err != nil {
			return f, err
		}
	}
	if req.Paths {
		if f.Paths, err = s.hookPaths(ctx, "--cached"); err != nil {
			return f, err
		}
		if req.Sizes {
			if tree, err := s.gitText("write-tree"); err == nil && tree != "" {
				f.Sizes = s.hookSizes(ctx, tree, f.Paths)
			}
		}
	}
	return f, ctx.Err()
}

// wholeTreeSizesAbove is how many files make one listing of the tree cheaper
// than asking for them in batches.
const wholeTreeSizesAbove = 400

// hookSizes reads the size in bytes of each path as the tree of rev holds it.
// A path the tree lacks, as a deleted file, has none.
func (s *gitSession) hookSizes(ctx context.Context, rev string, paths []string) map[string]int64 {
	sizes := make(map[string]int64, len(paths))
	// Many files: one listing of the whole tree beats a git process for each
	// few hundred of them, and it is the only way that stays fast at 100,000.
	if len(paths) > wholeTreeSizesAbove {
		want := make(map[string]struct{}, len(paths))
		for _, p := range paths {
			want[p] = struct{}{}
		}
		command, err := s.commandContext(ctx, []string{"git", "ls-tree", "-r", "-l", "-z", rev})
		if err != nil {
			return sizes
		}
		output, err := s.runWithOutputContext(ctx, command.DontLog())
		if err != nil {
			return sizes
		}
		for entry := range strings.SplitSeq(output, "\x00") {
			meta, path, ok := strings.Cut(entry, "\t")
			if !ok {
				continue
			}
			if _, ok := want[path]; !ok {
				continue
			}
			if fields := strings.Fields(meta); len(fields) >= 4 {
				if n, err := strconv.ParseInt(fields[3], 10, 64); err == nil {
					sizes[path] = n
				}
			}
		}
		return sizes
	}
	const chunk = 200
	for start := 0; start < len(paths) && ctx.Err() == nil; start += chunk {
		batch := paths[start:min(start+chunk, len(paths))]
		args := []string{"git", "ls-tree", "-r", "-l", "-z", rev, "--"}
		for _, p := range batch {
			args = append(args, ":(literal)"+p)
		}
		command, err := s.commandContext(ctx, args)
		if err != nil {
			return sizes
		}
		output, err := s.runWithOutputContext(ctx, command.DontLog())
		if err != nil {
			return sizes
		}
		for entry := range strings.SplitSeq(output, "\x00") {
			meta, path, ok := strings.Cut(entry, "\t")
			if !ok {
				continue
			}
			fields := strings.Fields(meta)
			if len(fields) < 4 {
				continue
			}
			if n, err := strconv.ParseInt(fields[3], 10, 64); err == nil {
				sizes[path] = n
			}
		}
	}
	return sizes
}

// hookPaths lists the files git diff reports for revs, deletions included.
func (s *gitSession) hookPaths(ctx context.Context, revs ...string) ([]string, error) {
	args := append([]string{"git", "diff", "--name-only", "-z", "--no-renames", "--no-ext-diff"}, revs...)
	return s.pathsOf(ctx, append(args, "--"))
}

// BranchHookSession reads the facts of deleting a local branch for the app's
// own pre-delete-branch hooks.
type BranchHookSession interface {
	BranchHookFacts(context.Context, string) (hooks.Facts, error)
}

func (s *gitSession) BranchHookFacts(ctx context.Context, name string) (hooks.Facts, error) {
	f := hooks.Facts{Event: hooks.EventPreDeleteBranch, Branch: name, Target: name}
	if err := ctx.Err(); err != nil {
		return f, err
	}
	if ident, err := s.gitText("var", "GIT_AUTHOR_IDENT"); err == nil {
		f.User = parseIdent(ident)
	}
	// The commits on the branch that no remote has: what a deletion would lose
	// for good unless another branch holds them.
	if count, err := s.gitText("rev-list", "--count", "refs/heads/"+name, "--not", "--remotes", "--"); err == nil {
		f.Unpublished, _ = strconv.Atoi(count)
	}
	f.Total = f.Unpublished
	return f, ctx.Err()
}
