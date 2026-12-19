package repository

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unique"

	"github.com/jesseduffield/lazygit/pkg/commands/oscommands"
)

// qualifyCommitFilterBranch prevents an equally named tag from capturing a
// short local branch name in git log and merge-base revision resolution.
// Explicit refs and other commit-ish filters retain their existing meaning;
// an unborn local branch has no ref to qualify and keeps its special handling.
func (s *gitSession) qualifyCommitFilterBranch(branch string) string {
	if branch == "" || branch == "HEAD" || strings.HasPrefix(branch, "refs/") {
		return branch
	}
	qualified := "refs/heads/" + branch
	if err := s.cmd.New([]string{"git", "show-ref", "--verify", "--quiet", qualified}).Run(); err == nil {
		return qualified
	}
	return branch
}

// commitFilterBounds reads the filter's time window. Both ends are taken to
// the minute the user chose, and Until includes that whole minute, so a commit
// made at 14:30:45 matches an end time of 14:30. A zero time leaves an end open.
func commitFilterBounds(filter CommitFilter) (since, until time.Time, err error) {
	if !filter.Since.IsZero() {
		since = filter.Since.Truncate(time.Minute)
	}
	if !filter.Until.IsZero() {
		until = filter.Until.Truncate(time.Minute).Add(time.Minute - time.Second)
	}
	if !since.IsZero() && !until.IsZero() && until.Before(since) {
		return time.Time{}, time.Time{}, fmt.Errorf("search commits: the end time is before the start time")
	}
	return since, until, nil
}

// SearchCommits reads up to filter.Limit commits matching the filter with
// `git log`, newest first. Filtering runs in Git rather than on the page the
// snapshot carries, so a match older than that page is still found, and a
// branch's own history can be searched without checking it out.
func (s *gitSession) SearchCommits(ctx context.Context, filter CommitFilter) ([]Commit, error) {
	return s.SearchCommitsProgressively(ctx, filter, nil)
}

func (s *gitSession) SearchCommitsProgressively(ctx context.Context, filter CommitFilter, publish func([]Commit)) ([]Commit, error) {
	commits, err := s.searchCommits(ctx, filter)
	if err != nil {
		return nil, err
	}
	if publish != nil && len(commits) > 0 && ctx.Err() == nil {
		markStatsPending(commits)
		publish(commits)
		commits = slices.Clone(commits)
	}
	return s.withCommitLineStats(ctx, commits)
}

// CommitHistoryHead captures the checked-out branch and the revision to page
// from. An unborn branch has a name but no revision.
func (s *gitSession) CommitHistoryHead(ctx context.Context) (branch, revision string, err error) {
	command, err := s.commandContext(ctx, []string{"git", "symbolic-ref", "--quiet", "HEAD"})
	if err != nil {
		return "", "", err
	}
	output, err := s.runWithOutputContext(ctx, command)
	ref := "HEAD"
	if err == nil {
		ref = strings.TrimSpace(output)
		branch = strings.TrimPrefix(ref, "refs/heads/")
	} else if code, ok := commandExitCode(err); !ok || code != 1 {
		return "", "", err
	}
	revision, err = s.ResolveCommit(ctx, ref)
	if err != nil && branch != "" && ctx.Err() == nil && s.isUnbornBranch(ref) {
		return branch, "", nil
	}
	return branch, revision, err
}

// CommitHistorySearch matches literal message terms and an optional author.
type CommitHistorySearch struct {
	Terms  []string
	Author string
	// Unpushed limits the walk to commits the upstream does not have yet. It
	// ignores the period, and a branch without an upstream yields nothing.
	Unpushed bool
}

// CommitAuthorMe stands for the repository's own configured identity, resolved
// where the repository is read so each one answers with its own user.email.
const CommitAuthorMe = "@me"

