package repository

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/jesseduffield/lazygit/pkg/commands/models"
)

const patchPreviewTextLimit = 256 * 1024

// PatchTarget is the Git state a checked patch may change. Keeping this as
// part of PatchRequest makes the worktree-only, index-only, and combined
// forms explicit instead of encoding them in unrelated command wrappers.
type PatchTarget uint8

const (
	PatchWorktree PatchTarget = iota
	PatchIndex
	PatchBoth
)

// PatchRequest is the complete mutation proposal. Text is the canonical patch
// and Target, Reverse, and ThreeWay are the exact git apply options to check
// and then use. Git's --3way implies --index, so its only unambiguous target is
// PatchBoth; incompatible requests are rejected rather than silently widened.
type PatchRequest struct {
	Text     string
	Target   PatchTarget
	Reverse  bool
	ThreeWay bool
	// Summary names the operation in the Undo list when discarding from the
	// working tree; it falls back to describing the selected lines.
	Summary string
}

func (r PatchRequest) validate() error {
	if r.Target != PatchWorktree && r.Target != PatchIndex && r.Target != PatchBoth {
		return fmt.Errorf("unknown patch target %d", r.Target)
	}
	if r.ThreeWay && r.Target != PatchBoth {
		return fmt.Errorf("three-way patch application requires the index and working tree target")
	}
	return nil
}

// args is the complete set of mutation-shaping options. Preview and Apply
// both derive their Git commands from this private copy, never public display
// metadata on PatchPreview.
func (r PatchRequest) args() []string {
	// What was previewed is what is applied: apply.whitespace=fix would strip
	// trailing blanks from the lines, and =error would refuse them.
	args := []string{"--whitespace=nowarn"}
	switch r.Target {
	case PatchIndex:
		args = append(args, "--cached")
	case PatchBoth:
		args = append(args, "--index")
	}
	if r.Reverse {
		args = append(args, "--reverse")
	}
	if r.ThreeWay {
		args = append(args, "--3way")
	}
	return args
}

// PatchPreview describes the exact patch file contents that were checked.
// Its private fields bind ApplyPatch to those contents, this repository, and
// the repository status observed during the preview.
type PatchPreview struct {
	Path          string
	Text          string
	TextTruncated bool
	Clean         bool
	Diagnostic    string
	Files         []PatchFile
	Additions     int
	Deletions     int
	// Target, Reverse, and ThreeWay describe the approved request to users and
	// test doubles. They are display metadata: ApplyPatch uses only the private
	// copies below, so editing these fields cannot redirect a real mutation.
	Target   PatchTarget
	Reverse  bool
	ThreeWay bool

	requestTarget   PatchTarget
	requestReverse  bool
	requestThreeWay bool
	requestSummary  string
	requestDigest   string
	digest          string
	repositoryRoot  string
	repositoryState string
	sourcePath      string
	patchBytes      []byte
	byteBacked      bool
	files           sessionFiles
}

// PatchFile is one path affected by an imported patch. OldPath is populated
// for renames and copies. Binary patches have no textual line counts.
type PatchFile struct {
	Path      string
	OldPath   string
	Additions int
	Deletions int
	Binary    bool
	Summary   string
}

type patchSource struct {
	path        string
	temporary   string
	digest      string
	text        string
	textLimited bool
	patchBytes  []byte
	byteBacked  bool
	files       sessionFiles
}

// readPatchSource takes a private, immutable copy for Git to consume. Apart
// from making preview reads consistent, this closes the source-replacement
// race between hashing a patch and asking Git to apply it. The source itself
// is only ever opened for reading.
func (s *gitSession) readPatchSource(patchPath string) (patchSource, error) {
	absolute := patchPath
	if s.sshClient != nil {
		absolute = s.absoluteRemoteOrLocalPath(s.git.RepoPaths.WorktreePath(), patchPath)
	} else {
		var err error
		absolute, err = filepath.Abs(patchPath)
		if err != nil {
			return patchSource{}, fmt.Errorf("resolve patch path: %w", err)
		}
	}
	files := s.fileService()
	info, err := files.Stat(absolute)
	if err != nil {
		return patchSource{}, fmt.Errorf("inspect patch: %w", err)
	}
	if !info.Mode().IsRegular() {
		return patchSource{}, fmt.Errorf("patch is not a regular file: %s", absolute)
	}
	data, err := files.ReadFile(absolute)
	if err != nil {
		return patchSource{}, fmt.Errorf("read patch: %w", err)
	}
	result, err := s.newBytePatchSource(data)
	if err != nil {
		return patchSource{}, err
	}
	result.path = absolute
	// File-backed previews must revalidate the original source when exported
	// or applied. The private copy is only a consistent snapshot for Git's
	// read-only preview commands, not approval to bypass later source changes.
	result.patchBytes = nil
	result.byteBacked = false
	return result, nil
}

