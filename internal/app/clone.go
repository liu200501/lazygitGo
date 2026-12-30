package app

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/egoist/mygo"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// repositoryCloner is deliberately optional. Existing opener fakes implement
// only repositoryOpener and continue to work; a real Opener also clones.
type repositoryCloner interface {
	Clone(context.Context, repository.CloneOptions, func(repository.CloneProgress)) error
}

// chooseCloneParent is the native directory chooser. Tests answer it without
// opening a desktop dialog.
var chooseCloneParent = func(options mygo.OpenDialogOptions) ([]string, error) {
	return mygo.Dialog.Open(options)
}

func cloneErrorMessage(err error) string {
	if err == nil {
		return ""
	}
	var failed *repository.CloneError
	if errors.As(err, &failed) && failed.Output != "" {
		return repository.RedactSecrets(failed.Output)
	}
	return tr(repository.RedactSecrets(err.Error()))
}

func (a *app) resetCloneValidation() {
	a.cloneValidationShown = false
	a.cloneURLError = ""
	a.cloneBranchError = ""
	a.cloneDestinationError = ""
	a.cloneDepthError = ""
	a.cloneSparseError = ""
}

// cloneModeLabels are the clone form's mode choices, in CloneMode order.
var cloneModeLabels = []string{
	"Full clone",
	"Blobless: full history, files on demand",
	"Treeless: commits only, fastest",
	"Shallow: recent commits only",
}

var cloneModeHints = []string{
	"Downloads every commit and file. Best for small and medium repositories.",
	"Recommended for large repositories. History, blame and log stay complete; file contents download when Git first needs them.",
	"For builds and one-off checkouts. Browsing old history downloads trees on demand and can be slow.",
	"Downloads only the newest commits. Older history, blame and merge bases are unavailable until you fetch more.",
}

func cloneModeOptions() []string {
	options := make([]string, len(cloneModeLabels))
	for index, label := range cloneModeLabels {
		options[index] = tr(label)
	}
	return options
}

// cloneMode maps the translated choice back to the repository mode. An
// unknown label, for example after a language change, is a full clone.
func (a *app) cloneMode() repository.CloneMode {
	for index, label := range cloneModeLabels {
		if a.cloneModeChoice == tr(label) {
			return repository.CloneMode(index)
		}
	}
	return repository.CloneFull
}

func (a *app) validateCloneDepthField() (int, bool) {
	a.cloneDepthError = ""
	if a.cloneMode() != repository.CloneShallow {
		return 0, true
	}
	raw := strings.TrimSpace(a.cloneDepth)
	if raw == "" {
		return 1, true
	}
	depth, err := strconv.Atoi(raw)
	if err != nil || depth <= 0 || depth > 1<<20 {
		a.cloneDepthError = tr("Enter a positive number of commits.")
		return 0, false
	}
	return depth, true
}

func (a *app) validateCloneSparseField() ([]string, bool) {
	paths, err := repository.ParseSparsePaths(a.cloneSparse)
	a.cloneSparseError = cloneErrorMessage(err)
	return paths, err == nil
}

func (a *app) validateCloneURLField() {
	if strings.TrimSpace(a.cloneURL) == "" {
		a.cloneURLError = tr("Remote repository URL is required.")
		return
	}
	a.cloneURLError = cloneErrorMessage(repository.ValidateCloneURL(a.cloneURL))
}

func (a *app) validateCloneDestinationField() {
	if strings.TrimSpace(a.cloneDestination) == "" {
		a.cloneDestinationError = tr("Destination folder is required.")
		return
	}
	a.cloneDestinationError = cloneErrorMessage(repository.ValidateCloneDestination(a.cloneDestination))
}

func (a *app) validateCloneBranchField() {
	a.cloneBranchError = cloneErrorMessage(repository.ValidateCloneBranch(a.cloneBranch))
}

func (a *app) validateCloneFields() bool {
	a.cloneValidationShown = true
	a.validateCloneURLField()
	a.validateCloneDestinationField()
	a.validateCloneBranchField()
	_, depthOK := a.validateCloneDepthField()
	_, sparseOK := a.validateCloneSparseField()
	return a.cloneURLError == "" && a.cloneDestinationError == "" && a.cloneBranchError == "" && depthOK && sparseOK
}

