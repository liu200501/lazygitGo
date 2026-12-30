package repository

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jesseduffield/lazygit/pkg/utils"
)

// jjCommitTemplate prints one JSON object per commit. jj serializes the
// commit and the ref lists itself; only the object around them is built here.
const jjCommitTemplate = `"{\"commit\":" ++ json(self) ++ ",\"local\":" ++ json(local_bookmarks) ++ ",\"remote\":" ++ json(remote_bookmarks) ++ ",\"tags\":" ++ json(tags) ++ ",\"wc\":" ++ json(current_working_copy) ++ ",\"empty\":" ++ json(empty) ++ ",\"conflict\":" ++ json(conflict) ++ ",\"immutable\":" ++ json(immutable) ++ ",\"divergent\":" ++ json(divergent) ++ "}\n"`

const jjOperationTemplate = `"{\"id\":" ++ json(self.id()) ++ ",\"description\":" ++ json(self.description()) ++ ",\"user\":" ++ json(self.user()) ++ ",\"workspace\":" ++ json(self.workspace_name()) ++ ",\"time\":" ++ json(self.time().end()) ++ ",\"started\":" ++ json(self.time().start()) ++ "}\n"`

// jjRootCommit is the commit ID of jj's virtual root, which Git has not got.
const jjRootCommit = "0000000000000000000000000000000000000000"

type jjLogEntry struct {
	Commit struct {
		CommitID    string   `json:"commit_id"`
		Parents     []string `json:"parents"`
		ChangeID    string   `json:"change_id"`
		Description string   `json:"description"`
		Author      struct {
			Name      string    `json:"name"`
			Email     string    `json:"email"`
			Timestamp time.Time `json:"timestamp"`
		} `json:"author"`
	} `json:"commit"`
	Local       []jjRef `json:"local"`
	Remote      []jjRef `json:"remote"`
	Tags        []jjRef `json:"tags"`
	WorkingCopy bool    `json:"wc"`
	Empty       bool    `json:"empty"`
	Conflict    bool    `json:"conflict"`
	Immutable   bool    `json:"immutable"`
	Divergent   bool    `json:"divergent"`
}

type jjRef struct {
	Name   string `json:"name"`
	Remote string `json:"remote"`
}

type jjOperation struct {
	ID          string    `json:"id"`
	Description string    `json:"description"`
	User        string    `json:"user"`
	Workspace   string    `json:"workspace"`
	Time        time.Time `json:"time"`
	Started     time.Time `json:"started"`
}

// jjOutput runs one jj command in the repository, on this machine or on the
// SSH host. Only stdout is returned: jj writes hints and warnings to stderr.
func (s *gitSession) jjOutput(ctx context.Context, args ...string) (string, error) {
	stdout, _, err := s.jjOutputs(ctx, args...)
	return stdout, err
}

func (s *gitSession) jjOutputs(ctx context.Context, args ...string) (string, string, error) {
	program := "jj"
	if s.remote == nil {
		program = jjProgram()
	}
	command, err := s.commandContext(ctx, append([]string{program, "--no-pager", "--color=never"}, args...))
	if err != nil {
		return "", "", err
	}
	var stdout, stderr string
	if s.remote != nil {
		stdout, stderr, err = s.remote.runWithOutputsContext(ctx, command)
	} else {
		stdout, stderr, err = command.RunWithOutputs()
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return "", "", ctxErr
	}
	if err != nil {
		return "", "", fmt.Errorf("run jj: %w: %s", err, strings.TrimSpace(stderr))
	}
	return stdout, strings.TrimSpace(stderr), nil
}

// jjDirectories are where jj is often installed when it is not on PATH: the
// package manager folders that gh and glab use, and Cargo's.
func jjDirectories() []string {
	dirs := currentHostingToolDirectories()
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".cargo", "bin"))
	}
	return dirs
}

