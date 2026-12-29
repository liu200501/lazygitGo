package app

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// applyJJ runs one action on the repository as view shows it.
func (a *app) applyJJ(message string, view repository.Snapshot, action repository.JJAction, done func()) {
	a.beginRepositoryActionMessage(message, "", func(ctx context.Context, session repository.Session) error {
		writer, ok := session.(repository.JJActionSession)
		if !ok {
			return repository.ErrJJReadOnly
		}
		return writer.ApplyJJAction(view.ReadContext(ctx), action)
	}, func() {
		if done != nil {
			done()
		}
		a.showJJWarnings()
	})
}

// readJJMore reads off the window's thread, then calls show, unless the
// repository or the dialog that waits for it (nil for none) changed meanwhile.
func readJJMore[T any](a *app, waiting *confirmRequest, read func(context.Context, repository.JJMoreSession) (T, error), show func(T)) {
	reader, ok := a.session.(repository.JJMoreSession)
	if !ok || !a.jjMode() {
		return
	}
	generation := a.generation
	ctx, cancel := context.WithTimeout(a.snapshot.ReadContext(a.repositoryWork.Context()), 30*time.Second)
	if waiting != nil {
		waiting.cancelCheck = cancel
	}
	go func() {
		defer a.recoverBackground()
		defer cancel()
		value, err := read(ctx, reader)
		a.update(func() {
			if a.generation != generation || a.confirm != waiting {
				return
			}
			if err != nil {
				a.cancelConfirm()
				a.notifyError(err)
				return
			}
			show(value)
		})
	}()
}

// jjAllPaths are both names of every file.
func jjAllPaths(files []repository.CommitFile) []string {
	var paths []string
	for _, file := range files {
		paths = append(paths, file.Path)
		if file.PreviousPath != "" && file.Status == "R" {
			paths = append(paths, file.PreviousPath)
		}
	}
	return paths
}

// offerJJDiscard puts files of the working copy back to how the parent has
// them.
func (a *app) offerJJDiscard(files []repository.File) {
	if a.actionBusy || a.session == nil || len(files) == 0 {
		return
	}
	files = slices.Clone(files)
	view := a.snapshot
	action := repository.JJAction{Kind: repository.JJRestore, Target: view.HeadHash}
	for _, file := range files {
		action.Paths = append(action.Paths, file.Path)
		if file.PreviousPath != "" && file.Status == "R" {
			action.Paths = append(action.Paths, file.PreviousPath)
		}
	}
	message, done := trf("Discard all changes to %s?", files[0].Path), trf("Discarded changes to %s", files[0].Path)
	if len(files) > 1 {
		message, done = trf("Discard all changes to %d selected files?", len(files)), trf("Discarded changes to %d files", len(files))
	}
	a.askConfirm(confirmRequest{
		title: "Discard Changes", message: message, confirmLabel: "Discard", destructive: true,
		detail: "The files go back to how the parent change has them. Undo in the operation log brings the edits back.",
		run: func() {
			a.applyJJ(done, view, action, func() {
				a.syncDiscardedCodeFiles(files)
				a.cancelChangeSelection(false)
			})
		},
	})
}

// jjIgnorable reports a file that only this change has, which can be ignored.
func jjIgnorable(file repository.File) bool { return file.Added && !file.JJConflict }

// ignoreJJFiles adds the new files among files to an ignore file and stops
// tracking them.
func (a *app) ignoreJJFiles(files []repository.File, local bool) {
	files = slices.DeleteFunc(slices.Clone(files), func(file repository.File) bool { return !jjIgnorable(file) })
	if a.actionBusy || a.session == nil || len(files) == 0 || local && !a.jjColocated() {
		return
	}
	message := trf("Added %s to .gitignore", files[0].Path)
	switch {
	case local && len(files) == 1:
		message = trf("Added %s to .git/info/exclude", files[0].Path)
	case local:
		message = trf("Added %d files to .git/info/exclude", len(files))
	case len(files) > 1:
		message = trf("Added %d files to .gitignore", len(files))
	}
	a.applyJJ(message, a.snapshot, repository.JJAction{Kind: repository.JJIgnore, Files: files, Local: local},
		func() { a.cancelChangeSelection(false) })
}

