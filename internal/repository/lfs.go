package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/executil"
)

// OperationLFSAttributes is a change of a .gitattributes file made by tracking
// or untracking a pattern with Git LFS.
const OperationLFSAttributes = "lfs-attributes"

// Reasons a Git LFS action cannot be done, for the window to explain.
var (
	ErrLFSMissing     = errors.New("git-lfs is not installed")
	ErrLFSNoServer    = errors.New("no Git LFS server is configured; add a remote first")
	ErrLFSUnsupported = errors.New("Git LFS management is not available in a jj repository")
	// ErrLFSLocking is a server that does not answer lock requests. Git LFS
	// cannot tell one without locking from one that hides the repository.
	ErrLFSLocking      = errors.New("the server does not offer file locking, or this account has no access to it")
	ErrLFSHookExists   = errors.New("a Git hook that is not from Git LFS is in the way")
	ErrLFSLockDirty    = errors.New("the file has uncommitted changes, so its lock was kept")
	ErrLFSPruneChanged = errors.New("the files to delete changed since the preview; preview them again")
	ErrLFSPattern      = errors.New("Git LFS cannot use this pattern")

	// errLFSFlag is an option the installed git-lfs is too old to know.
	errLFSFlag = errors.New("git-lfs does not know this option")
)

// LFSStatus is what the repository has set up for Git LFS.
type LFSStatus struct {
	Installed bool
	Version   string
	// Filters says Git knows the LFS filters, from any configuration file, and
	// Hooks that pushing sends LFS files too. HooksPath is where Git runs hooks.
	Filters bool
	Hooks   bool
	// Server is the address LFS files go to, empty when there is none.
	Server string
}

// Ready reports whether the repository is set up for Git LFS.
func (s LFSStatus) Ready() bool { return s.Installed && s.Filters && s.Hooks }

// LFSPattern is one pattern a .gitattributes file gives to Git LFS. Source is
// that file, from the root of the working tree.
type LFSPattern struct {
	Pattern  string
	Source   string
	Lockable bool
}

// LFSFile is a file the current checkout keeps in Git LFS. Local reports
// whether its content is on this computer, not only its pointer.
type LFSFile struct {
	Path  string
	OID   string
	Size  int64
	Local bool
}

// LFSLock is a file somebody locked on the server.
type LFSLock struct {
	ID       string
	Path     string
	Owner    string
	LockedAt time.Time
	// Ours reports that this account holds the lock.
	Ours bool
}

// LFSTrack names what to keep in Git LFS: a pattern, or one file as it is
// called when File is set.
type LFSTrack struct {
	Pattern  string
	File     bool
	Lockable bool
}

// LFSTransfer is one way of moving LFS files.
type LFSTransfer uint8

const (
	// LFSFetch downloads the files of the current checkout, and LFSPull also
	// puts them in the working tree.
	LFSFetch LFSTransfer = iota
	LFSPull
	// LFSPush uploads the files of the current branch, and LFSPushAll those of
	// every branch and tag.
	LFSPush
	LFSPushAll
)

// LFSProgress is how far a transfer has got.
type LFSProgress struct {
	Phase       string
	Percent     int
	Done, Total int
	// Size is what was moved, as Git LFS writes it: "12 MB".
	Size string
}

// LFSPrunePlan is what a prune would delete from this computer.
type LFSPrunePlan struct {
	Objects []string
	// Size is the total as Git LFS writes it, empty when it does not say.
	Size string
	// Kept is how many local objects stay.
	Kept int
}

// LFSSession is an optional extension of Session that manages Git LFS.
type LFSSession interface {
	LFSStatus(context.Context) (LFSStatus, error)
	LFSPatterns(context.Context) ([]LFSPattern, error)
	LFSFiles(context.Context) ([]LFSFile, error)
	// TrackLFS adds a pattern to the root .gitattributes, and UntrackLFS takes
	// one out of the file that has it. Neither rewrites any commit.
	TrackLFS(context.Context, LFSTrack) error
	UntrackLFS(context.Context, LFSPattern) error
	// InstallLFS sets up this repository alone. It never replaces a hook.
	InstallLFS(context.Context) error
	// TransferLFS calls report from another goroutine.
	TransferLFS(ctx context.Context, kind LFSTransfer, report func(LFSProgress)) error
	PreviewLFSPrune(context.Context) (LFSPrunePlan, error)
	// PruneLFS deletes no object that is not in the approved plan. With verify
	// the server is asked first whether it has them.
	PruneLFS(ctx context.Context, approved LFSPrunePlan, verify bool, report func(LFSProgress)) error
	// LFSLocks asks the server. KnownLFSLocks is its last answer, without
	// using the network.
	LFSLocks(context.Context) ([]LFSLock, error)
	KnownLFSLocks(context.Context) ([]LFSLock, error)
	LockLFS(ctx context.Context, path string) error
	UnlockLFS(ctx context.Context, lock LFSLock, force bool) error
}

