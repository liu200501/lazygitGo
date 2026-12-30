package app

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

func stubEditorFormatter(t *testing.T, run func(rule editorFormatter, input string) (string, error)) {
	t.Helper()
	original := runEditorFormatter
	runEditorFormatter = func(rule editorFormatter, _, _, input string) (string, error) { return run(rule, input) }
	t.Cleanup(func() { runEditorFormatter = original })
}

func TestEditorFormattersAreNormalized(t *testing.T) {
	kept := normalizeEditorFormatters([]editorFormatter{
		{Files: ".ts  .tsx", Command: " prettier ", OnSave: "sometimes", Use: "x"},
		{Files: ".py"}, {Command: "x"}, {Files: ".md", Use: editorFormatterOff},
	})
	if len(kept) != 2 || kept[0] != (editorFormatter{Files: ".ts, .tsx", Command: "prettier"}) || kept[1].Use != editorFormatterOff {
		t.Fatalf("kept %+v", kept)
	}
	for _, preset := range editorFormatterPresets {
		if err := preset.rule.normalized().check(); err != nil {
			t.Errorf("%s: %v", preset.name, err)
		}
	}
	for _, bad := range []editorFormatter{{Command: "x"}, {Files: ".go"}, {Files: ".go", Command: `x "`}} {
		if bad.check() == nil {
			t.Errorf("%+v was taken", bad)
		}
	}
	if got := formatterProgramName(`"C:/Program Files/x/Ruff.cmd" format`); got != "Ruff" {
		t.Fatalf("name = %q", got)
	}
}

func TestFirstMatchingFormatterIsUsed(t *testing.T) {
	var ran []string
	stubEditorFormatter(t, func(rule editorFormatter, input string) (string, error) {
		ran = append(ran, rule.Command)
		return strings.ToUpper(input), nil
	})
	h, stored := openTabsForTest(t, map[string]string{"a.txt": "a\n", "b.md": "b\n"}, "a.txt", "b.md")
	h.app.settings.EditorFormatters = []editorFormatter{
		{Files: ".txt", Command: "needs-config", Requires: "missing.json"},
		{Files: ".txt", Command: "first", OnSave: editorFormatterOnSaveAlways},
		{Files: ".txt, .md", Command: "second"},
	}
	text, markdown := h.app.code.documents["a.txt"], h.app.code.documents["b.md"]
	if !h.app.codeFormatsOnSave(text) || h.app.codeFormatsOnSave(markdown) {
		t.Fatal("the rule's choice for saving is not followed")
	}
	h.app.settings.EditorFormatOnSave = true
	if !h.app.codeFormatsOnSave(markdown) {
		t.Fatal("a rule without a choice does not follow the setting")
	}
	text.state.Buffer.Edit(replaceTextEdits("a\n", 0, "ab\n")...)
	h.app.saveCodeDocumentByUser(text)
	h.waitFor(t, "formatting on save", func() bool { return stored["a.txt"] == "AB\n" })
	if len(ran) != 1 || ran[0] != "first" {
		t.Fatalf("ran %v", ran)
	}
	h.app.settings.EditorFormatters[1].Use = editorFormatterOff
	h.app.formatCodeDocument(text)
	h.refresh()
	if len(ran) != 1 {
		t.Fatal("a file not to be formatted was")
	}
}

func TestFormatterFailingOnSaveIsToldOnce(t *testing.T) {
	fails := true
	stubEditorFormatter(t, func(_ editorFormatter, input string) (string, error) {
		if fails {
			return "", errors.New("SyntaxError: line 1")
		}
		return input, nil
	})
	h, _ := openTabsForTest(t, map[string]string{"a.txt": "a\n"}, "a.txt")
	h.app.settings.EditorFormatters = []editorFormatter{{Files: ".txt", Command: "tool", OnSave: editorFormatterOnSaveAlways}}
	document := h.app.code.documents["a.txt"]
	save := func(text string) {
		t.Helper()
		document.state.Buffer.Edit(replaceTextEdits(document.state.Buffer.String(), 0, text)...)
		sequence := document.formatSeq
		h.app.saveCodeDocumentByUser(document)
		h.waitFor(t, "the formatter", func() bool { return document.formatSeq > sequence && !document.formatting })
	}
	save("b\n")
	if !document.formatFailed || !h.tester.HasText("tool formatting failed") {
		t.Fatalf("the failure was not told: %q", h.texts())
	}
	fails = false
	save("c\n")
	if document.formatFailed {
		t.Fatal("a formatter that works again is still held as failing")
	}
}

