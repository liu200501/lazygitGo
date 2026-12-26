package workbench

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/executil"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

var (
	// ErrNotRepository means the folder exists but holds no Git repository.
	ErrNotRepository = errors.New("not a Git repository")
	// ErrOutputTooLarge means a command printed more than the reader keeps.
	ErrOutputTooLarge = errors.New("git output too large")
)

const (
	defaultTimeout   = 30 * time.Second
	defaultMaxOutput = 32 << 20
	headLength       = 12
)

// Git runs the few Git commands the index and its actions need. It starts a plain
// process per command: no repository session, no long-lived helper, nothing
// held between calls. The zero value is ready to use.
type Git struct {
	// Bin is the Git executable; empty means "git".
	Bin string
	// Timeout bounds each command; zero means 30 seconds.
	Timeout time.Duration
	// MaxOutput bounds what a listing command may print; zero means 32 MiB.
	MaxOutput int64
	// Now supplies the clock for stamps; nil means time.Now.
	Now func() time.Time
	// OnCommand, when set, is told of every command as it starts and returns what
	// to call when it ends, with a message and whether it failed. The window
	// shows these in its command log.
	OnCommand func(command string) (done func(output string, failed bool))
}

// begin tells OnCommand of a command and returns how to report its end. A
// command cancelled on purpose is not a failure.
func (g Git) begin(dir string, args []string) func(err error) {
	if g.OnCommand == nil {
		return func(error) {}
	}
	done := g.OnCommand("git -C " + dir + " " + strings.Join(args, " "))
	return func(err error) {
		switch {
		case err == nil:
			done("", false)
		case errors.Is(err, context.Canceled):
			done("cancelled", false)
		default:
			done(err.Error(), true)
		}
	}
}

// RepoData is what one read of a repository yields.
type RepoData struct {
	ID        string
	Bare      bool
	Worktrees []Worktree
	Branches  []Branch
}

func (g Git) bin() string {
	if g.Bin != "" {
		return g.Bin
	}
	return "git"
}

func (g Git) timeout() time.Duration {
	if g.Timeout > 0 {
		return g.Timeout
	}
	return defaultTimeout
}

func (g Git) maxOutput() int64 {
	if g.MaxOutput > 0 {
		return g.MaxOutput
	}
	return defaultMaxOutput
}

func (g Git) now() int64 {
	if g.Now != nil {
		return g.Now().Unix()
	}
	return time.Now().Unix()
}

// command builds a Git process for dir. --no-optional-locks keeps a background
// scan from taking the index lock under a user's own Git command.
func (g Git) command(ctx context.Context, dir string, args ...string) *exec.Cmd {
	full := make([]string, 0, len(args)+3)
	full = append(full, "-C", dir, "--no-optional-locks")
	full = append(full, args...)
	cmd := executil.CommandContext(ctx, g.bin(), full...)
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C", "GIT_PAGER=cat")
	cmd.WaitDelay = 2 * time.Second
	// A repository inside WSL is read by the distribution's own Git.
	if _, _, ok := repository.WSLLocation(dir); ok {
		cmd.Dir = dir
		repository.RouteWSLGit(cmd)
	}
	return cmd
}

// output runs a command and returns what it printed, up to the output limit.
func (g Git) output(ctx context.Context, dir string, args ...string) (data []byte, err error) {
	defer func() { g.begin(dir, args)(err) }()
	ctx, cancel := context.WithTimeout(ctx, g.timeout())
	defer cancel()
	cmd := g.command(ctx, dir, args...)
	out := &limitBuffer{max: g.maxOutput()}
	errOut := &limitBuffer{max: 4 << 10}
	cmd.Stdout, cmd.Stderr = out, errOut
	err = cmd.Run()
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	if out.exceeded {
		return nil, ErrOutputTooLarge
	}
	if err != nil {
		return nil, commandError(args, err, errOut.String())
	}
	return out.buf.Bytes(), nil
}

