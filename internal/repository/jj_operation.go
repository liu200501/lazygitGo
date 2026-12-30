package repository

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// OperationChanges is what one jj operation did, read from `jj op show` as
// parts the window can draw: who and when, the command, the commits it added
// and hid with their changes, and the other things it moved.
type OperationChanges struct {
	// ID is the operation's short ID, and When what follows it on the first
	// line: the user, the workspace, the time and how long it took.
	ID, When string
	// Description is the operation's own description, and Args the command
	// that made it, when jj recorded one.
	Description, Args string
	Commits           []OperationChange
	// MoreCommits is how many commits the operation changed beyond the
	// MaxOperationCommits kept.
	MoreCommits int
	// ElidedAdded and ElidedRemoved are how many more commits jj counted without
	// listing them, such as "812" or "1000+". They are empty when it listed all.
	ElidedAdded, ElidedRemoved string
	// Sections are the other lists the operation reports, such as the working
	// copy and bookmarks that moved, each as the lines jj printed.
	Sections []OperationSection
}

// OperationChange is a commit an operation added (+) or hid (-).
type OperationChange struct {
	Added bool
	// ChangeID is the change, with the version number jj adds to a change that
	// has several, such as pywoztln/1.
	ChangeID, CommitID, Subject string
	// Refs are the bookmarks on the commit, as jj lists them.
	Refs          string
	Hidden, Empty bool
	// Files are the commit's changes against the version it replaced. A
	// commit with no files of its own, a removed one, has none.
	Files []OperationFile
	// MoreFiles is how many files the commit changed beyond the
	// MaxOperationFiles kept.
	MoreFiles int
}

// OperationFile is one file's patch of an operation's commit. A commit's
// description appears as the file JJ-COMMIT-DESCRIPTION, as jj prints it.
type OperationFile struct {
	Path  string
	Patch string
}

// OperationSection is a titled list of lines of an operation's report.
type OperationSection struct {
	Title string
	Lines []string
}

const (
	// An operation can rewrite thousands of commits or add thousands of files.
	// The window keeps this many of each and counts the rest, and cuts a patch
	// that is longer than MaxOperationPatch, so a huge operation stays quick to
	// draw and light to hold.
	MaxOperationCommits = 300
	MaxOperationFiles   = 200
	MaxOperationPatch   = 512 << 10
)

// OperationDescriptionFile is the name jj gives a commit's description when it
// shows the change to it as a file.
const OperationDescriptionFile = "JJ-COMMIT-DESCRIPTION"

type OperationChangesSession interface {
	OperationChanges(context.Context, OperationID) (OperationChanges, error)
}

func (s *gitSession) OperationChanges(ctx context.Context, id OperationID) (OperationChanges, error) {
	if !s.jj.enabled() || id == "" || strings.Trim(string(id), "0123456789abcdef") != "" {
		return OperationChanges{}, fmt.Errorf("read jj operation: invalid ID")
	}
	// A tab instead of the usual " | " tells the bookmarks of a commit from a
	// description that has a bar in it.
	args := []string{`--config=template-aliases.commit_summary_separator='"\t"'`,
		"op", "show", "--no-graph", "-p", "--git", string(id)}
	output, err := s.jjRead(ctx, args...)
	if err == nil && strings.Contains(output, operationElisionWarning) {
		// jj picks the commits to list by trunk(), as it is set now. Before the
		// remote was fetched that bookmark was not there, and jj then lists none.
		if again, retryErr := s.jjRead(ctx, append([]string{"--config=revset-aliases.'trunk()'='root()'"}, args...)...); retryErr == nil {
			output = again
		}
	}
	if err != nil {
		return OperationChanges{}, err
	}
	return limitOperationChanges(parseOperationChanges(output)), nil
}

