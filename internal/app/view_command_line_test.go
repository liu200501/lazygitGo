package app

import (
	"image/png"
	"os"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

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
	// lists tells whether the document has a line of its own that says line.
	lists := func(line string, want bool) {
		t.Helper()
		if got := slices.Contains(strings.Split(s.activeApp().commandLine.doc.Markdown(), "\n"), line); got != want {
			t.Fatalf("%q listed: %v, want %v", line, got, want)
		}
	}
	// clickOn clicks what the document says.
	clickOn := func(words string) {
		t.Helper()
		doc := s.activeApp().commandLine.doc
		before, _, found := strings.Cut(doc.Text().String(), words)
		from := utf8.RuneCountInString(before)
		rects, ok := doc.RangeRects(from, from+utf8.RuneCountInString(words))
		if !found || !ok || len(rects) == 0 {
			t.Fatalf("%q is not to be seen", words)
		}
		shown, ok := tt.Find("Commands")
		if !ok {
			t.Fatal("the document is not shown")
		}
		tt.ClickAt(ui.Point{X: shown.X + rects[0].X + rects[0].W/2, Y: shown.Y + rects[0].Y + rects[0].H/2})
		frames()
	}
	modalMotionEnabled = false
	defer func() { modalMotionEnabled = true }()
	frames()
	shot("home")
	click("Command line")
	lists("lazygitgo ~/work/project", true)
	shot("open")
	click("Coding agents")
	lists("lazygitgo agent list", true)
	lists("lazygitgo ~/work/project", false)
	shot("agents")
	clickOn("List the agents and what each is doing")
	if got := tt.Clipboard(); strings.Contains(got, "lazygitgo") {
		t.Fatalf("a sentence copied %q", got)
	}
	clickOn("lazygitgo agent list")
	shot("copied")
	if got := tt.Clipboard(); got != "lazygitgo agent list" {
		t.Fatalf("copied %q", got)
	}
	s.activeApp().commandLine.filter = "split right"
	frames()
	lists("lazygitgo pane split --direction right", true)
	lists("lazygitgo tab list", false)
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
