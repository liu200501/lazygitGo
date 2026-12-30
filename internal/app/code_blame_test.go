package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type codeBlameTestSession struct {
	fakeSession
	lines           []repository.BlameLine
	commits         []repository.Commit
	blameStarted    chan struct{}
	blameRelease    chan struct{}
	revisions       map[string]repository.RevisionBlame
	revisionStarted chan struct{}
	revisionRelease chan struct{}
	revisionError   error
	searchStarted   chan struct{}
	searchRelease   chan struct{}
	message         *repository.CommitMessage
	messageError    error
	files           []repository.CommitFile
	filesError      error
	filesStarted    chan struct{}
	filesRelease    chan struct{}
}

func (s *codeBlameTestSession) CommitMessage(ctx context.Context, commit repository.Commit) (repository.CommitMessage, error) {
	if s.messageError != nil {
		return repository.CommitMessage{}, s.messageError
	}
	if s.message != nil {
		return *s.message, nil
	}
	return s.fakeSession.CommitMessage(ctx, commit)
}

func (s *codeBlameTestSession) CommitFiles(ctx context.Context, commit repository.Commit) ([]repository.CommitFile, error) {
	if s.filesStarted != nil {
		close(s.filesStarted)
	}
	if s.filesRelease != nil {
		<-s.filesRelease
	}
	if s.filesError != nil {
		return nil, s.filesError
	}
	if s.files != nil {
		return append([]repository.CommitFile(nil), s.files...), nil
	}
	return s.fakeSession.CommitFiles(ctx, commit)
}

func (s *codeBlameTestSession) BlameWorkingTreeFile(_ context.Context, path string) ([]repository.BlameLine, error) {
	s.calls.record("code-blame-read:" + path)
	if s.blameStarted != nil {
		close(s.blameStarted)
	}
	if s.blameRelease != nil {
		<-s.blameRelease
	}
	return append([]repository.BlameLine(nil), s.lines...), nil
}

func (s *codeBlameTestSession) BlameFileRevision(ctx context.Context, revision, path string) (repository.RevisionBlame, error) {
	s.calls.record("code-blame-revision:" + revision + ":" + path)
	if s.revisionStarted != nil {
		close(s.revisionStarted)
	}
	if s.revisionRelease != nil {
		select {
		case <-s.revisionRelease:
		case <-ctx.Done():
			return repository.RevisionBlame{}, ctx.Err()
		}
	}
	if s.revisionError != nil {
		return repository.RevisionBlame{}, s.revisionError
	}
	if revisionBlame, ok := s.revisions[revision+"\x00"+path]; ok {
		revisionBlame.Lines = append([]repository.BlameLine(nil), revisionBlame.Lines...)
		return revisionBlame, nil
	}
	return repository.RevisionBlame{}, fmt.Errorf("historical blame fixture missing for %s:%s", revision, path)
}

func (s *codeBlameTestSession) SearchCommits(_ context.Context, filter repository.CommitFilter) ([]repository.Commit, error) {
	s.calls.record("code-blame-commit:" + filter.Query)
	if s.searchStarted != nil {
		close(s.searchStarted)
	}
	if s.searchRelease != nil {
		<-s.searchRelease
	}
	if filter.Query != "" {
		for _, commit := range s.commits {
			if commit.Hash == filter.Query {
				return []repository.Commit{commit}, nil
			}
		}
		return nil, nil
	}
	return append([]repository.Commit(nil), s.commits...), nil
}

type codeBlameHistoryTestSession struct {
	*codeBlameTestSession
	files []repository.CommitFile
	diff  repository.Diff
}

func (s *codeBlameHistoryTestSession) CommitFiles(_ context.Context, commit repository.Commit) ([]repository.CommitFile, error) {
	s.calls.record("code-blame-history-files:" + commit.Hash)
	return append([]repository.CommitFile(nil), s.files...), nil
}

func (s *codeBlameHistoryTestSession) CommitFileDiff(_ context.Context, _ repository.Commit, file repository.CommitFile, _ repository.DiffOptions) (repository.Diff, error) {
	s.calls.record("code-blame-history-diff:" + file.Path)
	return s.diff, nil
}

func openCodeBlameDocument(t *testing.T, session *codeBlameTestSession) (*harness, *codeDocument) {
	t.Helper()
	return openCodeBlameTextDocument(t, session, "first\nsecond\n")
}

func openCodeBlameTextDocument(t *testing.T, session *codeBlameTestSession, content string) (*harness, *codeDocument) {
	t.Helper()
	stubCodeWorkspace(t, map[string]string{"notes.txt": content})
	h, calls := menuTestAppWithCalls(t)
	openCodePageForTest(t, h, 1)
	h.app.openCodeFile("notes.txt", 0)
	document := waitForCodeDocument(t, h, "notes.txt")
	session.fakeSession = fakeSession{calls: calls}
	h.app.session = session
	h.app.requestCodeBlame(document)
	return h, document
}

func TestCodeBlameAnnotationsOpenCommitAndJumpToHistory(t *testing.T) {
	hash := strings.Repeat("a", 40)
	uncommitted := strings.Repeat("0", 40)
	session := &codeBlameTestSession{
		lines: []repository.BlameLine{
			{Hash: hash, Author: "Ada Lovelace", Date: "2026-01-02", UnixTimestamp: timeNow() - 60*86400, Subject: "Explain the blame model", Current: true, Text: "first"},
			{Hash: uncommitted, Author: "Not Committed Yet", Date: "2026-11-10", Text: "second"},
		},
		commits: []repository.Commit{{
			Hash: hash, ShortHash: "aaaaaaa", Subject: "Explain the blame model",
			AuthorName: "Ada Lovelace", AuthorEmail: "ada@example.com", UnixTimestamp: 1767312000,
		}},
	}
	h, document := openCodeBlameDocument(t, session)
	if !h.tester.HasText("Git Blame") {
		t.Fatal("the editor title bar has no Git Blame control")
	}
	if !document.blameEnabled {
		t.Fatal("Git Blame is not enabled for a newly opened editable document")
	}
	h.waitFor(t, "working-tree blame", func() bool { return document.blameLoaded })
	if document.state.HoverDelay != codeBlameHoverDelay {
		t.Fatalf("blame hover delay = %v", document.state.HoverDelay)
	}
	if len(document.blameInlays) != 1 || !strings.Contains(document.blameInlays[0].Text, "You, 2 months ago • Explain the blame model") {
		t.Fatalf("active-line blame annotation = %#v (active %d caret %+v lines %#v versions %d/%d modified %v)", document.blameInlays, document.blameActiveLine, document.state.CursorPos(), document.blameLines, document.blameVersion, document.state.Buffer.Version(), document.state.Buffer.Modified())
	}
	if !document.blameInlays[0].Trailing {
		t.Fatal("blame annotation must keep the caret and line-end selection before its decoration")
	}
	if document.blameInlays[0].Ellipsis != "…" {
		t.Fatal("blame annotation must ellipsize instead of wrapping onto another line")
	}
	if calls := session.calls.all(); !session.calls.has("code-blame-read:notes.txt") {
		t.Fatalf("working-tree blame was not requested for notes.txt: %v", calls)
	}
	document.state.GoTo(editor.Pos{Line: 1})
	h.app.syncCodeBlameActiveLine(document)
	if len(document.blameInlays) != 1 || document.blameActiveLine != 1 ||
		!strings.Contains(document.blameInlays[0].Text, "Uncommitted changes") {
		t.Fatalf("blame did not follow the active line: %#v", document.blameInlays)
	}
	document.state.GoTo(editor.Pos{Line: 0})
	h.app.syncCodeBlameActiveLine(document)

	snapshot := document.state.Buffer.Snapshot()
	document.state.OnHover(editor.HoverRequest{Offset: snapshot.LineEnd(0), Version: snapshot.Version()})
	h.waitFor(t, "commit details", func() bool {
		return h.app.codeBlameHover.open && !h.app.codeBlameHover.loading
	})
	h.refresh()
	if h.app.codeBlameHover.path != "notes.txt" || h.app.codeBlameHover.line != 1 ||
		h.app.codeBlameHover.commit.Hash != hash {
		t.Fatalf("blame commit dialog = %#v", h.app.codeBlameHover)
	}
	if !h.tester.HasText("Explain the blame model") || !h.tester.HasText("Ada Lovelace") {
		t.Fatalf("commit details are incomplete: %q", h.texts())
	}

	h.app.session = &codeBlameHistoryTestSession{
		codeBlameTestSession: session,
		files:                []repository.CommitFile{{Path: "other.txt", Status: "M"}, {Path: "notes.txt", Status: "M"}},
		diff:                 repository.Diff{OldText: "old first\nold second\n", NewText: "first\nsecond\n", Kind: "Commit"},
	}
	if err := h.tester.Click("Open in History"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the blamed commit in History", func() bool {
		return h.app.workspaceTab == sectionHistory && h.app.selectedCommit == 0 &&
			len(h.app.historyFilter.matches) == 1 && !h.app.historyFilter.loading &&
			h.app.commitDiffState != nil && !h.app.commitDiffLoading
	})
	if h.app.codeBlameHover.open || h.app.historyFilter.applied.Query != hash ||
		h.app.historyFilter.applied.Branch != "" || h.app.historyFilter.matches[0].Hash != hash {
		t.Fatalf("History did not select exact blame commit: dialog=%#v query=%#v commits=%#v",
			h.app.codeBlameHover, h.app.historyFilter.applied, h.app.historyFilter.matches)
	}
	// BlameLine coordinates added later may be absent in older/incomplete
	// data; the hover's current path and one-based line are the fallback.
	if h.app.selectedCommitFile != 1 || h.app.commitDiffPath != "notes.txt" || h.app.commitDiffState.ScrollY() != 0 {
		t.Fatalf("History fallback opened file %d %q at scroll %v, want notes.txt line 1",
			h.app.selectedCommitFile, h.app.commitDiffPath, h.app.commitDiffState.ScrollY())
	}
}