func commandError(args []string, err error, stderr string) error {
	stderr = strings.TrimSpace(stderr)
	if strings.Contains(stderr, "not a git repository") {
		return ErrNotRepository
	}
	name := ""
	if len(args) > 0 {
		name = args[0]
	}
	if stderr == "" {
		return fmt.Errorf("git %s: %w", name, err)
	}
	return fmt.Errorf("git %s: %s", name, firstLine(stderr))
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// limitBuffer keeps at most max bytes and notes that more arrived. It never
// reports a short write, so the process finishes instead of blocking.
type limitBuffer struct {
	buf      bytes.Buffer
	max      int64
	exceeded bool
}

func (b *limitBuffer) Write(p []byte) (int, error) {
	if room := b.max - int64(b.buf.Len()); int64(len(p)) > room {
		b.exceeded = true
		if room > 0 {
			b.buf.Write(p[:room])
		}
		return len(p), nil
	}
	return b.buf.Write(p)
}

func (b *limitBuffer) String() string { return b.buf.String() }

// ReadRepo reads the identity, the worktree list and the local branches of the
// repository at path. The three shared reads cost three short processes; none
// of them looks at a working tree.
func (g Git) ReadRepo(ctx context.Context, path string) (RepoData, error) {
	if _, err := os.Stat(path); err != nil {
		return RepoData{}, err
	}
	head, err := g.output(ctx, path, "rev-parse", "--path-format=absolute", "--git-common-dir", "--is-bare-repository")
	if err != nil {
		return RepoData{}, err
	}
	lines := strings.Split(strings.TrimSpace(string(head)), "\n")
	if len(lines) < 2 || lines[0] == "" {
		return RepoData{}, ErrNotRepository
	}
	data := RepoData{ID: cleanGitDir(repository.HostPath(path, lines[0])), Bare: strings.TrimSpace(lines[1]) == "true"}

	list, err := g.output(ctx, path, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return RepoData{}, err
	}
	data.Worktrees = ParseWorktrees(list)
	for i := range data.Worktrees {
		w := &data.Worktrees[i]
		w.Path = repository.HostPath(path, w.Path)
		if _, err := os.Lstat(w.Path); err != nil && errors.Is(err, os.ErrNotExist) {
			w.Missing = true
		}
	}

	refs, err := g.output(ctx, path, "for-each-ref", "--sort=-committerdate", "--format="+branchFormat, "refs/heads/")
	if err != nil {
		return RepoData{}, err
	}
	data.Branches = ParseBranches(refs)
	return data, nil
}

func cleanGitDir(dir string) string {
	dir = filepath.Clean(strings.TrimSpace(dir))
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		return resolved
	}
	return dir
}

// ReadStatus counts the changes in one worktree. The output is parsed as it is
// printed, so a working tree with a very long change list costs time but not
// memory. A worktree whose directory is gone reports os.ErrNotExist.
func (g Git) ReadStatus(ctx context.Context, worktree string) (result Status, err error) {
	if _, err := os.Stat(worktree); err != nil {
		return Status{}, err
	}
	defer func() {
		g.begin(worktree, []string{"status", "--porcelain=v2", "-z", "--branch", "--untracked-files=normal", "--ignore-submodules=dirty"})(err)
	}()
	ctx, cancel := context.WithTimeout(ctx, g.timeout())
	defer cancel()
	cmd := g.command(ctx, worktree, "status", "--porcelain=v2", "-z", "--branch",
		"--untracked-files=normal", "--ignore-submodules=dirty")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return Status{}, err
	}
	errOut := &limitBuffer{max: 4 << 10}
	cmd.Stderr = errOut
	if err := cmd.Start(); err != nil {
		return Status{}, err
	}
	status, parseErr := ParseStatus(stdout)
	// Drain what the parser left, so the process can exit.
	_, _ = io.Copy(io.Discard, stdout)
	waitErr := cmd.Wait()
	if ctxErr := ctx.Err(); ctxErr != nil {
		return Status{}, ctxErr
	}
	if waitErr != nil {
		return Status{}, commandError([]string{"status"}, waitErr, errOut.String())
	}
	if parseErr != nil {
		return Status{}, parseErr
	}
	status.Succeeded(g.now())
	return status, nil
}