func (a *app) cloneFieldChanged() {
	a.cloneError = ""
	if a.cloneValidationShown {
		a.validateCloneFields()
	}
}

func (a *app) openCloneForm() {
	if a.state != stateEmpty && a.state != stateError {
		return
	}
	if a.gitReady.read && !a.gitReady.usable() {
		// There is nothing to clone with.
		a.openGitReady(gitReadyGit)
		return
	}
	a.cloneGeneration++
	a.cloneOpen = true
	a.cloneURL = ""
	a.cloneBranch = ""
	a.cloneDestination = ""
	a.cloneDestinationManual = false
	a.cloneModeChoice = tr(cloneModeLabels[repository.CloneFull])
	a.cloneDepth = "" // empty reads as 1; the field shows that as its hint
	a.cloneSingleBranch = false
	a.cloneSparse = ""
	a.resetCloneValidation()
	a.cloneError = ""
	a.cloneProgress = repository.CloneProgress{}
	a.offerInitPath = ""
	a.errMessage = ""
	if a.cloneParent == "" {
		a.cloneParent, _ = os.UserHomeDir()
	}
}

// openCloneFormFor opens the form with the address filled in, and says whether
// it did. Only the user starts the clone.
func (a *app) openCloneFormFor(address string) bool {
	a.openCloneForm()
	if !a.cloneOpen {
		return false
	}
	a.cloneURL = address
	a.validateCloneURLField()
	a.updateCloneDestination()
	return true
}

func (a *app) closeCloneForm() {
	a.closeClonePicker()
	a.cloneGeneration++
	a.cloneOpen = false
	a.resetCloneValidation()
	a.cloneError = ""
	a.cloneProgress = repository.CloneProgress{}
}

func (a *app) cancelCloneOperation() {
	if a.state != stateCloning {
		return
	}
	if a.cancelClone != nil {
		a.cancelClone()
		a.cancelClone = nil
	}
	a.cloneGeneration++
	a.state = stateEmpty
	a.cloneOpen = false
	a.resetCloneValidation()
	a.cloneError = ""
	a.cloneProgress = repository.CloneProgress{}
}

func (a *app) updateCloneDestination() {
	if a.cloneDestinationManual {
		return
	}
	name, err := repository.CloneRepositoryName(a.cloneURL)
	if err != nil {
		return
	}
	parent := a.cloneParent
	if parent == "" && a.cloneDestination != "" {
		parent = filepath.Dir(a.cloneDestination)
	}
	if parent == "" {
		a.cloneDestination = name
	} else {
		a.cloneDestination = filepath.Join(parent, name)
	}
}

// browseCloneParent chooses only the parent. The repository name remains
// derived from the remote unless the user edits the full destination field.
func (a *app) browseCloneParent() {
	if !a.cloneOpen || a.state != stateEmpty && a.state != stateError {
		return
	}
	a.cloneGeneration++
	generation := a.cloneGeneration
	repositoryGeneration := a.generation
	parentWindow := a.window
	defaultPath := a.cloneParent
	if a.cloneDestination != "" {
		defaultPath = filepath.Dir(a.cloneDestination)
	}
	remote := a.cloneURL
	go func() {
		defer a.recoverBackground()
		paths, err := chooseCloneParent(mygo.OpenDialogOptions{
			Parent:            parentWindow,
			Title:             tr("Choose clone parent folder"),
			DefaultPath:       defaultPath,
			ButtonLabel:       tr("Choose folder"),
			Directory:         true,
			CreateDirectories: true,
		})
		a.updateChanged(func() bool {
			if generation != a.cloneGeneration || repositoryGeneration != a.generation ||
				!a.cloneOpen || a.state == stateCloning {
				return false
			}
			if err != nil {
				a.cloneError, a.cloneProblem = cloneErrorMessage(err), cloneProblem{}
				return true
			}
			if len(paths) == 0 {
				return false
			}
			// Without a URL yet, the name joins the folder once one is typed.
			name, nameErr := repository.CloneRepositoryName(remote)
			if nameErr != nil {
				name = ""
			}
			a.cloneParent = paths[0]
			a.cloneDestinationManual = false
			a.cloneDestination = filepath.Join(paths[0], name)
			a.cloneFieldChanged()
			return true
		})
	}()
}