func (a *app) jjColocated() bool {
	session, ok := a.session.(interface{ JJColocated() bool })
	return ok && session.JJColocated()
}

func (a *app) jjIgnoreItems(m *ui.Menu, files []repository.File) {
	blocked := a.actionBusy || !slices.ContainsFunc(files, jjIgnorable)
	m.Item(tr("Add to .gitignore")).Disabled(blocked).OnClick(handler(func() { a.ignoreJJFiles(files, false) }))
	if a.jjColocated() {
		m.Item(tr("Add to .git/info/exclude")).Disabled(blocked).OnClick(handler(func() { a.ignoreJJFiles(files, true) }))
	}
}

// jjFileMenu is the end of a changed file's menu.
func (a *app) jjFileMenu(m *ui.Menu, file repository.File) {
	m.Separator()
	a.jjIgnoreItems(m, []repository.File{file})
	m.Separator()
	m.Item(tr("Discard changes")).Shortcut(a.menuKey("Changes", 0, ui.KeyD)).Disabled(a.actionBusy).
		OnClick(handler(func() { a.offerJJDiscard([]repository.File{file}) }))
}

// jjChangeBatchMenu acts on the checked files.
func (a *app) jjChangeBatchMenu(m *ui.Menu, files []repository.File) {
	a.jjIgnoreItems(m, files)
	m.Separator()
	m.Item(tr("Discard")).Disabled(a.actionBusy).OnClick(handler(func() { a.offerJJDiscard(files) }))
}

// offerJJBookmarkMove says which commits the bookmark leaves behind, since jj
// moves one backwards or sideways without asking.
func (a *app) offerJJBookmarkMove(title, name, target, subject string) {
	if a.actionBusy || a.confirm != nil {
		return
	}
	a.offerJJAction(title, name+" → "+subject, repository.JJAction{Kind: repository.JJBookmarkMove, Name: name, Target: target})
	request := a.confirm
	if request == nil {
		return
	}
	var notice confirmNotice
	request.disabled, request.checkingLabel = true, tr("Reading what this changes…")
	request.notice = func() confirmNotice { return notice }
	readJJMore(a, request, func(ctx context.Context, reader repository.JJMoreSession) (repository.JJRewritePreview, error) {
		rows, more, err := reader.JJBookmarkDrops(ctx, name, target)
		return repository.JJRewritePreview{Affected: rows, More: more}, err
	}, func(p repository.JJRewritePreview) {
		request.disabled = false
		if len(p.Affected) > 0 {
			notice = jjRewriteNotice(p)
			notice.title, notice.warn = tr("This is not a move forward. The bookmark will no longer hold these commits"), true
		}
	})
}

// jjPushManyMenu publishes several bookmarks at once.
func (a *app) jjPushManyMenu(m *ui.Menu) {
	if len(a.snapshot.Remotes) == 0 {
		return
	}
	add := func(label string, all bool) {
		m.Submenu(tr(label), func(sub *ui.Menu) {
			for _, remote := range a.snapshot.Remotes {
				sub.Item(remote.Name).Disabled(a.actionBusy).OnClick(handler(func() {
					a.offerJJPush(confirmRequest{title: label, message: "→ " + remote.Name, confirmLabel: "Push"},
						trf("Pushed bookmarks to %s", remote.Name),
						func(ctx context.Context, writer repository.JJPushSession) (repository.JJPushPreview, error) {
							return writer.PreviewJJPushBookmarks(ctx, remote.Name, all)
						})
				}))
			}
		})
	}
	add("Push tracked bookmarks", false)
	add("Push all bookmarks", true)
}