func TestCodeBlameHistoryScrollsBlamedFileIntoView(t *testing.T) {
	hash := strings.Repeat("e", 40)
	session := &codeBlameTestSession{
		lines: []repository.BlameLine{{Hash: hash, Text: "first"}},
		commits: []repository.Commit{{
			Hash: hash, ShortHash: "eeeeeee", Subject: "A commit with many files",
		}},
	}
	h, document := openCodeBlameDocument(t, session)
	// The file list shares its height with the diff only in the top/bottom
	// layout; this test asserts against the height the divider stores.
	h.app.commitDetailsLayout = commitDetailsTopBottom
	h.waitFor(t, "working-tree blame", func() bool { return document.blameLoaded })
	snapshot := document.state.Buffer.Snapshot()
	document.state.OnHover(editor.HoverRequest{Offset: snapshot.LineEnd(0), Version: snapshot.Version()})
	h.waitFor(t, "commit details", func() bool {
		return h.app.codeBlameHover.open && !h.app.codeBlameHover.loading
	})

	files := make([]repository.CommitFile, 4)
	for index := range files {
		files[index] = repository.CommitFile{Path: fmt.Sprintf("file-%02d.txt", index), Status: "M"}
	}
	const targetSource = 4
	files = append(files, repository.CommitFile{Path: "notes.txt", Status: "M"})
	h.app.session = &codeBlameHistoryTestSession{
		codeBlameTestSession: session,
		files:                files,
		diff:                 repository.Diff{NewText: "first\nsecond\n", Kind: "Commit"},
	}
	if err := h.tester.Click("Open in History"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the blamed file in a long commit file list", func() bool {
		return h.app.workspaceTab == sectionHistory && h.app.selectedCommitFile == targetSource &&
			h.app.selectedCommitFileRow >= 0 && h.app.commitDiffState != nil && !h.app.commitDiffLoading
	})
	first, last := h.app.commitFileList.Visible()
	if selected := h.app.selectedCommitFileRow; selected < first || selected > last {
		t.Fatalf("selected file row %d is outside the visible rows %d-%d", selected, first, last)
	}
	row, ok := h.tester.Find("notes.txt")
	if !ok {
		t.Fatal("the selected file was not rendered in the visible list")
	}
	header, ok := h.tester.Find("Commit files")
	if !ok {
		t.Fatal("the commit file list header is missing")
	}
	if row.Y < header.Y || row.Y+row.H > header.Y+h.app.commitFilesHeight {
		t.Fatalf("selected file bounds %v are outside the commit file pane ending at %v", row, header.Y+h.app.commitFilesHeight)
	}

	// Reveal the choice when it changes, without pulling the list back after
	// the user deliberately scrolls to another part of it.
	h.app.commitFileList.ScrollIntoView(0)
	h.refresh()
	if first, _ := h.app.commitFileList.Visible(); first != 0 {
		t.Fatalf("a later frame overrode manual scrolling: visible rows start at %d, want 0", first)
	}
}

func TestCodeBlameHistoryOpensBlamedFileAtCommitLine(t *testing.T) {
	hash := strings.Repeat("f", 40)
	var content, oldContent strings.Builder
	blame := make([]repository.BlameLine, 40)
	for index := range blame {
		line := index + 1
		fmt.Fprintf(&content, "line %d\n", line)
		fmt.Fprintf(&oldContent, "old line %d\n", line)
		blame[index] = repository.BlameLine{
			Hash: hash, CommitPath: "dir/notes.txt", CommitLine: line + 3,
			Author: "Ada", Text: fmt.Sprintf("line %d", line),
		}
	}
	session := &codeBlameTestSession{
		lines: blame,
		commits: []repository.Commit{{
			Hash: hash, ShortHash: "fffffff", Subject: "Track the blamed line",
			AuthorName: "Ada", AuthorEmail: "ada@example.com",
		}},
	}
	h, document := openCodeBlameTextDocument(t, session, content.String())
	h.waitFor(t, "blame for the source file", func() bool { return document.blameLoaded })
	history := &codeBlameHistoryTestSession{
		codeBlameTestSession: session,
		files:                []repository.CommitFile{{Path: "other.txt", Status: "M"}, {Path: "dir/notes.txt", Status: "M"}},
		diff: repository.Diff{
			OldText: "history 1\nhistory 2\nhistory 3\n" + oldContent.String(),
			NewText: "history 1\nhistory 2\nhistory 3\n" + content.String(),
			Kind:    "Commit",
		},
	}
	h.app.session = history
	h.app.fileTreeCollapsed[fileTreeCollapseKey(fileTreeCommitScope, "dir")] = true

	document.state.GoTo(editor.Pos{Line: 11})
	h.app.syncCodeBlameActiveLine(document)
	snapshot := document.state.Buffer.Snapshot()
	document.state.OnHover(editor.HoverRequest{Offset: snapshot.LineEnd(11), Version: snapshot.Version()})
	h.waitFor(t, "the blamed line's commit details", func() bool {
		return h.app.codeBlameHover.open && !h.app.codeBlameHover.loading
	})
	if h.app.codeBlameHover.line != 12 {
		t.Fatalf("hover line = %d, want 12", h.app.codeBlameHover.line)
	}
	if err := h.tester.Click("Open in History"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the blamed file's diff", func() bool {
		return h.app.workspaceTab == sectionHistory && h.app.commitDiffState != nil && !h.app.commitDiffLoading
	})
	if h.app.selectedCommitFile != 1 || h.app.commitDiffPath != "dir/notes.txt" || h.app.historyFilter.matches[0].Hash != hash {
		t.Fatalf("History opened file %d %q for %v, want the pre-rename dir/notes.txt at %s",
			h.app.selectedCommitFile, h.app.commitDiffPath, h.app.historyFilter.matches, hash)
	}
	if h.app.fileTreeCollapsed[fileTreeCollapseKey(fileTreeCommitScope, "dir")] {
		t.Fatal("History left the blamed file's parent directory folded")
	}
	state := h.app.commitDiffState
	if got, want := state.ScrollY(), state.LineTop(editor.DiffNew, 14); got != want {
		t.Fatalf("diff scroll = %v, blamed commit line 15 top = %v, height = %v, viewport = %v; target=%#v", got, want,
			state.LineTop(editor.DiffNew, state.New.LineCount()), state.ViewportHeight(), h.app.historyDiffTarget)
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "code-blame-history-commit-line", h.tester)
	}
}

