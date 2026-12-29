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
		add("Revert this change", repository.JJRevert, false)
		add("Move edits into another change", repository.JJSquashInto, c.Immutable || c.Empty)
		add("Squash into parent", repository.JJSquashParent, c.Immutable || len(c.Parents) != 1 || (hasParent && parent.Immutable))
		add("Split change", repository.JJSplit, c.Immutable || c.Empty || len(c.Parents) > 1)
		add("Restore files from parent", repository.JJRestore, c.Immutable || c.Empty)
		add("Abandon change", repository.JJAbandon, c.Immutable)
		add("Duplicate change", repository.JJDuplicate, false)
		add("Absorb into ancestors", repository.JJAbsorb, c.Immutable || c.Empty || len(c.Parents) != 1)
		if c.Divergent {
			sub.Item(tr("Combine divergent versions")).Disabled(a.actionBusy).OnClick(handler(func() {
				a.offerJJAction("Combine divergent versions", c.ShortHash+" · "+commitSubject(c), repository.JJAction{Kind: repository.JJConverge, Name: c.ChangeID()})
			}))
		}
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
	also        string // a label of alsoLabels: a rebase's second parent
	follow      bool   // a rebase takes the descendants along
	branch      bool   // a rebase takes the whole branch
	place       string // a label of jjPlacements
	paths       map[string]bool

	labels []string
	// alsoLabels are "No second parent", labels, and the parent the change has now, for
	// keeping it beside a new one.
	alsoLabels []string
	hashes     map[string]string
	// anyLabels are every other change, for a move that may go among the
	// change's own descendants; mutable marks those jj can rewrite.
	anyLabels []string
	mutable   map[string]bool
}

// jjPlacements are where a rebase can put a change, in the order of
// repository.JJPlacement.
func jjPlacements() []string {
	return []string{tr("On top of it"), tr("Right after it, below what follows"), tr("Right before it")}
}

func (f *jjRewriteForm) placement() repository.JJPlacement {
	return repository.JJPlacement(max(0, slices.Index(jjPlacements(), f.place)))
}

// choices are the destinations the other choices leave possible. A change that
// moves alone can go among its own descendants.
func (f *jjRewriteForm) choices(kind repository.JJActionKind) []string {
	if kind == repository.JJSquashInto {
		return slices.DeleteFunc(slices.Clone(f.anyLabels), func(label string) bool { return !f.mutable[label] })
	}
	if f.placement() != repository.JJOnto && !f.follow && !f.branch {
		return f.anyLabels
	}
	return f.labels
}

// settle keeps the destination one of those the other choices leave.
func (f *jjRewriteForm) settle(kind repository.JJActionKind) {
	labels := f.choices(kind)
	if !slices.Contains(labels, f.destination) {
		f.destination = ""
		if len(labels) > 0 {
			f.destination = labels[0]
		}
	}
	if f.placement() != repository.JJOnto && len(f.alsoLabels) > 0 {
		f.also = f.alsoLabels[0]
	}
}