// CommitHistoryOrder indexes the captured revision by committer time, so later
// pages can read metadata without traversing history again. Bounds are inclusive
// at second precision.
func (s *gitSession) CommitHistoryOrder(ctx context.Context, revision string, from, to time.Time, search CommitHistorySearch) ([]string, error) {
	return s.commitHistoryOrder(ctx, revision, from, to, search, 0, 0)
}

// commitHistoryOrder also serves Overview's bounded reader. A zero limit keeps
// the original complete index for callers that explicitly need every hash.
func (s *gitSession) commitHistoryOrder(ctx context.Context, revision string, from, to time.Time,
	search CommitHistorySearch, offset, limit int) ([]string, error) {
	if revision == "" {
		return nil, nil
	}
	if !from.IsZero() && !to.IsZero() && from.After(to) {
		return nil, fmt.Errorf("invalid commit history period")
	}
	if search.Author == CommitAuthorMe {
		// Without a configured identity nothing is "mine", rather than everything.
		output, err := s.cmd.New([]string{"git", "config", "user.email"}).DontLog().RunWithOutput()
		search.Author = strings.TrimSpace(output)
		if err != nil || search.Author == "" {
			return nil, nil
		}
	}
	if search.Unpushed {
		from, to = time.Time{}, time.Time{}
		check, err := s.commandContext(ctx, []string{"git", "rev-parse", "--verify", "--quiet", "@{u}"})
		if err != nil {
			return nil, err
		}
		if _, err := s.runWithOutputContext(ctx, check); err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return nil, ctxErr
			}
			return nil, nil
		}
		revision = "@{u}.." + revision
	}
	args := []string{"git", "rev-list", "--timestamp"}
	// A single term that names a commit lists that commit first. The term is
	// also searched as ordinary words below ("dead" is a hash prefix and prose).
	var pinned []string
	if len(search.Terms) == 1 && from.IsZero() && to.IsZero() && !search.Unpushed {
		commits, matchedHash, err := s.searchCommitHash(ctx, CommitFilter{}, search.Terms[0], revision)
		if matchedHash {
			if err != nil {
				return nil, err
			}
			author := strings.ToLower(search.Author)
			for _, commit := range commits {
				if strings.Contains(strings.ToLower(commit.AuthorName), author) ||
					strings.Contains(strings.ToLower(commit.AuthorEmail), author) {
					pinned = append(pinned, commit.Hash)
				}
			}
		}
	}
	if len(search.Terms) > 0 || search.Author != "" {
		args = append(args, "--fixed-strings", "--regexp-ignore-case", "--all-match")
		for _, term := range search.Terms {
			args = append(args, "--grep="+term)
		}
		if search.Author != "" {
			args = append(args, "--author="+search.Author)
		}
	}
	if !from.IsZero() {
		// Keep walking when a parent has a newer clock than its child.
		args = append(args, "--since-as-filter="+from.UTC().Format(time.RFC3339))
	}
	if !to.IsZero() {
		args = append(args, "--until="+to.UTC().Format(time.RFC3339))
	}
	args = append(args, "--end-of-options", revision, "--")
	command, err := s.commandContext(ctx, args)
	if err != nil {
		return nil, err
	}
	if limit > 0 {
		return s.scanCommitHistoryOrder(ctx, command, pinned, offset, limit)
	}
	output, err := s.runWithOutputContext(ctx, command)
	if err != nil {
		return nil, err
	}
	type entry struct {
		hash string
		time int64
	}
	var entries []entry
	for line := range strings.SplitSeq(strings.TrimSpace(output), "\n") {
		seconds, hash, ok := strings.Cut(line, " ")
		if !ok {
			continue
		}
		timestamp, err := strconv.ParseInt(seconds, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("read commit history timestamp: %w", err)
		}
		entries = append(entries, entry{hash: hash, time: timestamp})
	}
	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].time > entries[j].time
	})
	hashes := make([]string, 0, len(pinned)+len(entries))
	hashes = append(hashes, pinned...)
	for _, entry := range entries {
		if !slices.Contains(pinned, entry.hash) {
			hashes = append(hashes, entry.hash)
		}
	}
	return hashes, nil
}

