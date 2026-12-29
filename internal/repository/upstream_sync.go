package repository

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Clean Fork and upstream sync.
//
// A clean fork copies the upstream working tree at one commit into a brand new
// repository with a single root commit. No upstream commit, branch or tag is
// brought into the new repository. The upstream URL, branch and the commit
// that was copied are remembered in the local Git config:
//
//	mygo.upstream.url     - the upstream repository URL
//	mygo.upstream.branch  - the upstream branch that is followed
//	mygo.upstream.base    - the upstream commit last synchronised
//	mygo.upstream.pending - set while a sync waits for its conflicts to be committed
//
// Syncing later fetches the upstream branch into a temporary ref that is not
// shown as a branch, merges with the last synchronised upstream commit as the
// merge base (so the unrelated root is not a problem), commits the result as
// one ordinary commit on the user's branch, and then removes the temporary ref
// and the upstream objects again.

const (
	upstreamConfigURL     = "mygo.upstream.url"
	upstreamConfigBranch  = "mygo.upstream.branch"
	upstreamConfigBase    = "mygo.upstream.base"
	upstreamConfigPending = "mygo.upstream.pending"
)

// upstreamTempRef holds the fetched upstream branch only for the duration of a
// sync. It lives under refs/mygo, so it never appears among branches or tags.
const upstreamTempRef = "refs/mygo/upstream"

var (
	// ErrNoUpstreamSource says the repository was not created as a clean fork
	// and has no recorded upstream source to sync from.
	ErrNoUpstreamSource = errors.New("this repository has no upstream source recorded; create it with Clean Fork or set mygo.upstream.url, mygo.upstream.branch and mygo.upstream.base")
	// ErrCleanForkPublish says the local clean fork was created but publishing
	// it to GitHub failed. The local repository is usable and kept.
	ErrCleanForkPublish = errors.New("the local repository was created, but publishing it to GitHub failed")
	// ErrCleanForkRepoExists says a GitHub repository with the requested name
	// already exists; nothing was created on GitHub and nothing was pushed.
	ErrCleanForkRepoExists = errors.New("a GitHub repository with that name already exists")
	// ErrUpstreamConflicts means the sync stopped with conflicts that must be
	// resolved and committed before the sync can be finished.
	ErrUpstreamConflicts = errors.New("upstream sync has conflicts to resolve")
)

// CleanForkOptions describes a clean fork: the upstream source to copy, the
// local destination and the GitHub repository to create and push to.
type CleanForkOptions struct {
	URL         string
	Branch      string
	Destination string
	// GitHubRepo is "name" or "owner/name"; empty uses the upstream
	// repository's own name as a standalone repository under the signed-in
	// GitHub account.
	GitHubRepo string
	Private    bool
}

// CleanForkResult reports what a clean fork created.
type CleanForkResult struct {
	URL         string
	Branch      string
	Base        string
	Destination string
	Published   bool
	RemoteURL   string
}

// UpstreamInfo is the upstream source recorded in a repository's local config.
type UpstreamInfo struct {
	URL     string
	Branch  string
	Base    string
	Pending string
}

// UpstreamPreview describes what syncing the upstream source would do.
type UpstreamPreview struct {
	UpToDate  bool
	Base      string
	Latest    string
	Incoming  int
	Conflicts []string
}

// UpstreamSyncResult reports the outcome of a sync.
type UpstreamSyncResult struct {
	UpToDate  bool
	Clean     bool
	Finalized bool
	Base      string
	NewBase   string
	Commit    string
	Conflicts []string
}

// CleanFork creates a new repository at options.Destination containing the
// upstream working tree as one root commit. The upstream history is never
// copied. gh then creates a new standalone GitHub repository with the same
// name (or options.GitHubRepo when set), adds it as origin and pushes that
// single commit to it; GitHub's own fork feature is avoided because it copies
// the upstream history.
func CleanFork(ctx context.Context, options CleanForkOptions, report func(string)) (CleanForkResult, error) {
	return cleanFork(ctx, options, false, report)
}

