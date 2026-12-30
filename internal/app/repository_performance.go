package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// performanceUIState is the Repository performance dialog. desired holds the
// checkboxes; report is the last read of the repository's real settings.
type performanceUIState struct {
	open     bool
	loading  bool
	applying bool
	report   *repository.RepositoryPerformance
	desired  repository.PerformanceSettings
	err      string
	token    uint64
	// suggested remembers the repositories already offered the settings in
	// this window, so reopening one does not repeat the notice.
	suggested map[string]bool
	// statusRead is how long the first snapshot, whose working-tree status is
	// the slow part in a big repository, took to read when this one was opened.
	statusRead time.Duration
}

// performanceSlowStatus is how long that first read must take before a repository
// is offered the settings: below it, the repository is not slow however many
// files it holds, and the notice would only be noise.
const performanceSlowStatus = 2 * time.Second

// performanceHintMuted says whether the user asked not to be reminded about
// this repository. Only its own recent entry is consulted.
func (a *app) performanceHintMuted(path string) bool {
	want := cleanRepoPath(path)
	for _, repo := range a.recentRepositories {
		if !repo.EditorOnly && cleanRecentPath(repo.Path) == want {
			return repo.PerformanceHintOff
		}
	}
	return false
}

// mutePerformanceHint stops the reminder for this repository alone and keeps
// the choice in its recent entry. A repository with no entry has nothing to keep.
func (a *app) mutePerformanceHint(path string) {
	want := cleanRepoPath(path)
	for i := range a.recentRepositories {
		if !a.recentRepositories[i].EditorOnly && cleanRecentPath(a.recentRepositories[i].Path) == want {
			a.recentRepositories[i].PerformanceHintOff = true
			a.historyRevision++
			_ = saveRecentRepositories(a.dataDir(), a.recentRepositories)
			return
		}
	}
}

func (s *performanceUIState) reset() {
	s.token++
	s.open = false
	s.loading = false
	s.applying = false
	s.report = nil
	s.err = ""
}

func (a *app) performanceSession() (repository.PerformanceSession, bool) {
	if a.session == nil {
		return nil, false
	}
	session, ok := a.session.(repository.PerformanceSession)
	return session, ok
}

func (a *app) openRepositoryPerformance() {
	if a.session == nil || a.performance.applying {
		return
	}
	a.performance.open = true
	a.performance.err = ""
	a.requestRepositoryPerformance(true)
}

func (a *app) closeRepositoryPerformance() {
	if a.performance.applying {
		return
	}
	a.performance.reset()
}

// requestRepositoryPerformance reads the settings in the background. With
// resetChoices the checkboxes start from the recommended state.
func (a *app) requestRepositoryPerformance(resetChoices bool) {
	session, ok := a.performanceSession()
	if !ok {
		a.performance.err = tr("This repository does not support performance settings.")
		return
	}
	generation := a.generation
	a.performance.token++
	token := a.performance.token
	a.performance.loading = true
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		report, err := session.Performance(ctx)
		a.updateChanged(func() bool {
			if generation != a.generation || token != a.performance.token {
				return false
			}
			a.performance.loading = false
			if err != nil {
				a.performance.err = safeError(err)
				return a.performance.open
			}
			a.performance.report = &report
			if resetChoices {
				a.performance.desired = report.Recommended()
			}
			return a.performance.open
		})
	}()
}

func (a *app) applyRepositoryPerformance() {
	report := a.performance.report
	if report == nil || a.performance.loading || a.performance.applying || a.performance.desired == report.Settings {
		return
	}
	session, ok := a.performanceSession()
	if !ok {
		return
	}
	desired := a.performance.desired
	generation := a.generation
	a.performance.token++
	token := a.performance.token
	a.performance.applying = true
	a.performance.err = ""
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		err := session.ApplyPerformance(ctx, desired)
		updated, readErr := session.Performance(ctx)
		a.updateChanged(func() bool {
			if generation != a.generation || token != a.performance.token {
				return false
			}
			a.performance.applying = false
			if readErr == nil {
				a.performance.report = &updated
				a.performance.desired = updated.Settings
			}
			if err != nil {
				a.performance.err = safeError(err)
				return true
			}
			if readErr != nil {
				a.performance.err = safeError(readErr)
				return true
			}
			a.notifyTranslated("success", "Repository performance", "Performance settings were updated.")
			a.performance.reset()
			return true
		})
	}()
}

// suggestRepositoryPerformance offers the settings once per repository and
// window, and only for a large repository that is missing some of them.
func (a *app) suggestRepositoryPerformance() {
	session, ok := a.performanceSession()
	if !ok || a.performance.suggested[a.path] {
		return
	}
	// Only a repository that really was slow to read is worth a notice, and only
	// while the user has not turned it off for this one.
	if a.performance.statusRead < performanceSlowStatus || a.performanceHintMuted(a.path) {
		return
	}
	if a.performance.suggested == nil {
		a.performance.suggested = map[string]bool{}
	}
	a.performance.suggested[a.path] = true
	generation := a.generation
	path := a.path
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		report, err := session.Performance(ctx)
		if err != nil || !report.Large() || report.Optimized() {
			return
		}
		a.updateChanged(func() bool {
			if generation != a.generation {
				return false
			}
			a.notifyToast(appToast{
				id:    "repository-performance",
				kind:  "info",
				title: "Large repository",
				description: trf("%d tracked files. Reading this repository's status was slow. Git's file system monitor, untracked cache and commit-graph can make status and history much faster.",
					report.TrackedFiles),
				action:   "Optimize",
				onAction: a.openRepositoryPerformance,
				moreActions: []appToastAction{{label: "Don't remind me for this repository", onAction: func() {
					a.mutePerformanceHint(path)
				}}},
				timeout: 12 * time.Second,
			})
			return true
		})
	}()
}

