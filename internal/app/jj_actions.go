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
	case repository.JJParallelize:
		request.detail = "The chosen changes become siblings instead of a chain. Their descendants then follow all of them."
	case repository.JJUntrack:
		request.detail = "The file stays on disk. jj refuses unless an ignore rule matches it."
	case repository.JJBookmarkCreate:
		request.input = &action.Name
		request.inputLabel = "Bookmark name"
	case repository.JJBookmarkRename:
		action.NewName = action.Name
		request.input = &action.NewName
		request.inputLabel = "Bookmark name"
	case repository.JJDescribeRevision, repository.JJCommitFile:
		request.input = &action.Description
		request.inputLabel = "Description"
	case repository.JJBookmarkDelete:
		request.destructive = true
		request.detail = "Deleting a tracked bookmark also schedules its remote deletion for a future push."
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
	a.askConfirm(request)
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
	a.jjRewriteMenu(m, c)
	if len(a.snapshot.Branches) > 0 {
		m.Submenu(tr("Move bookmark here"), func(sub *ui.Menu) {
			for _, b := range a.snapshot.Branches {
				sub.Item(b.Name).Disabled(a.actionBusy).OnClick(handler(func() {
					a.offerJJAction("Move bookmark here", b.Name+" → "+subject, repository.JJAction{Kind: repository.JJBookmarkMove, Target: c.Hash, Name: b.Name})
				}))
			}
		})
	}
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
			if kind == repository.JJBookmarkMove || kind == repository.JJBookmarkAdvance {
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

func (a *app) jjUndoButtons() {
	ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
		add := func(label string, kind repository.JJActionKind) {
			navButton(tr(label)).Disabled(liveBool(func() bool {
				return a.actionBusy || len(a.snapshot.Reflog) == 0 || !a.snapshot.CurrentJJOperation(a.snapshot.Reflog[0].OperationID())
			})).OnClick(handler(func() {
				if len(a.snapshot.Reflog) == 0 {
					return
				}
				op := a.snapshot.Reflog[0]
				if !a.snapshot.CurrentJJOperation(op.OperationID()) {
					return
				}
				a.offerJJAction(label, op.JJWorkspace()+" · "+op.ShortHash+"\n"+op.Subject, repository.JJAction{Kind: kind})
			}))
		}
		add("Undo", repository.JJUndo)
		add("Redo", repository.JJRedo)
	})
}

// Keep the dialog disabled until jj has completed its dry run. The accepted
// action uses the opaque preview, never the then-selected row or remote.
func (a *app) previewJJPush(remote, bookmark string) {
	writer, ok := a.session.(repository.JJPushSession)
	if !ok || !a.jjMode() || a.actionBusy || a.confirm != nil {
		return
	}
	var preview repository.JJPushPreview
	generation := a.generation
	parent := a.snapshot.ReadContext(a.repositoryWork.Context())
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	var notice confirmNotice
	a.askConfirm(confirmRequest{
		title: "Push bookmark", message: bookmark + " → " + remote, confirmLabel: "Push",
		disabled: true, checkingLabel: tr("Previewing bookmark push…"),
		cancelCheck: cancel,
		notice:      func() confirmNotice { return notice },
		run: func() {
			a.beginRepositoryActionMessage(trf("Pushed bookmark %s to %s", bookmark, remote), "", func(ctx context.Context, _ repository.Session) error {
				return writer.PushJJBookmark(ctx, preview)
			}, a.showJJWarnings)
		},
	})
	request := a.confirm
	go func() {
		defer a.recoverBackground()
		defer cancel()
		p, err := writer.PreviewJJPush(ctx, remote, bookmark)
		a.update(func() {
			if a.generation != generation || a.confirm != request {
				return
			}
			if err != nil {
				a.cancelConfirm()
				a.notifyError(err)
				return
			}
			preview = p
			notice = jjPushNotice(p)
			request.detail = p.Summary
			request.disabled = false
		})
	}()
}

func jjPushNotice(p repository.JJPushPreview) confirmNotice {
	n := confirmNotice{title: tr("Commits added to this bookmark"), commitRows: true}
	if len(p.Removed) > 0 {
		n.title = tr("This bookmark will drop commits marked −")
		n.warn = true
	} else if len(p.Added) == 0 {
		n.title = tr("No new commits relative to the known remote bookmarks")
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