// newBytePatchSource owns a private copy of content and a private temporary
// file containing exactly those bytes. It is used both for text previews and
// for reconstructing the approved bytes when an in-memory preview is applied.
func (s *gitSession) newBytePatchSource(content []byte) (patchSource, error) {
	data := bytes.Clone(content)
	name, cleanup, err := s.temporaryFile("lazygitgo-import-*.patch", data, 0o600)
	if err != nil {
		return patchSource{}, fmt.Errorf("copy patch for inspection: %w", err)
	}
	_ = cleanup // close below removes the same file through the owning session
	text := &patchTextCollector{limit: patchPreviewTextLimit}
	_, _ = text.Write(data)
	return patchSource{
		temporary: name, digest: fmt.Sprintf("%x", sha256.Sum256(data)),
		text: string(text.data), textLimited: text.truncated,
		patchBytes: data, byteBacked: true, files: s.fileService(),
	}, nil
}

func (p patchSource) close() {
	if p.temporary != "" {
		if p.files != nil {
			_ = p.files.Remove(p.temporary)
		} else {
			_ = os.Remove(p.temporary)
		}
	}
}

// Bytes returns a complete, independent copy of the approved patch, even when
// Text was truncated for display. In-memory patches are checked against their
// private digest; file-backed previews re-read and verify their original file.
func (p PatchPreview) Bytes() ([]byte, error) {
	if p.digest == "" {
		return nil, fmt.Errorf("read patch bytes: a complete preview is required")
	}
	if p.byteBacked {
		if digest := fmt.Sprintf("%x", sha256.Sum256(p.patchBytes)); digest != p.digest {
			return nil, fmt.Errorf("read patch bytes: patch bytes failed their integrity check")
		}
		return bytes.Clone(p.patchBytes), nil
	}
	if p.sourcePath == "" || p.sourcePath != p.Path || p.files == nil {
		return nil, fmt.Errorf("read patch bytes: a complete file-backed preview is required")
	}
	info, err := p.files.Stat(p.sourcePath)
	if err != nil {
		return nil, fmt.Errorf("read patch bytes: inspect patch: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("read patch bytes: patch is not a regular file: %s", p.sourcePath)
	}
	data, err := p.files.ReadFile(p.sourcePath)
	if err != nil {
		return nil, fmt.Errorf("read patch bytes: read patch: %w", err)
	}
	if digest := fmt.Sprintf("%x", sha256.Sum256(data)); digest != p.digest {
		return nil, fmt.Errorf("read patch bytes: patch file changed since preview; preview it again")
	}
	return data, nil
}

type patchTextCollector struct {
	data      []byte
	limit     int
	truncated bool
}

func (c *patchTextCollector) Write(p []byte) (int, error) {
	original := len(p)
	room := c.limit - len(c.data)
	if room < 0 {
		room = 0
	}
	if len(p) > room {
		c.truncated = true
		p = p[:room]
	}
	c.data = append(c.data, p...)
	return original, nil
}

func patchCommandDiagnostic(output string, err error) string {
	if text := strings.TrimSpace(RedactSecrets(output)); text != "" {
		return text
	}
	if err != nil {
		return RedactSecrets(err.Error())
	}
	return "Git could not read the patch"
}

// PreviewPatch inspects a private copy of path with git apply's read-only
// reporting and checking modes. An inapplicable or malformed patch is a
// successful preview with Clean false so the UI can show Git's diagnostic.
func (s *gitSession) PreviewPatch(ctx context.Context, path string) (PatchPreview, error) {
	if err := ctx.Err(); err != nil {
		return PatchPreview{}, err
	}
	source, err := s.readPatchSource(path)
	if err != nil {
		return PatchPreview{}, err
	}
	defer source.close()

	return s.previewPatchSource(source, PatchPreview{
		Path:           source.path,
		Text:           source.text,
		TextTruncated:  source.textLimited,
		digest:         source.digest,
		repositoryRoot: s.repositoryIdentity(),
		sourcePath:     source.path,
		files:          source.files,
	})
}

// PreviewPatchText is the ordinary worktree-only in-memory workflow. More
// precise mutations use PreviewPatchRequest so their options are approved and
// checked together with the exact patch bytes.
func (s *gitSession) PreviewPatchText(ctx context.Context, text string) (PatchPreview, error) {
	return s.PreviewPatchRequest(ctx, PatchRequest{Text: text, Target: PatchWorktree})
}

// PreviewPatchRequest is the in-memory counterpart of PreviewPatch with a
// complete mutation proposal. Approved bytes, options, repository identity,
// and the private state digest stay together in the returned opaque preview.
func (s *gitSession) PreviewPatchRequest(ctx context.Context, request PatchRequest) (PatchPreview, error) {
	if err := ctx.Err(); err != nil {
		return PatchPreview{}, err
	}
	if err := request.validate(); err != nil {
		return PatchPreview{}, fmt.Errorf("preview patch: %w", err)
	}
	source, err := s.newBytePatchSource([]byte(request.Text))
	if err != nil {
		return PatchPreview{}, err
	}
	defer source.close()

	return s.previewPatchSource(source, PatchPreview{
		Text:            source.text,
		TextTruncated:   source.textLimited,
		Target:          request.Target,
		Reverse:         request.Reverse,
		ThreeWay:        request.ThreeWay,
		requestTarget:   request.Target,
		requestReverse:  request.Reverse,
		requestThreeWay: request.ThreeWay,
		requestSummary:  request.Summary,
		digest:          source.digest,
		repositoryRoot:  s.repositoryIdentity(),
		patchBytes:      source.patchBytes,
		byteBacked:      true,
	})
}

func approvedPatchRequestDigest(patchDigest string, request PatchRequest) string {
	digest := sha256.Sum256([]byte(fmt.Sprintf("patch\x00%s\x00target\x00%d\x00reverse\x00%t\x00three-way\x00%t",
		patchDigest, request.Target, request.Reverse, request.ThreeWay)))
	return fmt.Sprintf("%x", digest)
}

func (p PatchPreview) approvedRequest() (PatchRequest, error) {
	request := PatchRequest{Target: p.requestTarget, Reverse: p.requestReverse, ThreeWay: p.requestThreeWay, Summary: p.requestSummary}
	if err := request.validate(); err != nil {
		return PatchRequest{}, err
	}
	if p.requestDigest == "" || approvedPatchRequestDigest(p.digest, request) != p.requestDigest {
		return PatchRequest{}, fmt.Errorf("approved patch options failed their integrity check")
	}
	return request, nil
}

func (s *gitSession) previewPatchSource(source patchSource, preview PatchPreview) (PatchPreview, error) {
	request := PatchRequest{Target: preview.Target, Reverse: preview.Reverse, ThreeWay: preview.ThreeWay}
	if err := request.validate(); err != nil {
		return PatchPreview{}, fmt.Errorf("preview patch: %w", err)
	}
	// File-backed previews use the default zero-valued request. In-memory
	// previews already carry their private copies; assigning both here keeps
	// every constructor on exactly the same path.
	preview.requestTarget, preview.requestReverse, preview.requestThreeWay = request.Target, request.Reverse, request.ThreeWay
	preview.requestDigest = approvedPatchRequestDigest(source.digest, request)
	state, err := s.patchRepositoryState()
	if err != nil {
		return PatchPreview{}, fmt.Errorf("preview patch: %w", err)
	}
	preview.repositoryState = state

	// Successful Git commands can still write warnings to stderr. Keep it out
	// of the NUL-delimited numstat stream (RunWithOutput combines both).
	numstatArgs := []string{"git", "--no-optional-locks", "apply", "--whitespace=nowarn", "--numstat", "-z"}
	if request.Reverse {
		numstatArgs = append(numstatArgs, "--reverse")
	}
	numstat, numstatStderr, statErr := s.cmd.New(append(numstatArgs, source.temporary)).RunWithOutputs()
	if statErr == nil {
		preview.Files, preview.Additions, preview.Deletions, err = parsePatchNumstat(numstat)
		if err != nil {
			statErr = fmt.Errorf("read patch statistics: %w", err)
		}
	}

	summaryArgs := []string{"git", "--no-optional-locks", "apply", "--whitespace=nowarn", "--summary"}
	if request.Reverse {
		summaryArgs = append(summaryArgs, "--reverse")
	}
	summary, summaryErr := s.cmd.New(append(summaryArgs, source.temporary)).RunWithOutput()
	if summaryErr == nil && statErr == nil {
		preview.Files = applyPatchSummaries(preview.Files, summary)
		if err := s.applyPatchHeaderMetadata(preview.Files, source.temporary); err != nil {
			return PatchPreview{}, fmt.Errorf("preview patch metadata: %w", err)
		}
		preview.Additions, preview.Deletions = 0, 0
		for _, file := range preview.Files {
			preview.Additions += file.Additions
			preview.Deletions += file.Deletions
		}
	}

	checkArgs := append([]string{"git", "--no-optional-locks", "apply"}, request.args()...)
	checkArgs = append(checkArgs, "--check", source.temporary)
	checkOutput, checkErr := s.cmd.New(checkArgs).RunWithOutput()
	blocked := ""
	if request.Target != PatchIndex {
		blocked, err = s.patchOperationDiagnostic()
		if err != nil {
			return PatchPreview{}, fmt.Errorf("preview patch: %w", err)
		}
	}

	switch {
	case blocked != "":
		preview.Diagnostic = blocked
	case statErr != nil:
		preview.Diagnostic = patchCommandDiagnostic(numstat+numstatStderr, statErr)
	case summaryErr != nil:
		preview.Diagnostic = patchCommandDiagnostic(summary, summaryErr)
	case checkErr != nil:
		preview.Diagnostic = patchCommandDiagnostic(checkOutput, checkErr)
	default:
		preview.Clean = true
	}
	return preview, nil
}

func parsePatchNumstat(output string) ([]PatchFile, int, int, error) {
	if output == "" {
		return nil, 0, 0, nil
	}
	records := strings.Split(output, "\x00")
	if records[len(records)-1] != "" {
		return nil, 0, 0, fmt.Errorf("unterminated NUL record")
	}
	records = records[:len(records)-1]
	files := make([]PatchFile, 0, len(records))
	additions, deletions := 0, 0
	for index := 0; index < len(records); index++ {
		record := records[index]
		columns := strings.SplitN(record, "\t", 3)
		if len(columns) != 3 {
			return nil, 0, 0, fmt.Errorf("malformed numstat record %q", record)
		}
		file := PatchFile{Path: columns[2]}
		if file.Path == "" {
			// This is the same rename layout as git diff --numstat -z.
			// Current git apply normally emits only the new name instead, but
			// accepting both keeps the parser correct for either producer.
			if index+2 >= len(records) {
				return nil, 0, 0, fmt.Errorf("incomplete rename numstat record")
			}
			file.OldPath = records[index+1]
			file.Path = records[index+2]
			index += 2
		}
		if file.Path == "" {
			return nil, 0, 0, fmt.Errorf("empty path in numstat record")
		}
		file.Binary = columns[0] == "-" || columns[1] == "-"
		var err error
		if columns[0] != "-" {
			file.Additions, err = strconv.Atoi(columns[0])
			if err != nil || file.Additions < 0 {
				return nil, 0, 0, fmt.Errorf("invalid addition count %q", columns[0])
			}
		}
		if columns[1] != "-" {
			file.Deletions, err = strconv.Atoi(columns[1])
			if err != nil || file.Deletions < 0 {
				return nil, 0, 0, fmt.Errorf("invalid deletion count %q", columns[1])
			}
		}
		additions += file.Additions
		deletions += file.Deletions
		files = append(files, file)
	}
	return files, additions, deletions, nil
}

// Summary output supplies create/delete and mode-only records, including
// empty-file changes for which numstat has no row. Rename paths are read from
// the unambiguous extended patch headers below rather than Git's compact
// brace-and-arrow display syntax.
func applyPatchSummaries(files []PatchFile, output string) []PatchFile {
	byPath := make(map[string]int, len(files))
	for index := range files {
		byPath[files[index].Path] = index
	}
	for _, line := range strings.Split(strings.TrimSuffix(output, "\n"), "\n") {
		if line == "" {
			continue
		}
		fields := strings.SplitN(strings.TrimPrefix(line, " "), " ", 4)
		if len(fields) != 4 {
			continue
		}
		kind := fields[0] + " " + fields[1]
		if kind != "create mode" && kind != "delete mode" && kind != "mode change" {
			continue
		}
		path := decodeGitPatchPath(fields[3])
		if path == "" {
			continue
		}
		if index, ok := byPath[path]; ok {
			files[index].Summary = strings.TrimSpace(line)
			continue
		}
		byPath[path] = len(files)
		files = append(files, PatchFile{Path: path, Summary: strings.TrimSpace(line)})
	}
	return files
}

type patchHeader struct {
	path    string
	oldPath string
	action  string
}

func (s *gitSession) applyPatchHeaderMetadata(files []PatchFile, path string) error {
	file, err := s.fileService().Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	byPath := make(map[string]int, len(files))
	for index := range files {
		byPath[files[index].Path] = index
	}
	current := patchHeader{}
	flush := func() {
		if current.path != "" && current.oldPath != "" {
			if index, ok := byPath[current.path]; ok {
				files[index].OldPath = current.oldPath
				action := current.action
				if action == "" {
					action = "rename"
				}
				files[index].Summary = action + " " + current.oldPath + " => " + current.path
			}
		}
		current = patchHeader{}
	}

	scanner := bufio.NewScanner(file)
	// Binary literals can contain very long lines. Metadata headers are small;
	// if an unusually long literal reaches the limit, numstat and Git's check
	// remain authoritative and no path metadata is guessed.
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case strings.HasPrefix(line, "diff --git "):
			flush()
		case strings.HasPrefix(line, "rename from "):
			current.oldPath = decodeGitPatchPath(strings.TrimPrefix(line, "rename from "))
			current.action = "rename"
		case strings.HasPrefix(line, "rename to "):
			current.path = decodeGitPatchPath(strings.TrimPrefix(line, "rename to "))
			current.action = "rename"
		case strings.HasPrefix(line, "copy from "):
			current.oldPath = decodeGitPatchPath(strings.TrimPrefix(line, "copy from "))
			current.action = "copy"
		case strings.HasPrefix(line, "copy to "):
			current.path = decodeGitPatchPath(strings.TrimPrefix(line, "copy to "))
			current.action = "copy"
		}
	}
	flush()
	if err := scanner.Err(); err != nil {
		// A long binary line is not a metadata error; actual I/O errors are.
		if strings.Contains(err.Error(), "token too long") {
			return nil
		}
		return err
	}
	return nil
}