// cleanFork implements CleanFork. allowLocalTransport is used by tests only.
func cleanFork(ctx context.Context, options CleanForkOptions, allowLocalTransport bool, report func(string)) (CleanForkResult, error) {
	if report == nil {
		report = func(string) {}
	}
	options.URL = strings.TrimSpace(options.URL)
	options.Branch = strings.TrimSpace(options.Branch)
	options.GitHubRepo = strings.TrimSpace(options.GitHubRepo)
	options.Destination = strings.TrimSpace(options.Destination)
	if err := validateCloneURL(options.URL, allowLocalTransport); err != nil {
		return CleanForkResult{}, err
	}
	repoName, nameErr := CloneRepositoryName(options.URL)
	if nameErr != nil || repoName == "" {
		repoName = "upstream"
	}
	if options.GitHubRepo == "" {
		options.GitHubRepo = repoName
	}
	if options.Branch != "" {
		if err := ValidateCloneBranch(options.Branch); err != nil {
			return CleanForkResult{}, err
		}
	}
	if options.Destination == "" {
		return CleanForkResult{}, errors.New("destination folder is required")
	}
	if err := ValidateCloneDestination(options.Destination); err != nil {
		return CleanForkResult{}, err
	}
	if existing, statErr := os.Lstat(options.Destination); statErr == nil {
		if !existing.IsDir() {
			return CleanForkResult{}, fmt.Errorf("destination %s already exists and is not a folder", options.Destination)
		}
		if entries, readErr := os.ReadDir(options.Destination); readErr != nil {
			return CleanForkResult{}, fmt.Errorf("inspect destination folder: %w", readErr)
		} else if len(entries) > 0 {
			return CleanForkResult{}, fmt.Errorf("destination folder %s already exists and is not empty", options.Destination)
		}
	} else if !os.IsNotExist(statErr) {
		return CleanForkResult{}, fmt.Errorf("inspect destination folder: %w", statErr)
	}
	if !validGitHubRepoName(options.GitHubRepo) {
		return CleanForkResult{}, fmt.Errorf("GitHub repository %q must be a name or owner/name", options.GitHubRepo)
	}
	if err := ctx.Err(); err != nil {
		return CleanForkResult{}, err
	}
	if !allowLocalTransport {
		// Check before making the local repository: an existing GitHub
		// repository must not leave a half-finished fork behind.
		if err := checkCleanForkGitHubRepoAvailable(ctx, options.GitHubRepo); err != nil {
			return CleanForkResult{}, err
		}
	}

	report("Resolving the upstream branch…")
	branch := options.Branch
	if branch == "" {
		resolved, err := upstreamDefaultBranch(ctx, options.URL)
		if err != nil {
			return CleanForkResult{}, err
		}
		branch = resolved
	}

	tempParent, err := os.MkdirTemp("", "lazygitgo-cleanfork-*")
	if err != nil {
		return CleanForkResult{}, err
	}
	defer os.RemoveAll(tempParent)

	report("Fetching the upstream source…")
	source := filepath.Join(tempParent, "source")
	cloneArgs := []string{"clone", "--quiet", "--depth", "1", "--no-tags", "--single-branch", "--branch", branch, "--", options.URL, source}
	if output, err := runUpstreamGit(ctx, "", cloneArgs...); err != nil {
		return CleanForkResult{}, fmt.Errorf("fetch upstream source: %w", gitCommandError(output, err))
	}
	sha, err := runUpstreamGit(ctx, source, "rev-parse", "HEAD")
	if err != nil {
		return CleanForkResult{}, fmt.Errorf("read upstream commit: %w", gitCommandError(sha, err))
	}
	sha = strings.TrimSpace(sha)

	report("Importing the working tree into a new repository…")
	if err := os.MkdirAll(options.Destination, 0o755); err != nil {
		return CleanForkResult{}, err
	}
	if err := copyWorkingTree(source, options.Destination); err != nil {
		return CleanForkResult{}, fmt.Errorf("import upstream files: %w", err)
	}

	if _, err := runUpstreamGit(ctx, options.Destination, "init"); err != nil {
		return CleanForkResult{}, fmt.Errorf("init repository: %w", gitCommandError(sha, err))
	}
	if _, err := runUpstreamGit(ctx, options.Destination, "symbolic-ref", "HEAD", "refs/heads/"+branch); err != nil {
		return CleanForkResult{}, fmt.Errorf("set initial branch: %w", gitCommandError(sha, err))
	}
	if err := ensureCommitIdentity(ctx, options.Destination); err != nil {
		return CleanForkResult{}, err
	}
	if _, err := runUpstreamGit(ctx, options.Destination, "add", "-A"); err != nil {
		return CleanForkResult{}, fmt.Errorf("stage upstream files: %w", gitCommandError(sha, err))
	}
	message := fmt.Sprintf("初始化：导入 %s 源码（不含上游历史提交）", repoName)
	if output, err := runUpstreamGit(ctx, options.Destination, "commit", "-m", message); err != nil {
		return CleanForkResult{}, fmt.Errorf("create initial commit: %w", gitCommandError(output, err))
	}
	if err := SetUpstreamInfo(options.Destination, UpstreamInfo{URL: options.URL, Branch: branch, Base: sha}); err != nil {
		return CleanForkResult{}, err
	}
	result := CleanForkResult{URL: options.URL, Branch: branch, Base: sha, Destination: options.Destination}

	if allowLocalTransport {
		report("Clean fork created.")
		return result, nil
	}

	report("Creating the GitHub repository and pushing…")
	if err := publishCleanFork(ctx, options.Destination, options.GitHubRepo, options.Private); err != nil {
		return result, fmt.Errorf("%w: %w", ErrCleanForkPublish, err)
	}
	result.Published = true
	report("Clean fork created and published.")
	return result, nil
}