// jjDestinationField chooses the change another one's edits or commit go to.
func (a *app) jjDestinationField(kind repository.JJActionKind, label string, form *jjRewriteForm, update func()) {
	ui.DynamicOn(live(func() string { return strings.Join(form.choices(kind), "\x00") }), func(choices string) {
		if choices == "" {
			ui.Text(tr("There is no other change here to choose.")).Style(s.TextColor(s.Palette.Warning))
			return
		}
		to := bindFunc(func() string { return form.destination }, func(value string) {
			form.destination = value
			update()
		})
		ui.Field(tr(label), func() {
			recordedInput(selectField(to, form.choices(kind))).Label(tr(label)).Style(s.Width(s.Fill))
		})
	})
}

// jjAuthorMenu changes who wrote changes, when, and their signatures.
func (a *app) jjAuthorMenu(m *ui.Menu, commits []repository.Commit) {
	blocked := a.actionBusy || slices.ContainsFunc(commits, func(c repository.Commit) bool { return c.Immutable })
	subject := trf("%d changes", len(commits))
	if len(commits) == 1 {
		subject = commits[0].ShortHash + " · " + commitSubject(commits[0])
	}
	var revisions []string
	for _, commit := range commits {
		revisions = append(revisions, commit.Hash)
	}
	m.Submenu(tr("Author and signature"), func(sub *ui.Menu) {
		sub.Item(tr("Edit author and date")).Disabled(blocked).OnClick(handler(func() { a.offerJJMetaEdit(subject, commits, revisions) }))
		add := func(label string, kind repository.JJActionKind) {
			sub.Item(tr(label)).Disabled(blocked).OnClick(handler(func() {
				a.offerJJAction(label, subject, repository.JJAction{Kind: kind, Revisions: revisions})
			}))
		}
		add("Make me the author", repository.JJResetAuthor)
		add("Sign", repository.JJSign)
		add("Remove signature", repository.JJUnsign)
	})
}

const jjDateLayout = "2006-01-02 15:04"

// jjMetaAction is the edit the author and date fields ask for. An empty field
// leaves what it stands for as it is.
func jjMetaAction(revisions []string, name, email, date string) (repository.JJAction, bool) {
	action := repository.JJAction{Kind: repository.JJMetaEdit, Revisions: revisions}
	name, email, date = strings.TrimSpace(name), strings.TrimSpace(email), strings.TrimSpace(date)
	if (name == "") != (email == "") || strings.ContainsAny(name+email, "<>\r\n") {
		return action, false
	}
	if name != "" {
		action.Author = name + " <" + email + ">"
	}
	if date != "" {
		when, err := time.ParseInLocation(jjDateLayout, date, time.Local)
		if err != nil {
			return action, false
		}
		action.AuthorDate = when.Format(time.RFC3339)
	}
	return action, action.Author != "" || action.AuthorDate != ""
}

func (a *app) offerJJMetaEdit(subject string, commits []repository.Commit, revisions []string) {
	if a.actionBusy || a.confirm != nil {
		return
	}
	view := a.snapshot
	name, email, date := commits[0].AuthorName, commits[0].AuthorEmail, ""
	if slices.ContainsFunc(commits, func(c repository.Commit) bool { return c.AuthorName != name || c.AuthorEmail != email }) {
		name, email = "", ""
	}
	oldName, oldEmail := name, email
	// The empty date field shows what stays: the date the change has.
	when := time.Now()
	if len(commits) == 1 {
		when = time.Unix(commits[0].UnixTimestamp, 0)
	}
	var request *confirmRequest
	update := func() {
		if request != nil {
			_, ok := jjMetaAction(revisions, name, email, date)
			same := strings.TrimSpace(name) == oldName && strings.TrimSpace(email) == oldEmail && strings.TrimSpace(date) == ""
			request.disabled = !ok || same
		}
	}
	field := func(label, placeholder string, value *string) {
		ui.Field(tr(label), func() {
			input := textInput(bindFunc(func() string { return *value }, func(text string) {
				*value = text
				update()
			})).Placeholder(placeholder)
			recordedField(input.Element).Label(tr(label)).Style(s.Width(s.Fill))
		})
	}
	a.askConfirm(confirmRequest{
		title: "Edit author and date", message: subject, confirmLabel: "Apply", settled: true,
		detail: "An empty field stays as it is. The changes and those on top of them get new commits.",
		fields: func() {
			field("Name", "", &name)
			field("Email", "", &email)
			field("Author date", when.Format(jjDateLayout), &date)
		},
		run: func() {
			if action, ok := jjMetaAction(revisions, name, email, date); ok {
				a.applyJJ(tr("Edit author and date"), view, action, func() { a.commitSelection = nil })
			}
		},
	})
	request = a.confirm
	update()
}

