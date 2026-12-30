// Package workbench keeps a local index of Git repositories, their worktrees
// and their branches, so the app can find the right working directory without
// opening a full repository session for each one.
//
// The package imports no UI code and never opens a repository session: it runs
// Git directly, keeps counts instead of file lists, and holds the index in
// compact form. Everything that touches the disk or a process takes a context,
// so a caller can cancel it the moment the answer is no longer wanted.
package workbench

import (
	"path/filepath"
	"strings"
)

// FormatVersion is written into the config and cache files. A cache with
// another version is dropped and rebuilt; it never blocks the app.
const FormatVersion = 1

// State is how far a stored reading can be trusted.
type State uint8

const (
	// StateUnknown means the value was never read.
	StateUnknown State = iota
	// StateFresh means the last read succeeded recently enough.
	StateFresh
	// StateStale means the last read succeeded, but long enough ago that the
	// value may no longer be true. A stale clean is not a confirmed Clean.
	StateStale
	// StateFailed means the last read failed. The previous value, if any, is
	// kept and shown beside the error.
	StateFailed
	// StateTimedOut means the last read ran out of time and its cause is not
	// known; the repository may simply be too large to check quickly.
	StateTimedOut
)

// Stamp says when a value was last read and how the last attempt ended. It is
// kept apart from the value so a failed refresh never discards a good reading.
type Stamp struct {
	// At is when the last successful read finished, in Unix seconds.
	At int64 `json:"at,omitempty"`
	// Err is the message of the last failed attempt, empty after a success.
	Err string `json:"err,omitempty"`
	// TimedOut marks a last attempt that ran out of time.
	TimedOut bool `json:"to,omitempty"`
	// Refreshing is runtime only: a read is in flight. It is never saved.
	Refreshing bool `json:"-"`
}

// State classifies the stamp at time now. ttl is how many seconds a successful
// read stays fresh; zero means it never goes stale.
func (s Stamp) State(now, ttl int64) State {
	switch {
	case s.TimedOut:
		return StateTimedOut
	case s.Err != "":
		return StateFailed
	case s.At == 0:
		return StateUnknown
	case ttl > 0 && now-s.At > ttl:
		return StateStale
	default:
		return StateFresh
	}
}

// Succeeded records a successful read at time now.
func (s *Stamp) Succeeded(now int64) {
	s.At, s.Err, s.TimedOut = now, "", false
}

// Failed records a failed read and keeps the earlier time, so the value read
// before it can still be shown with its age.
func (s *Stamp) Failed(message string, timedOut bool) {
	s.Err, s.TimedOut = message, timedOut
	if message == "" && timedOut {
		s.Err = "timed out"
	}
}

// Status is the working-tree state of one worktree. It holds counts only: the
// list of changed files is read on demand for the row being previewed and is
// never kept.
type Status struct {
	// Changed counts tracked entries with staged, unstaged or unmerged changes.
	Changed int32 `json:"c,omitempty"`
	// Untracked counts untracked paths, with an untracked folder as one path.
	Untracked int32 `json:"u,omitempty"`
	// Conflicts counts unmerged entries; they are also part of Changed.
	Conflicts int32 `json:"x,omitempty"`
	// Ahead and Behind compare with the upstream as last fetched.
	Ahead  int32 `json:"a,omitempty"`
	Behind int32 `json:"b,omitempty"`
	Stamp
}

// Dirty is how many paths differ from the last commit.
func (s Status) Dirty() int32 { return s.Changed + s.Untracked }

// Worktree is one working directory of a repository, the primary one included.
type Worktree struct {
	Path string `json:"p"`
	// Branch is the checked-out local branch, empty for a detached HEAD.
	Branch string `json:"b,omitempty"`
	// Head is the first characters of the commit HEAD points at.
	Head     string `json:"h,omitempty"`
	Detached bool   `json:"d,omitempty"`
	Bare     bool   `json:"bare,omitempty"`
	Main     bool   `json:"m,omitempty"`
	Locked   bool   `json:"l,omitempty"`
	Prunable bool   `json:"pr,omitempty"`
	// Missing is set when the directory is gone from the disk.
	Missing bool   `json:"x,omitempty"`
	Status  Status `json:"s"`

	// Commit is the time of the branch's last commit, filled in by Repo.Link.
	Commit int64 `json:"-"`
}

// Name is the folder the worktree lives in.
func (w *Worktree) Name() string { return filepath.Base(w.Path) }

