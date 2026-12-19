package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// openActivityRecovery exposes the operation journal through its own status
// entry. Other recovery links keep the tab they selected.
func (a *app) openActivityRecovery() {
	a.savedWorkPanel = 1
	a.showRecoveryModal = true
	a.journalReveal = ""
	a.journalNotice = ""
}

func (a *app) recoveryModal() {
	shown := func() bool { return a.showRecoveryModal && a.confirm == nil && !a.showSafetyJournalWarning }
	modalOverlay(shown, func() {
		closeModal := handler(func() { a.showRecoveryModal = false })
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.OverlayShortcut(0, ui.KeyEscape, closeModal)
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("Recovery & checkpoints")).Style(s.Width(680), s.Height(580),
				s.MaxWidth(s.Percent(92)), s.MaxHeight(s.Percent(88)), s.Padding(20), s.Gap(12),
				s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 4) }))
			panel.OnPressOutside(safeEvent0(closeModal))
			panel.Children(func() {
				a.recoveryHeader()
				recordedInput(ui.Tabs(bind(&a.savedWorkPanel), tr("Recovery"), tr("Safety Journal")).Element).
					Label(tr("Recovery sections"))
				ui.Show(live(func() bool { return !a.safetyJournalEnabled() }), a.safetyJournalOffNotice)
				ui.ScrollView().TrackScroll(lazyScroll(&a.journalScroll)).
					Style(s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinHeight(0)).Children(func() {
					ui.Column().Role(ui.RoleRegion).Label(tr("Recovery & checkpoints")).
						Style(s.Width(s.Fill), s.Gap(10), s.Padding(0, 6, 4, 0)).Children(func() {
						ui.Show(live(func() bool { return a.savedWorkPanel == 1 }), a.safetyJournalBody, a.recoveryBody)
					})
				})
				// The bottom bar: the journal switch on the left, Done on the right.
				ui.Divider()
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
					a.safetyJournalToggle()
					ui.Spacer()
					navPrimaryButton(tr("Done")).OnClick(safeEvent0(closeModal))
				})
			})
		})
	})
}

// recoveryHeader names the dialog and carries its safety journal switch and
// close button.
func (a *app) recoveryHeader() {
	ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
		ui.Box().Style(s.Width(36), s.Height(36), s.Align(s.Center), s.Justify(s.Center),
			s.Background(s.Palette.Accent.Alpha(0.14)), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 2) })).Children(func() {
			ui.Icon(softResetIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
		})
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(tr("Recovery & checkpoints")).Style(s.FontSize(18), s.FontWeight(s.Bold))
			mutedNote(tr("Recovery points and undo for your actions"))
		})
		iconButton("Close", "Escape", closeIcon, nil, func() { a.showRecoveryModal = false })
	})
}

// recoveryBody owns automatic discard recovery and named checkpoints.
// These refs are separate from ordinary stashes.
func (a *app) recoveryBody() {
	card := s.Of(s.Width(s.Fill), s.Background(s.Palette.Surface), s.NoShrink(true),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
	create := func() {
		name := strings.TrimSpace(a.checkpointName)
		if a.actionBusy || name == "" || a.session == nil {
			return
		}
		a.beginRepositoryActionMessage(trf("Created checkpoint %s", name), "",
			func(ctx context.Context, session repository.Session) error {
				_, err := session.CreateCheckpoint(ctx, name)
				return err
			}, func() { a.checkpointName = "" })
	}
	mutedNote(tr("Conflict recovery restores the original unresolved file and Git stages. Discard copies and named checkpoints stay separate."))
	ui.Column().Style(card, s.Gap(8), s.Padding(12)).Children(func() {
		ui.Text(tr("Save all current work without changing it")).Style(s.FontWeight(s.Bold), smallText(1))
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
			input := ui.TextInput(bind(&a.checkpointName)).Placeholder(tr("Name a checkpoint"))
			input.OnSubmit(handler(create))
			recordedField(input.Element).Label(tr("Checkpoint name")).Style(s.Grow(1))
			compactTextButton(navPrimaryButton(tr("Create checkpoint"))).Label(tr("Create checkpoint")).
				Tooltip(tr("Save all current work without changing it")).
				Disabled(liveBool(func() bool { return a.actionBusy || strings.TrimSpace(a.checkpointName) == "" })).
				OnClick(handler(create))
		})
	})
	a.fileRecoveryList()
	ui.DynamicOn(live(func() string {
		return fmt.Sprintf("%d %+v", len(a.snapshot.FileRecoveries), a.snapshot.WorkSnapshots)
	}), func(string) {
		if len(a.snapshot.WorkSnapshots) == 0 {
			if len(a.snapshot.FileRecoveries) == 0 {
				emptyJournalState("Recovery points appear here", "")
			}
			return
		}
		busy := func() bool { return a.actionBusy }
		for _, snapshot := range a.snapshot.WorkSnapshots {
			label := tr("Recovery")
			if snapshot.Kind == repository.CheckpointSnapshotKind {
				label = tr("Checkpoint")
			}
			ui.Row().Style(card, s.Align(s.Center), s.Gap(10), s.Padding(9, 12)).Children(func() {
				ui.Badge(label)
				ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Text(snapshot.Name).Style(s.SingleLine(true)).Tooltip(snapshot.Name)
					ui.Text(time.Unix(snapshot.CreatedAt, 0).Format("2006-01-02 15:04")).
						Style(s.TextColor(s.Palette.TextMuted), smallText(2))
				})
				iconButton(tr("Restore")+" "+snapshot.ID, "Restore saved work while keeping this entry", revertIcon, busy, func() {
					a.confirmRestoreWorkSnapshot(snapshot)
				})
				iconButton("Delete "+snapshot.ID, "Delete this recovery entry", trashIcon, busy, func() {
					a.confirmDeleteWorkSnapshot(snapshot)
				})
			})
		}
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