// jjRunMenu runs formatters or a command on a change and what follows it.
func (a *app) jjRunMenu(m *ui.Menu, c repository.Commit) {
	m.Submenu(tr("Run on this change"), func(sub *ui.Menu) {
		sub.Item(tr("Test with a command")).Disabled(a.actionBusy).OnClick(handler(func() {
			a.offerJJRun("Test with a command", repository.JJRunCheck, []repository.Commit{c})
		}))
		sub.Item(tr("Rewrite with a command")).Disabled(a.actionBusy || c.Immutable).OnClick(handler(func() {
			a.offerJJRun("Rewrite with a command", repository.JJRunRewrite, []repository.Commit{c})
		}))
		sub.Item(tr("Run the formatters")).Disabled(a.actionBusy || c.Immutable).OnClick(handler(func() {
			a.offerJJAction("Run the formatters", c.ShortHash+" · "+commitSubject(c), repository.JJAction{Kind: repository.JJFix, Target: c.Hash})
		}))
		sub.Item(tr("Find the change that broke it")).Disabled(a.actionBusy).OnClick(handler(func() {
			a.offerJJRun("Find the change that broke it", repository.JJRunBisect, []repository.Commit{c})
		}))
	})
}

// offerJJRun asks for a command to run on commits. For a search the only commit
// is the bad end, and the dialog asks for the good one.
func (a *app) offerJJRun(title string, kind repository.JJRunKind, commits []repository.Commit) {
	if _, ok := a.session.(repository.JJMoreSession); !ok || a.actionBusy || a.confirm != nil || len(commits) == 0 {
		return
	}
	view := a.snapshot
	request := repository.JJRunRequest{Kind: kind, Command: a.jjCommand}
	message := trf("%d changes", len(commits))
	if len(commits) == 1 {
		message = commits[0].ShortHash + " · " + commitSubject(commits[0])
	}
	detail := "The command runs on a copy of each change, and what it edits is thrown away."
	form := &jjRewriteForm{}
	switch kind {
	case repository.JJRunRewrite:
		detail = "The command runs on a copy of the change, and what it edits becomes part of the change."
	case repository.JJRunBisect:
		detail = "The command runs in the working copy at each step of the search. Exit 0 means good, 125 skips the change, 127 stops, anything else means bad. The working copy then goes back to where it was."
		form.destinations(commits[0], view.Commits, view)
		form.destination = ""
		// The last good change is often a release, long out of the list.
		names := form.anyLabels
		for _, branch := range view.Branches {
			names = append(names, branch.Name)
		}
		for _, tag := range view.Tags {
			names = append(names, tag.Name)
		}
		form.anyLabels = names
	}
	if kind != repository.JJRunBisect {
		for _, commit := range commits {
			request.Revisions = append(request.Revisions, commit.Hash)
		}
	}
	var dialog *confirmRequest
	update := func() {
		if dialog != nil {
			dialog.disabled = strings.TrimSpace(request.Command) == "" || kind == repository.JJRunBisect && strings.TrimSpace(form.destination) == ""
		}
	}
	a.askConfirm(confirmRequest{
		title: title, message: message, detail: tr(detail) + "\n\n" + tr("Run only commands you trust."), confirmLabel: "Run", settled: true,
		fields: func() {
			if kind == repository.JJRunBisect {
				good := bindFunc(func() string { return form.destination }, func(value string) {
					form.destination = value
					update()
				})
				ui.Field(tr("Last change known to be good"), func() {
					input := ui.Autocomplete(good, form.anyLabels, ui.AutocompleteOptions{OpenOnClick: true})
					recordedField(sunken(input.Placeholder(tr("A tag, a bookmark or a commit")).Element)).Label(tr("Last change known to be good")).Style(s.Width(s.Fill)).AutoFocus()
				})
			}
			ui.Field(tr("Command"), func() {
				command := bindFunc(func() string { return request.Command }, func(value string) {
					request.Command = value
					update()
				})
				field := recordedField(textInput(command).Placeholder(tr("go test ./...")).Element).Label(tr("Command")).Style(s.Width(s.Fill))
				if kind != repository.JJRunBisect {
					field.AutoFocus()
				}
			})
		},
		run: func() {
			a.jjCommand = request.Command
			if kind == repository.JJRunBisect {
				request.Good, request.Bad = cmp.Or(form.hashes[form.destination], strings.TrimSpace(form.destination)), commits[0].Hash
			}
			var output string
			a.beginRepositoryActionMessage(tr(title), "", func(ctx context.Context, session repository.Session) error {
				runner, ok := session.(repository.JJMoreSession)
				if !ok {
					return repository.ErrJJReadOnly
				}
				var err error
				output, err = runner.JJRun(view.ReadContext(ctx), request)
				return err
			}, func() {
				if output == "" {
					output = tr("The command printed nothing.")
				}
				a.showJJText(title, message, output)
				a.showJJWarnings()
			})
		},
	})
	dialog = a.confirm
	update()
}

