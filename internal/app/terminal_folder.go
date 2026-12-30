package app

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Where a new terminal starts: a tab, a split and a workspace in the folder of
// the shell on show, or, in the workspaces, in the one the user chose in
// Settings. A repository's terminals stay with the repository.

// shellFolder is the folder a shell is in now, for a split, tab or workspace
// opened from it, and "" to start that where every new shell starts. A shell on
// an SSH host always starts in its repository.
func shellFolder(session *terminalSessionState) string {
	if session.remote {
		return ""
	}
	for _, dir := range []string{terminalReportedDir(session), session.agent.Folder, session.startDir} {
		// A shell inside WSL names a folder of its own.
		if !filepath.IsAbs(dir) {
			continue
		}
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir
		}
	}
	return ""
}

// startFolder is the folder chosen in Settings, "" for none or one that is not
// there.
func startFolder(settings appSettings) string {
	dir := expandHome(strings.TrimSpace(settings.TerminalStartFolder))
	if !filepath.IsAbs(dir) {
		return ""
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return ""
	}
	return filepath.Clean(dir)
}

// nextShellFolder is where a shell opened from session starts, "" for where
// every new shell does.
func (a *app) nextShellFolder(session *terminalSessionState) string {
	if a.term.free && startFolder(a.settings) != "" {
		return ""
	}
	return shellFolder(session)
}

func (a *app) browseStartFolder() {
	options := mygo.OpenDialogOptions{Parent: a.window, Title: tr("Start folder"), ButtonLabel: tr("Choose folder"),
		Directory: true, CreateDirectories: true, DefaultPath: startFolder(a.settings)}
	go func() {
		defer a.recoverBackground()
		paths, err := chooseRepositoryFolder(options)
		a.updateChanged(func() bool {
			if err != nil {
				a.notifyTranslated("error", tr("Start folder"), safeError(err))
			} else if len(paths) > 0 {
				a.settings.TerminalStartFolder = paths[0]
				a.settingsChanged()
			}
			return true
		})
	}()
}

func (a *app) startFolderSetting() {
	settings := &a.settings
	settingRow("Start folder", "Where new workspaces, and new tabs and splits in them, start. Empty starts them in the folder of the terminal on show. A repository's own terminals are not affected.", func() {
		textInput(bindFunc(func() string { return settings.TerminalStartFolder }, func(v string) {
			settings.TerminalStartFolder = v
			a.settingsChanged()
		})).Placeholder(tr("Same as the terminal on show")).Label(tr("Start folder")).Style(s.Grow(1), s.MinWidth(180))
		iconButton("Choose folder", "Choose the folder new terminals start in", folderOpenIcon, nil, a.browseStartFolder)
	})
	ui.Show(liveBool(func() bool {
		return strings.TrimSpace(settings.TerminalStartFolder) != "" && startFolder(*settings) == ""
	}), func() {
		settingsNote(tr("This folder does not exist, so new terminals start in that of the terminal on show."), 1).Style(s.TextColor(s.Palette.Warning))
	})
}