func decodeGitPatchPath(path string) string {
	if len(path) >= 2 && path[0] == '"' && path[len(path)-1] == '"' {
		if decoded, err := strconv.Unquote(path); err == nil {
			return decoded
		}
	}
	return path
}

func (s *gitSession) patchRepositoryState() (string, error) {
	return s.patchRepositoryStateWithIgnored(true)
}

func (s *gitSession) patchRepositoryStateWithIgnored(includeIgnored bool) (string, error) {
	status, stderr, err := s.cmd.New([]string{
		"git", "--no-optional-locks", "status", "--porcelain=v2", "--branch", "-z",
		"--untracked-files=all", "--",
	}).RunWithOutputs()
	if err != nil {
		return "", fmt.Errorf("read repository state: %w: %s", err, strings.TrimSpace(status+stderr))
	}

	// Porcelain names statuses, not contents. Include exact index/worktree diffs
	// and the bytes of every changed or untracked file so an edit that leaves the
	// same " M" or "??" status still invalidates patch previews and journal Undo.
	base := "HEAD"
	if err := s.cmd.New([]string{"git", "rev-parse", "--verify", "--quiet", "HEAD"}).Run(); err != nil {
		if symbolicErr := s.cmd.New([]string{"git", "symbolic-ref", "--quiet", "HEAD"}).Run(); symbolicErr != nil {
			return "", fmt.Errorf("read repository state: read HEAD: %w", err)
		}
		base = models.EmptyTreeCommitHash
	}
	// Git can call a file modified from its size alone, as when core.autocrlf
	// writes CRLF over what it indexed as LF, until something refreshes the
	// index. Only what a diff confirms counts, or Undo would be refused for a
	// change nobody made.
	//
	// The rest is read at once: each command looks at every file for itself.
	commands := [][]string{
		{"git", "diff", "--no-ext-diff", "--no-textconv", "--name-only", "-z", "--"},
		// The raw form names each path with its modes and full object ids: the
		// content of a staged file is its blob id, and the content of a changed
		// worktree file is hashed below from the file itself. The patch text of
		// thousands of changed files would be hundreds of megabytes to hold.
		{"git", "diff", "--no-color", "--no-ext-diff", "--no-textconv", "--raw", "-z", "--full-index", "--no-renames", "--cached", base, "--"},
		{"git", "diff", "--no-color", "--no-ext-diff", "--no-textconv", "--raw", "-z", "--full-index", "--no-renames", "--"},
		{"git", "ls-files", "--others", "--exclude-standard", "-z", "--"},
	}
	outputs, failures := make([]string, len(commands)), make([]error, len(commands))
	var reads sync.WaitGroup
	for i, args := range commands {
		reads.Go(func() {
			output, stderr, err := s.cmd.New(args).RunWithOutputs()
			if err != nil {
				err = fmt.Errorf("read repository content state: %w: %s", err, strings.TrimSpace(output+stderr))
			}
			outputs[i], failures[i] = output, err
		})
	}
	reads.Wait()
	if err := cmp.Or(failures...); err != nil {
		return "", err
	}
	diffed, listing := outputs[0], outputs[3]
	changed := map[string]bool{}
	for _, name := range strings.Split(diffed, "\x00") {
		if name != "" {
			changed[name] = true
		}
	}
	status = dropUnconfirmedChanges(status, changed)
	hash := sha256.New()
	fmt.Fprintf(hash, "status\x00%d\x00", len(status))
	hash.Write([]byte(status))
	for _, output := range outputs[1:3] {
		fmt.Fprintf(hash, "diff\x00%d\x00", len(output))
		hash.Write([]byte(output))
	}
	paths := strings.Split(strings.TrimSuffix(listing, "\x00"), "\x00")
	if listing == "" {
		paths = nil
	}
	ignored := []string(nil)
	if includeIgnored {
		ignored, err = s.ignoredWorkspacePaths()
		if err != nil {
			return "", err
		}
	}
	all := make(map[string]struct{}, len(paths)+len(changed))
	for _, name := range paths {
		all[name] = struct{}{}
	}
	for name := range changed {
		all[name] = struct{}{}
	}
	paths = paths[:0]
	for name := range all {
		paths = append(paths, name)
	}
	sort.Strings(paths)
	if err := s.hashWorktreeFiles(hash, paths); err != nil {
		return "", fmt.Errorf("read repository content state: %w", err)
	}
	// Ignored files are build output, caches and root file systems: often
	// gigabytes, sometimes unreadable. Their size and modification time tell
	// whether they changed, without reading them.
	ignoredOnly := ignored[:0:0]
	for _, name := range ignored {
		if _, counted := all[name]; !counted {
			ignoredOnly = append(ignoredOnly, name)
		}
	}
	sort.Strings(ignoredOnly)
	if err := s.hashWorktreeMetadata(hash, ignoredOnly); err != nil {
		return "", fmt.Errorf("read repository content state: %w", err)
	}
	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}

