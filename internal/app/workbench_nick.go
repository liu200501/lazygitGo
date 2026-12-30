package app

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/FleetingEcho/lazygitGo/internal/workbench"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const workbenchNickLimit = 32

// openWorkbenchNick asks for the nickname of a repository.
func (a *app) openWorkbenchNick(w *workbenchState, repoID string) {
	r, ok := w.repoAt(repoID)
	if !ok {
		return
	}
	w.nickFor, w.nickText, w.nickErr, w.nickOpen = repoID, r.Nick, "", true
}

// setWorkbenchNick keeps the nickname in the Workbench's own settings. The
// repository on disk is not touched, and no two repositories share a nickname.
func (a *app) setWorkbenchNick(w *workbenchState, repoID, nick string) error {
	nick = strings.TrimSpace(nick)
	if utf8.RuneCountInString(nick) > workbenchNickLimit {
		return errors.New(trf("Use at most %d characters.", workbenchNickLimit))
	}
	i := -1
	for j := range w.repos {
		if w.repos[j].ID == repoID {
			i = j
		}
	}
	if i < 0 {
		return nil
	}
	if err := w.config.SetNick(w.repos[i].Path, nick); err != nil {
		if errors.Is(err, workbench.ErrNickTaken) {
			return errors.New(tr("Another repository already has this nickname."))
		}
		return err
	}
	w.repos[i].Nick = w.config.NickOf(w.repos[i].Path)
	a.saveWorkbenchConfig(w)
	w.rebuild()
	return nil
}

func (a *app) workbenchNickModal(w *workbenchState) {
	close := func() { w.nickOpen = false }
	save := func() {
		if err := a.setWorkbenchNick(w, w.nickFor, w.nickText); err != nil {
			w.nickErr = err.Error()
			return
		}
		close()
	}
	a.actionDialog(func() bool { return w.nickOpen }, 460, "Repository nickname", close, func(_, _ ui.Element) {
		a.dialogHeader(editIcon, tr("Repository nickname"), func() string {
			return tr("A name of your own, to find this repository by.")
		}, "Close nickname form", close)
		ui.Divider()
		ui.Column().Style(s.Gap(6)).Children(func() {
			input := textInput(bind(&w.nickText))
			input.Placeholder(tr("Nickname"))
			input.OnChange(handler(func() { w.nickErr = "" }))
			input.OnSubmit(handler(save))
			recordedField(input.Label(tr("Nickname"))).AutoFocus()
			ui.Text(live(func() string {
				if w.nickErr != "" {
					return w.nickErr
				}
				return trf("Up to %d characters. Leave it empty to remove the nickname. The repository itself is not changed.", workbenchNickLimit)
			})).Style(smallText(1), s.Dynamic(live(func() s.Attr {
				if w.nickErr != "" {
					return s.TextColor(s.Palette.Danger)
				}
				return s.TextColor(s.Palette.TextMuted)
			})))
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Justify(s.End)).Children(func() {
			dialogSecondaryButton(tr("Cancel")).OnClick(handler(close))
			navPrimaryButton(tr("Save")).Label(tr("Save nickname")).OnClick(handler(save))
		})
	})
}