// detectJJ turns jj mode on for a jj repository: one whose worktree root holds
// the .jj directory. A colocated one opens with Git instead when the user chose
// that, or turned jj off.
func (s *gitSession) detectJJ() {
	if s.jj == nil || s.git == nil || s.jj.own == nil && !jjOn.Load() {
		return
	}
	if info, err := s.fileService().Stat(s.joinPath(s.git.RepoPaths.WorktreePath(), ".jj")); err != nil || !info.IsDir() {
		return
	}
	if s.jj.own == nil && jjGitChosen(s.git.RepoPaths.WorktreePath()) {
		s.jj.gitChosen = true
		return
	}
	// Compile the templates without walking any history. A jj version
	// missing a method must take the warning path before a refresh fails.
	template := jjCommitTemplate + " ++ " + jjDiffFilesTemplate + " ++ " + jjDiffStatsTemplate + " ++ " + jjConflictedFilesTemplate
	ctx := context.Background()
	for _, probe := range [][]string{
		{"log", "--no-graph", "-r", "none()", "-T", template},
		{"bookmark", "list", "--all-remotes", "-T", jjBookmarkTemplate, "exact:lazygitgo-jj-probe"},
		{"op", "log", "--no-graph", "-n", "1", "-T", jjOperationTemplate},
	} {
		_, err := s.jjRead(ctx, probe...)
		if err != nil && strings.Contains(err.Error(), "resolved to more than one operation") {
			// Concurrent writers can leave more than one operation head.
			// Compile against the root operation without reconciling anything
			// here. The normal working-copy snapshot lets jj reconcile them.
			ctx = (Snapshot{jjOperation: strings.Repeat("0", 128)}).ReadContext(ctx)
			_, err = s.jjRead(ctx, probe...)
		}
		if err != nil {
			warning := "This is a jj repository, but jj could not read it, so Git reads it (" + RedactSecrets(err.Error()) + ")"
			s.jj.warning.Store(&warning)
			return
		}
	}
	s.jj.on.Store(true)
}

// jjSnapshot records the working tree in the working-copy commit, so the
// reads that follow, and Git's index, which jj keeps in step, are current.
func (s *gitSession) jjSnapshot(ctx context.Context) (string, error) {
	// --quiet suppresses progress and hints, but keeps warnings, including
	// files left out of the snapshot even when the command succeeded.
	_, warning, err := s.jjOutputs(ctx, "--quiet", "util", "snapshot")
	if err != nil && strings.Contains(err.Error(), "working copy is stale") {
		return "", errJJStale
	}
	if err == nil && s.jj.own != nil {
		err = s.syncJJOwnGit(ctx)
	}
	return RedactSecrets(warning), err
}

// jjLog reads up to limit commits of revset, or of the user's default log
// revset when it is empty, in jj's order.
func (s *gitSession) jjLog(ctx context.Context, revset string, limit int) ([]jjLogEntry, error) {
	args := []string{"log", "--no-graph", "-T", jjCommitTemplate}
	if revset != "" {
		args = append(args, "-r", revset)
	}
	if limit > 0 {
		args = append(args, "-n", fmt.Sprint(limit))
	}
	output, err := s.jjRead(ctx, args...)
	if err != nil {
		return nil, err
	}
	return parseJSONLines[jjLogEntry](output)
}

// jjCommits reads a page of the log as the app's commits.
func (s *gitSession) jjCommits(ctx context.Context, limit, skip int) ([]Commit, error) {
	entries, err := s.jjLog(ctx, "", limit+skip+1)
	if err != nil {
		return nil, err
	}
	commits := jjEntryCommits(entries)
	if skip >= len(commits) {
		return nil, nil
	}
	return commits[skip:min(len(commits), skip+limit)], nil
}

func jjEntryCommits(entries []jjLogEntry) []Commit {
	commits := make([]Commit, 0, len(entries))
	for _, entry := range entries {
		if entry.Commit.CommitID != jjRootCommit {
			commits = append(commits, entry.commit())
		}
	}
	return commits
}