// jjTextLines is how many lines a dialog shows of a long text.
const jjTextLines = 500

// showJJText shows a command's output or a difference in a dialog.
func (a *app) showJJText(title, message, text string) {
	a.askConfirm(confirmRequest{
		title: title, message: message, confirmLabel: "Close", informational: true, tall: true,
		fields: func() {
			lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
			// A command's own lines may start with - or + and mean nothing by it.
			diff, header := strings.HasPrefix(text, "diff --git "), false
			ui.ScrollView().Label(tr(title)).Style(s.Width(s.Fill), s.MaxHeight(368), s.MinHeight(60)).Children(func() {
				ui.Column().Style(s.Width(s.Fill)).Children(func() {
					for i, line := range lines {
						if i == jjTextLines {
							ui.Text(trf("Only the first %d lines are shown", jjTextLines)).Style(smallText(1))
							break
						}
						style := []s.Attr{smallText(1), s.Font("monospace")}
						if strings.HasPrefix(line, "diff --git ") {
							header = true
						} else if strings.HasPrefix(line, "@@") {
							header = false
						}
						switch {
						case !diff:
						case header || strings.HasPrefix(line, "@@"):
							style = append(style, s.TextColor(s.Palette.TextMuted))
						case strings.HasPrefix(line, "-"):
							style = append(style, s.TextColor(s.Palette.Danger))
						case strings.HasPrefix(line, "+"):
							style = append(style, s.TextColor(s.Palette.Success))
						}
						ui.Text(line).Style(style...).Selectable()
					}
				})
			})
		},
	})
}

// showJJInterdiff compares the edits of two changes, leaving out what their
// parents differ in.
func (a *app) showJJInterdiff(from, to repository.Commit) {
	if a.confirm != nil {
		return
	}
	readJJMore(a, nil, func(ctx context.Context, reader repository.JJMoreSession) (string, error) {
		return reader.JJInterdiff(ctx, from.Hash, to.Hash)
	}, func(text string) {
		if strings.TrimSpace(text) == "" {
			text = tr("Both changes make the same edits.")
		}
		a.showJJText("Compare what the two changes do", from.ShortHash+" · "+commitSubject(from)+"\n"+to.ShortHash+" · "+commitSubject(to), text)
	})
}