func (a *app) beginClone() {
	if !a.cloneOpen || a.state == stateCloning {
		return
	}
	a.cloneError, a.cloneProblem = "", cloneProblem{}
	if !a.validateCloneFields() {
		return
	}
	depth, _ := a.validateCloneDepthField()
	sparse, _ := a.validateCloneSparseField()
	options, err := repository.NormalizeCloneOptions(repository.CloneOptions{
		URL: a.cloneURL, Destination: a.cloneDestination, Branch: a.cloneBranch,
		Mode: a.cloneMode(), Depth: depth, SingleBranch: a.cloneSingleBranch, SparsePaths: sparse,
		ColocateJJ: a.cloneJJ && !a.settings.DisableJJ,
	})
	if err != nil {
		a.cloneError = cloneErrorMessage(err)
		return
	}
	cloner, ok := a.opener.(repositoryCloner)
	if !ok {
		a.cloneError = tr("Cloning is unavailable in this window.")
		return
	}

	a.cloneGeneration++
	generation := a.cloneGeneration
	repositoryGeneration := a.generation
	ctx, cancel := context.WithCancel(context.Background())
	a.cancelClone = cancel
	a.cloneOpen = false
	a.cloneError = ""
	a.cloneProgress = repository.CloneProgress{}
	a.cloneOutput, a.cloneElapsed = nil, elapsedText(0)
	a.state = stateCloning
	work := a.beginWork(workClone, finishedOperation{kind: noticeClone, path: options.Destination, message: tr("Clone finished"), failure: tr("Clone failed")})
	go a.countCloneTime(ctx, generation)
	go func() {
		defer a.recoverBackground()
		defer a.abandonWork(work)
		defer cancel()
		_, statErr := os.Lstat(options.Destination)
		created := errors.Is(statErr, os.ErrNotExist)
		err := cloner.Clone(ctx, options, func(progress repository.CloneProgress) {
			a.updateChanged(func() bool {
				if generation != a.cloneGeneration || repositoryGeneration != a.generation || a.state != stateCloning {
					return false
				}
				progress.Detail = repository.RedactSecrets(progress.Detail)
				if a.cloneProgress == progress {
					return false
				}
				a.addCloneOutput(progress)
				if progress.Phase == "" {
					return true
				}
				a.cloneProgress = progress
				work.progress(gitProgress(progress.Phase, progress.Percent, progress.Known))
				return true
			})
		})
		var left os.FileInfo
		if err != nil && created && ctx.Err() != nil {
			// Git was stopped at once and could not tidy up after itself.
			left, _ = os.Lstat(options.Destination)
		}
		work.land()
		a.updateChanged(func() bool {
			// However it ended, unless it says so below.
			defer work.cancel()
			if left != nil {
				a.notifyUnfinishedClone(options.Destination, left)
				return true
			}
			if generation != a.cloneGeneration || repositoryGeneration != a.generation || a.state != stateCloning {
				return false
			}
			a.cancelClone = nil
			// Without its sparse checkout or jj, the clone is there all the same.
			if errors.Is(err, repository.ErrCloneSparseCheckout) || errors.Is(err, repository.ErrCloneJJ) || errors.Is(err, repository.ErrCloneCheckout) {
				work.finish(nil)
			} else {
				work.finish(err)
			}
			if err != nil && errors.Is(err, repository.ErrCloneSparseCheckout) {
				// The repository exists; open it and keep the reason visible
				// rather than offering a retry that would hit a non-empty folder.
				a.state = stateEmpty
				a.path = options.Destination
				a.beginOpen()
				a.noticeOnReady = func() {
					a.notify("warning", "Sparse checkout was not applied", repository.RedactSecrets(err.Error()))
				}
				return true
			}
			if err != nil && errors.Is(err, repository.ErrCloneCheckout) {
				a.state = stateEmpty
				a.path = options.Destination
				a.beginOpen()
				a.noticeOnReady = func() { a.notifyCloneWithoutFiles(err) }
				return true
			}
			if err != nil && errors.Is(err, repository.ErrCloneJJ) {
				a.state = stateEmpty
				a.path = options.Destination
				a.beginOpen()
				a.noticeOnReady = func() {
					a.notify("warning", "jj was not set up", repository.RedactSecrets(err.Error()))
				}
				return true
			}
			if err != nil {
				a.state = stateEmpty
				a.cloneOpen = true
				a.cloneError, a.cloneProblem = cloneErrorMessage(err), cloneProblemOf(err)
				return true
			}
			// A clone only produces the path. The ordinary opener remains the
			// single owner of snapshots, recents, tabs and progressive loading.
			a.state = stateEmpty
			a.path = options.Destination
			a.beginOpen()
			return true
		})
	}()
}

