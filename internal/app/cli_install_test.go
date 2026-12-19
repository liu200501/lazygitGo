package app

import (
	"errors"
	"github.com/egoist/mygo/ui"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// fakeCLIBundle builds an app bundle that carries the real launcher, and points
// the installer at it and at a command path inside the test's own folder.
func fakeCLIBundle(t *testing.T) (bundle, launcher, command string) {
	t.Helper()
	// The installer links to the resolved bundle; macOS's temp folder is
	// itself reached through a link.
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	bundle = filepath.Join(root, "Apps", "Some Where", "lazygitGo.app")
	exe := filepath.Join(bundle, "Contents", "MacOS", "lazygitGo")
	launcher = filepath.Join(bundle, "Contents", "Resources", "lazygitGo")
	for _, dir := range []string{filepath.Dir(exe), filepath.Dir(launcher), filepath.Join(root, "bin")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if runtime.GOOS == "windows" {
		t.Skip("the terminal command is a macOS link to a shell launcher")
	}
	_, source, _, _ := runtime.Caller(0)
	script, err := os.ReadFile(filepath.Join(filepath.Dir(source), "..", "..", "resources", "darwin", "lazygitGo"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(launcher, script, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	command = filepath.Join(root, "bin", "lazygitGo")
	wasPath, wasExe, wasSupported, wasPrivileged := cliCommandPath, cliExecutable, cliCommandSupported, cliRunPrivileged
	t.Cleanup(func() {
		cliCommandPath, cliExecutable, cliCommandSupported, cliRunPrivileged = wasPath, wasExe, wasSupported, wasPrivileged
	})
	cliCommandPath = command
	cliExecutable = func() (string, error) { return exe, nil }
	cliCommandSupported = func() bool { return true }
	cliRunPrivileged = func(string) error { t.Fatal("asked for a password the folder does not need"); return nil }
	return bundle, launcher, command
}

// A DMG has no install step, so the app links its bundled launcher onto PATH
// at startup, and the link leaves a command the user installed alone.
func TestStartupInstallsTheMacOSTerminalCommand(t *testing.T) {
	_, launcher, command := fakeCLIBundle(t)
	ensureCLICommand()
	if target, err := os.Readlink(command); err != nil || target != launcher {
		t.Fatalf("the command links to %q (%v), want the bundled launcher %q", target, err, launcher)
	}

	if err := os.Remove(command); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(command, []byte("#!/bin/sh\necho mine\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	ensureCLICommand()
	if data, _ := os.ReadFile(command); string(data) != "#!/bin/sh\necho mine\n" {
		t.Fatal("startup replaced a command the user installed")
	}
}

// A link into an app that was moved or deleted is replaced; a missing folder
// waits for the user to ask, since creating it needs a password.
func TestStartupReplacesADanglingCommandAndSkipsAMissingFolder(t *testing.T) {
	_, launcher, command := fakeCLIBundle(t)
	if err := os.Symlink(filepath.Join(t.TempDir(), "gone"), command); err != nil {
		t.Fatal(err)
	}
	ensureCLICommand()
	if target, _ := os.Readlink(command); target != launcher {
		t.Fatalf("the dangling command still links to %q", target)
	}

	cliCommandPath = filepath.Join(t.TempDir(), "missing", "lazygitGo")
	ensureCLICommand()
	if _, err := os.Lstat(cliCommandPath); err == nil {
		t.Fatal("startup created the command folder without asking")
	}
}

// Running straight from the DMG or a translocated download leaves no link that
// would break once the volume is ejected.
func TestStartupSkipsADiskImageBundle(t *testing.T) {
	_, _, command := fakeCLIBundle(t)
	cliExecutable = func() (string, error) { return "/Volumes/lazygitGo/lazygitGo.app/Contents/MacOS/lazygitGo", nil }
	ensureCLICommand()
	if _, err := os.Lstat(command); err == nil {
		t.Fatal("linked the command into a disk image")
	}
	if !installedFromDiskImage("/private/var/folders/x/AppTranslocation/ABC/d/lazygitGo.app/Contents/Resources/lazygitGo") {
		t.Fatal("a translocated bundle is not recognized")
	}
}

// The palette command replaces what is there, and asks for an administrator
// only when the folder needs one.
func TestInstallCommandAsksForAPasswordOnlyWhenNeeded(t *testing.T) {
	_, launcher, command := fakeCLIBundle(t)
	if err := os.WriteFile(command, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := installCLICommand(); err != nil {
		t.Fatal(err)
	}
	if target, _ := os.Readlink(command); target != launcher {
		t.Fatalf("the command links to %q, want %q", target, launcher)
	}

	cliCommandPath = filepath.Join(t.TempDir(), "no such dir", "lazygitGo")
	var asked string
	cliRunPrivileged = func(script string) error { asked = script; return errCLIInstallCancelled }
	if err := installCLICommand(); !errors.Is(err, errCLIInstallCancelled) {
		t.Fatalf("install = %v, want the cancelled prompt", err)
	}
	for _, want := range []string{"mkdir -p '" + filepath.Dir(cliCommandPath) + "'", "ln -sf '" + launcher + "' '" + cliCommandPath + "'"} {
		if !strings.Contains(asked, want) {
			t.Errorf("the privileged script %q lacks %q", asked, want)
		}
	}
}

// Reached through the link the app installs, the launcher opens its own
// bundle, wherever that is, without LAZYGITGO_APP.
func TestMacOSLauncherFindsItsBundleThroughTheLink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the macOS launcher is a POSIX shell script")
	}
	bundle, launcher, command := fakeCLIBundle(t)
	if err := os.Symlink(launcher, command); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	output := filepath.Join(root, "open-arguments")
	open := filepath.Join(root, "open")
	if err := os.WriteFile(open, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$LAZYGITGO_LAUNCHER_TEST_ARGS\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", root+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("LAZYGITGO_APP", "")
	t.Setenv("LAZYGITGO_LAUNCHER_TEST_ARGS", output)
	if data, err := exec.Command("/bin/sh", command).CombinedOutput(); err != nil {
		t.Fatalf("lazygitGo: %v: %s", err, data)
	}
	data, err := os.ReadFile(output)
	if err != nil || string(data) != "-a\n"+bundle+"\n" {
		t.Fatalf("LaunchServices received %q (%v), want the linked bundle %q", data, err, bundle)
	}
}

// The Home page's terminal card installs the command in one click: the
// pointer goes from the hint onto the card, which stays while it crosses, and
// its button links the command to this app, replacing a link to another
// copy, such as a development build. Then the card shows it installed.
func TestHomeTerminalCardInstallsTheCommand(t *testing.T) {
	_, launcher, command := fakeCLIBundle(t)
	other := filepath.Join(filepath.Dir(command), "Dev.app", "Contents", "Resources", "lazygitGo")
	if err := os.MkdirAll(filepath.Dir(other), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, command); err != nil {
		t.Fatal(err)
	}
	s, tt, updated := newShellTester(t, repository.Snapshot{Root: "/work/project"})
	tt.Resize(1400, 800)
	frames := func() {
		for i := 0; i < 4; i++ {
			redraw()
			tt.Frame()
		}
	}
	frames()
	hint, ok := tt.Find("lazygitGo <path>")
	if !ok {
		t.Fatal("the Home page shows no terminal hint")
	}
	if _, open := tt.Find("Install the lazygitGo terminal command"); open {
		t.Fatal("the terminal card shows before the pointer is on its hint")
	}
	tt.MoveTo(ui.Point{X: hint.X + hint.W/2, Y: hint.Y + hint.H/2})
	frames()
	button, ok := tt.Find("Install the lazygitGo terminal command")
	if !ok {
		t.Fatalf("hovering the hint shows no install button: %q", tt.Texts())
	}
	// Across to the card's button: the card stays.
	tt.MoveTo(ui.Point{X: button.X + button.W/2, Y: button.Y + button.H/2})
	frames()
	if err := tt.Click("Install the lazygitGo terminal command"); err != nil {
		t.Fatal(err)
	}
	// The install runs off the UI thread and reports back.
	updated.waitForUpdate(t)
	frames()
	if target, err := os.Readlink(command); err != nil || target != launcher {
		t.Fatalf("the command links to %q (%v), want this app's launcher %q", target, err, launcher)
	}
	if _, done := tt.Find("Reinstall the lazygitGo terminal command"); !done {
		t.Fatalf("the card does not show the command installed: %q", tt.Texts())
	}
	// Installed, the button installs it again: a link changed by hand since
	// comes back to this app.
	if err := os.Remove(command); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, command); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Reinstall the lazygitGo terminal command"); err != nil {
		t.Fatal(err)
	}
	updated.waitForUpdate(t)
	frames()
	if target, err := os.Readlink(command); err != nil || target != launcher {
		t.Fatalf("reinstalling left the command linking to %q (%v), want %q", target, err, launcher)
	}
	// Away from the hint and the card, it closes after a moment.
	tt.MoveTo(ui.Point{X: 5, Y: 5})
	frames()
	if _, open := tt.Find("Reinstall the lazygitGo terminal command"); !open {
		t.Fatal("the terminal card closed the moment the pointer left it")
	}
	// The grace is measured on the wall clock and waited for on the window's.
	time.Sleep(terminalCardGrace + 50*time.Millisecond)
	tt.Advance(terminalCardGrace + 50*time.Millisecond)
	frames()
	if _, open := tt.Find("Reinstall the lazygitGo terminal command"); open || s.activeApp().terminalCard {
		t.Fatal("the terminal card stayed after the pointer left it")
	}
}