func TestCodeBlameUncommittedDialogHasNoHistoryAction(t *testing.T) {
	uncommitted := strings.Repeat("0", 40)
	session := &codeBlameTestSession{lines: []repository.BlameLine{
		{Hash: uncommitted, Author: "Not Committed Yet", Text: "first"},
		{Hash: uncommitted, Author: "Not Committed Yet", Text: "second"},
	}}
	h, document := openCodeBlameDocument(t, session)
	h.waitFor(t, "uncommitted blame", func() bool { return document.blameLoaded })
	snapshot := document.state.Buffer.Snapshot()
	document.state.OnHover(editor.HoverRequest{Offset: snapshot.LineEnd(0), Version: snapshot.Version()})
	h.refresh()
	if !h.app.codeBlameHover.open || h.app.codeBlameHover.loading {
		t.Fatalf("uncommitted dialog = %#v", h.app.codeBlameHover)
	}
	if h.tester.HasText("Open in History") {
		t.Fatalf("an uncommitted line has no History to open, yet the card offers it: %q", h.texts())
	}
	if session.calls.has("code-blame-commit:" + uncommitted) {
		t.Fatal("uncommitted blame attempted to load a zero commit hash")
	}
}

func TestCodeBlameRefreshesAfterSameBranchRepositoryMutation(t *testing.T) {
	hash := strings.Repeat("b", 40)
	session := &codeBlameTestSession{lines: []repository.BlameLine{
		{Hash: hash, Author: "Ada", Text: "first"},
		{Hash: hash, Author: "Ada", Text: "second"},
	}}
	h, document := openCodeBlameDocument(t, session)
	h.waitFor(t, "blame before mutation", func() bool { return document.blameLoaded })
	h.app.codeBlameHover.open = true
	h.app.codeBlameHover.path = document.path
	h.app.codeBlameHover.blame = session.lines[0]
	h.app.beginRepositoryActionMessage("", "", func(context.Context, repository.Session) error { return nil }, nil)
	if h.app.codeBlameHover.open || document.blameLoaded || len(document.blameInlays) != 0 {
		t.Fatal("same-branch mutation retained stale blame while Git was running")
	}
	h.waitFor(t, "blame after mutation", func() bool {
		return !h.app.actionBusy && h.app.workspaceTab == sectionCode && document.blameLoaded
	})
}

func TestCodeBlameGutterUsesAbsoluteAuthorDate(t *testing.T) {
	date, text := formatCodeBlameGutter(repository.BlameLine{
		Hash: strings.Repeat("a", 40), Author: "Ada", Subject: "A change",
		Date: "2020-03-05", UnixTimestamp: 1,
	})
	if date != "Mar 5,2020" || text != "Ada • A change" {
		t.Fatalf("blame gutter = %q %q, want Mar 5,2020 Ada • A change", date, text)
	}
}

func TestCodeBlameFullGutterGroupsRangesAndKeepsActiveLine(t *testing.T) {
	firstHash := strings.Repeat("a", 40)
	secondHash := strings.Repeat("b", 40)
	session := &codeBlameTestSession{
		lines: []repository.BlameLine{
			{Hash: firstHash, Author: "Ada", Subject: "First change", Date: "2026-01-02", Text: "one"},
			{Hash: firstHash, Author: "Ada", Subject: "First change", Date: "2026-01-02", Text: "two"},
			{Hash: secondHash, Author: "Grace", Subject: "Second change", Date: "2026-02-03", Text: "three", PreviousHash: firstHash, PreviousPath: "notes.txt"},
			{Hash: secondHash, Author: "Grace", Subject: "Second change", Date: "2026-02-03", Text: "four", PreviousHash: firstHash, PreviousPath: "notes.txt"},
		},
		commits: []repository.Commit{
			{Hash: firstHash, ShortHash: "aaaaaaa", Subject: "First change", AuthorName: "Ada"},
			{Hash: secondHash, ShortHash: "bbbbbbb", Subject: "Second change", AuthorName: "Grace"},
		},
	}
	h, document := openCodeBlameTextDocument(t, session, "one\ntwo\nthree\nfour\n")
	h.waitFor(t, "selected-line blame before the full gutter", func() bool { return document.blameLoaded })
	if document.blameFull || len(document.blameInlays) != 1 || len(document.state.LineAnnotations()) != 0 {
		t.Fatalf("default blame mode = full %v inlays %#v annotations %#v", document.blameFull, document.blameInlays, document.state.LineAnnotations())
	}

	h.clickAndSettle(t, "Git Blame")
	annotations := document.state.LineAnnotations()
	if !document.blameFull || len(annotations) != 2 || len(document.blameGutterOffsets) != 2 {
		t.Fatalf("full gutter annotations = %#v offsets = %#v", annotations, document.blameGutterOffsets)
	}
	if annotations[0].Line != 0 || annotations[0].LastLine != 1 ||
		annotations[0].Date != "Jan 2,2026" || annotations[0].Text != "Ada • First change" ||
		annotations[1].Line != 2 || annotations[1].LastLine != 3 ||
		annotations[1].Date != "Feb 3,2026" || annotations[1].Text != "Grace • Second change" {
		t.Fatalf("blame ranges were not grouped by commit: %#v", annotations)
	}
	if annotations[0].Border == (style.Color{}) || annotations[1].Border == (style.Color{}) ||
		annotations[0].Border == annotations[1].Border {
		t.Fatalf("neighbouring blame ranges need their own border colors: %#v", annotations)
	}
	if annotations[0].DetailsClick == nil || annotations[1].DetailsClick == nil ||
		annotations[0].Click != nil || annotations[1].Click != nil {
		t.Fatalf("range starts should open details from a button, not a summary click: %#v", annotations)
	}
	if annotations[0].Avatar == nil || annotations[0].Avatar.Initial != "A" ||
		annotations[1].Avatar == nil || annotations[1].Avatar.Initial != "G" ||
		annotations[0].Avatar.Bitmap == nil || annotations[1].Avatar.Bitmap == nil {
		t.Fatalf("range authors have no avatar or fallback: %#v", annotations)
	}
	if len(document.blameInlays) != 1 {
		t.Fatal("the full gutter removed the selected-line blame")
	}
	document.state.OnLineAnnotationResize(285)
	if document.blameGutterWidth != 285 || document.state.LineAnnotationWidth != 285 {
		t.Fatalf("resized width was not retained by the document: %v / %v",
			document.blameGutterWidth, document.state.LineAnnotationWidth)
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "code-blame-full-gutter", h.tester)
	}

	annotations[1].DetailsClick()
	h.waitFor(t, "the full-gutter commit details", func() bool {
		return h.app.codeBlameHover.open && !h.app.codeBlameHover.loading
	})
	if h.app.codeBlameHover.line != 3 || h.app.codeBlameHover.blame.Hash != secondHash ||
		h.app.codeBlameHover.commit.Hash != secondHash {
		t.Fatalf("full-gutter click opened the wrong commit: %#v", h.app.codeBlameHover)
	}
	h.app.closeCodeBlameDetails()

	document.state.GoTo(editor.Pos{Line: 3})
	h.app.syncCodeBlameActiveLine(document)
	if document.blameActiveLine != 3 || len(document.blameInlays) != 1 ||
		!strings.Contains(document.blameInlays[0].Text, "Second change") || len(document.state.LineAnnotations()) != 2 {
		t.Fatalf("moving the selection disturbed full or selected-line blame: active=%d inlays=%#v annotations=%#v",
			document.blameActiveLine, document.blameInlays, document.state.LineAnnotations())
	}

	h.clickAndSettle(t, "Git Blame")
	if document.blameFull || !document.blameEnabled || !document.blameLoaded ||
		len(document.blameInlays) != 1 || len(document.state.LineAnnotations()) != 0 {
		t.Fatalf("hiding the full gutter did not preserve selected-line blame: full=%v enabled=%v loaded=%v inlays=%#v annotations=%#v",
			document.blameFull, document.blameEnabled, document.blameLoaded, document.blameInlays, document.state.LineAnnotations())
	}
}

