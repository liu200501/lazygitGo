package repository

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// JJActionSession runs native actions against the snapshot the user saw.
// Callers must pass snapshot.ReadContext(ctx), including for undo and redo.
type JJActionSession interface {
	ApplyJJAction(context.Context, JJAction) error
}

type JJActionKind uint8

const (
	JJNew JJActionKind = iota + 1
	JJEdit
	JJInsertBefore
	JJInsertAfter
	JJDescribeRevision
	JJCommitFile
	JJBookmarkCreate
	JJBookmarkMove
	JJBookmarkAdvance
	JJBookmarkRename
	JJBookmarkDelete
	JJBookmarkForget
	JJBookmarkTrack
	JJBookmarkUntrack
	JJUndo
	JJRedo
	JJRebaseRevision // one change; its descendants stay where it was
	JJRebaseSource   // a change and everything built on it
	JJSquashParent
	JJSplit
	JJRestore
	JJAbandon
	JJDuplicate
	JJResolveFirst     // keep the first side of a conflicted file
	JJResolveSecond    // keep the second side
	JJResolveTool      // run the user's merge tool on it
	JJOperationRevert  // undo what one operation did, keeping later ones
	JJOperationRestore // put the whole repository back as an operation left it
	JJAbsorb           // move a change's edits into the ancestors that last wrote those lines
	JJSimplifyParents  // drop a parent that another parent already contains
	JJWorkspaceAdd     // Name, and Path for its directory
	JJWorkspaceForget  // Name
	JJUpdateStale
	JJSparseSet   // Paths are what the working copy keeps
	JJUntrack     // Paths stop being tracked; each must be ignored
	JJHunkSquash  // move part of one file into the parent; Patch, or Whole
	JJHunkSplit   // make part of one file a change before the rest
	JJHunkDiscard // take part of one file out of the change
	JJTrack       // Paths are tracked although an ignore rule matches them
	JJParallelize // Revisions become siblings instead of a chain
	JJMerge       // a new change on top of all Revisions, in their order

	JJRevert          // a change below the working copy that undoes Target
	JJSquashInto      // Target's edits, or those of Paths, move into Destination
	JJRebaseBranch    // everything on Target's branch that Destination lacks
	JJIgnore          // the new Files get an ignore rule and are no longer tracked
	JJMetaEdit        // Author and AuthorDate of Revisions, whichever are set
	JJResetAuthor     // Revisions get the configured author
	JJSign            // Revisions are signed with the user's key
	JJUnsign          // Revisions lose their signature
	JJConverge        // the versions of the divergent change Name become one
	JJWorkspaceRename // this workspace becomes NewName
	JJWorkspaceRemove // Name is forgotten and its directory deleted
	JJNext            // the working copy moves to the child
	JJPrev            // the working copy moves to the parent
	JJFix             // the configured formatters run on Target and its descendants
	JJWriteResult     // Result replaces the conflicted File
)

// JJPlacement is where a rebase puts a change, relative to its destination.
type JJPlacement uint8

const (
	JJOnto JJPlacement = iota
	JJAfter
	JJBefore
)

func validJJOperationID(id OperationID) bool {
	return id != "" && strings.Trim(string(id), "0123456789abcdef") == ""
}

// JJOperationSession reads the repository as an operation left it.
type JJOperationSession interface {
	// JJStateAt lists the working copy and the bookmarks of that moment.
	JJStateAt(ctx context.Context, id OperationID) ([]JJPushCommit, bool, error)
}