// jjHistoryHunkMenu moves part of a file of an earlier change. It acts on the
// lines selected in the diff beside it, else on the hunk the caret is in.
func (a *app) jjHistoryHunkMenu(m *ui.Menu, commit repository.Commit, file repository.CommitFile) {
	if commit.Immutable || commit.ChangeID() == "" {
		return
	}
	shown := a.commitDiffState != nil && a.commitDiffHash == commit.Hash && a.commitDiffPath == file.Path && a.commitDiffPatch != ""
	m.Submenu(tr("Part of this file"), func(sub *ui.Menu) {
		what := "Current hunk"
		if shown && len(a.currentCustomPatchSelections()) > 0 {
			what = "Selected lines"
		}
		sub.Item(tr(what)).Disabled(true)
		reason := ""
		switch {
		case !shown:
			reason = "Open this file's diff first."
		case file.PreviousPath != "" && file.Status == "R":
			reason = "A renamed file moves as a whole."
		case a.diffWholeFile && what == "Current hunk":
			reason = "Turn off Show whole file first, or select lines."
		}
		add := func(label string, kind repository.JJActionKind, blocked bool) {
			item := sub.Item(tr(label)).Disabled(a.actionBusy || blocked || reason != "")
			if reason != "" {
				item.Tooltip(tr(reason))
			}
			item.OnClick(handler(func() { a.offerJJHistoryPiece(kind, commit, file) }))
		}
		parent, listed := a.jjParent(commit)
		add("Move into parent", repository.JJHunkSquash, len(commit.Parents) != 1 || listed && parent.Immutable)
		add("Split into new change", repository.JJHunkSplit, len(commit.Parents) != 1)
		add("Discard from this change", repository.JJHunkDiscard, false)
		sub.Separator()
		sub.Item(tr("Select lines")).Disabled(!shown || !a.customPatchLineSelectionAvailable()).OnClick(handler(a.startLineSelection))
	})
}

func (a *app) offerJJHistoryPiece(kind repository.JJActionKind, commit repository.Commit, file repository.CommitFile) {
	if a.commitDiffState == nil || a.commitDiffHash != commit.Hash || a.commitDiffPath != file.Path {
		return
	}
	target := repository.File{Path: file.Path}
	reverse := kind == repository.JJHunkDiscard
	var text, what string
	var whole bool
	var err error
	if selections := a.currentCustomPatchSelections(); len(selections) > 0 {
		count := 0
		for _, selection := range selections {
			count += selection.End - selection.Start + 1
		}
		what = selectedLinesLabel(count)
		text, whole, err = partialPatchFromView(a.commitDiffPatch, viewerPatch(a.commitDiffPatch, a.commitDiffWhole), target, selections, reverse)
	} else {
		hunk, _ := a.commitDiffState.CurrentHunk()
		what = trf("Hunk %d/%d", hunk+1, len(a.commitDiffState.Hunks()))
		var parsed []editor.FilePatch
		if parsed, err = editor.ParsePatch(a.commitDiffPatch); err == nil && len(parsed) == 1 {
			text, whole, err = partialPatchForIdentities(a.commitDiffPatch, target, customPatchHunkRunIdentities(parsed[0], hunk), reverse)
		}
	}
	if err != nil {
		a.notifyError(err)
		return
	}
	if text == "" && !whole {
		a.notify("", tr("Nothing to move"), tr("Select changed lines, not unchanged ones."))
		return
	}
	if whole {
		text = ""
	}
	a.offerJJPieceOf(commit.Hash, kind, target, text, whole, what)
}

// jjConflictMarkerSize is the length of the markers in text: jj writes longer
// ones when the file itself holds something like them.
func jjConflictMarkerSize(text string) int {
	for line := range strings.Lines(text) {
		if size := len(line) - len(strings.TrimLeft(line, "<")); size >= defaultConflictMarkerSize {
			return size
		}
	}
	return defaultConflictMarkerSize
}

// jjConflictState reads a conflicted file, or says why it cannot be settled in
// the dialog: one with more than two sides has no Git form.
func jjConflictState(path, text string) (*conflictState, error) {
	state := newConflictState(path, text, jjConflictMarkerSize(text))
	markers := 0
	for _, line := range state.lines {
		if conflictMarkerWithLabel(line, '<', state.markerSize) {
			markers++
		}
		if strings.Contains(line, "(no terminating newline)") {
			markers = -1
			break
		}
	}
	if markers <= 0 || markers != len(state.regions) {
		return nil, errors.New(tr("This conflict cannot be shown here. Edit its markers, or keep one side."))
	}
	return state, nil
}