func TestCodeBlameFullModeOffRestoresFinalCode(t *testing.T) {
	workingHash, initialHash := strings.Repeat("c", 40), strings.Repeat("a", 40)
	session := &codeBlameTestSession{
		lines: []repository.BlameLine{{
			Hash: workingHash, Author: "Current Author", Subject: "Current change", Text: "final",
			PreviousHash: initialHash, PreviousPath: "old.txt",
		}},
		revisions: map[string]repository.RevisionBlame{
			initialHash + "\x00old.txt": {
				Content: "original\n",
				Lines: []repository.BlameLine{{
					Hash: initialHash, Author: "Initial Author", Subject: "Initial change", Text: "original",
				}},
			},
		},
	}
	h, document := openCodeBlameTextDocument(t, session, "final\n")
	h.waitFor(t, "working blame before its historical snapshot", func() bool { return document.blameLoaded })
	h.clickAndSettle(t, "Git Blame")
	annotations := document.state.LineAnnotations()
	if len(annotations) != 1 || annotations[0].ActionClick == nil {
		t.Fatalf("working blame has no historical action: %#v", annotations)
	}
	annotations[0].ActionClick()
	h.waitFor(t, "the historical code", func() bool { return document.blameRevision == initialHash })
	if document.state.Buffer.String() != "original\n" || !document.state.ReadOnly {
		t.Fatalf("expected a read-only historical buffer, got %q read-only %v",
			document.state.Buffer.String(), document.state.ReadOnly)
	}

	h.clickAndSettle(t, "Git Blame")
	h.waitFor(t, "final-code blame after closing the full gutter", func() bool {
		return !document.blameFull && document.blameRevision == "" && document.blameLoaded
	})
	if document.state.Buffer.String() != "final\n" || document.state.ReadOnly || len(document.blameNewer) != 0 {
		t.Fatalf("closing full mode did not restore final code: %q read-only %v history %d",
			document.state.Buffer.String(), document.state.ReadOnly, len(document.blameNewer))
	}
	if len(document.state.LineAnnotations()) != 0 || len(document.blameInlays) != 1 ||
		!strings.Contains(document.blameInlays[0].Text, "Current change") {
		t.Fatalf("final code does not retain selected-line blame: %q inlays %#v annotations %#v",
			document.state.Buffer.String(), document.blameInlays, document.state.LineAnnotations())
	}
}

func TestCodeBlameNavigatesPreviousRevisionsAndBack(t *testing.T) {
	workingHash := strings.Repeat("c", 40)
	middleHash := strings.Repeat("b", 40)
	initialHash := strings.Repeat("a", 40)
	session := &codeBlameTestSession{
		lines: []repository.BlameLine{
			{Hash: workingHash, Author: "Current Author", Subject: "Current change", Text: "current", PreviousHash: middleHash, PreviousPath: "middle.txt"},
			{Hash: workingHash, Author: "Current Author", Subject: "Current change", Text: "second", PreviousHash: middleHash, PreviousPath: "middle.txt"},
		},
		revisions: map[string]repository.RevisionBlame{
			middleHash + "\x00middle.txt": {
				Content: "middle\n",
				Lines:   []repository.BlameLine{{Hash: middleHash, Author: "Middle Author", Subject: "Middle change", Text: "middle", PreviousHash: initialHash, PreviousPath: "old.txt"}},
			},
			initialHash + "\x00old.txt": {
				Content: "original\n",
				Lines:   []repository.BlameLine{{Hash: initialHash, Author: "Initial Author", Subject: "Initial change", Text: "original"}},
			},
		},
	}
	h, document := openCodeBlameTextDocument(t, session, "current\nsecond\n")
	h.waitFor(t, "working-tree blame before history navigation", func() bool { return document.blameLoaded })
	h.clickAndSettle(t, "Git Blame")
	annotations := document.state.LineAnnotations()
	if len(annotations) != 1 || annotations[0].ActionClick == nil {
		t.Fatalf("working blame has no previous-version action: %#v", annotations)
	}

	annotations[0].ActionClick()
	h.waitFor(t, "the middle revision", func() bool { return document.blameRevision == middleHash })
	if got := document.state.Buffer.String(); got != "middle\n" || !document.state.ReadOnly || currentCodeBlamePath(document) != "middle.txt" {
		t.Fatalf("middle snapshot = %q read-only %v path %q", got, document.state.ReadOnly, currentCodeBlamePath(document))
	}
	if len(document.blameInlays) != 1 || !strings.Contains(document.blameInlays[0].Text, "Middle change") {
		t.Fatalf("middle selected-line blame = %#v", document.blameInlays)
	}
	annotations = document.state.LineAnnotations()
	if len(annotations) != 1 || annotations[0].ActionClick == nil || !session.calls.has("code-blame-revision:"+middleHash+":middle.txt") {
		t.Fatalf("middle revision cannot continue backwards: %#v calls %v", annotations, session.calls.all())
	}

	annotations[0].ActionClick()
	h.waitFor(t, "the initial file addition", func() bool { return document.blameRevision == initialHash })
	annotations = document.state.LineAnnotations()
	if got := document.state.Buffer.String(); got != "original\n" || currentCodeBlamePath(document) != "old.txt" {
		t.Fatalf("initial snapshot = %q path %q", got, currentCodeBlamePath(document))
	}
	if !session.calls.has("code-blame-revision:" + initialHash + ":old.txt") {
		t.Fatalf("initial revision did not follow the rename: %v", session.calls.all())
	}
	if len(annotations) != 1 || annotations[0].ActionClick != nil {
		t.Fatalf("initial file addition still offers an older version: %#v", annotations)
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		h.refresh()
		saveScreenshot(t, dir, "code-blame-history-initial", h.tester)
	}

	h.clickAndSettle(t, "Newer blame")
	if document.blameRevision != middleHash || document.state.Buffer.String() != "middle\n" {
		t.Fatalf("newer blame did not restore the middle snapshot: revision %q text %q", document.blameRevision, document.state.Buffer.String())
	}
	h.clickAndSettle(t, "Newer blame")
	if document.blameRevision != "" || document.state.Buffer.String() != "current\nsecond\n" || document.state.ReadOnly || len(document.blameNewer) != 0 {
		t.Fatalf("return to working tree = revision %q text %q read-only %v stack %d",
			document.blameRevision, document.state.Buffer.String(), document.state.ReadOnly, len(document.blameNewer))
	}
	if len(document.blameInlays) != 1 || !strings.Contains(document.blameInlays[0].Text, "Current change") {
		t.Fatalf("working selected-line blame was not restored: %#v", document.blameInlays)
	}
}

