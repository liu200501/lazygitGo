package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
	"github.com/jesseduffield/lazygit/pkg/commands"
	"github.com/jesseduffield/lazygit/pkg/commands/git_commands"
	"github.com/jesseduffield/lazygit/pkg/commands/git_config"
	"github.com/jesseduffield/lazygit/pkg/commands/oscommands"
	"github.com/jesseduffield/lazygit/pkg/common"
	"github.com/jesseduffield/lazygit/pkg/config"
)

type File struct {
	Path              string
	PreviousPath      string
	Status            string
	Staged            bool
	Unstaged          bool
	Tracked           bool
	Added             bool
	Deleted           bool
	HasMergeConflicts bool
	JJConflict        bool
	jjCommit          string
	// Resolved marks a placeholder the app adds to its Changes rows for a file
	// whose conflict was just resolved. Git never reports it: a file resolved to
	// HEAD's content leaves the status, so the row is the only trace of it.
	Resolved bool
	// HasInlineMergeConflicts says Git wrote the conflict into the file as
	// markers. A conflict where one side deleted the file has none: Git
	// leaves the surviving side in the working tree instead.
	HasInlineMergeConflicts bool
	// Replayed says rerere already wrote the resolution used before into this
	// conflicted file.
	Replayed bool
	// ConflictMarkerSize is how many characters Git wrote the markers with,
	// from the file's conflict-marker-size attribute; 0 when it is unset.
	ConflictMarkerSize int
	// LinesAdded and LinesDeleted describe the final HEAD-to-working-tree
	// change. When both sides are present, the side-specific fields let the
	// staged and unstaged rows report their own diffs instead of that total.
	LinesAdded           int
	LinesDeleted         int
	StagedLinesAdded     int
	StagedLinesDeleted   int
	UnstagedLinesAdded   int
	UnstagedLinesDeleted int
}

// SnapshotCommitLimit is the commit page size. It gives tall viewports enough
// rows to scroll and trigger another page in History and Graph.
const SnapshotCommitLimit = 50

// ConflictStage is one immutable index-stage version of an unmerged path.
// Present distinguishes an absent side (a deletion) from an empty file.
type ConflictStage struct {
	Present bool
	Content string
}

// ConflictStages maps Git's unmerged index stages: 1 base, 2 current, 3 incoming.
type ConflictStages struct {
	Base     ConflictStage
	Current  ConflictStage
	Incoming ConflictStage
}

type Snapshot struct {
	jjOperation string
	// JJStale is a jj workspace whose files are behind its recorded change.
	JJStale       bool
	JJWorkspaces  []JJWorkspace
	JJDescription string
	Root          string
	Branch        string
	// Warnings carries non-fatal problems found while reading the
	// repository: optional data that could not be produced, like line
	// statistics or the operation model, while the repository itself is
	// fully usable. A snapshot with warnings is still good to show.
	Warnings []string
	// Head remains nonempty only for detached HEAD. HeadHash is the resolved
	// commit on both attached and detached HEAD, independent of all-ref order.
	Head     string
	HeadHash string
	// Unborn says HEAD names a branch that has no commit yet.
	Unborn            bool
	Files             []File
	FileStatsDeferred bool
	partialUntracked  bool
	Commits           []Commit
	Branches          []Branch
	Remotes           []Remote
	Stashes           []Stash
	WorkSnapshots     []WorkSnapshot
	FileRecoveries    []FileRecoveryRecord
	Operations        []OperationRecord
	Tags              []Tag
	Operation         string
	// OperationState is populated for supported active Git operations while
	// Operation remains the legacy display string for existing consumers.
	OperationState *OperationState
	Worktrees      []Worktree
	Submodules     []Submodule
	Reflog         []Commit
	// Bisect reports an in-progress or finished bisect, or nil when none is
	// running. It is read on every snapshot so the banner and menus can
	// react without a separate probe.
	Bisect *BisectState
	// HeadBranch is the checked-out branch with its upstream and ahead/behind
	// counts, read for that one branch only so the header can show them as soon
	// as the core lands. Branches carries the same later, with every branch.
	HeadBranch *Branch
}