func (entry jjLogEntry) commit() Commit {
	c := entry.Commit
	subject, _, _ := strings.Cut(c.Description, "\n")
	commit := Commit{
		Hash:          c.CommitID,
		ShortHash:     utils.ShortHash(c.CommitID),
		JJ:            &CommitJJ{ChangeID: c.ChangeID, JJDescription: strings.TrimSuffix(c.Description, "\n")},
		Subject:       subject,
		AuthorName:    c.Author.Name,
		AuthorEmail:   c.Author.Email,
		UnixTimestamp: c.Author.Timestamp.Unix(),
		WorkingCopy:   entry.WorkingCopy,
		Empty:         entry.Empty,
		Conflict:      entry.Conflict,
		Immutable:     entry.Immutable,
		Divergent:     entry.Divergent,
	}
	for _, parent := range c.Parents {
		if parent != jjRootCommit {
			commit.Parents = append(commit.Parents, parent)
		}
	}
	var tags []string
	var refs []CommitRef
	if entry.WorkingCopy {
		refs = append(refs, CommitRef{Name: "@", Kind: CommitRefHead, Head: true})
	}
	for _, ref := range entry.Local {
		refs = append(refs, CommitRef{Name: ref.Name, Kind: CommitRefBranch})
	}
	for _, ref := range entry.Remote {
		// jj lists the colocated Git repository as the remote "git".
		if ref.Remote != "git" {
			refs = append(refs, CommitRef{Name: ref.Remote + "/" + ref.Name, Kind: CommitRefRemote})
		}
	}
	for _, ref := range entry.Tags {
		tags = append(tags, ref.Name)
		refs = append(refs, CommitRef{Name: ref.Name, Kind: CommitRefTag})
	}
	commit.Marks = commitMarks(tags, refs)
	return commit
}

// jjHeadLabel names what the working copy is on: the bookmarks of the
// working-copy commit, else those of its parents, else its change ID.
func (s *gitSession) jjHeadLabel(ctx context.Context) (string, string, string, error) {
	entries, err := s.jjLog(ctx, "@ | @-", 0)
	if err != nil {
		return "", "", "", err
	}
	var own, parents []string
	changeID, commitID, description := "", "", ""
	for _, entry := range entries {
		for _, ref := range entry.Local {
			if entry.WorkingCopy {
				own = append(own, ref.Name)
			} else {
				parents = append(parents, ref.Name)
			}
		}
		if entry.WorkingCopy {
			changeID, commitID = entry.Commit.ChangeID, entry.Commit.CommitID
			description = strings.TrimSuffix(entry.Commit.Description, "\n")
		}
	}
	switch {
	case len(own) > 0:
		return strings.Join(own, ", "), commitID, description, nil
	case len(parents) > 0:
		return strings.Join(parents, ", "), commitID, description, nil
	}
	return shortChangeID(changeID), commitID, description, nil
}

func shortChangeID(changeID string) string {
	return changeID[:min(len(changeID), 8)]
}

// jjOperations reads a page of the operation log, newest first, as commits:
// the operation ID is the hash and its description the subject.
func (s *gitSession) jjOperations(ctx context.Context, limit, skip int) ([]Commit, error) {
	output, err := s.jjRead(ctx, "op", "log", "--no-graph", "-T", jjOperationTemplate, "-n", fmt.Sprint(limit+skip))
	if err != nil {
		return nil, err
	}
	operations, err := parseJSONLines[jjOperation](output)
	if err != nil {
		return nil, err
	}
	if skip >= len(operations) {
		return nil, nil
	}
	commits := make([]Commit, 0, len(operations)-skip)
	for _, operation := range operations[skip:] {
		commits = append(commits, Commit{
			JJ:            &CommitJJ{OperationID: OperationID(operation.ID), JJWorkspace: operation.Workspace, OperationTook: max(operation.Time.Sub(operation.Started), 0)},
			ShortHash:     operation.ID[:min(len(operation.ID), 12)],
			Subject:       operation.Description,
			AuthorName:    operation.User,
			UnixTimestamp: operation.Time.Unix(),
		})
	}
	return commits, nil
}

// jjOperationID names the current operation. Any jj change, including a new
// working-copy snapshot, gives a new one.
func (s *gitSession) jjOperationID(ctx context.Context) (string, error) {
	return s.jjRead(ctx, "op", "log", "--no-graph", "-n", "1", "-T", "self.id()")
}

func parseJSONLines[T any](output string) ([]T, error) {
	var values []T
	scanner := bufio.NewScanner(strings.NewReader(output))
	scanner.Buffer(nil, 64<<20)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var value T
		if err := json.Unmarshal(line, &value); err != nil {
			return nil, fmt.Errorf("read jj output: %w", err)
		}
		values = append(values, value)
	}
	return values, scanner.Err()
}
