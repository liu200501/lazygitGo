package repository

import (
	"slices"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
	"github.com/jesseduffield/lazygit/pkg/commands/git_commands"
	"github.com/jesseduffield/lazygit/pkg/commands/oscommands"
)

// readGroup runs independent reads side by side in a local repository, where
// most of a short Git command's time is starting it. Over SSH a connection only
// takes so many commands at once, and jj takes its own locks, so there each read
// waits for the one before.
type readGroup struct {
	group   safego.Group
	inOrder bool
	slots   chan struct{}
}

// newReadGroup returns a group that runs at most limit reads at once.
func (s *gitSession) newReadGroup(limit int) *readGroup {
	return &readGroup{
		inOrder: s.sshClient != nil || s.remote != nil || s.jj.enabled(),
		slots:   make(chan struct{}, limit),
	}
}

func (g *readGroup) Go(fn func()) {
	if g.inOrder {
		fn()
		return
	}
	g.group.Go(func() {
		g.slots <- struct{}{}
		defer func() { <-g.slots }()
		fn()
	})
}

// Wait returns the first panic of the reads as an error.
func (g *readGroup) Wait() error { return g.group.Wait() }

// maxHistoryTips bounds the revisions named on one command line.
const maxHistoryTips = 150

// unmergedTips names the commits that a read of every ref has to start from:
// head, and the refs and worktrees whose commits head does not contain. Git
// lists the same commits from these as from --all. To put parents after their
// children, though, it first walks down to the oldest commit it was given, so
// one old release tag among the refs costs a walk of the whole history.
//
// It returns nil when --all should be used: without a commit-graph Git walks
// everything either way, older versions of Git are slow to tell which refs are
// merged, and a very long list does not fit on a command line.
func (s *gitSession) unmergedTips(head string) []string {
	if s.sshClient != nil || s.remote != nil || s.jj.enabled() || head == "" ||
		!s.git.Version.IsAtLeast(2, 41, 0) || !s.commitGraphPresent() {
		return nil
	}
	var refs, worktrees string
	var refsErr, worktreesErr error
	reads := s.newReadGroup(2)
	reads.Go(func() {
		refs, refsErr = s.cmd.New([]string{"git", "for-each-ref", "--no-merged=" + head, "--format=%(objectname) %(refname)"}).DontLog().RunWithOutput()
	})
	// --all also starts from the HEAD of every other worktree.
	reads.Go(func() {
		worktrees, worktreesErr = s.cmd.New([]string{"git", "worktree", "list", "--porcelain"}).DontLog().RunWithOutput()
	})
	if reads.Wait() != nil || refsErr != nil || worktreesErr != nil {
		return nil
	}
	tips := []string{head}
	add := func(hash string) {
		if strings.Trim(hash, "0") != "" && !slices.Contains(tips, hash) {
			tips = append(tips, hash)
		}
	}
	for line := range strings.Lines(refs) {
		hash, ref, ok := strings.Cut(strings.TrimSpace(line), " ")
		if ok && !loaderExcludesRef(ref) {
			add(hash)
		}
		if len(tips) > maxHistoryTips {
			return nil
		}
	}
	for line := range strings.Lines(worktrees) {
		if hash, ok := strings.CutPrefix(strings.TrimSpace(line), "HEAD "); ok {
			add(hash)
		}
	}
	if len(tips) > maxHistoryTips {
		return nil
	}
	return tips
}

// loaderExcludesRef reports whether loaderRefExclusion matches ref.
func loaderExcludesRef(ref string) bool {
	name, ok := strings.CutPrefix(ref, "refs/")
	return ok && len(name) > 1 && strings.IndexByte("jl", name[0]) >= 0 && strings.IndexByte("ja", name[1]) >= 0
}

// tipsBuilder makes lazygit's commit loader, which can name one revision or
// --all, start its log from tips instead.
type tipsBuilder struct {
	oscommands.ICmdObjBuilder
	tips []string
}

func (b tipsBuilder) New(args []string) *oscommands.CmdObj {
	if at := slices.Index(args, "--all"); at >= 0 && slices.Contains(args, loaderRefExclusion) {
		args = slices.Replace(slices.Clone(args), at, at+1, b.tips...)
		args = slices.DeleteFunc(args, func(arg string) bool { return arg == loaderRefExclusion })
	}
	return b.ICmdObjBuilder.New(args)
}

func (s *gitSession) loaderFrom(loader *git_commands.CommitLoader, tips []string) *git_commands.CommitLoader {
	return git_commands.NewCommitLoader(loader.Common, tipsBuilder{s.cmd, tips}, s.git.Status.WorkingTreeState, loader.GitCommon)
}
