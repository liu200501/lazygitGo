package app

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The rewrites of one jj change. Each is confirmed with what it touches, read
// at the operation the menu was opened on, and jj refuses it if the repository
// has moved on since.
func (a *app) jjRewriteMenu(m *ui.Menu, c repository.Commit) {
	m.Submenu(tr("Rewrite change"), func(sub *ui.Menu) {
		add := func(label string, kind repository.JJActionKind, blocked bool) {
			sub.Item(tr(label)).Disabled(a.actionBusy || blocked).OnClick(handler(func() { a.offerJJRewrite(label, kind, c) }))
		}
		parent, hasParent := a.jjParent(c)
		add("Rebase change", repository.JJRebaseRevision, c.Immutable)
		add("Squash into parent", repository.JJSquashParent, c.Immutable || len(c.Parents) != 1 || (hasParent && parent.Immutable))
		add("Split change", repository.JJSplit, c.Immutable || c.Empty || len(c.Parents) > 1)
		add("Restore files from parent", repository.JJRestore, c.Immutable || c.Empty)
		add("Abandon change", repository.JJAbandon, c.Immutable)
		add("Duplicate change", repository.JJDuplicate, false)
		add("Absorb into ancestors", repository.JJAbsorb, c.Immutable || c.Empty || len(c.Parents) != 1)
		if len(c.Parents) > 1 {
			add("Simplify parents", repository.JJSimplifyParents, c.Immutable)
		}
		sub.Item(tr("Evolution log")).Disabled(a.actionBusy).OnClick(handler(func() { a.showJJEvolution(c) }))
	})
}

// jjParent is the change's first parent, when the history lists it.
func (a *app) jjParent(c repository.Commit) (repository.Commit, bool) {
	if len(c.Parents) > 0 {
		for _, other := range a.snapshot.Commits {
			if other.Hash == c.Parents[0] {
				return other, true
			}
		}
	}
	return repository.Commit{}, false
}

// jjRewriteForm is what a rewrite's dialog has been told.
type jjRewriteForm struct {
	preview     repository.JJRewritePreview
	loaded      bool
	description string
	destination string // a label of destinations
	follow      bool   // a rebase takes the descendants along
	paths       map[string]bool

	labels []string
	hashes map[string]string
}

// ready reports whether the choices make an action.
func (f *jjRewriteForm) ready(kind repository.JJActionKind) bool {
	if !f.loaded {
		return false
	}
	switch kind {
	case repository.JJRebaseRevision:
		return f.hashes[f.destination] != ""
	case repository.JJSplit:
		// Splitting everything off would leave nothing behind.
		n := len(f.chosen())
		return n > 0 && n < len(f.preview.Files) && strings.TrimSpace(f.description) != ""
	case repository.JJRestore:
		return len(f.chosen()) > 0
	}
	return true
}

// chosen are the paths of the checked files, both names of a renamed one.
func (f *jjRewriteForm) chosen() []string {
	var paths []string
	for _, file := range f.preview.Files {
		if !f.paths[file.Path] {
			continue
		}
		paths = append(paths, file.Path)
		if file.PreviousPath != "" && file.Status == "R" {
			paths = append(paths, file.PreviousPath)
		}
	}
	return paths
}

// destinations are the changes this one can move onto: those listed that are
// not itself, its parent only, or one of its descendants.
func (f *jjRewriteForm) destinations(c repository.Commit, commits []repository.Commit) {
	excluded := map[string]bool{c.Hash: true}
	for _, row := range f.preview.Affected {
		excluded[row.Hash] = true
	}
	if len(c.Parents) == 1 {
		excluded[c.Parents[0]] = true
	}
	f.labels, f.hashes = nil, map[string]string{}
	for _, other := range commits {
		if excluded[other.Hash] {
			continue
		}
		label := other.ShortHash + " · " + commitSubject(other)
		var bookmarks []string
		for _, ref := range other.Refs() {
			if ref.Kind == repository.CommitRefBranch {
				bookmarks = append(bookmarks, ref.Name)
			}
		}
		if len(bookmarks) > 0 {
			label = strings.Join(bookmarks, ", ") + " · " + label
		}
		f.labels = append(f.labels, label)
		f.hashes[label] = other.Hash
	}
}