// countCloneTime renews the time the clone has taken until it ends.
func (a *app) countCloneTime(ctx context.Context, generation uint64) {
	defer a.recoverBackground()
	started := time.Now()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.updateChanged(func() bool {
				if generation != a.cloneGeneration || a.state != stateCloning {
					return false
				}
				a.cloneElapsed = elapsedText(time.Since(started))
				return true
			})
		}
	}
}

// cloneOutputLines is how many lines of Git's output a clone keeps.
const cloneOutputLines = 200

// addCloneOutput adds a line, or renews the line of a phase that goes on, as a
// terminal does.
func (a *app) addCloneOutput(line repository.CloneProgress) {
	if line.Phase != "" {
		for i := range a.cloneOutput {
			if a.cloneOutput[i].Phase == line.Phase {
				a.cloneOutput[i] = line
				return
			}
		}
	}
	a.cloneOutput = append(a.cloneOutput, line)
	if extra := len(a.cloneOutput) - cloneOutputLines; extra > 0 {
		a.cloneOutput = slices.Delete(a.cloneOutput, 0, extra)
	}
}

// moveToTrash is a seam so a test can observe it.
var moveToTrash = func(path string) error { return mygo.Shell.TrashItem(path) }

// notifyUnfinishedClone tells of the folder a cancelled clone made and left,
// which a new clone there would stumble over. Removing it is the user's choice.
func (a *app) notifyUnfinishedClone(path string, left os.FileInfo) {
	a.notifyToast(appToast{
		kind:        "info",
		title:       "Clone cancelled",
		description: trf("An unfinished folder is left at %s. Remove it before you clone there again.", path),
		action:      "Move to Trash",
		onAction:    func() { a.trashUnfinishedClone(path, left) },
		moreActions: []appToastAction{{label: "Show in folder", onAction: func() { revealSavedFile(path) }}},
		timeout:     30 * time.Second,
		keepTimeout: true,
	})
}

func (a *app) trashUnfinishedClone(path string, left os.FileInfo) {
	go func() {
		defer a.recoverBackground()
		// Something else may be there by now, such as a clone that finished.
		now, err := os.Lstat(path)
		same := err == nil && os.SameFile(left, now) && left.ModTime().Equal(now.ModTime())
		if same {
			err = moveToTrash(path)
		}
		a.update(func() {
			switch {
			case errors.Is(err, os.ErrNotExist):
				a.notify("info", "The unfinished folder is already gone", path)
			case err != nil:
				a.notify("error", "Could not move the folder to the trash", err.Error())
			case !same:
				a.notifyTranslated("warning", "The folder was not moved to the trash", "It has changed since the clone was cancelled. Check it and remove it yourself.")
			default:
				a.notify("success", "Moved the unfinished folder to the trash", path)
			}
		})
	}()
}

// cloneModal is the editable preflight form. During the operation the Home
// page switches to cloneProgressView, whose Cancel controls real cancellation.
func (a *app) cloneModal() {
	modalOverlay(func() bool { return a.cloneOpen && a.state != stateCloning }, func() {
		window := ui.Current()
		back := modalBackdrop()
		modalEnter(back)
		cancel := handler(a.closeCloneForm)
		back.OverlayShortcut(0, ui.KeyF1, handler(a.openKeybindings))
		back.OverlayShortcut(ui.Shift, ui.KeySlash, handler(func() {
			if !window.FocusTakesText() {
				a.openCurrentKeybindings()
			}
		}))
		back.OverlayShortcut(0, ui.KeyEscape, cancel)
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("Clone remote repository")).Style(
				s.Width(620), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(94)), s.Padding(22), s.Gap(14),
				s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) }))
			panel.OnPressOutside(safeEvent0(handler(func() {
				// A press in a dialog on top is that dialog's.
				if !a.clonePicker.open && !a.gitReady.open {
					a.closeCloneForm()
				}
			})))
			panel.Children(a.cloneForm)
		})
	})
}