// Branch is a local branch.
type Branch struct {
	Name string `json:"n"`
	// Commit is the time of the last commit, in Unix seconds.
	Commit   int64  `json:"t,omitempty"`
	Upstream string `json:"u,omitempty"`
	// Gone is set when the upstream branch no longer exists.
	Gone bool `json:"g,omitempty"`
	// Ahead and Behind count commits against the upstream, read with the list.
	Ahead  int32 `json:"a,omitempty"`
	Behind int32 `json:"d,omitempty"`
	// BaseAhead and BaseBehind count commits against Repo.Base. They are read
	// only when the branch is looked at, and BaseAt says when (0: never).
	BaseAhead  int32 `json:"ba,omitempty"`
	BaseBehind int32 `json:"bb,omitempty"`
	BaseAt     int64 `json:"bt,omitempty"`

	// WT is the index in Repo.Worktrees of the worktree that has the branch
	// checked out, or -1. Repo.Link fills it in; it is never saved.
	WT int32 `json:"-"`
}

// Repo is one Git repository, keyed by its common Git directory so linked
// worktrees belong together while independent clones stay apart.
type Repo struct {
	// ID is the cleaned common Git directory.
	ID string `json:"id"`
	// Path is the folder the user added.
	Path string `json:"p"`
	// Name is a name the user gave, empty to use the folder's.
	Name      string     `json:"n,omitempty"`
	Bare      bool       `json:"bare,omitempty"`
	Worktrees []Worktree `json:"w,omitempty"`
	Branches  []Branch   `json:"b,omitempty"`
	// Base is the branch the others are compared with: the default branch.
	Base string `json:"base,omitempty"`
	// Nick is the user's own name for finding the repository (see RepoConfig),
	// set from the configuration and never saved with the cache.
	Nick string `json:"-"`
	// Pinned keeps the repository at the top of the list; set from the
	// configuration and never saved with the cache.
	Pinned bool `json:"-"`
	// Meta stamps the worktree list and the branch list, which are read together.
	Meta Stamp `json:"m"`
}

// DisplayName is the name shown for the repository.
func (r *Repo) DisplayName() string {
	if name := strings.TrimSpace(r.Name); name != "" {
		return name
	}
	return RepoName(r.mainPath())
}

func (r *Repo) mainPath() string {
	for i := range r.Worktrees {
		if r.Worktrees[i].Main && !r.Worktrees[i].Bare {
			return r.Worktrees[i].Path
		}
	}
	return r.Path
}

// RepoName names a repository by its folder; a bare repository's ".git" or
// ".git" suffix is dropped so it reads as the project.
func RepoName(path string) string {
	base := filepath.Base(filepath.Clean(path))
	if base == ".git" {
		base = filepath.Base(filepath.Dir(filepath.Clean(path)))
	}
	return strings.TrimSuffix(base, ".git")
}

// Link ties each branch to the worktree that has it checked out and copies the
// branch's commit time onto that worktree. It runs after either list changes.
// Repeated upstream names are shared, since most branches track the same few.
func (r *Repo) Link() {
	byBranch := make(map[string]int32, len(r.Worktrees))
	for i := range r.Worktrees {
		r.Worktrees[i].Commit = 0
		if b := r.Worktrees[i].Branch; b != "" {
			byBranch[b] = int32(i)
		}
	}
	upstreams := make(map[string]string, 4)
	for i := range r.Branches {
		b := &r.Branches[i]
		b.WT = -1
		if b.Upstream != "" {
			if shared, ok := upstreams[b.Upstream]; ok {
				b.Upstream = shared
			} else {
				upstreams[b.Upstream] = b.Upstream
			}
		}
		if wt, ok := byBranch[b.Name]; ok {
			b.WT = wt
			r.Worktrees[wt].Commit = b.Commit
		}
	}
}

// TicketOf returns the first six or seven digit tracker number in s that is set
// off by punctuation or by the ends of the text, as in "fix_1234567" or
// "feature/1234567". The rule matches the one the Overview applies to commit
// subjects, so one number finds both a commit and the branch it came from.
func TicketOf(s string) string {
	for i := 0; i < len(s); {
		if !isDigit(s[i]) {
			i++
			continue
		}
		j := i
		for j < len(s) && isDigit(s[j]) {
			j++
		}
		if n := j - i; n >= 6 && n <= 7 && (i == 0 || !isAlnum(s[i-1])) && (j == len(s) || !isAlnum(s[j])) {
			return s[i:j]
		}
		i = j
	}
	return ""
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isAlnum(c byte) bool {
	return isDigit(c) || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}