// ParseWorktrees reads "git worktree list --porcelain -z". Each attribute ends
// with a NUL and each worktree with an empty one. The first worktree is the
// main one.
func ParseWorktrees(data []byte) []Worktree {
	var (
		out  []Worktree
		cur  Worktree
		open bool
	)
	finish := func() {
		if open {
			cur.Main = len(out) == 0
			out = append(out, cur)
		}
		cur, open = Worktree{}, false
	}
	for len(data) > 0 {
		var field []byte
		if i := bytes.IndexByte(data, 0); i >= 0 {
			field, data = data[:i], data[i+1:]
		} else {
			field, data = data, nil
		}
		if len(field) == 0 {
			finish()
			continue
		}
		key, value, _ := bytes.Cut(field, []byte{' '})
		switch string(key) {
		case "worktree":
			finish()
			cur.Path, open = string(value), true
		case "HEAD":
			cur.Head = shortHead(string(value))
		case "branch":
			cur.Branch = strings.TrimPrefix(string(value), "refs/heads/")
		case "detached":
			cur.Detached = true
		case "bare":
			cur.Bare = true
		case "locked":
			cur.Locked = true
		case "prunable":
			cur.Prunable = true
		}
	}
	finish()
	return out
}

func shortHead(sha string) string {
	if len(sha) > headLength {
		return sha[:headLength]
	}
	return sha
}

// branchFormat lists a branch's name, last commit time, upstream and tracking
// summary, one branch per line with NUL between the fields. The name is cut
// from the full reference so a name that is also a tag stays unambiguous.
const branchFormat = "%(refname:lstrip=2)%00%(committerdate:unix)%00%(upstream:short)%00%(upstream:track)"

// ParseBranches reads the output of for-each-ref with branchFormat.
func ParseBranches(data []byte) []Branch {
	var out []Branch
	for len(data) > 0 {
		var line []byte
		if i := bytes.IndexByte(data, '\n'); i >= 0 {
			line, data = data[:i], data[i+1:]
		} else {
			line, data = data, nil
		}
		if len(line) == 0 {
			continue
		}
		fields := bytes.SplitN(line, []byte{0}, 4)
		if len(fields) < 4 || len(fields[0]) == 0 {
			continue
		}
		when, _ := strconv.ParseInt(string(fields[1]), 10, 64)
		out = append(out, Branch{
			Name:     string(fields[0]),
			Commit:   when,
			Upstream: string(fields[2]),
			Gone:     bytes.Contains(fields[3], []byte("gone")),
			WT:       -1,
		})
		last := &out[len(out)-1]
		last.Ahead, last.Behind = parseTrack(fields[3])
	}
	return out
}

// ParseStatus counts the records of "git status --porcelain=v2 -z --branch".
// It keeps no path: a record's first characters say what kind it is, and the
// rest is skipped as it streams past.
func ParseStatus(r io.Reader) (Status, error) {
	var status Status
	reader := bufio.NewReaderSize(r, 64<<10)
	skipNext := false
	for {
		record, tooLong, err := readRecord(reader)
		if len(record) > 0 || tooLong {
			if skipNext {
				// The original path that follows a rename or a copy.
				skipNext = false
			} else {
				countRecord(&status, record, &skipNext)
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return status, nil
			}
			return status, err
		}
	}
}

// readRecord reads up to the next NUL and returns only the start of the
// record: a path longer than the buffer is skipped, not stored.
func readRecord(r *bufio.Reader) (head []byte, tooLong bool, err error) {
	chunk, err := r.ReadSlice(0)
	if errors.Is(err, bufio.ErrBufferFull) {
		head = append([]byte(nil), chunk[:min(len(chunk), 64)]...)
		for errors.Is(err, bufio.ErrBufferFull) {
			_, err = r.ReadSlice(0)
		}
		return head, true, err
	}
	if len(chunk) > 0 && chunk[len(chunk)-1] == 0 {
		chunk = chunk[:len(chunk)-1]
	}
	return chunk, false, err
}

func countRecord(status *Status, record []byte, skipNext *bool) {
	if len(record) < 2 {
		return
	}
	switch record[0] {
	case '#':
		if bytes.HasPrefix(record, []byte("# branch.ab ")) {
			var ahead, behind int32
			if _, err := fmt.Sscanf(string(record[len("# branch.ab "):]), "+%d -%d", &ahead, &behind); err == nil {
				status.Ahead, status.Behind = ahead, behind
			}
		}
	case '1':
		status.Changed++
	case '2':
		status.Changed++
		*skipNext = true
	case 'u':
		status.Changed++
		status.Conflicts++
	case '?':
		status.Untracked++
	}
}

