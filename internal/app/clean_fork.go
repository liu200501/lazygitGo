package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// cleanForkFormState belongs to the Clean Fork form: an upstream URL is copied
// into a new local repository and a same-name GitHub repository with a single
// root commit, and the upstream source is recorded for later syncs.
type cleanForkFormState struct {
	open           bool
	upstreamURL    string
	destination    string
	destinationSet bool
	parent         string
	githubRepo     string
	githubRepoSet  bool
	private        bool
	busy           bool
	status         string
	problem        string
	generation     uint64
	cancel         context.CancelFunc
}

// cleanForkDefaultParent is where a clean fork's local folder starts: the
// folder chosen in Settings, or the user's home folder when that is empty.
func (a *app) cleanForkDefaultParent() string {
	if folder := strings.TrimSpace(a.settings.CleanForkParentFolder); folder != "" {
		return folder
	}
	home, _ := os.UserHomeDir()
	return home
}

func (a *app) openCleanForkForm() {
	if a.state != stateEmpty && a.state != stateError {
		return
	}
	a.cleanFork.generation++
	a.cleanFork.open = true
	a.cleanFork.upstreamURL = ""
	a.cleanFork.destination = ""
	a.cleanFork.destinationSet = false
	a.cleanFork.githubRepo = ""
	a.cleanFork.githubRepoSet = false
	a.cleanFork.private = true
	a.cleanFork.busy = false
	a.cleanFork.status = ""
	a.cleanFork.problem = ""
	a.cleanFork.parent = a.cleanForkDefaultParent()
}

func (a *app) closeCleanForkForm() {
	if a.cleanFork.busy && a.cleanFork.cancel != nil {
		a.cleanFork.cancel()
		a.cleanFork.cancel = nil
	}
	a.cleanFork.generation++
	a.cleanFork.open = false
	a.cleanFork.busy = false
	a.cleanFork.status = ""
	a.cleanFork.problem = ""
}

func (a *app) updateCleanForkDestination() {
	name, err := repository.CloneRepositoryName(a.cleanFork.upstreamURL)
	if err != nil {
		return
	}
	if !a.cleanFork.githubRepoSet {
		a.cleanFork.githubRepo = name
	}
	if a.cleanFork.destinationSet {
		return
	}
	parent := a.cleanFork.parent
	if parent == "" {
		parent = a.cleanForkDefaultParent()
		a.cleanFork.parent = parent
	}
	if parent == "" {
		a.cleanFork.destination = name
	} else {
		a.cleanFork.destination = filepath.Join(parent, name)
	}
}

func (a *app) validateCleanForkFields() bool {
	problem := ""
	url := strings.TrimSpace(a.cleanFork.upstreamURL)
	destination := strings.TrimSpace(a.cleanFork.destination)
	switch {
	case url == "":
		problem = tr("Official repository URL is required.")
	case repository.ValidateCloneURL(url) != nil:
		problem = repository.RedactSecrets(repository.ValidateCloneURL(url).Error())
	case destination == "":
		problem = tr("Destination folder is required.")
	case repository.ValidateCloneDestination(destination) != nil:
		problem = repository.RedactSecrets(repository.ValidateCloneDestination(destination).Error())
	case strings.TrimSpace(a.cleanFork.githubRepo) != "" && !validCleanForkGitHubRepo(a.cleanFork.githubRepo):
		problem = tr("GitHub repository must be a name or owner/name.")
	}
	a.cleanFork.problem = problem
	return problem == ""
}

func validCleanForkGitHubRepo(name string) bool {
	parts := strings.Split(strings.TrimSpace(name), "/")
	if len(parts) > 2 {
		return false
	}
	for _, part := range parts {
		if part == "" || strings.HasPrefix(part, "-") || strings.HasSuffix(part, ".") {
			return false
		}
		for _, r := range part {
			ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.'
			if !ok {
				return false
			}
		}
	}
	return true
}