func (a *app) offerJJRewrite(title string, kind repository.JJActionKind, c repository.Commit) {
	reader, ok := a.session.(repository.JJRewriteSession)
	if !ok || a.actionBusy || a.confirm != nil || !a.jjMode() {
		return
	}
	view, commits := a.snapshot, slices.Clone(a.snapshot.Commits)
	form := &jjRewriteForm{paths: map[string]bool{}, follow: true}
	if kind == repository.JJSquashParent {
		if parent, ok := a.jjParent(c); ok {
			form.description = strings.TrimSpace(parent.JJDescription() + "\n\n" + c.JJDescription())
		}
	}
	ctx, cancel := context.WithTimeout(view.ReadContext(a.repositoryWork.Context()), 30*time.Second)
	var request *confirmRequest
	update := func() {
		if request != nil {
			request.disabled = !form.ready(kind)
		}
	}
	var notice confirmNotice
	a.askConfirm(confirmRequest{
		title: title, message: c.ShortHash + " · " + commitSubject(c), confirmLabel: "Apply",
		detail:      jjRewriteDetail(kind),
		destructive: kind == repository.JJAbandon || kind == repository.JJRestore,
		disabled:    true, checkingLabel: tr("Reading what this changes…"),
		cancelCheck: cancel,
		notice:      func() confirmNotice { return notice },
		fields:      func() { a.jjRewriteFields(kind, form, update) },
		run: func() {
			action := repository.JJAction{Kind: kind, Target: c.Hash, Description: form.description, Paths: form.chosen(), Destination: form.hashes[form.destination]}
			if kind == repository.JJRebaseRevision && form.follow {
				action.Kind = repository.JJRebaseSource
			}
			a.beginRepositoryActionMessage(tr(title), "", func(ctx context.Context, session repository.Session) error {
				writer, ok := session.(repository.JJActionSession)
				if !ok {
					return repository.ErrJJReadOnly
				}
				return writer.ApplyJJAction(view.ReadContext(ctx), action)
			}, a.showJJWarnings)
		},
	})
	request = a.confirm
	if request == nil {
		cancel()
		return
	}
	generation := a.generation
	// Squashing changes the parent, so everything on the parent moves.
	rewritten := c.Hash
	if kind == repository.JJSquashParent && len(c.Parents) == 1 {
		rewritten = c.Parents[0]
	}
	go func() {
		defer a.recoverBackground()
		defer cancel()
		preview, err := reader.PreviewJJRewrite(ctx, rewritten)
		a.update(func() {
			if a.generation != generation || a.confirm != request {
				return
			}
			if err != nil {
				a.cancelConfirm()
				a.notifyError(err)
				return
			}
			form.preview, form.loaded = preview, true
			request.settled = true
			if kind == repository.JJRebaseRevision {
				form.destinations(c, commits)
				if len(form.labels) > 0 {
					form.destination = form.labels[0]
				}
			}
			if kind != repository.JJDuplicate && kind != repository.JJAbsorb {
				notice = jjRewriteNotice(preview)
			}
			update()
		})
	}()
}

func jjRewriteDetail(kind repository.JJActionKind) string {
	switch kind {
	case repository.JJRebaseRevision:
		return "The change gets a new commit where you move it."
	case repository.JJSquashParent:
		return "The change's edits and bookmarks move into its parent, and the change is abandoned. Edit the combined description."
	case repository.JJSplit:
		return "The checked files become a change of their own, with this description, before the rest."
	case repository.JJRestore:
		return "The checked files go back to how the parent has them. This change's edits to them are removed."
	case repository.JJAbandon:
		return "The change's edits are dropped and its descendants move onto its parent. Bookmarks stay, on the parent."
	case repository.JJAbsorb:
		return "Each edit moves into the closest earlier change that last wrote those lines. What has no clear home stays here."
	case repository.JJSimplifyParents:
		return "Parents that another parent already contains are removed."
	}
	return "A copy of the change is added beside it."
}

