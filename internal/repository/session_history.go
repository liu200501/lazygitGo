package repository

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unique"

	"github.com/jesseduffield/lazygit/pkg/commands/oscommands"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// commitFilterScope is what a filter hands to git log besides its conditions:
// the walk's flags, then the revisions. The values come from text fields, so
// none may begin with a dash and be read as an option.
func (s *gitSession) commitFilterScope(filter CommitFilter) (flags, revs []string, err error) {
	switch filter.Walk {
	case WalkFirstParent:
		flags = append(flags, "--first-parent")
	case WalkAncestryPath:
		flags = append(flags, "--ancestry-path")
	case WalkMerges:
		flags = append(flags, "--merges")
	}
	word := func(text string) ([]string, error) {
		fields := strings.Fields(text)
		for _, field := range fields {
			if strings.HasPrefix(field, "-") || strings.HasPrefix(field, "^-") {
				return nil, fmt.Errorf("invalid revision %q", field)
			}
		}
		return fields, nil
	}
	if strings.TrimSpace(filter.Raw) != "" {
		revs, err = word(filter.Raw)
		return flags, revs, err
	}
	branch := strings.TrimSpace(filter.Branch)
	bases, err := word(filter.Base)
	if err != nil {
		return nil, nil, err
	}
	if strings.HasPrefix(branch, "-") {
		return nil, nil, fmt.Errorf("invalid branch %q", branch)
	}
	switch {
	case branch != "":
		revs = []string{s.qualifyCommitFilterBranch(branch)}
	case len(bases) > 0:
		revs = []string{"HEAD"}
	case filter.IncludeInternalRefs:
		revs = []string{"--all"}
	default:
		revs = slices.Clone(allUserHistoryArgs)
	}
	for i, base := range bases {
		bases[i] = s.qualifyCommitFilterBranch(base)
	}
	if filter.Symmetric && len(bases) > 0 {
		return flags, []string{revs[0] + "..." + bases[0]}, nil
	}
	for _, base := range bases {
		revs = append(revs, "^"+base)
	}
	return flags, revs, nil
}

