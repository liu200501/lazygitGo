package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestShellWords(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "my shells")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(folder, "fish.exe")
	if err := os.WriteFile(program, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	for line, want := range map[string][]string{
		"":                             nil,
		"  ":                           nil,
		"fish":                         {"fish"},
		"wsl.exe -d Ubuntu fish":       {"wsl.exe", "-d", "Ubuntu", "fish"},
		program:                        {program},
		program + " -l":                {program, "-l"},
		`"` + program + `" -C 'a b'`:   {program, "-C", "a b"},
		`fish --init-command "echo 1"`: {"fish", "--init-command", "echo 1"},
	} {
		if got := shellWords(line); !reflect.DeepEqual(got, want) {
			t.Errorf("%q gave %q, want %q", line, got, want)
		}
	}
	if _, err := chosenShell(filepath.Join(folder, "none")); err == nil {
		t.Error("a program that is not there was taken")
	}
	if _, err := chosenShell(folder); err == nil {
		t.Error("a folder was taken for a program")
	}
}

// bashHere is a bash that is not the system's shell here.
func bashHere(t *testing.T) string {
	t.Helper()
	bash := gitBash()
	if runtime.GOOS != "windows" {
		bash, _ = exec.LookPath("bash")
	}
	if bash == "" {
		t.Skip("no bash here")
	}
	return bash
}

// quitter is a program that ends at once.
func quitter(t *testing.T) string {
	t.Helper()
	name := "false"
	if runtime.GOOS == "windows" {
		name = "whoami.exe"
	}
	path, err := exec.LookPath(name)
	if err != nil {
		t.Skip(err)
	}
	return path
}

// The shell of Settings starts, in the terminal's folder and saying where it
// is. One that is missing, is no program or ends at once gives way to the
// system's.
func TestTerminalsStartTheChosenShell(t *testing.T) {
	broken := filepath.Join(t.TempDir(), "broken.exe")
	if err := os.WriteFile(broken, []byte("not a program"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, keep := range []bool{true, false} {
		for name, shell := range map[string]string{"bash": bashHere(t), "missing": "no-such-shell-here", "broken": broken, "quits": quitter(t)} {
			t.Run(fmt.Sprintf("%s keep=%t", name, keep), func(t *testing.T) {
				data, _ := keptTerminalFolders(t)
				s, tt, updated := newShellTester(t, repository.Snapshot{})
				s.pathUserData, s.settings.KeepTerminals, s.settings.TerminalShell = data, keep, shell
				s.pushSettings(s.activeApp())
				s.showTerminals()
				a := s.terminals.space(freeTerminalsRoot).tab.app
				works := name == "bash"
				terminalsWait(t, tt, updated, "the shell", func() bool {
					time.Sleep(20 * time.Millisecond)
					if len(a.term.sessions) != 1 {
						return false
					}
					now := &a.term.sessions[0]
					return now.pane != nil && now.ended == "" && !now.loading && now.chosenShell == works && now.pane.Text() != ""
				})
				pane := a.term.sessions[0].pane
				word := "echo chosen$((40+2))\r"
				want := "chosen42"
				if !works {
					word, want = "echo sys''tem\r", "sys"
				}
				pane.Send([]byte(word))
				terminalsWait(t, tt, updated, "its answer", func() bool {
					time.Sleep(20 * time.Millisecond)
					return strings.Contains(pane.Text(), want)
				})
				if works && runtime.GOOS == "windows" {
					home, _ := os.UserHomeDir()
					terminalsWait(t, tt, updated, "its folder", func() bool {
						time.Sleep(20 * time.Millisecond)
						return sameFolder(terminalReportedDir(&a.term.sessions[0]), home)
					})
				}
				if told := a.term.shellTold == shell; told == works {
					t.Fatalf("told of a problem: %t", told)
				}
				if got := a.term.sessions[0].shell; !works && !strings.EqualFold(got, terminalDefaultShellName()) {
					t.Fatalf("the terminal is called %q", got)
				}
				for len(a.term.sessions) > 0 {
					a.closeTerminalAt(0)
				}
			})
		}
	}
}

func TestTryShell(t *testing.T) {
	for name, line := range map[string]string{"system": "", "bash": bashHere(t)} {
		command, err := chosenShell(line)
		if err != nil {
			t.Fatal(err)
		}
		if err := tryShell(context.Background(), command); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if runtime.GOOS != "windows" {
		if err := tryShell(context.Background(), []string{quitter(t)}); err == nil {
			t.Error("a program that ends at once passed")
		}
	}
}

func TestShellSettingIsTested(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	answer := make(chan error)
	original := tryShell
	tryShell = func(context.Context, []string) error { return <-answer }
	t.Cleanup(func() { tryShell = original })
	a.openSettingsSection(settingsPageTerminal)
	h.refresh()
	shot := func(name string) {
		if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
			saveScreenshot(t, dir, name, h.tester)
		}
	}
	press := func(want string) {
		t.Helper()
		if err := h.tester.Click("Test the shell"); err != nil {
			t.Fatal(err)
		}
		h.waitFor(t, want, func() bool { h.refresh(); return h.tester.HasText(want) })
	}
	press("Starting the shell…")
	answer <- nil
	h.waitFor(t, "the good news", func() bool { h.refresh(); return h.tester.HasText("It works. New terminals start it.") })
	shot("shell-works")
	press("Starting the shell…")
	answer <- errors.New("no luck")
	h.waitFor(t, "the bad news", func() bool {
		h.refresh()
		return h.tester.HasText("no luck New terminals open the system's shell instead.")
	})
	a.settings.TerminalShell = "no-such-shell-here"
	h.refresh()
	if h.tester.HasText("no luck New terminals open the system's shell instead.") {
		t.Fatal("the result of another shell stays")
	}
	press("no-such-shell-here was not found, or is no program. New terminals open the system's shell instead.")
	shot("shell-missing")
}
