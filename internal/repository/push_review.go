package repository

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// PushReview is what pushing the checked-out branch would send, read before
// the push so it can be looked over.
type PushReview struct {
	Branch, Remote, Target string
	// Head is the commit that would be pushed. RemoteHead is the commit the
	// remote-tracking ref is at, "" when the branch is not on the remote yet.
	Head, RemoteHead string
	NewBranch        bool
	// CanPull says the branch pulls from where it pushes to.
	CanPull bool
	// DiffBase is what all the outgoing commits together change from.
	DiffBase string

	// Commits are the outgoing ones, newest first; Total counts those left out.
	Commits []PushCommit
	Total   int
	// Behind are the remote's commits this branch does not have.
	Behind      []PushCommit
	BehindTotal int

	// Files are the files of every listed commit, one entry each, in path order.
	Files          []PushFile
	FilesTruncated bool

	LargeFiles []PushLargeFile
	// Submodules moved to a commit that no remote of theirs has.
	Submodules []string
	// Stack are the branches below this one that are pushed first.
	Stack []string
	// OtherAuthors are addresses other than the configured one in the commits.
	OtherAuthors []string
}

// PushCommit is a commit with the files it changes.
type PushCommit struct {
	Commit
	Files []CommitFile
	// Rewritten marks a remote commit whose change is among the outgoing ones
	// under another hash, as after a rebase or an amend.
	Rewritten bool
	// CoAuthors are the Co-authored-by identities, as written.
	CoAuthors []string
}

// splitCoAuthors reads the trailer values of one commit, which are separated
// by 0x1f.
func splitCoAuthors(text string) []string {
	var all []string
	for value := range strings.SplitSeq(text, "\x1f") {
		if value = strings.TrimSpace(value); value != "" {
			all = append(all, value)
		}
	}
	return all
}

// PushFile is a file as the outgoing commits change it, taken together.
type PushFile struct {
	CommitFile
	// Commits counts the commits that change it.
	Commits int
	// First and Last are the oldest and newest of them.
	First, Last string
	// AddedThenRemoved marks a file that no diff of the whole push shows,
	// though its contents are still published with the commit that added it.
	AddedThenRemoved bool
}

// PushLargeFile is a file a hosting service may refuse for its size.
type PushLargeFile struct {
	Path string
	Size int64
}

// PushOptions are the choices made when pushing a reviewed branch.
type PushOptions struct {
	// Force replaces the remote branch, only if it is still at RemoteHead.
	Force      bool
	FollowTags bool
}

// ErrPushReviewStale says the branch moved after it was reviewed.
var ErrPushReviewStale = errors.New("push: the branch changed since it was reviewed; review it again")

// PushReviewSession reads what a push would send and pushes exactly that.
type PushReviewSession interface {
	PushReview(context.Context) (PushReview, error)
	PushReviewed(context.Context, PushReview, PushOptions) error
	// FetchForPush brings the remote branch's tracking ref up to date without
	// ever stopping to ask for a password.
	FetchForPush(context.Context, PushReview) error
}

var (
	// PushReviewCommitLimit is the most outgoing commits read with their files.
	PushReviewCommitLimit = 1000
	pushReviewFileLimit   = 20000
	pushLargeFileBytes    = int64(50 << 20)
)

const (
	pushBehindLimit = 200
	emptyTreeHash   = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"
	pushLogFormat   = "--format=%x01%H%x00%P%x00%an%x00%ae%x00%at%x00%s%x00%(trailers:key=Co-authored-by,valueonly,unfold,separator=%x1f)%x00"
)

type pushDestination struct {
	remote, target string
	setUpstream    bool
}

// pushDestinationOf is where pushing a branch with these settings goes.
func (s *gitSession) pushDestinationOf(name, pushRemote, pushBranch, upstreamRemote string) (pushDestination, error) {
	d := pushDestination{remote: pushRemote, target: pushBranch}
	if d.remote == "" {
		d.remote = upstreamRemote
		if d.remote == "" {
			remotes := s.git.Loaders.RemoteLoader.GetRemotes()
			if len(remotes) == 0 {
				return d, fmt.Errorf("push: repository has no remotes")
			}
			d.remote = remotes[0].Name
		}
		d.target, d.setUpstream = name, true
	}
	if d.target == "" {
		d.target = name
	}
	return d, nil
}