type Commit struct {
	Hash          string
	ShortHash     string
	Subject       string
	AuthorName    string
	AuthorEmail   string
	UnixTimestamp int64
	LinesAdded    int
	LinesDeleted  int
	Parents       []string
	// Marks is nil on a commit with no tag or ref, and JJ on one that jj did
	// not write: nearly all, in a list of hundreds of thousands. Read them
	// with Tags, Refs, ChangeID and the other accessors. A commit's copies
	// share them, so neither is changed once the commit is made.
	Marks *CommitMarks `json:"-"`
	JJ    *CommitJJ    `json:"-"`
	// StatsPending is true on commits published before their line counts are
	// read, so the list can show that the counts are on their way instead of
	// a commit that changed nothing.
	StatsPending bool
	// StatsSkipped is true on a commit with too many changed files to count its
	// lines: LinesAdded and LinesDeleted are then unknown, not zero.
	StatsSkipped bool
	// RecoveryPoint is true when refs/lazygitgo/recovery or checkpoints points
	// directly at this commit. Such commits are stash-shaped containers whose
	// additional parents retain the saved index, untracked files and metadata.
	RecoveryPoint bool
	// The flags below come from jj, in a repository that jj reads.
	WorkingCopy bool
	Empty       bool
	Conflict    bool
	Immutable   bool
	Divergent   bool // another visible commit has the same change ID
}

// IsInternalRecoveryMetadata reports whether the commit is the private archive
// tree that pins a recovery point's index, worktree and referenced objects. It
// is deliberately not a normal user-facing file diff: comparing this tree with
// a parent can enumerate the whole repository and consume substantial memory.
func (c Commit) IsInternalRecoveryMetadata() bool {
	return c.Subject == "lazygitGo workspace metadata"
}

// IsInternalRecoveryHelper reports whether the commit is structural data used
// by recovery rather than a user commit. Recovery-point tips keep their normal
// messages and are intentionally excluded: their first-parent diff is useful.
func (c Commit) IsInternalRecoveryHelper() bool {
	if c.IsInternalRecoveryMetadata() {
		return true
	}
	switch c.Subject {
	case "lazygitGo conflicted index snapshot",
		"lazygitGo untracked snapshot",
		"lazygitGo empty recovery base",
		"lazygitGo recovery base",
		"lazygitGo index snapshot",
		"lazygitGo journal recovery",
		"lazygitGo selected-line stash index":
		return true
	default:
		return false
	}
}

// IsInternalRecovery reports whether the commit is either a recovery point
// itself or one of the structural commits retained below it.
func (c Commit) IsInternalRecovery() bool {
	return c.RecoveryPoint || c.IsInternalRecoveryHelper()
}

// CommitRefKind is what a ref that decorates a commit is.
type CommitRefKind string

const (
	CommitRefBranch CommitRefKind = "branch"
	CommitRefRemote CommitRefKind = "remote"
	CommitRefTag    CommitRefKind = "tag"
	CommitRefHead   CommitRefKind = "head" // a detached HEAD
)

// CommitRef is one ref pointing at a commit. Head says it is the branch checked
// out, which "HEAD -> main" names in Git's decorations.
type CommitRef struct {
	Name string
	Kind CommitRefKind
	Head bool
}

// CommitOrder chooses how Git walks the history. Both graph orders put a
// parent after all its children, even when commit clocks disagree.
type CommitOrder uint8

const (
	CommitOrderDefault CommitOrder = iota
	CommitOrderDate
	CommitOrderTopological
)