func (a *app) cloneForm() {
	muted := s.Of(smallText(1), s.TextColor(s.Palette.TextMuted))
	submit := handler(a.beginClone)
	ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Box().Style(s.Width(34), s.Height(34), cornerRadius(9), s.Align(s.Center), s.Justify(s.Center),
			s.Background(s.Palette.Accent.Alpha(0.14))).Children(func() {
			ui.Icon(downloadIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
		})
		ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
			ui.Text(tr("Clone remote repository")).Style(s.FontSize(18), s.FontWeight(s.Bold))
			ui.Text(tr("Copy an HTTPS or SSH repository, then open it in lazygitGo.")).Style(muted)
		})
		iconButton("Close clone form", "Escape", closeIcon, nil, a.closeCloneForm)
	})
	// The fields scroll so the actions stay reachable in short windows.
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Gap(14), s.Width(s.Fill)).Children(func() {
			ui.Text(tr("Use HTTPS, SSH, or scp-like syntax. URLs containing credentials or tokens are rejected; Git uses your credential helper or SSH agent.")).
				Style(muted)
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				iconTextButton("Choose from your account…", "List the repositories of your GitHub, GitLab or Gitea account", identityIcon, false, a.openClonePicker).
					Style(s.BorderWidth(1), s.BorderColor(s.Palette.Border))
			})
			ui.Field(tr("Remote repository URL")+" *", func() {
				input := textInput(bind(&a.cloneURL)).
					Placeholder(tr("https://example.com/owner/repository.git or git@example.com:owner/repository.git"))
				input.OnChange(handler(func() {
					a.updateCloneDestination()
					a.cloneFieldChanged()
				}))
				input.OnSubmit(safeEvent0(submit))
				recordedField(input.Element).Label(tr("Remote repository URL")).AutoFocus().Style(s.Width(s.Fill))
			}).Error(live(func() string { return a.cloneURLError }))
			ui.Field(tr("Branch (optional)"), func() {
				input := textInput(bind(&a.cloneBranch)).Placeholder(tr("Default branch"))
				input.OnChange(handler(a.cloneFieldChanged))
				input.OnSubmit(safeEvent0(submit))
				recordedField(input.Element).Label(tr("Branch (optional)")).Style(s.Width(s.Fill))
			}).Error(live(func() string { return a.cloneBranchError }))
			a.cloneSpeedOptions()
			ui.Field(tr("Destination folder")+" *", func() {
				// The button stands in the field, whose text ends before it.
				ui.Column().Style(s.Width(s.Fill)).Children(func() {
					input := textInput(bind(&a.cloneDestination)).Placeholder(tr("Parent folder / repository name"))
					input.OnChange(handler(func() {
						a.cloneDestinationManual = true
						a.cloneFieldChanged()
					}))
					input.OnSubmit(safeEvent0(submit))
					recordedField(input.Element).Label(tr("Destination folder")).Style(s.Width(s.Fill), s.PaddingRight(36))
					ui.Row().Style(s.Position(s.Absolute), s.Right(3), s.Top(0), s.Bottom(0), s.Align(s.Center)).Children(func() {
						iconButton("Choose parent folder", "Choose a parent folder; the repository name comes from the remote URL",
							folderIcon, nil, a.browseCloneParent).Style(s.BorderWidth(0), s.Background(s.Transparent), s.Shadow(s.BoxShadow{}), s.Height(24))
					})
				})
			}).Error(live(func() string { return a.cloneDestinationError }))
			ui.Text(tr("Cancellation stops Git. lazygitGo never deletes the destination folder.")).Style(muted)
		})
	})
	// Outside the fields: at their end it would be scrolled out of sight.
	a.cloneFailureView()
	ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
		cloneCancel(tr("Cancel"), "", "Esc", a.closeCloneForm)
		navPrimaryButton(tr("Clone")).Label(tr("Clone and open")).Tooltip(tr("Clone and open (C opens this form)")).OnClick(safeEvent0(submit))
	})
}