// jjRewriteNotice lists the commits that get new versions.
func jjRewriteNotice(p repository.JJRewritePreview) confirmNotice {
	n := confirmNotice{title: tr("Changes this rewrites"), commitRows: true}
	for _, row := range p.Affected {
		subject := row.Subject
		if subject == "" {
			subject = tr("(no description set)")
		}
		n.items = append(n.items, row.Hash[:min(12, len(row.Hash))]+"  "+subject)
	}
	if p.More {
		n.items = append(n.items, trf("Only the first %d commits are shown", len(p.Affected)))
	}
	return n
}

// jjRewriteFields draws the choices a rewrite needs, once its preview is in.
func (a *app) jjRewriteFields(kind repository.JJActionKind, form *jjRewriteForm, update func()) {
	if kind == repository.JJSquashParent || kind == repository.JJSplit {
		text := bindFunc(func() string { return form.description }, func(value string) {
			form.description = value
			update()
		})
		mutedNote(tr("Description"))
		ui.TextArea(text).Label(tr("Description")).
			Style(s.Width(s.Fill), s.MinHeight(70), s.MaxHeight(160))
	}
	ui.DynamicOn(live(func() bool { return form.loaded }), func(loaded bool) {
		if !loaded {
			return
		}
		switch kind {
		case repository.JJRebaseRevision:
			mutedNote(tr("Move onto"))
			to := bindFunc(func() string { return form.destination }, func(value string) {
				form.destination = value
				update()
			})
			recordedInput(ui.Select(to, form.labels)).Label(tr("Move onto")).Style(s.Width(s.Fill))
			follow := bindFunc(func() bool { return form.follow }, func(value bool) { form.follow = value })
			recordedInput(ui.Checkbox(follow, tr("Move its descendants too")))
		case repository.JJSplit, repository.JJRestore:
			ui.ScrollView().Label(tr("Files")).Style(s.Width(s.Fill), s.Height(float32(min(len(form.preview.Files), 6)*26)), s.NoShrink(true)).Children(func() {
				for _, file := range form.preview.Files {
					path := file.Path
					checked := bindFunc(func() bool { return form.paths[path] }, func(value bool) {
						form.paths[path] = value
						update()
					})
					recordedInput(ui.Checkbox(checked, file.Status+"  "+path)).Style(s.Height(26), s.NoShrink(true))
				}
			})
		}
	})
}

// jjConflictMenu resolves a conflicted file of the working copy. Editing its
// markers by hand works too: the next refresh records what was written.
func (a *app) jjConflictMenu(m *ui.Menu, file repository.File) {
	add := func(label string, kind repository.JJActionKind) {
		m.Item(tr(label)).Disabled(a.actionBusy).OnClick(handler(func() {
			a.offerJJAction(label, file.Path, repository.JJAction{Kind: kind, File: file})
		}))
	}
	m.Separator()
	m.Item(tr("Edit conflict markers")).OnClick(handler(func() { a.openPinnedCodeFile(file.Path, 1) }))
	add("Keep the first side", repository.JJResolveFirst)
	add("Keep the second side", repository.JJResolveSecond)
	add("Resolve with merge tool", repository.JJResolveTool)
}

// jjOperationMenu offers the two ways back from an operation log entry. They
// differ: reverting undoes only what that operation did, restoring discards
// everything done since.
func (a *app) jjOperationMenu(m *ui.Menu, entry repository.Commit) {
	m.Separator()
	m.Item(tr("Revert this operation")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.offerJJOperation("Revert this operation", repository.JJOperationRevert, entry)
	}))
	m.Item(tr("Restore repository to here")).Disabled(a.actionBusy || a.snapshot.CurrentJJOperation(entry.OperationID())).OnClick(handler(func() {
		a.offerJJOperation("Restore repository to here", repository.JJOperationRestore, entry)
	}))
}