// CommitFilter narrows the commits History, Graph and a branch's commit list show.
// Query matches the commit message or hash, Author the author's name or email,
// Path keeps the commits that change a file or directory (a bare name matches
// at any depth, and globs work), Branch the history read, and Since and Until
// an inclusive time window: a
// zero time leaves that end open, and both are taken to the minute. Limit
// bounds the result, which pages in as the list scrolls.
// IncludeInternalRefs broadens an all-branch read to this app's private
// refs/lazygitgo recovery history; an explicit Branch still names only that ref.
type CommitFilter struct {
	Query  string
	Author string
	Path   string
	Branch string
	Since  time.Time
	Until  time.Time
	Limit  int
	// Skip leaves out the newest commits of the log, to read the page after
	// them. jj's log takes none.
	Skip                int
	Order               CommitOrder
	IncludeInternalRefs bool
	// OnlyCommit makes a query that names a commit show that commit alone,
	// not also the messages that mention its hash (a "Fixes:" line does).
	OnlyCommit bool
	// NoMerges leaves merge commits out, as git log --no-merges does.
	NoMerges bool
	// Base leaves out every commit already in this ref, so that what is left
	// is what the branch added: Base..Branch. A branch's own commits are those
	// with no merges (NoMerges) that origin/main (Base) does not have.
	// Several refs may be named, separated by spaces: every one is left out.
	Base string
	// Walk narrows how the history is walked: WalkFirstParent follows the
	// main line only, WalkAncestryPath keeps what lies between Base and
	// Branch, WalkMerges lists the merge commits alone.
	Walk CommitWalk
	// Symmetric lists what is on only one side of Branch and Base, as
	// git log Branch...Base does. It reads the first of the bases.
	Symmetric bool
	// Raw is a revision expression of Git's own, such as "main..feature ^hotfix".
	// It stands in for Branch, Base and Symmetric; the other conditions still apply.
	Raw string
}

// CommitWalk is how a filter walks the history.
type CommitWalk string

const (
	WalkAll          CommitWalk = ""
	WalkFirstParent  CommitWalk = "first-parent"
	WalkAncestryPath CommitWalk = "ancestry-path"
	WalkMerges       CommitWalk = "merges"
)

type CommitFile struct {
	Path         string
	PreviousPath string
	Status       string
	LinesAdded   int
	LinesDeleted int
	// LinesSkipped is true when the commit changes too many files for its lines
	// to be counted: LinesAdded and LinesDeleted are then unknown, not zero.
	LinesSkipped bool
}

type Branch struct {
	JJBookmark     JJBookmarkState
	Name           string
	DisplayName    string
	Head           bool
	DetachedHead   bool
	UpstreamRemote string
	UpstreamBranch string
	// Ahead and Behind come straight from Git: they hold a count, or the
	// placeholder "?" when Git cannot tell — the remote-tracking branch is
	// not local yet, or the upstream is gone. UpstreamGone says which.
	Ahead        string
	Behind       string
	UpstreamGone bool
	Subject      string
}

type Remote struct {
	Name     string
	URLs     []string
	PushURLs []string
	Branches []RemoteBranch
	// DefaultBranch is the branch the remote's HEAD was last seen pointing
	// at; empty when the repository has not recorded it.
	DefaultBranch string
}

type RemoteBranch struct {
	JJBookmark JJBookmarkState
	Name       string
	RemoteName string
}

type Stash struct {
	Index   int
	Name    string
	Hash    string
	Recency string
	// AuthorName, AuthorEmail and UnixTimestamp say who saved the work and
	// when, as a commit's do; they are empty when Git could not list them.
	AuthorName    string
	AuthorEmail   string
	UnixTimestamp int64
}

type Tag struct {
	Name    string
	Message string
}

type Worktree struct {
	Name           string
	Path           string
	Branch         string
	Head           string
	Current        bool
	Main           bool
	Missing        bool
	OperationLive  bool
	Locked         bool
	LockReason     string
	Prunable       bool
	PruneReason    string
	StatusDeferred bool
	Staged         int
	Modified       int
	Untracked      int
	Ahead          int
	Behind         int
	LastCommitAt   int64
	LastSubject    string
}