var _ LFSSession = (*gitSession)(nil)

var (
	lfsProgressPattern = regexp.MustCompile(`^(\w+)(?: LFS)? objects:\s+(\d+)% \((\d+)/(\d+)\)(?:, ([^|,]+))?`)
	lfsPrunedPattern   = regexp.MustCompile(`\b([0-9a-f]{64}) \([^)]*\)`)
	lfsWouldPattern    = regexp.MustCompile(`(\d+) files? would be pruned \(([^)]+)\)`)
	lfsKeptPattern     = regexp.MustCompile(`(\d+) local objects?, (\d+) retained`)
)

// lfsProgressWriter reads the progress lines, which end in a carriage return
// while they are being redrawn.
type lfsProgressWriter struct {
	pending []byte
	last    LFSProgress
	report  func(LFSProgress)
}

func (w *lfsProgressWriter) Write(p []byte) (int, error) {
	w.pending = append(w.pending, p...)
	for {
		end := bytes.IndexAny(w.pending, "\r\n")
		if end < 0 {
			if len(w.pending) > 4096 {
				w.pending = append(w.pending[:0], w.pending[len(w.pending)-4096:]...)
			}
			return len(p), nil
		}
		if progress, ok := parseLFSProgress(string(w.pending[:end])); ok && progress != w.last {
			w.last = progress
			w.report(progress)
		}
		w.pending = w.pending[end+1:]
	}
}

func parseLFSProgress(line string) (LFSProgress, bool) {
	match := lfsProgressPattern.FindStringSubmatch(strings.TrimSpace(line))
	if match == nil {
		return LFSProgress{}, false
	}
	progress := LFSProgress{Phase: match[1], Size: strings.TrimSpace(match[5])}
	progress.Percent, _ = strconv.Atoi(match[2])
	progress.Done, _ = strconv.Atoi(match[3])
	progress.Total, _ = strconv.Atoi(match[4])
	progress.Percent = min(progress.Percent, 100)
	return progress, true
}

// runLFS runs a Git command at the root of the working tree, where the
// repository is, and stops it when ctx is cancelled. Its two outputs stay
// apart, as Git LFS warns on one while it answers in JSON on the other. With
// report, only the end of the output is kept. quiet leaves it out of the log.
func (s *gitSession) runLFS(ctx context.Context, quiet bool, report func(LFSProgress), args ...string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	args = append([]string{"git"}, args...)
	if err := s.jj.guard(args); err != nil {
		return "", ErrLFSUnsupported
	}
	var answer bytes.Buffer
	var stdout io.Writer = &answer
	stderr := &executil.BoundedOutput{Limit: cloneDiagnosticLimit}
	tail := &executil.BoundedOutput{Limit: cloneDiagnosticLimit}
	if report != nil {
		stdout = io.MultiWriter(tail, &lfsProgressWriter{report: report})
	}

	command := s.cmd.New(args)
	if quiet {
		command.DontLog()
	}
	var err error
	if s.remote != nil {
		command.AddEnvVars("LC_ALL=C", "GIT_TERMINAL_PROMPT=0")
		s.remote.prepare(command)
		err = s.remote.execute(ctx, command, nil, stdout, stderr)
	} else {
		original := command.GetCmd()
		local := exec.CommandContext(ctx, original.Path, original.Args[1:]...)
		local.Dir = original.Dir
		environment := original.Env
		if len(environment) == 0 {
			environment = os.Environ()
		}
		// Messages are read by their English words, and nothing may ask at a
		// terminal.
		local.Env = append(append([]string(nil), environment...), "LC_ALL=C", "GIT_TERMINAL_PROMPT=0")
		routeWSLGit(local)
		configureBackgroundCommand(local)
		configureInterruptibleCommand(local)
		local.WaitDelay = 5 * time.Second
		local.Stdout, local.Stderr = stdout, stderr
		if !quiet {
			s.commandLog.logCommand(repoCommandText(args), false)
		}
		err = local.Run()
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return "", ctxErr
	}
	output := answer.String()
	if report != nil {
		output = tail.String()
	}
	if err == nil {
		return output, nil
	}
	message := strings.TrimSpace(stderr.String())
	if message == "" {
		message = strings.TrimSpace(output)
	}
	if message == "" {
		message = err.Error()
	}
	return output, lfsFailure(message)
}

