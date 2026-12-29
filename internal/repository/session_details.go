package repository

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"

	"github.com/jesseduffield/lazygit/pkg/commands/models"
)

func (s *gitSession) detailsSnapshot(ctx context.Context, core *Snapshot, publish func([]Commit), publishPart func(SnapshotPart, Snapshot), deferLinked bool) (Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}

	if core != nil {
		ctx = core.ReadContext(ctx)
	}
	// Named before anything below is read: what changes from here on then makes
	// the next quiet refresh read the lists again.
	fingerprint := s.openingFingerprint(ctx)
	// The lists do not depend on each other, nor on the history.
	var (
		commits         []Commit
		commitsErr      error
		branches        []Branch
		remotes         []Remote
		modelStashes    []*models.StashEntry
		authors         map[string]stashAuthor
		modelTags       []*models.Tag
		worktrees       []Worktree
		modelSubmodules []*models.SubmoduleConfig
		workSnapshots   []WorkSnapshot
		fileRecoveries  []FileRecoveryRecord
		operations      []OperationRecord
		reflog          []Commit
		branchErr       error
		recoveryErr     error
		reflogErr       error
	)
	history := func() {
		read, err := s.openingCommits(ctx)
		if err != nil {
			commitsErr = fmt.Errorf("load recent commits: %w", err)
			return
		}
		if publish != nil && len(read) > 0 && ctx.Err() == nil {
			markStatsPending(read)
			publish(read)
			read = slices.Clone(read)
		}
		commits, commitsErr = s.withCommitLineStats(ctx, read)
	}
	reads := s.newReadGroup(9)
	if fastReads.Load() && !reads.inOrder {
		reads.Go(history)
	} else if history(); commitsErr != nil {
		return Snapshot{}, commitsErr
	}
	// done publishes the pages whose last list was just read. Each function
	// below fills its variables before it calls this.
	var partsMu sync.Mutex
	waiting := map[SnapshotPart]int{PartBranches: 2, PartStashes: 2, PartTags: 1, PartWorktrees: 1, PartSubmodules: 1, PartReflog: 2, PartJournal: 3}
	done := func(parts ...SnapshotPart) {
		if publishPart == nil {
			return
		}
		partsMu.Lock()
		defer partsMu.Unlock()
		for _, part := range parts {
			if waiting[part]--; waiting[part] > 0 || ctx.Err() != nil {
				continue
			}
			var read Snapshot
			switch part {
			case PartBranches:
				if branchErr != nil {
					continue
				}
				read.Branches, read.Remotes, read.Worktrees = branches, remotes, worktrees
			case PartStashes:
				read.Stashes = snapshotStashes(modelStashes, authors)
			case PartTags:
				read.Tags = snapshotTags(modelTags)
			case PartWorktrees:
				read.Worktrees = worktrees
			case PartSubmodules:
				read.Submodules = snapshotSubmodules(modelSubmodules)
			case PartReflog:
				read.Reflog, read.Operations = reflog, operations
			case PartJournal:
				read.Operations, read.WorkSnapshots, read.FileRecoveries = operations, workSnapshots, fileRecoveries
			}
			publishPart(part, read)
		}
	}
	reads.Go(func() { branches, remotes, branchErr = s.snapshotBranches(ctx); done(PartBranches) })
	reads.Go(func() { modelStashes = s.git.Loaders.StashLoader.GetStashEntries(""); done(PartStashes) })
	reads.Go(func() { authors = s.stashAuthors(); done(PartStashes) })
	reads.Go(func() { modelTags, _ = s.git.Loaders.TagLoader.GetTags(); done(PartTags) })
	reads.Go(func() {
		worktrees, _ = s.worktreeRows(ctx, core, deferLinked)
		done(PartWorktrees, PartBranches)
	})
	reads.Go(func() { modelSubmodules, _ = s.submoduleConfigs(nil); done(PartSubmodules) })
	reads.Go(func() { workSnapshots, _ = s.WorkSnapshots(ctx); done(PartJournal) })
	// Recovery discovery is ancillary like the V1 journal: an unreadable entry
	// must not make unrelated repository work unavailable. Restore still reads
	// the selected manifest explicitly and reports any failure to the user.
	reads.Go(func() { fileRecoveries, recoveryErr = s.ListFileRecovery(ctx); done(PartJournal) })
	reads.Go(func() { operations, _ = s.Operations(ctx); done(PartReflog, PartJournal) })
	reads.Go(func() { reflog, reflogErr = s.Reflog(ctx, SnapshotCommitLimit, 0); done(PartReflog) })
	if err := reads.Wait(); err != nil {
		return Snapshot{}, err
	}
	if commitsErr != nil {
		return Snapshot{}, commitsErr
	}
	if branchErr != nil {
		return Snapshot{}, fmt.Errorf("load branches: %w", branchErr)
	}
	if recoveryErr != nil {
		// An empty list is degraded metadata, not proof that recovery is
		// unnecessary. Leave restoration to the explicit per-manifest read and
		// retain an inspectable failure rather than silently dropping the error.
		s.commandLog.Record("File recovery metadata (degraded)", recoveryErr.Error(), true)
	}
	if reflogErr != nil && s.jj.enabled() {
		return Snapshot{}, reflogErr
	}

	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}
	details := Snapshot{
		Commits:        commits,
		Branches:       branches,
		Remotes:        remotes,
		Stashes:        snapshotStashes(modelStashes, authors),
		WorkSnapshots:  workSnapshots,
		FileRecoveries: fileRecoveries,
		Operations:     operations,
		Tags:           snapshotTags(modelTags),
		Worktrees:      worktrees,
		Submodules:     snapshotSubmodules(modelSubmodules),
		Reflog:         reflog,
	}
	if fingerprint != "" {
		s.keepDetails(fingerprint, details)
	}
	return details, nil
}