type WorktreeCreateOptions struct {
	Path        string
	Base        string
	Branch      string
	Detach      bool
	Force       bool
	Track       bool
	GuessRemote bool
	Lock        bool
	LockReason  string
	Orphan      bool
	NoCheckout  bool
	SparsePaths []string
}

type Submodule struct {
	Name string
	Path string
	URL  string
}

type Diff struct {
	Patch   string
	OldText string
	NewText string
	Kind    string
	// Whole is Patch's changes with the whole file around them, for a viewer
	// that expands the unchanged lines; "" when it has none to expand.
	Whole string
}

// DiffOptions is an immutable snapshot of the choices a read-only comparison
// uses. ContextLines may be zero; IgnoreWhitespace applies the same filtering
// to the file list and to each file's patch.
type DiffOptions struct {
	IgnoreWhitespace bool
	ContextLines     int
}

// ResetMode is how reset treats the index and working tree.
type ResetMode string

const (
	ResetSoft  ResetMode = "soft"
	ResetMixed ResetMode = "mixed"
	ResetHard  ResetMode = "hard"
)

func (s Snapshot) ChangeCount() int {
	return len(s.Files)
}

// WithDetails adds the history and ancillary lists to a core snapshot while
// keeping its root, branch, operation and working-tree files. Progressive
// opening uses this at the UI's current core, never at the older core that
// started the deferred read.
func (s Snapshot) WithDetails(details Snapshot) Snapshot {
	s.Commits = details.Commits
	s.Branches = details.Branches
	s.Remotes = details.Remotes
	s.Stashes = details.Stashes
	s.WorkSnapshots = details.WorkSnapshots
	s.FileRecoveries = details.FileRecoveries
	s.Operations = details.Operations
	s.Tags = details.Tags
	s.Worktrees = details.Worktrees
	s.Submodules = details.Submodules
	s.Reflog = details.Reflog
	return s
}

// ProgressiveSession can put the current branch and changes on screen before
// its history and ancillary lists are read. DetailsSnapshot fills only those
// deferred lists; WithDetails preserves the live core when it lands.
type ProgressiveSession interface {
	CoreSnapshot(context.Context) (Snapshot, error)
	DetailsSnapshot(context.Context) (Snapshot, error)
}

// PullStrategy chooses how one pull reconciles divergent branches without
// changing the repository's or user's persistent Git configuration.
type PullStrategy uint8

const (
	pullConfigured PullStrategy = iota
	PullMerge
	PullRebase
)

// ReviewSession is the optional reviewed-file capability. Keeping local review
// metadata out of Session lets callers and test adapters depend only on the
// feature they use.
type ReviewSession interface {
	ReviewedFiles(context.Context, []File) (map[string]bool, error)
	SetFileReviewed(context.Context, File, bool) error
}

type Session interface {
	Snapshot(context.Context) (Snapshot, error)
	WorkSnapshots(context.Context) ([]WorkSnapshot, error)
	CreateCheckpoint(context.Context, string) (WorkSnapshot, error)
	RestoreWorkSnapshot(context.Context, WorkSnapshot) error
	DeleteWorkSnapshot(context.Context, WorkSnapshot) error
	Operations(context.Context) ([]OperationRecord, error)
	DeleteOperation(context.Context, string) error
	UndoOperation(context.Context, string) error
	CreateTag(context.Context, string, string, string, bool) error
	DeleteTag(context.Context, string) error
	PushTag(context.Context, string, string) error
	// DeleteRemoteTag deletes the tag on the given remote. The local tag is
	// left untouched.
	DeleteRemoteTag(context.Context, string, string) error
	ContinueOperation(context.Context) error
	AbortOperation(context.Context) error
	ResolveCommit(context.Context, string) (string, error)
	AddSubmodule(context.Context, string, string, string) error
	UpdateSubmodule(context.Context, string) error
	DeleteSubmodule(context.Context, string) error
	// UpdateSubmodules updates several submodules at once; empty paths
	// updates all of them. Recursive also updates nested submodules;
	// remote checks out the remote-tracking tip instead of the recorded sha.
	UpdateSubmodules(context.Context, []string, bool, bool) error
	// SyncSubmodules re-syncs the remote URLs recorded in the index into
	// each submodule's configuration.
	SyncSubmodules(context.Context, []string) error
	// SetSubmoduleURL changes the address recorded for a submodule in
	// .gitmodules and in its configuration. DeinitSubmodules empties the
	// checkouts of the given submodules, or of all when none are given.
	SetSubmoduleURL(context.Context, string, string) error
	DeinitSubmodules(context.Context, []string) error
	// CommandLog is the record of every Git command this session ran, for
	// the command log the window shows.
	CommandLog() *CommandLog
}

