package app

import (
	"context"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

const rememberResolutionsLabel = "Remember conflict resolutions"

// openRememberResolutions says whether Git's conflict memory is on, and offers
// to turn it the other way.
func (a *app) openRememberResolutions() {
	session, ok := a.session.(repository.RerereSession)
	if !ok || a.actionBusy {
		return
	}
	ctx, generation := a.repositoryWork.Context(), a.generation
	go func() {
		defer a.recoverBackground()
		on, err := session.RemembersResolutions(ctx)
		a.update(func() {
			if generation != a.generation {
				return
			}
			if err != nil {
				a.notify("error", rememberResolutionsLabel, safeError(err))
				return
			}
			message, confirm, done := "Remembering conflict resolutions is off. Turn it on for this repository?", "Turn on", "Turned on conflict memory"
			if on {
				message, confirm, done = "Remembering conflict resolutions is on. Turn it off for this repository?", "Turn off", "Turned off conflict memory"
			}
			a.askConfirm(confirmRequest{
				title: rememberResolutionsLabel, message: tr(message),
				detail:       tr("Git records how you resolve a conflict and writes the same resolution when that conflict comes back, as in a repeated rebase. The file is left for you to check and mark resolved. This is Git's rerere."),
				confirmLabel: confirm,
				run: func() {
					a.beginRepositoryActionMessage(tr(done), "", func(ctx context.Context, _ repository.Session) error {
						return session.SetRememberResolutions(ctx, !on)
					}, nil)
				},
			})
		})
	}()
}

func (a *app) confirmShowConflictAgain(path string) {
	session, ok := a.session.(repository.RerereSession)
	if !ok || a.actionBusy {
		return
	}
	a.askConfirm(confirmRequest{
		title: "Show the conflict again", message: trf("Write the conflict back into %s?", path),
		detail:       tr("The remembered resolution is forgotten, and any change made to the file since the conflict is replaced."),
		confirmLabel: "Show the conflict again", destructive: true,
		run: func() {
			a.beginUndoableActionMessage(tr("Wrote the conflict back"), path, func(ctx context.Context, _ repository.Session) error {
				return session.ShowConflictAgain(ctx, path)
			}, a.beginDiff)
		},
	})
}

// replayedConflictBanner says the file was resolved from memory.
func (a *app) replayedConflictBanner() {
	change := func() (repository.File, bool) {
		row, ok := a.detailChange()
		return row.file, ok && row.file.Replayed
	}
	ui.Show(live(func() bool { _, ok := change(); return ok }), func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(8, 10), s.NoShrink(true),
			s.Background(s.Palette.Warning.Alpha(0.12))).Children(func() {
			ui.Text(tr("Not what you want this time? You can resolve it afresh.")).
				Style(s.Grow(1), s.MinWidth(0), smallText(1))
			dialogSecondaryButton(tr("Show the conflict again")).Style(s.NoShrink(true)).
				OnClick(handler(func() {
					if file, ok := change(); ok {
						a.confirmShowConflictAgain(file.Path)
					}
				}))
		})
	})
}