// dropUnconfirmedChanges rewrites `git status --porcelain=v2 -z` as it reads
// once the index is refreshed: a worktree modification that no diff confirms is
// taken out, along with its entry when nothing else is staged for it.
func dropUnconfirmedChanges(status string, changed map[string]bool) string {
	records := strings.Split(status, "\x00")
	kept := make([]string, 0, len(records))
	for i := 0; i < len(records); i++ {
		record := records[i]
		// An ordinary entry has eight fields before its path, a rename nine
		// and then the old path as a record of its own.
		count := 0
		switch {
		case strings.HasPrefix(record, "1 "):
			count = 9
		case strings.HasPrefix(record, "2 "):
			count = 10
		}
		fields := strings.SplitN(record, " ", max(count, 1))
		if count == 0 || len(fields) != count {
			kept = append(kept, record)
			continue
		}
		if state := fields[1]; len(state) == 2 && state[1] == 'M' && !changed[fields[count-1]] {
			if state == ".M" && count == 9 {
				continue
			}
			fields[1] = state[:1] + "."
			record = strings.Join(fields, " ")
		}
		kept = append(kept, record)
		if count == 10 && i+1 < len(records) {
			i++
			kept = append(kept, records[i])
		}
	}
	return strings.Join(kept, "\x00")
}