// lfsFailure sorts what a failed command said into the errors above. The text
// is cleaned of credentials: it can hold the server's address.
func lfsFailure(message string) error {
	lower := strings.ToLower(message)
	kind := error(nil)
	switch {
	case containsAny(lower, "'lfs' is not a git command", "git-lfs: command not found", "git-lfs: not found"):
		return ErrLFSMissing
	case containsAny(lower, "unknown flag", "unknown shorthand flag"):
		return errLFSFlag
	case containsAny(lower, "missing protocol", "invalid remote name", "no remotes defined"):
		return ErrLFSNoServer
	case strings.Contains(lower, "hook already exists"):
		kind = ErrLFSHookExists
	case strings.Contains(lower, "uncommitted changes"):
		return ErrLFSLockDirty
	}
	if kind == nil {
		return safeNetworkError(errors.New(message), false)
	}
	return fmt.Errorf("%w: %s", kind, RedactSecrets(message))
}

// lfsLockFailure is lfsFailure's reading of a refused lock request: a server
// without the locking API answers that the address does not exist.
func lfsLockFailure(err error) error {
	if err == nil || errors.Is(err, ErrLFSMissing) || errors.Is(err, ErrLFSNoServer) || errors.Is(err, ErrLFSUnsupported) ||
		errors.Is(err, ErrLFSLockDirty) || errors.Is(err, ErrAuthentication) || errors.Is(err, ErrRemoteUnreachable) {
		return err
	}
	if containsAny(strings.ToLower(err.Error()), "not found", "not implemented", "status 501", "http 501", "error: 501",
		"locking not supported", "does not support", "unsupported protocol scheme", "unknown url type") {
		return ErrLFSLocking
	}
	return err
}

func (s *gitSession) LFSStatus(ctx context.Context) (LFSStatus, error) {
	version, err := s.runLFS(ctx, false, nil, "lfs", "version")
	if errors.Is(err, ErrLFSMissing) {
		return LFSStatus{}, nil
	}
	if err != nil {
		return LFSStatus{}, err
	}
	status := LFSStatus{Installed: true}
	// "git-lfs/3.4.0 (GitHub; linux amd64; go 1.21)"
	status.Version, _, _ = strings.Cut(strings.TrimPrefix(strings.TrimSpace(version), "git-lfs/"), " ")
	// Git answers 1 when no such key is set, which is not a failure here.
	filters, _ := s.runLFS(ctx, true, nil, "config", "--get-regexp", `^filter\.lfs\.(process|clean|smudge)$`)
	status.Filters = strings.Contains(filters, "git-lfs")
	if hooks, err := s.gitText("rev-parse", "--git-path", "hooks"); err == nil && hooks != "" {
		hooks = s.absoluteRemoteOrLocalPath(s.git.RepoPaths.WorktreePath(), hooks)
		content, err := s.fileService().ReadFile(s.joinPath(hooks, "pre-push"))
		status.Hooks = err == nil && (bytes.Contains(content, []byte("git lfs")) || bytes.Contains(content, []byte("git-lfs")))
	}
	environment, err := s.runLFS(ctx, true, nil, "lfs", "env")
	if err := ctx.Err(); err != nil {
		return LFSStatus{}, err
	}
	if err == nil {
		status.Server = parseLFSEndpoint(environment)
	}
	return status, nil
}

// parseLFSEndpoint finds the server in "git lfs env": the default one, else
// the first remote's.
func parseLFSEndpoint(environment string) string {
	server := ""
	for line := range strings.Lines(environment) {
		name, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok || name != "Endpoint" && !strings.HasPrefix(name, "Endpoint (") {
			continue
		}
		if at := strings.LastIndex(value, " (auth="); at >= 0 {
			value = value[:at]
		}
		if value = strings.TrimSpace(value); value == "" || value == "<unknown>" {
			continue
		}
		if name == "Endpoint" {
			return RedactSecrets(value)
		}
		if server == "" {
			server = RedactSecrets(value)
		}
	}
	return server
}

func (s *gitSession) LFSPatterns(ctx context.Context) ([]LFSPattern, error) {
	output, err := s.runLFS(ctx, false, nil, "lfs", "track", "--json")
	if errors.Is(err, errLFSFlag) {
		// git-lfs before 3.2.
		if output, err = s.runLFS(ctx, false, nil, "lfs", "track"); err == nil {
			return parseLFSTrackText(output), nil
		}
	}
	if err != nil {
		return nil, err
	}
	return parseLFSTrackJSON(output)
}

