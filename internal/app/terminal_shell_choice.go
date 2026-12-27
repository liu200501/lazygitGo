package app

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	mygo "github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/termhost"
)

// The shell that new local terminals start, chosen in Settings. One that cannot
// be started is never in the way: the system's own takes its place.

// shellQuitsAtOnce is how soon a shell that ends by itself counts as one that
// does not work.
const shellQuitsAtOnce = 5 * time.Second

// shellTestWait is how long the test waits for a shell to end when told to. The
// first start of a WSL distribution takes a while.
const shellTestWait = 25 * time.Second

// shellWords are the program and the arguments of a command line. A path with
// spaces needs no quotes when it is a file.
func shellWords(line string) []string {
	line = strings.TrimSpace(line)
	if rest, ok := strings.CutPrefix(line, "~"); ok && rest != "" && os.IsPathSeparator(rest[0]) {
		if home, err := os.UserHomeDir(); err == nil {
			line = home + rest
		}
	}
	if line == "" {
		return nil
	}
	if line[0] != '"' && line[0] != '\'' {
		for end := len(line); end > 0; end = strings.LastIndexByte(line[:end], ' ') {
			program := strings.TrimRight(line[:end], " ")
			if !strings.ContainsAny(program, `/\`) {
				break
			}
			if info, err := os.Stat(program); err == nil && !info.IsDir() {
				return append([]string{program}, quotedWords(line[end:])...)
			}
		}
	}
	return quotedWords(line)
}

func quotedWords(line string) []string {
	var words []string
	var word strings.Builder
	quote, open := rune(0), false
	for _, r := range line {
		switch {
		case quote != 0 && r == quote:
			quote = 0
		case quote != 0:
			word.WriteRune(r)
		case r == '"' || r == '\'':
			quote, open = r, true
		case r == ' ' || r == '\t':
			if open || word.Len() > 0 {
				words = append(words, word.String())
			}
			word.Reset()
			open = false
		default:
			word.WriteRune(r)
		}
	}
	if open || word.Len() > 0 {
		words = append(words, word.String())
	}
	return words
}

// chosenShell is the command of the shell in Settings, nil for the system's.
func chosenShell(line string) ([]string, error) {
	words := shellWords(line)
	if len(words) == 0 {
		return nil, nil
	}
	if runtime.GOOS == "windows" && slices.Contains([]string{"bash", "bash.exe"}, strings.ToLower(words[0])) {
		// The one on the PATH of Windows is often WSL's.
		if bash := gitBash(); bash != "" {
			words[0] = bash
		}
	}
	path, err := exec.LookPath(words[0])
	if err != nil {
		return nil, errors.New(trf("%s was not found, or is no program.", words[0]))
	}
	words[0] = path
	return words, nil
}

// gitBash is the bash that comes with Git for Windows.
func gitBash() string {
	places := []string{}
	if git, err := exec.LookPath("git.exe"); err == nil {
		// git.exe is in cmd, bin or mingw64\bin.
		above := filepath.Dir(filepath.Dir(git))
		places = append(places, above, filepath.Dir(above))
	}
	for _, name := range []string{"ProgramFiles", "ProgramFiles(x86)"} {
		if folder := os.Getenv(name); folder != "" {
			places = append(places, filepath.Join(folder, "Git"))
		}
	}
	for _, place := range places {
		path := filepath.Join(place, "bin", "bash.exe")
		if _, err := os.Stat(filepath.Join(place, "usr", "bin")); err != nil {
			continue
		}
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
	}
	return ""
}

// installedShells are the shells found on this computer, to choose from.
func installedShells() []string {
	var found []string
	add := func(path string) {
		if info, err := os.Stat(path); path != "" && err == nil && !info.IsDir() && !slices.ContainsFunc(found, func(other string) bool {
			return other == path || runtime.GOOS == "windows" && strings.EqualFold(other, path)
		}) {
			found = append(found, path)
		}
	}
	look := func(name string) {
		if path, err := exec.LookPath(name); err == nil {
			add(path)
		}
	}
	if runtime.GOOS == "windows" {
		look("pwsh.exe")
		look("powershell.exe")
		look("cmd.exe")
		add(gitBash())
		for _, name := range []string{"fish.exe", "zsh.exe", "nu.exe"} {
			look(name)
		}
		drive := os.Getenv("SystemDrive") + `\`
		for _, name := range []string{"fish.exe", "zsh.exe", "bash.exe"} {
			add(filepath.Join(drive, "msys64", "usr", "bin", name))
		}
		look("wsl.exe")
		return found
	}
	for _, name := range []string{"fish", "zsh", "bash", "nu", "pwsh"} {
		look(name)
		// An app started from the desktop may not have these on its PATH.
		for _, folder := range []string{"/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin"} {
			add(filepath.Join(folder, name))
		}
	}
	return found
}

// shellName is what a terminal of this command is called.
func shellName(command []string) string {
	if len(command) == 0 {
		return terminalDefaultShellName()
	}
	name := filepath.Base(command[0])
	if runtime.GOOS == "windows" {
		name = strings.TrimSuffix(name, filepath.Ext(name))
	}
	if strings.EqualFold(name, "wsl") {
		return "WSL"
	}
	return name
}

// tellShellProblem says once for each choice why the system's shell was opened.
func (a *app) tellShellProblem(line string, problem error) {
	if a.term.shellTold == line {
		return
	}
	a.term.shellTold = line
	a.notifyTranslated("error", tr("The shell in Settings does not work, so the system's was opened"), safeError(problem))
}

// tryShell starts the shell, tells it to end, and says what went wrong. It is a
// seam for tests.
var tryShell = func(ctx context.Context, command []string) error {
	ended := make(chan int, 1)
	options := terminal.Options{NoExitMessage: true, NoClipboardWrite: true, OnExit: func(code int) { ended <- code }}
	if len(command) > 0 {
		options.Command, options.Env = termhost.ShellCommand(command, nil)
	}
	pane, err := newTerminal(options)
	if err != nil {
		return err
	}
	defer pane.Close()
	failed := func(code int) error {
		message := trf("It exited with code %d.", code)
		lines := strings.Split(strings.TrimSpace(pane.Text()), "\n")
		if last := strings.TrimSpace(lines[len(lines)-1]); last != "" {
			message += " " + shorten(last, 200)
		}
		return errors.New(message)
	}
	// A terminal that is not shown starts its program half a second later.
	select {
	case code := <-ended:
		return failed(code)
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(1500 * time.Millisecond):
	}
	pane.Send([]byte("exit 0\r"))
	select {
	case code := <-ended:
		if code != 0 {
			return failed(code)
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(shellTestWait):
		return errors.New(tr("It started, but does not answer as a shell does."))
	}
}

// shellTestState is the last test of the shell in Settings.
type shellTestState struct {
	run     uint64
	line    string
	running bool
	done    bool
	problem string
}

func (a *app) testShell() {
	test := &a.settingsUI.shellTest
	if test.running {
		return
	}
	line := a.settings.TerminalShell
	*test = shellTestState{run: test.run + 1, line: line, running: true}
	run := test.run
	command, err := chosenShell(line)
	finish := func(err error) {
		if test.run != run {
			return
		}
		test.running, test.done, test.problem = false, true, ""
		if err != nil {
			test.problem = safeError(err)
		} else {
			// Should it fail later on, that is news again.
			a.term.shellTold = ""
		}
	}
	if err != nil {
		finish(err)
		redraw()
		return
	}
	redraw()
	go func() {
		defer a.recoverBackground()
		err := tryShell(context.Background(), command)
		a.updateChanged(func() bool { finish(err); return true })
	}()
}

// chooseShellFile is the native file chooser, a seam for tests.
var chooseShellFile = func(options mygo.OpenDialogOptions) ([]string, error) { return mygo.Dialog.Open(options) }

func (a *app) browseShell() {
	options := mygo.OpenDialogOptions{Parent: a.window, Title: tr("Choose a shell"), ButtonLabel: tr("Choose")}
	if command, err := chosenShell(a.settings.TerminalShell); err == nil && len(command) > 0 {
		options.DefaultPath = filepath.Dir(command[0])
	}
	go func() {
		defer a.recoverBackground()
		paths, err := chooseShellFile(options)
		a.updateChanged(func() bool {
			if err != nil {
				a.notifyTranslated("error", tr("Choose a shell"), safeError(err))
			} else if len(paths) > 0 {
				a.settings.TerminalShell = paths[0]
				a.settingsChanged()
			}
			return true
		})
	}()
}

// shellSetting is the row of the shell, with its test.
func (a *app) shellSetting() {
	settings, test := &a.settings, &a.settingsUI.shellTest
	shells := installedShells()
	settingRow("Default shell", "The program new local terminals start. Choose one that was found, or type a path or a command, such as wsl.exe -d Ubuntu fish. Empty uses the system's shell, and so does one that does not start.", func() {
		field := ui.Combobox(bindFunc(func() string { return settings.TerminalShell }, func(v string) {
			settings.TerminalShell = v
			a.settingsChanged()
		}), func() []string { return shells })
		field.Label(tr("Default shell")).Placeholder(trf("System default: %s", terminalDefaultShellName())).Style(s.Grow(1), s.MinWidth(180))
		recordedInput(sunken(field.Element))
		iconButton("Choose a shell", "Choose the program's file", folderOpenIcon, nil, a.browseShell)
		iconButton("Test the shell", "Start it once to see whether it works", playIcon, liveBool(func() bool { return test.running }), a.testShell)
	})
	ui.DynamicOn(live(func() shellTestState {
		if test.line != settings.TerminalShell {
			return shellTestState{}
		}
		return *test
	}), func(now shellTestState) {
		if !now.running && !now.done {
			return
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(0, 0, 4, 170)).Role(ui.RoleStatus).Children(func() {
			switch {
			case now.running:
				ui.Spinner().Style(s.TextColor(s.Palette.TextMuted)).Label(tr("Starting the shell…"))
				settingsNote(tr("Starting the shell…"), 1)
			case now.problem != "":
				ui.Icon(errorIcon).Style(s.FontSize(14), s.NoShrink(true), s.TextColor(s.Palette.Danger))
				settingsNote(now.problem+" "+tr("New terminals open the system's shell instead."), 1).Style(s.TextColor(s.Palette.Danger), s.MinWidth(0))
			default:
				ui.Icon(checkCircleIcon).Style(s.FontSize(14), s.NoShrink(true), s.TextColor(s.Palette.Success))
				settingsNote(tr("It works. New terminals start it."), 1).Style(s.TextColor(s.Palette.Success), s.MinWidth(0))
			}
		})
	})
}