func (s *gitSession) PushReview(ctx context.Context) (PushReview, error) {
	var r PushReview
	if err := ctx.Err(); err != nil {
		return r, err
	}
	branch, err := s.currentBranch()
	if err != nil {
		return r, err
	}
	if branch.DetachedHead {
		return r, errors.New("push: no branch is checked out")
	}
	to, err := s.pushDestinationOf(branch.Name, branch.PushRemote, branch.PushBranch, branch.UpstreamRemote)
	if err != nil {
		return r, err
	}
	r.Branch, r.Remote, r.Target = branch.Name, to.remote, to.target
	r.CanPull = branch.UpstreamRemote == to.remote && branch.UpstreamBranch == to.target
	if r.Head, err = s.gitText("rev-parse", "--verify", "HEAD"); err != nil {
		return r, errors.New("push: the branch has no commits yet")
	}
	// A missing tracking ref is a branch the remote does not have yet.
	r.RemoteHead, _ = s.gitText("rev-parse", "--verify", "--quiet", "refs/remotes/"+r.Remote+"/"+r.Target)
	r.NewBranch = r.RemoteHead == ""
	outgoing := []string{r.Head, "^" + r.RemoteHead}
	if r.NewBranch {
		outgoing = []string{r.Head, "--not", "--remotes=" + r.Remote}
	}
	count, err := s.gitText(append(append([]string{"rev-list", "--count"}, outgoing...), "--")...)
	if err != nil {
		return r, fmt.Errorf("push: count the outgoing commits: %w", err)
	}
	r.Total, _ = strconv.Atoi(count)
	var blobs map[string]string
	if r.Total > 0 {
		args := []string{"git", "log", "--max-count=" + strconv.Itoa(PushReviewCommitLimit), "--topo-order",
			"--diff-merges=dense-combined", "--raw", "--no-abbrev", "-z", "-M", pushLogFormat}
		output, _, err := s.cmd.New(append(append(args, outgoing...), "--")).DontLog().RunWithOutputs()
		if err != nil {
			return r, fmt.Errorf("push: read the outgoing commits: %w", err)
		}
		var submodules map[string]string
		r.Commits, blobs, submodules = parsePushLog(output)
		r.Files, r.FilesTruncated = pushFiles(r.Commits, pushReviewFileLimit)
		r.Submodules = s.unpushedSubmodules(submodules)
		r.LargeFiles = s.largeFiles(blobs)
		r.DiffBase = s.pushDiffBase(r)
	}
	if err := ctx.Err(); err != nil {
		return r, err
	}
	if !r.NewBranch {
		s.readBehind(&r)
	}
	// Both are extras: the push is reviewable without them.
	r.Stack, _ = s.StackedBranches(ctx)
	r.OtherAuthors, _ = s.UnpushedForeignAuthors(ctx)
	return r, ctx.Err()
}

func (s *gitSession) pushDiffBase(r PushReview) string {
	if r.RemoteHead != "" {
		if base, err := s.gitText("merge-base", r.RemoteHead, r.Head); err == nil && base != "" {
			return base
		}
	}
	if n := len(r.Commits); n > 0 && len(r.Commits[n-1].Parents) > 0 {
		return r.Commits[n-1].Parents[0]
	}
	return emptyTreeHash
}

// readBehind lists the remote's commits the branch lacks, and marks those
// whose change the branch holds under another hash.
func (s *gitSession) readBehind(r *PushReview) {
	count, err := s.gitText("rev-list", "--count", r.RemoteHead, "^"+r.Head, "--")
	if err != nil {
		return
	}
	if r.BehindTotal, _ = strconv.Atoi(count); r.BehindTotal == 0 {
		return
	}
	output, _, err := s.cmd.New([]string{"git", "log", "--max-count=" + strconv.Itoa(pushBehindLimit), "--topo-order",
		"-z", pushLogFormat, r.RemoteHead, "^" + r.Head, "--"}).DontLog().RunWithOutputs()
	if err != nil {
		return
	}
	r.Behind, _, _ = parsePushLog(output)
	// "=" marks a commit with an equivalent patch on the other side.
	marks, err := s.gitText("log", "--right-only", "--cherry-mark", "--format=%m%H", "--max-count="+strconv.Itoa(pushBehindLimit),
		r.Head+"..."+r.RemoteHead, "--")
	if err != nil {
		return
	}
	for line := range strings.SplitSeq(marks, "\n") {
		if hash, same := strings.CutPrefix(line, "="); same {
			for i := range r.Behind {
				if r.Behind[i].Hash == hash {
					r.Behind[i].Rewritten = true
				}
			}
		}
	}
}