func validGitHubRepoName(name string) bool {
	parts := strings.Split(name, "/")
	if len(parts) > 2 {
		return false
	}
	for _, part := range parts {
		if part == "" || strings.HasPrefix(part, "-") || strings.HasSuffix(part, ".") {
			return false
		}
		for _, r := range part {
			ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.'
			if !ok {
				return false
			}
		}
	}
	return true
}

// upstreamDefaultBranch reads the branch HEAD points at on the remote.
func upstreamDefaultBranch(ctx context.Context, url string) (string, error) {
	output, err := runUpstreamGit(ctx, "", "ls-remote", "--symref", url, "HEAD")
	if err != nil {
		return "", fmt.Errorf("read upstream HEAD: %w", gitCommandError(output, err))
	}
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) >= 3 && fields[0] == "ref:" && fields[2] == "HEAD" && strings.HasPrefix(fields[1], "refs/heads/") {
			return strings.TrimPrefix(fields[1], "refs/heads/"), nil
		}
	}
	return "", errors.New("could not determine the upstream default branch; enter the branch explicitly")
}

func copyWorkingTree(source, destination string) error {
	return filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		if relative == "." {
			return nil
		}
		// Never carry the upstream .git directory, including its history,
		// remotes, hooks and hooks' configuration.
		if relative == ".git" {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		target := filepath.Join(destination, relative)
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		switch {
		case info.IsDir():
			return os.MkdirAll(target, info.Mode().Perm())
		case info.Mode()&os.ModeSymlink != 0:
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			_ = os.Remove(target)
			return os.Symlink(link, target)
		case info.Mode().IsRegular():
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			in, err := os.Open(path)
			if err != nil {
				return err
			}
			defer in.Close()
			out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, info.Mode().Perm())
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, in); err != nil {
				out.Close()
				return err
			}
			return out.Close()
		default:
			return nil
		}
	})
}

func ensureCommitIdentity(ctx context.Context, dir string) error {
	for _, key := range []string{"user.name", "user.email"} {
		if value, err := runUpstreamGit(ctx, dir, "config", "--get", key); err == nil && strings.TrimSpace(value) != "" {
			continue
		}
		fallback := "lazygitGo"
		if key == "user.email" {
			fallback = "lazygitgo@localhost"
		}
		if _, err := runUpstreamGit(ctx, dir, "config", "--local", key, fallback); err != nil {
			return fmt.Errorf("configure commit identity: %w", err)
		}
	}
	return nil
}

// checkCleanForkGitHubRepoAvailable refuses the fork before local work when a
// GitHub repository with the same full name already exists. A missing gh is
// left to publishCleanFork so the existing "created locally, publish failed"
// path still applies.
func checkCleanForkGitHubRepoAvailable(ctx context.Context, repositoryName string) error {
	program, err := findHostingProgram("gh", currentHostingToolDirectories())
	if err != nil {
		return nil
	}
	if cleanForkGitHubRepoExists(ctx, program, repositoryName) {
		return fmt.Errorf("%w: %s", ErrCleanForkRepoExists, repositoryName)
	}
	return nil
}