// A branch picker must not silently resolve a branch to a same-named tag.
func (s *gitSession) qualifyCommitFilterBranch(branch string) string {
	if branch == "" || branch == "HEAD" || strings.HasPrefix(branch, "refs/") {
		return branch
	}
	qualified := "refs/heads/" + branch
	if err := s.cmd.New([]string{"git", "show-ref", "--verify", "--quiet", qualified}).Run(); err == nil {
		return qualified
	}
	if strings.Contains(branch, "/") {
		remote := "refs/remotes/" + branch
		if s.cmd.New([]string{"git", "show-ref", "--verify", "--quiet", remote}).Run() == nil {
			return remote
		}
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

// Keep the walk identical for log, pinned hash membership and the merged
// author order. --since-as-filter keeps walking through clock skew.
func commitWalkFlags(filter CommitFilter, flags []string, since, until time.Time) []string {
	switch filter.Order {
	case CommitOrderDate:
		flags = append(flags, "--date-order")
	case CommitOrderTopological:
		flags = append(flags, "--topo-order")
	}
	if filter.NoMerges && filter.Walk != WalkMerges {
		flags = append(flags, "--no-merges")
	}
	if len(commitFilterPathspecs(filter.Path)) > 0 {
		// Git leaves out a merge that matches one of its parents for the path,
		// though to the branch that merge is what brought the change, and its
		// own diff lists the file. Such a merge is then counted as having the
		// one parent, so --no-merges would keep it and --merges, without the
		// full history, would drop it.
		switch {
		case filter.Walk == WalkMerges:
			flags = append(flags, "--full-history", "--show-pulls")
		case !filter.NoMerges:
			flags = append(flags, "--show-pulls")
		}
	}
	if !since.IsZero() {
		flags = append(flags, "--since-as-filter="+since.UTC().Format(time.RFC3339))
	}
	if !until.IsZero() {
		flags = append(flags, "--until="+until.UTC().Format(time.RFC3339))
	}
	return flags
}

// SearchCommits reads up to filter.Limit commits matching the filter with
// `git log`, newest first. Filtering runs in Git rather than on the page the
// snapshot carries, so a match older than that page is still found, and a
// branch's own history can be searched without checking it out.
func (s *gitSession) SearchCommits(ctx context.Context, filter CommitFilter) ([]Commit, error) {
	return s.SearchCommitsProgressively(ctx, filter, nil)
}

func (s *gitSession) SearchCommitsProgressively(ctx context.Context, filter CommitFilter, publish func([]Commit)) ([]Commit, error) {
	// What is known before the whole search ends is shown at once: the commit
	// a hash names, and the author's own commits while the co-author search,
	// which reads the whole history when few match, is still going.
	var early func([]Commit)
	if publish != nil {
		early = func(page []Commit) {
			if len(page) == 0 || ctx.Err() != nil {
				return
			}
			page = slices.Clone(page)
			markStatsPending(page)
			publish(page)
		}
	}
	commits, err := s.searchCommits(ctx, filter, early)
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

func (s *gitSession) searchCommits(ctx context.Context, filter CommitFilter, early func([]Commit)) ([]Commit, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.jj.enabled() {
		return s.jjSearchCommits(ctx, filter)
	}
	return s.gitSearchCommits(ctx, filter, early)
}

// gitSearchCommits is the search as Git's own log answers it.
func (s *gitSession) gitSearchCommits(ctx context.Context, filter CommitFilter, early func([]Commit)) ([]Commit, error) {
	if filter.Limit <= 0 {
		return nil, fmt.Errorf("search commits: no limit chosen")
	}
	if filter.Skip < 0 || filter.Skip > math.MaxInt-filter.Limit {
		return nil, fmt.Errorf("search commits: invalid offset")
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
	walkFlags, scopeRevs, err := s.commitFilterScope(filter)
	if err != nil {
		return nil, fmt.Errorf("search commits: %w", err)
	}
	if branch != "" && filter.Raw == "" && !filter.Symmetric {
		branch = scopeRevs[0]
	}
	// A query that names a commit puts it first, but is also an ordinary word:
	// "dead" or "feed" is a valid hash prefix and prose in hundreds of messages.
	// The message search below always runs, so neither reading hides the other.
	var pinned []Commit
	paths := commitFilterPathspecs(filter.Path)
	hashSearch := query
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
		pinned = commits
		if filter.OnlyCommit && len(pinned) > 0 {
			return pinned, nil
		}
		if early != nil {
			early(pinned)
		}
	}

	// An author match can come from the author header or from a co-author
	// trailer. Git cannot OR those in one log call, so both ways are read up to
	// the end of the requested page, then merged and paged together.
	author := strings.TrimSpace(filter.Author)
	var scan *emptyCoAuthorScan
	singleLog := author == ""
	if author != "" && branch != "" && query == "" && len(paths) == 0 &&
		len(walkFlags) == 0 && !filter.NoMerges && filter.Base == "" && filter.Raw == "" &&
		since.IsZero() && until.IsZero() && s.remote == nil {
		// Both reads must start from the very tip whose result we remember.
		// A fetch, commit or checkout invalidates the answer automatically.
		out, err := s.cachedGit(ctx, "rev-parse", "--is-shallow-repository", "--glob=refs/replace/*",
			"--verify", "--end-of-options", scopeRevs[0]+"^{commit}")
		if parts := strings.Fields(out); err == nil && len(parts) == 2 && parts[0] == "false" {
			scopeRevs = []string{parts[1]}
			scan = &emptyCoAuthorScan{tip: parts[1], author: author}
			if previous := s.noCoAuthors.Load(); previous != nil && *previous == *scan {
				singleLog = true
			}
		}
	}
	pageEnd := filter.Limit
	if !singleLog {
		pageEnd += filter.Skip
	}
	args := []string{"git", "log", fmt.Sprintf("--max-count=%d", pageEnd), "--decorate=full", "--no-show-signature", commitLogFormat}
	if filter.IncludeInternalRefs {
		args = appendInternalCommitDecorations(args)
	}
	if filter.Skip > 0 && singleLog {
		args = append(args, fmt.Sprintf("--skip=%d", filter.Skip))
	}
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
	coAuthorArgs := []string(nil)
	if !singleLog {
		coAuthorArgs = slices.Clone(args)
		for i, arg := range coAuthorArgs {
			switch arg {
			case "--fixed-strings":
				coAuthorArgs[i] = "--perl-regexp"
			case "--grep=" + query:
				// This second log uses a regular expression for the trailer,
				// so the ordinary message query must remain literal too.
				coAuthorArgs[i] = "--grep=" + regexp.QuoteMeta(query)
			}
		}
		coAuthorArgs = append(coAuthorArgs, "--all-match",
			`--grep=(?m)^Co-authored-by:[^\r\n]*`+regexp.QuoteMeta(author))
	}
	if author != "" {
		args = append(args, "--author="+author)
	}
	scopeStart := len(args)
	args = append(args, commitWalkFlags(filter, walkFlags, since, until)...)
	// With a base and no branch, the commits are the checked-out branch's. The
	// Graph exposes private recovery and safety refs only when the user asks
	// for them in its all-branches filter; otherwise they are not user history.
	args = append(args, scopeRevs...)
	args = append(args, "--")
	args = append(args, paths...)
	if coAuthorArgs != nil {
		coAuthorArgs = append(coAuthorArgs, args[scopeStart:]...)
	}
	readLog := func(logArgs []string) ([]Commit, error) {
		command, err := s.commandContext(ctx, logArgs)
		if err != nil {
			return nil, fmt.Errorf("search commits: %w", err)
		}
		// A further page is nearly always full: room for all of it at once.
		expected := 0
		if filter.Skip > 0 {
			expected = filter.Limit
		}
		commits, err := s.readCommitLog(ctx, command, logArgs, expected)
		if err != nil {
			if s.isUnbornBranch(branch) {
				return nil, nil
			}
			return nil, fmt.Errorf("search commits: %w", err)
		}
		return commits, nil
	}
	if coAuthorArgs == nil {
		commits, err := readLog(args)
		if err != nil {
			return nil, err
		}
		return pinCommitsFirst(pinned, commits, filter.Limit), nil
	}
	// The two author searches run side by side: the trailer one reads the whole
	// history when few commits match, so the other must not wait for it. The
	// author's own commits are shown as soon as they are in.
	type read struct {
		commits []Commit
		err     error
	}
	coAuthoredRead := make(chan read, 1)
	go func() {
		var result read
		defer func() { coAuthoredRead <- result }()
		defer safego.Catch(&result.err)
		result.commits, result.err = readLog(coAuthorArgs)
	}()
	commits, err := readLog(args)
	if err != nil {
		return nil, err
	}
	if early != nil && filter.Skip == 0 {
		early(pinCommitsFirst(pinned, slices.Clone(commits), filter.Limit))
	}
	other := <-coAuthoredRead
	if other.err != nil {
		return nil, other.err
	}
	if scan != nil && len(other.commits) == 0 && ctx.Err() == nil {
		s.noCoAuthors.Store(scan)
	}
	order := append([]string{"git", "rev-list"}, args[scopeStart:]...)
	commits, err = s.mergeAuthorSearchPages(ctx, order, commits, other.commits, filter.Skip, filter.Limit)
	if err != nil {
		return nil, err
	}
	return pinCommitsFirst(pinned, commits, filter.Limit), nil
}

// commitFilterPathspecs turns what was typed in the path field into Git
// pathspecs. A path is read from the repository root, and also at any depth, so
// "session.go" finds the file without its directories; one with a "/" is read
// from the root alone. Pathspec magic (":!…")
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
	if strings.Contains(path, "/") {
		// A path with directories is read from the root only. Git then
		// can use its changed-path index, which a ":(glob)" pathspec turns
		// off: on a large history that is a half-second search against twenty
		// seconds when nothing matches.
		return []string{path}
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

type emptyCoAuthorScan struct {
	tip, author string
}

// Each search supplied its first skip+limit matches. Only Git knows their
// interleaving: author dates can go backwards or tie, and a topo walk keeps
// related commits together. Stop the hash walk as soon as this page is full.
func (s *gitSession) mergeAuthorSearchPages(ctx context.Context, order []string, direct, shared []Commit, skip, limit int) ([]Commit, error) {
	if len(direct) == 0 || len(shared) == 0 {
		if len(direct) == 0 {
			direct = shared
		}
		return direct[min(skip, len(direct)):min(skip+limit, len(direct))], nil
	}
	matches := make(map[string]*Commit, len(direct)+len(shared))
	for _, list := range [][]Commit{shared, direct} {
		for i := range list {
			matches[list[i].Hash] = &list[i]
		}
	}
	page := make([]Commit, 0, min(limit, len(matches)))
	err := s.walkHistoryHashes(ctx, order, func(hash string) bool {
		if c := matches[hash]; c != nil {
			delete(matches, hash)
			if skip > 0 {
				skip--
			} else {
				page = append(page, *c)
			}
		}
		return len(page) == limit || len(matches) == 0
	})
	if err != nil {
		return nil, err
	}
	if len(page) < limit && len(matches) != 0 {
		return nil, fmt.Errorf("search commits: history changed during the search")
	}
	return page, nil
}

func (s *gitSession) walkHistoryHashes(ctx context.Context, args []string, found func(string) bool) error {
	cmd, err := s.commandContext(ctx, args)
	if err != nil {
		return err
	}
	if s.remote != nil {
		out, err := s.runWithOutputContext(ctx, cmd)
		if err != nil {
			return err
		}
		for line := range strings.SplitSeq(out, "\n") {
			if found(strings.TrimSpace(line)) {
				break
			}
		}
		return ctx.Err()
	}
	err = cmd.RunAndProcessLines(func(hash string) (bool, error) {
		return ctx.Err() != nil || found(hash), nil
	})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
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

// ReadCommit reads one commit by its full hash with a single `git show`: no
// history search, no reachability walk and no line counts. A card that already
// knows the hash (a blame line) needs only the commit's own fields, and the
// search it would otherwise do also greps every message in history.
func (s *gitSession) ReadCommit(ctx context.Context, hash string) (Commit, error) {
	if err := ctx.Err(); err != nil {
		return Commit{}, err
	}
	hash = strings.ToLower(strings.TrimSpace(hash))
	if !IsCommitHashPrefix(hash) {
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

// IsCommitHashPrefix reports whether a message query could put a commit
// ahead of the ordinary log results. Git accepts both SHA-1 and SHA-256.
func IsCommitHashPrefix(query string) bool {
	if len(query) < 4 || len(query) > 64 {
		return false
	}
	for _, char := range query {
		if !((char >= '0' && char <= '9') || (char >= 'a' && char <= 'f') || (char >= 'A' && char <= 'F')) {
			return false
		}
	}
	return true
}

// searchCommitHash resolves a hexadecimal query to one commit. Git's --grep
// only reads messages, so looking up the object separately also supports the
// abbreviated hashes shown in the commit list. An unknown prefix falls back
// to a message search: hexadecimal words can be prose too.
func (s *gitSession) searchCommitHash(ctx context.Context, filter CommitFilter, query, branch string) (commits []Commit, hashQuery bool, err error) {
	if !IsCommitHashPrefix(query) {
		return nil, false, nil
	}

	output, err := s.cmd.New([]string{"git", "rev-parse", "--verify", "--quiet", strings.ToLower(query) + "^{commit}"}).RunWithOutput()
	if err != nil {
		return nil, false, nil
	}
	hash := strings.TrimSpace(output)
	if hash == "" {
		return nil, true, nil
	}

	// A pinned object must pass the same walk and committer-time bounds as
	// ordinary messages, even when its author date is very different.
	inHistory, err := s.hashInFilter(ctx, hash, branch, filter)
	if err != nil {
		return nil, true, fmt.Errorf("search commits: %w", err)
	}
	if !inHistory {
		return nil, true, nil
	}

	args := []string{"git", "show", "--no-patch", commitLogFormat, "--decorate=full", "--no-show-signature"}
	if filter.IncludeInternalRefs {
		args = appendInternalCommitDecorations(args)
	}
	author := strings.TrimSpace(filter.Author)
	if author != "" {
		// An author or a co-author can name the commit. The trailer is not
		// among Git's author-header matcher, so read the message in this
		// otherwise author-specific read and make the choice here.
		args[3] += "%x1e%B"
	}
	args = append(args, hash, "--")
	output, err = s.cmd.New(args).RunWithOutput()
	if err != nil {
		return nil, true, fmt.Errorf("search commits: %w", err)
	}
	if author != "" {
		metadata, message, ok := strings.Cut(output, "\x1e")
		if !ok {
			return nil, true, fmt.Errorf("search commits: read %s: missing message", hash)
		}
		commits := parseCommitLog(metadata)
		if len(commits) != 1 || !commitMatchesAuthorOrCoAuthor(commits[0], message, author) {
			return nil, true, nil
		}
		return commits, true, nil
	}
	return parseCommitLog(output), true, nil
}

func (s *gitSession) hashInFilter(ctx context.Context, hash, branch string, filter CommitFilter) (bool, error) {
	paths := commitFilterPathspecs(filter.Path)
	if filter.Base == "" && filter.Raw == "" && filter.Walk == WalkAll && !filter.NoMerges &&
		len(paths) == 0 && filter.Since.IsZero() && filter.Until.IsZero() {
		return s.commitInHistory(ctx, hash, branch, filter.IncludeInternalRefs)
	}
	flags, revs, err := s.commitFilterScope(filter)
	if err != nil {
		return false, err
	}
	since, until, err := commitFilterBounds(filter)
	if err != nil {
		return false, err
	}
	args := append([]string{"git", "rev-list"}, commitWalkFlags(filter, flags, since, until)...)
	args = append(args, revs...)
	args = append(args, "--")
	args = append(args, paths...)
	found := false
	err = s.walkHistoryHashes(ctx, args, func(id string) bool {
		found = id == hash
		return found
	})
	return found, err
}

// commitMatchesAuthorOrCoAuthor matches a name in an author identity or in a
// Co-authored-by line, as the two-log history search does.
func commitMatchesAuthorOrCoAuthor(commit Commit, message, author string) bool {
	needle := strings.ToLower(author)
	if strings.Contains(strings.ToLower(commit.AuthorName+" <"+commit.AuthorEmail+">"), needle) {
		return true
	}
	for _, line := range strings.Split(message, "\n") {
		key, identity, ok := strings.Cut(line, ":")
		if ok && strings.EqualFold(strings.TrimSpace(key), "Co-authored-by") &&
			strings.Contains(strings.ToLower(identity), needle) {
			return true
		}
	}
	return false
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
		if includeInternalRefs || (!strings.HasPrefix(ref, "refs/lazygitgo/") && !strings.HasPrefix(ref, "refs/jj/")) {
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
	fields := strings.SplitN(strings.TrimRight(line, "\r"), "\x1f", 8)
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
		AuthorName:    unique.Make(unsetJJAuthor(fields[2])).Value(),
		AuthorEmail:   unique.Make(unsetJJAuthor(fields[3])).Value(),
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

// Authors lists the distinct authors and Co-authored-by trailer identities of
// the whole history, sorted, so the filter can offer both kinds of person.
// Reading just these fields is far cheaper than reading the commits themselves.
func (s *gitSession) Authors(ctx context.Context) ([]string, error) {
	return s.AuthorsForScope(ctx, CommitFilter{})
}

// AuthorsForScope lists people from only the history a commit filter can read.
// A suggestion from another branch would not match the current branch filter.
func (s *gitSession) AuthorsForScope(ctx context.Context, filter CommitFilter) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var output string
	var err error
	if s.jj.enabled() {
		output, err = s.jjRead(ctx, "log", "--no-graph", "-r", "visible() & ~root()", "-T", `author.name() ++ "
"`)
	} else {
		walkFlags, scope, scopeErr := s.commitFilterScope(filter)
		if scopeErr != nil {
			return nil, fmt.Errorf("read commit authors: %w", scopeErr)
		}
		noMerges := filter.NoMerges && filter.Walk != WalkMerges
		read := func(extra ...string) (string, error) {
			args := append([]string{"git", "log"}, walkFlags...)
			args = append(args, scope...)
			args = append(args, extra...)
			if noMerges {
				args = append(args, "--no-merges")
			}
			args = append(args, "--format=%an%x0a%(trailers:key=Co-authored-by,valueonly=true)")
			var command *oscommands.CmdObj
			command, cmdErr := s.commandContext(ctx, args)
			if cmdErr != nil {
				return "", cmdErr
			}
			return s.runWithOutputContext(ctx, command)
		}
		// A list read before is kept for the history it came from. When the
		// history has only grown, just the new commits are read.
		if cached, ok := s.cachedAuthors(ctx, walkFlags, scope, noMerges, read); ok {
			return cached, nil
		}
		// The tips are taken before the read, so a commit made during it is
		// read again next time rather than missed.
		tips := s.authorTips(ctx, walkFlags, scope, noMerges)
		output, err = read()
		if err == nil {
			authors := parseAuthors(output)
			tips.store(authors)
			return authors, nil
		}
	}
	if err != nil {
		return nil, fmt.Errorf("read commit authors: %w", err)
	}
	return parseAuthors(output), nil
}

// parseAuthors is the distinct people in the output of the author read, sorted.
func parseAuthors(output string) []string {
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
	sortAuthors(authors)
	return authors
}

// cachedAuthors answers from the stored list when the history has not changed,
// or brings it up to date from the commits that are new.
func (s *gitSession) cachedAuthors(ctx context.Context, flags, revs []string, noMerges bool, read func(...string) (string, error)) ([]string, bool) {
	if authorCacheDirectory() == "" {
		return nil, false
	}
	key, ok := s.authorCacheKey(ctx, flags, revs, noMerges)
	if !ok {
		return nil, false
	}
	cache, ok := readAuthorCache(key)
	if !ok {
		return nil, false
	}
	heads, exclude, ok := s.scopeTips(ctx, revs)
	if !ok {
		return nil, false
	}
	if slices.Equal(heads, cache.Heads) && slices.Equal(exclude, cache.Exclude) {
		return cache.Authors, true
	}
	// Only a plain walk can be taken up from where it stopped: the others
	// select commits by their place in the history.
	if len(flags) > 0 || !slices.Equal(exclude, cache.Exclude) {
		return nil, false
	}
	extra := append([]string{"--not"}, cache.Heads...)
	output, err := read(extra...)
	if err != nil {
		return nil, false
	}
	authors := mergeAuthors(cache.Authors, parseAuthors(output))
	writeAuthorCache(authorCache{Version: authorCacheVersion, Key: key, Heads: heads, Exclude: exclude, Authors: authors})
	return authors, true
}

// authorTips are the history an author read is about to start from.
type authorTips struct {
	key           string
	heads, except []string
	ok            bool
}

func (s *gitSession) authorTips(ctx context.Context, flags, revs []string, noMerges bool) authorTips {
	if authorCacheDirectory() == "" {
		return authorTips{}
	}
	key, ok := s.authorCacheKey(ctx, flags, revs, noMerges)
	if !ok {
		return authorTips{}
	}
	heads, exclude, ok := s.scopeTips(ctx, revs)
	return authorTips{key: key, heads: heads, except: exclude, ok: ok}
}

// store keeps a list read in full, with the history it came from.
func (t authorTips) store(authors []string) {
	if t.ok {
		writeAuthorCache(authorCache{Version: authorCacheVersion, Key: t.key, Heads: t.heads, Exclude: t.except, Authors: authors})
	}
}