func (s *gitSession) JJStateAt(ctx context.Context, id OperationID) ([]JJPushCommit, bool, error) {
	if !s.jj.enabled() {
		return nil, false, errJJOnly
	}
	if !validJJOperationID(id) {
		return nil, false, errors.New("choose an operation")
	}
	const template = `"{\"hash\":" ++ json(commit_id) ++ ",\"subject\":" ++ json(stringify(` +
		`if(current_working_copy, "@ ") ++ local_bookmarks.map(|b| b.name() ++ " ").join("") ++ "· " ++ description.first_line())) ++ "}\n"`
	// Not jjRead: that pins the read to the snapshot's own operation.
	output, err := s.jjOutput(ctx, "--at-operation="+string(id), "--ignore-working-copy",
		"log", "--no-graph", "-r", "present(@) | bookmarks()", "-n", strconv.Itoa(jjPushPreviewLimit+1), "-T", template)
	if err != nil {
		return nil, false, err
	}
	rows, err := parseJSONLines[JJPushCommit](output)
	if err != nil {
		return nil, false, err
	}
	more := len(rows) > jjPushPreviewLimit
	rows = rows[:min(len(rows), jjPushPreviewLimit)]
	for i := range rows {
		rows[i].Subject = RedactSecrets(rows[i].Subject)
	}
	return rows, more, nil
}

// JJRewritePreview is what rewriting one change would touch: the change and
// its descendants, and the files the change itself edits.
type JJRewritePreview struct {
	Affected []JJPushCommit
	More     bool
	Files    []CommitFile
}

// JJEvolutionSession reads how one change came to be.
type JJEvolutionSession interface {
	// JJEvolution lists the change's earlier versions, newest first, each
	// with the operation that made it.
	JJEvolution(ctx context.Context, target string) ([]JJPushCommit, bool, error)
}

func (s *gitSession) JJEvolution(ctx context.Context, target string) ([]JJPushCommit, bool, error) {
	if !s.jj.enabled() {
		return nil, false, errJJOnly
	}
	if !validHistoryPatchSHA(target) {
		return nil, false, errors.New("invalid jj target")
	}
	const template = `"{\"hash\":" ++ json(commit.commit_id()) ++ ",\"subject\":" ++ json(stringify(` +
		`commit.committer().timestamp().local().format("%Y-%m-%d %H:%M") ++ " · " ++ ` +
		`if(operation, operation.description().first_line(), commit.description().first_line()))) ++ "}\n"`
	output, err := s.jjRead(ctx, "evolog", "--no-graph", "-r", jjIDRevset(target), "-n", strconv.Itoa(jjPushPreviewLimit+1), "-T", template)
	if err != nil {
		return nil, false, err
	}
	rows, err := parseJSONLines[JJPushCommit](output)
	if err != nil {
		return nil, false, err
	}
	more := len(rows) > jjPushPreviewLimit
	rows = rows[:min(len(rows), jjPushPreviewLimit)]
	for i := range rows {
		rows[i].Subject = RedactSecrets(rows[i].Subject)
	}
	return rows, more, nil
}

// JJRewriteSession reads what a rewrite would touch, at the snapshot's
// operation.
type JJRewriteSession interface {
	PreviewJJRewrite(ctx context.Context, target string) (JJRewritePreview, error)
}

func (s *gitSession) PreviewJJRewrite(ctx context.Context, target string) (JJRewritePreview, error) {
	var p JJRewritePreview
	if !s.jj.enabled() {
		return p, errJJOnly
	}
	if !validHistoryPatchSHA(target) {
		return p, errors.New("invalid jj target")
	}
	var err error
	if p.Affected, p.More, err = s.jjPushCommits(ctx, jjIDRevset(target)+"::"); err != nil {
		return p, err
	}
	p.Files, err = s.jjCommitFiles(ctx, Commit{Hash: target})
	return p, err
}

type JJAction struct {
	Kind                  JJActionKind
	Target                string // full commit ID, never a user-supplied revset
	Name, NewName, Remote string
	Description           string
	File                  File
	Destination           string   // full commit ID a rebase moves onto
	AlsoOnto              string   // a rebase's second parent, making a merge, or ""
	Paths                 []string // the files a split or a restore takes
	Operation             OperationID
	Path                  string // where a new workspace goes
	// Patch is the chosen lines of the one file in Paths, and Whole says they
	// are all of its change.
	Patch string
	// Revisions are the commits an action on several takes.
	Revisions []string
	Whole     bool
	Files     []File
	// Placement is how a rebase relates to Destination.
	Placement JJPlacement
	// Author is "Name <email>" and AuthorDate an RFC 3339 time.
	Author, AuthorDate string
	// Local puts an ignore rule in .git/info/exclude instead of .gitignore.
	Local bool
	// Result is a conflicted file's text with its conflicts settled.
	Result string
}