// parsePushLog reads "git log --raw -z" with pushLogFormat. It also returns
// the blobs the commits introduce and the commits submodules move to, by path.
func parsePushLog(output string) (commits []PushCommit, blobs, submodules map[string]string) {
	blobs, submodules = map[string]string{}, map[string]string{}
	tokens := strings.Split(output, "\x00")
	for i := 0; i < len(tokens); i++ {
		token := strings.TrimLeft(tokens[i], "\n")
		if hash, ok := strings.CutPrefix(token, "\x01"); ok {
			if i+6 >= len(tokens) {
				break
			}
			when, _ := strconv.ParseInt(tokens[i+4], 10, 64)
			commits = append(commits, PushCommit{Commit: Commit{Hash: hash, ShortHash: hash[:min(len(hash), 7)],
				Parents: strings.Fields(tokens[i+1]), AuthorName: unsetJJAuthor(tokens[i+2]), AuthorEmail: unsetJJAuthor(tokens[i+3]),
				UnixTimestamp: when, Subject: tokens[i+5]}, CoAuthors: splitCoAuthors(tokens[i+6])})
			i += 6
			continue
		}
		parents := len(token) - len(strings.TrimLeft(token, ":"))
		if parents == 0 || len(commits) == 0 || i+1 >= len(tokens) {
			continue
		}
		// parents+1 modes, parents+1 object names, then the status letters.
		fields := strings.Fields(token[parents:])
		if len(fields) != 2*parents+3 {
			continue
		}
		mode, object, status := fields[parents], fields[2*parents+1], fields[len(fields)-1]
		i++
		file := CommitFile{Path: tokens[i], Status: status[:1], LinesSkipped: true}
		if parents == 1 && (status[0] == 'R' || status[0] == 'C') && i+1 < len(tokens) {
			i++
			file.PreviousPath, file.Path = file.Path, tokens[i]
		}
		commit := &commits[len(commits)-1]
		commit.Files = append(commit.Files, file)
		switch {
		case file.Status == "D":
		case mode == "160000":
			// The newest commit is read first and is the one that counts.
			if _, known := submodules[file.Path]; !known {
				submodules[file.Path] = object
			}
		default:
			blobs[object] = file.Path
		}
	}
	return commits, blobs, submodules
}

// pushFiles gathers the files of commits, which are newest first.
func pushFiles(commits []PushCommit, limit int) (files []PushFile, truncated bool) {
	at := map[string]int{}
	// The oldest status says whether the push brings the file into being.
	for i := len(commits) - 1; i >= 0; i-- {
		commit := commits[i]
		for _, change := range commit.Files {
			index, known := at[change.Path]
			if !known && change.PreviousPath != "" {
				// A file renamed within the push stays one entry.
				if index, known = at[change.PreviousPath]; known {
					delete(at, change.PreviousPath)
					at[change.Path] = index
				}
			}
			if !known {
				if len(files) >= limit {
					truncated = true
					continue
				}
				at[change.Path] = len(files)
				files = append(files, PushFile{CommitFile: change, Commits: 1, First: commit.Hash, Last: commit.Hash})
				continue
			}
			file := &files[index]
			file.Commits++
			file.Last = commit.Hash
			added := file.Status == "A"
			file.Path = change.Path
			switch {
			case change.Status == "D" && added:
				file.AddedThenRemoved, file.Status = true, "D"
			case file.AddedThenRemoved:
				// It came back.
				file.AddedThenRemoved, file.Status = false, "A"
			case added:
			default:
				file.Status = change.Status
			}
		}
	}
	slices.SortFunc(files, func(a, b PushFile) int { return strings.Compare(a.Path, b.Path) })
	return files, truncated
}

// largeFiles are the introduced blobs over the size hosting services warn at.
func (s *gitSession) largeFiles(blobs map[string]string) []PushLargeFile {
	if len(blobs) == 0 {
		return nil
	}
	var input strings.Builder
	for object := range blobs {
		input.WriteString(object + "\n")
	}
	output, _, err := s.cmd.New([]string{"git", "cat-file", "--batch-check=%(objectname) %(objectsize)"}).
		SetStdin(input.String()).DontLog().RunWithOutputs()
	if err != nil {
		return nil
	}
	var large []PushLargeFile
	for line := range strings.SplitSeq(output, "\n") {
		object, size, _ := strings.Cut(line, " ")
		if n, err := strconv.ParseInt(size, 10, 64); err == nil && n > pushLargeFileBytes {
			large = append(large, PushLargeFile{Path: blobs[object], Size: n})
		}
	}
	slices.SortFunc(large, func(a, b PushLargeFile) int { return strings.Compare(a.Path, b.Path) })
	return large
}