type Opener struct{}

// CreateWorkspaceFolder backs the desktop picker's confirmed local-folder
// creation. It is separate from Init so creating a directory never implies
// creating a Git repository.
func (Opener) CreateWorkspaceFolder(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.MkdirAll(path, 0o755)
}

// ErrNotRepository marks a folder that is not inside a Git repository, so the
// picker can offer to initialize one instead of showing Git's own message.
var ErrNotRepository = errors.New("not a Git repository")

// InitRepository makes path a Git repository, as git init does, so a folder
// the user pointed at can be adopted instead of rejected.
func InitRepository(ctx context.Context, path string) error {
	if !GitAvailable() && !isWSLDir(path) {
		return ErrGitNotInstalled
	}
	cmd := exec.CommandContext(ctx, "git", "init")
	cmd.Dir = path
	routeWSLGit(cmd)
	configureBackgroundCommand(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("initialize repository: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// RepositoryGone reports whether a folder that was a repository no longer is,
// for example because its .git directory was deleted. It says false whenever
// it cannot tell, so a missing folder or an absent git never counts as gone.
func RepositoryGone(ctx context.Context, path string) bool {
	if findJJOwnGit(path) != nil {
		return false
	}
	ok, err := isRepository(ctx, path)
	return err == nil && !ok
}

// isRepository reports whether path belongs to a Git repository, bare or with
// a working tree, the way git itself decides it.
func isRepository(ctx context.Context, path string) (bool, error) {
	if info, err := os.Stat(path); err != nil {
		return false, err
	} else if !info.IsDir() {
		return false, fmt.Errorf("%s is not a folder", path)
	}
	cmd := exec.CommandContext(ctx, "git", "rev-parse", "--git-dir")
	cmd.Dir = path
	routeWSLGit(cmd)
	configureBackgroundCommand(cmd)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	if out, err := cmd.CombinedOutput(); err != nil {
		var exit *exec.ExitError
		// Git exits 128 for a folder outside any repository; anything
		// else is a failure worth showing.
		if errors.As(err, &exit) && exit.ExitCode() == 128 && strings.Contains(string(out), "not a git repository") {
			return false, nil
		}
		return false, fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return true, nil
}

func (Opener) Init(ctx context.Context, path string) error {
	return InitRepository(ctx, path)
}

func (Opener) Open(ctx context.Context, path string) (Session, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	path = CanonicalWorkspacePath(path)
	if !GitAvailable() && !isWSLDir(path) {
		return nil, ErrGitNotInstalled
	}

	own := findJJOwnGit(path)

	cmn := sessionCommon()
	appConfig := config.NewDummyAppConfig()
	// Every Git command is written to the session's log, and the commands
	// that stream their output write it there too, so the window can show
	// what Git did. Credentials still fail as before rather than prompting
	// outside a terminal.
	commandLog := NewCommandLog()
	guiIO := oscommands.NewGuiIO(
		cmn.Log,
		commandLog.logCommand,
		commandLog.newWriter,
		func(oscommands.CredentialType) <-chan string { return nil },
	)
	osCommand := oscommands.NewOSCommand(
		cmn,
		appConfig,
		oscommands.GetPlatform(),
		guiIO,
	)
	// lazygitGo is a GUI process. On Windows, every ordinary child command would
	// otherwise allocate a console, steal focus, and return it when it exits.
	// The focus callback schedules a refresh, so a snapshot's own Git commands
	// can keep the app in an endless refresh/console-flash loop.
	osCommand.Cmd = backgroundCmdBuilder(osCommand.Cmd, path, commandLog.logCommand)
	jj := &jjState{own: own}
	if own != nil {
		jjOwnRoots.Store(own.root, own.env())
	}
	staging := &stagingKeeper{}
	denied := &permissionTracker{}
	osCommand.Cmd = osCommand.Cmd.CloneWithNewRunner(func(runner oscommands.ICmdObjRunner) oscommands.ICmdObjRunner {
		return &registeredCommandRunner{run: runner, log: commandLog, jj: jj, staging: staging, denied: denied}
	})
	// These do not depend on each other. Whether this is a repository at all is
	// what is reported first.
	var (
		isRepo                        = true
		version                       *git_commands.GitVersion
		repoPaths                     *git_commands.RepoPaths
		repoErr, versionErr, pathsErr error
		reads                         safego.Group
		settings                      configAhead
	)
	if own == nil {
		reads.Go(func() { isRepo, repoErr = isRepository(ctx, path) })
		if fastReads.Load() {
			reads.Go(func() { settings.read(path) })
		}
	}
	reads.Go(func() { version, versionErr = git_commands.GetGitVersion(osCommand) })
	reads.Go(func() { repoPaths, pathsErr = git_commands.GetRepoPathsForDir(path, osCommand.Cmd) })
	fault := reads.Wait()
	switch {
	case repoErr != nil:
		return nil, fmt.Errorf("open repository: %w", repoErr)
	case !isRepo:
		return nil, ErrNotRepository
	case versionErr != nil:
		return nil, fmt.Errorf("read Git version: %w", versionErr)
	case pathsErr != nil:
		return nil, fmt.Errorf("open repository: %w", pathsErr)
	case fault != nil:
		return nil, fmt.Errorf("open repository: %w", fault)
	}
	gitConfig := git_config.NewCachedGitConfig(settings.run, cmn.Log)
	diffConfig := config.NewDiffRendererConfigManager(cmn.UserConfig)
	git, err := newGitCommand(repoPaths, cmn, version, osCommand, gitConfig, diffConfig)
	if err != nil {
		return nil, fmt.Errorf("open repository: %w", err)
	}

	// Commands the library has no wrapper for run through this builder, which
	// pins them to the repository the way the library's own commands are.
	location := repoPaths.GitLocationEnvVars()
	if own != nil {
		location = append(slices.Clone(location), own.env()...)
	}
	cmd := commands.NewGitCmdObjBuilder(cmn.Log, osCommand.Cmd, repoPaths.WorktreePath(), location)

	// Commit status enrichment asks Git which loaded commits are reachable
	// from a main branch. lazygitGo drops that status when it makes its own
	// Commit values, so give those loaders an empty main-branch set instead
	// of paying for rev-list reads and throwing their answer away.
	commitCommon := common.NewDummyCommon()
	commitCommon.UserConfig().Git.MainBranches = []string{}

	session := &gitSession{
		jj:                        jj,
		dateOrderCommits:          newDateOrderCommitLoader(git.Loaders.CommitLoader),
		git:                       git,
		commandLog:                commandLog,
		cmd:                       cmd,
		mainBranches:              git_commands.NewMainBranches(cmn, cmd),
		commitMainBranches:        git_commands.NewMainBranches(commitCommon, cmd),
		renameSimilarityThreshold: cmn.UserConfig().Git.RenameSimilarityThreshold,
	}
	staging.session = session
	session.denied = denied
	session.detectJJ()
	if own != nil && !jj.enabled() {
		// Git alone cannot record changes here, so there is nothing to fall
		// back to.
		reason := jj.fallbackWarning()
		if reason == "" {
			return nil, errJJOwnNeedsJJ
		}
		return nil, fmt.Errorf("%w: %s", errJJOwnNeedsJJ, reason)
	}
	return session, nil
}
