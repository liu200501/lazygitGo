package repository

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"sync"

	"github.com/jesseduffield/lazygit/pkg/commands/models"
)

// recentMemoLimit is the largest read kept for reuse. A list paged far down is
// read once and held by the page showing it; a second copy here would outlive
// that page.
const recentMemoLimit = 1000

// recentCommitsMemo keeps the newest commits last read from every ref. Reading
// them in topological order walks the whole history, which takes about a second
// in a repository the size of Linux, and the app asks again after each refresh
// even when nothing was committed.
type recentCommitsMemo struct {
	mu      sync.Mutex
	key     string
	commits []*models.Commit
}

func (m *recentCommitsMemo) get(key string) ([]*models.Commit, bool) {
	if key == "" {
		return nil, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.key != key {
		return nil, false
	}
	return m.commits, true
}

func (m *recentCommitsMemo) put(key string, commits []*models.Commit) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.key, m.commits = key, commits
	if len(commits) > recentMemoLimit {
		m.key = ""
	}
	if m.key == "" {
		m.commits = nil
	}
}

// recentCommitsKey names what a read of the newest commits depends on, or ""
// when it cannot be named and must not be reused: every ref and where HEAD
// points, the read's size and order, and that no rebase is under way, since a
// rebase adds its pending commits to the list. head is the commit checked out,
// or "" when there is none yet.
func (s *gitSession) recentCommitsKey(limit int, topological bool) (key, head string) {
	var refs, symbolic string
	var refsErr, headErr error
	reusable := s.sshClient == nil && s.remote == nil && !s.jj.enabled() && !s.workingTreeState().Any()
	reads := s.newReadGroup(3)
	reads.Go(func() {
		head, headErr = s.cmd.New([]string{"git", "rev-parse", "--verify", "--quiet", "HEAD"}).RunWithOutput()
	})
	if reusable {
		reads.Go(func() {
			refs, refsErr = s.cmd.New([]string{"git", "for-each-ref", "--format=%(objectname) %(refname)"}).DontLog().RunWithOutput()
		})
		reads.Go(func() {
			// Whether HEAD is attached shows in the commits' decorations.
			symbolic, _ = s.cmd.New([]string{"git", "symbolic-ref", "--quiet", "HEAD"}).DontLog().RunWithOutput()
		})
	}
	fault := reads.Wait()
	if headErr != nil {
		return "", ""
	}
	head = strings.TrimSpace(head)
	if !reusable || refsErr != nil || fault != nil {
		return "", head
	}
	var b strings.Builder
	b.WriteString(strconv.Itoa(limit))
	b.WriteString(strconv.FormatBool(topological))
	b.WriteString(head)
	b.WriteString(strings.TrimSpace(symbolic))
	b.WriteString(refs)
	digest := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(digest[:]), head
}
