package app

import (
	"context"
	"errors"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Changing what is written of a request: its title, description and target
// branch in a dialog, and the reader's own comments where they stand.

// requestEditor is the dialog of a request's title and description. Its text
// stays when it is closed, until it is saved or taken back.
type requestEditor struct {
	open bool
	key  string
	item forge.ChangeRequest
	edit forge.RequestEdit
	// theirs says the server's text was changed while this one was written.
	theirs bool
	err    string
}

func (e *requestEditor) changed() bool {
	return e.edit.Title != e.edit.WasTitle || e.edit.Body != e.edit.WasBody || e.edit.Target != e.edit.WasTarget
}

// canEditRequest says the title and description of the chosen request can be
// changed now.
func (a *app) canEditRequest() bool {
	cr := &a.changeRequests
	offer, ok := a.requestOffer(forge.ActionEdit)
	return ok && offer.Blocked == "" && cr.detail != nil
}

func (a *app) openRequestEditor() {
	cr := &a.changeRequests
	item, ok := a.selectedChangeRequest()
	if !ok || !a.canEditRequest() || cr.mutationBusy {
		return
	}
	editor := &cr.editor
	title, body := forge.RequestText(item, *cr.detail)
	server := forge.RequestEdit{Title: title, Body: body, WasTitle: title, WasBody: body, Target: item.TargetBranch, WasTarget: item.TargetBranch}
	if key := changeRequestKey(item); editor.key != key || !editor.changed() {
		*editor = requestEditor{key: key, edit: server}
	} else if editor.edit.WasTitle != title || editor.edit.WasBody != body {
		editor.theirs = true
	}
	editor.item, editor.open, editor.err = item, true, ""
}

// takeTheirs puts the server's text in the dialog, in place of the reader's.
func (a *app) takeTheirs() {
	cr := &a.changeRequests
	cr.editor.key, cr.editor.theirs = "", false
	a.openRequestEditor()
}

func (a *app) saveRequestEdit() {
	cr := &a.changeRequests
	editor := &cr.editor
	if strings.TrimSpace(editor.edit.Title) == "" || !editor.changed() || cr.mutationBusy {
		return
	}
	item, edit, key := editor.item, editor.edit, editor.key
	if editor.theirs && cr.detail != nil {
		// The reader was told, and saves this one all the same.
		edit.WasTitle, edit.WasBody = forge.RequestText(item, *cr.detail)
	}
	editor.err = ""
	a.beginRequestWrite(item, requestWrite{
		kind: forge.ActionEdit, done: "Changed the request", quietFailure: true, texts: []*string{&edit.Body},
		run: func(ctx context.Context, client forge.Client) error { return client.EditRequest(ctx, item, edit) },
		update: func(row *forge.ChangeRequest) {
			row.Title = strings.TrimSpace(edit.Title)
			if edit.Target != "" {
				row.TargetBranch = edit.Target
			}
		},
		after: func(err error) {
			editor := &a.changeRequests.editor
			if editor.key != key {
				return
			}
			switch {
			case err == nil || forge.PostedWithoutFiles(err):
				*editor = requestEditor{}
				return
			case errors.Is(err, forge.ErrEditedMeanwhile):
				// The dialog says so in a note of its own.
				editor.theirs = true
			default:
				editor.err = safeError(err)
			}
			if !editor.open {
				a.notify("error", "The request was not changed", requestNumberText(item)+" "+item.Title+": "+safeError(err))
			}
		},
	})
}

func (a *app) requestEditorModal() {
	cr := &a.changeRequests
	editor := &cr.editor
	closeModal := func() { editor.open = false }
	a.hostingDialog(func() bool { return editor.open }, 720, func() string { return "Edit request" }, closeModal, func() {
		item := editor.item
		dialogHeader(editIcon, trf("Edit %s", changeRequestKind(item.Provider)+" "+requestNumberText(item)), item.Title, closeModal)
		form := ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.MinHeight(0))
		a.onElementShortcut(form, ui.Cmd, ui.KeyEnter, shortcut("request/save", cmdShortcutChord()+"+Enter", tr("Save")), a.saveRequestEdit)
		form.Children(func() {
			dialogProblem(func() string { return editor.err })
			ui.Show(liveBool(func() bool { return editor.theirs }), func() {
				dialogNote(s.Palette.Warning, "The text was changed on the server while you wrote. Saving puts yours in its place.", func() {
					navButton(tr("Use the server's text")).OnClick(handler(a.takeTheirs))
				})
			})
			title := textInput(bind(&editor.edit.Title)).Placeholder(tr("Title"))
			recordedField(title.Element).Label(tr("Title")).Style(s.Width(s.Fill)).AutoFocus()
			a.writingBox("request-edit", &editor.edit.Body, func() string { return editor.item.URL }, 260, tr("Describe the change"), tr("Description"), false, func() *ui.TextAreaElement {
				field := textArea(bind(&editor.edit.Body)).Placeholder(tr("Describe the change using Markdown"))
				field.Label(tr("Description")).Style(s.Width(s.Fill), s.Height(296))
				return field
			})
			if item.Provider == forge.Gerrit {
				ui.Text(tr("Saving publishes a new patch set with this commit message.")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
			} else if item.State == forge.StateOpen {
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.Text(tr("Merge into")).Style(s.TextColor(s.Palette.TextMuted))
					source := item.SourceBranch
					if item.CrossRepo {
						source = ""
					}
					branchField("Target branch", func() string { return editor.edit.Target }, func(v string) { editor.edit.Target = v },
						func() []string { return a.requestTargets(a.requestRemote(item), source, item.TargetBranch) })
				})
			}
			dialogFooter(func() bool { return cr.mutationBusy }, func() string { return "Saving…" }, func() {
				ui.Show(liveBool(func() bool { return editor.changed() && !cr.mutationBusy }), func() {
					dialogSecondaryButton(tr("Take back changes")).OnClick(handler(a.takeTheirs))
				})
			}, func() {
				dialogSecondaryButton(tr("Close")).OnClick(handler(closeModal))
				navPrimaryButton(tr("Save")).Disabled(liveBool(func() bool {
					return cr.mutationBusy || strings.TrimSpace(editor.edit.Title) == "" || !editor.changed()
				})).OnClick(handler(a.saveRequestEdit))
			})
		})
	})
}

