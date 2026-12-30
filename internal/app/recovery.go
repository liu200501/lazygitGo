package app

import (
	"context"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// openActivityRecovery goes to the Safety Journal page. A page hidden from the
// sidebar comes back. jj keeps a log of its own, which stands for the journal.
func (a *app) openActivityRecovery() {
	a.journalReveal = ""
	a.journalNotice = ""
	if a.jjMode() {
		a.setWorkspaceTab(sectionReflog)
		return
	}
	if !a.sectionVisible(sectionJournal) {
		a.setSectionVisible(sectionJournal, true)
		a.saveSettings()
	}
	a.setWorkspaceTab(sectionJournal)
}

func (a *app) openCheckpointForm() {
	if a.actionBusy || a.session == nil || a.jjMode() {
		return
	}
	a.checkpointName = ""
	a.showCheckpointForm = true
}

func (a *app) createCheckpoint() {
	name := strings.TrimSpace(a.checkpointName)
	if a.actionBusy || name == "" || a.session == nil {
		return
	}
	var created repository.WorkSnapshot
	a.beginRepositoryActionMessage(trf("Created checkpoint %s", name), "",
		func(ctx context.Context, session repository.Session) (err error) {
			created, err = session.CreateCheckpoint(ctx, name)
			return err
		}, func() {
			a.checkpointName = ""
			a.showCheckpointForm = false
			if created.ID == "" {
				return
			}
			// Listed at once, so it can be shown before the next refresh reads it.
			if !slices.ContainsFunc(a.snapshot.WorkSnapshots, func(w repository.WorkSnapshot) bool { return w.ID == created.ID }) {
				a.snapshot.WorkSnapshots = append([]repository.WorkSnapshot{created}, a.snapshot.WorkSnapshots...)
			}
			a.journalReveal = created.PreviewID()
		})
}

// checkpointModal asks for the name of a checkpoint.
func (a *app) checkpointModal() {
	closeForm := func() { a.showCheckpointForm = false }
	a.actionDialog(func() bool { return a.confirm == nil && a.showCheckpointForm }, 480, "Create checkpoint", closeForm, func(_, _ ui.Element) {
		a.dialogHeader(softResetIcon, tr("Create checkpoint"), func() string { return tr("Save all current work without changing it") }, "Close", closeForm)
		input := textInput(bind(&a.checkpointName)).Placeholder(tr("Name a checkpoint"))
		input.OnSubmit(handler(a.createCheckpoint))
		recordedField(input.Element).Label(tr("Checkpoint name")).AutoFocus()
		ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.Gap(12)).Children(func() {
			dialogSecondaryButton(tr("Cancel")).OnClick(handler(closeForm))
			navPrimaryButton(tr("Create")).Disabled(liveBool(func() bool {
				return a.actionBusy || strings.TrimSpace(a.checkpointName) == ""
			})).OnClick(handler(a.createCheckpoint))
		})
	})
}

func fileRecoveryStageSummary(record repository.FileRecoveryRecord) string {
	stages := make([]string, 0, 3)
	for stage, entry := range []repository.FileRecoveryIndexEntry{
		record.Initial.Index.Stage1, record.Initial.Index.Stage2, record.Initial.Index.Stage3,
	} {
		if entry.Present {
			stages = append(stages, fmt.Sprint(stage+1))
		}
	}
	if len(stages) == 0 {
		return tr("Saved file and ordinary index entry")
	}
	return trf("Original index stages %s", strings.Join(stages, "/"))
}

func fileRecoveryStatus(record repository.FileRecoveryRecord) (string, string) {
	switch record.Status {
	case repository.FileRecoveryRestored:
		return tr("Restored"), tr("Original unresolved state restored")
	case repository.FileRecoveryInterrupted:
		if record.Progress == repository.FileRecoveryWorktreeRestored {
			return tr("Interrupted · index pending"), tr("The file step finished; retry verifies and resumes the index step")
		}
		return tr("Interrupted"), tr("Retry verifies the after-state before resuming")
	default:
		return tr("Ready"), tr("Ready to restore")
	}
}

func (a *app) confirmRestoreWorkSnapshot(snapshot repository.WorkSnapshot) {
	if a.actionBusy || a.session == nil {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Restore Saved Work",
		message:      trf("Restore %s?", snapshot.Name),
		detail:       "New changes to the same paths stop the restore before anything is overwritten. The recovery entry is kept.",
		confirmLabel: "Restore",
		run: func() {
			a.beginRepositoryActionMessage(trf("Restored %s", snapshot.Name), "", func(ctx context.Context, session repository.Session) error {
				return session.RestoreWorkSnapshot(ctx, snapshot)
			}, nil)
		},
	})
}

func (a *app) confirmDeleteWorkSnapshot(snapshot repository.WorkSnapshot) {
	if a.actionBusy || a.session == nil {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Delete Saved Work",
		message:      trf("Delete %s?", snapshot.Name),
		detail:       "The entry will no longer be discoverable in lazygitGo. This cannot be undone from the app.",
		confirmLabel: "Delete",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Deleted %s", snapshot.Name), "", func(ctx context.Context, session repository.Session) error {
				return session.DeleteWorkSnapshot(ctx, snapshot)
			}, nil)
		},
	})
}
