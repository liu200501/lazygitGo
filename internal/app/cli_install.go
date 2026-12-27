package app

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// The macOS terminal command. A DMG has no install step, so the app puts the
// launcher its bundle carries on PATH itself, the way an editor offers to
// install its shell command. /usr/local/bin is on every shell's PATH through
// /etc/paths. Windows' installer and Linux's package register the command
// themselves.
var (
	cliCommandPath = "/usr/local/bin/lazygitgo"
	// cliExecutable locates the running app; a test points it into a fake
	// bundle.
	cliExecutable = os.Executable
	// cliRunPrivileged runs a shell script as an administrator, after macOS
	// asks the user for their password. A test replaces it.
	cliRunPrivileged = func(script string) error {
		apple := "do shell script " + appleScriptQuote(script) + " with administrator privileges"
		output, err := exec.Command("/usr/bin/osascript", "-e", apple).CombinedOutput()
		if err != nil {
			message := strings.TrimSpace(string(output))
			if strings.Contains(message, "-128") {
				return errCLIInstallCancelled
			}
			if message == "" {
				return err
			}
			return errors.New(message)
		}
		return nil
	}
)

var errCLIInstallCancelled = errors.New("the administrator prompt was cancelled")

// cliCommandSupported reports whether the app installs its terminal command:
// on macOS, where nothing else does. A test swaps it.
var cliCommandSupported = func() bool { return runtime.GOOS == "darwin" }

// bundledCLILauncher is the launcher inside the running app bundle, or false
// when the app does not run from a bundle that carries one, as a source build
// does not.
func bundledCLILauncher() (string, bool) {
	exe, err := cliExecutable()
	if err != nil {
		return "", false
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	macOS := filepath.Dir(exe)
	if filepath.Base(macOS) != "MacOS" || filepath.Base(filepath.Dir(macOS)) != "Contents" {
		return "", false
	}
	// Older bundles name the launcher lazygitGo.
	for _, name := range []string{"lazygitgo", "lazygitGo"} {
		launcher := filepath.Join(filepath.Dir(macOS), "Resources", name)
		if info, err := os.Stat(launcher); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return launcher, true
		}
	}
	return "", false
}

// installedFromDiskImage reports whether the bundle runs where it cannot stay:
// straight from the mounted DMG, or from the random folder Gatekeeper
// translocates a quarantined download to. A link to it would break.
func installedFromDiskImage(launcher string) bool {
	return strings.HasPrefix(launcher, "/Volumes/") || strings.Contains(launcher, "/AppTranslocation/")
}

// cliCommandState says what is at the command's path: nothing, this bundle's
// launcher (by link or a copy the old instructions made), or something else.
type cliCommandState int

const (
	cliCommandMissing cliCommandState = iota
	cliCommandInstalled
	cliCommandOther
)

func currentCLICommandState(launcher string) cliCommandState {
	info, err := os.Lstat(cliCommandPath)
	if errors.Is(err, fs.ErrNotExist) {
		return cliCommandMissing
	}
	if err != nil {
		return cliCommandOther
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		target, err := filepath.EvalSymlinks(cliCommandPath)
		if err != nil {
			// A dangling link, such as one into an app that was deleted
			// or moved, is replaced like a missing command.
			return cliCommandMissing
		}
		if resolved, err := filepath.EvalSymlinks(launcher); err == nil && resolved == target {
			return cliCommandInstalled
		}
		if strings.HasSuffix(strings.ToLower(target), ".app/contents/resources/lazygitgo") {
			// Another copy of the app's launcher still finds this app.
			return cliCommandInstalled
		}
		return cliCommandOther
	}
	// A copy installed by hand from the guide finds the app on its own.
	if data, err := os.ReadFile(cliCommandPath); err == nil && strings.Contains(string(data), "LAZYGITGO_APP") {
		return cliCommandInstalled
	}
	return cliCommandOther
}

// cliCommandPointsHere reports whether the terminal command opens this app: a
// link to the launcher in the running bundle. A link into another copy, such
// as a development build, still works but opens that copy.
func cliCommandPointsHere() bool {
	launcher, ok := bundledCLILauncher()
	if !ok {
		return false
	}
	target, err := filepath.EvalSymlinks(cliCommandPath)
	if err != nil {
		return false
	}
	resolved, err := filepath.EvalSymlinks(launcher)
	return err == nil && resolved == target
}

// ensureCLICommand links the command at startup when that needs no password:
// /usr/local/bin exists and this user may write to it, as after Homebrew on an
// Intel Mac. Anything else is left to the palette command, which asks.
func ensureCLICommand() {
	if !cliCommandSupported() {
		return
	}
	launcher, ok := bundledCLILauncher()
	if !ok || installedFromDiskImage(launcher) || currentCLICommandState(launcher) != cliCommandMissing {
		return
	}
	dir := filepath.Dir(cliCommandPath)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return
	}
	if err := linkCLICommand(launcher); err != nil && !errors.Is(err, fs.ErrPermission) {
		log.Printf("Could not install the lazygitGo terminal command: %v", err)
	}
}

// linkCLICommand points the command at the launcher without a password,
// replacing a dangling link.
func linkCLICommand(launcher string) error {
	if info, err := os.Lstat(cliCommandPath); err == nil && info.Mode()&fs.ModeSymlink != 0 {
		if err := os.Remove(cliCommandPath); err != nil {
			return err
		}
	}
	return os.Symlink(launcher, cliCommandPath)
}

// installCLICommand installs the command, asking for an administrator's
// password when the folder needs one. It replaces whatever is at the path:
// the user chose to install it.
func installCLICommand() error {
	launcher, ok := bundledCLILauncher()
	if !ok {
		return errors.New(tr("This copy of lazygitGo does not carry the terminal command. Install lazygitGo from its DMG."))
	}
	if installedFromDiskImage(launcher) {
		return errors.New(tr("Move lazygitGo to Applications and open it from there first."))
	}
	// Try without a password first; a folder this user may not write to, or
	// one that does not exist yet, needs an administrator.
	if err := os.Remove(cliCommandPath); err == nil || errors.Is(err, fs.ErrNotExist) {
		if err := os.Symlink(launcher, cliCommandPath); err == nil {
			return nil
		}
	}
	dir := filepath.Dir(cliCommandPath)
	return cliRunPrivileged(fmt.Sprintf("mkdir -p %s && ln -sf %s %s",
		shellQuote(dir), shellQuote(launcher), shellQuote(cliCommandPath)))
}

// installCLICommandFromPalette runs the install off the UI thread, since
// macOS's password prompt blocks until it is answered, and reports the result
// on the page that asked.
func (s *shell) installCLICommandFromPalette(a *app) {
	if a.terminalInstalling {
		return
	}
	a.terminalInstalling = true
	go func() {
		defer a.recoverBackground()
		defer func() {
			a.update(func() {
				a.terminalInstalling = false
				a.commandLine.checked = false
			})
		}()
		err := installCLICommand()
		s.update(func() {
			a.terminalInstalling = false
			// The command line dialog checks again.
			a.commandLine.checked = false
			switch {
			case err == nil:
				a.notifyToast(appToast{
					kind:        "success",
					title:       "Terminal command installed",
					description: trf("Open a new terminal and run %s", "lazygitgo ."),
					timeout:     8 * time.Second,
				})
			case errors.Is(err, errCLIInstallCancelled):
			default:
				a.notify("error", "Could not install the terminal command", err.Error())
			}
		})
	}()
}