// unpushedSubmodules are those moved to a commit none of their remote
// branches holds. One that is not checked out cannot be told.
func (s *gitSession) unpushedSubmodules(moved map[string]string) []string {
	if s.sshClient != nil {
		return nil
	}
	var missing []string
	for path, commit := range moved {
		out, _, err := s.cmd.New([]string{"git", "-C", s.joinPath(s.git.RepoPaths.WorktreePath(), path),
			"branch", "--remotes", "--contains", commit}).DontLog().RunWithOutputs()
		if err == nil && strings.TrimSpace(out) == "" {
			missing = append(missing, path)
		}
	}
	slices.Sort(missing)
	return missing
}

func (s *gitSession) FetchForPush(ctx context.Context, r PushReview) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	err := s.cmd.New([]string{"git", "fetch", "--no-tags", r.Remote, "refs/heads/" + r.Target}).
		AddEnvVars("GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never").DontLog().Run()
	if err != nil {
		return fmt.Errorf("fetch %s: %w", r.Remote, safeNetworkError(err, false))
	}
	return nil
}

func (s *gitSession) PushReviewed(ctx context.Context, r PushReview, options PushOptions) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	branch, err := s.currentBranch()
	if err != nil {
		return err
	}
	head, err := s.gitText("rev-parse", "--verify", "HEAD")
	if err != nil || branch.Name != r.Branch || head != r.Head {
		return ErrPushReviewStale
	}
	if len(r.Stack) > 0 {
		if err := s.PushStack(ctx, r.Stack); err != nil {
			return err
		}
	}
	if options.Force {
		// The lease names the commit that was looked at: a plain lease follows
		// the tracking ref, which any fetch moves.
		err = s.pushBranchRef(ctx, branch, true, options.FollowTags, "refs/heads/"+r.Target+":"+r.RemoteHead)
	} else {
		err = s.pushBranchRef(ctx, branch, false, options.FollowTags)
	}
	if err != nil && len(r.Stack) > 0 {
		return &StackPushError{Branch: branch.Name, Pushed: r.Stack, Err: err}
	}
	return err
}

// DiffCount is how many lines and files a set of changes touches.
type DiffCount struct {
	Added, Removed, Files int
}

// PushDiffSession counts the lines of the outgoing and the incoming changes.
// It is its own read, started after the review is shown, because a diff over a
// long history can take a while and nothing waits for it.
type PushDiffSession interface {
	PushDiffCounts(context.Context, PushReview) (outgoing, incoming DiffCount, err error)
}

// PushDiffCounts reads git's --shortstat from the point the branches parted:
// to the branch's head for what a push sends, to the remote's for what a pull
// brings.
func (s *gitSession) PushDiffCounts(ctx context.Context, r PushReview) (outgoing, incoming DiffCount, err error) {
	count := func(head string) (DiffCount, error) {
		if head == "" || r.DiffBase == "" {
			return DiffCount{}, nil
		}
		command, err := s.commandContext(ctx, []string{"git", "diff", "--shortstat", "--no-renames", "--no-ext-diff", r.DiffBase, head, "--"})
		if err != nil {
			return DiffCount{}, err
		}
		output, err := s.runWithOutputContext(ctx, command.DontLog())
		if err != nil {
			return DiffCount{}, err
		}
		return parseShortstat(output), nil
	}
	if r.Total > 0 {
		if outgoing, err = count(r.Head); err != nil {
			return
		}
	}
	if r.BehindTotal > 0 {
		incoming, err = count(r.RemoteHead)
	}
	return
}

// parseShortstat reads " 3 files changed, 10 insertions(+), 2 deletions(-)".
func parseShortstat(text string) DiffCount {
	var d DiffCount
	fields := strings.Fields(text)
	for i := 1; i < len(fields); i++ {
		n, err := strconv.Atoi(fields[i-1])
		if err != nil {
			continue
		}
		switch {
		case strings.HasPrefix(fields[i], "file"):
			d.Files = n
		case strings.HasPrefix(fields[i], "insertion"):
			d.Added = n
		case strings.HasPrefix(fields[i], "deletion"):
			d.Removed = n
		}
	}
	return d
}
