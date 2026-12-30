package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/hooks"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// gitHooksState is where the open repository's Git hooks stand, as last read.
type gitHooksState struct {
	status repository.GitHooksStatus
	loaded bool
	busy   bool
	// loading is set while the status is being read, so a view that finds it
	// missing asks for it once.
	loading bool
	err     string
	// generation is the repository the state was read for.
	generation uint64
}

// gitHookBinary is the path of the app the Git hook files hand over to. A
// variable so tests can name a file of their own.
var gitHookBinary = func() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return exe, nil
}

// gitHooksSession is the open repository when its Git hooks can be managed: a
// local Git repository, not an SSH workspace, whose hook files would have to
// run on a computer that has no lazygitGo.
func (a *app) gitHooksSession() (repository.GitHookSession, bool) {
	if a.session == nil || a.jjMode() || a.location.IsRemote() {
		return nil, false
	}
	session, ok := a.session.(repository.GitHookSession)
	return session, ok
}

// refreshGitHooks reads where the repository's Git hooks stand, behind the
// window: the files are read, nothing is run.
func (a *app) refreshGitHooks() {
	session, ok := a.gitHooksSession()
	if !ok || a.hooksRun.git.busy || a.hooksRun.git.loading {
		return
	}
	a.hooksRun.git.loading = true
	binary, err := gitHookBinary()
	if err != nil {
		binary = ""
	}
	generation := a.generation
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		status, err := session.GitHooksStatus(ctx, binary)
		a.update(func() {
			a.hooksRun.git.loading = false
			if ctx.Err() != nil || generation != a.generation {
				return
			}
			st := &a.hooksRun.git
			st.generation, st.loaded, st.status, st.err = generation, true, status, ""
			if err != nil {
				st.err = safeError(err)
			}
		})
	}()
}

// gitFit is how one hook stands with the repository's Git hooks.
type gitFit int

const (
	// gitFitApp: no stage of the hook can run in Git.
	gitFitApp gitFit = iota
	// gitFitCan: it can, and is not there yet.
	gitFitCan
	// gitFitSome: it is in some of the Git hook files it needs, not all.
	gitFitSome
	// gitFitIn: it is in every Git hook file it needs.
	gitFitIn
)

// gitFitOf says how h stands, from the last status read.
func (a *app) gitFitOf(h hooks.Hook) gitFit {
	files := hooks.GitFilesOf(h)
	if len(files) == 0 {
		return gitFitApp
	}
	in := 0
	for _, f := range files {
		if a.hooksRun.git.status.Runs(f, h.ID) {
			in++
		}
	}
	switch {
	case in == 0:
		return gitFitCan
	case in < len(files):
		return gitFitSome
	}
	return gitFitIn
}

// gitProblem is why lazygitGo cannot write the files a hook needs, "" when it can.
func (a *app) gitProblem(h hooks.Hook) string {
	st := a.hooksRun.git.status
	switch {
	case !repository.ValidGitHookID(h.ID):
		return trf("The hook's id %q cannot be written into a Git hook. Give the hook another id in its JSON.", h.ID)
	case st.Blocked != "":
		return trf("Git is told to read hooks from %s, which another tool manages. lazygitGo does not write there.", st.Blocked)
	}
	for _, f := range hooks.GitFilesOf(h) {
		if slices.Contains(st.Foreign(), f) {
			return trf("%s already exists and was not written by lazygitGo. It was left as it is, and nothing was installed.", f)
		}
	}
	return ""
}

// gitHookButtonsOff say whether a hook's two buttons are out of reach.
func (a *app) gitCanInstall(h hooks.Hook) bool {
	trackUI()
	st := a.hooksRun.git
	_, ok := a.gitHooksSession()
	return ok && st.loaded && !st.busy && a.gitFitOf(h) != gitFitApp && a.gitFitOf(h) != gitFitIn
}

func (a *app) gitCanRemove(h hooks.Hook) bool {
	trackUI()
	st := a.hooksRun.git
	_, ok := a.gitHooksSession()
	return ok && st.loaded && !st.busy && (a.gitFitOf(h) == gitFitIn || a.gitFitOf(h) == gitFitSome)
}