// CommitHistoryPage reads the requested hashes in the order supplied by
// CommitHistoryOrder. The timeline displays committer, rather than author, time.
func (s *gitSession) CommitHistoryPage(ctx context.Context, hashes []string) ([]Commit, error) {
	if len(hashes) == 0 {
		return nil, nil
	}
	format := strings.Replace(commitLogFormat, "%at", "%ct", 1)
	args := []string{"git", "log", "--no-walk=unsorted", "--no-show-signature", format, "--end-of-options"}
	args = append(args, hashes...)
	command, err := s.commandContext(ctx, append(args, "--"))
	if err != nil {
		return nil, err
	}
	output, err := s.runWithOutputContext(ctx, command)
	if err != nil {
		return nil, err
	}
	return parseCommitLog(output), nil
}

func (s *gitSession) searchCommits(ctx context.Context, filter CommitFilter) ([]Commit, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.jj.enabled() {
		return s.jjSearchCommits(ctx, filter)
	}
	if filter.Limit <= 0 {
		return nil, fmt.Errorf("search commits: no limit chosen")
	}
	query := strings.TrimSpace(filter.Query)
	branch := strings.TrimSpace(filter.Branch)
	if strings.HasPrefix(branch, "-") {
		return nil, fmt.Errorf("search commits: invalid branch %q", branch)
	}
	since, until, err := commitFilterBounds(filter)
	if err != nil {
		return nil, err
	}
	branch = s.qualifyCommitFilterBranch(branch)
	// A query that names a commit puts it first, but is also an ordinary word:
	// "dead" or "feed" is a valid hash prefix and prose in hundreds of messages.
	// The message search below always runs, so neither reading hides the other.
	var pinned []Commit
	paths := commitFilterPathspecs(filter.Path)
	// A commit named by hash says nothing about the files it changes, so a path
	// filter leaves the search to Git.
	hashSearch := query
	if len(paths) > 0 {
		hashSearch = ""
	}
	// The commit a query names leads the first page only.
	if filter.Skip > 0 {
		hashSearch = ""
	}
	if commits, hashQuery, err := s.searchCommitHash(ctx, filter, hashSearch, branch); hashQuery {
		if err != nil && s.isUnbornBranch(branch) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if !since.IsZero() || !until.IsZero() {
			matching := commits[:0]
			for _, commit := range commits {
				made := time.Unix(commit.UnixTimestamp, 0)
				if (since.IsZero() || !made.Before(since)) && (until.IsZero() || !made.After(until)) {
					matching = append(matching, commit)
				}
			}
			commits = matching
		}
		pinned = commits
		if filter.OnlyCommit && len(pinned) > 0 {
			return pinned, nil
		}
	}

	// Full decorations tell a local branch from a remote one, which the short
	// names cannot: feature/x and origin/x look alike.
	args := []string{"git", "log", fmt.Sprintf("--max-count=%d", filter.Limit), "--decorate=full", commitLogFormat}
	if filter.IncludeInternalRefs {
		args = appendInternalCommitDecorations(args)
	}
	if filter.Skip > 0 {
		args = append(args, fmt.Sprintf("--skip=%d", filter.Skip))
	}
	switch filter.Order {
	case CommitOrderDate:
		args = append(args, "--date-order")
	case CommitOrderTopological:
		args = append(args, "--topo-order")
	}
	author := strings.TrimSpace(filter.Author)
	if query != "" || author != "" {
		// A commit message and a name are prose, so the words are matched
		// literally and without regard to case, never as a regular expression:
		// "[Redacted]" or "J. Doe" must mean exactly those characters. The
		// values are attached with "=" so one that begins with a dash ("--help",
		// "--") is still a value and never a Git option.
		args = append(args, "--fixed-strings", "--regexp-ignore-case")
	}
	if query != "" {
		args = append(args, "--grep="+query)
	}
	if author != "" {
		args = append(args, "--author="+author)
	}
	if !since.IsZero() {
		// As a filter, so a commit with a newer clock than its parent is still
		// found: plain --since stops walking at the first old commit.
		args = append(args, "--since-as-filter="+since.UTC().Format(time.RFC3339))
	}
	if !until.IsZero() {
		args = append(args, "--until="+until.UTC().Format(time.RFC3339))
	}
	if branch != "" {
		args = append(args, branch)
	} else if filter.IncludeInternalRefs {
		// The Graph exposes private recovery and safety refs only when the user
		// explicitly asks for them in its all-branches filter.
		args = append(args, "--all")
	} else {
		// Match RecentCommits: internal recovery snapshots are not user history.
		args = append(args, allUserHistoryArgs...)
	}
	args = append(args, "--")
	args = append(args, paths...)
	command, err := s.commandContext(ctx, args)
	if err != nil {
		return nil, fmt.Errorf("search commits: %w", err)
	}
	// A further page is nearly always full: room for all of it at once.
	expected := 0
	if filter.Skip > 0 {
		expected = filter.Limit
	}
	commits, err := s.readCommitLog(ctx, command, args, expected)
	if err != nil {
		if s.isUnbornBranch(branch) {
			return nil, nil
		}
		return nil, fmt.Errorf("search commits: %w", err)
	}
	return pinCommitsFirst(pinned, commits, filter.Limit), nil
}

