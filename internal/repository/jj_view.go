package repository

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// A view token pins reads of mutable jj names to the operation that supplied
// the snapshot. Explicit commit IDs already identify immutable versions.
type repositoryViewKey struct{}
type jjView struct{ operation, head string }

func (s Snapshot) ReadContext(ctx context.Context) context.Context {
	if s.jjOperation == "" {
		return ctx
	}
	return context.WithValue(ctx, repositoryViewKey{}, jjView{s.jjOperation, s.HeadHash})
}

func (s *gitSession) jjRead(ctx context.Context, args ...string) (string, error) {
	view, _ := ctx.Value(repositoryViewKey{}).(jjView)
	operation := view.operation
	if operation == "" {
		operation = "@"
	}
	return s.jjOutput(ctx, append([]string{"--at-operation=" + operation, "--ignore-working-copy"}, args...)...)
}

func (s *gitSession) jjSearchCommits(ctx context.Context, filter CommitFilter) ([]Commit, error) {
	if filter.Limit <= 0 {
		return nil, fmt.Errorf("search commits: no limit chosen")
	}
	since, until, err := commitFilterBounds(filter)
	if err != nil {
		return nil, err
	}
	query := strings.TrimSpace(filter.Query)
	if filter.OnlyCommit && query != "" {
		revset := jjIDRevset(query)
		if revset == "" {
			return nil, nil
		}
		entries, err := s.jjLog(ctx, revset, 2)
		if err != nil || len(entries) != 1 {
			return nil, err
		}
		return []Commit{entries[0].commit()}, nil
	}

	scope := "visible()"
	raw := strings.TrimSpace(filter.Raw)
	if raw != "" {
		// The user's own revset stands in for the branch and the base.
		scope = raw
	} else if branch := strings.TrimSpace(filter.Branch); branch != "" {
		scope = jjBranchRevset(branch)
	} else if filter.Order == CommitOrderDefault {
		value, err := s.jjRead(ctx, "config", "get", "revsets.log")
		if err != nil {
			return nil, err
		}
		scope = strings.TrimSpace(value)
	}
	scope = jjWalkRevset(filter, scope)
	parts := []string{"(" + scope + ")", "visible()", "~root()"}
	if filter.Walk == WalkMerges {
		parts = append(parts, "merges()")
	} else if filter.NoMerges {
		parts = append(parts, "~merges()")
	}
	if author := strings.TrimSpace(filter.Author); author != "" {
		pattern := "substring-i:" + jjQuote(author)
		parts = append(parts, "(author_name("+pattern+") | author_email("+pattern+"))")
	}
	if path := strings.Trim(strings.TrimSpace(filter.Path), "/"); path != "" {
		pattern := "root:" + jjQuote(path) + " | glob:" + jjQuote("**/"+path) + " | glob:" + jjQuote("**/"+path+"/**")
		parts = append(parts, "files("+pattern+")")
	}
	if !since.IsZero() {
		parts = append(parts, "committer_date(after:"+jjQuote(since.UTC().Format(time.RFC3339))+")")
	}
	if !until.IsZero() {
		// The upper bound used by Git is inclusive to the second.
		parts = append(parts, "committer_date(before:"+jjQuote(until.Add(time.Second).UTC().Format(time.RFC3339))+")")
	}
	if query == "" {
		entries, err := s.jjLog(ctx, strings.Join(parts, " & "), filter.Limit)
		return jjEntryCommits(entries), err
	}
	// A short ID can be ambiguous and can also occur as ordinary prose.
	// Resolve it independently so an ambiguous prefix cannot fail text search.
	var pinned []Commit
	if id := jjIDRevset(query); len(query) >= 4 && id != "" && strings.TrimSpace(filter.Path) == "" {
		entries, err := s.jjLog(ctx, strings.Join(append(parts, id), " & "), 2)
		if err == nil && len(entries) == 1 {
			pinned = jjEntryCommits(entries)
		}
	}
	parts = append(parts, "description(substring-i:"+jjQuote(query)+")")
	entries, err := s.jjLog(ctx, strings.Join(parts, " & "), filter.Limit)
	if err != nil {
		return nil, err
	}
	return pinCommitsFirst(pinned, jjEntryCommits(entries), filter.Limit), nil
}