// gitCaveats are the limits of a Git hook, said in every question that writes one.
func gitCaveats(dir string, files []string) string {
	return strings.Join([]string{
		trf("Writes %s in %s.", strings.Join(files, ", "), dir),
		tr("Commits and pushes made inside lazygitGo are judged by the app itself, so Git does not ask twice."),
		tr("Commits made while rebasing, merging or cherry-picking, and pushes of tags or deletions, are not checked."),
		tr("git commit --no-verify and git push --no-verify skip these hooks, as they skip any Git hook."),
		tr("Hooks that only ask need someone at a terminal to answer. Without one they stop the commit or push."),
		tr("If lazygitGo is moved or removed, the hook files do nothing until they are installed again."),
	}, "\n")
}

// confirmInstallHookInGit asks before putting one hook into Git.
func (a *app) confirmInstallHookInGit(h hooks.Hook) {
	if a.confirm != nil || !a.gitCanInstall(h) {
		return
	}
	if problem := a.gitProblem(h); problem != "" {
		a.notify("warning", "Git hooks", problem)
		return
	}
	files := hooks.GitFilesOf(h)
	cover := hooks.GitCoverageOf(h)
	var items []string
	for _, e := range cover.InGit {
		items = append(items, trf("Runs in Git at: %s", hookStageName(e)))
	}
	for _, e := range cover.AppOnly {
		items = append(items, trf("Only in lazygitGo: %s", hookStageName(e)))
	}
	found := confirmNotice{title: tr("What this does"), items: items, warn: true}
	name := tr(h.Name)
	a.askConfirm(confirmRequest{
		title:        "Install in Git",
		message:      trf("Install “%s” as a Git hook in this repository, so commits and pushes made with git on the command line, by a script or by an agent are checked too?", name),
		confirmLabel: "Install",
		detail:       gitCaveats(a.hooksRun.git.status.Dir, files),
		notice:       func() confirmNotice { return found },
		run: func() {
			a.applyGitHooks(func(plan repository.GitHookPlan) repository.GitHookPlan {
				for _, f := range files {
					if !slices.Contains(plan[f], h.ID) {
						plan[f] = append(plan[f], h.ID)
					}
				}
				return plan
			}, trf("“%s” now runs in Git too. Each file was run once and reached lazygitGo.", name))
		},
	})
}

// confirmRemoveHookFromGit asks before taking one hook out of Git.
func (a *app) confirmRemoveHookFromGit(h hooks.Hook) {
	if a.confirm != nil || !a.gitCanRemove(h) {
		return
	}
	name := tr(h.Name)
	a.askConfirm(confirmRequest{
		title:        "Remove from Git",
		message:      trf("Take “%s” out of this repository's Git hooks? Commits and pushes made on the command line are no longer checked by it. It keeps working inside lazygitGo.", name),
		confirmLabel: "Remove",
		destructive:  true,
		run: func() {
			a.applyGitHooks(removeFromPlan(h.ID), trf("“%s” was taken out of Git.", name))
		},
	})
}

func removeFromPlan(id string) func(repository.GitHookPlan) repository.GitHookPlan {
	return func(plan repository.GitHookPlan) repository.GitHookPlan {
		for f, ids := range plan {
			plan[f] = slices.DeleteFunc(slices.Clone(ids), func(x string) bool { return x == id })
		}
		return plan
	}
}

// confirmInstallAllInGit puts every hook that is on and can work in Git there.
func (a *app) confirmInstallAllInGit() {
	if a.confirm != nil || a.hooksRun.git.busy {
		return
	}
	if _, ok := a.gitHooksSession(); !ok {
		return
	}
	var chosen []hooks.Hook
	var names, appOnly []string
	for _, h := range a.hookList() {
		switch {
		case !h.Enabled:
		case len(hooks.GitFilesOf(h)) == 0:
			appOnly = append(appOnly, tr(h.Name))
		case a.gitProblem(h) != "":
			a.notify("warning", "Git hooks", a.gitProblem(h))
			return
		default:
			chosen = append(chosen, h)
			names = append(names, tr(h.Name))
		}
	}
	if len(chosen) == 0 {
		a.notify("warning", "Git hooks", tr("None of the hooks that are on can run in Git. They only work inside lazygitGo."))
		return
	}
	items := []string{trf("Run in Git too: %s", strings.Join(names, ", "))}
	if len(appOnly) > 0 {
		items = append(items, trf("Only in lazygitGo: %s", strings.Join(appOnly, ", ")))
	}
	found := confirmNotice{title: tr("What this does"), items: items, warn: true}
	a.askConfirm(confirmRequest{
		title:        "Run your hooks in Git too",
		message:      tr("Install the hooks that are on as Git hooks in this repository, so commits and pushes made with git on the command line, by a script or by an agent are checked as well?"),
		confirmLabel: "Install",
		detail:       gitCaveats(a.hooksRun.git.status.Dir, repository.GitHookNames),
		notice:       func() confirmNotice { return found },
		run: func() {
			a.applyGitHooks(func(plan repository.GitHookPlan) repository.GitHookPlan {
				for _, h := range chosen {
					for _, f := range hooks.GitFilesOf(h) {
						if !slices.Contains(plan[f], h.ID) {
							plan[f] = append(plan[f], h.ID)
						}
					}
				}
				return plan
			}, tr("Your hooks now run in Git too. Each file was run once and reached lazygitGo."))
		},
	})
}