// parseTrack reads for-each-ref's "[ahead 2, behind 1]".
func parseTrack(field []byte) (ahead, behind int32) {
	text := string(field)
	for _, part := range strings.Split(strings.Trim(text, "[] "), ",") {
		part = strings.TrimSpace(part)
		if n, ok := strings.CutPrefix(part, "ahead "); ok {
			v, _ := strconv.Atoi(n)
			ahead = int32(v)
		} else if n, ok := strings.CutPrefix(part, "behind "); ok {
			v, _ := strconv.Atoi(n)
			behind = int32(v)
		}
	}
	return ahead, behind
}

// BaseStats is how far each local branch is from the default branch.
type BaseStats struct {
	Base   string
	Counts map[string][2]int32 // branch name -> ahead, behind
}

// ErrNoBase says the repository has no default branch to compare with, or the
// installed Git cannot count commits for many branches in one call.
var ErrNoBase = errors.New("no default branch to compare with")

// DefaultBranch finds the branch the others are compared with: what the remote
// calls its HEAD, else main or master.
func (g Git) DefaultBranch(ctx context.Context, path string) string {
	if out, err := g.output(ctx, path, "symbolic-ref", "--short", "-q", "refs/remotes/origin/HEAD"); err == nil {
		if name := strings.TrimPrefix(strings.TrimSpace(string(out)), "origin/"); name != "" {
			if _, err := g.output(ctx, path, "rev-parse", "--verify", "-q", "refs/heads/"+name); err == nil {
				return name
			}
		}
	}
	for _, name := range []string{"main", "master"} {
		if _, err := g.output(ctx, path, "rev-parse", "--verify", "-q", "refs/heads/"+name); err == nil {
			return name
		}
	}
	return ""
}

// ReadBaseStats counts every branch's commits ahead of and behind the default
// branch in one call, so a repository with hundreds of branches costs one
// process. Git older than 2.41 cannot do it and reports ErrNoBase.
func (g Git) ReadBaseStats(ctx context.Context, path string) (BaseStats, error) {
	base := g.DefaultBranch(ctx, path)
	if base == "" {
		return BaseStats{}, ErrNoBase
	}
	out, err := g.output(ctx, path, "for-each-ref", "--format=%(refname:lstrip=2)%00%(ahead-behind:refs/heads/"+base+")", "refs/heads/")
	if err != nil {
		if ctx.Err() != nil {
			return BaseStats{}, err
		}
		return BaseStats{}, ErrNoBase
	}
	stats := BaseStats{Base: base, Counts: make(map[string][2]int32)}
	for _, line := range strings.Split(string(out), "\n") {
		name, counts, ok := strings.Cut(line, "\x00")
		if !ok || name == "" {
			continue
		}
		var a, b int32
		if f := strings.Fields(counts); len(f) == 2 {
			x, _ := strconv.Atoi(f[0])
			y, _ := strconv.Atoi(f[1])
			a, b = int32(x), int32(y)
		}
		stats.Counts[name] = [2]int32{a, b}
	}
	return stats, nil
}

// DiffSize is how much a branch changes against the default branch.
type DiffSize struct{ Files, Added, Removed int32 }

// ReadDiffSize counts the files a branch changed since it left the base,
// the same changes a merge request shows. Only the totals are read.
func (g Git) ReadDiffSize(ctx context.Context, path, base, branch string) (DiffSize, error) {
	out, err := g.output(ctx, path, "diff", "--shortstat", "--no-ext-diff", "--no-color",
		"refs/heads/"+base+"...refs/heads/"+branch, "--")
	if err != nil {
		return DiffSize{}, err
	}
	return parseShortstat(string(out)), nil
}

// parseShortstat reads " 3 files changed, 10 insertions(+), 2 deletions(-)".
func parseShortstat(text string) DiffSize {
	var d DiffSize
	for _, part := range strings.Split(strings.TrimSpace(text), ",") {
		f := strings.Fields(part)
		if len(f) < 2 {
			continue
		}
		n, err := strconv.Atoi(f[0])
		if err != nil {
			continue
		}
		switch {
		case strings.HasPrefix(f[1], "file"):
			d.Files = int32(n)
		case strings.HasPrefix(f[1], "insertion"):
			d.Added = int32(n)
		case strings.HasPrefix(f[1], "deletion"):
			d.Removed = int32(n)
		}
	}
	return d
}

// Commit is one line of a history list.
type Commit struct {
	Hash, Short string
	At          int64
	Author      string
	Email       string
	Parents     []string
	Subject     string
}