func TestCodeBlameRejectsLatePreviousRevisionAfterCancel(t *testing.T) {
	workingHash, initialHash := strings.Repeat("c", 40), strings.Repeat("a", 40)
	started, release := make(chan struct{}), make(chan struct{})
	session := &codeBlameTestSession{
		lines: []repository.BlameLine{{Hash: workingHash, Author: "Current", Subject: "Current change", Text: "current", PreviousHash: initialHash, PreviousPath: "notes.txt"}},
		revisions: map[string]repository.RevisionBlame{
			initialHash + "\x00notes.txt": {
				Content: "original\n",
				Lines:   []repository.BlameLine{{Hash: initialHash, Author: "Initial", Text: "original"}},
			},
		},
		revisionStarted: started,
		revisionRelease: release,
	}
	h, document := openCodeBlameTextDocument(t, session, "current\n")
	h.waitFor(t, "working blame before cancellation", func() bool { return document.blameLoaded })
	h.clickAndSettle(t, "Git Blame")
	document.state.LineAnnotations()[0].ActionClick()
	<-started
	h.app.openNewerCodeBlame(document)
	close(release)
	h.settle(t)
	if document.blameRevision != "" || document.state.Buffer.String() != "current\n" || document.state.ReadOnly ||
		document.blameNavigationLoading || len(document.blameNewer) != 0 {
		t.Fatalf("late revision replaced the canceled working view: %#v", document)
	}
}

func TestCodeBlamePreviousRevisionFailureKeepsCurrentSnapshot(t *testing.T) {
	workingHash, initialHash := strings.Repeat("c", 40), strings.Repeat("a", 40)
	session := &codeBlameTestSession{
		lines:         []repository.BlameLine{{Hash: workingHash, Author: "Current", Subject: "Current change", Text: "current", PreviousHash: initialHash, PreviousPath: "old.txt"}},
		revisionError: errors.New("history unavailable"),
	}
	h, document := openCodeBlameTextDocument(t, session, "current\n")
	h.waitFor(t, "working blame before failed navigation", func() bool { return document.blameLoaded })
	h.clickAndSettle(t, "Git Blame")
	document.state.LineAnnotations()[0].ActionClick()
	h.waitFor(t, "failed previous version", func() bool { return document.blameNavigationError != "" })
	if document.blameRevision != "" || document.state.Buffer.String() != "current\n" || document.state.ReadOnly ||
		document.blameNavigationLoading || len(document.blameNewer) != 0 {
		t.Fatalf("failed navigation discarded the current snapshot: revision %q text %q", document.blameRevision, document.state.Buffer.String())
	}
	if document.state.LineAnnotations()[0].ActionClick == nil {
		t.Fatal("failed navigation did not restore the previous-version action")
	}
}

func TestCodeBlameRejectsLateLoadAfterDisable(t *testing.T) {
	hash := strings.Repeat("b", 40)
	started, release := make(chan struct{}), make(chan struct{})
	session := &codeBlameTestSession{
		lines:        []repository.BlameLine{{Hash: hash, Author: "Ada", Date: "2026-01-02", Text: "first"}},
		blameStarted: started,
		blameRelease: release,
	}
	h, document := openCodeBlameDocument(t, session)
	<-started
	// Simulate disabling blame at the document boundary. The toolbar's
	// full-file toggle intentionally no longer performs this disabling.
	document.blameEnabled = false
	document.state.HoverDelay = 0
	invalidateCodeBlame(document)
	close(release)
	h.settle(t)
	if document.blameEnabled || document.blameLoaded || document.blameLoading || len(document.blameInlays) != 0 {
		t.Fatalf("disabled document accepted late blame: %#v", document)
	}
	if document.state.HoverDelay != 0 {
		t.Fatalf("disabled blame retained hover delay %v", document.state.HoverDelay)
	}
}

func TestCodeBlameInvalidatesAfterEditAndPreservesOtherHover(t *testing.T) {
	hash := strings.Repeat("c", 40)
	document := &codeDocument{
		path:  "notes.txt",
		state: &editor.State{Buffer: editor.NewBuffer("first\n"), LineNumbers: editor.LineNumbersOn},
	}
	snapshot := document.state.Buffer.Snapshot()
	document.blameEnabled = true
	document.blameLoaded = true
	document.blameVersion = snapshot.Version()
	document.blameLines = []repository.BlameLine{{Hash: hash, Author: "Ada", Text: "first"}}
	document.blameOffsets = map[int]int{snapshot.LineEnd(0): 0}
	document.blameInlays = []editor.Inlay{{Offset: snapshot.LineEnd(0), Text: "Ada"}}
	document.state.SetInlays(document.blameInlays)

	a := &app{}
	a.code.documents = map[string]*codeDocument{document.path: document}
	called := 0
	document.state.OnHover = func(editor.HoverRequest) { called++ }
	a.configureCodeBlame(document)
	request := editor.HoverRequest{Offset: snapshot.LineEnd(0), Version: snapshot.Version() + 1}
	document.state.OnHover(request)
	if called != 1 {
		t.Fatal("stale blame did not preserve the previous hover handler")
	}

	document.state.Insert("edited\n")
	a.syncCodeBlame(document)
	if document.blameLoaded || len(document.blameInlays) != 0 || len(document.blameOffsets) != 0 {
		t.Fatal("edited document retained stale blame annotations")
	}
	document.state.OnHover(editor.HoverRequest{Offset: snapshot.LineEnd(0), Version: snapshot.Version()})
	if called != 2 {
		t.Fatal("invalidated blame did not fall through to the previous hover handler")
	}
}

func TestCodeBlameRejectsLateCommitDetailsAfterEdit(t *testing.T) {
	hash := strings.Repeat("d", 40)
	started, release := make(chan struct{}), make(chan struct{})
	session := &codeBlameTestSession{
		lines:         []repository.BlameLine{{Hash: hash, Author: "Ada", Text: "first"}},
		commits:       []repository.Commit{{Hash: hash, ShortHash: "ddddddd", Subject: "Late details"}},
		searchStarted: started,
		searchRelease: release,
	}
	h, document := openCodeBlameDocument(t, session)
	document.blameEnabled = true
	document.blameLoaded = true
	document.blameVersion = document.state.Buffer.Version()
	document.blameLines = append([]repository.BlameLine(nil), session.lines...)
	h.app.openCodeBlameDetails(document, 0)
	<-started
	document.state.Insert("newer\n")
	h.app.syncCodeBlame(document)
	if h.app.codeBlameHover.open {
		t.Fatal("editing the source document left its stale commit dialog open")
	}
	close(release)
	h.settle(t)
	if h.app.codeBlameHover.commit.Hash != "" {
		t.Fatal("edited document accepted late commit details")
	}
}

func TestCodeBlameRejectsLateCommitDetailsAfterClose(t *testing.T) {
	hash := strings.Repeat("d", 40)
	started, release := make(chan struct{}), make(chan struct{})
	session := &codeBlameTestSession{
		lines:         []repository.BlameLine{{Hash: hash, Author: "Ada", Text: "first"}},
		commits:       []repository.Commit{{Hash: hash, ShortHash: "ddddddd", Subject: "Late details"}},
		searchStarted: started,
		searchRelease: release,
	}
	h, document := openCodeBlameDocument(t, session)
	document.blameEnabled = true
	document.blameLoaded = true
	document.blameVersion = document.state.Buffer.Version()
	document.blameLines = append([]repository.BlameLine(nil), session.lines...)
	h.app.openCodeBlameDetails(document, 0)
	<-started
	h.app.closeCodeBlameDetails()
	close(release)
	h.settle(t)
	if h.app.codeBlameHover.open || h.app.codeBlameHover.commit.Hash != "" || h.app.codeBlameHover.loading {
		t.Fatalf("closed dialog accepted late commit details: %#v", h.app.codeBlameHover)
	}
}

