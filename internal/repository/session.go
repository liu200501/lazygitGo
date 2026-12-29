package repository

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"

	"github.com/jesseduffield/lazygit/pkg/commands"
	"github.com/jesseduffield/lazygit/pkg/commands/git_commands"
	"github.com/jesseduffield/lazygit/pkg/commands/oscommands"
)

type gitSession struct {
	// jj is set when the repository is a colocated jj repository and the user
	// lets jj read it. Nil in sessions that tests build by hand.
	jj                *jjState
	denied            *permissionTracker
	sshTrackingBranch atomic.Pointer[string] // hint for parallel lookup; never a source of branch identity
	// hostingHints are web addresses of the repository's remotes that the user
	// confirmed, which name the hosting provider when the remote URLs do not.
	// deferCommitStats makes commit reads skip the line-count read: commits
	// arrive with StatsPending set, and the caller asks CommitLineStats for the
	// ones it shows. See SetDeferCommitStats.
	deferCommitStats atomic.Bool
	// Only the last complete negative co-author scan is needed by paging.
	noCoAuthors atomic.Pointer[emptyCoAuthorScan]
	// lineSeen are the commits the line history read last gave (line_history_blame.go).
	lineSeen lineHistorySeen
	// fileTrace holds the names of the file whose history was read last.
	fileTrace fileTraceMemo
	// topologicalHistory makes the all-refs commit reads order parents after all
	// their children, which the Graph needs. Off, Git stops after the newest
	// commits instead of walking the whole history first. See
	// SetTopologicalHistory.
	topologicalHistory atomic.Bool
	// recentMemo holds the last all-refs commit read, to hand out again while
	// no ref has moved.
	recentMemo recentCommitsMemo
	// dateOrderCommits reads commits like the session's own loader, but in Git's
	// default newest-first order.
	dateOrderCommits *git_commands.CommitLoader
	hostingHintsMu   sync.Mutex
	hostingHints     []string
	// hostingEnv carries the user's saved hosting-CLI credentials. No token in it
	// is ever sent to another machine: see withoutSecrets.
	hostingEnv []string
	// hostingProvider is the provider of a host the user connected in the app.
	hostingProvider PullRequestProvider
	// route is the way the requests take from a repository on another machine.
	route      hostingRoute
	git        *commands.GitCommand
	commandLog *CommandLog
	// detailsMu guards the quiet-refresh Details cache: the lists only change
	// when refs, the bisect state, the safety journal or the worktree list do,
	// so an unchanged fingerprint lets SnapshotQuiet reuse them verbatim.
	detailsMu              sync.Mutex
	lastDetailsFingerprint string
	lastDetails            Snapshot
	// cmd builds the commands the library has no plain wrapper for, such as
	// a non-interactive rebase, which must not run this app as its editor.
	cmd oscommands.ICmdObjBuilder
	// mainBranches supports branch metadata. commitMainBranches is deliberately
	// empty: the commit loaders otherwise calculate reachability statuses the
	// app's Commit model does not retain.
	mainBranches       *git_commands.MainBranches
	commitMainBranches *git_commands.MainBranches
	// prefetched is the history being read ahead of the first details.
	prefetched atomic.Pointer[commitPrefetch]
	// reviewMu keeps a read-modify-write of the repository's review file together.
	reviewMu sync.Mutex
	// commitStatsReadMu lets one line-statistics read run at a time, so views
	// asking for the same commits share it. commitTotalsMu only guards the cache,
	// and is never held over Git: listing commits looks in it.
	commitStatsReadMu sync.Mutex
	commitTotalsMu    sync.Mutex
	commitTotals      map[string]commitLineStats
	commitTotalsOrder []string // the cached hashes, oldest first
	// Remote identity is optional for ordinary local sessions. owner is the
	// session's pool lease (or another lifecycle owner), not necessarily client.
	sshClient *sshworkspace.Client
	remote    *sshCmdObjRunner
	location  workspace.Location
	files     sessionFiles
	owner     io.Closer
	closeOnce sync.Once
	closeErr  error
	// Keep numstat's rename detection identical to the commit file loader's.
	renameSimilarityThreshold int
	// untrackedStatsCache memoizes per-file line counts for untracked files
	// across snapshots; entries are keyed by path and validated by size and
	// modification time, so saving a file re-reads it and nothing else.
	untrackedMu         sync.Mutex
	untrackedStatsCache map[string]untrackedStatsCacheEntry
	sshUntrackedCache   map[string]sshUntrackedCount
	// fileHashes remembers the object ID of each file a recovery snapshot has
	// already hashed, validated by size, mode and modification time, so the
	// several scans one action makes read only the files that changed.
	fileHashMu sync.Mutex
	fileHashes map[string]fileHashEntry
	// objectMemo remembers which Git object a given tree listing or metadata
	// blob produced. Git names an object by its content, so the same input is
	// the same object and need not be written again for each scan.
	objectMemoMu sync.Mutex
	objectMemo   map[[32]byte]objectMemoEntry
	// foundObjects are the index payloads seen in the repository since foundObjectsAt.
	foundObjects   map[string]struct{}
	foundObjectsAt time.Time
	// writtenScopes are the capture policies of the latest recovery points this
	// session wrote, by the hash of the point.
	writtenScopes map[string]workspaceArchiveScope
	// recoveryReads holds the recovery points an Undo in progress has read.
	recoveryReads atomic.Pointer[recoveryReads]
}

