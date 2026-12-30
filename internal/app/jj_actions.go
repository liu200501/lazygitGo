package app

import (
	"context"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Capture the view at the time the user chooses the action, before any
// confirmation or text entry. A newer snapshot must not change its target.
func (a *app) offerJJAction(title, subject string, action repository.JJAction) {
	if a.actionBusy || !a.jjMode() {
		return
	}
	view := a.snapshot
	request := confirmRequest{title: title, message: subject, confirmLabel: title}
	// prepare turns what was typed into the action.
	var prepare func()
	// name is a name to type on one line, where Enter confirms.
	var name *string
	var nameLabel string
	switch action.Kind {
	case repository.JJWorkspaceAdd:
		request.fields = jjWorkspaceFields(&action)
		prepare = func() {
			action.Name, action.Path = strings.TrimSpace(action.Name), strings.TrimSpace(action.Path)
			if action.Path == "" {
				action.Path = view.Root + "-" + action.Name
			}
		}
	case repository.JJTrack:
		request.detail = "jj keeps this file from now on, although an ignore rule matches it."
	case repository.JJMerge:
		request.detail = "A new change starts on top of all of them. Conflicts between them are recorded in it."
	case repository.JJParallelize:
		request.detail = "The chosen changes become siblings instead of a chain. Their descendants then follow all of them."
	case repository.JJUntrack:
		request.detail = "The file stays on disk. jj refuses unless an ignore rule matches it."
	case repository.JJBookmarkCreate:
		name = &action.Name
		nameLabel = "Bookmark name"
	case repository.JJBookmarkRename:
		action.NewName = action.Name
		name = &action.NewName
		nameLabel = "Bookmark name"
	case repository.JJDescribeRevision, repository.JJCommitFile:
		request.input = &action.Description
		request.inputLabel = "Description"
	case repository.JJBookmarkDelete:
		request.destructive = true
		request.detail = "Deleting a tracked bookmark also schedules its remote deletion for a future push."
	case repository.JJRevert:
		request.detail = "A new change that undoes this one is added below the working copy. Edits in progress stay on top."
	case repository.JJResetAuthor:
		request.detail = "The author becomes the one set in jj."
	case repository.JJSign:
		request.detail = "jj signs with the key in its settings. The changes and those on top of them get new commits."
	case repository.JJUnsign:
		request.detail = "The changes and those on top of them get new commits without a signature here."
	case repository.JJConverge:
		request.detail = "jj combines the versions into one change when their edits and descriptions allow it."
	case repository.JJFix:
		request.detail = "Runs the tools set under fix.tools in your jj settings on the files this change and those on top of it touch."
	case repository.JJWorkspaceRename:
		name = &action.NewName
		nameLabel = "Workspace name"
	case repository.JJWorkspaceRemove:
		request.confirmLabel = "Delete"
		request.destructive = true
		request.detail = "The workspace is forgotten and its directory is deleted from disk, with any ignored files in it. This cannot be undone."
	case repository.JJBookmarkForget:
		request.detail = "Forget the local bookmark without scheduling a remote deletion."
	case repository.JJUndo, repository.JJRedo:
		request.detail = view.Root
	}
	request.run = func() {
		if prepare != nil {
			prepare()
		}
		a.beginRepositoryActionMessage(tr(title), "", func(ctx context.Context, session repository.Session) error {
			writer, ok := session.(repository.JJActionSession)
			if !ok {
				return repository.ErrJJReadOnly
			}
			return writer.ApplyJJAction(view.ReadContext(ctx), action)
		}, func() {
			if action.Kind == repository.JJCommitFile {
				a.jjDraft = jjDraft{}
			}
			a.showJJWarnings()
		})
	}
	if name == nil {
		a.askConfirm(request)
		return
	}
	old := *name
	blocked := func() bool { return strings.TrimSpace(*name) == "" || *name == old }
	request.disabled, request.settled = blocked(), true
	var dialog *confirmRequest
	request.fields = func() {
		ui.Field(tr(nameLabel), func() {
			text := bindFunc(func() string { return *name }, func(value string) {
				*name = value
				dialog.disabled = blocked()
			})
			recordedField(textInput(text).Element).Label(tr(nameLabel)).Style(s.Width(s.Fill)).AutoFocus()
		})
	}
	a.askConfirm(request)
	dialog = a.confirm
}

func (a *app) showJJWarnings() {
	if len(a.snapshot.Warnings) > 0 {
		a.notify("error", "jj warning", strings.Join(a.snapshot.Warnings, "\n"))
	}
}

func (a *app) jjRevisionMenu(m *ui.Menu, c repository.Commit) {
	subject := c.ShortHash + " · " + commitSubject(c)
	add := func(label string, kind repository.JJActionKind, blocked bool) {
		m.Item(tr(label)).Disabled(a.actionBusy || blocked).OnClick(handler(func() {
			action := repository.JJAction{Kind: kind, Target: c.Hash}
			if kind == repository.JJDescribeRevision {
				action.Description = c.JJDescription()
			}
			a.offerJJAction(label, subject, action)
		}))
	}
	add("New change on top", repository.JJNew, false)
	add("Edit this change", repository.JJEdit, c.Immutable || c.WorkingCopy)
	add("Edit description", repository.JJDescribeRevision, c.Immutable)
	add("Insert before", repository.JJInsertBefore, c.Immutable)
	add("Insert after", repository.JJInsertAfter, false)
	add("Create bookmark", repository.JJBookmarkCreate, false)
	a.jjPushChangeMenu(m, c)
	a.jjRewriteMenu(m, c)
	a.jjAuthorMenu(m, []repository.Commit{c})
	a.jjRunMenu(m, c)
	if len(a.snapshot.Branches) > 0 {
		m.Submenu(tr("Move bookmark here"), func(sub *ui.Menu) {
			for _, b := range a.snapshot.Branches {
				sub.Item(b.Name).Disabled(a.actionBusy).OnClick(handler(func() {
					a.offerJJBookmarkMove("Move bookmark here", b.Name, c.Hash, subject)
				}))
			}
		})
	}
}

// jjPushChangeMenu publishes a change: with the bookmarks on it, or with one
// that jj makes and names when it has none.
func (a *app) jjPushChangeMenu(m *ui.Menu, c repository.Commit) {
	if len(a.snapshot.Remotes) == 0 {
		return
	}
	var bookmarks []string
	for _, ref := range c.Refs() {
		if ref.Kind == repository.CommitRefBranch {
			bookmarks = append(bookmarks, ref.Name)
		}
	}
	if len(bookmarks) == 0 && c.Immutable {
		return
	}
	m.Submenu(tr("Push this change"), func(sub *ui.Menu) {
		for _, remote := range a.snapshot.Remotes {
			for _, name := range bookmarks {
				sub.Item(name + " → " + remote.Name).Disabled(a.actionBusy).OnClick(handler(func() { a.previewJJPush(remote.Name, name) }))
			}
			if len(bookmarks) == 0 {
				sub.Item(remote.Name).Disabled(a.actionBusy).OnClick(handler(func() { a.previewJJPushChange(remote.Name, c) }))
			}
		}
	})
}

func (a *app) jjBookmarkMenu(m *ui.Menu, branch repository.Branch) {
	name := branch.Name
	if targets := branch.JJBookmark.ConflictTargets; targets != "" {
		m.Submenu(tr("Choose bookmark target"), func(sub *ui.Menu) {
			for target := range strings.SplitSeq(targets, ", ") {
				if target == "-" {
					continue // Deletion has a separate confirmation below.
				}
				label := target[:min(12, len(target))]
				for _, c := range a.snapshot.Commits {
					if c.Hash == target {
						label += " · " + commitSubject(c)
						break
					}
				}
				sub.Item(label).Tooltip(target).Disabled(a.actionBusy).OnClick(handler(func() {
					a.offerJJAction("Choose bookmark target", name+" → "+label, repository.JJAction{
						Kind: repository.JJBookmarkMove, Name: name, Target: target,
					})
				}))
			}
		})
	}
	add := func(label string, kind repository.JJActionKind) {
		m.Item(tr(label)).Disabled(a.actionBusy).OnClick(handler(func() {
			subject := name
			if kind == repository.JJBookmarkMove {
				a.offerJJBookmarkMove(label, name, a.snapshot.HeadHash, "@ "+shortJJHead(a.snapshot))
				return
			}
			if kind == repository.JJBookmarkAdvance {
				subject += " → @ " + shortJJHead(a.snapshot)
			}
			a.offerJJAction(label, subject, repository.JJAction{Kind: kind, Name: name, Target: a.snapshot.HeadHash})
		}))
	}
	add("Advance bookmark to @", repository.JJBookmarkAdvance)
	add("Move bookmark to @", repository.JJBookmarkMove)
	if len(a.snapshot.Remotes) > 0 && branch.JJBookmark.ConflictTargets == "" {
		m.Submenu(tr("Push bookmark"), func(sub *ui.Menu) {
			for _, remote := range a.snapshot.Remotes {
				sub.Item(remote.Name).Disabled(a.actionBusy).OnClick(handler(func() { a.previewJJPush(remote.Name, name) }))
			}
		})
	}
	add("Rename bookmark", repository.JJBookmarkRename)
	add("Forget bookmark", repository.JJBookmarkForget)
	add("Delete bookmark", repository.JJBookmarkDelete)
}

func shortJJHead(view repository.Snapshot) string { return view.HeadHash[:min(12, len(view.HeadHash))] }

// jjUndoRedo offers jj's own undo or redo of the latest operation, as the
// operation log's buttons and the z/Z shortcuts both do. It reports whether
// there was an operation to offer.
func (a *app) jjUndoRedo(redo bool) bool {
	if a.actionBusy || len(a.snapshot.Reflog) == 0 {
		return false
	}
	if !a.snapshot.CurrentJJOperation(a.snapshot.Reflog[0].OperationID()) {
		return false
	}
	label, kind := "Undo", repository.JJUndo
	if redo {
		label, kind = "Redo", repository.JJRedo
	}
	step := a.jjStep(redo)
	if !step.possible {
		return false
	}
	op := a.snapshot.Reflog[0]
	if step.known {
		op = step.entry
	}
	a.offerJJAction(label, op.JJWorkspace()+" · "+op.ShortHash+"\n"+jjOperationText(op), repository.JJAction{Kind: kind})
	return true
}

// jjStep is what Undo, or Redo, would act on now.
func (a *app) jjStep(redo bool) jjStep {
	if redo {
		return jjRedoStep(a.snapshot.Reflog, 0)
	}
	return jjUndoStep(a.snapshot.Reflog, 0)
}

// jjUndoButtons are Undo and Redo under the operation log. They act on the
// latest operations and not on the chosen row, so each names its own.
func (a *app) jjUndoButtons() {
	ui.Divider()
	ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.NoShrink(true)).Children(func() {
		add := func(label, none string, icon *ui.SVG, redo bool) {
			type shown struct {
				text    string
				enabled bool
			}
			now := func() shown {
				step := a.jjStep(redo)
				switch {
				case !step.possible:
					return shown{text: tr(none)}
				case !step.known:
					return shown{tr(label), true}
				}
				return shown{tr(label) + ": " + jjOperationText(step.entry), true}
			}
			button := navButton("").Label(tr(label)).Tooltip(live(func() string { return now().text })).
				Disabled(liveBool(func() bool {
					return a.actionBusy || !now().enabled || !a.snapshot.CurrentJJOperation(a.snapshot.Reflog[0].OperationID())
				})).OnClick(handler(func() { a.jjUndoRedo(redo) }))
			button.Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(8), s.Align(s.Center), s.Justify(s.Start))
			button.Children(func() {
				ui.Icon(icon).Style(s.FontSize(14), s.NoShrink(true))
				ui.Text(live(func() string { return now().text })).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
			})
		}
		add("Undo", "Nothing to undo", undoIcon, false)
		add("Redo", "Nothing to redo", redoIcon, true)
	})
}