// RecentCommits reads up to limit commits reachable from any ref, newest
// first, skipping the newest skip. Git's log takes a count from the newest
// commit and no offset, so the skipped and wanted commits are read together,
// as FileCommits does.
func (s *gitSession) RecentCommits(ctx context.Context, limit, skip int) ([]Commit, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if limit <= 0 {
		return nil, fmt.Errorf("read recent commits: no limit chosen")
	}
	if skip < 0 {
		skip = 0
	}
	commits, err := s.snapshotCommits(ctx, limit, skip)
	if err != nil {
		return nil, fmt.Errorf("read recent commits: %w", err)
	}
	if len(commits) == 0 {
		return nil, nil
	}
	return s.withCommitLineStats(ctx, commits)
}

func (s *gitSession) snapshotBranches(ctx context.Context) ([]Branch, []Remote, error) {
	var modelBranches []*models.Branch
	var remoteBranches map[string][]*models.RemoteBranch
	var branchErr error
	reads := s.newReadGroup(8)
	if !s.jj.enabled() {
		reads.Go(func() { modelBranches, branchErr = s.localBranches() })
		reads.Go(func() { remoteBranches, _ = s.git.Loaders.RemoteLoader.GetRemoteBranchesByRemoteName() })
	}
	modelRemotes := s.git.Loaders.RemoteLoader.GetRemotes()
	remotes := make([]Remote, 0, len(modelRemotes))
	for _, remote := range modelRemotes {
		item := Remote{
			Name:     remote.Name,
			URLs:     redactURLs(remote.Urls),
			PushURLs: redactURLs(remote.PushUrls),
		}
		remotes = append(remotes, item)
	}

	if s.jj.enabled() {
		return s.jjBookmarks(ctx, remotes)
	}
	defaults := s.remoteDefaultBranches(remotes)
	if err := reads.Wait(); err != nil {
		return nil, nil, err
	}
	if branchErr != nil {
		return nil, nil, branchErr
	}
	branches := make([]Branch, 0, len(modelBranches))
	for _, branch := range modelBranches {
		branches = append(branches, snapshotBranch(branch))
	}

	for i := range remotes {
		item := &remotes[i]
		item.DefaultBranch = defaults[item.Name]
		for _, branch := range remoteBranches[item.Name] {
			item.Branches = append(item.Branches, RemoteBranch{Name: branch.Name, RemoteName: branch.RemoteName})
		}
	}
	return branches, remotes, nil
}