var ErrJJOperationChanged = errors.New("the jj operation changed; refresh and try again")

func (s Snapshot) CurrentJJOperation(id OperationID) bool {
	return id != "" && string(id) == s.jjOperation
}

func (a JJAction) args() ([]string, error) {
	var rev string
	switch a.Kind {
	case JJNew, JJEdit, JJInsertBefore, JJInsertAfter, JJDescribeRevision, JJBookmarkCreate, JJBookmarkMove, JJBookmarkAdvance,
		JJRebaseRevision, JJRebaseSource, JJSquashParent, JJSplit, JJRestore, JJAbandon, JJDuplicate,
		JJAbsorb, JJSimplifyParents, JJRevert, JJSquashInto, JJRebaseBranch, JJFix:
		if !validHistoryPatchSHA(a.Target) {
			return nil, fmt.Errorf("invalid jj target")
		}
		rev = "visible() & " + jjIDRevset(a.Target)
	}
	if args, ok, err := a.moreArgs(rev); ok {
		return args, err
	}
	switch a.Kind {
	case JJSparseSet:
		if len(a.Paths) == 0 {
			return nil, errors.New(`list at least one path, or "." for everything`)
		}
		args := []string{"sparse", "set", "--clear"}
		for _, path := range a.Paths {
			args = append(args, "--add="+path)
		}
		return args, nil
	case JJTrack:
		if len(a.Paths) == 0 {
			return nil, errors.New("choose a file")
		}
		args := []string{"file", "track", "--include-ignored", "--"}
		for _, path := range a.Paths {
			args = append(args, "root-file:"+jjQuote(path))
		}
		return args, nil
	case JJParallelize:
		if len(a.Revisions) < 2 {
			return nil, errors.New("choose at least two changes")
		}
		args := []string{"parallelize"}
		for _, revision := range a.Revisions {
			set := jjIDRevset(revision)
			if set == "" {
				return nil, errors.New("choose a change")
			}
			args = append(args, set)
		}
		return args, nil
	case JJMerge:
		if len(a.Revisions) < 2 {
			return nil, errors.New("choose at least two changes")
		}
		args := []string{"new"}
		for i, revision := range a.Revisions {
			if !validHistoryPatchSHA(revision) || slices.Contains(a.Revisions[:i], revision) {
				return nil, errors.New("choose at least two changes")
			}
			args = append(args, "visible() & "+jjIDRevset(revision))
		}
		return args, nil
	case JJUntrack:
		if len(a.Paths) == 0 {
			return nil, errors.New("choose a file")
		}
		args := []string{"file", "untrack", "--"}
		for _, path := range a.Paths {
			args = append(args, "root-file:"+jjQuote(path))
		}
		return args, nil
	case JJUpdateStale:
		return []string{"workspace", "update-stale"}, nil
	case JJWorkspaceAdd, JJWorkspaceForget:
		if !jjValidName(a.Name) || strings.ContainsAny(a.Name, "/\\") || strings.HasPrefix(a.Name, "-") {
			return nil, errors.New("invalid workspace name")
		}
		if a.Kind == JJWorkspaceForget {
			return []string{"workspace", "forget", "--", a.Name}, nil
		}
		if a.Path == "" {
			return nil, errors.New("choose a directory")
		}
		return []string{"workspace", "add", "--name=" + a.Name, "--", a.Path}, nil
	case JJNew:
		return []string{"new", rev}, nil
	case JJEdit:
		return []string{"edit", rev}, nil
	case JJInsertBefore:
		return []string{"new", "--insert-before", rev}, nil
	case JJInsertAfter:
		return []string{"new", "--insert-after", rev}, nil
	case JJDescribeRevision, JJCommitFile:
		if strings.TrimSpace(a.Description) == "" || strings.ContainsRune(a.Description, 0) {
			return nil, errors.New("enter a description")
		}
		if a.Kind == JJDescribeRevision {
			return []string{"describe", "-r", rev, "--message=" + a.Description}, nil
		}
		if a.File.Path == "" || a.File.JJConflict {
			return nil, errors.New("choose a file without conflicts")
		}
		args := []string{"commit", "--message=" + a.Description, "--", "root-file:" + jjQuote(a.File.Path)}
		if a.File.PreviousPath != "" && a.File.Status == "R" {
			args = append(args, "root-file:"+jjQuote(a.File.PreviousPath))
		}
		return args, nil
	case JJRebaseRevision, JJRebaseSource, JJRebaseBranch:
		if !validHistoryPatchSHA(a.Destination) {
			return nil, errors.New("choose where to move the change")
		}
		flag := "--revisions"
		switch a.Kind {
		case JJRebaseSource:
			flag = "--source"
		case JJRebaseBranch:
			flag = "--branch"
		}
		place := "--onto"
		switch a.Placement {
		case JJAfter:
			place = "--insert-after"
		case JJBefore:
			place = "--insert-before"
		}
		args := []string{"rebase", flag, rev, place, "visible() & " + jjIDRevset(a.Destination)}
		if a.AlsoOnto != "" {
			if !validHistoryPatchSHA(a.AlsoOnto) || a.AlsoOnto == a.Destination {
				return nil, errors.New("choose two different parents")
			}
			args = append(args, place, "visible() & "+jjIDRevset(a.AlsoOnto))
		}
		return args, nil
	case JJSquashParent:
		// Without either flag jj would open an editor to merge descriptions.
		if message := strings.TrimSpace(a.Description); message != "" {
			return []string{"squash", "--revision", rev, "--message=" + message}, nil
		}
		return []string{"squash", "--revision", rev, "--use-destination-message"}, nil
	case JJSplit, JJRestore:
		if len(a.Paths) == 0 {
			return nil, errors.New("choose at least one file")
		}
		args := []string{"restore", "--changes-in", rev, "--"}
		if a.Kind == JJSplit {
			if strings.TrimSpace(a.Description) == "" {
				return nil, errors.New("enter a description")
			}
			args = []string{"split", "--revision", rev, "--message=" + a.Description, "--"}
		}
		for _, path := range a.Paths {
			args = append(args, "root-file:"+jjQuote(path))
		}
		return args, nil
	case JJAbandon:
		// Bookmarks move to the parent instead of being deleted with it.
		return []string{"abandon", "--retain-bookmarks", rev}, nil
	case JJDuplicate:
		return []string{"duplicate", rev}, nil
	case JJAbsorb:
		return []string{"absorb", "--from", rev}, nil
	case JJSimplifyParents:
		return []string{"simplify-parents", "--revisions", rev}, nil
	case JJOperationRevert, JJOperationRestore:
		if !validJJOperationID(a.Operation) {
			return nil, errors.New("choose an operation")
		}
		verb := "revert"
		if a.Kind == JJOperationRestore {
			verb = "restore"
		}
		return []string{"op", verb, string(a.Operation)}, nil
	case JJResolveFirst, JJResolveSecond, JJResolveTool:
		if a.File.Path == "" || !a.File.JJConflict {
			return nil, errors.New("choose a conflicted file")
		}
		args := []string{"resolve"}
		switch a.Kind {
		case JJResolveFirst:
			args = append(args, "--tool=:ours")
		case JJResolveSecond:
			args = append(args, "--tool=:theirs")
		}
		return append(args, "--", "root-file:"+jjQuote(a.File.Path)), nil
	case JJUndo:
		return []string{"undo"}, nil
	case JJRedo:
		return []string{"redo"}, nil
	}
	if !jjValidName(a.Name) {
		return nil, errors.New("invalid bookmark name")
	}
	// Name arguments use revset symbol syntax. Pattern arguments default to
	// globs, so always request one literal match, including for '*' and '?'.
	name := jjQuote(a.Name)
	exact := "exact:" + name
	switch a.Kind {
	case JJBookmarkCreate:
		return []string{"bookmark", "create", "-r", rev, "--", name}, nil
	case JJBookmarkMove:
		return []string{"bookmark", "move", "--to", rev, "--", exact}, nil
	case JJBookmarkAdvance:
		return []string{"bookmark", "advance", "--to", rev, "--", exact}, nil
	case JJBookmarkRename:
		if !jjValidName(a.NewName) {
			return nil, errors.New("invalid bookmark name")
		}
		return []string{"bookmark", "rename", "--", name, jjQuote(a.NewName)}, nil
	case JJBookmarkDelete:
		return []string{"bookmark", "delete", "--", exact}, nil
	case JJBookmarkForget:
		return []string{"bookmark", "forget", "--", exact}, nil
	case JJBookmarkTrack, JJBookmarkUntrack:
		if !jjValidName(a.Remote) || a.Remote == "git" {
			return nil, errors.New("invalid remote name")
		}
		verb := "track"
		if a.Kind == JJBookmarkUntrack {
			verb = "untrack"
		}
		return []string{"bookmark", verb, "--", name + "@" + jjQuote(a.Remote)}, nil
	}
	return nil, errors.New("unknown jj action")
}