func (s *gitSession) hashWorktreeFiles(hash io.Writer, paths []string) error {
	for _, path := range paths {
		name, err := s.worktreeFilePath(s.git.RepoPaths.WorktreePath(), path)
		if err != nil {
			return err
		}
		fmt.Fprintf(hash, "path\x00%s\x00", path)
		files := s.fileService()
		info, err := files.Lstat(name)
		if os.IsNotExist(err) {
			hash.Write([]byte("missing\x00"))
			continue
		}
		if err != nil {
			return err
		}
		fmt.Fprintf(hash, "%s\x00", info.Mode())
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			target, err := files.Readlink(name)
			if err != nil {
				return err
			}
			fmt.Fprintf(hash, "link\x00%d\x00%s\x00", len(target), target)
		case info.Mode().IsRegular():
			// Streamed, so a large file is never held whole in memory.
			file, err := files.Open(name)
			if err != nil {
				if os.IsPermission(err) {
					// A file the user cannot read cannot be changed by a patch
					// either; its size and time stand in for its content.
					fmt.Fprintf(hash, "unreadable\x00%d\x00%d\x00", info.Size(), info.ModTime().UnixNano())
					continue
				}
				return err
			}
			fmt.Fprintf(hash, "file\x00%d\x00", info.Size())
			_, copyErr := io.Copy(hash, io.LimitReader(file, info.Size()))
			file.Close()
			if copyErr != nil {
				return copyErr
			}
			hash.Write([]byte{0})
		}
	}
	return nil
}

