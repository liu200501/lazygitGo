package repository

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// BlameLine is one source line and the commit that last changed it at HEAD.
// Date preserves the author's calendar day in the timezone recorded by Git.
type BlameLine struct {
	Hash string
	// CommitPath and CommitLine locate this source in its blamed revision,
	// which can differ from the working tree after renames and later edits.
	CommitPath string
	CommitLine int
	// PreviousHash and PreviousPath locate the file immediately before the
	// blamed change, including renames. A file's initial addition has neither.
	PreviousHash  string
	PreviousPath  string
	Author        string
	AuthorEmail   string
	Date          string
	UnixTimestamp int64
	Subject       string
	Current       bool
	Text          string
}

// BlameFile reads HEAD rather than sizing the request from a modified working
// tree. Porcelain output keeps names, tabs, whitespace, and unusual source
// lines unambiguous instead of trying to parse Git's display-oriented columns.
func (s *gitSession) BlameFile(ctx context.Context, file File) ([]BlameLine, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !file.Tracked || file.Deleted {
		return nil, fmt.Errorf("blame requires a tracked file present at HEAD")
	}
	if s.jj.enabled() && file.jjCommit != "" {
		// Git cannot blame a conflicted change: its tree holds the sides,
		// not the marked-up file that is on screen. jj can.
		if file.JJConflict {
			return s.jjAnnotate(ctx, file.jjCommit, file.Path)
		}
		return s.blameRevision(ctx, file.jjCommit, file.Path)
	}
	lines, err := s.blameFile(ctx, file.Path, true)
	if err != nil {
		return nil, err
	}
	return lines, nil
}