type performanceOption struct {
	label       string
	description string
	value       *bool
	current     bool
	available   bool
	unavailable string
}

func (a *app) repositoryPerformanceModal() {
	modalOverlay(func() bool { return a.performance.open }, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		cancel := handler(a.closeRepositoryPerformance)
		back.OverlayShortcut(0, ui.KeyEscape, cancel)
		applying := func() bool { return a.performance.applying }
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("Repository performance")).Style(
				s.Width(640), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Padding(20), s.Gap(12),
				s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) }))
			panel.OnPressOutside(safeEvent0(cancel))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Box().Style(s.Width(34), s.Height(34), cornerRadius(9), s.Align(s.Center), s.Justify(s.Center),
						s.Background(s.Palette.Accent.Alpha(0.14))).Children(func() {
						ui.Icon(lineChartIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
					})
					ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
						ui.Text(tr("Repository performance")).Style(s.FontWeight(s.Bold), s.FontSize(17))
						ui.Text(tr("Git settings that keep status, history and fetch fast in large repositories.")).
							Style(s.TextColor(s.Palette.TextMuted), smallText(1))
					})
					iconButton("Close repository performance", "Escape", closeIcon, applying, a.closeRepositoryPerformance)
				})
				a.repositoryPerformanceBody()
				ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
					dialogSecondaryButton(tr("Cancel")).Disabled(liveBool(applying)).OnClick(safeEvent0(cancel))
					ui.DynamicOn(applying, func(running bool) {
						label := tr("Apply")
						if running {
							label = tr("Applying")
						}
						navPrimaryButton(label).Disabled(liveBool(func() bool {
							report := a.performance.report
							return report == nil || a.performance.desired == report.Settings || a.performance.loading || applying()
						})).OnClick(handler(a.applyRepositoryPerformance))
					})
				})
			})
		})
	})
}

func (a *app) repositoryPerformanceBody() {
	type shape struct {
		read, loading bool
		err           string
		report        any
	}
	ui.DynamicOn(live(func() shape {
		now := shape{read: a.performance.report != nil, loading: a.performance.loading, err: a.performance.err}
		if report := a.performance.report; report != nil {
			now.loading, now.report = false, *report
		}
		return now
	}), func(now shape) {
		report := a.performance.report
		if report == nil {
			if now.loading {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Spinner().Label(tr("Reading performance settings"))
					ui.Text(tr("Reading performance settings…")).Style(s.TextColor(s.Palette.TextMuted))
				})
			}
			stackSyncMessageView(now.err, true)
			return
		}
		summary := trf("%d tracked files · Git %s", report.TrackedFiles, report.GitVersion)
		if report.Large() {
			summary += " · " + tr("large repository")
		}
		ui.Text(summary).Style(s.TextColor(s.Palette.TextMuted), smallText(1)).Selectable()
		options := []performanceOption{
			{
				label:       "File system monitor",
				description: "Git's built-in daemon (core.fsmonitor) tells status which files changed, instead of checking every file.",
				value:       &a.performance.desired.FSMonitor, current: report.Settings.FSMonitor,
				available:   report.FSMonitorSupported || report.Settings.FSMonitor,
				unavailable: "Not available: this Git has no built-in monitor (Linux, SSH workspaces or Git before 2.37).",
			},
			{
				label:       "Untracked cache",
				description: "Remembers folders without new files (core.untrackedCache), so status skips them.",
				value:       &a.performance.desired.UntrackedCache, current: report.Settings.UntrackedCache, available: true,
			},
			{
				label:       "Commit-graph",
				description: "Writes a commit-graph with changed-path filters and keeps it current on fetch. Speeds up the graph, file history and blame.",
				value:       &a.performance.desired.CommitGraph, current: report.Settings.CommitGraph, available: true,
			},
			{
				label:       "Background maintenance",
				description: "Registers this repository with git maintenance start: hourly prefetch and commit-graph, daily loose objects and packs. Uses your system scheduler.",
				value:       &a.performance.desired.Maintenance, current: report.Settings.Maintenance,
				available:   report.MaintenanceSupported || report.Settings.Maintenance,
				unavailable: "Not available for SSH workspaces.",
			},
		}
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
				for _, option := range options {
					performanceOptionView(option, func() bool { return a.performance.loading || a.performance.applying })
				}
			})
		})
		stackSyncMessageView(now.err, true)
	})
}

func performanceOptionView(option performanceOption, busy func() bool) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.Padding(10, 12), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			recordedInput(ui.Checkbox(bind(option.value), tr(option.label))).
				Disabled(liveBool(func() bool { return busy() || !option.available }))
			ui.Box().Style(s.Grow(1))
			status := tr("Off")
			if option.current {
				status = tr("On")
			}
			pillBadge(status)
		})
		description := option.description
		if !option.available {
			description = option.unavailable
		}
		ui.Text(tr(description)).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
	})
}