// dialogFooter ends a dialog: what is done meanwhile, other ways at the left
// and the buttons that end it at the right.
func dialogFooter(busy func() bool, doing func() string, others, buttons func()) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		if others != nil {
			others()
		}
		ui.Show(liveBool(busy), func() {
			ui.Spinner().Style(s.TextColor(s.Palette.Accent)).Label(tr("Working"))
			ui.Text(live(func() string { return tr(doing()) })).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		})
		ui.Spacer()
		buttons()
	})
}

// dialogProblem is why the server refused what the dialog sent.
func dialogProblem(message func() string) {
	ui.DynamicOn(live(message), func(text string) {
		if text != "" {
			dialogNote(s.Palette.Danger, text, nil)
		}
	})
}

// dialogNote is a line of a dialog the reader should not miss, with what can be
// done about it.
func dialogNote(color s.Color, text string, action func()) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(9), s.Align(s.Center), s.Wrap(true), s.Padding(8, 12), s.NoShrink(true),
		hostingRadius(), tintedChip(color, 0.10, 0.45)).Children(func() {
		icon := infoIcon
		if color == s.Palette.Danger || color == s.Palette.Warning {
			icon = warningIcon
		}
		ui.Icon(icon).Style(s.FontSize(14), s.TextColor(color), s.NoShrink(true))
		ui.Text(tr(text)).Selectable().Style(s.Grow(1), s.Basis(220), s.MinWidth(0))
		if action != nil {
			action()
		}
	})
}

// --- comments ---

func editDraftKey(request, id string) string { return request + "\x00edit\x00" + id }

// openEdit opens the box a comment is rewritten in, with what it says now.
func (cr *changeRequestsUIState) openEdit(id, body string) {
	closing := ""
	if cr.editFor != "" {
		closing = editDraftKey(cr.draftFor, cr.editFor)
	}
	cr.editDraft = cr.swapDraft(closing, cr.editDraft, editDraftKey(cr.draftFor, id))
	if strings.TrimSpace(cr.editDraft) == "" {
		cr.editDraft = body
	}
	cr.editFor = id
}

// ownCommentButtons change and remove a comment of the viewer's own.
func (a *app) ownCommentButtons(d forge.Discussion) {
	if d.CommentID == "" || d.CommentID == pendingComment || d.System {
		return
	}
	cr := &a.changeRequests
	busy := func() bool { return cr.mutationBusy }
	// Whose comment it is can be known only after the comment shows.
	ui.Show(liveBool(func() bool { return a.requestCommentMine(d.Author) && !a.requestReadOnly() }), func() {
		iconButton("Edit comment", "Edit comment", editIcon, busy, func() {
			if d.Resolved && !a.threadOpen(d) {
				a.flipThread(d.ID)
			}
			cr.openEdit(d.CommentID, d.Body)
		})
		iconButton("Delete comment", "Delete comment", trashIcon, busy, func() { a.confirmDeleteComment(d) })
	})
}

// commentText is what one comment of a thread says, or the box its author
// rewrites it in. d is the comment, thread what it was said in.
func (a *app) commentText(thread, d forge.Discussion) {
	cr := &a.changeRequests
	ui.DynamicOn(live(func() bool { return d.CommentID != "" && cr.editFor == d.CommentID }), func(editing bool) {
		if editing {
			a.commentEditor(d)
			return
		}
		if strings.TrimSpace(d.Body) != "" {
			a.commentParts(thread, d)
		}
	})
}

func (a *app) commentEditor(d forge.Discussion) {
	cr := &a.changeRequests
	busy := liveBool(func() bool { return cr.mutationBusy })
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		a.writingBox("edit", &cr.editDraft, a.chosenRequestURL, 110, tr("Write a comment, / for blocks"), tr("Edit comment"), true, func() *ui.TextAreaElement {
			field := textArea(bind(&cr.editDraft)).Placeholder(tr("Write a comment using Markdown"))
			field.Label(tr("Edit comment")).Style(s.Width(s.Fill), s.Height(146)).AutoFocus()
			return field
		})
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(7)).Children(func() {
			navButton(tr("Cancel")).Disabled(busy).OnClick(handler(func() { cr.editFor, cr.editDraft = "", "" }))
			navPrimaryButton(tr("Save")).Disabled(liveBool(func() bool {
				return cr.mutationBusy || strings.TrimSpace(cr.editDraft) == "" || strings.TrimSpace(cr.editDraft) == strings.TrimSpace(d.Body)
			})).OnClick(handler(func() {
				a.beginChangeRequestMutation(forge.Mutation{Kind: forge.MutationEdit, Body: cr.editDraft, Discussion: d})
			}))
		})
	})
}
