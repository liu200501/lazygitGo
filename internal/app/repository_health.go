package app

import (
	"context"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

const healthLabel = "Repository health check"

// healthUIState is the Repository health check dialog. The large files come
// after the rest, as looking through a long history takes a while.
type healthUIState struct {
	open   bool
	token  uint64
	cancel context.CancelFunc

	loading bool
	err     string
	report  *repository.RepositoryHealth

	filesLoading bool
	filesErr     string
	files        []repository.LargeFile
}

func (a *app) openHealth() {
	if a.session == nil {
		return
	}
	a.health.open = true
	a.runHealth()
}

func (a *app) closeHealth() {
	if a.health.cancel != nil {
		a.health.cancel()
	}
	a.health = healthUIState{token: a.health.token + 1}
}

func (a *app) runHealth() {
	session, ok := a.session.(repository.HealthSession)
	if a.health.cancel != nil {
		a.health.cancel()
	}
	token := a.health.token + 1
	a.health = healthUIState{open: true, token: token}
	if !ok {
		a.health.err = tr("This repository cannot be checked.")
		return
	}
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	a.health.cancel = cancel
	a.health.loading, a.health.filesLoading = true, true
	publish := func(change func(*healthUIState)) {
		a.updateChanged(func() bool {
			if token != a.health.token {
				return false
			}
			change(&a.health)
			return true
		})
	}
	go func() {
		defer a.recoverBackground()
		defer cancel()
		report, err := session.Health(ctx)
		publish(func(state *healthUIState) {
			state.loading = false
			if err != nil {
				state.err, state.filesLoading = safeError(err), false
				return
			}
			state.report = &report
		})
		if err != nil {
			return
		}
		files, err := session.LargeFiles(ctx)
		publish(func(state *healthUIState) {
			state.filesLoading, state.files = false, files
			if err != nil {
				state.filesErr = safeError(err)
			}
		})
	}()
}

// healthLevel is how much a line of the report asks for.
type healthLevel int

const (
	healthGood healthLevel = iota
	healthNote
	healthWarning
	healthUnknown
)

// healthLine is one line of the report, with the place that deals with it.
type healthLine struct {
	level         healthLevel
	title, detail string
	action        string
	run           func()
}

func (a *app) healthPage(section int) func() {
	if !a.sectionVisible(section) {
		return nil
	}
	return func() {
		a.closeHealth()
		a.setWorkspaceTab(section)
	}
}

func (a *app) healthPerformance() {
	a.closeHealth()
	a.openRepositoryPerformance()
}

// healthNames lists the first names, and how many more there are.
func healthNames(names []string) string {
	const shown = 5
	text := strings.Join(names[:min(len(names), shown)], ", ")
	if more := len(names) - shown; more > 0 {
		text += " " + trf("and %d more", more)
	}
	return text
}

func (a *app) healthLines(report *repository.RepositoryHealth) []healthLine {
	lines := make([]healthLine, 0, 6)
	add := func(check repository.HealthCheck, name string, line healthLine) {
		if slices.Contains(report.Failed, check) {
			line = healthLine{level: healthUnknown, title: tr(name), detail: tr("This could not be checked.")}
		}
		lines = append(lines, line)
	}

	space := report.Space
	line := healthLine{title: trf("The history takes %s", formatBytes(space.Total())),
		detail: trf("Objects: %d loose, %d packed. Packs: %d.", space.LooseObjects, space.PackedObjects, space.Packs)}
	if space.Untidy() {
		line.level = healthWarning
		line.detail += " " + tr("Packing them again saves space and makes Git faster. Background maintenance does it, or run git gc.")
		line.action, line.run = "Performance settings", a.healthPerformance
	}
	add(repository.HealthSpace, "Space", line)

	switch {
	case !report.Remotes:
		line = healthLine{level: healthNote, title: tr("There is no remote"), detail: tr("This folder may be the only copy of the history.")}
	case report.UnpushedCommits > 0:
		line = healthLine{level: healthNote, title: trf("Commits only on this computer: %d", report.UnpushedCommits),
			detail: healthNames(report.UnpushedBranches), action: "Show Branches", run: a.healthPage(sectionBranches)}
	default:
		line = healthLine{title: tr("Every commit of a local branch is on a remote")}
	}
	add(repository.HealthUnpushed, "Commits only on this computer", line)

	line = healthLine{title: tr("Every worktree still has its folder")}
	if n := len(report.MissingWorktrees); n > 0 {
		line = healthLine{level: healthWarning, title: trf("Worktrees whose folder is gone: %d", n),
			detail: healthNames(report.MissingWorktrees), action: "Show Worktrees", run: a.healthPage(sectionWorktrees)}
	}
	add(repository.HealthWorktrees, "Worktrees", line)

	line = healthLine{title: tr("No branch follows a deleted remote branch")}
	if n := len(report.GoneBranches); n > 0 {
		line = healthLine{level: healthNote, title: trf("Branches whose remote branch was deleted: %d", n),
			detail: healthNames(report.GoneBranches), action: "Show Branches", run: a.healthPage(sectionBranches)}
	}
	add(repository.HealthGoneBranches, "Branches", line)

	line = healthLine{title: tr("No stash is older than 90 days")}
	if report.OldStashes > 0 {
		line = healthLine{level: healthNote, title: trf("Stashes older than 90 days: %d", report.OldStashes),
			detail: trf("The oldest is from %s.", report.OldestStash.Format("2006-01-02")), action: "Show Stash", run: a.healthPage(sectionStash)}
	}
	add(repository.HealthStashes, "Stash", line)

	speed := report.Performance
	line = healthLine{title: tr("No setting is missing for speed"), detail: trf("Tracked files: %d", speed.TrackedFiles)}
	if speed.Large() && !speed.Optimized() {
		line.level, line.title = healthWarning, tr("Git can be faster in this repository")
		line.detail += ". " + tr("Settings for large repositories are off.")
		line.action, line.run = "Performance settings", a.healthPerformance
	}
	add(repository.HealthPerformance, "Speed", line)
	return lines
}

// healthFilesLine is the line above the large files.
func (a *app) healthFilesLine() healthLine {
	files := a.health.files
	switch {
	case a.health.filesErr != "":
		return healthLine{level: healthUnknown, title: tr("Large files"), detail: a.health.filesErr}
	case len(files) == 0:
		return healthLine{title: tr("No file in the history is over 5 MB")}
	}
	line := healthLine{level: healthNote, title: tr("Large files in the history"),
		detail: tr("Every full clone downloads them. Git LFS keeps new versions out of the history; versions already in it stay until the history is rewritten.")}
	if a.canMutateGitWorkspace() {
		line.action, line.run = "Manage Git LFS", func() {
			a.closeHealth()
			a.openLFS()
		}
	}
	return line
}

func (a *app) healthModal() {
	state := &a.health
	a.actionDialog(func() bool { return state.open }, 720, healthLabel, a.closeHealth, func(_, _ ui.Element) {
		dialogHeader(checkCircleIcon, tr(healthLabel), tr("What takes space, what is left behind and what exists only here. Nothing is changed."), a.closeHealth)
		ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(560), s.MinHeight(0), s.Shrink(1)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.DynamicOn(live(func() [2]bool { return [2]bool{state.loading, state.report != nil} }), func(now [2]bool) {
					switch {
					case now[0]:
						healthWaiting("Checking the repository…")
					case now[1] && state.report != nil:
						for _, line := range a.healthLines(state.report) {
							healthLineView(line)
						}
					default:
						stackSyncMessageView(state.err, true)
					}
				})
				ui.DynamicOn(live(func() [2]bool { return [2]bool{state.report != nil, state.filesLoading} }), func(now [2]bool) {
					switch {
					case !now[0]:
					case now[1]:
						healthWaiting("Looking for large files in the history…")
					default:
						healthLineView(a.healthFilesLine())
						for _, file := range state.files {
							healthFileView(file)
						}
					}
				})
			})
		})
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.NoShrink(true)).Children(func() {
			dialogSecondaryButton(tr("Check again")).
				Disabled(liveBool(func() bool { return state.loading || state.filesLoading })).OnClick(handler(a.runHealth))
		})
	})
}