// hashWorktreeMetadata hashes only what a stat says about each path: kind,
// size and modification time. A path that is gone or cannot be inspected
// counts as such, and never fails the state.
func (s *gitSession) hashWorktreeMetadata(hash io.Writer, paths []string) error {
	files := s.fileService()
	for _, path := range paths {
		name, err := s.worktreeFilePath(s.git.RepoPaths.WorktreePath(), path)
		if err != nil {
			return err
		}
		fmt.Fprintf(hash, "ignored\x00%s\x00", path)
		info, err := files.Lstat(name)
		if err != nil {
			hash.Write([]byte("none\x00"))
			continue
		}
		fmt.Fprintf(hash, "%s\x00%d\x00%d\x00", info.Mode(), info.Size(), info.ModTime().UnixNano())
	}
	return nil
}

func (s *gitSession) resetRepositoryState(before, after string) (string, error) {
	// Hash only the ignored files that this reset can touch. An unrelated
	// ignored cache may change while the selected collision is restored.
	state, err := s.patchRepositoryStateWithIgnored(false)
	if err != nil {
		return "", err
	}
	ignored, err := s.resetIgnoredPaths(before, after)
	if err != nil || len(ignored) == 0 {
		return state, err
	}
	hash := sha256.New()
	fmt.Fprintf(hash, "reset\x00%s\x00", state)
	if err := s.hashWorktreeFiles(hash, ignored); err != nil {
		return "", fmt.Errorf("read reset content state: %w", err)
	}
	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}

func (s *gitSession) patchOperationDiagnostic() (string, error) {
	// A squash merge waiting for its commit leaves SQUASH_MSG behind and changes
	// nothing a patch could collide with, so it does not block one; it has no
	// operation of its own to name either.
	if command := commandBlockingCommit(s.workingTreeState()); command != "" {
		return fmt.Sprintf("cannot import a patch while %s is in progress", command), nil
	}
	output, stderr, err := s.cmd.New([]string{
		"git", "--no-optional-locks", "ls-files", "--unmerged", "-z",
	}).RunWithOutputs()
	if err != nil {
		return "", fmt.Errorf("check unresolved conflicts: %w: %s", err, strings.TrimSpace(output+stderr))
	}
	if output != "" {
		return "resolve the repository's unresolved conflicts before importing a patch", nil
	}
	return "", nil
}

func (s *gitSession) checkImportedPatch(source patchSource, request PatchRequest) error {
	args := append([]string{"git", "--no-optional-locks", "apply"}, request.args()...)
	args = append(args, "--check", source.temporary)
	output, err := s.cmd.New(args).RunWithOutput()
	if err != nil {
		return fmt.Errorf("repository changed since patch preview; preview the patch again: %s", patchCommandDiagnostic(output, err))
	}
	return nil
}

func (s *gitSession) validateImportedPatch(preview PatchPreview, source patchSource, request PatchRequest) error {
	if request.Target != PatchIndex {
		blocked, err := s.patchOperationDiagnostic()
		if err != nil {
			return err
		}
		if blocked != "" {
			return fmt.Errorf("%s", blocked)
		}
	}
	state, err := s.patchRepositoryState()
	if err != nil {
		return err
	}
	if state != preview.repositoryState {
		return fmt.Errorf("repository changed since patch preview; preview the patch again")
	}
	return s.checkImportedPatch(source, request)
}

