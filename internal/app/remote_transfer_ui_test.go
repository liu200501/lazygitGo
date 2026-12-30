package app

import (
	"context"
	"errors"
	"fmt"
	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	mygotransfer "github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/transfer"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

type remoteTransferUITestSession struct {
	fakeSession
	client *sshworkspace.Client
}

func (s remoteTransferUITestSession) SSHClient() *sshworkspace.Client { return s.client }

func newRemoteTransferUITestApp(t *testing.T) (*app, *updates) {
	t.Helper()
	a := newApp(fakeOpener{})
	updated := newUpdates()
	a.update = updated.update
	a.state = stateReady
	a.generation = 7
	a.location = workspace.Location{Kind: workspace.SSH, ProfileID: "server", Root: "/srv/repo"}
	a.snapshot.Root = "/srv/repo"
	a.session = remoteTransferUITestSession{client: &sshworkspace.Client{}}
	t.Cleanup(func() {
		a.shutdownRemoteTransfers()
		waitForRemoteTransferClose()
	})
	return a, updated
}

func TestRemoteTransferManagerIsLazyAndClosedOnceWithStaleCompletionIgnored(t *testing.T) {
	a, updated := newRemoteTransferUITestApp(t)
	if a.remoteTransfers.manager != nil {
		t.Fatal("a remote manager was created before the first transfer")
	}
	originalClose := closeRemoteTransferManager
	closed := make(chan *transfer.Manager, 2)
	closeRemoteTransferManager = func(manager *transfer.Manager) {
		closed <- manager
		originalClose(manager)
	}
	t.Cleanup(func() { closeRemoteTransferManager = originalClose })

	manager, generation, _, err := a.remoteTransferManager()
	if err != nil {
		t.Fatal(err)
	}
	updated.waitForUpdate(t) // Run the manager's initial subscription snapshot.
	again, againGeneration, _, err := a.remoteTransferManager()
	if err != nil {
		t.Fatal(err)
	}
	if again != manager || againGeneration != generation {
		t.Fatal("one workspace generation did not reuse its manager")
	}
	a.shutdownRemoteTransfers()
	a.shutdownRemoteTransfers()
	select {
	case got := <-closed:
		if got != manager {
			t.Fatal("the wrong workspace manager was closed")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("manager close did not run")
	}
	select {
	case <-closed:
		t.Fatal("the same manager was closed twice")
	default:
	}

	before := len(a.pendingToasts)
	a.completeRemoteTransfer(manager, generation, transfer.Result{ID: 1, Status: transfer.StatusFailed}, "upload", nil, "", nil)
	updated.waitForUpdate(t)
	if len(a.pendingToasts) != before {
		t.Fatal("a completion from the closed session published a notification")
	}
}

func TestRemoteTransferNotificationsKeepIdentityAndTerminalActions(t *testing.T) {
	a, updated := newRemoteTransferUITestApp(t)
	manager, generation, _, err := a.remoteTransferManager()
	if err != nil {
		t.Fatal(err)
	}
	updated.waitForUpdate(t)
	job := a.ensureRemoteTransferJob(12, "download", nil, "", []string{"/tmp/report.zip"})
	a.publishRemoteTransfer(manager, generation, job, transfer.Result{
		ID: 12, Status: transfer.StatusRunning, TotalItems: 3, TotalBytes: 200, CompletedBytes: 50,
	})
	if len(a.pendingToasts) != 1 {
		t.Fatalf("active notifications = %d, want 1", len(a.pendingToasts))
	}
	active := a.pendingToasts[0]
	if active.id != a.remoteTransfers.toastPrefix+":12" || a.remoteTransfers.toastPrefix == "" {
		t.Fatalf("notification identity = %q, want one stable ID for this workspace batch", active.id)
	}
	if !strings.HasSuffix(active.id, ":12") || active.action != "Cancel" || active.timeout != -1 {
		t.Fatalf("active toast = %+v", active)
	}
	if !strings.Contains(active.description, "25%") {
		t.Fatalf("progress description = %q, want byte progress", active.description)
	}

	a.pendingToasts = nil
	a.publishRemoteTransfer(manager, generation, job, transfer.Result{
		ID: 12, Status: transfer.StatusPartial, TotalItems: 3, CompletedItems: 1,
		SkippedItems: 1, FailedItems: 1, TotalBytes: 200, CompletedBytes: 50,
		Errors: []transfer.ItemError{{ItemIndex: 2, Err: context.DeadlineExceeded}},
	})
	terminal := a.pendingToasts[0]
	if terminal.id != active.id {
		t.Fatalf("terminal ID %q replaced active ID %q", terminal.id, active.id)
	}
	if terminal.action != "Retry" || terminal.kind != "error" {
		t.Fatalf("partial toast = %+v", terminal)
	}
	if !strings.Contains(terminal.description, "1 completed") ||
		!strings.Contains(terminal.description, "1 skipped") ||
		!strings.Contains(terminal.description, "1 failed") ||
		!strings.Contains(terminal.description, "50 B of 200 B") {
		t.Fatalf("partial description = %q", terminal.description)
	}
	var actions []string
	for _, action := range terminal.moreActions {
		actions = append(actions, action.label)
	}
	if !reflect.DeepEqual(actions, []string{"Details", "Reveal"}) {
		t.Fatalf("terminal actions = %v", actions)
	}

	// A duplicate terminal snapshot cannot stack a second final toast.
	a.pendingToasts = nil
	a.publishRemoteTransfer(manager, generation, job, job.result)
	if len(a.pendingToasts) != 0 {
		t.Fatal("terminal result was notified more than once")
	}
}

func TestRemoteTransferDuplicateProgressDoesNotRebuildNotification(t *testing.T) {
	a, updated := newRemoteTransferUITestApp(t)
	manager, generation, _, err := a.remoteTransferManager()
	if err != nil {
		t.Fatal(err)
	}
	updated.waitForUpdate(t)
	a.ensureRemoteTransferJob(12, "upload", nil, "/srv/repo", nil)
	result := transfer.Result{
		ID: 12, Status: transfer.StatusRunning, TotalItems: 2,
		TotalBytes: 200, CompletedBytes: 50,
	}
	snapshot := transfer.Snapshot{Jobs: []transfer.Result{result}}
	a.applyRemoteTransferSnapshot(manager, generation, snapshot)
	if len(a.pendingToasts) != 1 {
		t.Fatalf("initial progress produced %d notifications, want 1", len(a.pendingToasts))
	}
	first := a.pendingToasts[0]
	a.applyRemoteTransferSnapshot(manager, generation, snapshot)
	if len(a.pendingToasts) != 1 {
		t.Fatalf("duplicate progress rebuilt the toast: %d notifications", len(a.pendingToasts))
	}
	if got := a.pendingToasts[0]; got.id != first.id || got.title != first.title || got.description != first.description {
		t.Fatal("duplicate progress replaced the visible progress toast")
	}
}

func TestRemoteTransferProgressCoalescesLatestSnapshot(t *testing.T) {
	originalSchedule := scheduleRemoteTransferProgress
	t.Cleanup(func() { scheduleRemoteTransferProgress = originalSchedule })
	type scheduled struct {
		delay time.Duration
		run   func()
	}
	var pending []scheduled
	cancels := 0
	scheduleRemoteTransferProgress = func(delay time.Duration, run func()) func() bool {
		pending = append(pending, scheduled{delay: delay, run: run})
		return func() bool { cancels++; return true }
	}

	a, updated := newRemoteTransferUITestApp(t)
	manager, generation, _, err := a.remoteTransferManager()
	if err != nil {
		t.Fatal(err)
	}
	updated.waitForUpdate(t)
	a.ensureRemoteTransferJob(12, "upload", nil, "/srv/repo", nil)
	progress := func(bytes int64) transfer.Snapshot {
		return transfer.Snapshot{Jobs: []transfer.Result{{
			ID: 12, Status: transfer.StatusRunning, TotalItems: 1,
			TotalBytes: 200, CompletedBytes: bytes,
		}}}
	}
	// Start the first progress publication after an idle window so it is
	// immediate; subsequent updates in this test belong to the rate gate.
	a.remoteTransfers.snapshotMu.Lock()
	a.remoteTransfers.lastSnapshot = time.Time{}
	a.remoteTransfers.snapshotMu.Unlock()
	a.queueRemoteTransferSnapshot(manager, generation, progress(10))
	updated.waitForUpdate(t)
	if len(a.pendingToasts) != 1 {
		t.Fatalf("initial progress produced %d toasts, want 1", len(a.pendingToasts))
	}

	a.queueRemoteTransferSnapshot(manager, generation, progress(20))
	a.queueRemoteTransferSnapshot(manager, generation, progress(30))
	if len(pending) != 1 || pending[0].delay <= 0 || pending[0].delay > remoteTransferProgressInterval {
		t.Fatalf("progress schedules = %+v, want one delay in (0, %s]", pending, remoteTransferProgressInterval)
	}
	if updated.flushPending() {
		t.Fatal("rate-limited progress bypassed the scheduler and reached the UI queue")
	}
	run := pending[0].run
	pending = nil
	run()
	updated.waitForUpdate(t)
	if len(a.pendingToasts) != 1 || !strings.Contains(a.pendingToasts[0].description, "30 B") ||
		strings.Contains(a.pendingToasts[0].description, "20 B") {
		t.Fatalf("coalesced progress = %+v, want only the latest 30-byte snapshot", a.pendingToasts)
	}

	a.queueRemoteTransferSnapshot(manager, generation, progress(40))
	if len(pending) != 1 {
		t.Fatal("the next progress window was not scheduled")
	}
	a.queueRemoteTransferSnapshot(manager, generation, transfer.Snapshot{Jobs: []transfer.Result{{
		ID: 12, Status: transfer.StatusSucceeded, TotalItems: 1,
		CompletedItems: 1, TotalBytes: 200, CompletedBytes: 200,
	}}})
	updated.waitForUpdate(t)
	if cancels == 0 {
		t.Fatal("terminal completion did not cancel delayed progress")
	}
	if len(a.pendingToasts) != 2 || !strings.Contains(a.pendingToasts[1].description, "1 completed") {
		t.Fatalf("terminal completion was not published immediately: %+v", a.pendingToasts)
	}
	pending[0].run() // A canceled timer that still fires is stale and harmless.
	if updated.flushPending() {
		t.Fatal("a canceled timer published stale progress")
	}
}

func TestRemoteTransferTextTranslatesStaticFormatsButNotErrors(t *testing.T) {
	const payload = "server supplied transfer failure"
	stubScopedTranslationCatalog(t, map[string]string{
		"%d of %d items":       "%d / %d translated items",
		"%s · %d%% · %s of %s": "%s | %d%% | %s / %s",
		"%d completed":         "translated completed %d",
		"%d skipped":           "translated skipped %d",
		"%d failed":            "translated failed %d",
		"failed":               "translated status failed",
		"Status: %s\n":         "Translated status: %s\n",
		"Items: %d total, %d completed, %d skipped, %d failed\n": "Translated items: %d, %d, %d, %d\n",
		"Bytes: %s of %s\n":        "Translated bytes: %s / %s\n",
		"Remote destination: %s\n": "Translated remote: %s\n",
		"Local source: %s\n":       "Translated source: %s\n",
		"Local output: %s\n":       "Translated output: %s\n",
		"transfers are available only in an open SSH workspace": "translated unavailable transfers",
		payload: "must not be used",
	})
	if _, _, _, err := (&app{}).remoteTransferManager(); err == nil || err.Error() != "translated unavailable transfers" {
		t.Fatalf("manager availability error = %v", err)
	}
	job := &remoteTransferJob{
		kind: "upload", localSources: []string{"/local/source"}, localOutputs: []string{"/local/output"},
		remoteDirectory: "/remote/destination",
		result: transfer.Result{
			Status: transfer.StatusFailed, TotalItems: 3, CompletedItems: 1, SkippedItems: 1, FailedItems: 1,
			CompletedBytes: 50, TotalBytes: 200, Err: errors.New(payload),
		},
	}
	if got, want := remoteTransferProgressDescription(job, job.result), "3 / 3 translated items | 25% | 50 B / 200 B"; got != want {
		t.Fatalf("progress = %q, want %q", got, want)
	}
	terminal := remoteTransferTerminalDescription(job.result)
	for _, want := range []string{"translated completed 1", "translated skipped 1", "translated failed 1", payload} {
		if !strings.Contains(terminal, want) {
			t.Errorf("terminal description %q does not contain %q", terminal, want)
		}
	}
	if strings.Contains(terminal, "must not be used") {
		t.Fatalf("transfer error was treated as a translation key: %q", terminal)
	}
	details := remoteTransferJobDetails(job)
	for _, want := range []string{
		"Translated status: translated status failed", "Translated items: 3, 1, 1, 1",
		"Translated bytes: 50 B / 200 B", "Translated remote: /remote/destination",
		"Translated source: /local/source", "Translated output: /local/output", payload,
	} {
		if !strings.Contains(details, want) {
			t.Errorf("details %q do not contain %q", details, want)
		}
	}
	if strings.Contains(details, "must not be used") {
		t.Fatalf("detail error was treated as a translation key: %q", details)
	}
}

func TestRemoteTransferToastsUseRealCatalogsAcrossStates(t *testing.T) {
	t.Cleanup(func() { currentLanguage = defaultLanguage })
	for _, choice := range languageChoices[1:] {
		t.Run(choice.Code, func(t *testing.T) {
			currentLanguage = choice.Code
			catalog := i18n.Catalog(choice.Code)
			translate := func(key string) string {
				t.Helper()
				value := catalog[key]
				if value == "" {
					t.Errorf("%s has no real-catalog translation for remote-transfer toast %q", choice.Code, key)
					return key
				}
				return value
			}
			a, updated := newRemoteTransferUITestApp(t)
			manager, generation, _, err := a.remoteTransferManager()
			if err != nil {
				t.Fatal(err)
			}
			updated.waitForUpdate(t)
			states := []struct {
				name        string
				status      transfer.Status
				cancelling  bool
				titleFormat string
			}{
				{name: "queued", status: transfer.StatusQueued, titleFormat: "%s queued"},
				{name: "running", status: transfer.StatusRunning, titleFormat: "%s in progress"},
				{name: "cancelling", status: transfer.StatusRunning, cancelling: true, titleFormat: "Cancelling %s"},
				{name: "completed", status: transfer.StatusSucceeded, titleFormat: "%s complete"},
				{name: "partial", status: transfer.StatusPartial, titleFormat: "%s partially completed"},
				{name: "failed", status: transfer.StatusFailed, titleFormat: "%s failed"},
				{name: "cancelled", status: transfer.StatusCancelled, titleFormat: "%s cancelled"},
			}
			const payload = "server supplied transfer failure"
			id := transfer.ID(100)
			for _, kind := range []string{"upload", "download"} {
				base := "Upload"
				if kind == "download" {
					base = "Download"
				}
				for _, state := range states {
					t.Run(kind+"/"+state.name, func(t *testing.T) {
						id++
						argument := translate(base)
						if state.cancelling {
							argument = strings.ToLower(argument)
						}
						wantTitle := fmt.Sprintf(translate(state.titleFormat), argument)
						var outputs []string
						if kind == "download" {
							outputs = []string{"/tmp/report.zip"}
						}
						job := a.ensureRemoteTransferJob(id, kind, nil, "", outputs)
						job.cancelling = state.cancelling
						result := transfer.Result{ID: id, Status: state.status, TotalItems: 2, CompletedItems: 1}
						if state.status == transfer.StatusFailed {
							result.Err = errors.New(payload)
						}
						a.pendingToasts = nil
						a.publishRemoteTransfer(manager, generation, job, result)
						if len(a.pendingToasts) != 1 {
							t.Fatalf("published %d toasts, want 1", len(a.pendingToasts))
						}
						toast := a.pendingToasts[0]
						if toast.title != wantTitle {
							t.Errorf("toast title = %q, want %q", toast.title, wantTitle)
						}
						wantAction := translate("Cancel")
						var wantMore []string
						if state.status.Terminal() {
							switch state.status {
							case transfer.StatusPartial, transfer.StatusFailed, transfer.StatusCancelled:
								wantAction = translate("Retry")
								wantMore = append(wantMore, translate("Details"))
								if kind == "download" {
									wantMore = append(wantMore, translate("Reveal"))
								}
							case transfer.StatusSucceeded:
								if kind == "download" {
									wantAction = translate("Reveal")
									wantMore = []string{translate("Details")}
								} else {
									wantAction = translate("Details")
								}
							}
						}
						if toast.action != wantAction {
							t.Errorf("toast action = %q, want %q", toast.action, wantAction)
						}
						var gotMore []string
						for _, action := range toast.moreActions {
							gotMore = append(gotMore, action.label)
						}
						if !reflect.DeepEqual(gotMore, wantMore) {
							t.Errorf("secondary actions = %q, want %q", gotMore, wantMore)
						}
						if state.status == transfer.StatusFailed && !strings.Contains(toast.description, payload) {
							t.Errorf("dynamic transfer error was not preserved verbatim: %q", toast.description)
						}
					})
				}
			}
		})
	}
}

func TestRemoteTransferCollisionIsAsynchronousNativeBatchChoice(t *testing.T) {
	a, updated := newRemoteTransferUITestApp(t)
	manager, generation, _, err := a.remoteTransferManager()
	if err != nil {
		t.Fatal(err)
	}
	originalMessage := showRemoteTransferMessage
	asked := make(chan mygo.MessageOptions, 1)
	showRemoteTransferMessage = func(options mygo.MessageOptions) (mygo.MessageResult, error) {
		asked <- options
		return mygo.MessageResult{Button: 1, CheckboxChecked: true}, nil
	}
	t.Cleanup(func() { showRemoteTransferMessage = originalMessage })

	choice := make(chan transfer.CollisionChoice, 1)
	id, err := manager.Enqueue(transfer.Batch{
		Items: []transfer.Item{{Source: "/remote/a", Destination: "/local/a"}},
		Operation: func(ctx context.Context, request transfer.OperationRequest) error {
			resolved, err := request.ResolveCollision(ctx)
			if err != nil {
				return err
			}
			choice <- resolved
			return nil
		},
		OnCollision: func(prompt transfer.CollisionPrompt) {
			a.presentRemoteTransferCollision(manager, generation, prompt)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var options mygo.MessageOptions
	for {
		select {
		case options = <-asked:
			goto collisionShown
		default:
			updated.waitForUpdate(t)
		}
	}

collisionShown:
	if !reflect.DeepEqual(options.Buttons, []string{"Skip", "Overwrite", "Cancel"}) || options.CheckboxLabel != "Apply to all" {
		t.Fatalf("collision options = %+v", options)
	}
	select {
	case got := <-choice:
		if got.Decision != transfer.CollisionOverwrite || !got.ApplyToAll {
			t.Fatalf("collision choice = %+v", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("worker remained blocked after the asynchronous answer")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	result, err := manager.Result(ctx, id)
	if err != nil || result.Status != transfer.StatusSucceeded {
		t.Fatalf("collision result = %+v, %v", result, err)
	}
	// Retire the answered collision on the UI goroutine. The retire callback may
	// already have run while the loop above waited for the question, so wait on
	// the state rather than for one more wakeup that may never come.
	for len(a.remoteTransfers.prompts) != 0 {
		updated.waitForUpdate(t)
	}
}

func TestRemoteNativeDropPassesFilesAndFoldersToRemoteFolder(t *testing.T) {
	a, updated := newRemoteTransferUITestApp(t)
	originalEnqueue := enqueueRemoteUploadForUI
	type uploadCall struct {
		sources     []string
		destination string
	}
	called := make(chan uploadCall, 1)
	enqueueRemoteUploadForUI = func(_ *transfer.Manager, _ *sshworkspace.Client, sources []string, destination string, _ func(transfer.CollisionPrompt), _ func(transfer.Result)) (transfer.ID, error) {
		called <- uploadCall{append([]string(nil), sources...), destination}
		return 9, nil
	}
	t.Cleanup(func() { enqueueRemoteUploadForUI = originalEnqueue })

	root := t.TempDir()
	sources := []string{filepath.Join(root, "note.txt"), filepath.Join(root, "folder")}
	data, err := mygotransfer.FileData(sources...)
	if err != nil {
		t.Fatal(err)
	}
	a.receiveWorkspaceTransferDrop(data, "src")
	select {
	case got := <-called:
		if !reflect.DeepEqual(got.sources, sources) || got.destination != "/srv/repo/src" {
			t.Fatalf("upload drop = %+v", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("native file/folder drop was not enqueued")
	}
	for a.remoteTransfers.jobs[9] == nil {
		updated.waitForUpdate(t)
	}

	local := newApp(fakeOpener{})
	local.state = stateReady
	local.location = workspace.Location{Kind: workspace.Local, Root: root}
	local.receiveRemoteTransferDrop(data, "src")
	select {
	case got := <-called:
		t.Fatalf("local workspace accepted a remote upload: %+v", got)
	default:
	}
}

func TestRemoteFolderDownloadChoosesLocalZIPName(t *testing.T) {
	a, updated := newRemoteTransferUITestApp(t)
	originalChoose := chooseRemoteTransferSavePath
	asked := make(chan mygo.SaveDialogOptions, 1)
	chooseRemoteTransferSavePath = func(options mygo.SaveDialogOptions) (string, error) {
		asked <- options
		return "", nil
	}
	t.Cleanup(func() { chooseRemoteTransferSavePath = originalChoose })

	a.beginRemoteDownload("docs", true)
	select {
	case options := <-asked:
		if options.DefaultPath != "docs.zip" || strings.HasPrefix(options.DefaultPath, "/srv/") {
			t.Fatalf("folder download destination = %q", options.DefaultPath)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("folder download did not choose a local destination")
	}
	updated.waitForUpdate(t) // cancelled native save performs no enqueue
}

func TestLaunchPathPreservesSSHWorkspaceURI(t *testing.T) {
	const remote = "ssh://Build_7/srv/git/my%20project"
	if got := launchPath([]string{"-psn_0_12345", remote}); got != remote {
		t.Fatalf("SSH launch path = %q, want unchanged URI %q", got, remote)
	}
}

func TestShellCloseWaitsForRemoteSaveBeforeTransferAndSessionTeardown(t *testing.T) {
	s := newShell(pathOpener{})
	updated := newUpdates()
	s.update = updated.update
	s.invalidate = func() {}
	s.start("")
	page := readyShellTab(s, "/srv/repo")
	a := page.app
	a.location = workspace.Location{Kind: workspace.SSH, ProfileID: "test", Root: "/srv/repo"}
	a.snapshot.Root = "/srv/repo"
	session := &shutdownTrackingSession{}
	a.session = session
	client := newRemoteTestClient()
	filename := "/srv/repo/note.txt"
	client.infos[filename] = remoteTestRegular(filename, "original", 1)
	client.contents[filename] = []byte("original")
	state := &editor.State{Buffer: editor.NewBuffer("original")}
	state.Insert("unsaved")
	a.fileEditing = true
	a.fileEditKey = "note.txt"
	a.fileEditState = state
	a.code.remoteFileEdit.client = client
	a.code.remoteFileEdit.stamp = stampRemoteFile(client.infos[filename])
	a.code.remoteFileEdit.stampKnown = true
	manager := transfer.NewManager()
	a.remoteTransfers.manager = manager
	t.Cleanup(func() {
		a.shutdownRemoteTransfers()
		waitForRemoteTransferClose()
	})

	// Other updates come in between, as from reading the terminals.
	until := func(what string, done func() bool) {
		t.Helper()
		for end := time.Now().Add(10 * time.Second); !done(); time.Sleep(time.Millisecond) {
			if updated.flushPending(); time.Now().After(end) {
				t.Fatalf("waited too long for %s", what)
			}
		}
	}
	client.writeFile = func(string, []byte, os.FileMode) error {
		return errors.New("remote disk full")
	}
	s.closeTab(page)
	until("the save to fail", func() bool { return !a.code.shutdown.running })
	if s.indexOf(page) < 0 || a.session != session || a.state != stateReady || !state.Buffer.Modified() {
		t.Fatal("failed remote save removed the tab, reset the editor, or closed the session")
	}
	if closes := session.closes.Load(); closes != 0 || manager.Snapshot().Closed {
		t.Fatalf("failed save started final teardown: session closes=%d manager closed=%v", closes, manager.Snapshot().Closed)
	}

	client.writeFile = nil
	state.Insert(" after correcting the remote failure")
	s.closeTab(page)
	until("the page to close", func() bool { return s.indexOf(page) < 0 })
	waitForRemoteTransferClose()
	if s.indexOf(page) >= 0 || len(s.tabs) != 1 || s.activeTab().repository() {
		t.Fatalf("successful save did not leave the repository picker: tabs=%d", len(s.tabs))
	}
	if closes := session.closes.Load(); closes != 1 || !manager.Snapshot().Closed {
		t.Fatalf("successful save did not finish teardown exactly once: session closes=%d manager closed=%v", closes, manager.Snapshot().Closed)
	}
}
