package app

import (
	"image/png"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

// A command added to the command line belongs in the dialog too, and the lines
// it gives to copy are ones the command takes.
func TestCommandLineDialogHasEveryCommand(t *testing.T) {
	commands := slices.Concat(terminalCommands, windowCommands)
	shown := map[string]bool{}
	for _, group := range commandLineGroups() {
		words := []string{group.title, group.note}
		for _, entry := range group.entries {
			words = append(words, entry.does)
			if entry.command == "" {
				continue
			}
			shown[entry.command] = true
			at := slices.IndexFunc(commands, func(c cliCommand) bool { return c.name == entry.command })
			if at < 0 {
				t.Errorf("%q is no command", entry.command)
				continue
			}
			// A quoted text is one word.
			var args []string
			for i, part := range strings.Split(entry.args, `"`) {
				if i%2 == 1 {
					args = append(args, part)
				} else {
					args = append(args, strings.Fields(part)...)
				}
			}
			if _, err := commands[at].read(args); err != nil {
				t.Errorf("%s: %v", entry.line(), err)
			}
		}
		for _, choice := range i18n.Choices[1:] {
			for _, word := range words {
				if i18n.Catalog(choice.Code)[word] == "" {
					t.Errorf("%s lacks %q", choice.Code, word)
				}
			}
		}
	}
	for _, command := range commands {
		if !shown[command.name] {
			t.Errorf("the dialog does not tell of %q", command.name)
		}
	}
}

func TestHomeOpensTheCommandLineDialog(t *testing.T) {
	s, tt, _ := newShellTester(t, repository.Snapshot{Root: "/work/project"})
	tt.Resize(1200, 800)
	frames := func() {
		for range 4 {
			redraw()
			tt.Frame()
		}
	}
	shot := func(name string) {
		if dir := os.Getenv("COMMAND_LINE_SHOTS"); dir != "" {
			f, err := os.Create(dir + "/" + name + ".png")
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
		}
	}
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		frames()
	}
	has := func(label string, want bool) {
		t.Helper()
		if _, ok := tt.Find(label); ok != want {
			t.Fatalf("%q shown: %v, want %v: %q", label, ok, want, tt.Texts())
		}
	}
	modalMotionEnabled = false
	defer func() { modalMotionEnabled = true }()
	frames()
	shot("home")
	click("Command line")
	has("lazygitgo ~/work/project", true)
	shot("open")
	click("Coding agents")
	has("lazygitgo agent list", true)
	has("lazygitgo ~/work/project", false)
	shot("agents")
	click("Copy lazygitgo agent list")
	if got := tt.Clipboard(); got != "lazygitgo agent list" {
		t.Fatalf("copied %q", got)
	}
	s.activeApp().commandLine.filter = "split right"
	frames()
	has("lazygitgo pane split --direction right", true)
	has("lazygitgo tab list", false)
	shot("search")
	s.activeApp().commandLine.filter = "nothing like this"
	frames()
	has("No command matches nothing like this", true)
	tt.Key(0, ui.KeyEscape)
	frames()
	if s.activeApp().commandLine.open {
		t.Fatal("Escape left the dialog open")
	}
}