// offerJJOperation asks with a preview: what the operation changed when
// reverting it, and what the repository looked like when restoring to it.
func (a *app) offerJJOperation(title string, kind repository.JJActionKind, entry repository.Commit) {
	details, hasDetails := a.session.(repository.OperationDetailsSession)
	states, hasStates := a.session.(repository.JJOperationSession)
	if !hasDetails || !hasStates || a.actionBusy || a.confirm != nil || !a.jjMode() {
		return
	}
	view := a.snapshot
	ctx, cancel := context.WithTimeout(view.ReadContext(a.repositoryWork.Context()), 30*time.Second)
	restore := kind == repository.JJOperationRestore
	explanation := "Only what this operation changed is undone. Later operations stay."
	if restore {
		explanation = "Everything done after this operation is undone, including bookmarks and the working copy."
	}
	var notice confirmNotice
	a.askConfirm(confirmRequest{
		title: title, message: entry.ShortHash + " · " + entry.Subject, detail: explanation,
		confirmLabel: "Apply", destructive: restore,
		disabled: true, checkingLabel: tr("Reading what this changes…"),
		cancelCheck: cancel,
		notice:      func() confirmNotice { return notice },
		run: func() {
			a.beginRepositoryActionMessage(tr(title), "", func(ctx context.Context, session repository.Session) error {
				writer, ok := session.(repository.JJActionSession)
				if !ok {
					return repository.ErrJJReadOnly
				}
				return writer.ApplyJJAction(view.ReadContext(ctx), repository.JJAction{Kind: kind, Operation: entry.OperationID()})
			}, a.showJJWarnings)
		},
	})
	request := a.confirm
	if request == nil {
		cancel()
		return
	}
	generation := a.generation
	go func() {
		defer a.recoverBackground()
		defer cancel()
		var next confirmNotice
		var err error
		if restore {
			var rows []repository.JJPushCommit
			var more bool
			rows, more, err = states.JJStateAt(ctx, entry.OperationID())
			next = jjRewriteNotice(repository.JJRewritePreview{Affected: rows, More: more})
			next.title = tr("Working copy and bookmarks at that time")
		} else {
			var text string
			text, err = details.OperationDetails(ctx, entry.OperationID())
			next = confirmNotice{title: tr("What this operation changed")}
			// The dialog already names the operation; its header ends at the
			// first blank line.
			if _, changes, found := strings.Cut(text, "\n\n"); found {
				text = changes
			}
			for line := range strings.SplitSeq(strings.TrimSpace(text), "\n") {
				if strings.TrimSpace(line) != "" {
					next.items = append(next.items, line)
				}
			}
		}
		a.update(func() {
			if a.generation != generation || a.confirm != request {
				return
			}
			if err != nil {
				a.cancelConfirm()
				a.notifyError(err)
				return
			}
			notice = next
			request.disabled = false
		})
	}()
}

// showJJEvolution lists a change's earlier versions. It only reads.
func (a *app) showJJEvolution(c repository.Commit) {
	reader, ok := a.session.(repository.JJEvolutionSession)
	if !ok || a.confirm != nil || !a.jjMode() {
		return
	}
	ctx, cancel := context.WithTimeout(a.snapshot.ReadContext(a.repositoryWork.Context()), 30*time.Second)
	notice := confirmNotice{title: tr("Loading…"), busy: true}
	a.askConfirm(confirmRequest{
		title: "Evolution log", message: c.ShortHash + " · " + commitSubject(c),
		confirmLabel: "Close", informational: true, cancelCheck: cancel,
		notice: func() confirmNotice { return notice },
	})
	request := a.confirm
	if request == nil {
		cancel()
		return
	}
	generation := a.generation
	go func() {
		defer a.recoverBackground()
		defer cancel()
		rows, more, err := reader.JJEvolution(ctx, c.Hash)
		a.update(func() {
			if a.generation != generation || a.confirm != request {
				return
			}
			if err != nil {
				a.cancelConfirm()
				a.notifyError(err)
				return
			}
			notice = jjRewriteNotice(repository.JJRewritePreview{Affected: rows, More: more})
			notice.title = tr("Versions of this change")
		})
	}()
}