// jjWalkRevset narrows scope to what the filter's base and way of walking leave.
func jjWalkRevset(filter CommitFilter, scope string) string {
	if strings.TrimSpace(filter.Raw) == "" {
		bases := strings.Fields(filter.Base)
		if len(bases) > 0 && filter.Walk == WalkAncestryPath {
			scope = "(" + scope + ") & (" + strings.TrimPrefix(jjRefRevset(bases[0]), "::") + ")::"
		}
		for i, base := range bases {
			history := "(" + jjRefRevset(base) + ")"
			if i == 0 && filter.Symmetric {
				scope = "((" + scope + ") ~ " + history + ") | (" + history + " ~ (" + scope + "))"
				break
			}
			scope = "(" + scope + ") ~ " + history
		}
	}
	if filter.Walk == WalkFirstParent {
		scope = "(" + scope + ") & first_ancestors(heads(" + scope + "))"
	}
	return scope
}

func jjBranchRevset(branch string) string {
	if branch == "@" || branch == "HEAD" {
		return "::@"
	}
	if remote, ok := strings.CutPrefix(branch, "refs/remotes/"); ok {
		name, bookmark, _ := strings.Cut(remote, "/")
		return "::remote_bookmarks(exact:" + jjQuote(bookmark) + ", remote=exact:" + jjQuote(name) + ")"
	}
	if tag, ok := strings.CutPrefix(branch, "refs/tags/"); ok {
		return "::tags(exact:" + jjQuote(tag) + ")"
	}
	if local, ok := strings.CutPrefix(branch, "refs/heads/"); ok {
		return "::bookmarks(exact:" + jjQuote(local) + ")"
	}
	// Git's name~3, which the fields offer as an example: jj has no such form.
	if name, steps, ok := strings.Cut(branch, "~"); ok && name != "" {
		if n, err := strconv.Atoi(cmp.Or(steps, "1")); err == nil && n >= 0 && n < 1<<30 {
			from := strings.TrimPrefix(jjRefRevset(name), "::")
			return "::roots(first_ancestors(" + from + ", " + strconv.Itoa(n+1) + "))"
		}
	}
	local := "bookmarks(exact:" + jjQuote(branch) + "), tags(exact:" + jjQuote(branch) + ")"
	// A bookmark may look like an ID, so the ID comes last.
	if id := jjIDRevset(branch); id != "" && len(branch) >= 7 {
		local += ", " + id
	}
	if remote, bookmark, ok := strings.Cut(branch, "/"); ok {
		return "::coalesce(" + local + ", remote_bookmarks(exact:" + jjQuote(bookmark) + ", remote=exact:" + jjQuote(remote) + "))"
	}
	return "::coalesce(" + local + ")"
}

func jjIDRevset(id string) string {
	if id == "" {
		return ""
	}
	if strings.Trim(id, "0123456789abcdefABCDEF") == "" {
		return "commit_id(" + jjQuote(strings.ToLower(id)) + ")"
	}
	if strings.Trim(strings.ToLower(id), "zyxwvutsrqponmlk") == "" {
		return "change_id(" + jjQuote(strings.ToLower(id)) + ")"
	}
	return ""
}

func jjQuote(value string) string {
	return "\"" + jjStringEscapes.Replace(value) + "\""
}

var jjStringEscapes = strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "\n", "\\n", "\r", "\\r", "\t", "\\t")

func (s *gitSession) jjFileDiff(ctx context.Context, revision string, paths []string, options DiffOptions, kind string) (Diff, error) {
	if options.ContextLines < 0 {
		return Diff{}, fmt.Errorf("diff context cannot be negative")
	}
	args := []string{"diff", "--git", "--context", strconv.Itoa(options.ContextLines), "-r", revision}
	if options.IgnoreWhitespace {
		args = append(args, "--ignore-all-space")
	}
	args = append(args, "--")
	for _, path := range paths {
		args = append(args, "root-file:"+jjQuote(path))
	}
	patch, err := s.jjRead(ctx, args...)
	return Diff{Patch: patch, Kind: kind}, err
}

const jjDiffFilesTemplate = `self.diff().files().map(|file|
	"{\"path\":" ++ json(file.path()) ++ ",\"previous\":" ++ json(file.source().path()) ++
	",\"status\":" ++ json(file.status_char()) ++ ",\"conflict\":" ++ json(file.target().conflict()) ++ "}\n"
).join("")`

const jjConflictedFilesTemplate = `self.conflicted_files().map(|file|
	"{\"path\":" ++ json(file.path()) ++ ",\"status\":\"M\",\"conflict\":true}\n"
).join("")`

const jjDiffStatsTemplate = `self.diff().stat().files().map(|file|
	"{\"path\":" ++ json(file.path()) ++ ",\"added\":" ++ json(file.lines_added()) ++
	",\"removed\":" ++ json(file.lines_removed()) ++ "}\n"
).join("")`