// ReadLog lists n commits of ref (empty: HEAD) in the folder, after skipping
// the first skip, so a long history is read a page at a time. Only names,
// times, parents and subjects are read: no diff, so a page costs the same
// however large its commits are.
func (g Git) ReadLog(ctx context.Context, dir, ref string, skip, n int) ([]Commit, error) {
	return g.ReadLogWith(ctx, dir, ref, skip, n, LogOptions{})
}

// LogOptions narrow and order a history read. The zero value is Git's default
// order, with every commit.
type LogOptions struct {
	// Topological keeps the commits of a branch together; false orders them by
	// date, newest first, with parents below their children.
	Topological bool
	// Message keeps the commits whose message holds this text, and Author those
	// whose author name or email does; both ignore case and read as plain text.
	Message, Author string
}

// args are the log arguments the options stand for.
func (o LogOptions) args() []string {
	args := []string{"--date-order"}
	if o.Topological {
		args = []string{"--topo-order"}
	}
	if o.Message != "" || o.Author != "" {
		args = append(args, "--regexp-ignore-case", "--fixed-strings")
	}
	if o.Message != "" {
		args = append(args, "--grep="+o.Message)
	}
	if o.Author != "" {
		args = append(args, "--author="+o.Author)
	}
	return args
}

// ReadLogWith is ReadLog with an order and a filter.
func (g Git) ReadLogWith(ctx context.Context, dir, ref string, skip, n int, opts LogOptions) ([]Commit, error) {
	args := []string{"log", "--skip", strconv.Itoa(skip), "-n", strconv.Itoa(n), "--no-color", "--no-show-signature",
		"--format=%H%x00%h%x00%at%x00%an%x00%ae%x00%P%x00%s"}
	args = append(args, opts.args()...)
	if ref != "" {
		args = append(args, ref)
	}
	args = append(args, "--")
	out, err := g.output(ctx, dir, args...)
	if err != nil {
		return nil, err
	}
	var commits []Commit
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.SplitN(line, "\x00", 7)
		if len(f) < 7 {
			continue
		}
		at, _ := strconv.ParseInt(f[2], 10, 64)
		commits = append(commits, Commit{Hash: f[0], Short: f[1], At: at, Author: f[3], Email: f[4],
			Parents: strings.Fields(f[5]), Subject: f[6]})
	}
	return commits, nil
}

// ReadRemoteURL is the address of the repository's remote, origin first, or ""
// when it has none. The history uses it to find authors' pictures.
func (g Git) ReadRemoteURL(ctx context.Context, dir string) string {
	out, err := g.output(ctx, dir, "remote")
	if err != nil {
		return ""
	}
	names := strings.Fields(string(out))
	sort.SliceStable(names, func(i, j int) bool { return names[i] == "origin" && names[j] != "origin" })
	for _, name := range names {
		if url, err := g.output(ctx, dir, "remote", "get-url", name); err == nil {
			if u := strings.TrimSpace(string(url)); u != "" {
				return u
			}
		}
	}
	return ""
}

// ReadLogStats counts the lines each commit of the same page added and deleted.
// It is a second read, so the list shows at once and the squares fill in as the
// counts arrive. A merge is counted against its first parent, as the repository
// tab and the files of the commit are, so its squares match the diff it opens.
func (g Git) ReadLogStats(ctx context.Context, dir, ref string, skip, n int) (map[string]DiffSize, error) {
	return g.ReadLogStatsWith(ctx, dir, ref, skip, n, LogOptions{})
}

// ReadLogStatsWith counts the page ReadLogWith reads with the same options.
func (g Git) ReadLogStatsWith(ctx context.Context, dir, ref string, skip, n int, opts LogOptions) (map[string]DiffSize, error) {
	args := []string{"log", "--skip", strconv.Itoa(skip), "-n", strconv.Itoa(n), "--no-color", "--no-show-signature",
		"--no-ext-diff", "--no-renames", "--diff-merges=first-parent", "--shortstat", "--format=%x01%H"}
	args = append(args, opts.args()...)
	if ref != "" {
		args = append(args, ref)
	}
	args = append(args, "--")
	out, err := g.output(ctx, dir, args...)
	if err != nil {
		return nil, err
	}
	stats := make(map[string]DiffSize, n)
	current := ""
	for _, line := range strings.Split(string(out), "\n") {
		switch {
		case strings.HasPrefix(line, "\x01"):
			current = line[1:]
			stats[current] = DiffSize{}
		case current != "" && strings.Contains(line, "changed"):
			stats[current] = parseShortstat(line)
		}
	}
	return stats, nil
}