// cleanForkGitHubRepoExists reports whether gh can already view the named
// repository. A bare name is resolved under the signed-in GitHub account,
// which is where gh repo create would place it.
func cleanForkGitHubRepoExists(ctx context.Context, program, repositoryName string) bool {
	fullName := strings.TrimSpace(repositoryName)
	if fullName == "" {
		return false
	}
	if !strings.Contains(fullName, "/") {
		login := currentGitHubLogin(ctx, program)
		if login == "" {
			return false
		}
		fullName = login + "/" + fullName
	}
	command := exec.CommandContext(ctx, program, "repo", "view", fullName, "--json", "nameWithOwner")
	configureBackgroundCommand(command)
	command.Env = withProgramDirectoryOnPath(os.Environ(), program)
	command.WaitDelay = 2 * time.Second
	return command.Run() == nil
}

// currentGitHubLogin returns the login of the account gh is signed in to.
func currentGitHubLogin(ctx context.Context, program string) string {
	command := exec.CommandContext(ctx, program, "api", "user", "--jq", ".login")
	configureBackgroundCommand(command)
	command.Env = withProgramDirectoryOnPath(os.Environ(), program)
	command.WaitDelay = 2 * time.Second
	var output bytes.Buffer
	command.Stdout = &output
	command.Stderr = io.Discard
	if err := command.Run(); err != nil {
		return ""
	}
	return strings.TrimSpace(output.String())
}

func publishCleanFork(ctx context.Context, dir, repositoryName string, private bool) error {
	program, err := findHostingProgram("gh", currentHostingToolDirectories())
	if err != nil {
		return errors.New("gh was not found; install GitHub CLI and run 'gh auth login'")
	}
	if cleanForkGitHubRepoExists(ctx, program, repositoryName) {
		return fmt.Errorf("%w: %s", ErrCleanForkRepoExists, repositoryName)
	}
	visibility := "--public"
	if private {
		visibility = "--private"
	}
	args := []string{"repo", "create", repositoryName, visibility, "--source", dir, "--remote", "origin", "--push"}
	command := exec.CommandContext(ctx, program, args...)
	command.Dir = dir
	configureBackgroundCommand(command)
	command.Env = withProgramDirectoryOnPath(os.Environ(), program)
	var output bytes.Buffer
	command.Stdout = &output
	command.Stderr = &output
	command.WaitDelay = 2 * time.Second
	if err := command.Run(); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		text := strings.TrimSpace(sanitizeCloneDiagnostic(output.String()))
		if strings.Contains(strings.ToLower(text), "already exists") {
			return fmt.Errorf("%w: %s", ErrCleanForkRepoExists, repositoryName)
		}
		if text == "" {
			return err
		}
		return fmt.Errorf("%s", text)
	}
	return nil
}

// SetUpstreamInfo writes the upstream source settings into the repository's
// local Git config. An empty field is removed.
func SetUpstreamInfo(dir string, info UpstreamInfo) error {
	ctx := context.Background()
	for _, pair := range []struct{ key, value string }{
		{upstreamConfigURL, strings.TrimSpace(info.URL)},
		{upstreamConfigBranch, strings.TrimSpace(info.Branch)},
		{upstreamConfigBase, strings.TrimSpace(info.Base)},
		{upstreamConfigPending, strings.TrimSpace(info.Pending)},
	} {
		var err error
		if pair.value == "" {
			_, err = runUpstreamGit(ctx, dir, "config", "--local", "--unset", pair.key)
			if err != nil && !isUnsetMissingKey(err) {
				return fmt.Errorf("save upstream setting %s: %w", pair.key, err)
			}
		} else {
			_, err = runUpstreamGit(ctx, dir, "config", "--local", pair.key, pair.value)
			if err != nil {
				return fmt.Errorf("save upstream setting %s: %w", pair.key, err)
			}
		}
	}
	return nil
}

func isUnsetMissingKey(err error) bool {
	return err != nil && strings.Contains(err.Error(), "exit status 5")
}