// limitOperationChanges keeps the commits, files and patch text a window can
// draw at once and counts what it leaves out.
func limitOperationChanges(changes OperationChanges) OperationChanges {
	if extra := len(changes.Commits) - MaxOperationCommits; extra > 0 {
		changes.MoreCommits = extra
		changes.Commits = changes.Commits[:MaxOperationCommits]
	}
	for i := range changes.Commits {
		commit := &changes.Commits[i]
		if extra := len(commit.Files) - MaxOperationFiles; extra > 0 {
			commit.MoreFiles = extra
			commit.Files = commit.Files[:MaxOperationFiles]
		}
		for j := range commit.Files {
			if patch := commit.Files[j].Patch; len(patch) > MaxOperationPatch {
				cut := strings.LastIndexByte(patch[:MaxOperationPatch], '\n') + 1
				commit.Files[j].Patch = patch[:cut]
			}
		}
	}
	return changes
}

const operationElisionWarning = "\nWarning: Could not resolve revset expression for elision:"

var (
	operationElidedLine = regexp.MustCompile(`(\d+\+?) newly (added|removed)`)
	operationCommitLine = regexp.MustCompile(`^([+-]) (\S+) ([0-9a-f]{8,}) ?(.*)$`)
	operationHunkLine   = regexp.MustCompile(`^@@ -\d+(?:,(\d+))? \+\d+(?:,(\d+))? @@`)
)

// parseOperationChanges reads `jj op show --no-graph -p --git`. A line of a
// patch can look like the line of a commit, so the lines of a hunk are counted
// from its header and never taken for anything else.
func parseOperationChanges(output string) OperationChanges {
	lines := strings.Split(strings.TrimRight(output, "\n"), "\n")
	var changes OperationChanges
	if len(lines) == 0 {
		return changes
	}
	changes.ID, changes.When, _ = strings.Cut(lines[0], " ")
	i := 1
	var description []string
	for ; i < len(lines) && lines[i] != ""; i++ {
		if args, ok := strings.CutPrefix(lines[i], "args: "); ok {
			changes.Args = args
			continue
		}
		description = append(description, lines[i])
	}
	changes.Description = strings.Join(description, "\n")

	for i < len(lines) {
		if lines[i] == "" {
			i++
			continue
		}
		title := strings.TrimSuffix(lines[i], ":")
		if title == lines[i] {
			// Not a section title: keep what jj said rather than drop it.
			changes.Sections = append(changes.Sections, OperationSection{Lines: []string{lines[i]}})
			i++
			continue
		}
		i++
		if title == "Changed commits" {
			var commit *OperationChange
			var patch []string
			flush := func() {
				if commit != nil {
					commit.Files = splitOperationPatch(patch)
					changes.Commits = append(changes.Commits, *commit)
				}
				commit, patch = nil, nil
			}
			for i < len(lines) && lines[i] != "" {
				line := lines[i]
				if strings.HasPrefix(line, "diff --git ") && commit != nil {
					i = collectOperationPatch(lines, i, &patch)
					continue
				}
				if text := strings.TrimSpace(line); strings.HasPrefix(text, "(Elided ") {
					for _, match := range operationElidedLine.FindAllStringSubmatch(text, -1) {
						if match[2] == "added" {
							changes.ElidedAdded = match[1]
						} else {
							changes.ElidedRemoved = match[1]
						}
					}
					i++
					continue
				}
				if match := operationCommitLine.FindStringSubmatch(line); match != nil {
					flush()
					commit = &OperationChange{Added: match[1] == "+", ChangeID: match[2], CommitID: match[3]}
					rest := match[4]
					if refs, text, ok := strings.Cut(rest, "\t"); ok {
						commit.Refs, rest = refs, text
					}
					for {
						switch {
						case strings.HasPrefix(rest, "(hidden) "):
							commit.Hidden, rest = true, strings.TrimPrefix(rest, "(hidden) ")
							continue
						case strings.HasPrefix(rest, "(empty) "):
							commit.Empty, rest = true, strings.TrimPrefix(rest, "(empty) ")
							continue
						}
						break
					}
					commit.Subject = rest
				}
				i++
			}
			flush()
			shareOperationPatches(changes.Commits)
			continue
		}
		section := OperationSection{Title: title}
		for i < len(lines) && lines[i] != "" {
			section.Lines = append(section.Lines, lines[i])
			i++
		}
		changes.Sections = append(changes.Sections, section)
	}
	return changes
}