// fileRecoveryList renders V2 conflict records above the independent V1
// discard/checkpoint list. Every row comes from a durable manifest discovered
// again on repository open, including interrupted two-phase restores.
func (a *app) fileRecoveryList() {
	records := func() []repository.FileRecoveryRecord {
		all := a.snapshot.FileRecoveries
		if a.fileRecoveryFocus == "" {
			return all
		}
		ordered := make([]repository.FileRecoveryRecord, 0, len(all))
		for _, focused := range []bool{true, false} {
			for _, record := range all {
				if (record.OperationID == a.fileRecoveryFocus) == focused {
					ordered = append(ordered, record)
				}
			}
		}
		return ordered
	}
	ui.DynamicOn(live(func() int { return len(a.snapshot.FileRecoveries) }), func(count int) {
		if count == 0 {
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(7), s.NoShrink(true)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
				ui.Icon(conflictIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Warning))
				ui.Text(tr("Conflict recovery")).Style(s.FontWeight(s.Bold), s.Grow(1))
				ui.Badge(fmt.Sprintf("%d", count))
			})
			mutedNote(tr("Restores saved marker bytes, deletions, executable modes, and exact unmerged index stages."))
			list := a.keyboardList(&a.fileRecoveryRows, records, func(record repository.FileRecoveryRecord) string {
				return fmt.Sprintf("%+v", record)
			}, a.fileRecoveryRow)
			list.Style(s.Height(float32(min(count, 3)) * 84))
		})
	})
}

func (a *app) fileRecoveryRow(record repository.FileRecoveryRecord, row ui.ListRow) {
	status, statusTip := fileRecoveryStatus(record)
	statusColor := s.Palette.Accent
	if record.Status == repository.FileRecoveryInterrupted {
		statusColor = s.Palette.Danger
	} else if record.Status == repository.FileRecoveryRestored {
		statusColor = s.Palette.Success
	}
	secondary := themed(func(t *ui.Theme) s.Attr { return s.TextColor(secondaryRowColor(t, row)) })
	rounded := themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })
	// The outer column is the gap between cards; the card is the bordered one.
	ui.Column().Style(s.Width(s.Fill), s.Padding(3, 0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(3), s.Padding(5, 7), s.BorderWidth(1),
			s.BorderColor(s.Palette.Border.Alpha(0.65)), rounded).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
				ui.Icon(softResetIcon).Style(s.FontSize(14), s.TextColor(statusColor))
				ui.Text(record.Path).Style(s.SingleLine(true), s.Grow(1), s.MinWidth(0)).Tooltip(record.Path)
				ui.Badge(status).Style(s.Background(statusColor.Alpha(0.14)), s.TextColor(statusColor)).Tooltip(tr(statusTip))
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
				ui.Column().Style(s.Gap(1), s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Text(fileRecoveryStageSummary(record)).Style(s.SingleLine(true), secondary, smallText(1))
					ui.Text(time.Unix(record.UpdatedAt, 0).Format("2006-01-02 15:04")).Style(secondary, smallText(2))
				})
				if fileRecoveryCanRestore(record) {
					label := tr("Restore unresolved")
					if record.Status == repository.FileRecoveryInterrupted {
						label = tr("Retry")
					}
					compactTextButton(ui.Button(label)).Label(label).
						Tooltip(tr("Restore this saved state; newer changes to the same file stop the compare-and-swap")).
						Disabled(liveBool(func() bool { return a.actionBusy })).
						OnClick(handler(func() { a.confirmRestoreFileRecovery(record) }))
				}
			})
			if record.Error != "" && record.Status == repository.FileRecoveryInterrupted {
				ui.Text(record.Error).Style(s.SingleLine(true), s.TextColor(s.Palette.Danger), smallText(2)).Tooltip(record.Error)
			}
		})
	})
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