// confirmRemoveAllFromGit takes every file lazygitGo wrote out of the repository.
func (a *app) confirmRemoveAllFromGit() {
	if _, ok := a.gitHooksSession(); !ok || a.confirm != nil || a.hooksRun.git.busy {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Remove Git hooks",
		message:      tr("Remove lazygitGo's Git hooks from this repository? Commits and pushes made on the command line are no longer checked. Files that someone else wrote are not touched."),
		confirmLabel: "Remove",
		destructive:  true,
		run: func() {
			a.applyGitHooks(func(repository.GitHookPlan) repository.GitHookPlan { return repository.GitHookPlan{} },
				tr("lazygitGo's Git hooks were removed."))
		},
	})
}

// updateGitHooks writes the files again for the app that is running, when they
// still point at another one.
func (a *app) updateGitHooks() {
	a.applyGitHooks(func(plan repository.GitHookPlan) repository.GitHookPlan { return plan },
		tr("The Git hook files now point at this lazygitGo."))
}

// applyGitHooks changes which hooks the files run, then runs each file once the
// way Git would. If a file does not reach the app, the files go back to what
// they were: a hook that cannot take effect is worse than none, because it
// looks like protection.
func (a *app) applyGitHooks(change func(repository.GitHookPlan) repository.GitHookPlan, done string) {
	session, ok := a.gitHooksSession()
	if !ok || a.hooksRun.git.busy {
		return
	}
	binary, err := gitHookBinary()
	if err != nil {
		a.notifyError(err)
		return
	}
	before := a.hooksRun.git.status.Plan()
	after := change(a.hooksRun.git.status.Plan())
	a.hooksRun.git.busy = true
	generation := a.generation
	ctx := context.WithoutCancel(a.repositoryWork.Context())
	go func() {
		defer a.recoverBackground()
		err := session.SetGitHooks(ctx, binary, after)
		rolledBack := false
		if err == nil {
			if verr := session.VerifyGitHooks(ctx); verr != nil {
				_ = session.SetGitHooks(ctx, binary, before)
				err, rolledBack = verr, true
			}
		}
		status, _ := session.GitHooksStatus(ctx, binary)
		a.update(func() {
			a.hooksRun.git.busy = false
			if generation != a.generation {
				return
			}
			a.hooksRun.git.status, a.hooksRun.git.loaded, a.hooksRun.git.err = status, true, ""
			switch {
			case err == nil:
				a.notify("", "Git hooks", done)
			case rolledBack:
				a.notify("error", "Git hooks", trf("The hook files did not work, so they were put back as they were: %s", safeError(err)))
			default:
				a.notify("error", "Git hooks", trf("The hooks were not changed: %s", safeError(err)))
			}
		})
	}()
}

// syncGitHookRuns brings the runs Git hooks made, outside the app, into the
// hook history.
func (a *app) syncGitHookRuns() {
	runs := readGitHookRuns(a.dataDir())
	kept := a.hooksRun.log[:0:0]
	for _, e := range a.hooksRun.log {
		if !strings.HasPrefix(e.source, "Git ") {
			kept = append(kept, e)
		}
	}
	for _, r := range runs {
		kept = append(kept, &hookLogEntry{when: r.When, branch: r.Branch, hooks: r.Hooks, outcome: r.Outcome, source: r.Source, lines: r.Lines})
	}
	sortHookLog(kept)
	if len(kept) > hookLogLimit {
		kept = kept[:hookLogLimit]
	}
	a.hooksRun.log = kept
}