// collectOperationPatch appends the patch that starts at lines[i] to patch and
// returns the index after it. A patch ends where its last hunk does.
func collectOperationPatch(lines []string, i int, patch *[]string) int {
	for i < len(lines) {
		line := lines[i]
		*patch = append(*patch, line)
		i++
		match := operationHunkLine.FindStringSubmatch(line)
		if match == nil {
			if i < len(lines) && strings.HasPrefix(lines[i], "diff --git ") {
				return i
			}
			if i < len(lines) && (strings.HasPrefix(lines[i], "@@ ") || isGitPatchHeader(lines[i])) {
				continue
			}
			return i
		}
		oldLeft, newLeft := hunkCount(match[1]), hunkCount(match[2])
		for oldLeft > 0 || newLeft > 0 {
			if i >= len(lines) {
				return i
			}
			text := lines[i]
			*patch = append(*patch, text)
			i++
			switch {
			case strings.HasPrefix(text, "-"):
				oldLeft--
			case strings.HasPrefix(text, "+"):
				newLeft--
			case strings.HasPrefix(text, `\`):
			default:
				oldLeft--
				newLeft--
			}
		}
		if i < len(lines) && (strings.HasPrefix(lines[i], "@@ ") || strings.HasPrefix(lines[i], `\`)) {
			continue
		}
		if i < len(lines) && strings.HasPrefix(lines[i], "diff --git ") {
			return i
		}
		return i
	}
	return i
}

func hunkCount(text string) int {
	if text == "" {
		return 1
	}
	n, _ := strconv.Atoi(text)
	return n
}

func isGitPatchHeader(line string) bool {
	for _, prefix := range []string{"new file mode", "deleted file mode", "old mode", "new mode", "similarity index",
		"rename from", "rename to", "copy from", "copy to", "index ", "--- ", "+++ ", "Binary files"} {
		if strings.HasPrefix(line, prefix) {
			return true
		}
	}
	return false
}

// splitOperationPatch cuts the patch of a commit into one patch per file.
func splitOperationPatch(lines []string) []OperationFile {
	var files []OperationFile
	var current []string
	flush := func() {
		if len(current) == 0 {
			return
		}
		files = append(files, OperationFile{Path: operationPatchPath(current), Patch: strings.Join(current, "\n") + "\n"})
		current = nil
	}
	for _, line := range lines {
		if strings.HasPrefix(line, "diff --git ") {
			flush()
		}
		current = append(current, line)
	}
	flush()
	return files
}

func operationPatchPath(lines []string) string {
	for _, prefix := range []string{"+++ b/", "--- a/"} {
		for _, line := range lines {
			if path, ok := strings.CutPrefix(line, prefix); ok {
				return path
			}
		}
	}
	if len(lines) > 0 {
		if _, after, ok := strings.Cut(lines[0], " b/"); ok {
			return after
		}
	}
	return ""
}

// shareOperationPatches gives a commit the patch of the version it replaced.
// jj prints the change of a rewritten commit once, under the old version, so
// the new version, which is the one people look at, would show none.
func shareOperationPatches(commits []OperationChange) {
	base := func(id string) string { return strings.SplitN(id, "/", 2)[0] }
	for i := range commits {
		if !commits[i].Added || len(commits[i].Files) > 0 {
			continue
		}
		for _, old := range commits {
			if !old.Added && base(old.ChangeID) == base(commits[i].ChangeID) && len(old.Files) > 0 {
				commits[i].Files = old.Files
				break
			}
		}
	}
}