func jjValidName(name string) bool {
	return strings.TrimSpace(name) != "" && !strings.ContainsAny(name, "\x00\r\n")
}

func (s *gitSession) ApplyJJAction(ctx context.Context, action JJAction) error {
	if !s.jj.enabled() {
		return errJJOnly
	}
	view, ok := ctx.Value(repositoryViewKey{}).(jjView)
	if !ok || view.operation == "" || view.head == "" {
		return ErrJJOperationChanged
	}
	if action.Kind == JJCommitFile && action.File.jjCommit != view.head {
		return ErrJJWorkingCopyChanged
	}
	if action.Kind == JJWriteResult && action.File.jjCommit != view.head ||
		action.Kind == JJIgnore && slices.ContainsFunc(action.Files, func(f File) bool { return f.jjCommit != view.head }) {
		return ErrJJWorkingCopyChanged
	}
	hunk := action.Kind == JJHunkSquash || action.Kind == JJHunkSplit || action.Kind == JJHunkDiscard
	var args []string
	var err error
	if !hunk {
		if args, err = action.args(); err != nil {
			return err
		}
	}
	unlock := s.lockWorktreeMutation()
	defer unlock()
	// A stale workspace cannot be checked, and updating it is what jj asks for.
	if action.Kind == JJUpdateStale {
		_, err = s.jjOutput(ctx, args...)
		return err
	}
	if err := s.checkJJOperation(ctx, view); err != nil {
		return err
	}
	if hunk {
		return s.applyJJHunk(ctx, action)
	}
	switch action.Kind {
	case JJIgnore:
		return s.applyJJIgnore(ctx, action, args)
	case JJWriteResult:
		return s.applyJJResult(action)
	case JJConverge:
		return s.applyJJConverge(ctx, view, args)
	}
	if action.Kind == JJResolveTool {
		// jj's own editor draws in a terminal, which the app does not give it.
		tool, _ := s.jjOutput(ctx, "config", "get", "ui.merge-editor")
		if tool = strings.TrimSpace(tool); tool == "" || strings.HasPrefix(tool, ":") {
			return errors.New("set ui.merge-editor in the jj configuration to a graphical merge tool")
		}
	}
	_, err = s.jjOutput(ctx, args...)
	return err
}

func (s *gitSession) checkJJOperation(ctx context.Context, view jjView) error {
	// Snapshot first. A pending file edit can itself become the most recent
	// operation, changing what "undo" would target.
	if err := s.checkJJHead(ctx, view); err != nil {
		return err
	}
	current, err := s.jjOutput(ctx, "--ignore-working-copy", "op", "log", "--no-graph", "-n", "1", "-T", "self.id()")
	if err != nil {
		return err
	}
	if strings.TrimSpace(current) != view.operation {
		return ErrJJOperationChanged
	}
	return nil
}
