package app

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// openCommitRewordForm loads the full message in the background. History rows
// carry only subjects, and using one as the whole message would lose the body.
func (a *app) openCommitRewordForm(commit repository.Commit) {
	if a.actionBusy || a.session == nil {
		return
	}
	a.showCommitTagForm = false
	a.showCommitBranchForm = false
	a.showCommitRewordForm = true
	a.commitRewordCommit = commit
	a.commitRewordSummary = commit.Subject
	a.commitRewordBody = ""
	a.commitRewordError = ""
	a.commitRewordLoading = true
	a.commitRewordToken++
	token := a.commitRewordToken
	session := a.session
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		defer func() {
			a.update(func() {
				if token == a.commitRewordToken {
					a.commitRewordLoading = false
				}
			})
		}()
		message, err := requireHistorySession(session).CommitMessage(ctx, commit)
		a.update(func() {
			if token != a.commitRewordToken || !a.showCommitRewordForm {
				return
			}
			a.commitRewordLoading = false
			if err != nil {
				a.commitRewordError = safeError(err)
				return
			}
			a.commitRewordSummary = message.Summary
			a.commitRewordBody = message.Description
		})
	}()
}

func (a *app) closeCommitRewordForm() {
	a.showCommitRewordForm = false
	a.commitRewordLoading = false
	a.commitRewordError = ""
	a.commitRewordToken++
}

func (a *app) beginCommitReword() {
	if a.actionBusy || a.session == nil || a.commitRewordLoading || a.commitRewordError != "" {
		return
	}
	summary := strings.TrimSpace(a.commitRewordSummary)
	if summary == "" {
		return
	}
	commit := a.commitRewordCommit
	description := strings.TrimSpace(a.commitRewordBody)
	a.beginRepositoryActionMessage(trf("Reworded %s", commit.ShortHash), "",
		func(ctx context.Context, session repository.Session) error {
			return requireHistorySession(session).RewordCommit(ctx, commit, summary, description)
		}, a.closeCommitRewordForm)
}

func (a *app) rewordSelectedCommit() {
	if commit, ok := a.selectedVisibleCommit(); ok {
		a.openCommitRewordForm(commit)
	}
}

func (a *app) commitRewordModal() {
	a.actionDialog(func() bool { return a.confirm == nil && a.showCommitRewordForm }, 520, "", a.closeCommitRewordForm, func(panel, _ ui.Element) {
		// The fields wait for the message, so the dialog itself takes the focus:
		// on the close button, its tooltip would take the first Escape.
		panel.Focusable().AutoFocus()
		a.dialogHeader(editIcon, tr("Reword Commit"), func() string {
			return trf("%s · written by %s", a.commitRewordCommit.ShortHash, a.commitRewordCommit.AuthorName)
		}, "Close the reword form", a.closeCommitRewordForm)
		locked := func() bool { return a.commitRewordLoading || a.actionBusy }
		summary := textInput(bind(&a.commitRewordSummary)).Placeholder(tr("Describe the change"))
		summary.OnSubmit(handler(a.beginCommitReword))
		recordedField(summary.Element).Label(tr("Summary")).Disabled(liveBool(locked))
		// Once the message is read, the keyboard goes to it, after the
		// field has been enabled again.
		window := ui.Current()
		ui.Watch(live(func() bool { return a.commitRewordLoading }), func(loading, _ bool) {
			if !loading {
				window.After(0, safeEvent0(func() { summary.Focus() }))
			}
		})
		body := textArea(bind(&a.commitRewordBody)).Placeholder(tr("Optional details"))
		body.Label(tr("Description")).Style(s.Height(150)).Disabled(liveBool(locked))
		ui.Show(live(func() bool { return a.commitRewordLoading }), func() {
			ui.Text(tr("Loading the full commit message…")).Style(s.TextColor(s.Palette.TextMuted))
		})
		ui.Show(live(func() bool { return a.commitRewordError != "" }), func() {
			ui.Text(live(func() string { return a.commitRewordError })).Style(s.TextColor(s.Palette.Danger))
		})
		mutedNote(tr("File changes stay untouched. Rewording an older commit rewrites later commit hashes."))
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			dialogSecondaryButton(tr("Cancel")).Disabled(liveBool(func() bool { return a.actionBusy })).
				OnClick(handler(a.closeCommitRewordForm))
			navPrimaryButton(tr("Reword")).Label(tr("Reword commit")).Disabled(liveBool(func() bool {
				return locked() || strings.TrimSpace(a.commitRewordSummary) == "" || a.commitRewordError != ""
			})).OnClick(handler(a.beginCommitReword))
		})
	})
}