// untrackedStatsCacheEntry is one memoized untracked file line count.
type untrackedStatsCacheEntry struct {
	size    int64
	modTime time.Time
	stats   commitLineStats
}

func (s *gitSession) CommandLog() *CommandLog { return s.commandLog }

// SnapshotQuiet reads the branch and the working tree like CoreSnapshot and
// rebuilds the deferred history lists only when their fingerprint changed
// since the last read. Ambient refreshes call it instead of Snapshot so an
// idle repository pays four small Git reads instead of the full details.
// Current worktree counters always come from this refresh's core.
func (s *gitSession) SnapshotQuiet(ctx context.Context) (Snapshot, error) {
	core, err := s.CoreSnapshot(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	fingerprint, fpErr := "", errFingerprintNeedsGit
	if fastReads.Load() {
		fingerprint, fpErr = s.detailsFiles()
	}
	if fpErr != nil {
		fingerprint, fpErr = s.detailsFingerprint(core.ReadContext(ctx))
	}
	if fpErr == nil {
		fingerprint = s.detailsDigest(fingerprint)
	}
	if fpErr == nil {
		s.detailsMu.Lock()
		cached, last := s.lastDetailsFingerprint == fingerprint, s.lastDetails
		s.detailsMu.Unlock()
		if cached {
			last.Worktrees = slices.Clone(last.Worktrees)
			for i := range last.Worktrees {
				if canReuseWorktreeStatus(&last.Worktrees[i], &core) {
					setCurrentWorktreeStatus(&last.Worktrees[i], core)
				}
			}
			return core.WithDetails(last), nil
		}
	}
	details, err := s.WorkspaceDetails(ctx, core, nil)
	if err != nil {
		return Snapshot{}, err
	}
	if fpErr == nil {
		s.keepDetails(fingerprint, details)
	}
	return core.WithDetails(details), nil
}

// keepDetails keeps the lists for the quiet refreshes, under the fingerprint
// taken before they were read.
func (s *gitSession) keepDetails(fingerprint string, details Snapshot) {
	s.detailsMu.Lock()
	defer s.detailsMu.Unlock()
	s.lastDetails, s.lastDetailsFingerprint = details, fingerprint
}

// detailsDigest is a fingerprint, with the journals added, in 32 bytes. Only
// equality is ever asked of it, so a repository with very many refs need not
// keep the whole text.
func (s *gitSession) detailsDigest(fingerprint string) string {
	digest := sha256.Sum256([]byte(fingerprint + s.recordsFingerprint()))
	return string(digest[:])
}

// recordsFingerprint names the journal and recovery records and the submodule
// configuration. It never reads record bodies — only their names, sizes and
// modification times.
func (s *gitSession) recordsFingerprint() string {
	var b strings.Builder
	writeDirFingerprint := func(dir string) {
		infos, err := s.fileService().ReadDir(dir)
		if err != nil {
			// A missing directory is a stable state; other failures degrade
			// the fingerprint to what the refs prove and may recompute details
			// unnecessarily, never hide a journal change.
			fmt.Fprintf(&b, "dir:%s:%s\x00", dir, err)
			return
		}
		for _, info := range infos {
			fmt.Fprintf(&b, "%s:%d:%d\x00", info.Name(), info.Size(), info.ModTime().UnixNano())
		}
	}
	// Recovery refs are refs and are covered above; the durable journals are
	// directories of JSON records.
	writeDirFingerprint(s.journalDir())
	writeDirFingerprint(s.joinPath(s.fileRecoveryRoot(), "manifest"))
	// Submodule configuration only moves when .gitmodules does.
	if info, err := s.fileService().Stat(s.joinPath(s.git.RepoPaths.WorktreePath(), ".gitmodules")); err == nil {
		fmt.Fprintf(&b, "gitmodules:%d:%d\x00", info.Size(), info.ModTime().UnixNano())
	}
	return b.String()
}

// detailsFingerprint names everything DetailsSnapshot derives from beyond the
// working tree and what recordsFingerprint covers: only one line per ref.
func (s *gitSession) detailsFingerprint(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	var b strings.Builder
	refs, err := s.cmd.New([]string{"git", "for-each-ref", "--sort=refname",
		"--format=%(refname) %(objectname)"}).RunWithOutput()
	if err != nil {
		return "", err
	}
	b.WriteString(refs)
	// Detached HEAD moves no ref, so the resolved commit is fingerprinted on
	// its own. An attached branch tip already moved with HEAD.
	head, err := s.cmd.New([]string{"git", "rev-parse", "--verify", "HEAD"}).RunWithOutput()
	if err != nil {
		return "", err
	}
	b.WriteString(head)
	if s.jj.enabled() {
		// A new working-copy commit or a jj-only rewrite moves no Git ref.
		operation, err := s.jjOperationID(ctx)
		if err != nil {
			return "", err
		}
		b.WriteString(operation)
	}
	// A bisect in progress rewrites the commit HEAD points at without moving
	// any ref; the log's size growth fingerprints its advancement.
	bisect, err := s.cmd.New([]string{"git", "bisect", "log"}).RunWithOutput()
	if err == nil {
		b.WriteString(bisect)
	} else {
		b.WriteString("bisect:idle\x00")
	}
	// Remotes and the branches' upstreams live in the repository's config, not
	// in a ref: a remote added without a fetch moves no ref at all. A config
	// without any of them exits 1, which is the same stable state.
	if config, err := s.cmd.New([]string{"git", "config", "--local", "--get-regexp", `^(remote|branch)\.`}).RunWithOutput(); err == nil {
		b.WriteString(config)
	} else {
		b.WriteString("config:none\x00")
	}
	// Renaming a stash keeps its commit, so refs/stash does not move: its
	// reflog messages are what change.
	if stashes, err := s.cmd.New([]string{"git", "reflog", "show", "--format=%H %gs", "refs/stash"}).RunWithOutput(); err == nil {
		b.WriteString(stashes)
	} else {
		b.WriteString("stash:none\x00")
	}
	// The worktree list carries each worktree's checked-out commit, which
	// pins a detached worktree that the refs cannot see. Linked worktrees'
	// own statuses are not fingerprinted.
	worktrees, err := s.cmd.New([]string{"git", "worktree", "list", "--porcelain"}).RunWithOutput()
	if err != nil {
		return "", err
	}
	b.WriteString(worktrees)
	return b.String(), nil
}

// Snapshot retains the complete read used by actions and refreshes. Opening
// a real repository uses CoreSnapshot and DetailsSnapshot separately instead.
func (s *gitSession) Snapshot(ctx context.Context) (Snapshot, error) {
	core, err := s.CoreSnapshot(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	details, err := s.detailsSnapshot(ctx, &core, nil, nil, false)
	if err != nil {
		return Snapshot{}, err
	}
	return core.WithDetails(details), nil
}

// CoreSnapshot reads only what the first Changes screen needs: the current
// branch, an operation in progress, and the working tree. In particular it
// does not wait for history, tags, remotes or the reflog.
// MaxLineStatsFiles is the changed-file count above which a snapshot leaves
// per-file line counts at zero rather than computing them.
const MaxLineStatsFiles = 5000

func (s *gitSession) CoreSnapshot(ctx context.Context) (Snapshot, error) {
	return s.coreSnapshot(ctx, false)
}

// OpeningSnapshot lets the window display the file list before diffing
// tracked files and reading untracked contents for their line counts.
func (s *gitSession) OpeningSnapshot(ctx context.Context) (Snapshot, error) {
	return s.coreSnapshot(ctx, true)
}

func (s *gitSession) coreSnapshot(ctx context.Context, deferFileStats bool) (Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}
	if s.jj.enabled() {
		return s.jjCoreSnapshot(ctx, deferFileStats)
	}

	var lookupBranch, upstreamConfig string
	// A lookup that failed leaves no configuration, which is then read again.
	var upstream safego.Group
	startLookup := func(branch string) {
		lookupBranch = branch
		upstream.Go(func() { upstreamConfig = s.readUpstreamConfig(ctx, branch) })
	}
	if hint := s.sshTrackingBranch.Load(); hint != nil {
		startLookup(*hint)
	} else if deferFileStats && s.remote == nil && s.sshClient == nil {
		// Use the local worktree HEAD only as a hint. Git status below is
		// authoritative if checkout raced the read or HEAD uses another format.
		path := filepath.Join(s.git.RepoPaths.WorktreeGitDirPath(), "HEAD")
		if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() && info.Size() < 4096 {
			if data, err := os.ReadFile(path); err == nil {
				if name, ok := strings.CutPrefix(strings.TrimSpace(string(data)), "ref: refs/heads/"); ok && name != "" {
					startLookup(name)
				}
			}
		}
	}
	defer func() { _ = upstream.Wait() }()
	status, statusNote, err := s.readStatus(ctx, git_commands.GetStatusFileOptions{Background: true}, true)
	if err != nil {
		return Snapshot{}, fmt.Errorf("load working-tree status: %w", err)
	}
	branch, head, headHash := status.branch, "", status.oid
	if headHash == "(initial)" {
		headHash = ""
	}
	detached := branch == "(detached)" || branch == "HEAD"
	if detached {
		if s.sshClient == nil {
			info, err := s.git.Branch.CurrentBranchInfo()
			if err != nil {
				return Snapshot{}, fmt.Errorf("read current branch: %w", err)
			}
			branch, detached = info.DisplayName, info.DetachedHead
			if detached {
				head = info.RefName
			}
		} else {
			branch, head = headHash, headHash
		}
	}

	// A warm SSH session can look up the last tracking branch concurrently
	// with status. A checkout or upstream change always uses the new header.
	if s.sshClient != nil {
		if status.upstream == "" {
			s.sshTrackingBranch.Store(nil)
		} else if lookupBranch != status.branch {
			_ = upstream.Wait()
			startLookup(status.branch)
			name := strings.Clone(status.branch)
			s.sshTrackingBranch.Store(&name)
		}
	}
	workingTreeState := s.workingTreeState()
	operation := ""
	var operationState *OperationState
	if workingTreeState.Any() {
		operation = workingTreeState.Effective().CommandName()
	}
	// A Custom Patch history edit also has a durable post-rebase index/stash
	// stop. Always consult the model so that stop remains recoverable after a
	// restart even though Git no longer reports an active rebase.
	warnings := []string{}
	state, stateErr := s.readOperationState(ctx, workingTreeState)
	if stateErr != nil {
		// The safety journal may be unreadable (for example when .git/lazygitgo
		// is not). The repository is still openable; only the inline
		// operation indicator and journal-driven recovery are unavailable,
		// and the caller is told to warn the user.
		warnings = append(warnings, "Repository operations could not be read ("+stateErr.Error()+")")
	}
	if state.Type != OperationTypeNone {
		operation = string(state.Type)
		operationState = &state
	}

	// Snapshots run unattended and the filesystem watcher observes .git. Keep
	// optional locks disabled so status does not refresh the index through an
	// index.lock file and mistake its own housekeeping for an external change.
	if statusNote != "" {
		warnings = append(warnings, statusNote)
	}
	files := make([]File, len(status.files))
	for i, modelFile := range status.files {
		files[i] = snapshotFile(modelFile)
	}
	s.markReplayed(ctx, files)
	countFiles := len(files) > 0 && len(files) <= MaxLineStatsFiles
	if countFiles && !deferFileStats {
		err = s.fillFileLineStats(ctx, files)
	}
	_ = upstream.Wait()
	if ctx.Err() != nil {
		return Snapshot{}, ctx.Err()
	}
	if err != nil {
		return Snapshot{}, err
	}
	// Bisect state rides along with every snapshot so the History view can
	// show or hide its banner without a separate probe. A read failure must
	// not fail the snapshot: treat it as "no bisect".
	bisectState, _ := s.BisectState(ctx)
	if warning := s.jj.fallbackWarning(); warning != "" {
		warnings = append(warnings, warning)
	}
	var headBranch *Branch
	if !detached {
		if s.sshClient == nil && status.upstream != "" && (lookupBranch != status.branch || upstreamConfig == "") {
			upstreamConfig = s.readUpstreamConfig(ctx, status.branch)
		}
		headBranch = status.headBranch(upstreamConfig)
	}
	return Snapshot{
		HeadBranch:        headBranch,
		Root:              s.git.RepoPaths.WorktreePath(),
		Branch:            branch,
		Head:              head,
		HeadHash:          headHash,
		Unborn:            status.oid == "(initial)",
		Files:             files,
		FileStatsDeferred: deferFileStats && countFiles,
		partialUntracked:  status.partialUntracked,
		Operation:         operation,
		OperationState:    operationState,
		Bisect:            bisectState,
		Warnings:          warnings,
	}, nil
}

// OpeningFileStats enriches a private copy while the window displays the list.
func (s *gitSession) OpeningFileStats(ctx context.Context, files []File) ([]File, error) {
	result := slices.Clone(files)
	if s.jj.enabled() {
		return result, s.jjFillFileStats(ctx, result)
	}
	if err := s.fillFileLineStats(ctx, result); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *gitSession) fillFileLineStats(ctx context.Context, files []File) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(files) == 0 || len(files) > MaxLineStatsFiles {
		return nil
	}
	// Lazygit's status loader leaves line counts at zero. One batch numstat
	// from HEAD to the working tree counts the final content accurately even
	// when staged and unstaged edits overlap; adding the two diffs separately
	// would double-count or credit edits that the worktree later reversed.
	needsTrackedStats := false
	needsSideStats := false
	hasUntracked := false
	for _, file := range files {
		if file.Tracked || file.Staged {
			needsTrackedStats = true
		} else {
			hasUntracked = true
		}
		if file.Staged && file.Unstaged && !file.HasMergeConflicts {
			needsSideStats = true
		}
	}
	var host sshFileStats
	if hasUntracked && s.sshClient != nil && s.sshClient.Python3Available(ctx) {
		host = s.readSSHFileStats(ctx, files, needsTrackedStats, needsSideStats)
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	type diffStats struct {
		counts map[string]commitLineStats
		err    error
	}
	var trackedStats, stagedStats, unstagedStats diffStats
	var diffs sync.WaitGroup
	readStats := func(result *diffStats, needed bool, output []byte, fallback func(context.Context) (map[string]commitLineStats, error)) {
		if !needed {
			return
		}
		if output != nil {
			result.counts = parseCommitLineStats(string(output))
			return
		}
		load := func() {
			defer safego.Catch(&result.err)
			result.counts, result.err = fallback(ctx)
		}
		// A partially staged file needs three independent diffs. They can
		// share one SSH connection and pay the channel latency together.
		if s.sshClient != nil && needsSideStats {
			diffs.Go(load)
		} else {
			load()
		}
	}
	readStats(&trackedStats, needsTrackedStats, host.Total, s.workingTreeLineStats)
	readStats(&stagedStats, needsSideStats, host.Staged, s.stagedLineStats)
	readStats(&unstagedStats, needsSideStats, host.Unstaged, s.unstagedLineStats)
	diffs.Wait()
	if err := ctx.Err(); err != nil {
		return err
	}
	if trackedStats.err != nil {
		return fmt.Errorf("load tracked line statistics: %w", trackedStats.err)
	}
	if stagedStats.err != nil {
		return fmt.Errorf("load staged line statistics: %w", stagedStats.err)
	}
	if unstagedStats.err != nil {
		return fmt.Errorf("load unstaged line statistics: %w", unstagedStats.err)
	}
	for i := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		file := &files[i]
		if !file.Tracked && !file.Staged && host.counts != nil {
			file.LinesAdded = host.counts[file.Path].Lines
			file.LinesDeleted = 0
		} else if !file.Tracked && !file.Staged {
			stat, err := s.untrackedLineStats(file.Path)
			if err != nil {
				return fmt.Errorf("load line statistics for %s: %w", file.Path, err)
			}
			file.LinesAdded = stat.added
			file.LinesDeleted = stat.deleted
		} else {
			stat := trackedStats.counts[file.Path]
			file.LinesAdded = stat.added
			file.LinesDeleted = stat.deleted
		}
		if file.Staged && file.Unstaged && !file.HasMergeConflicts {
			staged := stagedStats.counts[file.Path]
			file.StagedLinesAdded = staged.added
			file.StagedLinesDeleted = staged.deleted
			unstaged := unstagedStats.counts[file.Path]
			file.UnstagedLinesAdded = unstaged.added
			file.UnstagedLinesDeleted = unstaged.deleted
		}
	}
	return nil
}

