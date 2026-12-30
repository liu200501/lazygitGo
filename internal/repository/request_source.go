package repository

import (
	"context"
	"fmt"
	"path"
	"strconv"
	"strings"
)

// RequestBranch is the branch a pull or merge request is opened from.
type RequestBranch struct {
	// Local is a branch of this repository. Remote is then where to push it, and
	// empty for where Git would. Without it, Remote and Branch name a branch as
	// the server had it when it was last fetched.
	Local, Remote, Branch string
}

// RequestSource is what a request of a branch would be made of, as far as it is
// known here.
type RequestSource struct {
	// Remote and RemoteBranch are where pushing the branch goes.
	Remote, RemoteBranch string
	// Head is its last commit, Pushed the last one the remote has; empty where
	// the branch is not there yet.
	Head, Pushed string
	// Ahead counts the commits the remote lacks, Behind those it alone has.
	Ahead, Behind int

	// Compared says the target is known here, so that the rest counts.
	Compared bool
	// Unrelated says source and target have no commit in common.
	Unrelated bool
	// Commits are what the request brings, newest first. Total counts those
	// left out too.
	Commits []RequestCommit
	Total   int
	// Files, Added and Removed measure what they change together.
	Files, Added, Removed int
}

// RequestCommit is a commit with its whole message.
type RequestCommit struct {
	Hash, Author, Subject, Body string
	Time                        int64
}

// RequestSourceSession reads what opening a request starts from. It asks no
// server.
type RequestSourceSession interface {
	// RequestSource reads branch against target, a full ref such as
	// refs/remotes/origin/main; empty for no comparison.
	RequestSource(ctx context.Context, branch RequestBranch, target string) (RequestSource, error)
	// TemplateFiles lists the files directly in folders of revision, and in the
	// folders among them whose name says that they hold templates.
	TemplateFiles(ctx context.Context, revision string, folders []string) ([]string, error)
	// FileText reads a text file of a revision.
	FileText(ctx context.Context, revision, path string) (string, error)
	// PushRequestBranch pushes a local branch to remote, or where Git would push
	// it when that is empty. A branch that goes to another remote than its own
	// follows that one from then on.
	PushRequestBranch(ctx context.Context, branch, remote string) error
}

// RequestCommitLimit is the most commits RequestSource lists.
const RequestCommitLimit = 250

func (s *gitSession) RequestSource(ctx context.Context, branch RequestBranch, target string) (RequestSource, error) {
	source := RequestSource{Remote: branch.Remote, RemoteBranch: branch.Branch}
	if err := ctx.Err(); err != nil {
		return source, err
	}
	git := func(args ...string) (string, error) {
		output, err := s.historyChangeGit(ctx, "", args...)
		return strings.TrimSpace(output), err
	}
	commit := func(ref string) string {
		hash, err := git("rev-parse", "--verify", "--quiet", ref+"^{commit}")
		if err != nil {
			return ""
		}
		return hash
	}
	if branch.Local != "" {
		local, err := s.localBranch(branch.Local)
		if err != nil {
			return source, err
		}
		to, err := s.pushDestinationOf(local.Name, local.PushRemote, local.PushBranch, local.UpstreamRemote)
		if err != nil {
			return source, err
		}
		if branch.Remote != "" && branch.Remote != to.remote {
			to = pushDestination{remote: branch.Remote, target: local.Name}
		}
		source.Remote, source.RemoteBranch = to.remote, to.target
		if source.Head = commit("refs/heads/" + branch.Local); source.Head == "" {
			return source, fmt.Errorf("the branch %s has no commits yet", branch.Local)
		}
	}
	if source.Pushed = commit("refs/remotes/" + source.Remote + "/" + source.RemoteBranch); branch.Local == "" {
		if source.Head = source.Pushed; source.Head == "" {
			return source, fmt.Errorf("the branch %s is not on %s any more", source.RemoteBranch, source.Remote)
		}
	}
	if err := ctx.Err(); err != nil {
		return source, err
	}
	switch {
	case source.Pushed == "":
		count, err := git("rev-list", "--count", source.Head, "--not", "--remotes="+source.Remote, "--")
		if err != nil {
			return source, fmt.Errorf("count the commits to push: %w", err)
		}
		source.Ahead, _ = strconv.Atoi(count)
	case source.Pushed != source.Head:
		counts, err := git("rev-list", "--left-right", "--count", source.Head+"..."+source.Pushed, "--")
		if err != nil {
			return source, fmt.Errorf("count the commits to push: %w", err)
		}
		ahead, behind, _ := strings.Cut(counts, "\t")
		source.Ahead, _ = strconv.Atoi(ahead)
		source.Behind, _ = strconv.Atoi(strings.TrimSpace(behind))
	}
	base := ""
	if target != "" {
		base = commit(target)
	}
	if base == "" {
		return source, ctx.Err()
	}
	source.Compared = true
	output, err := s.historyChangeGit(ctx, "", "log", "--no-color", "--no-show-signature", fmt.Sprintf("--max-count=%d", RequestCommitLimit),
		"--format=%x1e%H%x1f%an%x1f%at%x1f%s%x1f%b", base+".."+source.Head, "--")
	if err != nil {
		return source, fmt.Errorf("read the commits of the branch: %w", err)
	}
	source.Commits = parseRequestLog(output)
	if source.Total = len(source.Commits); source.Total >= RequestCommitLimit {
		if count, err := git("rev-list", "--count", base+".."+source.Head, "--"); err == nil {
			source.Total, _ = strconv.Atoi(count)
		}
	}
	if source.Total == 0 {
		return source, ctx.Err()
	}
	if _, err := git("merge-base", base, source.Head); err != nil {
		source.Unrelated = ctx.Err() == nil
		return source, ctx.Err()
	}
	stat, err := git("diff", "--shortstat", "--no-ext-diff", base+"..."+source.Head, "--")
	if err != nil {
		return source, fmt.Errorf("compare the branch with its target: %w", err)
	}
	source.Files, source.Added, source.Removed = parseShortStat(stat)
	return source, nil
}

