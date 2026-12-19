package app

import (
	"strings"
	"unicode/utf8"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

const (
	blameHashWidth       = 7
	blameAuthorMaxWidth  = 18
	blameDateDisplaySize = 10
)

// formatBlame keeps one selectable, searchable editor row per source line.
// Contiguous lines from one commit share a compact metadata label; their
// continuation rows leave that column blank rather than drawing a grid beside
// the source.
func formatBlame(lines []repository.BlameLine) string {
	if len(lines) == 0 {
		return ""
	}
	authorWidth := 0
	for _, line := range lines {
		width := utf8.RuneCountInString(line.Author)
		if width > blameAuthorMaxWidth {
			width = blameAuthorMaxWidth
		}
		if width > authorWidth {
			authorWidth = width
		}
	}
	metadataWidth := blameHashWidth + 2 + authorWidth + 3 + blameDateDisplaySize + 2
	continuation := strings.Repeat(" ", metadataWidth)

	var output strings.Builder
	previousHash := ""
	for index, line := range lines {
		if index > 0 {
			output.WriteByte('\n')
		}
		if line.Hash == previousHash {
			output.WriteString(continuation)
		} else {
			output.WriteString(shortBlameHash(line.Hash))
			output.WriteString("  ")
			output.WriteString(padBlameAuthor(line.Author, authorWidth))
			output.WriteString(" · ")
			output.WriteString(line.Date)
			output.WriteString(strings.Repeat(" ", max(0, blameDateDisplaySize-utf8.RuneCountInString(line.Date))))
			output.WriteString("  ")
		}
		output.WriteString(line.Text)
		previousHash = line.Hash
	}
	return output.String()
}

func shortBlameHash(hash string) string {
	if len(hash) > blameHashWidth {
		return hash[:blameHashWidth]
	}
	return hash + strings.Repeat(" ", blameHashWidth-len(hash))
}

func padBlameAuthor(author string, width int) string {
	runes := []rune(author)
	if len(runes) > blameAuthorMaxWidth {
		runes = append(runes[:blameAuthorMaxWidth-1], '…')
	}
	return string(runes) + strings.Repeat(" ", max(0, width-len(runes)))
}

// closeBlame puts the file's diff back where the blame report was. Bumping the
// generation also drops a blame still being read, so it cannot reappear.
func (a *app) closeBlame() {
	a.blameGeneration++
	a.blameState = nil
	a.blameLoading = false
	a.blameError = ""
}

// followBlame keeps an open blame on the file the list has chosen. Choosing
// another file reads that file's blame in place of the old one, so the report
// never describes a file other than the one selected; a file that cannot be
// blamed closes it.
func (a *app) followBlame() {
	open := a.blameState != nil || a.blameLoading || a.blameError != ""
	change, ok := a.selectedChange()
	if !open || !ok || a.blamePath == change.file.Path {
		return
	}
	if change.file.Deleted || change.file.HasMergeConflicts {
		a.closeBlame()
		return
	}
	a.beginBlame()
}

// closeBlameTab takes the Blame tab away and leaves the file's diff.
func (a *app) closeBlameTab() {
	a.blameTabPath = ""
	a.blameTabShown = false
	a.blameTabCommit = ""
	a.blameTabScope = ""
}

// beginCommitBlame opens the Blame tab of a commit's file beside its diff: the
// blame of the file as that commit left it, which steps back through older
// versions and returns to the file as it is now.
func (a *app) beginCommitBlame(commit repository.Commit, path string) {
	source, ok := a.diffFileSource()
	if a.session == nil || !ok || commit.Hash == "" || !validCodeRelativePath(path) {
		return
	}
	a.closeBlame()
	a.openCodeDocumentLocation(path, "", false, 0, 0, false)
	document := a.code.documents[path]
	if document == nil {
		return
	}
	a.keepCodeTab(path)
	document.blameEnabled = true
	if document.state != nil {
		document.state.HoverDelay = codeBlameHoverDelay
	}
	// The gutter with each line's commit, as in the Editor's full-file blame.
	document.blameFull = true
	document.pendingRevisionBlame = &codeBlameTarget{revision: commit.Hash, path: path}
	if document.loaded {
		a.applyPendingRevisionBlame(document)
	}
	a.blameTabPath = path
	a.blameTabShown = true
	a.blameTabCommit = commit.Hash
	a.blameTabScope = source.scope
}

// blameTabOn says the Blame tab, not the diff, is what the page shows for the
// file on screen of commit ("" for the working tree).
func (a *app) blameTabOn(commit string) bool {
	if !a.blameTabShown || a.blameTabPath == "" || a.blameTabCommit != commit || !a.blameTabDocumentLive() {
		return false
	}
	source, ok := a.diffFileSource()
	if !ok || source.scope != a.blameTabScope {
		return false
	}
	label, ok := source.currentLabel()
	return ok && label == a.blameTabPath
}

// followCommitBlameTab drops a commit's Blame tab when the page moves to
// another commit or file.
func (a *app) followCommitBlameTab(commit string) {
	if pending := a.blameTabPending; pending != nil {
		// Coming back: the page is still choosing its commit and file. The
		// tab returns once it has chosen the ones it had.
		source, ok := a.diffFileSource()
		label, _ := source.currentLabel()
		if ok && pending.commit == commit && pending.path == label {
			a.blameTabPath, a.blameTabCommit = pending.path, pending.commit
			a.blameTabScope, a.blameTabShown = source.scope, pending.shown
			a.blameTabPending = nil
		}
		return
	}
	if a.blameTabPath == "" || a.blameTabCommit == "" {
		return
	}
	source, ok := a.diffFileSource()
	label, _ := source.currentLabel()
	if !ok || a.blameTabCommit != commit || a.blameTabPath != label {
		a.closeBlameTab()
	}
}

// followBlameTab keeps the Blame tab with the file the list has chosen: while
// the tab is on screen, choosing another file blames that one in its place; a
// tab left behind the diff is dropped, and so is one for a file that cannot be
// blamed.
func (a *app) followBlameTab() {
	change, ok := a.selectedChange()
	if a.blameTabPath == "" || !ok || a.blameTabPath == change.file.Path {
		return
	}
	if !a.blameTabShown || change.file.Deleted || change.file.HasMergeConflicts {
		a.closeBlameTab()
		return
	}
	a.beginBlame()
}

// blameTabSnapshot is a Blame tab as it was left.
type blameTabSnapshot struct {
	path, commit, scope string
	shown               bool
}

// blameReturnPoint is the page a jump out of a blame left: enough to put it
// back as it was, the commit list's filter, the commit and file chosen, and
// the Blame tab open there.
type blameReturnPoint struct {
	tab            int
	applied, draft repository.CommitFilter
	limit          int
	defaulted      bool
	commit, file   string
	blame          blameTabSnapshot
}

// rememberBlameReturn notes where a jump out of a blame starts from. The jump
// always rewrites History's filter, so that is kept whatever page it left; the
// commit and file chosen are kept for the two pages that list commits.
func (a *app) rememberBlameReturn() {
	point := &blameReturnPoint{
		tab:   a.workspaceTab,
		blame: blameTabSnapshot{a.blameTabPath, a.blameTabCommit, a.blameTabScope, a.blameTabShown},
	}
	history := a.commitQueryFor(sectionHistory)
	point.applied, point.draft, point.limit, point.defaulted = history.applied, history.draft, history.limit, history.defaulted
	if isCommitSection(a.workspaceTab) {
		point.commit = commitHashAt(a.visibleCommits(), a.selectedCommit)
		if source, ok := a.diffFileSource(); ok {
			point.file, _ = source.currentLabel()
		}
		if a.workspaceTab == sectionHistory && a.selectedCommit >= 0 {
			// Coming back reads only as far as the chosen commit needs, plus a
			// page: a list scrolled through tens of thousands of commits is
			// not read again in full for a commit near its top.
			point.limit = min(point.limit, a.selectedCommit+1+repository.SnapshotCommitLimit)
		}
	}
	a.blameReturn = point
}

// goBackFromBlame puts the page a jump out of a blame left back as it was:
// the filter, the commit and file chosen (scrolled into view) and the Blame
// tab that was open.
func (a *app) goBackFromBlame() {
	point := a.blameReturn
	a.blameReturn = nil
	if point == nil {
		return
	}
	a.closeBlameTab()
	history := a.commitQueryFor(sectionHistory)
	history.applied, history.draft, history.limit, history.defaulted = point.applied, point.draft, point.limit, point.defaulted
	history.matches, history.err, history.more = nil, "", false
	if !isCommitSection(point.tab) {
		a.setWorkspaceTab(point.tab)
		a.runCommitFilterMode(sectionHistory, "", false)
		if point.blame.path != "" {
			source, _ := a.diffFileSource()
			a.blameTabPath, a.blameTabCommit = point.blame.path, point.blame.commit
			a.blameTabScope, a.blameTabShown = source.scope, point.blame.shown
		}
		return
	}
	if point.blame.path != "" {
		a.blameTabPending = &point.blame
	}
	a.setWorkspaceTab(point.tab)
	a.selectedCommit = -1
	a.resetCommitDetails()
	if point.commit != "" {
		a.historyDiffTarget = &historyDiffTarget{hash: point.commit, path: point.file}
	}
	if point.tab != sectionHistory {
		// The Graph's own filter was not touched; History's is read again in
		// the background for when it is opened next.
		a.runCommitFilterMode(sectionHistory, "", false)
	}
	a.revealChosenCommit = true
	a.runCommitFilterMode(point.tab, point.commit, false)
}

// blameTabDocumentLive says the document the Blame tab shows is still open. It
// can go: closing its Editor tab, or the Editor's cache of recent files making
// room, drops it, and a tab with nothing behind it would show an empty pane.
func (a *app) blameTabDocumentLive() bool {
	document := a.code.documents[a.blameTabPath]
	return document != nil && document.state != nil
}
