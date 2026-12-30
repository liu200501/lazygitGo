package app

import (
	"errors"
	"os"
	"os/exec"
	"runtime"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// revealInFileManager shows a folder in the system's file manager: selected in
// its parent where the system can, else opened.
func revealInFileManager(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", "-R", path)
	case "windows":
		cmd = exec.Command("explorer", "/select,"+path)
	default:
		if !info.IsDir() {
			return errors.New("not a folder")
		}
		cmd = exec.Command("xdg-open", path)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	safego.Go(func() { _ = cmd.Wait() })
	return nil
}

// fileManagerName is what the system calls its file manager, for a menu item.
func fileManagerName() string {
	switch runtime.GOOS {
	case "darwin":
		return "Reveal in Finder"
	case "windows":
		return "Show in Explorer"
	}
	return "Show in file manager"
}