// cloneFailureView says why the last clone failed, and what helps.
func (a *app) cloneFailureView() {
	ui.DynamicOn(live(func() string { return a.cloneError }), func(problem string) {
		if problem == "" {
			return
		}
		ui.Column().Style(s.Gap(5), s.Padding(10), s.Background(s.Palette.Danger.Alpha(0.1)),
			s.BorderWidth(1), s.BorderColor(s.Palette.Danger.Alpha(0.45)),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
			ui.Text(tr("Could not clone repository")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Danger))
			why := a.cloneProblem
			if why.title != "" {
				ui.Text(tr(why.title)).Style(s.FontWeight(s.Bold))
				ui.Text(tr(why.description))
			}
			// Git can write a lot, which leaves the fields their room.
			ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(76)).Children(func() {
				ui.Text(problem).Style(smallText(1), s.Width(s.Fill)).Selectable()
			})
			if why.run != nil {
				ui.Row().Children(func() {
					dialogSecondaryButton(tr(why.action)).OnClick(handler(func() { why.run(a) }))
				})
			}
		})
	})
}

// cloneProgressView shows only parsed Git progress, never synthetic counts or
// timer-based percentages. Unknown phases retain an indeterminate spinner.
func (a *app) cloneProgressView() {
	muted := s.TextColor(s.Palette.TextMuted)
	line := s.Of(s.TextColor(s.Palette.TextMuted), s.MaxWidth(660), s.TextAlign(s.Center), s.SingleLine(true))
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		a.homeBackgroundView()
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(16), s.Padding(28)).Children(func() {
			ui.Box().Style(s.Width(64), s.Height(64), cornerRadius(18), s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.Palette.Accent.Alpha(0.16))).Children(func() {
				ui.Icon(downloadIcon).Style(s.FontSize(30), s.TextColor(s.Palette.Accent))
			})
			ui.Text(tr("Cloning repository")).Style(s.FontSize(22), s.FontWeight(s.Bold))
			address := live(func() string { return repository.RedactSecrets(strings.TrimSpace(a.cloneURL)) })
			ui.Text(address).Style(line).Tooltip(address)
			destination := live(func() string { return a.cloneDestination })
			ui.Text(destination).Style(line).Tooltip(destination)
			ui.Show(live(func() bool { return a.cloneProgress.Phase != "" }), func() {
				ui.Text(live(func() string {
					progress := a.cloneProgress
					phase := tr(progress.Phase)
					if progress.Total > 0 {
						phase = trf("%s · %d/%d", phase, progress.Current, progress.Total)
					}
					return phase
				})).Style(s.FontWeight(s.Bold))
			})
			ui.Show(live(func() bool { return a.cloneProgress.Known }), func() {
				ui.ProgressBar(live(func() float64 { return float64(a.cloneProgress.Fraction) })).
					Label(tr("Clone progress")).Style(s.Width(440), s.MaxWidth(s.Percent(90)))
				ui.Text(live(func() string {
					progress := a.cloneProgress
					parts := []string{trf("%d%%", progress.Percent)}
					for _, part := range []string{progress.Size, progress.Speed} {
						if part != "" {
							parts = append(parts, part)
						}
					}
					return strings.Join(parts, " · ")
				})).Style(muted)
			}, func() {
				ui.Spinner().Label(tr("Cloning repository"))
				ui.Text(tr("Waiting for Git progress…")).Style(muted)
			})
			ui.Text(live(func() string { return trf("Elapsed: %s", a.cloneElapsed) })).Style(muted)
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				toggle := func(label string, open bool) func() {
					return func() {
						dialogSecondaryButton(tr(label)).OnClick(handler(func() { a.cloneOutputOpen = open }))
					}
				}
				ui.Show(live(func() bool { return a.cloneOutputOpen }), toggle("Hide Git output", false), toggle("Show Git output", true))
				cloneCancel(tr("Cancel cloning"), tr("The destination is not deleted."), "Esc", a.cancelCloneOperation)
			})
			ui.Show(live(func() bool { return a.cloneOutputOpen }), a.cloneOutputView)
		})
	})
}

