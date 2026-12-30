package app

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// gitLFSPathUIState is the dialog where the user says where git-lfs is, for
// when git cannot find it on the app's PATH.
type gitLFSPathUIState struct {
	open  bool
	value string
}

func (a *app) openGitLFSPath() {
	a.gitLFSPathDialog = gitLFSPathUIState{open: true, value: a.settings.GitLFSPath}
}

// gitLFSPathStatus says what the typed entry would do: the executable it
// resolves to, why it cannot be used, or what PATH provides when it is empty.
func gitLFSPathStatus(entry string) (text string, ok bool) {
	entry = strings.TrimSpace(entry)
	if entry != "" {
		path, err := repository.CheckGitLFSPath(entry)
		if err != nil {
			return gitLFSPathProblem(err), false
		}
		return path, true
	}
	if path, err := exec.LookPath("git-lfs"); err == nil {
		return path, true
	}
	return tr("git-lfs was not found. Merges and checkouts of LFS files will fail until a path is set."), false
}

func gitLFSPathProblem(err error) string {
	switch {
	case errors.Is(err, repository.ErrGitLFSPathMissing):
		return tr("Not found")
	case errors.Is(err, repository.ErrGitLFSPathEmptyFolder):
		return tr("This folder does not contain git-lfs")
	case errors.Is(err, repository.ErrGitLFSPathWrongName):
		return tr("The file is not named git-lfs")
	case errors.Is(err, repository.ErrGitLFSPathNotExecutable):
		return tr("The file is not executable")
	}
	return tr("Cannot be used")
}

// gitToolsChanged makes a new git-lfs location work everywhere at once: the
// path is already on the process PATH, so the repository is read again here
// and in every other tab, and the open page redraws from the fresh data.
func (a *app) gitToolsChanged() {
	_ = repository.SetGitPath(a.settings.GitPath)
	_ = repository.SetGitLFSPath(a.settings.GitLFSPath)
	a.resolveGitLFSNotice()
	a.loadLFS()
	if a.session != nil {
		a.beginRefresh()
	}
	if a.onGitToolsChanged != nil {
		a.onGitToolsChanged()
	}
	a.changed()
}

func (a *app) saveGitLFSPath() {
	state := &a.gitLFSPathDialog
	entry := strings.TrimSpace(state.value)
	if entry != "" {
		if _, err := repository.CheckGitLFSPath(entry); err != nil {
			return
		}
	}
	a.settings.GitLFSPath = entry
	a.saveSettings()
	state.open = false
	a.gitToolsChanged()
	a.notifyTranslated("success", "git-lfs path saved", "Git commands now use it. Try the merge again.")
}

func (a *app) gitLFSPathModal() {
	state := &a.gitLFSPathDialog
	a.repositoryFormModal(&state.open, 600, "git-lfs path", "", folderIcon, func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			input := textInput(bind(&state.value)).Placeholder(tr("/home/linuxbrew/.linuxbrew/bin/git-lfs")).OnSubmit(handler(a.saveGitLFSPath))
			recordedField(input.Element).Label(tr("git-lfs path")).AutoFocus()
			ui.DynamicOn(live(func() string {
				text, ok := gitLFSPathStatus(state.value)
				if ok {
					return "+" + text
				}
				return "-" + text
			}), func(key string) {
				text, ok := key[1:], key[0] == '+'
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					if !ok {
						ui.Icon(closeIcon).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
						ui.Text(text).Style(smallText(1), s.TextColor(s.Palette.Danger))
						return
					}
					ui.Icon(commandSuccessIcon).Style(s.FontSize(12), s.TextColor(s.Palette.Success))
					ui.Text(text).Tooltip(text).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				})
			})
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			cacheInfoBadge("git-lfs path", "Enter the git-lfs executable or the folder that holds it. Leave it empty to use the app's PATH. It applies to every git command at once.")
			ui.Spacer()
			dialogSecondaryButton(tr("Cancel")).OnClick(handler(func() { state.open = false }))
			navPrimaryButton(tr("Save")).OnClick(handler(a.saveGitLFSPath))
		})
	})
}

// gitLFSToastID keeps one notification on screen however many tabs open.
const gitLFSToastID = "git-lfs-missing"

// repositoryUsesGitLFS reports whether the folder's own .gitattributes or
// .lfsconfig asks for Git LFS. Only a repository that needs git-lfs is worth
// a notification about it.
func repositoryUsesGitLFS(root string) bool {
	if _, err := os.Stat(filepath.Join(root, ".lfsconfig")); err == nil {
		return true
	}
	file, err := os.Open(filepath.Join(root, ".gitattributes"))
	if err != nil {
		return false
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 1<<20)
	for scanner.Scan() {
		if strings.Contains(scanner.Text(), "filter=lfs") {
			return true
		}
	}
	return false
}

// checkGitLFSAfterOpen offers the path setup when the repository that just
// opened uses Git LFS and git-lfs is nowhere on the app's PATH. It reads two
// small files and one PATH lookup off the UI thread, so opening stays fast.
func (a *app) checkGitLFSAfterOpen() {
	if a.settings.GitLFSNoticeHidden || a.location.IsRemote() || a.path == "" {
		return
	}
	root := cleanRepoPath(a.path)
	generation := a.generation
	go func() {
		defer a.recoverBackground()
		if _, err := exec.LookPath("git-lfs"); err == nil || !repositoryUsesGitLFS(root) {
			return
		}
		a.update(func() {
			if generation != a.generation || a.settings.GitLFSNoticeHidden {
				return
			}
			a.gitLFSNoticeShown = true
			a.notifyToast(appToast{
				id:          gitLFSToastID,
				kind:        "warning",
				title:       "git-lfs was not found",
				description: tr("This repository uses Git LFS, but git cannot find git-lfs, so merges and checkouts of LFS files will fail. Tell the app where it is installed."),
				action:      "Set git-lfs path",
				onAction:    a.openGitLFSPath,
				moreActions: []appToastAction{{label: "Never show again", onAction: a.hideGitLFSNotice}},
				timeout:     -1,
			})
		})
	}()
}

// hideGitLFSNotice is the permanent choice: the notification never returns.
func (a *app) hideGitLFSNotice() {
	a.settings.GitLFSNoticeHidden = true
	a.saveSettings()
}

// resolveGitLFSNotice replaces the notification with a short confirmation once
// git-lfs can be found, so it does not stay up after the problem is fixed.
func (a *app) resolveGitLFSNotice() {
	if !a.gitLFSNoticeShown {
		return
	}
	if _, err := exec.LookPath("git-lfs"); err != nil {
		return
	}
	a.gitLFSNoticeShown = false
	a.notifyToast(appToast{id: gitLFSToastID, kind: "success", title: "git-lfs found",
		description: tr("Git can use it now."), timeout: toastLifetime})
}
