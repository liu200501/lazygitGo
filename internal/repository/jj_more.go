package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
)

// moreArgs is the command line of the actions this file adds. ok is false for
// the others. rev is the checked revset of Target.
func (a JJAction) moreArgs(rev string) (args []string, ok bool, err error) {
	revisions := func() (string, error) {
		if len(a.Revisions) == 0 {
			return "", errors.New("choose a change")
		}
		if len(a.Revisions) > 200 {
			return "", errors.New("choose at most 200 changes")
		}
		sets := make([]string, 0, len(a.Revisions))
		for _, revision := range a.Revisions {
			if !validHistoryPatchSHA(revision) {
				return "", errors.New("invalid jj target")
			}
			sets = append(sets, jjIDRevset(revision))
		}
		return "visible() & (" + strings.Join(sets, " | ") + ")", nil
	}
	switch a.Kind {
	case JJRevert:
		// Below the working copy, so that the edits in progress stay on top.
		return []string{"revert", "--revision", rev, "--insert-before", "@"}, true, nil
	case JJSquashInto:
		if !validHistoryPatchSHA(a.Destination) || a.Destination == a.Target {
			return nil, true, errors.New("choose another change to move the edits into")
		}
		args = []string{"squash", "--from", rev, "--into", "visible() & " + jjIDRevset(a.Destination)}
		if message := strings.TrimSpace(a.Description); message != "" {
			args = append(args, "--message="+message)
		} else {
			args = append(args, "--use-destination-message")
		}
		args = append(args, "--")
		for _, path := range a.Paths {
			args = append(args, "root-file:"+jjQuote(path))
		}
		return args, true, nil
	case JJMetaEdit, JJResetAuthor:
		set, err := revisions()
		if err != nil {
			return nil, true, err
		}
		args = []string{"metaedit"}
		if a.Kind == JJResetAuthor {
			return append(args, "--update-author", set), true, nil
		}
		if a.Author != "" {
			name, email, found := strings.Cut(a.Author, " <")
			if !found || strings.TrimSpace(name) == "" || len(email) < 2 || !strings.HasSuffix(email, ">") ||
				strings.ContainsAny(a.Author, "\x00\r\n") {
				return nil, true, errors.New("a name and an email are needed")
			}
			args = append(args, "--author="+a.Author)
		}
		if a.AuthorDate != "" {
			if _, err := time.Parse(time.RFC3339, a.AuthorDate); err != nil {
				return nil, true, errors.New("invalid date")
			}
			args = append(args, "--author-timestamp="+a.AuthorDate)
		}
		if len(args) == 1 {
			return nil, true, errors.New("choose an author or a date")
		}
		return append(args, set), true, nil
	case JJSign, JJUnsign:
		set, err := revisions()
		if err != nil {
			return nil, true, err
		}
		verb := "sign"
		if a.Kind == JJUnsign {
			verb = "unsign"
		}
		return []string{verb, "--revision", set}, true, nil
	case JJConverge:
		if strings.Trim(a.Name, "zyxwvutsrqponmlk") != "" || a.Name == "" {
			return nil, true, errors.New("choose a divergent change")
		}
		return []string{"converge", "--no-interactive", "--revision", "change_id(" + jjQuote(a.Name) + ")"}, true, nil
	case JJWorkspaceRename, JJWorkspaceRemove:
		name := a.Name
		if a.Kind == JJWorkspaceRename {
			name = a.NewName
		}
		if !jjValidName(name) || strings.ContainsAny(name, "/\\") || strings.HasPrefix(name, "-") {
			return nil, true, errors.New("invalid workspace name")
		}
		if a.Kind == JJWorkspaceRename {
			return []string{"workspace", "rename", "--", name}, true, nil
		}
		return []string{"workspace", "remove", "--", name}, true, nil
	case JJNext:
		return []string{"next"}, true, nil
	case JJPrev:
		return []string{"prev"}, true, nil
	case JJFix:
		return []string{"fix", "--source", rev}, true, nil
	case JJIgnore:
		if len(a.Files) == 0 {
			return nil, true, errors.New("choose a file")
		}
		args = []string{"file", "untrack", "--"}
		for _, file := range a.Files {
			if file.Path == "" || !file.Added || file.JJConflict {
				return nil, true, errors.New("only a file this change adds can be ignored")
			}
			args = append(args, "root-file:"+jjQuote(file.Path))
		}
		return args, true, nil
	case JJWriteResult:
		if a.File.Path == "" || !a.File.JJConflict {
			return nil, true, errors.New("choose a conflicted file")
		}
		return nil, true, nil
	}
	return nil, false, nil
}

// applyJJIgnore writes the rule first: jj untracks only a file that is ignored.
func (s *gitSession) applyJJIgnore(ctx context.Context, action JJAction, args []string) error {
	filename := s.joinPath(s.git.RepoPaths.WorktreePath(), ".gitignore")
	if action.Local {
		if s.jj.own != nil {
			return errors.New("this repository has no .git/info/exclude; use .gitignore")
		}
		dir := s.joinPath(s.git.RepoPaths.RepoGitDirPath(), "info")
		if err := s.fileService().MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("exclude file: %w", err)
		}
		filename = s.joinPath(dir, "exclude")
	}
	for _, file := range action.Files {
		if err := s.appendIgnoreRule(filename, file.Path); err != nil {
			return fmt.Errorf("ignore file: %w", err)
		}
	}
	_, err := s.jjOutput(ctx, args...)
	return err
}