func setUpstreamConfigValue(ctx context.Context, dir, key, value string) error {
	args := []string{"config", "--local"}
	if value == "" {
		args = append(args, "--unset", key)
	} else {
		args = append(args, key, value)
	}
	output, err := runUpstreamGit(ctx, dir, args...)
	if err != nil {
		if value == "" && isUnsetMissingKey(err) {
			return nil
		}
		return fmt.Errorf("save upstream setting %s: %w", key, gitCommandError(output, err))
	}
	return nil
}

// ReadUpstreamInfo reads the recorded upstream source from a repository.
func ReadUpstreamInfo(dir string) (UpstreamInfo, error) {
	var info UpstreamInfo
	ctx := context.Background()
	get := func(key string) string {
		value, err := runUpstreamGit(ctx, dir, "config", "--local", "--get", key)
		if err != nil {
			return ""
		}
		return strings.TrimSpace(value)
	}
	info.URL = get(upstreamConfigURL)
	info.Branch = get(upstreamConfigBranch)
	info.Base = get(upstreamConfigBase)
	info.Pending = get(upstreamConfigPending)
	if info.URL == "" || info.Branch == "" || info.Base == "" {
		return info, ErrNoUpstreamSource
	}
	return info, nil
}

func upstreamLatest(ctx context.Context, url, branch string) (string, error) {
	output, err := runUpstreamGit(ctx, "", "ls-remote", url, "refs/heads/"+branch)
	if err != nil {
		return "", fmt.Errorf("read upstream branch: %w", gitCommandError(output, err))
	}
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) >= 2 && fields[1] == "refs/heads/"+branch {
			return fields[0], nil
		}
	}
	return "", fmt.Errorf("upstream branch %q was not found", branch)
}

func fetchUpstreamTemp(ctx context.Context, dir string, info UpstreamInfo) error {
	args := []string{"fetch", "--no-tags", "--force", info.URL, "+refs/heads/" + info.Branch + ":" + upstreamTempRef}
	if output, err := runUpstreamGit(ctx, dir, args...); err != nil {
		return fmt.Errorf("fetch upstream: %w", gitCommandError(output, err))
	}
	return nil
}

func upstreamBaseAvailable(ctx context.Context, dir, base string) bool {
	_, err := runUpstreamGit(ctx, dir, "cat-file", "-e", base+"^{commit}")
	return err == nil
}

// PreviewUpstream reports what syncing the recorded upstream source into the
// current branch would do. It fetches the upstream branch into the temporary
// ref only; the working tree, index and branches are left untouched.
func PreviewUpstream(ctx context.Context, dir string) (UpstreamPreview, error) {
	info, err := ReadUpstreamInfo(dir)
	if err != nil {
		return UpstreamPreview{}, err
	}
	preview := UpstreamPreview{Base: info.Base}
	latest, err := upstreamLatest(ctx, info.URL, info.Branch)
	if err != nil {
		return preview, err
	}
	preview.Latest = latest
	if info.Pending == "" && latest == info.Base {
		preview.UpToDate = true
		return preview, nil
	}
	if err := fetchUpstreamTemp(ctx, dir, info); err != nil {
		return preview, err
	}
	if info.Pending == "" {
		// A preview alone must not leave upstream commits or objects behind.
		// While conflicts are pending the temporary ref is kept until the
		// sync is finalised so index blobs cannot be pruned prematurely.
		defer cleanupUpstreamTemp(context.Background(), dir)
	}
	base := info.Base
	if info.Pending != "" {
		base = info.Pending
	}
	if !upstreamBaseAvailable(ctx, dir, base) {
		return preview, fmt.Errorf("the recorded upstream base %s is not in the fetched upstream history; upstream may have been rewritten", shortSHA(base))
	}
	if output, err := runUpstreamGit(ctx, dir, "rev-list", "--count", base+".."+upstreamTempRef); err == nil {
		fmt.Sscanf(strings.TrimSpace(output), "%d", &preview.Incoming)
	}
	args := []string{"merge-tree", "--write-tree", "--name-only", "--allow-unrelated-histories", "--merge-base=" + base, "HEAD", upstreamTempRef}
	output, err := runUpstreamGit(ctx, dir, args...)
	if err != nil && !isMergeTreeConflictOutput(output) {
		return preview, fmt.Errorf("check upstream merge: %w", gitCommandError(output, err))
	}
	preview.Conflicts = parseMergeTreeConflictPaths(output)
	return preview, nil
}