// commitFilterPathspecs turns what was typed in the path field into Git
// pathspecs. A path is read from the repository root, and also at any depth, so
// "session.go" finds the file without its directories. Pathspec magic (":!…")
// is passed through as written.
func commitFilterPathspecs(path string) []string {
	path = strings.TrimSpace(path)
	if strings.HasPrefix(path, ":") {
		return []string{path}
	}
	path = strings.Trim(path, "/")
	if path == "" {
		return nil
	}
	return []string{path, ":(glob)**/" + path, ":(glob)**/" + path + "/**"}
}

// pinCommitsFirst lists the commits a hash query named ahead of the message
// matches, without repeating one, and keeps the result within limit.
func pinCommitsFirst(pinned, rest []Commit, limit int) []Commit {
	if len(pinned) == 0 {
		return rest
	}
	merged := make([]Commit, 0, min(limit, len(pinned)+len(rest)))
	seen := make(map[string]bool, len(pinned))
	for _, commit := range pinned {
		seen[commit.Hash] = true
		merged = append(merged, commit)
	}
	for _, commit := range rest {
		if !seen[commit.Hash] {
			merged = append(merged, commit)
		}
	}
	if len(merged) > limit {
		merged = merged[:limit]
	}
	return merged
}

// isUnbornBranch recognizes only the checked-out symbolic branch whose ref
// does not exist yet. Missing unrelated branches and damaged refs remain errors.
func (s *gitSession) isUnbornBranch(branch string) bool {
	if branch == "" {
		return false
	}
	output, err := s.cmd.New([]string{"git", "symbolic-ref", "--quiet", "HEAD"}).RunWithOutput()
	if err != nil {
		return false
	}
	ref := strings.TrimSpace(output)
	if !strings.HasPrefix(ref, "refs/heads/") || (branch != "HEAD" && branch != ref && branch != strings.TrimPrefix(ref, "refs/heads/")) {
		return false
	}
	err = s.cmd.New([]string{"git", "show-ref", "--verify", "--quiet", ref}).Run()
	code, ok := commandExitCode(err)
	return ok && code == 1
}