// FileChange is one changed file. Status is one letter: M modified, A added,
// D deleted, R renamed, T type changed, U conflicted, ? untracked.
type FileChange struct {
	Status string
	Path   string
}

// Files is a bounded list of changed files with the whole count.
type Files struct {
	List  []FileChange
	Total int
}

// ReadChangedFiles lists what is changed in a worktree: the same files the
// status counts cover, with their paths, keeping at most limit of them. Only
// names are read, never contents.
func (g Git) ReadChangedFiles(ctx context.Context, worktree string, limit int) (Files, error) {
	out, err := g.output(ctx, worktree, "status", "--porcelain=v2", "-z", "--untracked-files=normal", "--ignore-submodules=dirty")
	if err != nil {
		return Files{}, err
	}
	return parseChangedFiles(out, limit), nil
}

func parseChangedFiles(data []byte, limit int) Files {
	var files Files
	add := func(status, path string) {
		files.Total++
		if len(files.List) < limit {
			files.List = append(files.List, FileChange{Status: status, Path: path})
		}
	}
	letter := func(xy string) string {
		for _, c := range []byte(xy) {
			if c != '.' {
				return string(c)
			}
		}
		return "M"
	}
	records := strings.Split(string(data), "\x00")
	for i := 0; i < len(records); i++ {
		rec := records[i]
		if len(rec) < 3 {
			continue
		}
		switch rec[0] {
		case '1':
			if f := strings.SplitN(rec, " ", 9); len(f) == 9 {
				add(letter(f[1]), f[8])
			}
		case '2':
			if f := strings.SplitN(rec, " ", 10); len(f) == 10 {
				add("R", f[9])
			}
			i++ // the original path follows as its own record
		case 'u':
			if f := strings.SplitN(rec, " ", 11); len(f) == 11 {
				add("U", f[10])
			}
		case '?':
			add("?", rec[2:])
		}
	}
	return files
}

// ReadBranchFiles lists the files a branch changes since it left base, with
// their status letters, keeping at most limit of them.
func (g Git) ReadBranchFiles(ctx context.Context, dir, base, branch string, limit int) (Files, error) {
	out, err := g.output(ctx, dir, "diff", "--name-status", "-z", "--no-renames", "--no-ext-diff", "--no-color",
		"refs/heads/"+base+"...refs/heads/"+branch, "--")
	if err != nil {
		return Files{}, err
	}
	var files Files
	parts := strings.Split(string(out), "\x00")
	for i := 0; i+1 < len(parts); i += 2 {
		files.Total++
		if len(files.List) < limit {
			files.List = append(files.List, FileChange{Status: parts[i][:1], Path: parts[i+1]})
		}
	}
	return files, nil
}

// ReadCommitFiles lists the files a commit changes, against its first parent,
// with the whole count; at most limit are kept.
func (g Git) ReadCommitFiles(ctx context.Context, dir, hash string, limit int) (Files, error) {
	out, err := g.output(ctx, dir, "show", "-m", "--first-parent", "--format=", "--name-status", "-z",
		"--no-renames", "--no-ext-diff", "--no-color", hash, "--")
	if err != nil {
		return Files{}, err
	}
	var files Files
	parts := strings.Split(string(out), "\x00")
	for i := 0; i+1 < len(parts); i += 2 {
		files.Total++
		if len(files.List) < limit && parts[i] != "" {
			files.List = append(files.List, FileChange{Status: parts[i][:1], Path: parts[i+1]})
		}
	}
	return files, nil
}