func TestCodeBlameReloadsWhenUndoRestoresSavedBuffer(t *testing.T) {
	hash := strings.Repeat("e", 40)
	session := &codeBlameTestSession{lines: []repository.BlameLine{
		{Hash: hash, Author: "Ada", Text: "first"},
		{Hash: hash, Author: "Ada", Text: "second"},
	}}
	h, document := openCodeBlameDocument(t, session)
	h.waitFor(t, "initial blame", func() bool { return document.blameLoaded })

	document.state.Insert("edited\n")
	h.app.syncCodeBlame(document)
	if document.blameLoaded || document.blameLoading || len(document.blameInlays) != 0 {
		t.Fatal("editing did not invalidate saved-buffer blame")
	}
	if !document.state.Buffer.Undo() || document.state.Buffer.Modified() {
		t.Fatal("undo did not restore the saved buffer")
	}
	h.app.syncCodeBlame(document)
	h.waitFor(t, "blame after undo to saved buffer", func() bool { return document.blameLoaded })
	if len(document.blameInlays) != 1 || !document.blameInlays[0].Trailing {
		t.Fatalf("restored blame annotation = %#v", document.blameInlays)
	}
}

func TestCodeBlameStaleAnnotationsDoNotRepaint(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	session := &codeBlameTestSession{blameStarted: started, blameRelease: release}
	document := &codeDocument{path: "notes.txt", state: &editor.State{Buffer: editor.NewBuffer("first\n")}, blameEnabled: true}
	a := newApp(fakeOpener{})
	a.session = session
	a.workspaceTab = sectionCode
	a.code.documents = map[string]*codeDocument{document.path: document}
	a.code.active = document.path
	acknowledged := acknowledgeAsyncPublications(a)

	a.requestCodeBlame(document)
	<-started
	document.generation++
	close(release)
	if <-acknowledged {
		t.Fatal("stale editor blame annotations requested a repaint")
	}
	if document.blameLoaded || len(document.blameLines) != 0 {
		t.Fatal("stale editor blame annotations were installed")
	}
}

func TestCodeBlameStaleCommitDetailsDoNotRepaint(t *testing.T) {
	hash := strings.Repeat("d", 40)
	started, release := make(chan struct{}), make(chan struct{})
	session := &codeBlameTestSession{
		commits:       []repository.Commit{{Hash: hash, ShortHash: "ddddddd", Subject: "Late details"}},
		searchStarted: started,
		searchRelease: release,
	}
	document := &codeDocument{path: "notes.txt", state: &editor.State{Buffer: editor.NewBuffer("first\n")}, blameEnabled: true}
	document.blameLoaded = true
	document.blameVersion = document.state.Buffer.Version()
	document.blameLines = []repository.BlameLine{{Hash: hash, Text: "first"}}
	a := newApp(fakeOpener{})
	a.session = session
	a.workspaceTab = sectionCode
	a.code.documents = map[string]*codeDocument{document.path: document}
	a.code.active = document.path
	acknowledged := acknowledgeAsyncPublications(a)

	a.openCodeBlameDetails(document, 0)
	<-started
	a.closeCodeBlameDetails()
	close(release)
	if <-acknowledged {
		t.Fatal("stale editor blame commit details requested a repaint")
	}
	if a.codeBlameHover.commit.Hash != "" {
		t.Fatal("stale editor blame commit details were installed")
	}
}

func TestCodeBlameHoverBelongsToOneDocument(t *testing.T) {
	uncommitted := strings.Repeat("0", 40)
	newDocument := func(path string) *codeDocument {
		state := &editor.State{Buffer: editor.NewBuffer("first\n")}
		return &codeDocument{
			path: path, state: state, blameEnabled: true, blameLoaded: true,
			blameVersion: state.Buffer.Version(),
			blameLines:   []repository.BlameLine{{Hash: uncommitted, Text: "first"}},
		}
	}
	first, second := newDocument("first.txt"), newDocument("second.txt")
	a := &app{}
	a.code.documents = map[string]*codeDocument{first.path: first, second.path: second}
	a.openCodeBlameDetails(first, 0)
	a.openCodeBlameDetails(second, 0)
	if !a.codeBlameHover.open || a.codeBlameHover.source != second || a.codeBlameHover.path != second.path {
		t.Fatalf("replacement blame hover = %#v", a.codeBlameHover)
	}
	a.closeCodeBlameDetailsFor(first)
	if !a.codeBlameHover.open || a.codeBlameHover.source != second {
		t.Fatal("closing the previous document dismissed the current document's hover")
	}
}

func TestCodeBlameDetailsButtonDoesNotBuildTheCardTwice(t *testing.T) {
	uncommitted := strings.Repeat("0", 40)
	state := &editor.State{Buffer: editor.NewBuffer("first\nsecond\n")}
	document := &codeDocument{
		path: "notes.txt", state: state, blameEnabled: true, blameLoaded: true,
		blameVersion: state.Buffer.Version(),
		blameLines:   []repository.BlameLine{{Hash: uncommitted, Text: "first"}, {Hash: strings.Repeat("1", 40), Text: "second"}},
	}
	a := &app{}
	a.code.documents = map[string]*codeDocument{document.path: document}

	a.openCodeBlameDetails(document, 0)
	token := a.codeBlameHover.token
	// The card is showing this line: asking for it again must not rebuild it,
	// which stacked one more copy of its content for each click.
	a.openCodeBlameDetails(document, 0)
	if a.codeBlameHover.token != token {
		t.Fatal("opening the card of the line already showing rebuilt it")
	}
	// The info button puts the card away when it is the one showing.
	a.toggleCodeBlameDetails(document, 0)
	if a.codeBlameHover.open {
		t.Fatal("the info button did not close the card of its own line")
	}
	a.toggleCodeBlameDetails(document, 0)
	if !a.codeBlameHover.open || a.codeBlameHover.line != 1 {
		t.Fatalf("the info button did not open the card: %#v", a.codeBlameHover)
	}
	// Another line's button shows that line's card.
	a.toggleCodeBlameDetails(document, 1)
	if !a.codeBlameHover.open || a.codeBlameHover.line != 2 {
		t.Fatalf("another line's button did not show its card: %#v", a.codeBlameHover)
	}
}