func (s *gitSession) repositoryHasWork() (bool, error) {
	output, stderr, err := s.cmd.New([]string{
		"git", "--no-optional-locks", "status", "--porcelain=v1", "-z",
		"--untracked-files=all", "--",
	}).RunWithOutputs()
	if err != nil {
		return false, fmt.Errorf("check work before recovery capture: %w: %s", err, strings.TrimSpace(output+stderr))
	}
	return output != "", nil
}

// ApplyPatch applies the exact bytes and options approved by one private
// preview. Public Text, Target, Reverse, and ThreeWay edits are intentionally
// irrelevant; the private request and state digest are checked again while the
// worktree mutation lock is held.
func (s *gitSession) ApplyPatch(ctx context.Context, preview PatchPreview) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if preview.digest == "" || preview.repositoryRoot == "" || preview.repositoryState == "" ||
		(!preview.byteBacked && preview.sourcePath == "") || (preview.byteBacked && preview.sourcePath != "") {
		return fmt.Errorf("apply patch: a complete patch preview is required")
	}
	request, err := preview.approvedRequest()
	if err != nil {
		return fmt.Errorf("apply patch: %w", err)
	}
	if preview.repositoryRoot != s.repositoryIdentity() ||
		(!preview.byteBacked && preview.sourcePath != preview.Path) {
		return fmt.Errorf("apply patch: preview belongs to a different repository or patch path")
	}
	if !preview.Clean {
		diagnostic := strings.TrimSpace(preview.Diagnostic)
		if diagnostic == "" {
			diagnostic = "the patch is not applicable"
		}
		return fmt.Errorf("apply patch: %s", diagnostic)
	}

	// Serialize validation through mutation across every session for this
	// worktree, including Change Courier's independently opened destination.
	unlock := s.lockWorktreeMutation()
	defer unlock()

	var source patchSource
	if preview.byteBacked {
		source, err = s.newBytePatchSource(preview.patchBytes)
	} else {
		source, err = s.readPatchSource(preview.sourcePath)
	}
	if err != nil {
		return fmt.Errorf("apply patch: %w", err)
	}
	defer source.close()
	if source.digest != preview.digest {
		if preview.byteBacked {
			return fmt.Errorf("apply patch: patch bytes failed their integrity check")
		}
		return fmt.Errorf("apply patch: patch file changed since preview; preview it again")
	}
	if err := s.validateImportedPatch(preview, source, request); err != nil {
		return fmt.Errorf("apply patch: %w", err)
	}

	// Index-only stage/unstage historically needs no recovery: its working
	// tree is untouched. Combined application has no old wrapper semantics to
	// preserve, but uses the same checked command and CAS boundary.
	if request.Target == PatchIndex {
		// Staging or unstaging a selection changes only the index, so it is
		// recorded like staging a whole file and Ctrl+Z puts it back.
		kind, summary := OperationStage, "Stage selected changes"
		if request.Reverse {
			kind, summary = OperationUnstage, "Unstage selected changes"
		}
		return s.mutateIndexLocked(ctx, kind, summary, func() error {
			return s.applyCheckedPatch(source, request)
		})
	}
	if request.Target == PatchBoth && !request.Reverse {
		return s.applyCheckedPatch(source, request)
	}
	if request.Reverse {
		return s.applyDiscardedPatchPreview(ctx, preview, source, request)
	}

	if !safetyRecords() {
		return s.applyCheckedPatch(source, request)
	}

	record, err := s.beginOperation(OperationPatchApply, "Apply patch", UndoReversePatch, nil)
	if err != nil {
		return fmt.Errorf("apply patch: %w", err)
	}
	patchName := s.joinPath(s.journalDir(), record.ID+".patch")
	data, err := s.fileService().ReadFile(source.temporary)
	if err != nil {
		return fmt.Errorf("apply patch: save recovery patch: %w", err)
	}
	if err := s.fileService().WriteFileAtomic(patchName, data, 0o600); err != nil {
		return fmt.Errorf("apply patch: save recovery patch: %w", err)
	}
	if err := s.syncDirectory(s.journalDir()); err != nil {
		return fmt.Errorf("apply patch: save recovery patch: %w", err)
	}

	hasWork, err := s.repositoryHasWork()
	if err != nil {
		return fmt.Errorf("apply patch: %w", err)
	}
	var snapshot WorkSnapshot
	captured := false
	// The patch saved above is enough to take the import back; the workspace
	// snapshot is an extra the Safety Journal switch asks for.
	if hasWork && SafetyJournalEnabled() {
		snapshot, err = s.captureWorkSnapshot(ctx, RecoverySnapshotKind, "Before importing patch")
		if err != nil {
			return fmt.Errorf("apply patch: %w", err)
		}
		captured = true
		// Recovery construction runs several Git commands. Close the window
		// between the first check and mutation, and remove our just-created
		// ref if this final preflight fails.
		if err := s.validateImportedPatch(preview, source, request); err != nil {
			cleanupErr := s.DeleteWorkSnapshot(context.Background(), snapshot)
			if cleanupErr != nil {
				return fmt.Errorf("apply patch: %w (also could not remove unused recovery entry: %v)", err, cleanupErr)
			}
			return fmt.Errorf("apply patch: %w", err)
		}
	}

	if err := s.applyCheckedPatch(source, request); err != nil {
		return s.failJournalOperation(record, err)
	}
	if err := s.completeJournalOperation(record, nil); err != nil {
		return err
	}
	if captured {
		return s.pruneRecovery(ctx)
	}
	return nil
}