// BlameWorkingTreeFile attributes the saved working-tree lines to their last
// commits. New or changed lines retain Git's all-zero, uncommitted identity.
func (s *gitSession) BlameWorkingTreeFile(ctx context.Context, path string) ([]BlameLine, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	lines, err := s.blameFile(ctx, path, false)
	if err == nil {
		// A matching configured email is Git's own identity, displayed as
		// "You" in the active-line annotation. Missing config is harmless.
		if output, configErr := s.cmd.New([]string{"git", "config", "user.email"}).DontLog().RunWithOutput(); configErr == nil {
			email := strings.TrimSpace(output)
			for index := range lines {
				lines[index].Current = email != "" && strings.EqualFold(lines[index].AuthorEmail, email)
			}
		}
		return lines, nil
	}
	if errors.Is(err, ErrBlameTooLarge) {
		return nil, err
	}
	// Git refuses a path absent from HEAD, including every path in an unborn
	// repository. Those saved lines are new work, not an unusable blame view.
	if _, headErr := s.cmd.New([]string{"git", "cat-file", "-e", "HEAD:" + path}).DontLog().RunWithOutput(); headErr == nil {
		return nil, err
	}
	filename, pathErr := s.worktreeFilePath(s.git.RepoPaths.WorktreePath(), filepath.FromSlash(path))
	if pathErr != nil {
		return nil, pathErr
	}
	content, readErr := s.fileService().ReadFile(filename)
	if readErr != nil {
		return nil, err
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	text := strings.ReplaceAll(string(content), "\r\n", "\n")
	textLines := strings.Split(text, "\n")
	uncommitted := make([]BlameLine, 0, len(textLines))
	for _, line := range textLines {
		uncommitted = append(uncommitted, BlameLine{
			Hash: strings.Repeat("0", 40), Author: "Not Committed Yet", Text: line,
		})
	}
	return uncommitted, nil
}

// RevisionBlame is an immutable file snapshot and its attribution at one
// commit. Content is the exact blob text, including its final-newline state.
type RevisionBlame struct {
	Content string
	Lines   []BlameLine
}

// BlameFileRevision reads blame and file content at revision rather than from
// the mutable working tree. The revision and path normally come from a line's
// PreviousHash and PreviousPath, so repeated navigation follows renames.
func (s *gitSession) BlameFileRevision(ctx context.Context, revision, path string) (RevisionBlame, error) {
	if err := ctx.Err(); err != nil {
		return RevisionBlame{}, err
	}
	lines, err := s.blameRevision(ctx, revision, path)
	if err != nil {
		return RevisionBlame{}, err
	}
	content, stderr, err := s.output(s.cmd.New([]string{"git", "cat-file", "blob", revision + ":" + path}).DontLog())
	if err != nil {
		return RevisionBlame{}, fmt.Errorf("read blamed revision %s:%s: %w: %s", revision, path, err, strings.TrimSpace(string(stderr)))
	}
	if err := ctx.Err(); err != nil {
		return RevisionBlame{}, err
	}
	return RevisionBlame{Content: string(content), Lines: lines}, nil
}

func (s *gitSession) blameFile(ctx context.Context, path string, head bool) ([]BlameLine, error) {
	revision := ""
	if head {
		revision = "HEAD"
	}
	return s.blameRevision(ctx, revision, path)
}

const jjAnnotateTemplate = `json(commit.commit_id()) ++ "\t" ++ json(commit.author().name()) ++ "\t" ++
	json(commit.author().email()) ++ "\t" ++ json(commit.author().timestamp().format("%Y-%m-%d")) ++ "\t" ++
	json(commit.author().timestamp().format("%s")) ++ "\t" ++ json(commit.description().first_line()) ++ "\t" ++
	json(original_line_number) ++ "\n"`

// jjAnnotate attributes a file's lines with jj. It does not follow renames, so
// it is only used where Git blame cannot read the file.
func (s *gitSession) jjAnnotate(ctx context.Context, revision, path string) ([]BlameLine, error) {
	content, err := s.jjRead(ctx, "file", "show", "-r", jjIDRevset(revision), "--", "root-file:"+jjQuote(path))
	if err != nil {
		return nil, fmt.Errorf("read annotated file: %w", err)
	}
	if len(content) > blameMaxFileBytes {
		return nil, ErrBlameTooLarge
	}
	output, err := s.jjRead(ctx, "file", "annotate", "-r", jjIDRevset(revision), "-T", jjAnnotateTemplate, "--", path)
	if err != nil {
		return nil, fmt.Errorf("annotate file: %w", err)
	}
	text := strings.Split(strings.TrimSuffix(content, "\n"), "\n")
	rows := strings.Split(strings.TrimSuffix(output, "\n"), "\n")
	lines := make([]BlameLine, 0, len(rows))
	for at, row := range rows {
		fields := strings.Split(row, "\t")
		if len(fields) != 7 {
			return nil, fmt.Errorf("annotate file: unexpected line %q", row)
		}
		line := BlameLine{CommitPath: path}
		var unix string
		for index, target := range []any{&line.Hash, &line.Author, &line.AuthorEmail, &line.Date, &unix, &line.Subject, &line.CommitLine} {
			if err := json.Unmarshal([]byte(fields[index]), target); err != nil {
				return nil, fmt.Errorf("annotate file: %w", err)
			}
		}
		line.UnixTimestamp, _ = strconv.ParseInt(unix, 10, 64)
		if at < len(text) {
			line.Text = text[at]
		}
		lines = append(lines, line)
	}
	return lines, nil
}

// blameMaxFileBytes is the largest file that is blamed. Blame keeps a record
// for every line, so a binary or generated file of many megabytes (an image,
// an archive) cost gigabytes of memory for an annotation nobody reads.
const blameMaxFileBytes = 4 << 20

// blameIgnoreRevsFile is where a repository lists the commits blame looks
// past, at its root.
const blameIgnoreRevsFile = ".git-blame-ignore-revs"

var errNoIgnoreRevs = errors.New("no " + blameIgnoreRevsFile)

// mayHaveIgnoreRevs is false when the file is known not to be there, which
// saves asking Git for a blame it refuses.
func (s *gitSession) mayHaveIgnoreRevs() bool {
	if s.remote != nil {
		return true
	}
	_, err := os.Stat(filepath.Join(s.git.RepoPaths.WorktreePath(), blameIgnoreRevsFile))
	return !errors.Is(err, os.ErrNotExist)
}

// ErrBlameTooLarge reports a file too big to blame.
var ErrBlameTooLarge = errors.New("file is too large to blame")

// blameSizeAllowed checks the blamed blob, and the working-tree file, before
// git is asked to blame them.
func (s *gitSession) blameSizeAllowed(revision, path string) bool {
	rev := revision
	if rev == "" {
		rev = "HEAD"
		if info, err := os.Stat(filepath.Join(s.git.RepoPaths.WorktreePath(), filepath.FromSlash(path))); err == nil && info.Size() > blameMaxFileBytes {
			return false
		}
	}
	output, err := s.cmd.New([]string{"git", "cat-file", "-s", rev + ":" + path}).DontLog().RunWithOutput()
	if err != nil {
		// Not at that revision: git blame reports it, as before.
		return true
	}
	size, err := strconv.ParseInt(strings.TrimSpace(output), 10, 64)
	return err != nil || size <= blameMaxFileBytes
}

func (s *gitSession) blameRevision(ctx context.Context, revision, path string) ([]BlameLine, error) {
	if !s.blameSizeAllowed(revision, path) {
		return nil, ErrBlameTooLarge
	}
	blame := func(options ...string) (string, error) {
		args := append([]string{"--literal-pathspecs", "blame", "--line-porcelain"}, options...)
		if revision != "" {
			args = append(args, revision)
		}
		// A line as old as the repository has Git walk all of its history, so
		// a blame no longer wanted is ended. A partial clone may have to fetch
		// what it reads.
		var output bytes.Buffer
		err := s.gitTo(ctx, []string{"GIT_NO_LAZY_FETCH=0"}, "", &output, append(args, "--", path)...)
		return output.String(), err
	}
	// The commits a repository lists as noise, such as reformattings, are
	// looked past, as hosting services do. Git refuses the whole blame when
	// the file is missing or names something that is not a commit here.
	var output string
	err := errNoIgnoreRevs
	if s.mayHaveIgnoreRevs() {
		output, err = blame("--ignore-revs-file=" + blameIgnoreRevsFile)
	}
	if err != nil && ctx.Err() == nil {
		output, err = blame()
	}
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, fmt.Errorf("blame file: %w", err)
	}
	lines, err := parseBlamePorcelain(output)
	if err != nil {
		return nil, fmt.Errorf("blame file: %w", err)
	}
	return lines, nil
}