// Keep the dialog disabled until jj has completed its dry run. The accepted
// action uses the opaque preview, never the then-selected row or remote.
func (a *app) previewJJPush(remote, bookmark string) {
	a.offerJJPush(confirmRequest{title: "Push bookmark", message: bookmark + " → " + remote, confirmLabel: "Push"},
		trf("Pushed bookmark %s to %s", bookmark, remote),
		func(ctx context.Context, writer repository.JJPushSession) (repository.JJPushPreview, error) {
			return writer.PreviewJJPush(ctx, remote, bookmark)
		})
}

// previewJJPushChange publishes a change that has no bookmark. The dry run
// tells the name jj gives it.
func (a *app) previewJJPushChange(remote string, c repository.Commit) {
	a.offerJJPush(confirmRequest{title: "Push this change", message: c.ShortHash + " · " + commitSubject(c) + " → " + remote, confirmLabel: "Push"},
		trf("Pushed change %s to %s", c.ShortHash, remote),
		func(ctx context.Context, writer repository.JJPushSession) (repository.JJPushPreview, error) {
			return writer.PreviewJJPushChange(ctx, remote, c.Hash)
		})
}

// previewJJPushDeletion finishes deleting a bookmark that is gone here and
// still on the remote.
func (a *app) previewJJPushDeletion(remote, bookmark string) {
	a.offerJJPush(confirmRequest{title: "Delete on remote", message: bookmark + "@" + remote, confirmLabel: "Delete", destructive: true},
		trf("Deleted bookmark %s on %s", bookmark, remote),
		func(ctx context.Context, writer repository.JJPushSession) (repository.JJPushPreview, error) {
			return writer.PreviewJJPushDeletion(ctx, remote, bookmark)
		})
}