func TestCodeBlameCardFitsSmallWindowsAndLargeFonts(t *testing.T) {
	for _, size := range []struct {
		width, height int
		font          float32
	}{{720, 680, 14}, {360, 320, 20}} {
		t.Run(fmt.Sprintf("%dx%d", size.width, size.height), func(t *testing.T) {
			a := newApp(fakeOpener{})
			a.codeBlameHover = codeBlameHoverState{
				open: true, path: "server/server.go", line: 42,
				blame:       repository.BlameLine{Hash: strings.Repeat("a", 40), Current: true, UnixTimestamp: timeNow() - 3*86400},
				commit:      repository.Commit{Subject: "Improve server errors", AuthorName: "Ada Lovelace", AuthorEmail: "ada@example.com", Parents: []string{strings.Repeat("b", 40)}},
				description: "Include the original error for better debugging.",
				fileCount:   30, totalsLoaded: true, linesAdded: 400, linesDel: 12,
			}
			for i := 0; i < 2; i++ {
				a.codeBlameHover.lineDiff = append(a.codeBlameHover.lineDiff, repository.DiffLine{Kind: '+', Text: fmt.Sprintf("a very long changed line %02d of the server configuration that keeps going past the card", i)})
			}
			tt := ui.NewTester(func() {
				c := ui.Current()
				theme := *c.Theme()
				theme.FontSize = size.font
				// TODO(mygo 1.0): ui.Themed takes a signal in 1.0, not a pointer: keep theme in a *ui.Signal and pass it
				ui.Themed(&theme).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(12), style.Background(style.Palette.Background)).Children(func() {
						ui.Column().Style(style.Padding(8), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(10)).Children(func() { a.codeBlameDetailsCard() })
					})
				})
			}, float32(size.width), float32(size.height))
			t.Cleanup(tt.Close)
			// The author and subject come first; the diff and its actions follow
			// and are reached by scrolling when the window is tiny.
			for _, label := range []string{"Copy commit hash", "Open in History", "Change to this line"} {
				bounds, ok := tt.Find(label)
				if !ok || bounds.X < 0 || bounds.X+bounds.W > float32(size.width) {
					t.Fatalf("%s outside viewport: %+v", label, bounds)
				}
			}
			if bounds, ok := tt.Find("Ada Lovelace"); !ok || bounds.Y < 0 || bounds.Y+bounds.H > float32(size.height) {
				t.Fatalf("the author is not at the top: %+v", bounds)
			}
			if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
				saveScreenshot(t, dir, fmt.Sprintf("blame-card-%dx%d-light", size.width, size.height), tt)
				tt.SetDark(true)
				saveScreenshot(t, dir, fmt.Sprintf("blame-card-%dx%d-dark", size.width, size.height), tt)
			}
			// Scroll over the header, outside the nested file list, to reach
			// metadata even when large text makes the entire card overflow.
			tt.Scroll(ui.Point{X: 40, Y: 50}, 0, 1600)
			tt.Frame()
			bounds, ok := tt.Find("server/server.go:42")
			if !ok || bounds.Y < 0 || bounds.Y+bounds.H > float32(size.height) {
				t.Fatalf("card footer remains unreachable after scrolling: %+v", bounds)
			}
			a.codeBlameHover.token++ // a newly opened card starts at its author header
			redraw()
			tt.Frame()
			bounds, ok = tt.Find("Ada Lovelace")
			if !ok || bounds.Y < 0 || bounds.Y+bounds.H > float32(size.height) {
				t.Fatalf("new card retained the old scroll position: %+v", bounds)
			}
		})
	}
}

func TestCodeBlameCardFitsExpandedContentWithinWindow(t *testing.T) {
	a := newApp(fakeOpener{})
	a.codeBlameHover = codeBlameHoverState{
		open: true, path: "server/server.go", line: 42,
		blame:       repository.BlameLine{Hash: strings.Repeat("a", 40)},
		commit:      repository.Commit{Subject: "Improve server errors", AuthorName: "Ada", AuthorEmail: "ada@example.com", Parents: []string{strings.Repeat("b", 40)}, UnixTimestamp: timeNow() - 86400},
		description: strings.Repeat("Explain another part of the server change.\n", 16),
		fileCount:   1, totalsLoaded: true, linesAdded: 1100, linesDel: 10,
		lineDiff: []repository.DiffLine{{Kind: '-', Text: "old"}, {Kind: '+', Text: "new"}},
	}
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(12), style.Background(style.Palette.Background)).Children(func() {
			ui.Column().Style(style.Padding(8), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(10)).Children(func() { a.codeBlameDetailsCard() })
		})
	}, 720, 1000)
	t.Cleanup(tt.Close)
	card, ok := tt.Find("Commit details")
	if !ok || card.H <= 0 || card.Y < 0 || card.Y+card.H > 1000 {
		t.Fatalf("expanded card does not fit within the window: %+v", card)
	}
	for _, label := range []string{"Copy commit hash", "Change to this line", "server/server.go:42"} {
		bounds, ok := tt.Find(label)
		if !ok || bounds.Y < card.Y || bounds.Y+bounds.H > card.Y+card.H || bounds.Y+bounds.H > 1000 {
			t.Fatalf("%s is not visible without scrolling: %+v card %+v", label, bounds, card)
		}
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "blame-expanded-card-full-height", tt)
	}
}

// codeBlameCountSession reports how many files the commit changed, and counts
// how many times the files and their line counts were read.
type codeBlameCountSession struct {
	*codeBlameTestSession
	count int
	reads atomic.Int32
	// countRelease, when set, holds the count back, and countErr makes it fail,
	// as a commit with too many files to count in time does.
	countRelease chan struct{}
	countErr     error
	counted      atomic.Int32
}