// snapshotCommits reads a page of the history: jj's log in a jj repository,
// else the commits reachable from any ref, newest first.
func (s *gitSession) snapshotCommits(ctx context.Context, limit, skip int) ([]Commit, error) {
	if s.jj.enabled() {
		return s.jjCommits(ctx, limit, skip)
	}
	modelCommits, err := s.recentCommits(limit + skip)
	if err != nil || skip >= len(modelCommits) {
		return []Commit{}, err
	}
	commits := make([]Commit, 0, len(modelCommits)-skip)
	for _, commit := range modelCommits[skip:] {
		commits = append(commits, snapshotCommit(commit))
	}
	return commits, nil
}

// Reflog reads a display page of HEAD's reference log, newest first. Git
// performs both the skip and limit, so opening an old page remains bounded.
func (s *gitSession) Reflog(ctx context.Context, limit, skip int) ([]Commit, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if limit <= 0 {
		return nil, fmt.Errorf("read reflog: no limit chosen")
	}
	if skip < 0 {
		skip = 0
	}
	if s.jj.enabled() {
		return s.jjOperations(ctx, limit, skip)
	}
	modelEntries, err := s.recentReflogPage(limit, skip)
	if err != nil {
		return nil, fmt.Errorf("read reflog: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	entries := make([]Commit, 0, len(modelEntries))
	for _, entry := range modelEntries {
		entries = append(entries, snapshotCommit(entry))
	}
	return entries, nil
}

// diffOptionArgs gives every patch read the same explicit whitespace and
// context behavior. Context zero is meaningful and must not become Git's
// default merely because the options' other field is false.
// diffFileListOptions keeps every path with tree-level changes in the file
// list, even when whitespace filtering gives it zero changed lines. Git
// 2.56.1 removes whitespace-only paths from name-status directly; older Git
// versions kept them. Numstat and patches still use the original options.
func diffFileListOptions(options DiffOptions) DiffOptions {
	options.IgnoreWhitespace = false
	return options
}

func diffOptionArgs(options DiffOptions) ([]string, error) {
	if options.ContextLines < 0 {
		return nil, fmt.Errorf("diff context cannot be negative")
	}
	args := []string{fmt.Sprintf("--unified=%d", options.ContextLines)}
	if options.IgnoreWhitespace {
		args = append(args, "--ignore-all-space")
	}
	return args, nil
}

// diffSummaryArgs are diffOptionArgs for a command that lists files or counts
// their lines. They leave out --unified, which makes Git print the whole patch
// after the summary: gigabytes between releases far apart.
func diffSummaryArgs(options DiffOptions) []string {
	if options.IgnoreWhitespace {
		return []string{"--ignore-all-space"}
	}
	return nil
}

func (s *gitSession) Diff(ctx context.Context, file File, options DiffOptions) (Diff, error) {
	if err := ctx.Err(); err != nil {
		return Diff{}, err
	}
	optionArgs, err := diffOptionArgs(options)
	if err != nil {
		return Diff{}, fmt.Errorf("load file diff: %w", err)
	}

	paths := fileNames(file)
	if s.jj.enabled() {
		revision := "@"
		if file.jjCommit != "" {
			revision = jjIDRevset(file.jjCommit)
		}
		diff, err := s.jjFileDiff(ctx, revision, paths, options, "Working copy")
		if err == nil && file.JJConflict && diff.Patch == "" {
			diff.NewText, err = s.jjRead(ctx, "file", "show", "-r", revision, "--", "root-file:"+jjQuote(file.Path))
		}
		return diff, err
	}
	if !file.Tracked && !file.Staged {
		// An untracked file has no side in the index to diff against, so git
		// is asked to compare it with /dev/null: the answer is the patch that
		// adds it, which is both what the pane shows and what a selection of
		// its lines is built from.
		args := append([]string{"git", "diff", "--no-index", "--no-color", "--no-ext-diff", "--no-textconv"}, optionArgs...)
		args = append(args, "--", "/dev/null")
		args = append(args, paths...)
		stdout, stderr, commandErr := s.output(s.cmd.New(args))
		outputBytes := []byte(diffText(string(stdout), string(stderr)))
		// A missing optional clean filter must not prevent the raw working-tree
		// file from being previewed. Preserve normal filter behavior when it is
		// available, and retry only the failed read with configured filters off.
		if commandErr != nil && isOptionalFilterStatsError(fmt.Errorf("%w: %s", commandErr, outputBytes)) {
			if configured, configErr := s.filterDisablingArgs(); configErr == nil {
				retry := append([]string{args[0]}, configured...)
				retry = append(retry, args[1:]...)
				stdout, stderr, commandErr = s.output(s.cmd.New(withoutLFSFilters(retry)))
				outputBytes = []byte(diffText(string(stdout), string(stderr)))
			}
		}
		if commandErr != nil {
			// Git uses status 1 to report that the two sides differ.
			if exitCode, ok := commandExitCode(commandErr); !ok || exitCode != 1 {
				return Diff{}, fmt.Errorf("load untracked file diff: %w: %s", commandErr, outputBytes)
			}
		}
		patch := string(outputBytes)
		if strings.TrimSpace(patch) != "" {
			return Diff{Patch: patch, Kind: "Untracked"}, nil
		}
		// An empty file has nothing for git to report, and a directory has no
		// content to show; reading the path tells the two apart as the pane
		// always has.
		content, err := s.fileService().ReadFile(s.joinPath(s.git.RepoPaths.WorktreePath(), file.Path))
		if err != nil {
			return Diff{}, fmt.Errorf("read untracked file: %w", err)
		}
		return Diff{NewText: string(content), Kind: "Untracked"}, nil
	}

	staged := file.Staged && !file.Unstaged
	args := append(optionArgs, "--")
	args = append(args, paths...)
	patch, err := s.git.Diff.GetDiff(staged, args...)
	if err != nil && isOptionalFilterStatsError(fmt.Errorf("%w: %s", err, patch)) {
		// A missing optional filter (git-lfs not on PATH) must not hide the
		// file's changes: read the same diff again with the filters off.
		retryArgs := []string{"git", "diff", "--no-ext-diff", "--no-color", "--submodule"}
		if staged {
			retryArgs = append(retryArgs, "--cached")
		}
		retryArgs = append(retryArgs, args...)
		if stdout, _, retryErr := s.readGit(retryArgs); retryErr == nil {
			patch, err = stdout, nil
		}
	}
	if err != nil {
		return Diff{}, fmt.Errorf("load file diff: %w", err)
	}
	kind := "Unstaged"
	if staged {
		kind = "Staged"
	}
	return Diff{Patch: patch, Kind: kind}, nil
}

// workingTreeLineStats reads the final HEAD-to-working-tree change. The two
// side-specific readers below use the same numstat parsing and rename handling.
func (s *gitSession) workingTreeLineStats(ctx context.Context) (map[string]commitLineStats, error) {
	return s.headLineStats(ctx, false)
}

func (s *gitSession) stagedLineStats(ctx context.Context) (map[string]commitLineStats, error) {
	return s.headLineStats(ctx, true)
}

func (s *gitSession) unstagedLineStats(ctx context.Context) (map[string]commitLineStats, error) {
	stats, err := s.diffLineStats(ctx, false, "")
	if isOptionalFilterStatsError(err) {
		return map[string]commitLineStats{}, nil
	}
	return stats, err
}

// isOptionalFilterStatsError distinguishes user-configured text filters that
// are absent or failing from object/history damage. Statistics for lines and
// per-file counters are optional, so those filters must not make the worktree
// unusable. A corrupt HEAD or missing object is deliberately not matched here.
func isOptionalFilterStatsError(err error) bool {
	if err == nil {
		return false
	}
	message := err.Error()
	for _, fragment := range []string{"filter-process", "clean filter", "smudge filter", "external filter"} {
		if strings.Contains(message, fragment) {
			return true
		}
	}
	return false
}

// headLineStats reads one side relative to HEAD. An unborn branch has no HEAD,
// so its empty tree is the equivalent base for files already added to its index.
func (s *gitSession) headLineStats(ctx context.Context, cached bool) (map[string]commitLineStats, error) {
	stats, headErr := s.diffLineStats(ctx, cached, "HEAD")
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if headErr == nil {
		return stats, nil
	}
	// A readable commit means HEAD itself was not the problem: another bad
	// object or read error must not turn into an everything-is-new diff.
	if _, err := s.runWithOutputContext(ctx, s.cmd.New([]string{"git", "rev-parse", "--verify", "HEAD"})); err == nil {
		if isOptionalFilterStatsError(headErr) {
			return map[string]commitLineStats{}, nil
		}
		return nil, headErr
	}
	// A detached damaged HEAD has no branch to fall back from either. Only a
	// symbolic branch whose ref does not exist yet is genuinely unborn.
	ref, err := s.runWithOutputContext(ctx, s.cmd.New([]string{"git", "symbolic-ref", "--quiet", "HEAD"}))
	if err != nil {
		return nil, headErr
	}
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, headErr
	}
	if _, err := s.runWithOutputContext(ctx, s.cmd.New([]string{"git", "show-ref", "--verify", "--quiet", ref})); err == nil {
		return nil, headErr
	}
	stats, emptyErr := s.diffLineStats(ctx, cached, models.EmptyTreeCommitHash)
	if emptyErr != nil {
		return nil, headErr
	}
	return stats, nil
}

// withoutLFSFilters keeps statistics reads independent of the optional
// git-lfs executable. Clearing the process/clean/smudge commands is required
// even with --no-textconv: Git can otherwise run filter-process for worktree
// and --no-index files. The overrides live only in this child Git invocation.
func withoutLFSFilters(args []string) []string {
	overrides := []string{
		args[0],
		"-c", "filter.lfs.required=false",
		"-c", "filter.lfs.process=",
		"-c", "filter.lfs.clean=",
		"-c", "filter.lfs.smudge=",
	}
	return append(overrides, args[1:]...)
}

func (s *gitSession) diffLineStatsArgs(cached bool, base string) []string {
	args := withoutLFSFilters([]string{
		"git", "diff", "--no-ext-diff", "--numstat", "-z",
		fmt.Sprintf("--find-renames=%d%%", s.renameSimilarityThreshold),
	})
	if cached {
		args = append(args, "--cached")
	}
	if base != "" {
		args = append(args, base)
	}
	return append(args, "--")
}

type statPathsKey struct{}

// WithStatPaths narrows the line counts a session reads to these paths, so
// counting again after a change to one file does not diff every changed file.
func WithStatPaths(ctx context.Context, paths []string) context.Context {
	return context.WithValue(ctx, statPathsKey{}, slices.Clone(paths))
}

func (s *gitSession) diffLineStats(ctx context.Context, cached bool, base string) (map[string]commitLineStats, error) {
	args := s.diffLineStatsArgs(cached, base)
	if paths, _ := ctx.Value(statPathsKey{}).([]string); len(paths) > 0 {
		args = append([]string{args[0], "--literal-pathspecs"}, append(args[1:], paths...)...)
	}
	cmd, err := s.commandContext(ctx, args)
	if err != nil {
		return nil, err
	}
	output, err := s.runWithOutputContext(ctx, cmd)
	if err != nil {
		failed := fmt.Errorf("%w: %s", err, strings.TrimSpace(output))
		// Git gives up on every count for one file it may not read. The counts
		// are only shown beside the names, so the list does without them.
		if _, denied := AsPermissionError(permissionFailure("git diff", failed)); denied {
			return map[string]commitLineStats{}, nil
		}
		return nil, failed
	}
	return parseCommitLineStats(output), nil
}

// untrackedLineStats counts a new regular file directly through the local/SFTP
// boundary. A separate git diff --no-index process for every untracked file
// makes a large worktree needlessly expensive to open and can invoke optional
// clean filters. Text added is newline-delimited lines, including a final line
// without a newline. Git's first-8000-bytes NUL check marks binary content, and
// canonical LFS pointers have no textual statistics. Directories, symlinks to
// directories, and other non-regular files have no line statistics of their own.
// maxUntrackedLineStatsBytes caps how large an untracked file may be before
// its line count is skipped entirely; counting build artifacts on every read
// is not worth the display value.
const maxUntrackedLineStatsBytes = 4 << 20

func (s *gitSession) untrackedLineStats(path string) (commitLineStats, error) {
	fullPath := s.joinPath(s.git.RepoPaths.WorktreePath(), path)
	info, err := s.fileService().Stat(fullPath)
	if err != nil {
		// Untracked-file counters are optional presentation data. A broken
		// link or unreadable metadata must not make the whole worktree fail.
		return commitLineStats{}, nil
	}
	if !info.Mode().IsRegular() {
		return commitLineStats{}, nil
	}
	size, modTime := info.Size(), info.ModTime()
	s.untrackedMu.Lock()
	cacheEntry, cached := s.untrackedStatsCache[fullPath]
	s.untrackedMu.Unlock()
	if cached && cacheEntry.size == size && cacheEntry.modTime.Equal(modTime) {
		return cacheEntry.stats, nil
	}
	if size > maxUntrackedLineStatsBytes {
		return commitLineStats{}, nil
	}
	file, err := s.fileService().Open(fullPath)
	if err != nil {
		return commitLineStats{}, nil
	}
	defer file.Close()
	stats, err := readUntrackedLineStats(file)
	if err != nil {
		// The status snapshot may race a delete, permission change, remote I/O
		// failure or short read. Skip that item; never veto repository opening.
		return commitLineStats{}, nil
	}
	s.untrackedMu.Lock()
	// The cache holds at most the number of files a snapshot counts, so a
	// working tree under that limit is read once, not on every refresh.
	if s.untrackedStatsCache == nil || len(s.untrackedStatsCache) >= MaxLineStatsFiles {
		s.untrackedStatsCache = make(map[string]untrackedStatsCacheEntry)
	}
	s.untrackedStatsCache[fullPath] = untrackedStatsCacheEntry{size: size, modTime: modTime, stats: stats}
	s.untrackedMu.Unlock()
	return stats, nil
}

func readUntrackedLineStats(reader io.Reader) (commitLineStats, error) {
	// Git treats a NUL in its first 8000 bytes as binary. Besides matching
	// that check, sniffing lets us avoid reading the rest of a large binary.
	sniff := make([]byte, 8000)
	n, err := io.ReadFull(reader, sniff)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return commitLineStats{}, err
	}
	sniff = sniff[:n]
	if bytes.IndexByte(sniff, 0) >= 0 {
		return commitLineStats{}, nil
	}
	if len(sniff) <= 4096 {
		if _, ok := parseLFSPointer(sniff); ok {
			return commitLineStats{}, nil
		}
	}
	added := bytes.Count(sniff, []byte{'\n'})
	last := byte(0)
	if n > 0 {
		last = sniff[n-1]
	}
	buffer := make([]byte, 64*1024)
	for {
		n, readErr := reader.Read(buffer)
		if n > 0 {
			chunk := buffer[:n]
			added += bytes.Count(chunk, []byte{'\n'})
			last = chunk[n-1]
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return commitLineStats{}, readErr
		}
	}
	if last != 0 && last != '\n' {
		added++
	}
	return commitLineStats{added: added}, nil
}

