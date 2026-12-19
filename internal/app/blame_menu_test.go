package app

import (
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

func (h *harness) openFileActions(t *testing.T) {
	t.Helper()
	if err := h.tester.Click("File actions"); err != nil {
		t.Fatalf("open the file actions menu: %v; texts %q", err, h.texts())
	}
	h.refresh()
}

func (h *harness) menuHasItem(label string) bool {
	for _, text := range h.texts() {
		if text == label {
			return true
		}
	}
	return false
}

// prepareBlameWorkspace gives the Changes harness real working-tree files so
// the same validation used by the built-in editor runs in these action tests.
func prepareBlameWorkspace(t *testing.T, h *harness, files map[string]string) {
	t.Helper()
	useRealCodeWorkspace(t, h, files)
	h.app.setWorkspaceTab(sectionChanges)
	h.refresh()
	h.settle(t)
}

// Blame opens as a tab beside the file's diff: Changes stays where it is, and
// the tab shows the editor's own document of the file.
func TestFileActionsMenuOpensNewFileBlameBesideItsDiff(t *testing.T) {
	h, calls := changesTestApp(t, []repository.File{
		{Path: "new.go", Status: "A ", Staged: true, Added: true},
	})
	prepareBlameWorkspace(t, h, map[string]string{"new.go": "package new\n"})
	h.openFileActions(t)
	h.requireMenuLabels(t, "Blame", "Unstage", "Stash selected file", "Discard changes")
	h.chooseMenuItem(t, "Blame")
	document := waitForCodeDocument(t, h, "new.go")
	h.waitFor(t, "the editor blame", func() bool { return document.blameLoaded })

	if h.app.workspaceTab != sectionChanges {
		t.Fatalf("Blame left Changes: tab=%d", h.app.workspaceTab)
	}
	if h.app.blameTabPath != "new.go" || !h.app.blameTabShown {
		t.Fatalf("the Blame tab is not showing new.go: path=%q shown=%v", h.app.blameTabPath, h.app.blameTabShown)
	}
	if document.state == nil || !document.state.ReadOnly {
		t.Fatal("the Blame tab lets the file be edited")
	}
	if !h.tester.HasText("Read-only") {
		t.Fatalf("the Blame tab does not say it is read-only: %q", h.texts())
	}
	if !h.tester.HasText("Blame-new.go") || !h.tester.HasText("new.go") {
		t.Fatalf("the Diff and Blame tabs are missing: %q", h.texts())
	}
	if !document.blameEnabled || !document.blameFull {
		t.Fatalf("the document does not show full-file blame: enabled=%v full=%v", document.blameEnabled, document.blameFull)
	}
	if !calls.has("blame-working-tree:new.go") {
		t.Fatalf("new.go was not blamed from the working tree: %q", calls.all())
	}
	if h.app.blameState != nil {
		t.Fatal("Blame opened the retired full-file report")
	}

	// The file's own tab, beside the Blame tab, shows its diff again.
	if err := h.tester.Click("Diff tab new.go"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.blameTabShown || h.app.blameTabPath != "new.go" {
		t.Fatalf("the Diff tab did not show the diff and keep the Blame tab: path=%q shown=%v", h.app.blameTabPath, h.app.blameTabShown)
	}
	h.clickAndSettle(t, "Close blame")
	if h.app.blameTabPath != "" || h.tester.HasText("Blame-new.go") {
		t.Fatalf("the Blame tab did not close: path=%q", h.app.blameTabPath)
	}
}

func TestFileActionsMenuBlamesTrackedWorkingTreeInEditor(t *testing.T) {
	h, calls := changesTestApp(t, unstagedTrackedFile())
	prepareBlameWorkspace(t, h, map[string]string{"changed.txt": "current contents\n"})
	h.openFileActions(t)
	h.chooseMenuItem(t, "Blame")
	document := waitForCodeDocument(t, h, "changed.txt")
	h.waitFor(t, "the editor blame", func() bool { return document.blameLoaded })
	if !calls.has("blame-working-tree:changed.txt") || calls.has("blame-file:changed.txt") {
		t.Fatalf("tracked editor source was not blamed from the working tree: %q", calls.all())
	}
}

func TestBlameIsOfferedOnlyForFilesThatExist(t *testing.T) {
	t.Run("untracked", func(t *testing.T) {
		h, calls := changesTestApp(t, []repository.File{{Path: "scratch.txt", Status: "??", Unstaged: true, Added: true}})
		prepareBlameWorkspace(t, h, map[string]string{"scratch.txt": "scratch\n"})
		h.openFileActions(t)
		h.chooseMenuItem(t, "Blame")
		document := waitForCodeDocument(t, h, "scratch.txt")
		h.waitFor(t, "the editor blame", func() bool { return document.blameLoaded })
		if !calls.has("blame-working-tree:scratch.txt") {
			t.Fatalf("an untracked file was not blamed from the working tree: %q", calls.all())
		}
	})
	t.Run("deleted", func(t *testing.T) {
		h, _ := changesTestApp(t, []repository.File{{Path: "gone.txt", Status: " D", Unstaged: true, Tracked: true, Deleted: true}})
		h.refresh()
		h.openFileActions(t)
		if h.menuHasItem("Blame") {
			t.Fatalf("a deleted file offers Blame: %q", h.texts())
		}
	})
}

func TestFileRowMenuOpensNewFileBlameInEditor(t *testing.T) {
	h, _ := changesTestApp(t, []repository.File{
		{Path: "new.go", Status: "A ", Staged: true, Added: true},
	})
	prepareBlameWorkspace(t, h, map[string]string{"new.go": "package new\n"})
	h.rightClick(t, "new.go")
	h.requireMenuLabels(t, "Blame")
	h.chooseMenuItem(t, "Blame")
	document := waitForCodeDocument(t, h, "new.go")
	if h.app.workspaceTab != sectionChanges || h.app.blameTabPath != "new.go" || document == nil {
		t.Fatalf("row Blame did not open the Blame tab for new.go: tab=%d path=%q", h.app.workspaceTab, h.app.blameTabPath)
	}
}

func TestEditorBlameIconTogglesFullFileAndKeepsActiveLine(t *testing.T) {
	h, _ := changesTestApp(t, unstagedTrackedFile())
	prepareBlameWorkspace(t, h, map[string]string{"changed.txt": "changed\n"})
	h.openFileActions(t)
	h.chooseMenuItem(t, "Blame")
	document := waitForCodeDocument(t, h, "changed.txt")
	h.waitFor(t, "the editor blame", func() bool { return document.blameLoaded })
	// The Editor shows the same document, with its blame icon, and lets it be
	// edited again.
	h.app.setWorkspaceTab(sectionCode)
	h.refresh()
	if document.state.ReadOnly {
		t.Fatal("the Editor kept the document read-only after the Blame tab")
	}

	if !document.blameEnabled || !document.blameLoaded || !document.blameFull ||
		len(document.blameInlays) != 1 || len(document.state.LineAnnotations()) != 1 {
		t.Fatalf("Blame menu did not show full-file blame and retain the active line: enabled=%v loaded=%v full=%v inlays=%#v annotations=%#v",
			document.blameEnabled, document.blameLoaded, document.blameFull, document.blameInlays, document.state.LineAnnotations())
	}
	h.clickAndSettle(t, "Git Blame")
	if !document.blameEnabled || !document.blameLoaded || document.blameFull ||
		len(document.blameInlays) != 1 || len(document.state.LineAnnotations()) != 0 {
		t.Fatalf("hiding full-file blame hid the selected-line annotation: enabled=%v loaded=%v full=%v inlays=%#v annotations=%#v",
			document.blameEnabled, document.blameLoaded, document.blameFull, document.blameInlays, document.state.LineAnnotations())
	}
	h.clickAndSettle(t, "Git Blame")
	if !document.blameFull || len(document.blameInlays) != 1 || len(document.state.LineAnnotations()) != 1 {
		t.Fatalf("the blame icon did not restore full-file blame and retain the active line: full=%v inlays=%#v annotations=%#v",
			document.blameFull, document.blameInlays, document.state.LineAnnotations())
	}
}

// The Blame tab stays with the file the list has chosen while it is on screen,
// and is dropped when the diff was showing instead.
func TestBlameTabFollowsTheChosenFile(t *testing.T) {
	h, _ := changesTestApp(t, []repository.File{
		{Path: "a.txt", Status: " M", Unstaged: true, Tracked: true},
		{Path: "b.txt", Status: " M", Unstaged: true, Tracked: true},
	})
	prepareBlameWorkspace(t, h, map[string]string{"a.txt": "a\n", "b.txt": "b\n"})
	h.rightClick(t, "a.txt")
	h.chooseMenuItem(t, "Blame")
	waitForCodeDocument(t, h, "a.txt")
	if h.app.blameTabPath != "a.txt" {
		t.Fatalf("Blame did not open for a.txt: %q", h.app.blameTabPath)
	}

	if err := h.tester.Click("b.txt"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the Blame tab on b.txt", func() bool { return h.app.blameTabPath == "b.txt" && h.app.blameTabShown })

	if err := h.tester.Click("Diff tab b.txt"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if err := h.tester.Click("a.txt"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the Blame tab dropped", func() bool { return h.app.blameTabPath == "" })
}

// The Blame tab of Changes steps back through the file's older versions and
// returns, as the Editor does, without leaving Changes.
func TestBlameTabStepsBackAndReturnsInChanges(t *testing.T) {
	workingHash := strings.Repeat("c", 40)
	olderHash := strings.Repeat("b", 40)
	h, calls := changesTestApp(t, []repository.File{{Path: "notes.txt", Status: " M", Unstaged: true, Tracked: true}})
	prepareBlameWorkspace(t, h, map[string]string{"notes.txt": "current\n"})
	h.app.session = &codeBlameTestSession{
		fakeSession: fakeSession{calls: calls},
		lines: []repository.BlameLine{
			{Hash: workingHash, Author: "Current", Subject: "Current change", Text: "current", PreviousHash: olderHash, PreviousPath: "notes.txt"},
		},
		revisions: map[string]repository.RevisionBlame{
			olderHash + "\x00notes.txt": {
				Content: "older\n",
				Lines:   []repository.BlameLine{{Hash: olderHash, Author: "Earlier", Subject: "Earlier change", Text: "older"}},
			},
		},
	}
	h.rightClick(t, "notes.txt")
	h.chooseMenuItem(t, "Blame")
	document := waitForCodeDocument(t, h, "notes.txt")
	h.waitFor(t, "the blame", func() bool { return document.blameLoaded && len(document.state.LineAnnotations()) == 1 })

	document.state.LineAnnotations()[0].ActionClick()
	h.waitFor(t, "the older version", func() bool { return document.blameRevision == olderHash })
	h.refresh()
	if h.app.workspaceTab != sectionChanges || !h.tester.HasText("Newer blame") {
		t.Fatalf("the Blame tab has no way back: tab=%d texts=%q", h.app.workspaceTab, h.texts())
	}
	if !document.state.ReadOnly {
		t.Fatal("an older version can be edited")
	}
	h.clickAndSettle(t, "Newer blame")
	if document.blameRevision != "" || document.state.Buffer.String() != "current\n" {
		t.Fatalf("Newer blame did not return to the file: revision %q text %q", document.blameRevision, document.state.Buffer.String())
	}
	if !document.state.ReadOnly {
		t.Fatal("the Blame tab lets the file be edited after returning")
	}
}

// A commit's file opens its Blame the same way as in Changes: a tab beside the
// file's diff, showing the file as that commit left it, with the way back to
// the file as it is now. The tab belongs to that one file of that one commit.
func TestCommitFileBlameOpensAsATabBesideTheDiff(t *testing.T) {
	commitHash := "c2c2c2c2"
	h, calls := menuTestAppWithCalls(t)
	useRealCodeWorkspace(t, h, map[string]string{"one.txt": "current\n"})
	h.app.session = &codeBlameTestSession{
		fakeSession: fakeSession{calls: calls},
		lines:       []repository.BlameLine{{Hash: strings.Repeat("c", 40), Author: "Current", Text: "current"}},
		revisions: map[string]repository.RevisionBlame{
			commitHash + "\x00one.txt": {
				Content: "as committed\n",
				Lines:   []repository.BlameLine{{Hash: strings.Repeat("b", 40), Author: "Earlier", Subject: "Earlier change", Text: "as committed"}},
			},
		},
	}
	h.press(t, sectionKeys[sectionHistory])
	h.waitFor(t, "the commit files", func() bool { return len(h.app.commitFiles) > 0 })

	h.rightClick(t, "one.txt")
	h.chooseMenuItem(t, "Blame in a tab")
	document := waitForCodeDocument(t, h, "one.txt")
	h.waitFor(t, "the commit's version", func() bool { return document.blameRevision == commitHash })
	h.refresh()
	if h.app.workspaceTab != sectionHistory || h.app.blameTabCommit != commitHash || !h.app.blameTabShown {
		t.Fatalf("Blame did not open as a tab in History: tab=%d commit=%q shown=%v", h.app.workspaceTab, h.app.blameTabCommit, h.app.blameTabShown)
	}
	if document.state.Buffer.String() != "as committed\n" || !document.state.ReadOnly {
		t.Fatalf("the tab does not show the committed file read-only: %q read-only %v", document.state.Buffer.String(), document.state.ReadOnly)
	}
	if !document.blameFull || len(document.state.LineAnnotations()) != 1 {
		t.Fatalf("the commit's blame has no gutter beside its lines: full=%v annotations=%#v", document.blameFull, document.state.LineAnnotations())
	}
	if h.tester.HasText("Newer blame") {
		t.Fatal("the tab's first blame offers a way back before any line was followed")
	}
	if !h.tester.HasText("Blame-one.txt") || !h.tester.HasText("Read-only") {
		t.Fatalf("the Blame tab, its badge or its way back is missing: %q", h.texts())
	}

	// Another commit's page has no Blame tab.
	h.app.commitList.Choose(1)
	h.app.selectedCommit = 1
	h.refresh()
	h.waitFor(t, "the Blame tab dropped", func() bool { return h.app.blameTabPath == "" })
}

// What finishes reading for a document must repaint while the document is
// shown in a Blame tab, not only while it is the Editor's active file;
// otherwise the commit card's "Loading commit details…" stays on screen.
func TestCodeDocumentIsShownInABlameTab(t *testing.T) {
	h, _ := changesTestApp(t, unstagedTrackedFile())
	prepareBlameWorkspace(t, h, map[string]string{"changed.txt": "changed\n"})
	h.rightClick(t, "changed.txt")
	h.chooseMenuItem(t, "Blame")
	document := waitForCodeDocument(t, h, "changed.txt")
	if h.app.workspaceTab != sectionChanges || !h.app.codeDocumentShown(document) {
		t.Fatalf("a document in a Blame tab is not counted as shown: tab=%d", h.app.workspaceTab)
	}
	h.app.closeBlameTab()
	if h.app.codeDocumentShown(document) {
		t.Fatal("a document with no Blame tab, away from the Editor, is counted as shown")
	}
}

// Jumping from a blame's commit card into History remembers the page it left,
// and clearing the jump's filter puts the filter and the chosen commit back.
func TestGoBackFromBlameRestoresHistory(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	h.press(t, sectionKeys[sectionHistory])
	h.waitFor(t, "the commit files", func() bool { return len(h.app.commitFiles) > 0 })
	before := h.app.historyFilter.applied
	hash := commitHashAt(h.app.visibleCommits(), h.app.selectedCommit)
	h.app.rememberBlameReturn()
	// A filter the user typed is cleared the ordinary way, the way back kept.
	h.app.historyFilter.applied = repository.CommitFilter{Query: "elsewhere"}
	h.app.clearCommitFilter(sectionHistory)
	if h.app.blameReturn == nil {
		t.Fatal("clearing an ordinary filter used up the way back")
	}
	h.app.historyFilter.applied = repository.CommitFilter{Query: hash, OnlyCommit: true}
	h.app.selectedCommit = -1
	h.refresh()
	h.app.clearCommitFilter(sectionHistory)
	h.refresh()
	if h.app.blameReturn != nil || h.app.historyFilter.applied != before {
		t.Fatalf("Go back did not restore the filter: %#v", h.app.historyFilter.applied)
	}
	h.waitFor(t, "the commit chosen again", func() bool {
		return commitHashAt(h.app.visibleCommits(), h.app.selectedCommit) == hash
	})
}

// A commit's file the working tree no longer has still opens its Blame at that
// commit; the missing current copy is no read error.
func TestCommitFileBlameOpensForAFileTheWorkingTreeLacks(t *testing.T) {
	commitHash := "c2c2c2c2"
	h, calls := menuTestAppWithCalls(t)
	useRealCodeWorkspace(t, h, map[string]string{"other.txt": "x\n"})
	h.app.session = &codeBlameTestSession{
		fakeSession: fakeSession{calls: calls},
		revisions: map[string]repository.RevisionBlame{
			commitHash + "\x00one.txt": {
				Content: "as committed\n",
				Lines:   []repository.BlameLine{{Hash: strings.Repeat("b", 40), Author: "Earlier", Text: "as committed"}},
			},
		},
	}
	h.press(t, sectionKeys[sectionHistory])
	h.waitFor(t, "the commit files", func() bool { return len(h.app.commitFiles) > 0 })
	h.rightClick(t, "one.txt")
	h.chooseMenuItem(t, "Blame in a tab")
	document := waitForCodeDocument(t, h, "one.txt")
	h.waitFor(t, "the commit's version", func() bool { return document.blameRevision == commitHash })
	if document.loadError != "" || document.state.Buffer.String() != "as committed\n" {
		t.Fatalf("missing working file broke the blame: error %q content %q", document.loadError, document.state.Buffer.String())
	}
}

func TestFileHistoryDrawerBlameTabAndBack(t *testing.T) {
	for _, missing := range []bool{false, true} {
		commitHash := "c2c2c2c2"
		h, calls := menuTestAppWithCalls(t)
		files := map[string]string{"other.txt": "x\n"}
		if !missing {
			files["one.txt"] = "current\n"
		}
		useRealCodeWorkspace(t, h, files)
		openLoadedFileHistory(t, h)
		h.app.session = &codeBlameTestSession{
			fakeSession: fakeSession{calls: calls},
			lines:       []repository.BlameLine{{Hash: strings.Repeat("c", 40), Author: "Current", Text: "current"}},
			revisions: map[string]repository.RevisionBlame{
				commitHash + "\x00one.txt": {Content: "as committed\n", Lines: []repository.BlameLine{{Hash: strings.Repeat("b", 40), Author: "Earlier", Text: "as committed"}}},
			},
		}
		h.rightClick(t, "one.txt")
		h.chooseMenuItem(t, "Blame in a tab")
		document := waitForCodeDocument(t, h, "one.txt")
		t.Logf("drawer commits %q selected %d revision %q calls %v", h.app.fileHistoryCommits[0].Hash, h.app.fileHistorySelected, document.blameRevision, calls.all())
		h.waitFor(t, "the commit's version", func() bool { return document.blameRevision == commitHash })
		h.refresh()
		if !h.tester.HasText("Read-only") {
			t.Fatalf("missing=%v: no Blame tab body: %q", missing, h.texts())
		}
		// The document going away must not leave an empty pane behind.
		delete(h.app.code.documents, "one.txt")
		h.refresh()
		if h.tester.HasText("Read-only") || !h.tester.HasText("New text") {
			t.Fatalf("missing=%v: a Blame tab without its document left no diff: %q", missing, h.texts())
		}
		h.app.code.documents["one.txt"] = document
		h.refresh()
		h.tester.Click("Diff tab one.txt")
		h.refresh()
		if h.app.blameTabShown || h.app.fileHistoryDiffState == nil || h.tester.HasText("Read-only") {
			t.Fatalf("missing=%v: back to the diff shows nothing: shown=%v state=%v texts=%q", missing, h.app.blameTabShown, h.app.fileHistoryDiffState != nil, h.texts())
		}
	}
}

// A file read only to show its blame beside a diff does not offer a language
// server; only one opened in the Editor does.
func TestBlameTabDoesNotOfferALanguageServer(t *testing.T) {
	h, _ := changesTestApp(t, unstagedTrackedFile())
	prepareBlameWorkspace(t, h, map[string]string{"changed.txt": "changed\n"})
	h.app.lsp.installPrompted = nil
	h.rightClick(t, "changed.txt")
	h.chooseMenuItem(t, "Blame")
	waitForCodeDocument(t, h, "changed.txt")
	for _, profile := range languageServerProfiles {
		if h.app.lsp.installPrompted[profile.ID] {
			t.Fatalf("a Blame tab raised the %s offer", profile.ID)
		}
	}
}

// A jump out of a blame opened from the Graph comes back to the Graph with the
// same commit chosen, and History's filter put back as it was.
func TestGoBackFromBlameRestoresTheGraph(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	h.press(t, sectionKeys[sectionGraph])
	h.waitFor(t, "the commit files", func() bool { return len(h.app.commitFiles) > 0 })
	hash := commitHashAt(h.app.visibleCommits(), h.app.selectedCommit)
	before := h.app.historyFilter.applied
	h.app.rememberBlameReturn()
	h.app.historyFilter.applied = repository.CommitFilter{Query: hash, OnlyCommit: true}
	h.app.historyFilter.draft = h.app.historyFilter.applied
	h.app.setWorkspaceTab(sectionHistory)
	h.app.selectedCommit = -1
	h.app.resetCommitDetails()
	h.refresh()
	h.app.clearCommitFilter(sectionHistory)
	h.refresh()
	if h.app.workspaceTab != sectionGraph || h.app.blameReturn != nil {
		t.Fatalf("did not return to the Graph: tab=%d", h.app.workspaceTab)
	}
	if h.app.historyFilter.applied != before {
		t.Fatalf("History's filter was not put back: %#v", h.app.historyFilter.applied)
	}
	h.waitFor(t, "the commit chosen again", func() bool {
		return commitHashAt(h.app.visibleCommits(), h.app.selectedCommit) == hash
	})
	h.waitFor(t, "its files again", func() bool { return h.app.commitFilesHash == hash && len(h.app.commitFiles) > 0 })
}

// A commit's file offers its Blame both in a tab beside the diff and in the
// built-in Editor; the second opens the Editor page as it always did.
func TestCommitFileBlameCanOpenInTheBuiltInEditor(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	useRealCodeWorkspace(t, h, map[string]string{"one.txt": "current\n"})
	h.app.session = &codeBlameTestSession{
		fakeSession: fakeSession{calls: calls},
		lines:       []repository.BlameLine{{Hash: strings.Repeat("c", 40), Author: "Current", Text: "current"}},
	}
	h.press(t, sectionKeys[sectionHistory])
	h.waitFor(t, "the commit files", func() bool { return len(h.app.commitFiles) > 0 })
	h.rightClick(t, "one.txt")
	h.requireMenuLabels(t, "Open in built-in editor", "Blame in a tab", "Blame in built-in editor")
	h.chooseMenuItem(t, "Blame in built-in editor")
	waitForCodeDocument(t, h, "one.txt")
	if h.app.workspaceTab != sectionCode {
		t.Fatalf("Blame in built-in editor left tab %d open, not the Editor", h.app.workspaceTab)
	}
	if h.app.blameTabPath != "" {
		t.Fatal("Blame in built-in editor also opened a Blame tab")
	}
}

// "?" and F1 open the shortcut lists over the file-history drawer, which takes
// the window's own shortcuts while it is open.
func TestHelpKeysWorkOverTheFileHistoryDrawer(t *testing.T) {
	for _, press := range []struct {
		name string
		mods ui.Modifiers
		key  ui.Key
	}{{"?", ui.Shift, ui.KeySlash}, {"F1", 0, ui.KeyF1}} {
		h, _ := menuTestAppWithCalls(t)
		h.press(t, sectionKeys[sectionHistory])
		h.waitFor(t, "the commit files", func() bool { return len(h.app.commitFiles) > 0 })
		h.app.openFileHistory("one.txt")
		h.waitFor(t, "the drawer", func() bool { return h.app.fileHistoryOpen })
		h.refresh()
		h.tester.Key(press.mods, press.key)
		h.refresh()
		if !h.app.keybindingsOpen {
			t.Fatalf("%s did not open the shortcut list over the file-history drawer", press.name)
		}
	}
}

// Some keyboards report "?" with no key of its own, only Shift on the place of
// "/": the shortcut list still opens.
func TestHelpKeyAnswersAnUnnamedQuestionMark(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	h.press(t, sectionKeys[sectionBranches])
	h.refresh()
	if !h.app.helpKeyFromText(ui.KeyEvent{Physical: ui.KeySlash, Mods: ui.Shift}) {
		t.Fatal("the unnamed ? was not answered")
	}
	if !h.app.keybindingsOpen {
		t.Fatal("the shortcut list did not open")
	}
	h.app.keybindingsOpen = false
	if h.app.helpKeyFromText(ui.KeyEvent{Physical: ui.KeySlash}) || h.app.keybindingsOpen {
		t.Fatal("a plain / opened the shortcut list")
	}
}