// DetailsSnapshot reads the lists that are not needed to make the working
// tree useful. Snapshot and progressive opening attach them to a core with
// WithDetails rather than duplicating their installation rules.
func (s *gitSession) DetailsSnapshot(ctx context.Context) (Snapshot, error) {
	return s.DetailsSnapshotWithCommitPage(ctx, nil)
}

func (s *gitSession) DetailsSnapshotWithCommitPage(ctx context.Context, publish func([]Commit)) (Snapshot, error) {
	return s.detailsSnapshot(ctx, nil, publish, nil, false)
}

func (s *gitSession) WorkspaceDetails(ctx context.Context, core Snapshot, publish func([]Commit)) (Snapshot, error) {
	return s.detailsSnapshot(ctx, &core, publish, nil, true)
}

// DetailsByPart is WorkspaceDetails that also hands over the list of each page
// as soon as it is read, from any goroutine. See StreamsDetails.
func (s *gitSession) DetailsByPart(ctx context.Context, core Snapshot, publish func([]Commit), part func(SnapshotPart, Snapshot)) (Snapshot, error) {
	return s.detailsSnapshot(ctx, &core, publish, part, true)
}

// StreamsDetails says whether all pages are read at once, so that none gains by
// a read of its own.
func (s *gitSession) StreamsDetails() bool {
	return fastReads.Load() && s.sshClient == nil && s.remote == nil && !s.jj.enabled()
}
