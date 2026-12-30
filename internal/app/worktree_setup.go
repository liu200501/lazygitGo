package app

import (
	"context"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// defaultWorktreeCopy is what a new worktree copies in a repository that has
// not said otherwise: the local settings most projects need in order to run.
const defaultWorktreeCopy = ".env*\n.envrc"

// What the New Worktree form does with uncommitted changes, in the order its
// choices are shown.
const (
	worktreeChangesStay = iota
	worktreeChangesMove
	worktreeChangesCopy
)

// worktreeSetup is what a repository's new worktrees get once they exist.
type worktreeSetup struct {
	Copy    string `json:"copy,omitempty"`
	Command string `json:"command,omitempty"`
}

func (a *app) worktreeSetup() worktreeSetup {
	if setup, ok := a.settings.WorktreeSetups[hostingBindingKey(a.remoteWebRepositoryKey())]; ok {
		return setup
	}
	return worktreeSetup{Copy: defaultWorktreeCopy}
}

// loadWorktreeSetup fills the form with the repository's setup.
func (a *app) loadWorktreeSetup() {
	setup := a.worktreeSetup()
	a.worktreeCopy, a.worktreeCommand = setup.Copy, setup.Command
	a.worktreeCarry = worktreeChangesStay
	a.worktreeAdvanced = false
}

func (a *app) saveWorktreeSetup(setup worktreeSetup) {
	key := hostingBindingKey(a.remoteWebRepositoryKey())
	if key == "" || setup == a.worktreeSetup() {
		return
	}
	if a.settings.WorktreeSetups == nil {
		a.settings.WorktreeSetups = map[string]worktreeSetup{}
	}
	a.settings.WorktreeSetups[key] = setup
	a.saveSettings()
}

// createPreparedWorktree adds a worktree, brings it the changes and local files
// asked for, and then calls done. Once Git has made the worktree, a later step
// that fails is reported without undoing it.
func (a *app) createPreparedWorktree(options repository.WorktreeCreateOptions, setup worktreeSetup, changes int, done func()) {
	if a.jjMode() {
		setup, changes = worktreeSetup{}, worktreeChangesStay
	}
	if options.NoCheckout || options.Orphan {
		changes = worktreeChangesStay
	}
	var problems []string
	a.beginRepositoryActionMessage(trf("Added worktree at %s", options.Path), "",
		func(ctx context.Context, session repository.Session) error {
			worktrees := requireWorktreeSession(session)
			if err := worktrees.CreateWorktree(ctx, options); err != nil {
				return err
			}
			// Changes go first: they need a worktree with nothing in it.
			if changes != worktreeChangesStay {
				if err := worktrees.TransferChanges(ctx, options.Path, changes == worktreeChangesCopy); err != nil {
					problems = append(problems, safeError(err))
				}
			}
			if patterns := strings.Split(setup.Copy, "\n"); strings.TrimSpace(setup.Copy) != "" {
				result, err := worktrees.CopyIgnoredFiles(ctx, options.Path, patterns)
				if err != nil {
					problems = append(problems, safeError(err))
				}
				if len(result.Skipped) > 0 {
					problems = append(problems, trf("Not copied: %s", strings.Join(result.Skipped, ", ")))
				}
			}
			return nil
		}, func() {
			if len(problems) > 0 {
				a.notify("error", "The worktree was created, but not fully set up", strings.Join(problems, "\n"))
			}
			done()
		})
}

// openPreparedWorktree opens a new worktree and runs the repository's command
// in a terminal there. A shell on another SSH folder needs that folder's own
// tab, so for a remote repository a command opens one.
func (a *app) openPreparedWorktree(worktree repository.Worktree, command string, open bool) {
	command = strings.TrimSpace(command)
	if a.jjMode() {
		command = ""
	}
	switch {
	case command != "" && a.openTabRunning != nil && (open || a.location.IsRemote()):
		a.openTabRunning(a.worktreeOpenPath(worktree.Path), command)
	case open:
		a.openWorktree(worktree)
	case command != "" && !a.location.IsRemote():
		a.runInWorktreeTerminal(worktree.Path, command)
	}
}

// runInWorktreeTerminal opens a shell in dir and runs command in it, as typed.
func (a *app) runInWorktreeTerminal(dir, command string) {
	a.openTerminalIn(dir)
	a.sendTerminalLine(command)
}

func (a *app) sendTerminalLine(command string) {
	session := a.activeTerminal()
	if session == nil {
		return
	}
	if session.pane != nil {
		session.pane.Send([]byte(command + "\r"))
		return
	}
	session.pendingInput = command + "\r"
}

// runWhenReady runs command in this page's terminal once its repository is open.
func (a *app) runWhenReady(command string) {
	if a.state == stateReady {
		a.openTerminal()
		a.sendTerminalLine(command)
		return
	}
	a.runOnReady = command
}

// worktreeSetupFields are the New Worktree form's choices about what the new
// worktree starts with.
func (a *app) worktreeSetupFields(described func(label, hint string, control func())) {
	if a.jjMode() {
		return
	}
	ui.Show(live(func() bool { return !a.worktreeOrphan && !a.worktreeNoCheckout && len(a.snapshot.Files) > 0 }), func() {
		described("Uncommitted changes here", "Move takes them to the new worktree. Copy leaves them here too. If they do not apply there, they stay here.", func() {
			recordedInput(ui.Segmented(bind(&a.worktreeCarry), tr("Leave here"), tr("Move"), tr("Copy")).Element).
				Label(tr("Uncommitted changes here"))
		})
	})
	described("Copy ignored files", "Files Git ignores, such as .env, that the new worktree needs. One pattern per line; nothing is overwritten.", func() {
		textArea(bind(&a.worktreeCopy)).Lines(2, 4).Label(tr("Copy ignored files")).Style(s.MinHeight(0))
	})
	described("Run after creating", "A command for a terminal in the new worktree, such as npm install. Remembered for this repository.", func() {
		input := textInput(bind(&a.worktreeCommand)).Placeholder(tr("npm install"))
		recordedField(input.Element).Label(tr("Run after creating"))
	})
}

// worktreeBranchDeletion is the Remove Worktree dialog's offer to delete the
// branch with it.
type worktreeBranchDeletion struct {
	branch   string
	delete   bool
	checked  bool
	unmerged int
}

// offerBranchDeletion adds the offer to a removal of the worktree holding
// branch, and reads in the background what deleting it would lose.
func (a *app) offerBranchDeletion(request *confirmRequest, branch string) *worktreeBranchDeletion {
	offer := &worktreeBranchDeletion{branch: branch}
	if branch == "" || a.jjMode() {
		return offer
	}
	request.fields = func() {
		ui.Column().Style(s.Gap(2)).Children(func() {
			recordedInput(ui.Checkbox(bind(&offer.delete), trf("Also delete branch %s", offer.branch))).
				Disabled(liveBool(func() bool { return !offer.checked }))
			ui.Text(live(func() string {
				switch {
				case !offer.checked:
					return tr("Checking what the branch holds…")
				case offer.unmerged == 0:
					return tr("Its commits are already merged or pushed.")
				default:
					return trf("%d commits on it are neither merged here nor pushed; deleting the branch drops them.", offer.unmerged)
				}
			})).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.Padding(0, 0, 0, 24))
		})
	}
	session, generation, ctx := requireWorktreeSession(a.session), a.generation, a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		unmerged, err := session.BranchUnmergedCommits(ctx, branch)
		a.update(func() {
			if err == nil && generation == a.generation {
				offer.unmerged, offer.checked = unmerged, true
			}
		})
	}()
	return offer
}

// worktreeMergeBranch is the branch of another worktree that can be merged
// into the one checked out here.
func (a *app) worktreeMergeBranch(worktree repository.Worktree) (repository.Branch, bool) {
	if worktree.Current || worktree.Branch == "" || a.snapshot.Branch == "" || worktree.Branch == a.snapshot.Branch || !a.canMutateGitWorkspace() {
		return repository.Branch{}, false
	}
	for _, branch := range a.snapshot.Branches {
		if branch.Name == worktree.Branch {
			return branch, true
		}
	}
	return repository.Branch{}, false
}

// confirmMergeWorktree asks to merge a worktree's branch here, and says when
// the worktree holds work that the merge would leave behind.
func (a *app) confirmMergeWorktree(worktree repository.Worktree) {
	branch, ok := a.worktreeMergeBranch(worktree)
	if !ok || a.confirm != nil {
		return
	}
	a.confirmMergeBranch(branch)
	if a.confirm != nil && worktreeDirty(worktree) {
		a.confirm.badges = append(a.confirm.badges, confirmBadge{label: tr("Not included"), value: tr("Uncommitted changes in that worktree")})
	}
}