// cloneOutputView shows what Git wrote, and stays at its end unless the user
// scrolled up.
func (a *app) cloneOutputView() {
	output := live(func() string {
		lines := make([]string, len(a.cloneOutput))
		for i, line := range a.cloneOutput {
			lines[i] = line.Detail
		}
		return strings.Join(lines, "\n")
	})
	scroll := ui.NewScrollState()
	scroll.ScrollTo(0, math.MaxFloat32)
	ui.Watch(output, func(_, _ string) {
		if scroll.Y() >= scroll.MaxY()-24 {
			scroll.ScrollTo(0, math.MaxFloat32)
		}
	})
	ui.ScrollView().TrackScroll(scroll).Label(tr("Git output")).
		Style(s.Width(660), s.MaxWidth(s.Percent(90)), s.Height(180), s.Padding(10, 12), s.BorderWidth(1),
			s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface), cornerRadius(8)).Children(func() {
		ui.Text(output).Selectable().Style(s.Width(s.Fill), smallText(1),
			restyled(func(*ui.Theme) s.Attr { return s.Font(a.settings.BufferFont) }))
	})
}

// cloneSpeedOptions chooses how much history and how many files the clone
// downloads. Each choice maps to one documented git clone option.
func (a *app) cloneSpeedOptions() {
	submit := handler(a.beginClone)
	ui.Row().Style(s.Align(s.End), s.Gap(12), s.Wrap(true)).Children(func() {
		ui.Field(tr("Clone mode"), func() {
			choice := bindFunc(func() string { return a.cloneModeChoice }, func(v string) {
				a.cloneModeChoice = v
				a.cloneFieldChanged()
			})
			recordedInput(selectField(choice, cloneModeOptions())).Label(tr("Clone mode")).Style(s.Width(330))
		})
		ui.Show(live(func() bool { return a.cloneMode() == repository.CloneShallow }), func() {
			ui.Field(tr("Commits to fetch"), func() {
				input := textInput(bind(&a.cloneDepth)).Placeholder("1")
				input.OnChange(handler(a.cloneFieldChanged))
				input.OnSubmit(safeEvent0(submit))
				recordedField(input.Element).Label(tr("Commits to fetch")).Style(s.Width(130))
			}).Error(live(func() string { return a.cloneDepthError }))
		})
	})
	ui.Text(live(func() string { return tr(cloneModeHints[a.cloneMode()]) })).Style(smallText(1), s.TextColor(s.Palette.TextMuted))
	single := ui.Checkbox(bind(&a.cloneSingleBranch), tr("Fetch only the cloned branch"))
	single.OnChange(handler(a.cloneFieldChanged))
	recordedInput(single).Tooltip(tr("Skips other branches and their history (--single-branch)"))
	if !a.settings.DisableJJ {
		jj := ui.Checkbox(bind(&a.cloneJJ), tr("Set up jj beside Git (requires Jujutsu)"))
		jj.OnChange(handler(a.cloneFieldChanged))
		recordedInput(jj).Tooltip(tr("Runs jj git init --colocate in the new repository"))
	}
	ui.Field(tr("Sparse checkout folders (optional)"), func() {
		input := textInput(bind(&a.cloneSparse)).Placeholder(tr("app, docs/api — empty checks out everything"))
		input.OnChange(handler(a.cloneFieldChanged))
		input.OnSubmit(safeEvent0(submit))
		recordedField(input.Element).Label(tr("Sparse checkout folders (optional)")).Style(s.Width(s.Fill))
	}).Error(live(func() string { return a.cloneSparseError }))
}

// cloneCancel is the clone form's Cancel button with a tooltip that names its
// shortcut and, while cloning, what Cancel leaves behind.
func cloneCancel(title, body, shortcut string, run func()) {
	button := dialogSecondaryButton(tr("Cancel"))
	richTooltip(button, richTip{Title: title, Body: body, Shortcut: shortcut})
	button.OnClick(handler(run))
}