// openJJConflict settles a file's conflicts one by one. Nothing is written
// until every one is settled and the dialog is accepted.
func (a *app) openJJConflict(file repository.File) {
	if a.actionBusy || a.confirm != nil {
		return
	}
	view := a.snapshot
	readJJMore(a, nil, func(ctx context.Context, reader repository.JJMoreSession) (*conflictState, error) {
		text, err := reader.JJConflictText(ctx, file)
		if err != nil {
			return nil, err
		}
		return jjConflictState(file.Path, text)
	}, func(state *conflictState) {
		var request *confirmRequest
		steps := 0
		total := len(state.regions)
		changed := func(ok bool) {
			if ok {
				steps++
				request.disabled = len(state.regions) > 0
			}
		}
		a.askConfirm(confirmRequest{
			title: "Resolve conflicts here", message: file.Path, confirmLabel: "Apply", settled: true, disabled: true, tall: true,
			detail: "Choose what stays for each conflict. The file is written when you apply.",
			fields: func() {
				ui.DynamicOn(live(func() [2]int { return [2]int{steps, state.selected} }), func([2]int) {
					a.jjConflictFields(state, total, changed)
				})
			},
			run: func() {
				a.applyJJ(trf("Resolved %s", file.Path), view, repository.JJAction{Kind: repository.JJWriteResult, File: file, Result: state.text()},
					func() { a.syncDiscardedCodeFiles([]repository.File{file}) })
			},
		})
		request = a.confirm
	})
}

func (a *app) jjConflictFields(state *conflictState, total int, changed func(bool)) {
	region, open := state.current()
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
		ui.Text(trf("%d of %d conflicts settled", total-len(state.regions), total)).Style(s.Grow(1))
		navButton("").Label(tr("Previous conflict")).Tooltip(tr("Previous conflict")).Disabled(state.selected == 0 || !open).
			OnClick(handler(func() { state.moveSelection(-1) })).Children(func() { ui.Icon(chevronUpIcon) })
		navButton("").Label(tr("Next conflict")).Tooltip(tr("Next conflict")).Disabled(!open || state.selected >= len(state.regions)-1).
			OnClick(handler(func() { state.moveSelection(1) })).Children(func() { ui.Icon(chevronDownIcon) })
		navButton(tr("Undo")).Label(tr("Undo the last choice")).Disabled(len(state.undo) == 0).
			OnClick(handler(func() { changed(state.undoResolution()) }))
	})
	if !open {
		return
	}
	side := func(label string, from, to int, color s.Color) {
		mutedNote(tr(label))
		lines := state.lines[from:to]
		ui.ScrollView().Label(tr(label)).Style(s.Width(s.Fill), s.MaxHeight(134), s.NoShrink(true),
			s.Background(color.Alpha(0.08))).Children(func() {
			ui.Text(strings.Join(lines[:min(len(lines), jjTextLines)], "\n")).Style(smallText(1), s.Font("monospace"), s.Padding(4)).Selectable()
		})
	}
	end := region.split
	if region.hasBase() {
		end = region.base
	}
	// The sides give way in a low window; the choices stay in sight.
	ui.ScrollView().KeepScrollbars(true).Style(s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(0, 12, 0, 0)).Children(func() {
			side("First side", region.start+1, end, s.Palette.Success)
			if region.hasBase() {
				side("Before both", region.base+1, region.split, s.Palette.TextMuted)
			}
			side("Second side", region.split+1, region.end, s.Palette.Accent)
		})
	})
	ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
		pick := func(label string, side conflictSide) {
			navButton(tr(label)).OnClick(handler(func() { changed(state.resolve(side)) }))
		}
		pick("Keep the first side", conflictCurrent)
		pick("Keep the second side", conflictIncoming)
		pick("Keep both", conflictBoth)
		if region.hasBase() {
			pick("Keep the original", conflictBase)
		}
	})
}