func (a *app) offerJJPush(request confirmRequest, done string, read func(context.Context, repository.JJPushSession) (repository.JJPushPreview, error)) {
	writer, ok := a.session.(repository.JJPushSession)
	if !ok || !a.jjMode() || a.actionBusy || a.confirm != nil {
		return
	}
	var preview repository.JJPushPreview
	generation := a.generation
	parent := a.snapshot.ReadContext(a.repositoryWork.Context())
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	var notice confirmNotice
	request.disabled, request.checkingLabel = true, tr("Previewing bookmark push…")
	request.cancelCheck = cancel
	request.notice = func() confirmNotice { return notice }
	request.run = func() {
		a.beginRepositoryActionMessage(done, "", func(ctx context.Context, _ repository.Session) error {
			return writer.PushJJBookmark(ctx, preview)
		}, a.showJJWarnings)
	}
	a.askConfirm(request)
	shown := a.confirm
	go func() {
		defer a.recoverBackground()
		defer cancel()
		p, err := read(ctx, writer)
		a.update(func() {
			if a.generation != generation || a.confirm != shown {
				return
			}
			if err != nil {
				a.cancelConfirm()
				a.notifyError(err)
				return
			}
			preview = p
			notice = jjPushNotice(p)
			shown.detail = jjPushDetail(p.Summary)
			shown.disabled = false
		})
	}()
}