func healthWaiting(text string) {
	ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Padding(12)).Children(func() {
		ui.Spinner().Label(tr(text))
		ui.Text(tr(text)).Style(s.TextColor(s.Palette.TextMuted))
	})
}

func healthLineView(line healthLine) {
	icon, color := checkCircleIcon, s.Palette.Success
	switch line.level {
	case healthNote:
		icon, color = infoIcon, s.Palette.Accent
	case healthWarning:
		icon, color = warningIcon, s.Palette.Warning
	case healthUnknown:
		icon, color = infoIcon, s.Palette.TextMuted
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Padding(10, 12), s.NoShrink(true),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
		ui.Icon(icon).Style(s.FontSize(16), s.NoShrink(true), s.TextColor(color))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Text(line.title)
			if line.detail != "" {
				ui.Text(line.detail).Style(s.TextColor(s.Palette.TextMuted), smallText(1)).Selectable()
			}
		})
		if line.run != nil {
			dialogSecondaryButton(tr(line.action)).Style(s.NoShrink(true)).OnClick(handler(line.run))
		}
	})
}

func healthFileView(file repository.LargeFile) {
	name, where := file.Path, "Only in older commits"
	switch {
	case file.Current:
		where = "In the current commit"
	case file.Path == "":
		name, where = file.Hash[:min(len(file.Hash), 10)], "On no branch or tag"
	}
	muted := s.TextColor(s.Palette.TextMuted)
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Padding(2, 12, 2, 40), s.NoShrink(true)).Children(func() {
		ui.Text(name).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"), smallText(1)).Tooltip(name).Selectable()
		ui.Text(tr(where)).Style(muted, smallText(1), s.NoShrink(true))
		ui.Text(formatBytes(file.Size)).Style(smallText(1), s.NoShrink(true))
	})
}