func snapshotStashes(modelStashes []*models.StashEntry, authors map[string]stashAuthor) []Stash {
	stashes := make([]Stash, 0, len(modelStashes))
	for _, stash := range modelStashes {
		item := Stash{Index: stash.Index, Name: stash.Name, Hash: stash.Hash, Recency: stash.Recency}
		if author, ok := authors[stash.Hash]; ok {
			item.AuthorName, item.AuthorEmail, item.UnixTimestamp = author.name, author.email, author.unix
		}
		stashes = append(stashes, item)
	}
	return stashes
}

func snapshotTags(modelTags []*models.Tag) []Tag {
	tags := make([]Tag, 0, len(modelTags))
	for _, tag := range modelTags {
		tags = append(tags, Tag{Name: tag.Name, Message: tag.Message})
	}
	return tags
}

func snapshotSubmodules(modelSubmodules []*models.SubmoduleConfig) []Submodule {
	submodules := make([]Submodule, 0, len(modelSubmodules))
	for _, submodule := range modelSubmodules {
		// The URL is .gitmodules' own text, where Git escapes each backslash of
		// a Windows path.
		url := strings.ReplaceAll(submodule.Url, `\\`, `\`)
		submodules = append(submodules, Submodule{Name: submodule.FullName(), Path: submodule.FullPath(), URL: RedactSecrets(url)})
	}
	return submodules
}

// SnapshotPart reads one list of the details by itself, with what its page
// shows beside it. The complete details read it again: they wait for the
// history and its line counts, which can take seconds.
func (s *gitSession) SnapshotPart(ctx context.Context, core Snapshot, part SnapshotPart) (Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}
	ctx = core.ReadContext(ctx)
	var out Snapshot
	var errs [3]error
	reads := s.newReadGroup(3)
	switch part {
	case PartBranches:
		reads.Go(func() { out.Branches, out.Remotes, errs[0] = s.snapshotBranches(ctx) })
		reads.Go(func() { out.Worktrees, errs[1] = s.worktreeRows(ctx, &core, true) })
	case PartStashes:
		var entries []*models.StashEntry
		var authors map[string]stashAuthor
		reads.Go(func() { entries = s.git.Loaders.StashLoader.GetStashEntries("") })
		reads.Go(func() { authors = s.stashAuthors() })
		if err := reads.Wait(); err != nil {
			return Snapshot{}, err
		}
		out.Stashes = snapshotStashes(entries, authors)
	case PartTags:
		tags, err := s.git.Loaders.TagLoader.GetTags()
		out.Tags, errs[0] = snapshotTags(tags), err
	case PartWorktrees:
		out.Worktrees, errs[0] = s.worktreeRows(ctx, &core, true)
	case PartSubmodules:
		configs, err := s.submoduleConfigs(nil)
		out.Submodules, errs[0] = snapshotSubmodules(configs), err
	case PartReflog:
		// What undoing the newest entry is called depends on the journal.
		reads.Go(func() { out.Reflog, errs[0] = s.Reflog(ctx, SnapshotCommitLimit, 0) })
		reads.Go(func() { out.Operations, errs[1] = s.Operations(ctx) })
	case PartJournal:
		reads.Go(func() { out.Operations, errs[0] = s.Operations(ctx) })
		reads.Go(func() { out.WorkSnapshots, errs[1] = s.WorkSnapshots(ctx) })
		reads.Go(func() { out.FileRecoveries, errs[2] = s.ListFileRecovery(ctx) })
	}
	if err := reads.Wait(); err != nil {
		return Snapshot{}, err
	}
	if err := errors.Join(errs[:]...); err != nil {
		return Snapshot{}, err
	}
	return out, ctx.Err()
}