func (a *app) beginCleanFork() {
	if !a.cleanFork.open || a.cleanFork.busy {
		return
	}
	if !a.validateCleanForkFields() {
		return
	}
	destination := strings.TrimSpace(a.cleanFork.destination)
	if absolute, err := filepath.Abs(destination); err == nil {
		destination = absolute
	}
	options := repository.CleanForkOptions{
		URL:         strings.TrimSpace(a.cleanFork.upstreamURL),
		Destination: destination,
		GitHubRepo:  strings.TrimSpace(a.cleanFork.githubRepo),
		Private:     a.cleanFork.private,
	}
	a.cleanFork.generation++
	generation := a.cleanFork.generation
	ctx, cancel := context.WithCancel(context.Background())
	a.cleanFork.cancel = cancel
	a.cleanFork.busy = true
	a.cleanFork.status = tr("Preparing the clean fork…")
	a.cleanFork.problem = ""
	go func() {
		defer a.recoverBackground()
		_, err := repository.CleanFork(ctx, options, func(stage string) {
			a.updateChanged(func() bool {
				if generation != a.cleanFork.generation || !a.cleanFork.busy {
					return false
				}
				a.cleanFork.status = tr(stage)
				return true
			})
		})
		a.updateChanged(func() bool {
			if generation != a.cleanFork.generation {
				return false
			}
			a.cleanFork.cancel = nil
			a.cleanFork.busy = false
			if err != nil {
				if errors.Is(err, repository.ErrCleanForkRepoExists) && !errors.Is(err, repository.ErrCleanForkPublish) {
					// The check ran before the local repository was made, so the
					// form stays open with the repository name ready to change.
					a.cleanFork.problem = trf("GitHub repository %s already exists. Change the GitHub repository name (for example owner/name) and try again.", options.GitHubRepo)
					return true
				}
				if errors.Is(err, repository.ErrCleanForkPublish) {
					// The local clean fork exists and is usable; open it and
					// keep the GitHub failure visible as a warning.
					a.cleanFork.open = false
					a.cleanFork.status = ""
					a.state = stateEmpty
					a.path = options.Destination
					a.beginOpen()
					if errors.Is(err, repository.ErrCleanForkRepoExists) {
						a.notify("warning", tr("GitHub repository already exists"),
							trf("The local clean fork was created, but the GitHub repository %s already exists; no remote was added and nothing was pushed.", options.GitHubRepo))
						return true
					}
					a.notify("warning", tr("Clean fork created locally, but publishing to GitHub failed"), repository.RedactSecrets(err.Error()))
					return true
				}
				a.cleanFork.problem = repository.RedactSecrets(err.Error())
				return true
			}
			a.cleanFork.open = false
			a.cleanFork.status = ""
			a.cleanFork.problem = ""
			a.state = stateEmpty
			a.path = options.Destination
			a.beginOpen()
			return true
		})
	}()
}

func (a *app) cleanForkModal() {
	modalOverlay(func() bool { return a.cleanFork.open }, func() {
		window := ui.Current()
		back := modalBackdrop()
		modalEnter(back)
		cancel := handler(a.closeCleanForkForm)
		back.OverlayShortcut(0, ui.KeyF1, handler(a.openKeybindings))
		back.OverlayShortcut(ui.Shift, ui.KeySlash, handler(func() {
			if !window.FocusTakesText() {
				a.openCurrentKeybindings()
			}
		}))
		back.OverlayShortcut(0, ui.KeyEscape, cancel)
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("Clean fork from an official repository")).Style(
				s.Width(640), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(94)), s.Padding(22), s.Gap(14),
				s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 4) }))
			panel.OnPressOutside(safeEvent0(cancel))
			panel.Children(a.cleanForkForm)
		})
	})
}

func (a *app) cleanForkForm() {
	muted := s.Of(smallText(1), s.TextColor(s.Palette.TextMuted))
	submit := handler(a.beginCleanFork)
	ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Box().Style(s.Width(34), s.Height(34), s.Radius(9), s.Align(s.Center), s.Justify(s.Center),
			s.Background(s.Palette.Accent.Alpha(0.14))).Children(func() {
			ui.Icon(downloadIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
		})
		ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
			ui.Text(tr("Clean fork from an official repository")).Style(s.FontSize(18), s.FontWeight(s.Bold))
			ui.Text(tr("Create a new local repository and a same-name GitHub repository with only the official code as one root commit: no official commits, branches or tags are kept. The official URL and commit are remembered so later Sync upstream code merges only new official code.")).Style(muted)
		})
		iconButton("Close clean fork form", "Escape", closeIcon, nil, a.closeCleanForkForm)
	})
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Gap(14), s.Width(s.Fill)).Children(func() {
			ui.Field(tr("Official repository URL")+" *", func() {
				input := ui.TextInput(bind(&a.cleanFork.upstreamURL)).
					Placeholder(tr("https://github.com/owner/repository.git"))
				input.OnChange(handler(func() {
					a.updateCleanForkDestination()
					a.cleanFork.problem = ""
				}))
				input.OnSubmit(safeEvent0(submit))
				recordedField(input.Element).Label(tr("Official repository URL")).AutoFocus().Style(s.Width(s.Fill))
			})
			ui.Field(tr("Local destination folder")+" *", func() {
				input := ui.TextInput(bind(&a.cleanFork.destination)).Placeholder(tr("Parent folder / repository name"))
				input.OnChange(handler(func() {
					a.cleanFork.destinationSet = true
					a.cleanFork.problem = ""
				}))
				input.OnSubmit(safeEvent0(submit))
				recordedField(input.Element).Label(tr("Local destination folder")).Style(s.Width(s.Fill))
			})
			ui.Field(tr("GitHub repository (defaults to the same name)"), func() {
				input := ui.TextInput(bind(&a.cleanFork.githubRepo)).Placeholder(tr("repository name or owner/repository"))
				input.OnChange(handler(func() {
					a.cleanFork.githubRepoSet = true
					a.cleanFork.problem = ""
				}))
				input.OnSubmit(safeEvent0(submit))
				recordedField(input.Element).Label(tr("GitHub repository (defaults to the same name)")).Style(s.Width(s.Fill))
			})
			ui.Checkbox(bind(&a.cleanFork.private), tr("Private GitHub repository"))
			ui.DynamicOn(live(func() string { return a.cleanFork.status }), func(status string) {
				if status == "" {
					return
				}
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Spinner().Label(tr("Working…"))
					ui.Text(status).Style(muted)
				})
			})
			ui.DynamicOn(live(func() string { return a.cleanFork.problem }), func(problem string) {
				if problem == "" {
					return
				}
				ui.Column().Style(s.Gap(5), s.Padding(10), s.Background(s.Palette.Danger.Alpha(0.1)),
					s.BorderWidth(1), s.BorderColor(s.Palette.Danger.Alpha(0.45)),
					themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
					ui.Text(tr("Clean fork failed")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Danger))
					ui.Text(problem).Style(smallText(1)).Selectable()
				})
			})
			ui.Text(tr("GitHub's own Fork button copies the full upstream history, so this creates a new standalone repository with gh instead. gh must be installed and logged in (gh auth login).")).Style(muted)
		})
	})
	ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
		cloneCancel(tr("Cancel"), "", "Esc", a.closeCleanForkForm)
		navPrimaryButton(tr("Create clean fork")).OnClick(safeEvent0(submit))
	})
}