// jjPushDetail is what a dry run printed, without the blank lines and the word
// that it was one.
func jjPushDetail(summary string) string {
	var kept []string
	for line := range strings.Lines(summary) {
		if line = strings.TrimRight(line, "\r\n"); strings.TrimSpace(line) != "" && line != "Dry-run requested, not pushing." {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}

func jjPushNotice(p repository.JJPushPreview) confirmNotice {
	n := confirmNotice{title: tr("Commits added to this bookmark"), commitRows: true}
	if p.Deletes {
		n.title, n.warn = tr("No other bookmark on this remote holds these commits"), true
		if len(p.Removed) == 0 {
			n.title, n.warn = tr("Other bookmarks on this remote still hold every commit"), false
		}
	} else if len(p.Removed) > 0 {
		n.title = tr("This bookmark will drop commits marked −")
		n.warn = true
	} else if len(p.Added) == 0 {
		n.title = tr("No new commits relative to the known remote bookmarks")
	}
	if p.Many() {
		n.title = tr("Commits this push adds")
		if len(p.Removed) > 0 {
			n.title = tr("The remote's bookmarks will drop commits marked −")
		} else if len(p.Added) == 0 {
			n.title = tr("No new commits relative to the known remote bookmarks")
		}
	}
	appendRows := func(sign string, rows []repository.JJPushCommit, more bool) {
		for _, row := range rows {
			n.items = append(n.items, sign+" "+row.Hash[:min(12, len(row.Hash))]+"  "+row.Subject)
		}
		if more {
			n.items = append(n.items, sign+" "+trf("Only the first %d commits are shown", len(rows)))
		}
	}
	appendRows("−", p.Removed, p.MoreRemoved)
	appendRows("+", p.Added, p.MoreAdded)
	return n
}