func TestProjectFormatterIsPreferred(t *testing.T) {
	root := t.TempDir()
	write := func(name string) string {
		name = filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, nil, 0o755); err != nil {
			t.Fatal(err)
		}
		return name
	}
	write("node_modules/.bin/prettier")
	windows, near := write("node_modules/.bin/prettier.cmd"), write("web/node_modules/.bin/prettier")
	ruff, own := write(".venv/Scripts/ruff.exe"), write("tools/fmt")
	for _, test := range []struct {
		program, file string
		windows       bool
		want          string
	}{
		{"prettier", "src/deep/a.ts", true, windows}, {"prettier", "web/a.ts", false, near}, {"ruff", "a.py", true, ruff},
		{"ruff", "a.py", false, ""}, {"tools/fmt", "x/a.py", false, own}, {"../fmt", "a.py", false, ""}, {"black", "a.py", true, ""},
	} {
		if got, _ := projectFormatterProgram(test.program, filepath.Join(root, test.file), root, test.windows); got != test.want {
			t.Errorf("%s of %s = %q, want %q", test.program, test.file, got, test.want)
		}
	}
	if got, ok := projectFormatterProgram("prettier", filepath.Join(filepath.Dir(root), "a.ts"), root, false); ok {
		t.Fatalf("a file outside the workspace got %q", got)
	}
}

func TestRemoteFormatterRunsOnTheHost(t *testing.T) {
	h := menuTestApp(t)
	stubEditorFormatter(t, func(editorFormatter, string) (string, error) {
		t.Error("a remote file was formatted by a program of this computer")
		return "", nil
	})
	h.app.location = workspace.Location{Kind: workspace.SSH, Root: "/remote/project"}
	if _, err := h.app.formatterRuleRunner(editorFormatter{Command: "gofmt"})("/remote/project/a.go", "/remote/project", "x"); err == nil {
		t.Fatal("a formatter ran without a connection")
	}
}

// Each is written in a dialog of its own over Settings, one after another, and
// Escape puts away the dialog alone.
func TestFormattersAndSnippetsAreAddedInADialog(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	a.openEditorFormatterSettings()
	h.refresh()
	click := func(label string) {
		t.Helper()
		scrollSettingIntoView(t, h.tester, h.refresh, label)
		if err := h.tester.Click(label); err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		h.refresh()
	}
	dialog := func(title string) bool {
		_, ok := h.tester.AccessByRole(ui.RoleDialog, title)
		return ok
	}
	for _, kind := range []struct {
		name, empty string
		count       func() int
		fill        []string
	}{
		{"formatter", "No formatters yet. Add as many as you like, such as one for each kind of file.",
			func() int { return len(a.settings.EditorFormatters) }, []string{"Files to format", ".x", "Formatter command", "tool -"}},
		{"snippet", "No snippets yet. Add as many as you like.",
			func() int { return len(a.settings.EditorSnippets) }, []string{"Snippet prefix", "x", "Snippet text", "text"}},
	} {
		if !h.tester.HasText(kind.empty) {
			t.Fatalf("%s: the empty list does not say that there may be several", kind.name)
		}
		click("Add " + kind.name)
		if !dialog("Add "+kind.name) || !a.settingsUI.open {
			t.Fatalf("no dialog adds a %s", kind.name)
		}
		h.tester.Key(0, ui.KeyEscape)
		h.refresh()
		if dialog("Add "+kind.name) || !a.settingsUI.open || kind.count() != 0 {
			t.Fatalf("Escape in the %s dialog: settings open %v, %d kept", kind.name, a.settingsUI.open, kind.count())
		}
		for want := 1; want <= 2; want++ {
			click("Add " + kind.name)
			for i := 0; i < len(kind.fill); i += 2 {
				click(kind.fill[i])
				h.tester.Type(kind.fill[i+1])
				h.refresh()
			}
			click("Save " + kind.name)
			if kind.count() != want || dialog("Add "+kind.name) || !a.settingsUI.open {
				t.Fatalf("%d of %d %ss kept, settings open %v", kind.count(), want, kind.name, a.settingsUI.open)
			}
		}
		if h.tester.HasText(kind.empty) {
			t.Fatalf("the %s list says that it is empty", kind.name)
		}
	}
}