// searchCommitHash resolves a hexadecimal query to one commit. Git's --grep
// only reads messages, so looking up the object separately also supports the
// abbreviated hashes shown in the commit list. An unknown prefix falls back
// to a message search: hexadecimal words can be prose too.
// ReadCommit reads one commit by its full hash with a single `git show`: no
// history search, no reachability walk and no line counts. A card that already
// knows the hash (a blame line) needs only the commit's own fields, and the
// search it would otherwise do also greps every message in history.
func (s *gitSession) ReadCommit(ctx context.Context, hash string) (Commit, error) {
	if err := ctx.Err(); err != nil {
		return Commit{}, err
	}
	hash = strings.ToLower(strings.TrimSpace(hash))
	if len(hash) < 4 || len(hash) > 64 || strings.Trim(hash, "0123456789abcdef") != "" {
		return Commit{}, fmt.Errorf("read commit: %q is not a commit hash", hash)
	}
	command, err := s.commandContext(ctx, []string{"git", "show", "--no-patch", "--decorate=full", commitLogFormat, hash + "^{commit}", "--"})
	if err != nil {
		return Commit{}, fmt.Errorf("read commit: %w", err)
	}
	output, err := s.runWithOutputContext(ctx, command)
	if err != nil {
		return Commit{}, fmt.Errorf("read commit: %w", err)
	}
	commits := parseCommitLog(output)
	if len(commits) != 1 {
		return Commit{}, fmt.Errorf("commit %s was not found", hash)
	}
	return commits[0], nil
}

func (s *gitSession) searchCommitHash(ctx context.Context, filter CommitFilter, query, branch string) (commits []Commit, hashQuery bool, err error) {
	if len(query) < 4 || len(query) > 64 {
		return nil, false, nil
	}
	for _, char := range query {
		if !((char >= '0' && char <= '9') || (char >= 'a' && char <= 'f') || (char >= 'A' && char <= 'F')) {
			return nil, false, nil
		}
	}

	output, err := s.cmd.New([]string{"git", "rev-parse", "--verify", "--quiet", strings.ToLower(query) + "^{commit}"}).RunWithOutput()
	if err != nil {
		return nil, false, nil
	}
	hash := strings.TrimSpace(output)
	if hash == "" {
		return nil, true, nil
	}

	// An object can exist without belonging to the history being filtered.
	inHistory, err := s.commitInHistory(ctx, hash, branch, filter.IncludeInternalRefs)
	if err != nil {
		return nil, true, fmt.Errorf("search commits: %w", err)
	}
	if !inHistory {
		return nil, true, nil
	}

	args := []string{"git", "show", "--no-patch", commitLogFormat}
	if filter.IncludeInternalRefs {
		args = append(args, "--decorate=full")
		args = appendInternalCommitDecorations(args)
	}
	if author := strings.TrimSpace(filter.Author); author != "" {
		args = append(args, "--fixed-strings", "--regexp-ignore-case", "--author="+author)
	}
	args = append(args, hash, "--")
	output, err = s.cmd.New(args).RunWithOutput()
	if err != nil {
		return nil, true, fmt.Errorf("search commits: %w", err)
	}
	return parseCommitLog(output), true, nil
}

// commitInHistory reports whether hash is reachable from branch, or from any
// user ref when branch is empty. It asks Git for ancestry directly: counting
// what "rev-list hash --not <refs>" leaves over is wrong on a history whose
// commit dates run backwards (a clock that was behind), where Git's exclusion
// walk stops early and reports commits that are in fact reachable.
func (s *gitSession) commitInHistory(ctx context.Context, hash, branch string, includeInternalRefs bool) (bool, error) {
	reachable := func(args []string) (bool, error) {
		command, err := s.commandContext(ctx, args)
		if err != nil {
			return false, err
		}
		_, err = s.runWithOutputContext(ctx, command)
		if err == nil {
			return true, nil
		}
		if code, ok := commandExitCode(err); ok && code == 1 {
			return false, nil
		}
		return false, err
	}
	if branch != "" {
		return reachable([]string{"git", "merge-base", "--is-ancestor", hash, branch})
	}
	command, err := s.commandContext(ctx, []string{"git", "for-each-ref", "--contains", hash, "--format=%(refname)"})
	if err != nil {
		return false, err
	}
	output, err := s.runWithOutputContext(ctx, command)
	if err != nil {
		return false, err
	}
	for _, ref := range strings.Fields(output) {
		if includeInternalRefs || !strings.HasPrefix(ref, "refs/lazygitgo/") {
			return true, nil
		}
	}
	// A detached HEAD may hold a commit no ref does.
	if s.headHasCommit() {
		return reachable([]string{"git", "merge-base", "--is-ancestor", hash, "HEAD"})
	}
	return false, nil
}