type blameCommit struct {
	hash         string
	path         string
	previousHash string
	previousPath string
	author       string
	authorEmail  string
	date         string
	unix         int64
	subject      string
}

// parseBlamePorcelain reads "git blame --line-porcelain". What it keeps are copies:
// a field cut from the output would hold all of it in memory, many times the
// size of the lines blamed, for as long as they are shown.
func parseBlamePorcelain(output string) ([]BlameLine, error) {
	commits := map[string]blameCommit{}
	var result []BlameLine
	remaining := strings.Split(output, "\n")
	for index := 0; index < len(remaining); index++ {
		fields := strings.Fields(remaining[index])
		if len(fields) < 3 {
			if strings.TrimSpace(remaining[index]) == "" {
				continue
			}
			return nil, fmt.Errorf("malformed blame header %q", remaining[index])
		}
		hash := strings.TrimPrefix(fields[0], "^")
		if len(hash) != 40 && len(hash) != 64 {
			return nil, fmt.Errorf("malformed blame hash %q", fields[0])
		}
		if _, err := hex.DecodeString(hash); err != nil {
			return nil, fmt.Errorf("malformed blame hash %q", fields[0])
		}
		sourceLine, err := strconv.Atoi(fields[1])
		if err != nil || sourceLine < 1 {
			return nil, fmt.Errorf("malformed blame source line %q", fields[1])
		}
		if _, err := strconv.Atoi(fields[2]); err != nil {
			return nil, fmt.Errorf("malformed blame result line %q", fields[2])
		}

		commit, known := commits[hash]
		if !known {
			commit.hash = strings.Clone(hash)
		}
		// keep copies value, once for each commit that names it.
		keep := func(kept *string, value string) {
			if *kept != value {
				*kept = strings.Clone(value)
			}
		}
		var unix int64
		timezone := ""
		content := ""
		foundContent := false
		for index++; index < len(remaining); index++ {
			line := remaining[index]
			if strings.HasPrefix(line, "\t") {
				content = strings.TrimPrefix(line, "\t")
				foundContent = true
				break
			}
			key, value, _ := strings.Cut(line, " ")
			switch key {
			case "author":
				keep(&commit.author, value)
			case "author-mail":
				keep(&commit.authorEmail, strings.Trim(value, "<>"))
			case "author-time":
				parsed, err := strconv.ParseInt(value, 10, 64)
				if err != nil {
					return nil, fmt.Errorf("malformed blame author time %q", value)
				}
				unix = parsed
			case "author-tz":
				timezone = value
			case "summary":
				keep(&commit.subject, value)
			case "previous":
				previousHash, previousPath, _ := strings.Cut(value, " ")
				keep(&commit.previousHash, previousHash)
				keep(&commit.previousPath, previousPath)
			case "filename":
				keep(&commit.path, value)
			}
		}
		if !foundContent {
			return nil, fmt.Errorf("blame for %s has no source line", hash)
		}
		commit.unix = unix
		if timezone != "" {
			commit.date = blameAuthorDate(unix, timezone)
		}
		commits[commit.hash] = commit
		result = append(result, BlameLine{
			Hash: commit.hash, CommitPath: commit.path, CommitLine: sourceLine,
			PreviousHash: commit.previousHash, PreviousPath: commit.previousPath,
			Author: commit.author, AuthorEmail: commit.authorEmail, Date: commit.date,
			UnixTimestamp: commit.unix, Subject: commit.subject, Text: strings.Clone(content),
		})
	}
	return result, nil
}

func blameAuthorDate(unix int64, timezone string) string {
	zone, err := time.Parse("-0700", timezone)
	if err != nil {
		return time.Unix(unix, 0).UTC().Format("2006-01-02")
	}
	_, offset := zone.Zone()
	return time.Unix(unix, 0).In(time.FixedZone("", offset)).Format("2006-01-02")
}