// ready reports whether the choices make an action.
func (f *jjRewriteForm) ready(kind repository.JJActionKind) bool {
	if !f.loaded {
		return false
	}
	switch kind {
	case repository.JJRebaseRevision:
		return f.hashes[f.destination] != "" && f.hashes[f.destination] != f.hashes[f.also]
	case repository.JJSplit:
		// Splitting everything off would leave nothing behind.
		n := len(f.chosen())
		return n > 0 && n < len(f.preview.Files) && strings.TrimSpace(f.description) != ""
	case repository.JJSquashInto:
		return f.hashes[f.destination] != "" && len(f.chosen()) > 0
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
func (f *jjRewriteForm) destinations(c repository.Commit, commits []repository.Commit, view repository.Snapshot) {
	excluded := map[string]bool{c.Hash: true}
	for _, row := range f.preview.Affected {
		excluded[row.Hash] = true
	}
	if len(c.Parents) == 1 {
		excluded[c.Parents[0]] = true
	}
	f.labels, f.hashes = nil, map[string]string{}
	f.anyLabels, f.mutable = nil, map[string]bool{}
	parent := ""
	for _, other := range commits {
		current := len(c.Parents) == 1 && other.Hash == c.Parents[0]
		if other.Hash == c.Hash {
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
		f.hashes[label] = other.Hash
		f.anyLabels = append(f.anyLabels, label)
		f.mutable[label] = !other.Immutable
		if excluded[other.Hash] && !current {
			continue
		}
		if current {
			parent = label
			continue
		}
		f.labels = append(f.labels, label)
		excluded[other.Hash] = true
	}
	// The loaded commits are few: the bookmarks are the other places a change
	// is likely to move onto.
	add := func(name, hash string) {
		if hash == "" || excluded[hash] {
			return
		}
		label := name + " · " + hash[:min(8, len(hash))]
		if _, dup := f.hashes[label]; dup {
			return
		}
		excluded[hash] = true
		f.labels = append(f.labels, label)
		f.hashes[label] = hash
	}
	for _, b := range view.Branches {
		if b.JJBookmark.ConflictTargets == "" {
			add(b.Name, b.JJBookmark.Target)
		}
	}
	for _, r := range view.Remotes {
		for _, b := range r.Branches {
			if b.JJBookmark.ConflictTargets == "" && !b.JJBookmark.PendingDeletion {
				add(b.Name+"@"+r.Name, b.JJBookmark.Target)
			}
		}
	}
	if parent == "" && len(c.Parents) == 1 {
		// The parent is not among the loaded commits.
		hash := c.Parents[0]
		parent = hash[:min(12, len(hash))]
		f.hashes[parent] = hash
	}
	f.also = tr("No second parent")
	f.alsoLabels = append([]string{f.also}, f.labels...)
	if parent != "" {
		f.alsoLabels = slices.Insert(f.alsoLabels, 1, parent)
	}
}

func (a *app) offerJJRewrite(title string, kind repository.JJActionKind, c repository.Commit) {
	reader, ok := a.session.(repository.JJRewriteSession)
	if !ok || a.actionBusy || a.confirm != nil || !a.jjMode() {
		return
	}
	view, commits := a.snapshot, slices.Clone(a.snapshot.Commits)
	if kind == repository.JJRevert {
		a.offerJJAction(title, c.ShortHash+" · "+commitSubject(c), repository.JJAction{Kind: kind, Target: c.Hash})
		return
	}
	form := &jjRewriteForm{place: jjPlacements()[0], paths: map[string]bool{}, follow: true}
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
		multiline:   kind == repository.JJSquashParent || kind == repository.JJSplit || kind == repository.JJSquashInto,
		destructive: kind == repository.JJAbandon || kind == repository.JJRestore,
		disabled:    true, checkingLabel: tr("Reading what this changes…"),
		cancelCheck: cancel,
		notice:      func() confirmNotice { return notice },
		tall:        true,
		fields: func() {
			ui.ScrollView().KeepScrollbars(true).Style(s.Width(s.Fill), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() { a.jjRewriteFields(kind, form, update) })
			})
		},
		run: func() {
			action := repository.JJAction{Kind: kind, Target: c.Hash, Description: form.description, Paths: form.chosen(), Destination: form.hashes[form.destination], AlsoOnto: form.hashes[form.also]}
			if kind == repository.JJRebaseRevision {
				action.Placement = form.placement()
				switch {
				case form.branch:
					action.Kind = repository.JJRebaseBranch
				case form.follow:
					action.Kind = repository.JJRebaseSource
				}
			}
			if kind == repository.JJSquashInto && len(form.chosen()) == len(jjAllPaths(form.preview.Files)) {
				action.Paths = nil // the change is then empty, and goes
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
				form.destinations(c, commits, view)
				form.settle(kind)
			}
			if kind == repository.JJSquashInto {
				form.destinations(c, commits, view)
				// The parent is the usual place, when jj can rewrite it.
				for label, hash := range form.hashes {
					if len(c.Parents) == 1 && hash == c.Parents[0] && form.mutable[label] {
						form.destination = label
					}
				}
				form.settle(kind)
				for _, file := range preview.Files {
					form.paths[file.Path] = true
				}
			}
			if kind != repository.JJSquashInto && kind != repository.JJDuplicate && kind != repository.JJAbsorb {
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
	case repository.JJSquashInto:
		return "The checked files' edits move into the change you choose. With every file checked this change is abandoned. Both changes and those on top of them get new commits."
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
	describe := func(hint string) {
		text := bindFunc(func() string { return form.description }, func(value string) {
			form.description = value
			update()
		})
		ui.Field(tr("Description"), func() {
			textArea(text).Placeholder(hint).Label(tr("Description")).
				Style(s.Width(s.Fill), s.MinHeight(70), s.MaxHeight(160))
		})
	}
	if kind == repository.JJSquashParent || kind == repository.JJSplit {
		describe("")
	}
	ui.DynamicOn(live(func() bool { return form.loaded }), func(loaded bool) {
		if !loaded {
			return
		}
		switch kind {
		case repository.JJRebaseRevision:
			settle := func() {
				form.settle(kind)
				update()
			}
			a.jjDestinationField(kind, "Move onto", form, update)
			place := bindFunc(func() string { return form.place }, func(value string) {
				form.place = value
				settle()
			})
			half := []s.Attr{s.Width(0), s.Grow(1), s.MinWidth(0)}
			ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
				ui.Column().Style(half...).Children(func() {
					ui.Field(tr("Place it"), func() {
						recordedInput(selectField(place, jjPlacements())).Label(tr("Place it")).Style(s.Width(s.Fill))
					})
				})
				ui.Show(live(func() bool { return form.placement() == repository.JJOnto }), func() {
					also := bindFunc(func() string { return form.also }, func(value string) {
						form.also = value
						update()
					})
					ui.Column().Style(half...).Children(func() {
						ui.Field(tr("Second parent"), func() {
							recordedInput(selectField(also, form.alsoLabels)).Label(tr("Second parent")).
								Tooltip(tr("Choose one to make the change a merge of both")).Style(s.Width(s.Fill))
						})
					})
				})
			})
			follow := bindFunc(func() bool { return form.follow }, func(value bool) {
				form.follow = value
				settle()
			})
			recordedInput(ui.Checkbox(follow, tr("Move its descendants too"))).Disabled(liveBool(func() bool { return form.branch }))
			branch := bindFunc(func() bool { return form.branch }, func(value bool) {
				form.branch = value
				settle()
			})
			recordedInput(ui.Checkbox(branch, tr("Move the whole branch it is on"))).
				Tooltip(tr("Everything on this line that the destination does not have yet"))
		case repository.JJSplit, repository.JJRestore, repository.JJSquashInto:
			if kind == repository.JJSquashInto {
				a.jjDestinationField(kind, "Move into", form, update)
			}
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
			if kind == repository.JJSquashInto {
				describe(tr("Leave it empty to keep the description of the change you choose."))
			}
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
	m.Item(tr("Resolve conflicts here")).Disabled(a.actionBusy).OnClick(handler(func() { a.openJJConflict(file) }))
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