// readCommitLog runs a log in commitLogFormat, making each commit as Git
// writes its line, so that a long log is never held as one string.
func (s *gitSession) readCommitLog(ctx context.Context, command *oscommands.CmdObj, args []string, expected int) ([]Commit, error) {
	if s.remote != nil {
		output, err := s.runWithOutputContext(ctx, command)
		if err != nil {
			return nil, err
		}
		return parseCommitLog(output), nil
	}
	commits := make([]Commit, 0, expected)
	err := command.RunAndProcessLines(func(line string) (bool, error) {
		if commit, ok := parseCommitLine(line); ok {
			commits = append(commits, commit)
		}
		return ctx.Err() != nil, nil
	})
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		// The line reader drops what Git said: run it again for the words.
		again, commandErr := s.commandContext(ctx, args)
		if commandErr != nil {
			return nil, commandErr
		}
		if _, runErr := s.runWithOutputContext(ctx, again); runErr != nil {
			return nil, runErr
		}
		return nil, err
	}
	shareParentHashes(commits)
	return commits, nil
}

// shareParentHashes makes a commit whose first parent is the one listed after
// it, as most are, hold that commit's hash rather than a copy of it.
func shareParentHashes(commits []Commit) {
	for i := range len(commits) - 1 {
		if parents := commits[i].Parents; len(parents) > 0 && parents[0] == commits[i+1].Hash {
			parents[0] = commits[i+1].Hash
		}
	}
}

func parseCommitLog(output string) []Commit {
	commits := make([]Commit, 0, strings.Count(output, "\n")+1)
	for line := range strings.SplitSeq(output, "\n") {
		if commit, ok := parseCommitLine(line); ok {
			commits = append(commits, commit)
		}
	}
	shareParentHashes(commits)
	return commits
}

// parseCommitLine reads one commit of commitLogFormat. A commit holds copies of
// what it keeps, not the line, and shares the names many commits repeat: a list
// holds hundreds of thousands of them.
func parseCommitLine(line string) (Commit, bool) {
	fields := strings.Split(strings.TrimRight(line, "\r"), "\x1f")
	if len(fields) < 8 {
		return Commit{}, false
	}
	timestamp, err := strconv.ParseInt(fields[4], 10, 64)
	if err != nil {
		timestamp = 0
	}
	// The hash and the subject share one string.
	text := fields[0] + fields[7]
	hash := text[:len(fields[0])]
	short := ""
	if strings.HasPrefix(hash, fields[1]) {
		short = hash[:len(fields[1])]
	} else {
		short = strings.Clone(fields[1])
	}
	var parents []string
	if fields[5] != "" {
		parents = strings.Fields(strings.Clone(fields[5]))
	}
	// Most commits carry no decoration.
	var marks *CommitMarks
	recovery := false
	if fields[6] != "" {
		decorations := strings.Clone(fields[6])
		marks = commitMarks(commitLogTags(decorations), commitLogRefs(decorations))
		recovery = commitLogRecoveryPoint(decorations)
	}
	return Commit{
		Hash:          hash,
		ShortHash:     short,
		AuthorName:    unique.Make(fields[2]).Value(),
		AuthorEmail:   unique.Make(fields[3]).Value(),
		UnixTimestamp: timestamp,
		Parents:       parents,
		Marks:         marks,
		Subject:       text[len(fields[0]):],
		RecoveryPoint: recovery,
	}, true
}