func isMergeTreeConflictOutput(output string) bool {
	lines := strings.Split(output, "\n")
	return len(lines) > 0 && len(strings.TrimSpace(lines[0])) == 40 && !strings.Contains(output, "fatal:")
}

func parseMergeTreeConflictPaths(output string) []string {
	lines := strings.Split(strings.TrimRight(output, "\n"), "\n")
	if len(lines) == 0 || len(strings.TrimSpace(lines[0])) != 40 {
		return nil
	}
	var paths []string
	for _, line := range lines[1:] {
		line = strings.TrimSpace(line)
		if line == "" {
			break
		}
		if len(line) == 40 && strings.Trim(line, "0123456789abcdef") == "" {
			continue
		}
		if strings.HasPrefix(line, "CONFLICT") || strings.HasPrefix(line, "Auto-merging") {
			continue
		}
		paths = append(paths, line)
	}
	return paths
}

func shortSHA(sha string) string {
	if len(sha) > 9 {
		return sha[:9]
	}
	return sha
}

// SyncUpstream merges the latest upstream code into the current branch as one
// ordinary commit on top of the user's own history. The recorded base is the
// upstream commit last synchronised, used as the merge base even though the
// upstream history is not part of the branch's ancestry.
//
// With conflicts the working tree and index are left in the conflicted state
// for the ordinary conflict tools; the pending commit is remembered and the
// next call finalises it after the user commits the resolved result.
func SyncUpstream(ctx context.Context, dir string) (UpstreamSyncResult, error) {
	info, err := ReadUpstreamInfo(dir)
	if err != nil {
		return UpstreamSyncResult{}, err
	}
	result := UpstreamSyncResult{Base: info.Base, NewBase: info.Pending}
	if info.Pending != "" {
		conflicts, err := unmergedPaths(ctx, dir)
		if err != nil {
			return result, err
		}
		if len(conflicts) > 0 {
			result.NewBase = info.Pending
			result.Conflicts = conflicts
			return result, ErrUpstreamConflicts
		}
		if err := requireCleanWorktree(ctx, dir, "提交已解决的冲突后再完成上游同步"); err != nil {
			return result, err
		}
		if err := setUpstreamConfigValue(ctx, dir, upstreamConfigBase, info.Pending); err != nil {
			return result, err
		}
		if err := setUpstreamConfigValue(ctx, dir, upstreamConfigPending, ""); err != nil {
			return result, err
		}
		cleanupUpstreamTemp(ctx, dir)
		result.Finalized = true
		result.Base = info.Pending
		result.NewBase = info.Pending
		return result, nil
	}

	if err := requireCleanWorktree(ctx, dir, "提交或暂存当前更改后再同步上游代码"); err != nil {
		return result, err
	}
	latest, err := upstreamLatest(ctx, info.URL, info.Branch)
	if err != nil {
		return result, err
	}
	result.NewBase = latest
	if latest == info.Base {
		cleanupUpstreamTemp(ctx, dir)
		result.UpToDate = true
		return result, nil
	}
	if err := fetchUpstreamTemp(ctx, dir, info); err != nil {
		return result, err
	}
	if !upstreamBaseAvailable(ctx, dir, info.Base) {
		return result, fmt.Errorf("the recorded upstream base %s is not in the fetched upstream history; upstream may have been rewritten", shortSHA(info.Base))
	}

	// merge-recursive takes an explicit base, which lets an unrelated
	// upstream history be merged as if the recorded base were shared. It
	// updates the working tree and index without creating a commit or a
	// MERGE_HEAD, so the resolved result commits as one ordinary commit.
	output, mergeErr := runUpstreamGit(ctx, dir, "merge-recursive", info.Base, "--", "HEAD", upstreamTempRef)
	conflicts, conflictErr := unmergedPaths(ctx, dir)
	if conflictErr != nil {
		return result, conflictErr
	}
	if mergeErr != nil && len(conflicts) == 0 {
		return result, fmt.Errorf("merge upstream: %w", gitCommandError(output, mergeErr))
	}
	if len(conflicts) > 0 {
		if err := setUpstreamConfigValue(ctx, dir, upstreamConfigPending, latest); err != nil {
			return result, err
		}
		result.Conflicts = conflicts
		return result, ErrUpstreamConflicts
	}

	staged, err := runUpstreamGit(ctx, dir, "diff", "--cached", "--name-only")
	if err != nil {
		return result, fmt.Errorf("inspect merged changes: %w", gitCommandError(staged, err))
	}
	if strings.TrimSpace(staged) != "" {
		subject := fmt.Sprintf("同步官方代码 %s", shortSHA(latest))
		if commitOut, err := runUpstreamGit(ctx, dir, "commit", "-m", subject); err != nil {
			return result, fmt.Errorf("commit upstream sync: %w", gitCommandError(commitOut, err))
		}
		if head, err := runUpstreamGit(ctx, dir, "rev-parse", "HEAD"); err == nil {
			result.Commit = strings.TrimSpace(head)
		}
	}
	if err := setUpstreamConfigValue(ctx, dir, upstreamConfigBase, latest); err != nil {
		return result, err
	}
	_ = setUpstreamConfigValue(ctx, dir, upstreamConfigPending, "")
	cleanupUpstreamTemp(ctx, dir)
	result.Clean = true
	return result, nil
}

