package app

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// jj has no index: a hunk or some lines of the working copy's change move into
// its parent, become a change of their own, or are taken out of it.

// jjHunks reports whether part of a file can be moved in this repository.
func (a *app) jjHunks() bool {
	session, ok := a.session.(interface{ JJHunks() bool })
	return ok && session.JJHunks() && a.jjMode()
}

// canPickChanges reports whether hunks and lines of a changed file can be acted
// on: staged with Git, or moved between changes with jj.
func (a *app) canPickChanges() bool { return a.canMutateGitWorkspace() || a.jjHunks() }

// offerJJPiece asks before jj takes part of a file. what names the part.
func (a *app) offerJJPiece(kind repository.JJActionKind, file repository.File, patchText string, whole bool, what string) {
	a.offerJJPieceOf(a.snapshot.HeadHash, kind, file, patchText, whole, what)
}

// offerJJPieceOf is offerJJPiece for the change target.
func (a *app) offerJJPieceOf(target string, kind repository.JJActionKind, file repository.File, patchText string, whole bool, what string) {
	if !a.jjHunks() || a.actionBusy || a.confirm != nil {
		return
	}
	view := a.snapshot
	action := repository.JJAction{Kind: kind, Target: target, Paths: []string{file.Path}, Patch: patchText, Whole: whole}
	var title, label, detail string
	switch kind {
	case repository.JJHunkSquash:
		title, label = "Move into parent", "Move"
		detail = "The chosen changes become part of the parent change. The rest stays where it is."
	case repository.JJHunkSplit:
		title, label = "Split into new change", "Split"
		detail = "The chosen changes become a change of their own, with this description, before the rest."
	default:
		title, label = "Discard from this change", "Discard"
		detail = "The chosen changes are removed from the file. Undo in the operation log brings them back."
	}
	var request *confirmRequest
	var fields func()
	if kind == repository.JJHunkSplit {
		fields = func() {
			text := bindFunc(func() string { return action.Description }, func(value string) {
				action.Description = value
				request.disabled = strings.TrimSpace(value) == ""
			})
			mutedNote(tr("Description"))
			textArea(text).Label(tr("Description")).Style(s.Width(s.Fill), s.MinHeight(70), s.MaxHeight(160)).AutoFocus()
		}
	}
	a.askConfirm(confirmRequest{
		title: title, message: what + " · " + file.Path, detail: detail, confirmLabel: label,
		destructive: kind == repository.JJHunkDiscard,
		disabled:    kind == repository.JJHunkSplit, settled: true,
		fields: fields,
		run: func() {
			a.beginRepositoryActionMessage(tr(title), file.Path, func(ctx context.Context, session repository.Session) error {
				writer, ok := session.(repository.JJActionSession)
				if !ok {
					return repository.ErrJJReadOnly
				}
				return writer.ApplyJJAction(view.ReadContext(ctx), action)
			}, a.showJJWarnings)
		},
	})
	request = a.confirm
}

// offerJJHunk acts on the diff's current hunk.
func (a *app) offerJJHunk(kind repository.JJActionKind) {
	file, patchText, whole, ok := a.currentHunkPatch(kind == repository.JJHunkDiscard)
	if !ok {
		return
	}
	status := a.currentHunkActionStatus()
	if whole {
		patchText = ""
	}
	a.offerJJPiece(kind, file, patchText, whole, trf("Hunk %d/%d", status.hunk+1, status.count))
}

// offerJJLines acts on the lines selected in the diff.
func (a *app) offerJJLines(kind repository.JJActionKind) {
	change, ok := a.detailChange()
	if !ok || !a.selectionToolsAvailable() || !a.lineSelectionAvailable() {
		return
	}
	file := change.diffFile()
	count, _ := a.selectedLineCount()
	patchText, whole, ok := a.selectedLinePatch(file, kind == repository.JJHunkDiscard)
	if !ok {
		return
	}
	if whole {
		patchText = ""
	}
	a.offerJJPiece(kind, file, patchText, whole, selectedLinesLabel(count))
}