func sortHookLog(list []*hookLogEntry) {
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && list[j].when.After(list[j-1].when); j-- {
			list[j], list[j-1] = list[j-1], list[j]
		}
	}
}

// gitHooksPanel says how many hooks are in this repository's Git hooks, and
// nothing about the rest of what is there: that is not lazygitGo's to report.
func (a *app) gitHooksPanel() {
	muted := s.TextColor(s.Palette.TextMuted)
	ui.DynamicOn(live(func() string {
		st := a.hooksRun.git
		return fmt.Sprintf("%v|%v|%s|%v|%s", st.loaded, st.busy, st.err, st.status.Files, st.status.Blocked)
	}), func(string) {
		_, available := a.gitHooksSession()
		// The status is read when the panel first shows it, and again for
		// another repository: the page can be reached in more than one way.
		if available && (!a.hooksRun.git.loaded || a.hooksRun.git.generation != a.generation) {
			a.hooksRun.git.loaded = false
			a.refreshGitHooks()
		}
		st := a.hooksRun.git
		ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(12, 14), settingsCard(0.4, 4)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text(tr("Git hooks")).Style(s.FontWeight(s.Bold))
				state, color := gitHooksStateName(available, st)
				hookChip(state, color)
				ui.Spacer()
				if available && st.loaded && st.status.Stale() && !st.busy {
					iconTextButton("Update", "The Git hook files point at another copy of lazygitGo. Write them again for this one.", updateIcon, true, a.updateGitHooks)
				}
			})
			switch {
			case !available:
				ui.Text(tr("Git hooks are written into a local Git repository. Open one to put hooks in Git.")).Style(muted, smallText(1))
			case st.err != "":
				ui.Text(st.err).Style(s.TextColor(s.Palette.Danger), smallText(1))
			case st.loaded && st.status.Blocked != "":
				ui.Text(trf("Git is told to read hooks from %s, which another tool manages. lazygitGo does not write there.", st.status.Blocked)).
					Style(s.TextColor(s.Palette.Warning), smallText(1))
			case st.loaded && st.status.Stale():
				ui.Text(tr("The Git hook files point at another copy of lazygitGo, so they may do nothing.")).Style(s.TextColor(s.Palette.Warning), smallText(1))
			}
		})
	})
}

func gitHooksStateName(available bool, st gitHooksState) (string, s.Color) {
	switch {
	case !available:
		return tr("Not available"), s.Palette.TextMuted
	case !st.loaded || st.busy:
		return tr("Working…"), s.Palette.TextMuted
	case st.status.Stale():
		return tr("Needs an update"), s.Palette.Warning
	case st.status.Count() == 0:
		return tr("None in Git"), s.Palette.TextMuted
	}
	return trf("%d in Git", st.status.Count()), s.Palette.Success
}

// hookGitChip says in a hook's row where it stands with Git.
func (a *app) hookGitChip(h hooks.Hook) {
	chip := func(text string, color s.Color, tip string) {
		ui.Text(text).Style(smallText(2), s.TextColor(color), s.SingleLine(true), s.Padding(0, 7), cornerRadius(999),
			s.Background(color.Alpha(0.14)), s.NoShrink(true)).Tooltip(tip)
	}
	ui.DynamicOn(live(func() string { return fmt.Sprintf("%d|%v", a.gitFitOf(h), a.hooksRun.git.loaded) }), func(string) {
		switch a.gitFitOf(h) {
		case gitFitIn:
			chip(tr("In Git"), s.Palette.Success, tr("This hook runs in this repository's Git hooks too, so the command line and agents are checked."))
		case gitFitSome:
			chip(tr("Some in Git"), s.Palette.Warning, tr("This hook is in some of the Git hook files it needs, not all. Install it in Git again to finish."))
		case gitFitCan:
			chip(tr("Can work in Git"), s.Palette.Accent, tr("Not in Git yet. It only checks what is done in lazygitGo until you install it in Git."))
		default:
			chip(tr("App only"), s.Palette.TextMuted, tr("Only works inside lazygitGo: Git has no hook for deleting a branch."))
		}
	})
}
