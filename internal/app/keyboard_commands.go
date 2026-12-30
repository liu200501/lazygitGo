package app

import (
	"context"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// These definitions drive both shortcut registration and the help reference.
// Shift is explicit: lazygit's p (pull) and P (push) are different commands.
type keyboardCommand struct {
	group, keys, label string
	mods               ui.Modifiers
	key                ui.Key
	run                func(*app)
}

func (command keyboardCommand) opensChangesCommitForm() bool {
	return command.group == "Changes" && command.key == ui.KeyC && command.mods == 0
}

func keyboardCommands() []keyboardCommand {
	commands := []keyboardCommand{
		{"Everywhere", "p", "Pull from the upstream branch", 0, ui.KeyP, (*app).confirmPull},
		{"Everywhere", "P", "Push to the remote", ui.Shift, ui.KeyP, (*app).confirmPush},
		{"Everywhere", "z", "Undo the latest eligible Git operation", 0, ui.KeyZ, (*app).confirmUndo},
		{"Everywhere", "Z", "Redo the latest undone Git operation", ui.Shift, ui.KeyZ, (*app).confirmRedo},
		{"Changes", "Space", "Stage or unstage the chosen file, or the lines picked in its diff", 0, ui.KeySpace, (*app).toggleStageSelected},
		{"Changes", "c", "Write a commit message", 0, ui.KeyC, func(a *app) {
			if a.jjMode() || hasStagedFiles(a.snapshot.Files) {
				a.openCommitForm(false)
			}
		}},
		{"Changes", "Ctrl+Enter", "Commit the staged changes", ui.Ctrl, ui.KeyEnter, (*app).beginCommit},
		{"Changes", "Ctrl+I", "Preview and apply a patch or diff file", ui.Ctrl, ui.KeyI, (*app).beginPatchImport},
		{"Changes", "M", "Apply a mailbox patch with a three-way fallback", ui.Shift, ui.KeyM, (*app).beginMailboxPatchImport},
		{"Changes", "A", "Amend the chosen commit with staged changes", ui.Shift, ui.KeyA, func(a *app) {
			if hasStagedFiles(a.snapshot.Files) {
				a.openCommitForm(true)
			}
		}},
		{"Changes", "a", "Stage or unstage all changes", 0, ui.KeyA, (*app).toggleStageAllShown},
		{"Changes", "s", "Stash changes", 0, ui.KeyS, (*app).openStashForm},
		{"Changes", "f", "Fetch from the remotes", 0, ui.KeyF, (*app).beginFetch},
		{"Changes", "i", "Ignore file in .gitignore", 0, ui.KeyI, func(a *app) { a.ignoreSelectedFile(false) }},
		{"Changes", "I", "Exclude file locally", ui.Shift, ui.KeyI, func(a *app) { a.ignoreSelectedFile(true) }},
		{"Changes", "d", "Discard the chosen file's changes", 0, ui.KeyD, (*app).discardChosen},
		{"Changes", "b", "Blame the chosen file", 0, ui.KeyB, (*app).beginBlame},
		{"Changes", "e", "Open the chosen file in the built-in editor", 0, ui.KeyE, func(a *app) {
			if change, ok := a.selectedChange(); ok {
				a.openGitFileInBuiltInEditor(a.snapshot.Root, change.file.Path)
			}
		}},
		{"Changes", "y", "Copy the chosen file's relative path", 0, ui.KeyY, func(a *app) {
			if change, ok := a.selectedChange(); ok {
				a.copyToClipboard("relative path", change.file.Path)
			}
		}},
		{"Changes", "Y", "Copy the chosen file's absolute path", ui.Shift, ui.KeyY, func(a *app) {
			if change, ok := a.selectedChange(); ok {
				a.copyToClipboard("absolute path", a.repositoryPath(change.file.Path))
			}
		}},
		{"Changes", "r", "Mark the chosen file reviewed or unreviewed", 0, ui.KeyR, (*app).toggleSelectedReviewed},
		{"Changes", "R", "Go to the next unreviewed file", ui.Shift, ui.KeyR, (*app).selectNextUnreviewed},
		{"Changes", "Alt+J", "Go to the next changed file", ui.Alt, ui.KeyJ, func(a *app) { a.changedFileNavigation(1) }},
		{"Changes", "Alt+K", "Go to the previous changed file", ui.Alt, ui.KeyK, func(a *app) { a.changedFileNavigation(-1) }},
		{"History and graph", "Ctrl+Space", "Toggle batch selection", ui.Ctrl, ui.KeySpace, (*app).toggleSelectedCommitForBatch},
		{"History and graph", "Ctrl+B", "Add all files from the chosen commit to Custom Patch", ui.Ctrl, ui.KeyB, (*app).addSelectedCustomPatchCommit},
		{"History and graph", "B", "Review Custom Patch", ui.Shift, ui.KeyB, (*app).openCustomPatchBuilder},
		{"History and graph", "y", "Copy the chosen commit's hash", 0, ui.KeyY, func(a *app) {
			if commit, ok := a.selectedVisibleCommit(); ok {
				a.copyToClipboard("commit hash", commit.Hash)
			}
		}},
		{"History and graph", "e", "Edit commit (pause rebase)", 0, ui.KeyE, func(a *app) {
			if c, ok := a.selectedVisibleCommit(); ok {
				a.confirmEditCommit(c)
			}
		}},
		{"History and graph", "r", "Reword the chosen commit", 0, ui.KeyR, (*app).rewordSelectedCommit},
		{"History and graph", "b", "Start bisect, or mark the current test commit bad", 0, ui.KeyB, func(a *app) {
			if a.snapshot.Bisect != nil && a.snapshot.Bisect.Active {
				a.confirmBisectMark("bad", "")
				return
			}
			if c, ok := a.selectedVisibleCommit(); ok {
				a.openBisectStartForm(c)
			}
		}},
		{"History and graph", "g", "Mark the current test commit good (bisect)", 0, ui.KeyG, func(a *app) { a.markBisectByKey("good") }},
		{"History and graph", "K", "Skip the current test commit (bisect)", ui.Shift, ui.KeyK, func(a *app) { a.markBisectByKey("skip") }},
		{"History and graph", "R", "Reset the current bisect", ui.Shift, ui.KeyR, (*app).confirmBisectReset},
		{"History and graph", "A", "Amend the chosen commit with staged changes", ui.Shift, ui.KeyA, (*app).confirmSelectedAmendCommit},
		{"History and graph", "s", "Squash the chosen commit into its older neighbor", 0, ui.KeyS, func(a *app) { a.confirmSelectedCombineCommit(repository.CombineSquash) }},
		{"History and graph", "f", "Fix up the chosen commit into its older neighbor", 0, ui.KeyF, func(a *app) { a.confirmSelectedCombineCommit(repository.CombineFixup) }},
		{"History and graph", "F", "Create fixup commit from staged changes", ui.Shift, ui.KeyF, func(a *app) {
			if c, ok := a.selectedVisibleCommit(); ok {
				a.confirmCreateFixupCommit(c)
			}
		}},
		{"History and graph", "S", "Apply fixups from this commit through HEAD", ui.Shift, ui.KeyS, func(a *app) {
			if c, ok := a.selectedVisibleCommit(); ok {
				a.confirmApplyFixupCommits(c)
			}
		}},
		{"History and graph", "d", "Drop the chosen commit", 0, ui.KeyD, (*app).confirmSelectedDropCommit},
		{"History and graph", "n", "Create branch", 0, ui.KeyN, func(a *app) {
			if commit, ok := a.selectedVisibleCommit(); ok {
				a.openCommitBranchForm(commit)
			}
		}},
		{"History and graph", "T", "Create tag", ui.Shift, ui.KeyT, func(a *app) {
			if commit, ok := a.selectedVisibleCommit(); ok {
				a.openCommitTagForm(commit)
			}
		}},
		{"History and graph", "t", "Revert the chosen commit", 0, ui.KeyT, func(a *app) { a.confirmCommitAction(true) }},
		{"History and graph", "C", "Copy commits for cherry-pick", ui.Shift, ui.KeyC, (*app).copyKeyboardCommits},
		{"History and graph", "V", "Cherry-pick copied commits", ui.Shift, ui.KeyV, (*app).pasteKeyboardCommits},
		{"History and graph", "Ctrl+K", "Move the chosen commit toward newer history", ui.Ctrl, ui.KeyK, func(a *app) { a.confirmSelectedMoveCommit(repository.MoveCommitNewer) }},
		{"History and graph", "Ctrl+J", "Move the chosen commit toward older history", ui.Ctrl, ui.KeyJ, func(a *app) { a.confirmSelectedMoveCommit(repository.MoveCommitOlder) }},
		{"History and graph", "Space", "Checkout this commit", 0, ui.KeySpace, func(a *app) {
			if c, ok := a.selectedVisibleCommit(); ok {
				a.confirmCheckoutCommit(c)
			}
		}},
		{"Branches", "Space", "Check out the chosen branch", 0, ui.KeySpace, (*app).checkoutSelectedBranch},
		{"Branches", "y", "Copy the chosen branch's name", 0, ui.KeyY, func(a *app) {
			if branch, ok := a.branchAt(a.selectedBranchRow); ok {
				a.copyToClipboard("branch name", branch.Name)
			}
		}},
		{"Branches", "n", "Create a branch", 0, ui.KeyN, (*app).beginNewBranch},
		{"Branches", "M", "Merge into current", ui.Shift, ui.KeyM, (*app).confirmMergeSelectedBranch},
		{"Branches", "f", "Fast-forward", 0, ui.KeyF, func(a *app) {
			if branch, ok := a.branchAt(a.selectedBranchRow); ok {
				a.beginFastForwardBranch(branch)
			}
		}},
		{"Branches", "F", "Force checkout", ui.Shift, ui.KeyF, func(a *app) {
			if branch, ok := a.branchAt(a.selectedBranchRow); ok {
				a.confirmForceCheckoutBranch(branch)
			}
		}},
		{"Branches", "R", "Rename", ui.Shift, ui.KeyR, func(a *app) {
			if branch, ok := a.branchAt(a.selectedBranchRow); ok {
				a.renameBranch = branch.Name
				a.showRenameForm = true
			}
		}},
		{"Branches", "r", "Rebase current onto this", 0, ui.KeyR, func(a *app) {
			if b, ok := a.branchAt(a.selectedBranchRow); ok {
				a.confirmRebaseOntoBranch(b)
			}
		}},
		{"Branches", "d", "Delete the chosen branch", 0, ui.KeyD, (*app).confirmDeleteSelectedBranch},
		{"Branches", "u", "Unset upstream", 0, ui.KeyU, (*app).unsetSelectedUpstream},
		{"Branches", "Shift+G", "Open pull request in browser", ui.Shift, ui.KeyG, (*app).confirmOpenPullRequest},
		{"Remotes", "n", "Add remote", 0, ui.KeyN, (*app).openAddRemote},
		{"Remotes", "f", "Fetch remote", 0, ui.KeyF, (*app).fetchSelectedRemote},
		{"Remotes", "e", "Edit remote", 0, ui.KeyE, (*app).editSelectedRemote},
		{"Remotes", "o", "Open the remote in a browser", 0, ui.KeyO, (*app).openSelectedRemoteWebURL},
		{"Remotes", "c", "Copy the remote's web URL", 0, ui.KeyC, (*app).copySelectedRemoteWebURL},
		{"Remotes", "Shift+O", "Edit the remote's web URL", ui.Shift, ui.KeyO, (*app).editSelectedRemoteWebURL},
		// Shift+D, not d: on the Branches page these keys sit alongside the
		// Remote branches keys, where d deletes the chosen branch.
		{"Remotes", "Shift+D", "Remove remote", ui.Shift, ui.KeyD, (*app).confirmRemoveSelectedRemote},
		{"Remote branches", "Space", "Check out the chosen remote branch", 0, ui.KeySpace, (*app).checkoutSelectedRemoteBranch},
		{"Remote branches", "Shift+Space", "Checkout detached", ui.Shift, ui.KeySpace, (*app).confirmCheckoutSelectedRemoteBranch},
		{"Remote branches", "u", "Set upstream", 0, ui.KeyU, (*app).setSelectedRemoteBranchUpstream},
		{"Remote branches", "M", "Merge into current", ui.Shift, ui.KeyM, (*app).confirmMergeSelectedRemoteBranch},
		{"Remote branches", "r", "Rebase current onto this", 0, ui.KeyR, (*app).confirmRebaseSelectedRemoteBranch},
		{"Remote branches", "d", "Delete remote branch", 0, ui.KeyD, (*app).confirmDeleteSelectedRemoteBranch},
		{"Stash", "Space", "Apply the chosen stash", 0, ui.KeySpace, (*app).applySelectedStash},
		{"Stash", "r", "Rename stash", 0, ui.KeyR, func(a *app) {
			if a.selectedStash >= 0 && a.selectedStash < len(a.snapshot.Stashes) {
				a.openStashRename(a.snapshot.Stashes[a.selectedStash])
			}
		}},
		{"Stash", "g", "Pop (apply and drop)", 0, ui.KeyG, func(a *app) { a.confirmStashMutation(true) }},
		{"Stash", "d", "Drop the chosen stash", 0, ui.KeyD, func(a *app) { a.confirmStashMutation(false) }},
		{"Tags", "n", "Create tag", 0, ui.KeyN, (*app).openTagForm},
		{"Tags", "d", "Delete tag", 0, ui.KeyD, (*app).confirmDeleteSelectedTag},
		{"Tags", "Shift+P", "Push tag", ui.Shift, ui.KeyP, (*app).beginPushSelectedTag},
		{"Tags", "Shift+A", "Push all tags", ui.Shift, ui.KeyA, (*app).beginPushAllTags},
		{"Worktrees", "n", "Create worktree", 0, ui.KeyN, (*app).beginNewWorktree},
		{"Worktrees", "Space", "Open worktree", 0, ui.KeySpace, (*app).openSelectedWorktree},
		{"Worktrees", "o", "Open worktree", 0, ui.KeyO, (*app).openSelectedWorktree},
		{"Worktrees", "e", "Open worktree in editor", 0, ui.KeyE, (*app).openSelectedWorktreeInEditor},
		{"Worktrees", "t", "Open worktree terminal", 0, ui.KeyT, (*app).openSelectedWorktreeTerminal},
		{"Worktrees", "m", "Move worktree", 0, ui.KeyM, (*app).openSelectedWorktreeMoveForm},
		{"Worktrees", "f", "Fetch worktree", 0, ui.KeyF, (*app).fetchSelectedWorktree},
		{"Worktrees", "l", "Lock or unlock worktree", 0, ui.KeyL, (*app).toggleSelectedWorktreeLock},
		{"Worktrees", "p", "Prune stale worktree records", 0, ui.KeyP, (*app).confirmPruneWorktrees},
		{"Worktrees", "r", "Repair worktree metadata", 0, ui.KeyR, (*app).repairWorktrees},
		{"Worktrees", "d", "Remove worktree", 0, ui.KeyD, (*app).confirmDeleteSelectedWorktree},
		{"Worktrees", "Shift+D", "Force remove worktree", ui.Shift, ui.KeyD, (*app).confirmForceDeleteSelectedWorktree},
		{"Submodules", "n", "Add Submodule", 0, ui.KeyN, func(a *app) { a.showSubmoduleForm = true }},
		{"Submodules", "u", "Update submodule", 0, ui.KeyU, (*app).updateSelectedSubmodule},
		{"Submodules", "d", "Delete submodule", 0, ui.KeyD, (*app).confirmDeleteSelectedSubmodule},
	}
	for _, group := range []string{"History and graph", "Historical files"} {
		commands = append(commands,
			keyboardCommand{group, "h", "Compare commit with HEAD", 0, ui.KeyH, func(a *app) { a.compareSelectedCommit(false) }},
			keyboardCommand{group, "H", "Compare parent with commit", ui.Shift, ui.KeyH, func(a *app) { a.compareSelectedCommit(true) }},
			keyboardCommand{group, "Shift+R", "Restore the chosen historical file after confirmation", ui.Shift, ui.KeyR, (*app).confirmRestoreSelectedHistoricalFile},
		)
	}
	commands = append(commands,
		keyboardCommand{"Historical files", "Space", "Apply this file", 0, ui.KeySpace, func(a *app) {
			if stash, file, ok := a.chosenStashFile(); ok {
				a.applyStashFile(stash, file)
			} else if a.focusedKeyboardPane() == "journal-files" {
				a.toggleJournalFile()
			}
		}},
		keyboardCommand{"Historical files", "d", "Discard this file", 0, ui.KeyD, func(a *app) {
			if stash, file, ok := a.chosenStashFile(); ok {
				a.confirmDiscardStashFile(stash, file)
			}
		}},
		keyboardCommand{"Historical files", "Ctrl+B", "Add the chosen historical file to Custom Patch", ui.Ctrl, ui.KeyB, (*app).addSelectedCustomPatchFile},
	)
	return commands

}

// markBisectByKey marks the test commit; without a bisect the keys do nothing.
func (a *app) markBisectByKey(term string) {
	if a.snapshot.Bisect != nil && a.snapshot.Bisect.Active {
		a.confirmBisectMark(term, "")
	}
}

// quietOnButtons are the commands that change the chosen item, by group. While
// the keyboard has moved the focus to a button, the item is not where the user
// is looking, so their keys wait until the focus is back in a panel.
var quietOnButtons = map[string]string{
	"Changes":           " a d i I A ",
	"History and graph": " e r b g K R A s f F S d t V Ctrl+K Ctrl+J ",
	"Branches":          " M f F R r d u ",
	"Remotes":           " Shift+D ",
	"Remote branches":   " u M r d ",
	"Stash":             " g d ",
	"Tags":              " d Shift+P Shift+A ",
	"Worktrees":         " m l p r d Shift+D ",
	"Submodules":        " u d ",
	"Historical files":  " Shift+R d ",
}

func (command keyboardCommand) quietOnButtons() bool {
	return strings.Contains(quietOnButtons[command.group], " "+command.keys+" ")
}

// buttonHasKeyboard says the keyboard, not a click, put the focus on a button.
func (a *app) buttonHasKeyboard() bool { return a.keyboardFocusVisible && a.focusButtonHad }

func (a *app) keyboardActionGroup() string {
	switch a.focusedKeyboardPane() {
	case "toolbar", "status", "sidebar":
		return ""
	case "diff", "history-diff", "branch-diff", "stash-diff", "file-history-diff", "comparison-diff", "journal-diff", "worktree-diff":
		return "Diff review"
	case "commit-files", "branch-files", "stash-files", "comparison-files", "file-history-files", "file-history", "branch-commits", "journal-files", "worktree-commits", "worktree-files":
		return "Historical files"

	case "remote-branches":
		return "Remote branches"
	}
	switch a.workspaceTab {
	case sectionChanges:
		return "Changes"
	case sectionHistory, sectionGraph:
		return "History and graph"
	case sectionBranches:
		return "Branches"
	case sectionStash:
		return "Stash"
	case sectionTags:
		return "Tags"
	case sectionWorktrees:
		return "Worktrees"
	case sectionSubmodules:
		return "Submodules"
	case sectionTerminal:
		return "Terminal"
	case sectionActions:
		return "GitHub Actions"
	case sectionReleases:
		return "GitHub Releases"
	case sectionReflog:
		return "Reflog"
	}
	return ""
}

// registerCustomCommandKeys gives user bindings first refusal across all
// global workspace shortcuts. Callers must invoke it before global keys, after
// modal and text-input early returns so typing and dialogs remain intact.
func (a *app) registerCustomCommandKeys(bind keyBinder) {
	if a.textFocused() || a.state != stateReady || a.editorOnlyWorkspace() || a.terminalVisible() || a.fileEditing {
		return
	}
	if a.workspaceTab == sectionChanges && a.conflictState != nil && a.conflictStageTab == 3 {
		return
	}
	group := a.keyboardActionGroup()
	for _, command := range a.settings.CustomCommands {
		if !customCommandInContext(command, group) {
			continue
		}
		mods, key, ok := parseCustomCommandKey(command.Key)
		if !ok {
			continue
		}
		command := command
		bind(mods, key, customShortcutDefinition(command), func() {
			a.runCustomCommandByMenu(command)
		})
	}
}

func (a *app) registerGitCommands(bind keyBinder) {
	if a.textFocused() || a.editorOnlyWorkspace() || a.keyEdit.recording != "" {
		return
	}
	group := a.keyboardActionGroup()
	changesDiff := a.workspaceTab == sectionChanges && group == "Diff review" && a.focusedKeyboardPane() == "diff" && a.diffState != nil
	inScope := func(command keyboardCommand) bool {
		// The Branches page lists remote branches, not remotes, so the Remotes
		// keys ride along with the Remote branches keys and act on the chosen
		// branch's remote. Without this they would never be registered.
		return command.group == group ||
			(group == "Remote branches" && command.group == "Remotes") ||
			(changesDiff && command.opensChangesCommitForm())
	}
	a.keyServices = currentServices()
	// The blame view is a read-only report on one file. While it is open the
	// keys that act on the chosen file (Space to stage, D to discard, I to
	// ignore, and the rest of the Changes commands) must not fire through it,
	// so a key pressed over the report does nothing to the working tree.
	blameOpen := a.blameState != nil || a.blameLoading
	if blameOpen {
		bind(0, ui.KeyEscape, shortcutDefinition{
			id: "git/Changes/Close blame", chord: "Esc", label: tr("Close blame"),
		}, a.closeBlame)
	}
	keys := a.keyResolution()
	commands, refs := keyboardCommands(), keyCommandRefs()
	// An action of the focused scope takes a key before an Everywhere action
	// on the same key: a selected tag's Push tag keeps its P over global push.
	scoped := map[boundKey]bool{}
	for i, command := range commands {
		if inScope(command) && command.group != "Everywhere" && a.allowsRepositoryShortcut(command) {
			for _, b := range keys.byID[refs[i].id] {
				scoped[b] = true
			}
		}
	}
	for i, command := range commands {
		if !a.allowsRepositoryShortcut(command) || (blameOpen && command.group == "Changes") {
			continue
		}
		if command.group != "Everywhere" && !inScope(command) {
			continue
		}
		command, ref := command, refs[i]
		for _, b := range keys.byID[ref.id] {
			if command.group == "Everywhere" && scoped[b] {
				continue
			}
			definition := shortcutDefinition{
				id:    "git/" + command.group + "/" + command.label,
				chord: keyDefinitionChord(ref, b), label: tr(command.label),
			}
			bind(b.mods, b.key, definition, func() {
				// A held key runs its action once, not once for each repeat,
				// except where it only moves.
				if a.keyWindow != nil && a.keyWindow.ShortcutRepeated() && command.mods != ui.Alt {
					return
				}
				if command.quietOnButtons() && a.buttonHasKeyboard() {
					a.notify("info", tr("The focus is on a button"), trf("Press Escape to go back to the list, then %s.", boundKeyLabel(b)))
					return
				}
				command.run(a)
			})
		}
	}
}

func (a *app) copyKeyboardCommits() {
	var selected []repository.Commit
	if isCommitSection(a.workspaceTab) && !a.fileHistoryOpen {
		selected = a.selectedCommitsForBatch()
	}
	if len(selected) == 0 {
		if commit, ok := a.selectedComparisonCommit(); ok {
			selected = []repository.Commit{commit}
		}
	}
	if len(selected) == 0 {
		return
	}
	a.keyboardCopied = append([]repository.Commit(nil), selected...)
	a.notify("success", "Copied commits for cherry-pick", a.pasteCommitsHint())
}

func (a *app) pasteKeyboardCommits() {
	if len(a.keyboardCopied) == 0 || a.actionBusy || a.session == nil {
		return
	}
	commits := append([]repository.Commit(nil), a.keyboardCopied...)
	lines := make([]string, len(commits))
	for i, commit := range commits {
		lines[i] = commit.ShortHash + " " + commit.Subject
	}
	a.askConfirm(confirmRequest{title: "Cherry-pick Commit", message: trf("Cherry-pick %d commits onto %s?", len(commits), a.snapshot.Branch), detail: strings.Join(lines, "\n"), confirmLabel: "Cherry-pick", run: func() {
		a.beginRepositoryActionMessage(tr("Applied batch commit action"), "", func(ctx context.Context, s repository.Session) error {
			return requireHistorySession(s).CherryPickCommits(ctx, commits)
		}, nil)
	}})
}

// pasteCommitsHint names the key that cherry-picks the copied commits.
func (a *app) pasteCommitsHint() string {
	for i, command := range keyboardCommands() {
		if command.label != "Cherry-pick copied commits" {
			continue
		}
		ref := keyCommandRefs()[i]
		bound := a.keysOf(ref.id)
		switch {
		case len(bound) == 1 && bound[0] == ref.def:
			return tr("Press Shift+V in History to cherry-pick the copied commits.")
		case len(bound) > 0:
			return trf("Press %s in History to cherry-pick the copied commits.", boundKeyLabel(bound[0]))
		}
		return tr("Cherry-pick copied commits")
	}
	return tr("Press Shift+V in History to cherry-pick the copied commits.")
}

// copyToClipboard copies text for a keyboard command, which runs without the
// frame's context; the services come from the frame that registered it.
func (a *app) copyToClipboard(what, text string) {
	a.notifyCopied(a.keyServices, what, text)
}