type jjFileEntry struct {
	Path, Previous, Status string
	Conflict               bool
	Added, Removed         int
}

func (s *gitSession) jjFiles(ctx context.Context, revision, template string) ([]jjFileEntry, error) {
	output, err := s.jjRead(ctx, "log", "--no-graph", "-r", revision, "-T", template)
	if err != nil {
		return nil, err
	}
	return parseJSONLines[jjFileEntry](output)
}

func (s *gitSession) jjCoreSnapshot(ctx context.Context, deferFileStats bool) (Snapshot, error) {
	warning, err := s.jjSnapshot(ctx)
	// A workspace whose change was rewritten elsewhere can still be read, so
	// that it can be brought up to date from here.
	stale := errors.Is(err, errJJStale)
	if stale {
		warning, err = errJJStale.Error(), nil
	}
	if err != nil {
		return Snapshot{}, fmt.Errorf("record the jj working copy: %w", err)
	}
	operation, err := s.jjOperationID(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	snapshot := Snapshot{Root: s.git.RepoPaths.WorktreePath(), Head: "@", jjOperation: operation, JJStale: stale}
	if warning != "" {
		snapshot.Warnings = []string{warning}
	}
	ctx = snapshot.ReadContext(ctx)
	snapshot.Branch, snapshot.HeadHash, snapshot.JJDescription, err = s.jjHeadLabel(ctx)
	if err != nil {
		return Snapshot{}, fmt.Errorf("read the jj working copy: %w", err)
	}
	snapshot.JJWorkspaces, err = s.JJWorkspaces(ctx)
	if err != nil {
		return Snapshot{}, fmt.Errorf("list jj workspaces: %w", err)
	}
	entries, err := s.jjFiles(ctx, "@", jjDiffFilesTemplate+" ++ "+jjConflictedFilesTemplate)
	if err != nil {
		return Snapshot{}, fmt.Errorf("list jj working-copy files: %w", err)
	}
	seen := make(map[string]bool, len(entries))
	for _, entry := range entries {
		if seen[entry.Path] {
			continue
		}
		seen[entry.Path] = true
		file := File{
			Path: entry.Path, Status: entry.Status, Unstaged: true, Tracked: true,
			Added: entry.Status == "A", Deleted: entry.Status == "D",
			JJConflict: entry.Conflict, jjCommit: snapshot.HeadHash,
		}
		if entry.Previous != entry.Path {
			file.PreviousPath = entry.Previous
		}
		snapshot.Files = append(snapshot.Files, file)
	}
	snapshot.FileStatsDeferred = deferFileStats && len(snapshot.Files) > 0 && len(snapshot.Files) <= MaxLineStatsFiles
	if !deferFileStats {
		err = s.jjFillFileStats(ctx, snapshot.Files)
	}
	return snapshot, err
}

func (s *gitSession) jjFillFileStats(ctx context.Context, files []File) error {
	if len(files) == 0 || len(files) > MaxLineStatsFiles {
		return nil
	}
	stats, err := s.jjFileStats(ctx, jjIDRevset(files[0].jjCommit))
	if err != nil {
		return err
	}
	for i, file := range files {
		stat := stats[file.Path]
		files[i].LinesAdded, files[i].LinesDeleted = stat.Added, stat.Deleted
		files[i].UnstagedLinesAdded, files[i].UnstagedLinesDeleted = stat.Added, stat.Deleted
	}
	return nil
}

func (s *gitSession) jjFileStats(ctx context.Context, revset string) (map[string]CommitLineCount, error) {
	entries, err := s.jjFiles(ctx, revset, jjDiffStatsTemplate)
	if err != nil {
		return nil, err
	}
	stats := make(map[string]CommitLineCount, len(entries))
	for _, entry := range entries {
		stats[entry.Path] = CommitLineCount{Added: entry.Added, Deleted: entry.Removed}
	}
	return stats, nil
}

func (s *gitSession) jjCommitFiles(ctx context.Context, commit Commit) ([]CommitFile, error) {
	template := jjDiffFilesTemplate
	if commit.Conflict {
		template += " ++ " + jjConflictedFilesTemplate
	}
	entries, err := s.jjFiles(ctx, jjIDRevset(commit.Hash), template)
	if err != nil {
		return nil, err
	}
	files := make([]CommitFile, 0, len(entries))
	seen := make(map[string]bool, len(entries))
	for _, entry := range entries {
		if seen[entry.Path] {
			continue
		}
		seen[entry.Path] = true
		file := CommitFile{Path: entry.Path, Status: entry.Status}
		if entry.Previous != entry.Path {
			file.PreviousPath = entry.Previous
		}
		files = append(files, file)
	}
	return files, nil
}

func commitUsesJJDiff(commit Commit) bool {
	return commit.WorkingCopy || commit.Conflict || len(commit.Parents) > 1
}

// OperationID identifies a jj repository operation independently of a commit.
type OperationID string

// ReflogID identifies either a jj operation or a Git reflog entry's commit.
func (c Commit) ReflogID() string {
	if c.OperationID() != "" {
		return string(c.OperationID())
	}
	return c.Hash
}

type OperationDetailsSession interface {
	OperationDetails(context.Context, OperationID) (string, error)
}

func (s *gitSession) OperationDetails(ctx context.Context, id OperationID) (string, error) {
	if !s.jj.enabled() || id == "" || strings.Trim(string(id), "0123456789abcdef") != "" {
		return "", fmt.Errorf("read jj operation: invalid ID")
	}
	return s.jjRead(ctx, "op", "show", "--no-graph", "--summary", string(id))
}

// jjHistoryChangeCandidates lists, newest first, the commit IDs a code search
// reads in a jj repository: the non-merge commits of the chosen history. The
// list is the cursor, so later pages walk the same commits.
func (s *gitSession) jjHistoryChangeCandidates(ctx context.Context, query HistoryChangeQuery) (string, error) {
	scope := "visible()"
	if !query.AllBranches {
		ref := strings.TrimSpace(query.Ref)
		switch from, to, ranged := strings.Cut(ref, ".."); {
		case ref == "" || ref == "HEAD":
			value, err := s.jjRead(ctx, "config", "get", "revsets.log")
			if err != nil {
				return "", err
			}
			scope = strings.TrimSpace(value)
		case ranged:
			if from == "" || to == "" || strings.HasPrefix(from, "-") || strings.HasPrefix(to, "-") {
				return "", fmt.Errorf("invalid revision %q", ref)
			}
			scope = "(" + jjRefRevset(to) + ") ~ (" + jjRefRevset(from) + ")"
		default:
			if strings.HasPrefix(ref, "-") {
				return "", fmt.Errorf("invalid revision %q", ref)
			}
			scope = jjRefRevset(ref)
		}
	}
	parts := []string{"(" + scope + ")", "visible()", "~root()"}
	if !query.Since.IsZero() {
		parts = append(parts, "committer_date(after:"+jjQuote(query.Since.UTC().Format(time.RFC3339))+")")
	}
	if !query.Until.IsZero() {
		parts = append(parts, "committer_date(before:"+jjQuote(query.Until.UTC().Format(time.RFC3339))+")")
	}
	return s.jjRead(ctx, "log", "--no-graph", "-r", strings.Join(parts, " & "), "-T", `commit_id ++ "\n"`)
}

// jjRefRevset is the history up to a ref: a commit or change ID, or a name.
func jjRefRevset(ref string) string {
	if len(ref) >= 4 {
		if id := jjIDRevset(ref); id != "" {
			return "::" + id
		}
	}
	return jjBranchRevset(ref)
}

// Resolve each endpoint once, including the conflict bit. Git can compare
// ordinary trees by hash, but sees jj's storage format for unresolved trees.
func (s *gitSession) jjCompareRevisions(ctx context.Context, from, to string) (string, string, bool, error) {
	if !s.jj.enabled() {
		return from, to, false, nil
	}
	native := false
	resolve := func(ref string) (string, error) {
		ref = strings.TrimSpace(ref)
		if ref == "" || strings.HasPrefix(ref, "-") {
			return "", fmt.Errorf("invalid revision %q", ref)
		}
		if revset := jjCompareRevset(ref); revset != "" {
			id, conflict, err := s.jjResolveOne(ctx, ref, revset)
			if err != nil || id != "" {
				native = native || conflict || id == jjRootCommit
				return id, err
			}
		}
		// Retain Git revision expressions like HEAD~2.
		if err := s.rejectAmbiguousRef(ref); err != nil {
			return "", err
		}
		if id, err := s.gitText("rev-parse", "--verify", "--end-of-options", ref+"^{commit}"); err == nil {
			native = true
			return strings.TrimSpace(id), nil
		}
		// What neither names, jj reads as a revset.
		id, conflict, err := s.jjResolveOne(ctx, ref, ref)
		var several *AmbiguousRevisionError
		if errors.As(err, &several) {
			return "", err
		}
		if err != nil || id == "" {
			return "", fmt.Errorf("invalid revision %q", ref)
		}
		native = native || conflict || id == jjRootCommit
		return id, nil
	}
	from, err := resolve(from)
	if err != nil {
		return "", "", false, err
	}
	to, err = resolve(to)
	return from, to, native, err
}

// AmbiguousRevisionError is an expression that names several commits. The
// candidates let the user say which one they meant.
type AmbiguousRevisionError struct {
	Expression string
	Candidates []Commit
	More       bool
}

func (e *AmbiguousRevisionError) Error() string {
	return fmt.Sprintf("%s names more than one commit in jj; choose one", e.Expression)
}

const jjCandidateLimit = 20

// jjResolveOne is the commit a revset names: "" when it names none, and an
// AmbiguousRevisionError when it names several.
func (s *gitSession) jjResolveOne(ctx context.Context, expression, revset string) (string, bool, error) {
	entries, err := s.jjLog(ctx, revset, jjCandidateLimit+1)
	if err != nil {
		return "", false, err
	}
	switch len(entries) {
	case 0:
		return "", false, nil
	case 1:
		return entries[0].Commit.CommitID, entries[0].Conflict, nil
	}
	failure := &AmbiguousRevisionError{Expression: expression, More: len(entries) > jjCandidateLimit}
	failure.Candidates = jjEntryCommits(entries[:min(len(entries), jjCandidateLimit)])
	return "", false, failure
}

// jjCompareRevset is the revset for a ref the user typed, or "" when it is
// not a name jj resolves on its own.
func jjCompareRevset(ref string) string {
	switch {
	case ref == "" || strings.HasPrefix(ref, "-"):
		return ""
	case ref == "@" || ref == "HEAD":
		return "@"
	case strings.HasPrefix(ref, "@-") && strings.Trim(ref[1:], "-") == "":
		return ref
	case strings.HasPrefix(ref, "refs/"):
		return strings.TrimPrefix(jjBranchRevset(ref), "::")
	}
	if len(ref) >= 4 {
		if id := jjIDRevset(ref); id != "" {
			return id
		}
	}
	revset := "bookmarks(exact:" + jjQuote(ref) + "), tags(exact:" + jjQuote(ref) + ")"
	if name, remote, ok := strings.Cut(ref, "@"); ok && name != "" && remote != "" {
		revset += ", remote_bookmarks(exact:" + jjQuote(name) + ", remote=exact:" + jjQuote(remote) + ")"
	}
	if remote, bookmark, ok := strings.Cut(ref, "/"); ok {
		revset += ", remote_bookmarks(exact:" + jjQuote(bookmark) + ", remote=exact:" + jjQuote(remote) + ")"
	}
	return "coalesce(" + revset + ")"
}

// jjFileCommitsFollowingRenames lists a file's commits as Git does, across
// renames, and gives each its jj identity. The working-copy commit is a Git
// commit too, so Git walks `@` and the extra commits instead of HEAD, and all
// of their ancestors are visible in jj. It reports false when Git cannot
// answer, and the caller reads the path without following renames.
func (s *gitSession) jjFileCommitsFollowingRenames(ctx context.Context, path string, refs []string, limit, skip int) ([]Commit, bool) {
	head, err := s.jjRead(ctx, "log", "--no-graph", "-r", "@", "-T", "commit_id")
	if err != nil || strings.TrimSpace(head) == "" {
		return nil, false
	}
	walk := make([]string, 0, len(refs))
	for _, ref := range refs {
		if ref == "HEAD" {
			ref = strings.TrimSpace(head)
		}
		walk = append(walk, ref)
	}
	found, err := s.fileCommitsWithin(ctx, path, walk, limit+skip, skip)
	if err != nil {
		return nil, false
	}
	if len(found) == 0 {
		return nil, true
	}
	ids := make([]string, 0, len(found))
	for _, commit := range found {
		ids = append(ids, "commit_id("+jjQuote(commit.Hash)+")")
	}
	entries, err := s.jjLog(ctx, strings.Join(ids, " | "), len(found))
	if err != nil {
		return nil, false
	}
	byHash := make(map[string]Commit, len(entries))
	for _, commit := range jjEntryCommits(entries) {
		byHash[commit.Hash] = commit
	}
	commits := make([]Commit, 0, len(found))
	for _, commit := range found {
		if known, ok := byHash[commit.Hash]; ok {
			commits = append(commits, known)
		}
	}
	return commits, true
}