// confirmSyncUpstream opens the sync dialog for the current repository when it
// records an upstream source. The preview runs the same merge in memory.
func (a *app) confirmSyncUpstream() {
	if a.actionBusy || a.session == nil || a.state != stateReady {
		return
	}
	dir := strings.TrimSpace(a.snapshot.Root)
	if dir == "" {
		return
	}
	if _, err := repository.ReadUpstreamInfo(dir); err != nil {
		a.notify("warning", tr("No upstream source configured"), repository.RedactSecrets(err.Error()))
		return
	}
	branch := a.snapshot.Branch
	request := confirmRequest{
		title:        "Sync upstream code",
		message:      trf("Merge the latest upstream code into %s?", branch),
		detail:       "Only the upstream code is brought in, as one ordinary commit on your own history. No upstream commit, branch or tag is kept.",
		confirmLabel: "Sync upstream code",
	}
	var preview repository.UpstreamPreview
	var failure error
	checked := false
	request.notice = func() confirmNotice {
		if !checked {
			return confirmNotice{title: tr("Checking for conflicts…"), busy: true}
		}
		if failure != nil {
			return confirmNotice{title: trf("Conflicts could not be checked: %s", safeError(failure)), warn: true}
		}
		if preview.UpToDate {
			return confirmNotice{title: tr("Already up to date with upstream.")}
		}
		if len(preview.Conflicts) == 0 {
			return confirmNotice{title: trf("No conflicts expected. Incoming upstream commits: %d", preview.Incoming)}
		}
		return confirmNotice{title: trf("Files that will conflict: %d", len(preview.Conflicts)), items: preview.Conflicts, warn: true}
	}
	request.run = func() { a.beginSyncUpstream(dir) }
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		found, err := repository.PreviewUpstream(ctx, dir)
		a.update(func() { preview, failure, checked = found, err, true })
	}()
	a.askConfirm(request)
}

func (a *app) beginSyncUpstream(dir string) {
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		result, err := repository.SyncUpstream(ctx, dir)
		a.update(func() {
			switch {
			case errors.Is(err, repository.ErrUpstreamConflicts):
				a.notify("warning", tr("Upstream sync has conflicts"),
					trf("%d file(s) conflicted. Resolve them, commit the result, then run Sync upstream code again to finish.", len(result.Conflicts)))
			case err != nil:
				a.notify("error", tr("Upstream sync failed"), repository.RedactSecrets(err.Error()))
			case result.Finalized:
				a.notify("success", tr("Upstream sync finished"), trf("Upstream base updated to %s.", shortFoldSHA(result.NewBase)))
			case result.UpToDate:
				a.notify("success", tr("Already up to date with upstream."), "")
			default:
				a.notify("success", tr("Upstream code synced"),
					trf("Committed as %s on your own history; upstream base updated to %s.", shortFoldSHA(result.Commit), shortFoldSHA(result.NewBase)))
			}
			a.beginRefresh()
		})
	}()
}

func shortFoldSHA(sha string) string {
	if len(sha) > 9 {
		return sha[:9]
	}
	return sha
}