// appendInternalCommitDecorations keeps the ordinary branch/tag decorations
// while additionally exposing recovery-point refs to parseCommitLog. Naming a
// --decorate-refs pattern replaces Git's defaults, so every ordinary namespace
// and HEAD must be included explicitly.
func appendInternalCommitDecorations(args []string) []string {
	return append(args,
		"--decorate-refs=HEAD",
		"--decorate-refs=refs/heads/*",
		"--decorate-refs=refs/remotes/*",
		"--decorate-refs=refs/tags/*",
		"--decorate-refs=refs/lazygitgo/recovery/*",
		"--decorate-refs=refs/lazygitgo/checkpoints/*",
	)
}

func commitLogRecoveryPoint(decorations string) bool {
	for _, decoration := range strings.Split(decorations, ",") {
		decoration = strings.TrimSpace(decoration)
		if strings.HasPrefix(decoration, "refs/lazygitgo/recovery/") ||
			strings.HasPrefix(decoration, "refs/lazygitgo/checkpoints/") {
			return true
		}
	}
	return false
}

// commitLogTags picks the tags out of a commit's decorations, which also name
// branches and HEAD.
func commitLogTags(decorations string) []string {
	var tags []string
	for _, decoration := range strings.Split(decorations, ",") {
		decoration = strings.TrimSpace(decoration)
		if tag, ok := strings.CutPrefix(decoration, "tag: "); ok && tag != "" {
			tags = append(tags, strings.TrimPrefix(tag, "refs/tags/"))
		}
	}
	return tags
}

// commitLogRefs reads the branches and HEAD out of full decorations, as
// "HEAD -> refs/heads/main, refs/remotes/origin/main, tag: refs/tags/v1". Short
// names, which cannot be told apart, give none.
func commitLogRefs(decorations string) []CommitRef {
	var refs []CommitRef
	for _, decoration := range strings.Split(decorations, ",") {
		decoration = strings.TrimSpace(decoration)
		switch {
		case decoration == "HEAD":
			refs = append(refs, CommitRef{Name: "HEAD", Kind: CommitRefHead, Head: true})
		case strings.HasPrefix(decoration, "HEAD -> refs/heads/"):
			refs = append(refs, CommitRef{Name: strings.TrimPrefix(decoration, "HEAD -> refs/heads/"), Kind: CommitRefBranch, Head: true})
		case strings.HasPrefix(decoration, "refs/heads/"):
			refs = append(refs, CommitRef{Name: strings.TrimPrefix(decoration, "refs/heads/"), Kind: CommitRefBranch})
		case strings.HasPrefix(decoration, "refs/remotes/"):
			refs = append(refs, CommitRef{Name: strings.TrimPrefix(decoration, "refs/remotes/"), Kind: CommitRefRemote})
		case strings.HasPrefix(decoration, "tag: refs/tags/"):
			refs = append(refs, CommitRef{Name: strings.TrimPrefix(decoration, "tag: refs/tags/"), Kind: CommitRefTag})
		}
	}
	return refs
}

// Authors lists the distinct author names of the whole history, sorted, so
// the filter can offer the repository's authors. Reading just the names of
// the commits is far cheaper than reading the commits themselves.
func (s *gitSession) Authors(ctx context.Context) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var output string
	var err error
	if s.jj.enabled() {
		output, err = s.jjRead(ctx, "log", "--no-graph", "-r", "visible() & ~root()", "-T", `author.name() ++ "
"`)
	} else {
		args := append([]string{"git", "log"}, allUserHistoryArgs...)
		args = append(args, "--format=%an")
		var command *oscommands.CmdObj
		command, err = s.commandContext(ctx, args)
		if err == nil {
			output, err = s.runWithOutputContext(ctx, command)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("read commit authors: %w", err)
	}
	seen := make(map[string]struct{})
	authors := make([]string, 0, 16)
	for _, line := range strings.Split(output, "\n") {
		name := strings.TrimSpace(line)
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		authors = append(authors, name)
	}
	sort.Slice(authors, func(i, j int) bool {
		left, right := strings.ToLower(authors[i]), strings.ToLower(authors[j])
		if left == right {
			return authors[i] < authors[j]
		}
		return left < right
	})
	return authors, nil
}