func (s *codeBlameCountSession) CommitFileCount(ctx context.Context, _ repository.Commit) (int, error) {
	if s.countRelease != nil {
		select {
		case <-s.countRelease:
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	}
	if s.countErr != nil {
		return 0, s.countErr
	}
	return s.count, nil
}

// CommitFilesCapped lists a big commit's first paths only, as the real session does.
func (s *codeBlameCountSession) CommitFilesCapped(ctx context.Context, commit repository.Commit) ([]repository.CommitFile, bool, error) {
	if s.count > repository.LargeCommitFileLimit {
		files := make([]repository.CommitFile, repository.LargeCommitFileLimit)
		for i := range files {
			files[i] = repository.CommitFile{Path: fmt.Sprintf("bulk/file-%04d.txt", i), Status: "A"}
		}
		return files, true, nil
	}
	files, err := s.CommitFiles(ctx, commit)
	return files, false, err
}

// CommitFileStats counts how often the lines were counted.
func (s *codeBlameCountSession) CommitFileStats(context.Context, repository.Commit) (map[string]repository.CommitLineCount, error) {
	s.counted.Add(1)
	return map[string]repository.CommitLineCount{"one.txt": {Added: 1}, "two.txt": {Added: 2}}, nil
}

// CommitLineChange gives the hunk of the blamed line.
func (s *codeBlameCountSession) CommitLineChange(context.Context, repository.Commit, string, int) ([]repository.DiffLine, error) {
	return []repository.DiffLine{{Kind: '-', Text: "old border"}, {Kind: '+', Text: "new border"}}, nil
}

func (s *codeBlameCountSession) CommitFiles(ctx context.Context, commit repository.Commit) ([]repository.CommitFile, error) {
	s.reads.Add(1)
	return s.codeBlameTestSession.CommitFiles(ctx, commit)
}

func blameCountFixture(t *testing.T, count int) (*harness, *codeBlameCountSession) {
	t.Helper()
	hash := strings.Repeat("c", 40)
	base := &codeBlameTestSession{
		lines:   []repository.BlameLine{{Hash: hash, Author: "Ada", Subject: "Big import", Text: "first"}},
		commits: []repository.Commit{{Hash: hash, Subject: "Big import", AuthorName: "Ada", AuthorEmail: "ada@example.com", UnixTimestamp: timeNow() - 86400}},
		message: &repository.CommitMessage{Summary: "Big import"},
		files:   []repository.CommitFile{{Path: "one.txt", LinesAdded: 1}, {Path: "two.txt", LinesAdded: 2}},
	}
	session := &codeBlameCountSession{codeBlameTestSession: base, count: count}
	h, document := openCodeBlameDocument(t, base)
	h.waitFor(t, "working-tree blame", func() bool { return document.blameLoaded })
	h.app.session = session
	h.app.openCodeBlameDetails(document, 0)
	h.waitFor(t, "the commit details", func() bool { return !h.app.codeBlameHover.loading })
	h.waitFor(t, "the file count", func() bool { return !h.app.codeBlameHover.filesCounting })
	h.refresh()
	return h, session
}

// Once the pointer leaves the card the editor drops it, and what it was reading
// stops at once.
func TestCodeBlameCardStopsItsWorkWhenTheEditorDropsIt(t *testing.T) {
	h, _ := blameCountFixture(t, 3)
	if !h.app.codeBlameHover.open {
		t.Fatal("the card is not open")
	}
	if h.app.codeBlameHover.cancel == nil {
		t.Fatal("the card has nothing to cancel")
	}
	// The editor drops its hover when the pointer has left it, without a word.
	h.app.codeBlameHover.source.state.ShowHover(-1, -1, "", nil)
	h.refresh()
	h.refresh()
	if h.app.codeBlameHover.open || h.app.codeBlameHover.cancel != nil {
		t.Fatalf("the card is still open after the editor dropped it: open=%v", h.app.codeBlameHover.open)
	}
}

// The description is Markdown, drawn by the toolkit's renderer, and an icon
// beside it swaps to the source and back. Both forms are selectable text.
func TestCodeBlameCardRendersTheDescriptionAsMarkdownWithARawToggle(t *testing.T) {
	hash := strings.Repeat("c", 40)
	base := &codeBlameTestSession{
		lines:   []repository.BlameLine{{Hash: hash, Author: "Ada", Subject: "Docs", Text: "first"}},
		commits: []repository.Commit{{Hash: hash, Subject: "Docs", AuthorName: "Ada", AuthorEmail: "ada@example.com", UnixTimestamp: timeNow() - 86400}},
		message: &repository.CommitMessage{Summary: "Docs", Description: "Use **bold words** here."},
	}
	h, document := openCodeBlameDocument(t, base)
	h.waitFor(t, "working-tree blame", func() bool { return document.blameLoaded })
	h.app.openCodeBlameDetails(document, 0)
	h.waitFor(t, "the commit details", func() bool { return !h.app.codeBlameHover.loading })
	h.refresh()
	if h.reads("**bold words**") || !h.reads("bold words") {
		t.Fatalf("the description was not rendered as Markdown: %q", h.texts())
	}
	if err := h.tester.Click("Show raw commit message"); err != nil {
		t.Fatalf("the card has no raw Markdown button: %v", err)
	}
	h.refresh()
	if !h.app.codeBlameHover.descriptionRaw || !h.tester.HasText("Use **bold words** here.") {
		t.Fatalf("the raw source is not shown: %q", h.texts())
	}
	if err := h.tester.Click("Show rendered commit message"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.codeBlameHover.descriptionRaw {
		t.Fatal("the button did not go back to the rendered text")
	}
}

// The loading line sits in the middle of the card.
func TestCodeBlameCardCentersItsLoadingLine(t *testing.T) {
	hash := strings.Repeat("c", 40)
	base := &codeBlameTestSession{
		lines:         []repository.BlameLine{{Hash: hash, Author: "Ada", Subject: "Docs", Text: "first"}},
		commits:       []repository.Commit{{Hash: hash, Subject: "Docs", AuthorName: "Ada", UnixTimestamp: timeNow() - 86400}},
		searchRelease: make(chan struct{}),
	}
	h, document := openCodeBlameDocument(t, base)
	h.waitFor(t, "working-tree blame", func() bool { return document.blameLoaded })
	h.app.openCodeBlameDetails(document, 0)
	h.refresh()
	loading, found := h.tester.Find("Loading commit details…")
	panel, panelFound := h.tester.AccessByRole(ui.RoleTooltip, "")
	if !found || !panelFound {
		t.Fatalf("no loading line or card: found=%v card=%v %q", found, panelFound, h.texts())
	}
	// The spinner and its text are one centered pair: the text's middle sits
	// to the right of the card's middle by about half the spinner, never at
	// the card's left edge where an unaligned row would put it.
	middle := panel.Bounds.X + panel.Bounds.W/2
	if textMiddle := loading.X + loading.W/2; textMiddle < middle-10 || textMiddle > middle+40 {
		t.Fatalf("the loading line is not centered: text middle %.0f, card middle %.0f (card %+v, text %+v)",
			textMiddle, middle, panel.Bounds, loading)
	}
	close(base.searchRelease)
}

// While the details load the card is as tall as its content: no empty space is
// kept below it for what has not arrived.
func TestCodeBlameCardKeepsNoEmptySpaceWhileLoading(t *testing.T) {
	hash := strings.Repeat("c", 40)
	base := &codeBlameTestSession{
		lines:         []repository.BlameLine{{Hash: hash, Author: "Ada", Subject: "Docs", Text: "first"}},
		commits:       []repository.Commit{{Hash: hash, Subject: "Docs", AuthorName: "Ada", UnixTimestamp: timeNow() - 86400}},
		searchRelease: make(chan struct{}),
	}
	h, document := openCodeBlameDocument(t, base)
	h.waitFor(t, "working-tree blame", func() bool { return document.blameLoaded })
	h.app.openCodeBlameDetails(document, 0)
	h.refresh()
	card, found := h.tester.AccessByRole(ui.RoleTooltip, "")
	if !found {
		t.Fatal("the card is not shown")
	}
	last, found := h.tester.Find("notes.txt:1")
	if !found {
		t.Fatalf("the card's last line is missing: %q", h.texts())
	}
	// Only the card's padding lies below its last line.
	if gap := card.Bounds.Y + card.Bounds.H - (last.Y + last.H); gap > 24 {
		t.Fatalf("%.0f of empty space under the loading card's last line (card %+v, line %+v)", gap, card.Bounds, last)
	}
	close(base.searchRelease)
}

// Moving the caret moves the blame note with it, with nothing else asking the
// app to look again.
func TestCodeBlameNoteFollowsTheCaretByItself(t *testing.T) {
	hash := strings.Repeat("a", 40)
	session := &codeBlameTestSession{
		lines: []repository.BlameLine{
			{Hash: hash, Author: "Ada Lovelace", Date: "2026-01-02", UnixTimestamp: timeNow() - 60*86400, Subject: "First", Text: "first"},
			{Hash: strings.Repeat("b", 40), Author: "Bob Byte", Date: "2026-01-03", UnixTimestamp: timeNow() - 30*86400, Subject: "Second", Text: "second"},
		},
	}
	h, document := openCodeBlameDocument(t, session)
	h.waitFor(t, "working-tree blame", func() bool { return document.blameLoaded })
	box, ok := h.tester.Find("Code editor")
	if !ok {
		t.Fatal("no code editor")
	}
	h.tester.ClickAt(ui.Point{X: box.X + 150, Y: box.Y + 30})
	h.waitFor(t, "the note on the second line", func() bool {
		return document.blameActiveLine == 1 && len(document.blameInlays) == 1 &&
			strings.Contains(document.blameInlays[0].Text, "Second")
	})
}

// The card shows how the commit changed the line, and the commit's size in one
// line, instead of a list of its files.
func TestCodeBlameCardShowsTheLineChangeAndTheTotals(t *testing.T) {
	h, session := blameCountFixture(t, 3)
	h.waitFor(t, "the totals", func() bool { return h.app.codeBlameHover.totalsLoaded })
	h.refresh()
	for _, want := range []string{"new border", "old border", "Changes added in", "3 files changed", "3 insertions(+)", "0 deletions(−)"} {
		if !h.tester.HasText(want) {
			t.Fatalf("the card does not say %q: %q", want, h.texts())
		}
	}
	for _, gone := range []string{"Show changed files", "Changes in this commit", "Insertions"} {
		if h.tester.HasText(gone) {
			t.Fatalf("the card still offers %q", gone)
		}
	}
	if session.reads.Load() != 0 {
		t.Fatal("the card read the commit's file list")
	}
}

// A commit over the limit is counted, but its lines are never counted.
func TestCodeBlameCardOfAHugeCommitOnlySaysHowManyFiles(t *testing.T) {
	h, session := blameCountFixture(t, 5000)
	h.refresh()
	if !h.tester.HasText("5000 files changed — a huge commit, open it in History for details") {
		t.Fatalf("no huge-commit line: %q", h.texts())
	}
	if h.app.codeBlameHover.totalsLoaded || h.app.codeBlameHover.statsLoading || session.counted.Load() != 0 {
		t.Fatal("a huge commit's lines were counted")
	}
}