func (s *gitSession) PushRequestBranch(ctx context.Context, branch, remote string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	local, err := s.localBranch(branch)
	if err != nil {
		return fmt.Errorf("push: %w", err)
	}
	to, err := s.pushDestinationOf(local.Name, local.PushRemote, local.PushBranch, local.UpstreamRemote)
	if err != nil {
		return err
	}
	if remote != "" && remote != to.remote {
		to = pushDestination{remote: remote, target: local.Name, setUpstream: true}
	}
	return s.pushBranchTo(ctx, local.Name, to, false, false)
}

func parseRequestLog(output string) []RequestCommit {
	var commits []RequestCommit
	for record := range strings.SplitSeq(output, "\x1e") {
		fields := strings.SplitN(record, "\x1f", 5)
		if len(fields) < 5 {
			continue
		}
		at, _ := strconv.ParseInt(fields[2], 10, 64)
		commits = append(commits, RequestCommit{Hash: strings.TrimSpace(fields[0]), Author: unsetJJAuthor(fields[1]), Time: at,
			Subject: fields[3], Body: strings.TrimSpace(fields[4])})
	}
	return commits
}

// parseShortStat reads " 3 files changed, 10 insertions(+), 2 deletions(-)".
func parseShortStat(text string) (files, added, removed int) {
	for part := range strings.SplitSeq(text, ",") {
		number, what, _ := strings.Cut(strings.TrimSpace(part), " ")
		count, err := strconv.Atoi(number)
		switch {
		case err != nil:
		case strings.HasPrefix(what, "file"):
			files = count
		case strings.HasPrefix(what, "insertion"):
			added = count
		case strings.HasPrefix(what, "deletion"):
			removed = count
		}
	}
	return files, added, removed
}

func (s *gitSession) TemplateFiles(ctx context.Context, revision string, folders []string) ([]string, error) {
	if strings.HasPrefix(revision, "-") || len(folders) == 0 {
		return nil, nil
	}
	type entry struct{ kind, name string }
	list := func(folders []string) ([]entry, error) {
		args := []string{"ls-tree", "-z", "--full-tree", revision}
		if len(folders) > 0 {
			args = append(args, "--")
			for _, folder := range folders {
				args = append(args, folder+"/")
			}
		}
		output, err := s.historyChangeGit(ctx, "", args...)
		if err != nil {
			return nil, err
		}
		var entries []entry
		for line := range strings.SplitSeq(output, "\x00") {
			about, name, ok := strings.Cut(line, "\t")
			if fields := strings.Fields(about); ok && len(fields) > 1 {
				entries = append(entries, entry{fields[1], name})
			}
		}
		return entries, nil
	}
	var entries []entry
	var inside []string
	for _, folder := range folders {
		if folder != "." {
			inside = append(inside, folder)
			continue
		}
		root, err := list(nil)
		if err != nil {
			return nil, err
		}
		entries = root
	}
	if len(inside) > 0 {
		found, err := list(inside)
		if err != nil {
			return nil, err
		}
		entries = append(entries, found...)
	}
	var files, deeper []string
	for _, e := range entries {
		switch {
		case e.kind == "blob":
			files = append(files, e.name)
		case e.kind == "tree" && strings.Contains(strings.ToLower(path.Base(e.name)), "template"):
			deeper = append(deeper, e.name)
		}
	}
	if len(deeper) > 0 {
		found, err := list(deeper)
		if err != nil {
			return nil, err
		}
		for _, e := range found {
			if e.kind == "blob" {
				files = append(files, e.name)
			}
		}
	}
	return files, nil
}

// fileTextLimit is the largest file FileText reads.
const fileTextLimit = 256 << 10

func (s *gitSession) FileText(ctx context.Context, revision, name string) (string, error) {
	if strings.HasPrefix(revision, "-") {
		return "", fmt.Errorf("read %s: invalid revision", name)
	}
	size, err := s.historyChangeGit(ctx, "", "cat-file", "-s", revision+":"+name)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", name, err)
	}
	if count, _ := strconv.Atoi(strings.TrimSpace(size)); count > fileTextLimit {
		return "", fmt.Errorf("read %s: the file is too large", name)
	}
	text, err := s.historyChangeGit(ctx, "", "cat-file", "blob", revision+":"+name)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", name, err)
	}
	return text, nil
}
