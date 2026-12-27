package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/transfer"
)

// Coding agents attach an image by its path. A picture on the clipboard has
// none, so a paste of one into a terminal keeps it in a file and pastes that.

// pastedImagesFor is how long the file of a pasted image is kept: an agent may
// read it only when it gets to it, or again in a later turn.
const pastedImagesFor = 7 * 24 * time.Hour

// pastedImagesFolder is a seam for tests. It is the user's own, as a picture on
// the clipboard is.
var pastedImagesFolder = func() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cache, "lazygitGo", "pasted-images"), nil
}

// pastedFiles are the files a paste stands for: those that were copied, or a new
// one with the image. It is empty for a paste with text, which goes as it is.
func pastedFiles(d transfer.Data) ([]string, error) {
	if text, _ := d.Read(transfer.Text); len(text) > 0 {
		return nil, nil
	}
	if files, err := d.Files(); err == nil && len(files) > 0 {
		return files, nil
	}
	image, err := d.Read(transfer.PNG)
	if err != nil || len(image) == 0 {
		return nil, nil
	}
	file, err := keepPastedImage(image)
	if err != nil {
		return nil, err
	}
	return []string{file}, nil
}

func keepPastedImage(image []byte) (string, error) {
	folder, err := pastedImagesFolder()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return "", err
	}
	if entries, err := os.ReadDir(folder); err == nil {
		for _, entry := range entries {
			info, err := entry.Info()
			if err == nil && info.Mode().IsRegular() && strings.HasPrefix(entry.Name(), "image-") && time.Since(info.ModTime()) > pastedImagesFor {
				_ = os.Remove(filepath.Join(folder, entry.Name()))
			}
		}
	}
	file, err := os.CreateTemp(folder, "image-"+time.Now().Format("20060102-150405")+"-*.png")
	if err != nil {
		return "", err
	}
	_, err = file.Write(image)
	if closed := file.Close(); err == nil {
		err = closed
	}
	if err != nil {
		_ = os.Remove(file.Name())
		return "", err
	}
	return file.Name(), nil
}

// terminalPath is a file as a program in a shell of dir names it: one in a WSL
// distribution has the drives of Windows below /mnt.
func terminalPath(dir, file string) string {
	distro, _, ok := repository.WSLLocation(dir)
	if !ok {
		return file
	}
	if of, inside, ok := repository.WSLLocation(file); ok && strings.EqualFold(of, distro) {
		return inside
	}
	if len(file) > 2 && file[1] == ':' {
		return "/mnt/" + strings.ToLower(file[:1]) + strings.ReplaceAll(file[2:], `\`, "/")
	}
	return file
}

// quotedTerminalPath has a shell or an agent read a path as one. windows says
// how the path is written.
func quotedTerminalPath(file string, windows, agent bool) string {
	plain := func(r rune) bool {
		return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("/._-+:,@%", r) || windows && r == '\\' || r > 127
	}
	if strings.IndexFunc(file, func(r rune) bool { return !plain(r) }) < 0 {
		return file
	}
	switch {
	case !windows:
		var quoted strings.Builder
		for _, r := range file {
			if !plain(r) {
				quoted.WriteByte('\\')
			}
			quoted.WriteRune(r)
		}
		return quoted.String()
	case agent:
		// The agents take the quotes off and leave the rest as it is.
		return `"` + file + `"`
	}
	// PowerShell expands nothing in single quotes, and has one doubled.
	return "'" + strings.ReplaceAll(file, "'", "''") + "'"
}

// pasteIntoTerminal takes a paste of files or of an image, for their paths.
func (a *app) pasteIntoTerminal(pane *terminal.Terminal, dir string, agent bool, d transfer.Data) bool {
	if pane == nil {
		return false
	}
	files, err := pastedFiles(d)
	if err != nil {
		a.notify("error", "Could not paste the image", err.Error())
		redraw()
		return true
	}
	if len(files) == 0 {
		return false
	}
	pasteTerminalFiles(pane, dir, files, agent)
	return true
}

// pasteTerminalFiles pastes the paths: all at once for a shell, and one by one
// for an agent, which looks for a file in each paste.
func pasteTerminalFiles(pane *terminal.Terminal, dir string, files []string, agent bool) {
	paths := make([]string, 0, len(files))
	for _, file := range files {
		if strings.ContainsFunc(file, func(r rune) bool { return r < ' ' || r == 127 }) {
			continue // it could end a command
		}
		file = terminalPath(dir, file)
		paths = append(paths, quotedTerminalPath(file, runtime.GOOS == "windows" && !strings.HasPrefix(file, "/"), agent))
	}
	pasteQuotedPaths(pane, paths, agent)
}

// pasteRemotePaths is pasteTerminalFiles for paths on another host.
func pasteRemotePaths(pane *terminal.Terminal, files []string, agent bool) {
	paths := make([]string, 0, len(files))
	for _, file := range files {
		paths = append(paths, quotedTerminalPath(file, false, agent))
	}
	pasteQuotedPaths(pane, paths, agent)
}

func pasteQuotedPaths(pane *terminal.Terminal, paths []string, agent bool) {
	if !agent {
		pane.Paste(strings.Join(paths, " "))
		return
	}
	for i, path := range paths {
		if i > 0 {
			pane.Send([]byte(" "))
		}
		pane.Paste(path)
	}
}