// applyJJResult writes a conflicted file whose conflicts were settled. The next
// snapshot records it, and the file is then no longer in conflict.
func (s *gitSession) applyJJResult(action JJAction) error {
	name := s.joinPath(s.git.RepoPaths.WorktreePath(), action.File.Path)
	mode := os.FileMode(0o644)
	info, err := s.fileService().Lstat(name)
	if err != nil {
		return fmt.Errorf("write the resolved file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return errors.New("only a regular file can be resolved here")
	}
	if info.Mode().Perm() != 0 {
		mode = info.Mode().Perm()
	}
	return s.fileService().WriteFileAtomic(name, []byte(action.Result), mode)
}

// applyJJConverge reports what jj said when it could not combine the versions:
// it then exits without an error and without a new operation.
func (s *gitSession) applyJJConverge(ctx context.Context, view jjView, args []string) error {
	_, stderr, err := s.jjOutputs(ctx, args...)
	if err != nil {
		return err
	}
	current, err := s.jjOutput(ctx, "--ignore-working-copy", "op", "log", "--no-graph", "-n", "1", "-T", "self.id()")
	if err != nil {
		return err
	}
	if strings.TrimSpace(current) == view.operation {
		return errors.New(strings.TrimSpace("jj could not combine the versions by itself. Keep one and abandon the others.\n" + RedactSecrets(stderr)))
	}
	return nil
}

// JJMoreSession reads what the further jj actions ask about first.
type JJMoreSession interface {
	// JJBookmarkDrops lists the commits a local bookmark stops reaching when it
	// moves to target.
	JJBookmarkDrops(ctx context.Context, name, target string) ([]JJPushCommit, bool, error)
	// JJConflictText is a conflicted file of the working copy with Git's
	// markers, whichever style jj writes.
	JJConflictText(ctx context.Context, file File) (string, error)
	// JJInterdiff compares what two changes do, leaving out what their bases
	// differ in.
	JJInterdiff(ctx context.Context, from, to string) (string, error)
	// JJRun runs a shell command on changes and returns what it printed.
	JJRun(ctx context.Context, run JJRunRequest) (string, error)
}

func (s *gitSession) JJBookmarkDrops(ctx context.Context, name, target string) ([]JJPushCommit, bool, error) {
	if !s.jj.enabled() {
		return nil, false, errJJOnly
	}
	if !jjValidName(name) || !validHistoryPatchSHA(target) {
		return nil, false, errors.New("invalid jj target")
	}
	return s.jjPushCommits(ctx, jjIDRevset(target)+"..bookmarks(exact:"+jjQuote(name)+")")
}

func (s *gitSession) JJConflictText(ctx context.Context, file File) (string, error) {
	if !s.jj.enabled() {
		return "", errJJOnly
	}
	if !file.JJConflict || file.jjCommit == "" {
		return "", errors.New("choose a conflicted file")
	}
	return s.jjRead(ctx, "--config=ui.conflict-marker-style=git", "file", "show", "-r", jjIDRevset(file.jjCommit),
		"--", "root-file:"+jjQuote(file.Path))
}

func (s *gitSession) JJInterdiff(ctx context.Context, from, to string) (string, error) {
	if !s.jj.enabled() {
		return "", errJJOnly
	}
	if !validHistoryPatchSHA(from) || !validHistoryPatchSHA(to) {
		return "", errors.New("invalid jj target")
	}
	return s.jjRead(ctx, "interdiff", "--git", "--from", jjIDRevset(from), "--to", jjIDRevset(to))
}

// JJRunKind is what a command is run for.
type JJRunKind uint8

const (
	// JJRunCheck runs it on each change and throws its edits away.
	JJRunCheck JJRunKind = iota + 1
	// JJRunRewrite keeps its edits in each change.
	JJRunRewrite
	// JJRunBisect looks for the first change it fails on.
	JJRunBisect
)

// JJRunRequest is a command and the changes it runs on.
type JJRunRequest struct {
	Kind    JJRunKind
	Command string
	// Revisions are the changes to run on.
	Revisions []string
	// Good and Bad are the ends of a bisect.
	Good, Bad string
}

// jjShell runs a command line with Git's own shell on every system, in the
// directory jj starts it in: Git would otherwise go to the top of the
// repository around it.
func jjShell(command string) []string {
	return []string{"git", "-c", "alias.lazygitgo-run=!f() { cd \"${GIT_PREFIX:-.}\" || exit 127; " +
		"unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR GIT_PREFIX; eval \"$1\"; }; f", "lazygitgo-run", command}
}

func (r JJRunRequest) args() ([]string, error) {
	if strings.TrimSpace(r.Command) == "" || strings.ContainsRune(r.Command, 0) {
		return nil, errors.New("enter a command")
	}
	if r.Kind == JJRunBisect {
		if !validHistoryPatchSHA(r.Good) || !validHistoryPatchSHA(r.Bad) || r.Good == r.Bad {
			return nil, errors.New("choose a good change and a bad one")
		}
		args := []string{"bisect", "run", "--range", jjIDRevset(r.Good) + ".." + jjIDRevset(r.Bad), "--"}
		return append(args, jjShell(r.Command)...), nil
	}
	set, err := JJAction{Kind: JJSign, Revisions: r.Revisions}.signRevset()
	if err != nil {
		return nil, err
	}
	args := []string{"run", "--revision", set}
	switch r.Kind {
	case JJRunCheck:
		args = append(args, "--ignore-changes", "--ignore-errors")
	case JJRunRewrite:
	default:
		return nil, errors.New("unknown jj action")
	}
	return append(append(args, "--"), jjShell(r.Command)...), nil
}

// signRevset is the revset of Revisions, checked as every action's are.
func (a JJAction) signRevset() (string, error) {
	args, err := a.args()
	if err != nil {
		return "", err
	}
	return args[len(args)-1], nil
}

func (s *gitSession) JJRun(ctx context.Context, run JJRunRequest) (string, error) {
	if !s.jj.enabled() {
		return "", errJJOnly
	}
	view, ok := ctx.Value(repositoryViewKey{}).(jjView)
	if !ok || view.operation == "" {
		return "", ErrJJOperationChanged
	}
	if run.Kind == JJRunBisect && !validHistoryPatchSHA(run.Good) {
		id, _, err := s.jjResolveOne(ctx, run.Good, strings.TrimPrefix(jjBranchRevset(strings.TrimSpace(run.Good)), "::"))
		if err != nil {
			return "", err
		}
		if id == "" {
			return "", fmt.Errorf("no change is named %q", run.Good)
		}
		run.Good = id
	}
	args, err := run.args()
	if err != nil {
		return "", err
	}
	unlock := s.lockWorktreeMutation()
	defer unlock()
	if err := s.checkJJOperation(ctx, view); err != nil {
		return "", err
	}
	stdout, stderr, runErr := s.jjOutputs(ctx, args...)
	if run.Kind == JJRunBisect {
		// The search leaves the working copy on the last change it tried. Go
		// back to where the user was, also when it was stopped or failed.
		back := context.WithoutCancel(ctx)
		if _, err := s.jjOutput(back, "op", "restore", view.operation); err != nil {
			return "", errors.Join(runErr, fmt.Errorf("go back to the change before the search: %w", err))
		}
	}
	return RedactSecrets(strings.TrimSpace(stdout + "\n" + stderr)), runErr
}

// PreviewJJPushBookmarks reads what publishing many bookmarks at once does:
// every local one, or only those the remote already has.
func (s *gitSession) PreviewJJPushBookmarks(ctx context.Context, remote string, all bool) (JJPushPreview, error) {
	p := JJPushPreview{remote: remote, many: jjPushTracked}
	if all {
		p.many = jjPushAll
	}
	return s.previewJJPush(ctx, p, func(p *JJPushPreview) (string, error) {
		on := "remote=exact:" + jjQuote(p.remote)
		var err error
		// What would leave the remote is told by the tracked bookmarks alone.
		p.Removed, p.MoreRemoved, err = s.jjPushCommits(ctx, "bookmarks().."+"tracked_remote_bookmarks("+on+")")
		if err != nil {
			return "", err
		}
		local := "bookmarks()"
		if !all {
			names, err := s.jjTrackedNames(ctx, p.remote)
			if err != nil {
				return "", err
			}
			local = "none()"
			if len(names) > 0 {
				local = strings.Join(names, " | ")
			}
		}
		p.Added, p.MoreAdded, err = s.jjPushCommits(ctx, "coalesce(remote_bookmarks("+on+"), root())..("+local+")")
		return "", err
	})
}

// jjTrackedNames are the revsets of the local bookmarks a remote also has.
func (s *gitSession) jjTrackedNames(ctx context.Context, remote string) ([]string, error) {
	local, remotes, err := s.jjBookmarks(ctx, nil)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, r := range remotes {
		if r.Name != remote {
			continue
		}
		for _, b := range r.Branches {
			if b.JJBookmark.Tracked && slices.ContainsFunc(local, func(l Branch) bool { return l.Name == b.Name }) {
				names = append(names, "bookmarks(exact:"+jjQuote(b.Name)+")")
			}
		}
	}
	return names, nil
}

type jjPushMany uint8

const (
	jjPushAll jjPushMany = iota + 1
	jjPushTracked
)

// jjRemote runs one change to the remotes with jj, which keeps its own record
// of their bookmarks.
func (s *gitSession) jjRemote(ctx context.Context, args ...string) error {
	unlock := s.lockWorktreeMutation()
	defer unlock()
	_, err := s.jjOutput(ctx, append([]string{"--ignore-working-copy", "git", "remote"}, args...)...)
	return safeNetworkError(err, false)
}