// ReadCommitPatch is what a commit changes in one file, as a unified patch. A
// patch over the output limit is an error, not a truncated read.
func (g Git) ReadCommitPatch(ctx context.Context, dir, hash, path string) (string, error) {
	out, err := g.output(ctx, dir, "show", "-m", "--first-parent", "--format=", "-p", "--no-renames", "--no-ext-diff",
		"--no-textconv", "--no-color", "--submodule", hash, "--", ":(top,literal)"+path)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// FileStat is one file of a commit with the lines it adds and removes.
type FileStat struct {
	Status         string
	Path           string
	Added, Deleted int
	// Binary files report no line counts.
	Binary bool
}

// commitStatLimit is the most files whose lines are counted: past it the
// counts are skipped, as the repository tab does for a very large commit.
const commitStatLimit = 2000

// ReadCommitMessage is the full message of a commit.
func (g Git) ReadCommitMessage(ctx context.Context, dir, hash string) (string, error) {
	out, err := g.output(ctx, dir, "show", "-s", "--format=%B", "--no-color", hash, "--")
	if err != nil {
		return "", err
	}
	return strings.TrimRight(string(out), "\r\n \t"), nil
}

// ReadCommitStats lists the files a commit changes against its first parent
// with the lines each adds and removes. It keeps at most limit files and
// returns the whole count; skipped says the line counts were left out because
// the commit changes too many files.
func (g Git) ReadCommitStats(ctx context.Context, dir, hash string, limit int) (files []FileStat, total int, skipped bool, err error) {
	names, err := g.ReadCommitFiles(ctx, dir, hash, limit)
	if err != nil {
		return nil, 0, false, err
	}
	files = make([]FileStat, len(names.List))
	for i, f := range names.List {
		files[i] = FileStat{Status: f.Status, Path: f.Path}
	}
	if names.Total > commitStatLimit {
		return files, names.Total, true, nil
	}
	out, err := g.output(ctx, dir, "show", "-m", "--first-parent", "--format=", "--numstat", "-z",
		"--no-renames", "--no-ext-diff", "--no-color", hash, "--")
	if err != nil {
		return nil, 0, false, err
	}
	at := make(map[string]int, len(files))
	for i := range files {
		at[files[i].Path] = i
	}
	// With -z and no renames, each record is "added\tdeleted\tpath\0".
	for _, record := range strings.Split(string(out), "\x00") {
		fields := strings.SplitN(record, "\t", 3)
		if len(fields) != 3 {
			continue
		}
		i, ok := at[fields[2]]
		if !ok {
			continue
		}
		if fields[0] == "-" || fields[1] == "-" {
			files[i].Binary = true
			continue
		}
		files[i].Added, _ = strconv.Atoi(fields[0])
		files[i].Deleted, _ = strconv.Atoi(fields[1])
	}
	return files, names.Total, false, nil
}

// ReadCommitPatchContext is ReadCommitPatch with the lines of context around
// each change, and whitespace ignored when asked.
func (g Git) ReadCommitPatchContext(ctx context.Context, dir, hash, path string, contextLines int, ignoreWhitespace bool) (string, error) {
	args := []string{"show", "-m", "--first-parent", "--format=", "-p", "--unified=" + strconv.Itoa(contextLines),
		"--no-renames", "--no-ext-diff", "--no-textconv", "--no-color", "--submodule"}
	if ignoreWhitespace {
		args = append(args, "-w")
	}
	out, err := g.output(ctx, dir, append(args, hash, "--", ":(top,literal)"+path)...)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// ErrBranchNotMerged means Git refused to delete a branch whose commits no
// other branch has. Deleting it anyway needs force.
var ErrBranchNotMerged = errors.New("branch is not fully merged")

// DeleteBranch deletes a local branch of the repository at dir and returns the
// commit it pointed at, so the caller can say how to bring it back. Without
// force, Git refuses a branch that is not merged and ErrBranchNotMerged comes
// back. Git also refuses a branch that a worktree has checked out.
func (g Git) DeleteBranch(ctx context.Context, dir, name string, force bool) (tip string, err error) {
	data, err := g.output(ctx, dir, "rev-parse", "--verify", "--quiet", "refs/heads/"+name+"^{commit}")
	if err != nil {
		return "", fmt.Errorf("%s is not a local branch", name)
	}
	tip = strings.TrimSpace(string(data))
	flag := "-d"
	if force {
		flag = "-D"
	}
	if _, err = g.output(ctx, dir, "branch", flag, "--", name); err != nil {
		if strings.Contains(err.Error(), "not fully merged") {
			return tip, ErrBranchNotMerged
		}
		return tip, err
	}
	return tip, nil
}

// RemoveWorktree removes a linked worktree of the repository at dir. Git
// refuses one with uncommitted changes unless force is set, and a locked one
// needs force twice.
func (g Git) RemoveWorktree(ctx context.Context, dir, path string, force bool) error {
	args := []string{"worktree", "remove"}
	if force {
		args = append(args, "--force", "--force")
	}
	_, err := g.output(ctx, dir, append(args, "--", path)...)
	return err
}
