package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type cloneAttempt struct {
	options  repository.CloneOptions
	progress []repository.CloneProgress
}

type cloneTestOpener struct {
	fakeOpener
	started  chan cloneAttempt
	release  chan error
	cloneErr error
}

func (o *cloneTestOpener) Clone(ctx context.Context, options repository.CloneOptions, report func(repository.CloneProgress)) error {
	attempt := cloneAttempt{options: options, progress: []repository.CloneProgress{{
		Phase: "Receiving objects", Current: 3, Total: 12, Percent: 25, Fraction: 0.25, Known: true,
		Detail: "Receiving objects: 25% (3/12)",
	}}}
	o.started <- attempt
	for _, progress := range attempt.progress {
		report(progress)
	}
	if o.release != nil {
		select {
		case err := <-o.release:
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return o.cloneErr
}

func cloneTestApp(t *testing.T, opener repositoryOpener) *harness {
	t.Helper()
	a := newApp(opener)
	h := &harness{app: a, updates: newUpdates(), tester: ui.NewTester(a.view, 1280, 800)}
	t.Cleanup(h.tester.Close)
	a.update = h.updates.update
	h.refresh()
	return h
}

func TestCloneFormSuccessUsesExistingOpenPipeline(t *testing.T) {
	options, destination := cloneOptionsFixture()
	opener := &cloneTestOpener{
		fakeOpener: fakeOpener{result: openResult{snapshot: repository.Snapshot{Root: destination, Branch: "topic"}}},
		started:    make(chan cloneAttempt, 1), release: make(chan error, 1),
	}
	h := cloneTestApp(t, opener)
	h.tester.Click("Clone repository")
	h.refresh()
	if !h.app.cloneOpen {
		t.Fatal("Home entry did not open the clone form")
	}
	h.app.cloneURL = options.URL
	h.app.cloneDestination = options.Destination
	h.app.cloneBranch = options.Branch
	if err := h.tester.Click("Clone and open"); err != nil {
		t.Fatal(err)
	}
	attempt := <-opener.started
	if !reflect.DeepEqual(attempt.options, options) {
		t.Fatalf("clone options = %+v, want %+v", attempt.options, options)
	}
	h.waitFor(t, "real parsed progress", func() bool { return h.app.cloneProgress.Fraction == 0.25 })
	if h.app.state != stateCloning {
		t.Fatalf("state = %v, want cloning", h.app.state)
	}
	if !h.tester.HasText("Receiving objects") || !h.tester.HasText("25%") ||
		!h.tester.HasText("Receiving objects · 3/12") {
		t.Fatalf("parsed progress is not visible: %q", h.tester.Texts())
	}
	opener.release <- nil
	h.settle(t)
	if h.app.state != stateReady || h.app.path != destination || h.app.snapshot.Root != destination {
		t.Fatalf("successful clone did not use ordinary open: state=%v path=%q root=%q err=%q",
			h.app.state, h.app.path, h.app.snapshot.Root, h.app.errMessage)
	}
	if h.app.cloneOpen || h.app.cancelClone != nil {
		t.Fatal("successful clone left its form or cancellation active")
	}
}

func TestCloneThroughProductionWorkspaceOpener(t *testing.T) {
	options, destination := cloneOptionsFixture()
	opener := &cloneTestOpener{
		fakeOpener: fakeOpener{result: openResult{snapshot: repository.Snapshot{Root: destination, Branch: "topic"}}},
		started:    make(chan cloneAttempt, 1), release: make(chan error, 1),
	}
	workspace := newSSHWorkspaceOpener(opener)
	t.Cleanup(func() { _ = workspace.Close() })
	h := cloneTestApp(t, workspace)
	h.app.openCloneForm()
	h.app.cloneURL = options.URL
	h.app.cloneDestination = options.Destination
	h.app.cloneBranch = options.Branch
	h.app.beginClone()
	if h.app.cloneError != "" {
		t.Fatalf("the production window rejected cloning before Git started: %q", h.app.cloneError)
	}
	attempt := <-opener.started
	if !reflect.DeepEqual(attempt.options, options) {
		t.Fatalf("clone options = %+v, want %+v", attempt.options, options)
	}
	opener.release <- nil
	h.settle(t)
	if h.app.state != stateReady || h.app.path != destination {
		t.Fatalf("clone through the production opener did not open %q: state=%v path=%q error=%q", destination, h.app.state, h.app.path, h.app.cloneError)
	}
}

func TestCloneFailureReturnsEditableSanitizedForm(t *testing.T) {
	options, _ := cloneOptionsFixture()
	opener := &cloneTestOpener{started: make(chan cloneAttempt, 1), cloneErr: errors.New(
		"fatal: https://user:secret@example.com/private.git: authentication failed",
	)}
	h := cloneTestApp(t, opener)
	h.app.openCloneForm()
	h.app.cloneURL = "https://user:secret@example.com/private.git"
	h.app.cloneDestination = options.Destination
	// Production validation rejects this before Git. Invoke a syntactically
	// safe remote so this test can exercise failed Git diagnostics instead.
	h.app.cloneURL = options.URL
	h.app.beginClone()
	<-opener.started
	h.waitFor(t, "the failed clone form", func() bool { return h.app.cloneOpen })
	h.refresh()
	if h.app.state != stateEmpty || h.app.cloneError == "" {
		t.Fatalf("failure state = %v error=%q", h.app.state, h.app.cloneError)
	}
	if !h.tester.HasText("Could not clone repository") || !strings.Contains(strings.Join(h.tester.Texts(), "\n"), "authentication failed") {
		t.Fatalf("failure diagnostic is not visible: %q", h.tester.Texts())
	}
	h.app.cloneURL = "https://user:secret@example.com/private.git"
	h.app.beginClone()
	if !strings.Contains(h.app.cloneURLError, "credentials") || strings.Contains(h.app.cloneURLError, "secret") {
		t.Fatalf("credential validation was not sanitized: %q", h.app.cloneURLError)
	}
	if h.app.cloneError != "" {
		t.Fatalf("field validation also produced a duplicate form error: %q", h.app.cloneError)
	}
	if err := h.tester.Click("Remote repository URL"); err != nil {
		t.Fatal(err)
	}
	h.tester.Key(0, ui.KeyC)
	h.refresh()
	if !h.app.cloneOpen {
		t.Fatal("C inside the clone URL input closed or replaced the form")
	}
}

func TestCloneRequiredFieldsAndInlineValidation(t *testing.T) {
	opener := &cloneTestOpener{started: make(chan cloneAttempt, 1)}
	h := cloneTestApp(t, opener)
	h.app.openCloneForm()
	h.refresh()
	if !h.tester.HasText("Remote repository URL *") || !h.tester.HasText("Destination folder *") {
		t.Fatalf("required fields are not identified: %q", h.tester.Texts())
	}
	if h.tester.HasText("Remote repository URL is required.") {
		t.Fatal("an untouched form already shows validation errors")
	}

	h.app.beginClone()
	h.refresh()
	for _, want := range []string{"Remote repository URL is required.", "Destination folder is required."} {
		if !h.tester.HasText(want) {
			t.Errorf("required-field error %q is not visible: %q", want, h.tester.Texts())
		}
	}
	for _, label := range []string{"Remote repository URL", "Destination folder"} {
		info, ok := h.tester.AccessNamed(label)
		if !ok || !info.Invalid || !strings.Contains(info.Description, "required") {
			t.Errorf("%s does not expose its invalid state and error: %+v, %v", label, info, ok)
		}
	}
	if info, _ := h.tester.AccessNamed("Branch (optional)"); info.Invalid {
		t.Fatal("empty optional branch was marked invalid")
	}

	h.app.cloneURL = "https://user:secret@example.com/private.git"
	h.app.cloneDestination = "/tmp/bad\npath"
	h.app.cloneBranch = "bad\nbranch"
	h.app.beginClone()
	h.refresh()
	if !strings.Contains(h.app.cloneURLError, "credentials") || strings.Contains(h.app.cloneURLError, "secret") {
		t.Fatalf("URL validation is missing or unsafe: %q", h.app.cloneURLError)
	}
	if h.app.cloneDestinationError == "" || h.app.cloneBranchError == "" {
		t.Fatalf("invalid destination/branch lack field errors: %q / %q", h.app.cloneDestinationError, h.app.cloneBranchError)
	}
	select {
	case <-opener.started:
		t.Fatal("Git clone started despite invalid fields")
	default:
	}

	h.app.cloneURL = "https://example.com/owner/project.git"
	h.app.cloneDestination = filepath.Join(t.TempDir(), "project")
	h.app.cloneBranch = "topic"
	h.app.cloneFieldChanged()
	h.refresh()
	if h.app.cloneURLError != "" || h.app.cloneDestinationError != "" || h.app.cloneBranchError != "" {
		t.Fatalf("corrected fields retained errors: %q / %q / %q", h.app.cloneURLError, h.app.cloneDestinationError, h.app.cloneBranchError)
	}
}

func TestCloneCancelRejectsLateResultAndDoesNotOpen(t *testing.T) {
	options, _ := cloneOptionsFixture()
	opener := &cloneTestOpener{
		started: make(chan cloneAttempt, 1), release: make(chan error, 1),
		fakeOpener: fakeOpener{result: openResult{snapshot: repository.Snapshot{Root: options.Destination}}},
	}
	h := cloneTestApp(t, opener)
	h.app.openCloneForm()
	h.app.cloneURL, h.app.cloneDestination = options.URL, options.Destination
	h.app.beginClone()
	<-opener.started
	h.waitFor(t, "the in-flight clone", func() bool { return h.app.cloneProgress.Known })
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	if h.app.state != stateEmpty || h.app.cloneOpen || h.app.cancelClone != nil {
		t.Fatalf("Escape did not cancel: state=%v open=%v", h.app.state, h.app.cloneOpen)
	}
	// The fake can also finish like a process that loses a cancellation race.
	// Its completion must not reopen Home or replace the current destination.
	opener.release <- nil
	for len(h.updates.done) > 0 {
		h.updates.waitForUpdate(t)
		h.refresh()
	}
	h.refresh()
	if h.app.state != stateEmpty || h.app.path != "" || h.app.cloneProgress.Known {
		t.Fatalf("late clone result installed state: state=%v path=%q progress=%+v",
			h.app.state, h.app.path, h.app.cloneProgress)
	}
}

func TestCloneNativeParentChoiceDerivesNameAndRejectsStaleChoice(t *testing.T) {
	a := newApp(fakeOpener{})
	updates := newUpdates()
	a.update = updates.update
	a.cloneParent = filepath.Join(string(filepath.Separator), "tmp", "old")
	a.openCloneForm()
	a.cloneURL = "git@example.com:owner/project.git"
	started := make(chan mygo.OpenDialogOptions, 1)
	release := make(chan []string, 1)
	restore := chooseCloneParent
	chooseCloneParent = func(options mygo.OpenDialogOptions) ([]string, error) {
		started <- options
		return <-release, nil
	}
	t.Cleanup(func() { chooseCloneParent = restore })
	a.browseCloneParent()
	options := <-started
	if !options.Directory || !options.CreateDirectories || options.Title != "Choose clone parent folder" {
		t.Fatalf("native parent options = %+v", options)
	}
	a.closeCloneForm()
	parent := filepath.Join(string(filepath.Separator), "tmp", "new-parent")
	release <- []string{parent}
	updates.waitForUpdate(t)
	if a.cloneDestination != "" || a.cloneOpen {
		t.Fatalf("stale parent choice reopened or edited the form: %q", a.cloneDestination)
	}

	// A live choice uses the selected parent and the remote-derived name.
	a.openCloneForm()
	a.cloneURL = "git@example.com:owner/project.git"
	a.browseCloneParent()
	<-started
	release <- []string{parent}
	updates.waitForUpdate(t)
	if got, want := a.cloneDestination, filepath.Join(parent, "project"); got != want {
		t.Fatalf("destination = %q, want %q", got, want)
	}
}

// The folder can be chosen from inside its field before a URL is there, and
// typed over afterwards.
func TestCloneFolderIsChosenInsideItsField(t *testing.T) {
	h := cloneTestApp(t, &cloneTestOpener{started: make(chan cloneAttempt, 1)})
	parent := t.TempDir()
	restore := chooseCloneParent
	chooseCloneParent = func(mygo.OpenDialogOptions) ([]string, error) { return []string{parent}, nil }
	t.Cleanup(func() { chooseCloneParent = restore })
	h.app.openCloneForm()
	h.refresh()
	fieldInfo, ok := h.tester.AccessNamed("Destination folder")
	buttonInfo, found := h.tester.AccessNamed("Choose parent folder")
	field, button := fieldInfo.UnclippedBounds, buttonInfo.UnclippedBounds
	if !ok || !found || button.X < field.X || button.Y < field.Y || button.X+button.W > field.X+field.W || button.Y+button.H > field.Y+field.H {
		t.Fatalf("the button %+v is not inside the field %+v", button, field)
	}
	if err := h.tester.Click("Choose parent folder"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the folder", func() bool { return h.app.cloneDestination == parent })
	if h.app.cloneURLError != "" {
		t.Fatalf("choosing a folder complained about the URL: %q", h.app.cloneURLError)
	}
	h.app.cloneURL = "https://example.com/owner/project.git"
	h.app.updateCloneDestination()
	if want := filepath.Join(parent, "project"); h.app.cloneDestination != want {
		t.Fatalf("destination = %q, want %q", h.app.cloneDestination, want)
	}
}

func TestCloneHotkeyOnlyOnHomeOutsideTextInputsAndHelp(t *testing.T) {
	a := newApp(fakeOpener{})
	tt := ui.NewTester(a.view, 1280, 800)
	t.Cleanup(tt.Close)
	redraw()
	tt.Frame()
	// The repository path starts focused, so an ordinary C belongs to it.
	tt.Key(0, ui.KeyC)
	redraw()
	tt.Frame()
	if a.cloneOpen {
		t.Fatal("C opened clone form while repository path accepted text")
	}
	tt.ClickAt(ui.Point{X: 10, Y: 790}) // focus no text control, still Home
	tt.Key(0, ui.KeyC)
	redraw()
	tt.Frame()
	if !a.cloneOpen {
		t.Fatal("C did not open the clone form on Home outside text input")
	}
	tt.Key(0, ui.KeyEscape)
	redraw()
	tt.Frame()
	if a.cloneOpen {
		t.Fatal("Escape did not close the clone form")
	}
	tt.Key(ui.Shift, ui.KeySlash)
	redraw()
	tt.Frame()
	text := strings.Join(tt.Texts(), " ")
	for _, want := range []string{"Home", "C", "Clone a remote repository", "Cancel cloning"} {
		if !strings.Contains(text, want) {
			t.Errorf("Home help is missing %q: %v", want, tt.Texts())
		}
	}
}

func TestCloneFormAndProgressIntegrateWithFormLifecycle(t *testing.T) {
	a := newApp(fakeOpener{})
	a.openCloneForm()
	if !a.anyFormOpen() || !a.modalOpen() {
		t.Fatal("clone form is not part of modal keyboard ownership")
	}
	a.closeAllForms()
	if a.cloneOpen || a.anyFormOpen() {
		t.Fatal("closeAllForms left the clone form open")
	}
	a.openCloneForm()
	a.cloneURL = "https://example.com/owner/project.git"
	a.cloneDestination = filepath.Join(t.TempDir(), "project")
	a.state = stateCloning
	ctx, cancel := context.WithCancel(context.Background())
	a.cancelClone = cancel
	a.cancelCloneOperation()
	if a.state != stateEmpty || a.modalOpen() {
		t.Fatal("canceling clone left modal state")
	}
	select {
	case <-ctx.Done():
	default:
		t.Fatal("canceling clone did not cancel its Git context")
	}
}

func TestCloneFormPassesSpeedOptionsToGit(t *testing.T) {
	options, destination := cloneOptionsFixture()
	opener := &cloneTestOpener{
		fakeOpener: fakeOpener{result: openResult{snapshot: repository.Snapshot{Root: destination, Branch: "topic"}}},
		started:    make(chan cloneAttempt, 1),
	}
	h := cloneTestApp(t, opener)
	h.app.openCloneForm()
	h.refresh()
	if !h.tester.HasText("Clone mode") || h.tester.HasText("Commits to fetch") {
		t.Fatal("clone form should show the mode and hide the depth until Shallow is chosen")
	}
	h.app.cloneURL, h.app.cloneDestination, h.app.cloneBranch = options.URL, options.Destination, options.Branch
	h.app.cloneModeChoice = tr(cloneModeLabels[repository.CloneShallow])
	h.app.cloneDepth = "0"
	h.refresh()
	if !h.tester.HasText("Commits to fetch") {
		t.Fatal("Shallow mode did not show the depth field")
	}
	h.app.beginClone()
	if h.app.cloneDepthError == "" || h.app.state == stateCloning {
		t.Fatal("a zero shallow depth started a clone")
	}
	h.app.cloneDepth = "25"
	h.app.cloneSingleBranch = true
	h.app.cloneSparse = "../outside"
	h.app.beginClone()
	if h.app.cloneSparseError == "" || h.app.state == stateCloning {
		t.Fatal("an unsafe sparse folder started a clone")
	}
	h.app.cloneSparse = "app, docs/api"
	h.app.beginClone()
	attempt := <-opener.started
	options.Mode, options.Depth, options.SingleBranch = repository.CloneShallow, 25, true
	options.SparsePaths = []string{"app", "docs/api"}
	if !reflect.DeepEqual(attempt.options, options) {
		t.Fatalf("clone options = %+v, want %+v", attempt.options, options)
	}
}

// Home starts with its folder path focused: the ? key opens the shortcut help
// while nothing is typed in it, and is text once something is.
func TestQuestionMarkOpensHelpFromTheEmptyHomePath(t *testing.T) {
	a := newApp(fakeOpener{})
	tt := ui.NewTester(a.view, 1280, 800)
	t.Cleanup(tt.Close)
	redraw()
	tt.Frame()
	if !a.textFocused() {
		t.Fatal("the folder path does not start focused")
	}
	tt.Key(ui.Shift, ui.KeySlash)
	redraw()
	tt.Frame()
	if !a.keybindingsOpen || a.path != "" {
		t.Fatalf("? did not open the help from the empty path: open=%v path=%q", a.keybindingsOpen, a.path)
	}
	a.closeKeybindings()
	a.pickerPathFocus.Focus()
	redraw()
	tt.Frame()
	tt.Type("a?")
	redraw()
	tt.Frame()
	if a.keybindingsOpen || a.path != "a?" {
		t.Fatalf("? while typing a path was not text: open=%v path=%q", a.keybindingsOpen, a.path)
	}
}

// The depth field starts empty with 1 as its hint, so typing a number gives
// that number, and leaving it empty clones one commit.
func TestCloneDepthStartsEmptyAndEmptyMeansOne(t *testing.T) {
	h := cloneTestApp(t, &cloneTestOpener{fakeOpener: fakeOpener{}, started: make(chan cloneAttempt, 1)})
	h.app.openCloneForm()
	if h.app.cloneDepth != "" {
		t.Fatalf("depth starts as %q, want empty", h.app.cloneDepth)
	}
	h.app.cloneModeChoice = tr(cloneModeLabels[repository.CloneShallow])
	if depth, ok := h.app.validateCloneDepthField(); !ok || depth != 1 {
		t.Fatalf("empty depth = %d, %v; want 1, true", depth, ok)
	}
}

func TestCloneShowsSizeTimeAndGitOutput(t *testing.T) {
	h := cloneTestApp(t, fakeOpener{})
	a := h.app
	a.state, a.cloneElapsed = stateCloning, "42s"
	add := func(line repository.CloneProgress) {
		a.addCloneOutput(line)
		if line.Phase != "" {
			a.cloneProgress = line
		}
	}
	add(repository.CloneProgress{Detail: "Cloning into 'x'..."})
	for _, percent := range []int{10, 20} {
		add(repository.CloneProgress{Phase: "Receiving objects", Percent: percent, Known: true, Size: "4.48 MiB", Speed: "8.77 MiB/s",
			Detail: fmt.Sprintf("Receiving objects: %d%%", percent)})
	}
	h.refresh()
	for _, want := range []string{"20% · 4.48 MiB · 8.77 MiB/s", "Elapsed: 42s"} {
		if !h.tester.HasText(want) {
			t.Errorf("%q is not shown: %q", want, h.tester.Texts())
		}
	}
	output := "Cloning into 'x'...\nReceiving objects: 20%"
	if h.tester.HasText(output) {
		t.Error("the output shows before it is asked for")
	}
	if err := h.tester.Click("Show Git output"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !h.tester.HasText(output) {
		t.Errorf("no output: %q", h.tester.Texts())
	}
	for i := range 2 * cloneOutputLines {
		add(repository.CloneProgress{Detail: fmt.Sprint(i)})
	}
	if len(a.cloneOutput) != cloneOutputLines || a.cloneOutput[cloneOutputLines-1].Detail != fmt.Sprint(2*cloneOutputLines-1) {
		t.Errorf("%d lines are kept", len(a.cloneOutput))
	}
}

// partialCloneOpener leaves a folder behind when it is stopped, as Git does.
type partialCloneOpener struct {
	fakeOpener
	started chan struct{}
}

func (o partialCloneOpener) Clone(ctx context.Context, options repository.CloneOptions, _ func(repository.CloneProgress)) error {
	if err := os.MkdirAll(filepath.Join(options.Destination, ".git"), 0o700); err != nil {
		return err
	}
	close(o.started)
	<-ctx.Done()
	return ctx.Err()
}

func TestCancelledCloneOffersToTrashWhatItLeft(t *testing.T) {
	before := moveToTrash
	t.Cleanup(func() { moveToTrash = before })
	for _, test := range []struct {
		name            string
		existed, change bool
	}{{name: "made by the clone"}, {name: "there before", existed: true}, {name: "used since", change: true}} {
		t.Run(test.name, func(t *testing.T) {
			var trashed []string
			moveToTrash = func(path string) error { trashed = append(trashed, path); return nil }
			opener := partialCloneOpener{started: make(chan struct{})}
			h := cloneTestApp(t, opener)
			a := h.app
			destination := filepath.Join(t.TempDir(), "project")
			if test.existed {
				if err := os.Mkdir(destination, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			a.openCloneForm()
			a.cloneURL, a.cloneDestination = "https://example.com/owner/project.git", destination
			a.beginClone()
			<-opener.started
			a.cancelCloneOperation()
			if test.existed {
				h.updates.waitForUpdate(t)
				if len(a.pendingToasts) != 0 {
					t.Fatalf("offers to trash the user's own folder: %+v", a.pendingToasts)
				}
				return
			}
			h.waitFor(t, "the notice", func() bool { return len(a.pendingToasts) == 1 || h.tester.HasText("Clone cancelled") })
			info, err := os.Lstat(destination)
			if err != nil {
				t.Fatal(err)
			}
			if test.change {
				later := info.ModTime().Add(time.Minute)
				if err := os.Chtimes(destination, later, later); err != nil {
					t.Fatal(err)
				}
			}
			a.pendingToasts = nil
			a.trashUnfinishedClone(destination, info)
			h.updates.waitForUpdate(t)
			if want := !test.change; (len(trashed) == 1 && trashed[0] == destination) != want {
				t.Fatalf("trashed %q", trashed)
			}
		})
	}
}