func parseLFSTrackJSON(output string) ([]LFSPattern, error) {
	var answer struct {
		Patterns []struct {
			Pattern  string `json:"pattern"`
			Source   string `json:"source"`
			Lockable bool   `json:"lockable"`
			Tracked  bool   `json:"tracked"`
		} `json:"patterns"`
	}
	if err := json.Unmarshal([]byte(output), &answer); err != nil {
		return nil, fmt.Errorf("read Git LFS patterns: %w", err)
	}
	var patterns []LFSPattern
	for _, p := range answer.Patterns {
		if p.Tracked {
			patterns = append(patterns, LFSPattern{Pattern: p.Pattern, Source: strings.ReplaceAll(p.Source, `\`, "/"), Lockable: p.Lockable})
		}
	}
	return patterns, nil
}

// parseLFSTrackText reads the list older versions print:
//
//	Listing tracked patterns
//	    *.psd [lockable] (.gitattributes)
//	Listing excluded patterns
func parseLFSTrackText(output string) []LFSPattern {
	var patterns []LFSPattern
	tracked := false
	for line := range strings.Lines(output) {
		line = strings.TrimRight(line, "\r\n")
		if !strings.HasPrefix(line, "    ") {
			tracked = strings.HasPrefix(line, "Listing tracked")
			continue
		}
		at := strings.LastIndex(line, " (")
		if !tracked || at < 0 || !strings.HasSuffix(line, ")") {
			continue
		}
		pattern := LFSPattern{Pattern: strings.TrimSpace(line[:at]), Source: strings.ReplaceAll(line[at+2:len(line)-1], `\`, "/")}
		pattern.Pattern, pattern.Lockable = strings.CutSuffix(pattern.Pattern, " [lockable]")
		patterns = append(patterns, pattern)
	}
	return patterns
}

func (s *gitSession) LFSFiles(ctx context.Context) ([]LFSFile, error) {
	output, err := s.runLFS(ctx, false, nil, "-c", "core.quotePath=false", "lfs", "ls-files", "--json")
	if errors.Is(err, errLFSFlag) {
		// git-lfs before 3.2.
		if output, err = s.runLFS(ctx, false, nil, "-c", "core.quotePath=false", "lfs", "ls-files", "--debug"); err == nil {
			return parseLFSFilesDebug(output), nil
		}
	}
	if err != nil {
		if !errors.Is(err, ErrLFSMissing) && s.unbornHead(ctx) {
			return nil, nil
		}
		return nil, err
	}
	return parseLFSFilesJSON(output)
}

// unbornHead reports a repository without a commit, which has no file to list.
func (s *gitSession) unbornHead(ctx context.Context) bool {
	// The first question has an answer there too, unlike on a lost connection.
	if _, err := s.runLFS(ctx, true, nil, "symbolic-ref", "--quiet", "HEAD"); err != nil {
		return false
	}
	_, err := s.runLFS(ctx, true, nil, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	return err != nil && ctx.Err() == nil
}

// lfsFileName undoes the quoting Git LFS passes on from Git for a name with a
// quote, a control character or, by default, anything beyond ASCII.
func lfsFileName(name string) string {
	if len(name) >= 2 && name[0] == '"' && name[len(name)-1] == '"' {
		if plain, err := strconv.Unquote(name); err == nil {
			return plain
		}
	}
	return name
}

func parseLFSFilesJSON(output string) ([]LFSFile, error) {
	var answer struct {
		Files []struct {
			Name       string `json:"name"`
			Size       int64  `json:"size"`
			Downloaded bool   `json:"downloaded"`
			OID        string `json:"oid"`
		} `json:"files"`
	}
	if err := json.Unmarshal([]byte(output), &answer); err != nil {
		return nil, fmt.Errorf("read Git LFS files: %w", err)
	}
	files := make([]LFSFile, 0, len(answer.Files))
	seen := make(map[string]bool, len(answer.Files))
	for _, f := range answer.Files {
		file := LFSFile{Path: lfsFileName(f.Name), OID: f.OID, Size: f.Size, Local: f.Downloaded}
		if !seen[file.Path] {
			seen[file.Path] = true
			files = append(files, file)
		}
	}
	return files, nil
}

// parseLFSFilesDebug reads the blocks older versions print for each file.
func parseLFSFilesDebug(output string) []LFSFile {
	var files []LFSFile
	for line := range strings.Lines(output) {
		key, value, ok := strings.Cut(strings.TrimRight(line, "\r\n"), ": ")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if key == "filepath" {
			files = append(files, LFSFile{Path: lfsFileName(value)})
			continue
		}
		if len(files) == 0 {
			continue
		}
		file := &files[len(files)-1]
		switch key {
		case "size":
			file.Size, _ = strconv.ParseInt(strings.TrimSpace(value), 10, 64)
		case "download":
			file.Local = strings.TrimSpace(value) == "true"
		case "oid":
			file.OID = value[strings.LastIndex(value, " ")+1:]
		}
	}
	return files
}

func hasControl(text string) bool {
	return strings.ContainsFunc(text, func(r rune) bool { return r < ' ' || r == 0x7f })
}

// CheckLFSPattern says why a pattern cannot be written to .gitattributes so
// that Git reads back what was meant. The error wraps ErrLFSPattern.
func CheckLFSPattern(pattern string) error {
	reason := ""
	switch {
	case strings.TrimSpace(pattern) == "":
		reason = "it is empty"
	case hasControl(pattern):
		reason = "it has a line break or another control character"
	case strings.Contains(pattern, `"`):
		reason = "it has a double quote"
	case strings.HasPrefix(pattern, "!"):
		reason = "it cannot start with an exclamation mark"
	case strings.HasPrefix(pattern, "[attr]"):
		reason = "it would define an attribute"
	case strings.HasSuffix(pattern, "/"):
		reason = "a folder needs /** at its end"
	case slices.Contains(strings.Split(pattern, "/"), ".."):
		reason = "it leaves the repository"
	}
	if reason == "" {
		return nil
	}
	return fmt.Errorf("%w: %s", ErrLFSPattern, reason)
}

// checkLFSPath accepts the name of a file in the repository.
func checkLFSPath(name string) error {
	if name == "" || hasControl(name) || path.IsAbs(name) || path.Clean(name) != name || name == "." || name == ".." || strings.HasPrefix(name, "../") {
		return fmt.Errorf("Git LFS cannot use the file name %q", name)
	}
	return nil
}

func (s *gitSession) TrackLFS(ctx context.Context, track LFSTrack) error {
	pattern := track.Pattern
	if track.File {
		if err := checkLFSPath(pattern); err != nil {
			return err
		}
		if strings.Contains(pattern, `"`) {
			return CheckLFSPattern(pattern)
		}
		if !strings.Contains(pattern, "/") {
			// Without a slash it would match files of this name in every folder.
			pattern = "/" + pattern
		}
	} else {
		pattern = strings.TrimSpace(pattern)
		if err := CheckLFSPattern(pattern); err != nil {
			return err
		}
	}
	args := []string{"lfs", "track"}
	if track.Lockable {
		args = append(args, "--lockable")
	}
	attributes := s.joinPath(s.git.RepoPaths.WorktreePath(), ".gitattributes")
	return s.mutateFile(ctx, OperationLFSAttributes, "Track "+track.Pattern+" with Git LFS", attributes, func() error {
		before, readErr := s.fileService().ReadFile(attributes)
		if readErr != nil && !os.IsNotExist(readErr) {
			return fmt.Errorf("read .gitattributes: %w", readErr)
		}
		err := s.trackLFSPattern(ctx, args, pattern, track)
		if err == nil {
			return nil
		}
		// Git LFS can write the line and then refuse it.
		after, afterErr := s.fileService().ReadFile(attributes)
		switch {
		case afterErr != nil || readErr == nil && bytes.Equal(before, after):
			return err
		case readErr != nil:
			return errors.Join(err, s.fileService().Remove(attributes))
		}
		mode := os.FileMode(0o644)
		if info, statErr := s.fileService().Stat(attributes); statErr == nil {
			mode = info.Mode().Perm()
		}
		return errors.Join(err, s.fileService().WriteFileAtomic(attributes, before, mode))
	})
}

func (s *gitSession) trackLFSPattern(ctx context.Context, args []string, pattern string, track LFSTrack) error {
	run := func(flags ...string) (string, error) {
		return s.runLFS(ctx, false, nil, append(append(slices.Clone(args), flags...), "--", pattern)...)
	}
	var output string
	var err error
	if track.File {
		output, err = run("--filename")
		if errors.Is(err, errLFSFlag) {
			if strings.ContainsAny(pattern, `*?[]\`) {
				return fmt.Errorf("%w: this git-lfs is too old to track a name with wildcard characters", ErrLFSPattern)
			}
			output, err = run()
		}
	} else {
		output, err = run()
	}
	forbidden := fmt.Errorf("%w: it would put .gitattributes itself in Git LFS", ErrLFSPattern)
	if strings.Contains(output, "matches forbidden file") {
		return forbidden
	}
	if err != nil {
		return err
	}
	// Git LFS only refuses that once the file is committed.
	if filter, err := s.lfsFilterOf(ctx, ".gitattributes"); err != nil {
		return err
	} else if filter == "lfs" {
		return forbidden
	}
	if track.File {
		// A later rule, or a .gitattributes deeper down, can win over the line.
		if filter, err := s.lfsFilterOf(ctx, track.Pattern); err != nil {
			return err
		} else if filter != "lfs" {
			return fmt.Errorf("another .gitattributes rule keeps %s out of Git LFS", track.Pattern)
		}
	}
	return nil
}

// lfsFilterOf is the filter Git would run for a file, "lfs" for Git LFS.
func (s *gitSession) lfsFilterOf(ctx context.Context, name string) (string, error) {
	output, err := s.runLFS(ctx, true, nil, "check-attr", "-z", "filter", "--", name)
	if err != nil {
		return "", err
	}
	if fields := strings.Split(output, "\x00"); len(fields) >= 3 {
		return fields[2], nil
	}
	return "", fmt.Errorf("read the attributes of %s: unexpected answer", name)
}

// UntrackLFS edits the file itself. "git lfs untrack" only looks at the root
// .gitattributes, and says nothing when it does not find a pattern, which is
// what happens for every one with an escaped character.
func (s *gitSession) UntrackLFS(ctx context.Context, pattern LFSPattern) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !s.Capabilities().MutateGitWorkspace {
		return ErrLFSUnsupported
	}
	source := pattern.Source
	if path.Base(source) != ".gitattributes" || checkLFSPath(source) != nil {
		return fmt.Errorf("the pattern comes from %s, which has to be edited by hand", source)
	}
	name := s.joinPath(append([]string{s.git.RepoPaths.WorktreePath()}, strings.Split(source, "/")...)...)
	return s.mutateFile(ctx, OperationLFSAttributes, "Stop tracking "+pattern.Pattern+" with Git LFS", name, func() error {
		info, err := s.fileService().Lstat(name)
		if err != nil {
			return fmt.Errorf("read %s: %w", source, err)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s is not a regular file", source)
		}
		content, err := s.fileService().ReadFile(name)
		if err != nil {
			return fmt.Errorf("read %s: %w", source, err)
		}
		next, removed := removeLFSPattern(string(content), path.Dir(source), pattern.Pattern)
		if !removed {
			return fmt.Errorf("%s no longer has the pattern %s", source, pattern.Pattern)
		}
		if err := s.fileService().WriteFileAtomic(name, []byte(next), info.Mode().Perm()); err != nil {
			return fmt.Errorf("write %s: %w", source, err)
		}
		return nil
	})
}

// splitAttributeLine is a .gitattributes line's pattern and its attributes.
func splitAttributeLine(line string) (pattern string, attributes []string) {
	line = strings.TrimLeft(line, " \t")
	if line == "" || line[0] == '#' {
		return "", nil
	}
	if line[0] == '"' {
		if quoted, err := strconv.QuotedPrefix(line); err == nil {
			if pattern, err = strconv.Unquote(quoted); err == nil {
				return pattern, strings.Fields(line[len(quoted):])
			}
		}
	}
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return "", nil
	}
	return fields[0], fields[1:]
}

// removeLFSPattern takes the Git LFS attributes off a pattern's lines, and a
// line that had no others with them. dir is the file's folder: Git LFS lists
// "*.psd" of art/.gitattributes as "art/*.psd".
func removeLFSPattern(content, dir, pattern string) (string, bool) {
	matches := func(own string) bool {
		if dir == "." || dir == "" {
			return own == pattern
		}
		return dir+"/"+strings.TrimPrefix(own, "/") == strings.TrimPrefix(pattern, "/")
	}
	var out strings.Builder
	removed := false
	for line := range strings.Lines(content) {
		own, attributes := splitAttributeLine(line)
		if own == "" || !slices.Contains(attributes, "filter=lfs") || !matches(own) {
			out.WriteString(line)
			continue
		}
		removed = true
		kept := slices.DeleteFunc(slices.Clone(attributes), func(attribute string) bool {
			switch attribute {
			case "filter=lfs", "diff=lfs", "merge=lfs", "-text", "lockable", "-lockable":
				return true
			}
			return false
		})
		if len(kept) == 0 {
			continue
		}
		body := strings.TrimRight(line, "\r\n")
		trimmed := strings.TrimLeft(body, " \t")
		// The pattern stays as it was written, quotes and escapes included.
		written, _, _ := strings.Cut(strings.ReplaceAll(trimmed, "\t", " "), " ")
		if quoted, err := strconv.QuotedPrefix(trimmed); err == nil && trimmed[0] == '"' {
			written = quoted
		}
		out.WriteString(written + " " + strings.Join(kept, " ") + line[len(body):])
	}
	return out.String(), removed
}

func (s *gitSession) InstallLFS(ctx context.Context) error {
	_, err := s.runLFS(ctx, false, nil, "lfs", "install", "--local")
	return err
}

func (s *gitSession) TransferLFS(ctx context.Context, kind LFSTransfer, report func(LFSProgress)) error {
	if report == nil {
		report = func(LFSProgress) {}
	}
	run := func(args ...string) error {
		// Without a terminal Git LFS says nothing until the end.
		_, err := s.runLFS(ctx, false, report, append([]string{"-c", "lfs.forceprogress=true", "lfs"}, args...)...)
		return err
	}
	switch kind {
	case LFSFetch:
		return run("fetch")
	case LFSPull:
		// The download can take long and leaves the files alone, so other
		// changes only wait for the second part, which finds it done.
		if err := run("fetch"); err != nil {
			return err
		}
		unlock := s.lockWorktreeMutation()
		defer unlock()
		return run("pull")
	case LFSPush, LFSPushAll:
		remote, err := s.lfsPushRemote(ctx)
		if err != nil {
			return err
		}
		if kind == LFSPushAll {
			return run("push", "--all", "--", remote)
		}
		return run("push", "--", remote, "HEAD")
	}
	return fmt.Errorf("transfer Git LFS files: unknown kind %d", kind)
}

// lfsPushRemote is the remote Git would push the current branch to.
func (s *gitSession) lfsPushRemote(ctx context.Context) (string, error) {
	output, err := s.runLFS(ctx, true, nil, "config", "-z", "--get-regexp",
		`^(remote\.pushdefault|remote\..*\.url|branch\..*\.(remote|pushremote))$`)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return "", ctxErr
	}
	if errors.Is(err, ErrLFSUnsupported) {
		return "", err
	}
	branch, _ := s.gitText("symbolic-ref", "--quiet", "--short", "HEAD")
	remote := chooseLFSRemote(output, branch)
	if remote == "" || strings.HasPrefix(remote, "-") {
		return "", ErrLFSNoServer
	}
	return remote, nil
}

func chooseLFSRemote(config, branch string) string {
	values := map[string]string{}
	var remotes []string
	for entry := range strings.SplitSeq(config, "\x00") {
		key, value, ok := strings.Cut(entry, "\n")
		if !ok {
			continue
		}
		values[key] = value
		if name, ok := strings.CutPrefix(key, "remote."); ok {
			if name, ok := strings.CutSuffix(name, ".url"); ok && !slices.Contains(remotes, name) {
				remotes = append(remotes, name)
			}
		}
	}
	var wanted []string
	if branch != "" {
		wanted = append(wanted, values["branch."+branch+".pushremote"])
	}
	wanted = append(wanted, values["remote.pushdefault"])
	if branch != "" {
		wanted = append(wanted, values["branch."+branch+".remote"])
	}
	for _, name := range append(wanted, "origin") {
		if slices.Contains(remotes, name) {
			return name
		}
	}
	if len(remotes) == 1 {
		return remotes[0]
	}
	return ""
}

func (s *gitSession) PreviewLFSPrune(ctx context.Context) (LFSPrunePlan, error) {
	// The total is only in the progress lines.
	output, err := s.runLFS(ctx, false, nil, "-c", "lfs.forceprogress=true", "lfs", "prune", "--dry-run", "--verbose")
	if err != nil {
		return LFSPrunePlan{}, err
	}
	return parseLFSPrune(output)
}

func parseLFSPrune(output string) (LFSPrunePlan, error) {
	var plan LFSPrunePlan
	seen := map[string]bool{}
	for _, match := range lfsPrunedPattern.FindAllStringSubmatch(output, -1) {
		if !seen[match[1]] {
			seen[match[1]] = true
			plan.Objects = append(plan.Objects, match[1])
		}
	}
	if all := lfsKeptPattern.FindAllStringSubmatch(output, -1); len(all) > 0 {
		plan.Kept, _ = strconv.Atoi(all[len(all)-1][2])
	}
	if all := lfsWouldPattern.FindAllStringSubmatch(output, -1); len(all) > 0 {
		last := all[len(all)-1]
		plan.Size = last[2]
		if count, _ := strconv.Atoi(last[1]); count != len(plan.Objects) {
			// What is not understood must not be approved as something less.
			return LFSPrunePlan{}, fmt.Errorf("read the prune preview: Git LFS names %d of %d files", len(plan.Objects), count)
		}
	}
	return plan, nil
}

func (s *gitSession) PruneLFS(ctx context.Context, approved LFSPrunePlan, verify bool, report func(LFSProgress)) error {
	if report == nil {
		report = func(LFSProgress) {}
	}
	unlock := s.lockWorktreeMutation()
	defer unlock()
	now, err := s.PreviewLFSPrune(ctx)
	if err != nil {
		return err
	}
	for _, object := range now.Objects {
		if !slices.Contains(approved.Objects, object) {
			return ErrLFSPruneChanged
		}
	}
	if len(now.Objects) == 0 {
		return nil
	}
	check := "--no-verify-remote"
	if verify {
		check = "--verify-remote"
	}
	_, err = s.runLFS(ctx, false, report, "-c", "lfs.forceprogress=true", "lfs", "prune", check)
	return err
}

type lfsLockJSON struct {
	ID    string `json:"id"`
	Path  string `json:"path"`
	Owner struct {
		Name string `json:"name"`
	} `json:"owner"`
	LockedAt time.Time `json:"locked_at"`
}

// parseLFSLocks reads the locks "git lfs locks --verify --json" sorts into
// this account's and the others'.
func parseLFSLocks(output string) ([]LFSLock, error) {
	var answer struct {
		Ours   []lfsLockJSON `json:"ours"`
		Theirs []lfsLockJSON `json:"theirs"`
	}
	if err := json.Unmarshal([]byte(output), &answer); err != nil {
		return nil, fmt.Errorf("read Git LFS locks: %w", err)
	}
	var locks []LFSLock
	add := func(list []lfsLockJSON, ours bool) {
		for _, lock := range list {
			locks = append(locks, LFSLock{ID: lock.ID, Path: lock.Path, Owner: lock.Owner.Name, LockedAt: lock.LockedAt, Ours: ours})
		}
	}
	add(answer.Ours, true)
	add(answer.Theirs, false)
	slices.SortStableFunc(locks, func(a, b LFSLock) int { return strings.Compare(a.Path, b.Path) })
	return locks, nil
}

// LFSLocks asks twice: with --json Git LFS answers an empty list and success
// when the server cannot be reached, so the plain form is what tells a failure.
// It also stores the answer, which the second command reads without a network.
func (s *gitSession) LFSLocks(ctx context.Context) ([]LFSLock, error) {
	if _, err := s.runLFS(ctx, false, nil, "lfs", "locks", "--verify"); err != nil {
		return nil, lfsLockFailure(err)
	}
	locks, err := s.KnownLFSLocks(ctx)
	if err == nil || ctx.Err() != nil {
		return locks, err
	}
	// An older version does not store it.
	output, err := s.runLFS(ctx, true, nil, "lfs", "locks", "--verify", "--json")
	if err != nil {
		return nil, lfsLockFailure(err)
	}
	return parseLFSLocks(output)
}

func (s *gitSession) KnownLFSLocks(ctx context.Context) ([]LFSLock, error) {
	output, err := s.runLFS(ctx, true, nil, "lfs", "locks", "--verify", "--cached", "--json")
	if err != nil {
		return nil, err
	}
	return parseLFSLocks(output)
}

func (s *gitSession) LockLFS(ctx context.Context, name string) error {
	if err := checkLFSPath(name); err != nil {
		return err
	}
	_, err := s.runLFS(ctx, false, nil, "lfs", "lock", "--", name)
	return lfsLockFailure(err)
}

// UnlockLFS gives a lock back, once the file has no uncommitted changes. By force it names the lock itself, so that a newer
// one on the same file is never the one broken.
func (s *gitSession) UnlockLFS(ctx context.Context, lock LFSLock, force bool) error {
	if force {
		if lock.ID == "" || hasControl(lock.ID) {
			return errors.New("the lock has no usable ID")
		}
		_, err := s.runLFS(ctx, false, nil, "lfs", "unlock", "--force", "--id="+lock.ID)
		return lfsLockFailure(err)
	}
	if err := checkLFSPath(lock.Path); err != nil {
		return err
	}
	// Git LFS makes this check too, but misses a name Git quotes, such as one
	// with a space.
	changed, err := s.runLFS(ctx, true, nil, "--literal-pathspecs", "status", "--porcelain", "-z", "--", lock.Path)
	if err != nil {
		return err
	}
	if changed != "" {
		return ErrLFSLockDirty
	}
	_, err = s.runLFS(ctx, false, nil, "lfs", "unlock", "--", lock.Path)
	return lfsLockFailure(err)
}