func unmergedPaths(ctx context.Context, dir string) ([]string, error) {
	output, err := runUpstreamGit(ctx, dir, "diff", "--name-only", "--diff-filter=U")
	if err != nil {
		return nil, fmt.Errorf("list conflicts: %w", gitCommandError(output, err))
	}
	var paths []string
	for _, line := range strings.Split(output, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			paths = append(paths, line)
		}
	}
	return paths, nil
}

func requireCleanWorktree(ctx context.Context, dir, hint string) error {
	output, err := runUpstreamGit(ctx, dir, "status", "--porcelain", "--untracked-files=no")
	if err != nil {
		return fmt.Errorf("inspect working tree: %w", gitCommandError(output, err))
	}
	if strings.TrimSpace(output) != "" {
		return fmt.Errorf("%s", hint)
	}
	return nil
}

func cleanupUpstreamTemp(ctx context.Context, dir string) {
	_, _ = runUpstreamGit(ctx, dir, "update-ref", "-d", upstreamTempRef)
	// Drop only the temporary ref's own reflog instead of expiring the user's
	// reflogs, then prune the upstream objects that became unreachable.
	if gitDir, err := runUpstreamGit(ctx, dir, "rev-parse", "--absolute-git-dir"); err == nil {
		gitDir = strings.TrimSpace(gitDir)
		if gitDir != "" {
			_ = os.Remove(filepath.Join(gitDir, "logs", "refs", "mygo", "upstream"))
		}
	}
	_, _ = runUpstreamGit(ctx, dir, "gc", "--prune=now", "--quiet")
}

// upstreamRefExists reports whether the temporary upstream ref is present, for
// diagnostics and tests.
func upstreamRefExists(ctx context.Context, dir string) bool {
	_, err := runUpstreamGit(ctx, dir, "rev-parse", "--verify", "--quiet", upstreamTempRef)
	return err == nil
}

func gitCommandError(output string, err error) error {
	text := strings.TrimSpace(sanitizeCloneDiagnostic(output))
	if text == "" {
		return err
	}
	return fmt.Errorf("%w: %s", err, text)
}

// runUpstreamGit runs git in dir (or the process directory when dir is empty)
// and returns its combined output. Arguments are passed without a shell.
func runUpstreamGit(ctx context.Context, dir string, args ...string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	full := make([]string, 0, len(args)+2)
	if dir != "" {
		full = append(full, "-C", dir)
	}
	full = append(full, args...)
	command := exec.CommandContext(ctx, "git", full...)
	configureBackgroundCommand(command)
	command.WaitDelay = 2 * time.Second
	var output bytes.Buffer
	command.Stdout = &output
	command.Stderr = &output
	err := command.Run()
	if ctxErr := ctx.Err(); ctxErr != nil {
		return output.String(), ctxErr
	}
	return output.String(), err
}
