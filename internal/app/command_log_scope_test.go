package app

import (
	"slices"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

func commandLogTabTitle(tester *ui.Tester, title string) string {
	for _, node := range tester.AccessAll() {
		if node.Role == ui.RoleTab && strings.HasPrefix(node.Name, title+" (") {
			return node.Name
		}
	}
	return title
}

func openUserCommandLogForTest(t *testing.T, a *app, tester *ui.Tester) {
	t.Helper()
	a.openCommandLog()
	redraw()
	tester.Frame()
	if err := tester.Click(commandLogTabTitle(tester, "Your commands")); err != nil {
		t.Fatalf("open user command log: %v", err)
	}
	redraw()
	tester.Frame()
}

func TestCommandLogSectionsAndSearch(t *testing.T) {
	a, tester, _ := realCommandHarness(t)
	a.commandLog.Record("git rev-parse HEAD", "abc123", false)
	a.commandLog.BeginUserCommand("git status --short")("?? untracked.txt\n", false)
	a.commandLog.BeginUserCommand("git describe --tags")("v1.0.0\n", false)
	a.openCommandLog()
	redraw()
	tester.Frame()

	if !tester.HasText("Your commands") || !tester.HasText("Background Git commands") {
		t.Fatalf("missing sections: %q", tester.Texts())
	}
	if !tester.HasText("$ git rev-parse HEAD") || tester.HasText("$ git status --short") {
		t.Fatalf("default section does not contain only background Git commands: %q", tester.Texts())
	}
	if err := tester.Click(commandLogTabTitle(tester, "Your commands")); err != nil {
		t.Fatalf("switch to user commands: %v", err)
	}
	redraw()
	tester.Frame()
	if !tester.HasText("$ git status --short") || tester.HasText("$ git rev-parse HEAD") {
		t.Fatalf("user section includes the wrong entries: %q", tester.Texts())
	}
	if err := tester.Click("Search commands"); err != nil {
		t.Fatalf("focus command search: %v", err)
	}
	tester.Type("STATUS")
	redraw()
	tester.Frame()
	if !tester.HasText("$ git ") || !tester.HasText("status") {
		t.Fatalf("query did not split and highlight the match: %q", tester.Texts())
	}
	if !tester.HasText("?? untracked.txt") {
		t.Fatalf("output from a matching entry was discarded: %q", tester.Texts())
	}
	if tester.HasText("describe") {
		t.Fatalf("unmatched entries were not filtered: %q", tester.Texts())
	}
	parts := commandHighlightParts("$ git status --short", "STATUS")
	var marked strings.Builder
	for _, part := range parts {
		if part.matched {
			marked.WriteString(part.text)
		}
	}
	if marked.String() != "status" {
		t.Fatalf("matched text was not preserved: %+v", parts)
	}

	a.commandLogQuery = "no-such-command"
	redraw()
	tester.Frame()
	if !tester.HasText("No commands match your search.") {
		t.Fatalf("missing filter-empty state: %q", tester.Texts())
	}
}

func TestCommandLogEmptySectionOnlyOffersClearWhenFiltersExcludeEntries(t *testing.T) {
	a, tester, _ := realCommandHarness(t)
	a.openCommandLog()
	// Opening the log picks its default tab and time range, so choose the
	// empty "Your commands" section and clear the filters after it opens.
	a.commandLogUser = true
	a.clearCommandLogFilters()
	redraw()
	tester.Frame()
	if tester.HasText("Clear filters") || !tester.HasText("No commands in this section yet.") {
		t.Fatalf("an unfiltered empty section offers a pointless clear action: %q", tester.Texts())
	}

	a.commandLog.BeginUserCommand("git status")("clean\n", false)
	a.commandLogQuery = "no-such-command"
	redraw()
	tester.Frame()
	if !tester.HasText("No commands match your search.") || !tester.HasText("Clear filters") {
		t.Fatalf("a filter-caused empty result lost its clear action: %q", tester.Texts())
	}
}

func TestCommandLogUsesStandardOrderedTabsAndKeyboard(t *testing.T) {
	a, tester, _ := realCommandHarness(t)
	a.commandLog.Record("git rev-parse HEAD", "abc123", false)
	a.commandLog.BeginUserCommand("git status --short")("?? untracked.txt\n", false)
	a.openCommandLog()
	redraw()
	tester.Frame()

	background, found := tester.AccessByRole(ui.RoleTab, commandLogTabTitle(tester, "Background Git commands"))
	if !found {
		t.Fatalf("standard background tab is missing: %q", tester.Texts())
	}
	user, found := tester.AccessByRole(ui.RoleTab, commandLogTabTitle(tester, "Your commands"))
	if !found {
		t.Fatalf("standard user tab is missing: %q", tester.Texts())
	}
	if background.Bounds.X >= user.Bounds.X {
		t.Fatalf("command tabs are not ordered background then user: background=%+v user=%+v", background.Bounds, user.Bounds)
	}
	if !background.Selected || user.Selected {
		t.Fatalf("default tab is not background Git commands: background=%+v user=%+v", background.Selected, user.Selected)
	}
	if !tester.HasText("$ git rev-parse HEAD") {
		t.Fatal("default background tab does not show its Git entries")
	}
	if err := tester.Click(commandLogTabTitle(tester, "Your commands")); err != nil {
		t.Fatal(err)
	}
	redraw()
	tester.Frame()
	if !a.commandLogUser || !tester.HasText("$ git status --short") {
		t.Fatal("clicking the standard user tab did not select its entries")
	}
	tester.Key(0, ui.KeyLeft)
	redraw()
	tester.Frame()
	if a.commandLogUser || !tester.HasText("$ git rev-parse HEAD") {
		t.Fatal("arrow-key tab navigation did not return to background commands")
	}
}

func TestHighlightPartsPreserveTextAndMatchEveryOccurrence(t *testing.T) {
	const input = "status beside status"
	parts := commandHighlightParts(input, "status")
	var reconstructed strings.Builder
	matches := 0
	for _, part := range parts {
		reconstructed.WriteString(part.text)
		if part.matched {
			matches++
		}
	}
	if reconstructed.String() != input || matches != 2 {
		t.Fatalf("parts = %#v, reconstructed %q, matches %d", parts, reconstructed.String(), matches)
	}
}

func TestHighlightPartsRespectUnicodeBoundaries(t *testing.T) {
	parts := commandHighlightParts("Kelvin and K other text", "k")
	matches := 0
	for _, part := range parts {
		if part.matched {
			matches++
			if part.text != "K" {
				t.Fatalf("match sliced a rune or lost its casing: %q", part.text)
			}
		}
	}
	if matches != 2 {
		t.Fatalf("got %d matches, want both Kelvin signs: %+v", matches, parts)
	}
}

func TestHighlightedCommandCopiesWithoutInsertedWhitespace(t *testing.T) {
	a, tester, _ := realCommandHarness(t)
	a.commandLog.Clear()
	a.commandLog.BeginUserCommand("git remote -v")("origin  https://example.com/team/project.git\n", false)
	a.commandLogQuery = "remote"
	openUserCommandLogForTest(t, a, tester)
	a.commandLogQuery = "remote"
	redraw()
	tester.Frame()
	link, ok := tester.Find("origin  https://example.com/team/project.git")
	if !ok {
		t.Fatalf("URL is not searchable: %q", tester.Texts())
	}
	tester.ClickAt(ui.Point{X: link.X + link.W/2, Y: link.Y + link.H/2})
	redraw()
	tester.Frame()
	tester.Key(ui.Cmd, ui.KeyA)
	redraw()
	tester.Frame()
	tester.Key(ui.Cmd, ui.KeyC)
	redraw()
	tester.Frame()
	if copied := tester.Clipboard(); !strings.Contains(copied, "$ git remote -v") {
		t.Fatalf("command was not copied intact: %q", copied)
	} else if !strings.Contains(copied, "origin  https://example.com/team/project.git") {
		t.Fatalf("output was not copied intact: %q", copied)
	}
}

func TestCommandLogPublicationsCoalesceAndRecheckVisibility(t *testing.T) {
	a := newApp(&recordedOpener{})
	a.openCommandLog()
	var queued []func() bool
	a.updateChanged = func(fn func() bool) {
		queued = append(queued, fn)
	}
	logger := repository.NewCommandLog()
	a.attachRepositoryCommandLog(logger)

	logger.Record("git first", "one", false)
	logger.Record("git second", "two", false)
	if len(queued) != 1 {
		t.Fatalf("two log notifications queued %d UI publications, want 1", len(queued))
	}
	a.closeCommandLog()
	if queued[0]() {
		t.Fatal("a log closed before publication still requested a repaint")
	}
	logger.Record("git hidden", "hidden", false)
	if len(queued) != 1 {
		t.Fatal("a closed command log queued another UI publication")
	}

	a.openCommandLog()
	logger.Record("git visible", "visible", false)
	if len(queued) != 2 {
		t.Fatal("reopening the log did not allow a new UI publication")
	}
	if !queued[1]() {
		t.Fatal("a visible command-log publication did not request a repaint")
	}
}

func TestVisibleCommandLogRequestsRepaintForNewCommands(t *testing.T) {
	a := newApp(&recordedOpener{})
	updated := newUpdates()
	a.update = updated.update
	a.openCommandLog()
	invalidations := 0
	previous := a.update
	a.update = func(fn func()) {
		invalidations++
		previous(fn)
	}
	logger := repository.NewCommandLog()
	a.attachRepositoryCommandLog(logger)
	entries := logger.BeginUserCommand("printf queued-update")
	if invalidations == 0 {
		t.Fatal("a running command did not schedule a live repaint")
	}
	entries("completed", false)
	if invalidations != 1 {
		t.Fatalf("a start/completion burst queued %d repaints, want 1", invalidations)
	}
	updated.waitForUpdate(t)
	logger.Record("git status", "clean", false)
	if invalidations != 2 {
		t.Fatalf("a later visible change did not repaint; notifications = %d", invalidations)
	}
	a.closeCommandLog()
	logger.Record("git audit", "done", false)
	if got := invalidations; got != 2 {
		t.Fatalf("closed log was repainted unnecessarily: %d", got)
	}
}

// openShortcutLogForTest opens the command log on its Shortcuts section, where
// every key press that ran an action is recorded.
func openShortcutLogForTest(t *testing.T, a *app, tester *ui.Tester) {
	t.Helper()
	a.openCommandLog()
	redraw()
	tester.Frame()
	if err := tester.Click(commandLogTabTitle(tester, "Shortcuts")); err != nil {
		t.Fatalf("open the Shortcuts section: %v", err)
	}
	redraw()
	tester.Frame()
}

func TestCommandLogModalShowsAndClearsCommands(t *testing.T) {
	log := repository.NewCommandLog()
	log.Note("fatal: not a git repository")
	a := newApp(fakeOpener{result: openResult{snapshot: repository.Snapshot{
		Root:     "/work/project",
		Branch:   "main",
		Branches: []repository.Branch{{Name: "main", Head: true}},
	}}})
	h := &harness{app: a, updates: newUpdates()}
	h.tester = ui.NewTester(a.view, 1280, 800)
	t.Cleanup(h.tester.Close)
	a.update = h.updates.update
	a.path = "/work/project"
	h.open(t)
	// The fake session has no log of its own; the open keeps what the
	// session gave, so the fixture's is put in its place.
	a.commandLog = log
	entries := log.Entries()
	if len(entries) != 1 {
		t.Fatalf("fixture has %d commands, want 1", len(entries))
	}
	a.actionError = "fatal: not a git repository"
	a.actionFailure = &commandLogFailureTarget{log: log, id: entries[0].ID()}
	h.refresh()
	if !h.tester.HasText(statusErrorLine(a.actionError)) {
		t.Fatalf("fixture does not show the status-island error: %q", h.texts())
	}

	// The status bar's control opens the log.
	if err := h.tester.Click("Command log"); err != nil {
		t.Fatal(err)
	}
	if err := h.tester.Click(commandLogTabTitle(h.tester, "Background Git commands")); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.settle(t)
	texts := h.texts()
	if !slices.Contains(texts, "$ Git action") {
		t.Fatalf("the command log lists no command: %q", texts)
	}
	if !strings.Contains(strings.Join(texts, "\n"), "not a git repository") {
		t.Fatalf("the command log hides the output: %q", texts)
	}

	// Escape closes it, and Ctrl+L opens it again.
	h.press(t, ui.KeyEscape)
	if a.commandLogOpen {
		t.Fatal("Escape did not close the command log")
	}
	h.tester.Key(ui.Ctrl, ui.KeyL)
	h.refresh()
	h.settle(t)
	if !a.commandLogOpen {
		t.Fatal("Ctrl+L did not open the command log")
	}
	if err := h.tester.Click(commandLogTabTitle(h.tester, "Background Git commands")); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.settle(t)

	// Clear asks first: cancelling keeps every command.
	before := len(log.Entries())
	if err := h.tester.Click("Clear log"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if a.confirm == nil || !h.tester.HasText("Clear the command log?") {
		t.Fatalf("Clear did not ask for confirmation: %q", h.texts())
	}
	if len(log.Entries()) != before {
		t.Fatal("Clear emptied the log before it was confirmed")
	}
	a.cancelConfirm()
	h.refresh()
	if len(log.Entries()) != before {
		t.Fatal("cancelling Clear still emptied the log")
	}
	// Confirming drops the commands, and the pane says so.
	if err := h.tester.Click("Clear log"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if err := h.tester.Click("Clear"); err != nil {
		t.Fatalf("confirm Clear: %v", err)
	}
	h.refresh()
	h.settle(t)
	if entries := log.Entries(); len(entries) != 0 {
		t.Fatalf("Clear left %d commands", len(entries))
	}
	if !slices.Contains(h.texts(), "No commands in this section yet.") {
		t.Fatalf("the cleared log shows no empty state: %q", h.texts())
	}
	if a.actionError != "" || a.actionFailure != nil {
		t.Fatalf("Clear left the old failure in the status island: error=%q target=%+v", a.actionError, a.actionFailure)
	}
	if err := h.tester.Click("Done"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.tester.HasText("fatal: not a git repository") {
		t.Fatalf("the cleared command's error is still visible: %q", h.texts())
	}
}

// The log is text to keep, not a picture of it: a command or a line of
// output can be selected and copied, so Git's message can go into a ticket
// or an email without copying the whole record.
func TestCommandLogTextCanBeCopied(t *testing.T) {
	log := repository.NewCommandLog()
	log.Note("fatal: not a git repository")
	a := newApp(fakeOpener{result: openResult{snapshot: repository.Snapshot{
		Root:     "/work/project",
		Branch:   "main",
		Branches: []repository.Branch{{Name: "main", Head: true}},
	}}})
	h := &harness{app: a, updates: newUpdates()}
	h.tester = ui.NewTester(a.view, 1280, 800)
	t.Cleanup(h.tester.Close)
	a.update = h.updates.update
	a.path = "/work/project"
	h.open(t)
	a.commandLog = log

	if err := h.tester.Click("Command log"); err != nil {
		t.Fatal(err)
	}
	if err := h.tester.Click(commandLogTabTitle(h.tester, "Background Git commands")); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.settle(t)

	line, ok := h.tester.Find("fatal: not a git repository")
	if !ok {
		t.Fatalf("the log does not show the output: %q", h.texts())
	}
	// A click in the text puts the selection there; the keyboard then
	// takes the whole log, and copies what it reads.
	h.tester.ClickAt(ui.Point{X: line.X + 4, Y: line.Y + line.H/2})
	h.refresh()
	h.tester.Key(ui.Cmd, ui.KeyA)
	h.refresh()
	h.tester.Key(ui.Cmd, ui.KeyC)
	h.refresh()
	if got := h.tester.Clipboard(); !strings.Contains(got, "fatal: not a git repository") {
		t.Fatalf("copying the log put %q on the clipboard", got)
	}
}