func (s *gitSession) applyCheckedPatch(source patchSource, request PatchRequest) error {
	args := append([]string{"git", "--no-optional-locks", "apply"}, request.args()...)
	args = append(args, source.temporary)
	output, err := s.cmd.New(args).RunWithOutput()
	if err != nil {
		return fmt.Errorf("apply patch: %w: %s", err, strings.TrimSpace(RedactSecrets(output)))
	}
	return nil
}

// discardedLinesFile is the single file a discard of selected lines rewrites,
// when saving a copy of that file is enough to undo it.
func (s *gitSession) discardedLinesFile(preview PatchPreview, request PatchRequest) (string, os.FileInfo, bool) {
	if request.Target != PatchWorktree || len(preview.Files) != 1 {
		return "", nil, false
	}
	file := preview.Files[0]
	if file.OldPath != "" && file.OldPath != file.Path || validateFileRecoveryPath(file.Path) != nil {
		return "", nil, false
	}
	name, err := s.worktreeFilePath(s.git.RepoPaths.WorktreePath(), file.Path)
	if err != nil {
		return "", nil, false
	}
	info, err := s.fileService().Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return "", nil, false
	}
	return name, info, true
}

// discardLines applies a reverse worktree patch to one file after saving a copy
// of that file alone, so the cost does not grow with the repository. Nothing is
// discarded unless the copy was saved.
func (s *gitSession) discardLines(ctx context.Context, preview PatchPreview, source patchSource, request PatchRequest, path string, info os.FileInfo) error {
	before, err := s.fileService().ReadFile(path)
	if err != nil {
		return fmt.Errorf("discard selected lines: read the file: %w", err)
	}
	summary := "Discard selected lines in " + preview.Files[0].Path
	if request.Summary != "" {
		summary = request.Summary
	}
	record, name, err := s.beginSmallRecord(OperationDiscardLines, summary, UndoRestoreFile)
	if err != nil {
		return fmt.Errorf("discard selected lines: %w", err)
	}
	record.FilePath, record.FileExisted, record.FileMode = path, true, uint32(info.Mode().Perm())
	if err := s.fileService().WriteFileAtomic(s.beforeFilePath(record.ID), before, 0o600); err != nil {
		s.discardSmallRecord(record)
		return fmt.Errorf("discard selected lines: save the file: %w", err)
	}
	if err := s.validateImportedPatch(preview, source, request); err != nil {
		s.discardSmallRecord(record)
		return fmt.Errorf("apply patch: %w", err)
	}
	actionErr := s.applyCheckedPatch(source, request)
	after, afterErr := s.fileService().ReadFile(path)
	if afterErr != nil && !os.IsNotExist(afterErr) {
		record.Status, record.UndoKind = OperationInterrupted, ""
		_ = s.writeOperationRecord(name, record)
		return errors.Join(actionErr, fmt.Errorf("discard selected lines: read the result: %w", afterErr))
	}
	changed := afterErr != nil || digestHex(after) != digestHex(before)
	if afterErr == nil {
		record.FileAfter = digestHex(after)
	}
	return s.finishSmallRecord(ctx, record, name, changed, actionErr)
}

// applyDiscardedPatchPreview keeps the previous hunk-discard behavior: one
// recovery snapshot before deleting work, again CAS/check after the slower
// capture, then a restore-work journal entry rather than an index reset.
func (s *gitSession) applyDiscardedPatchPreview(ctx context.Context, preview PatchPreview, source patchSource, request PatchRequest) error {
	if !safetyRecords() {
		return s.applyCheckedPatch(source, request)
	}
	if !SafetyJournalEnabled() {
		if path, info, ok := s.discardedLinesFile(preview, request); ok {
			return s.discardLines(ctx, preview, source, request, path, info)
		}
	}
	snapshot, err := s.captureWorkSnapshot(ctx, RecoverySnapshotKind, "Discard patch changes")
	if err != nil {
		return err
	}
	if err := s.validateImportedPatch(preview, source, request); err != nil {
		if cleanupErr := s.DeleteWorkSnapshot(context.Background(), snapshot); cleanupErr != nil {
			return fmt.Errorf("apply patch: %w (also could not remove unused recovery entry: %v)", err, cleanupErr)
		}
		return fmt.Errorf("apply patch: %w", err)
	}
	record, err := s.beginOperation(OperationDiscard, "Discard patch changes", UndoRestoreWork, &snapshot)
	if err != nil {
		return err
	}
	if err := s.applyCheckedPatch(source, request); err != nil {
		return s.failJournalOperation(record, err)
	}
	if err := s.completeJournalOperation(record, nil); err != nil {
		return err
	}
	return s.pruneRecovery(ctx)
}