func TestEditorFormattersAreWrittenInSettings(t *testing.T) {
	h := menuTestApp(t)
	h.app.openEditorFormatterSettings()
	h.refresh()
	click := func(label string) {
		t.Helper()
		scrollSettingIntoView(t, h.tester, h.refresh, label)
		if err := h.tester.Click(label); err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		h.refresh()
	}
	click("Add formatter")
	click("Files to format")
	h.tester.Type(".py")
	h.refresh()
	click("Save formatter")
	if len(h.app.settings.EditorFormatters) != 0 || h.app.settingsUI.formatterForm.err == "" {
		t.Fatal("a formatter without a command was saved")
	}
	click("Formatter command")
	h.tester.Type("no-such-formatter-here -")
	h.refresh()
	if !h.tester.HasText("No executable found") {
		t.Fatal("a missing program is not told")
	}
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		h.finishFrames()
		saveScreenshot(t, shots, "formatter-form", h.tester)
	}
	click("Save formatter")
	if got := h.app.settings.EditorFormatters; len(got) != 1 || got[0] != (editorFormatter{Files: ".py", Command: "no-such-formatter-here -"}) {
		t.Fatalf("saved %+v", got)
	}
	h.app.settings.EditorFormatters = append(h.app.settings.EditorFormatters, editorFormatter{Files: ".md", Command: "prettier", OnSave: editorFormatterOnSaveAlways})
	h.refresh()
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		scrollSettingIntoView(t, h.tester, h.refresh, "Delete the formatter of .md")
		h.finishFrames()
		saveScreenshot(t, shots, "formatter-list", h.tester)
	}
	click("Try the formatter of .md earlier")
	if h.app.settings.EditorFormatters[0].Files != ".md" {
		t.Fatal("the rule was not moved up")
	}
	click("Delete the formatter of .md")
	if len(h.app.settings.EditorFormatters) != 1 {
		t.Fatal("the rule was not deleted")
	}
}

// TestRealFormatters runs Prettier and Ruff as a project has them installed:
// LAZYGITGO_FORMATTER_PROJECT names its folder.
func TestRealFormatters(t *testing.T) {
	root := os.Getenv("LAZYGITGO_FORMATTER_PROJECT")
	if root == "" {
		t.Skip("LAZYGITGO_FORMATTER_PROJECT is not set")
	}
	for _, test := range []struct{ preset, file, input, want string }{
		{"Prettier", "src/a b.ts", "const  x = {a:1,\n b:'é'}\n", "const x = { a: 1, b: \"é\" };\n"},
		{"Prettier", "a.md", "*  one\n*  two\n", "- one\n- two\n"},
		{"Ruff", "src/a.py", "x = {  'a':1 }\ndef f( ):\n  return x\n", "x = {\"a\": 1}\n\n\ndef f():\n    return x\n"},
	} {
		for _, preset := range editorFormatterPresets {
			if preset.name != test.preset {
				continue
			}
			file := filepath.Join(root, filepath.FromSlash(test.file))
			got, err := runEditorFormatter(preset.rule, file, root, test.input)
			if got = strings.ReplaceAll(got, "\r\n", "\n"); err != nil || got != test.want {
				t.Errorf("%s of %s = %q, %v", test.preset, test.file, got, err)
			}
			found, _ := projectFormatterProgram(strings.ToLower(test.preset), file, root, runtime.GOOS == "windows")
			t.Logf("%s ran %s", test.preset, found)
			if _, err := runEditorFormatter(preset.rule, file, root, "x = (((\n"); test.file != "a.md" && err == nil {
				t.Errorf("%s took a text that does not parse", test.preset)
			} else if err != nil {
				if strings.Contains(err.Error(), "\x1b") {
					t.Errorf("the message has terminal colors: %q", err)
				}
				t.Logf("a broken text: %v", err)
			}
		}
	}
}

func TestFormatterFormStartsFromAPreset(t *testing.T) {
	h := menuTestApp(t)
	h.app.openEditorFormatterSettings()
	h.app.openEditorFormatterForm(-1)
	h.refresh()
	scrollSettingIntoView(t, h.tester, h.refresh, "Start from")
	for _, label := range []string{"Start from", "Ruff"} {
		if err := h.tester.Click(label); err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		h.refresh()
	}
	if got := h.app.settingsUI.formatterForm.value; got.Files != ".py, .pyi" || !strings.HasPrefix(got.Command, "ruff format") {
		t.Fatalf("the form has %+v", got)
	}
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		h.finishFrames()
		saveScreenshot(t, shots, "formatter-preset", h.tester)
	}
}

func TestRemoteFormatterScriptFindsTheProjectsProgram(t *testing.T) {
	shell, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	root := filepath.ToSlash(t.TempDir())
	bin := filepath.Join(root, "web", "node_modules", ".bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "echo"), []byte("#!/bin/sh\nprintf 'own:%s' \"$*\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ dir, project, want string }{
		{root + "/web/src/deep", "1", "own:a b c"}, {root + "/web/src", "0", "a b c"}, {root + "/api", "1", "a b c"}, {root, "1", "a b c"},
		{"/elsewhere", "1", "a b c"},
	} {
		output, err := exec.Command(shell, "-c", remoteFormatterScript, "echo", test.dir, root, test.project, "a b", "c").CombinedOutput()
		if got := strings.TrimSpace(string(output)); err != nil || got != test.want {
			t.Errorf("in %s, project %s: %q, %v", test.dir, test.project, got, err)
		}
	}
}
