package app

import (
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestEditorRulersAreReadFromText(t *testing.T) {
	for text, want := range map[string][]int{
		"": nil, "80": {80}, "120, 80": {80, 120}, "80 100,80": {80, 100}, "0, -4, x, 9999, 72": {72},
	} {
		if got := parseEditorRulers(text); !slices.Equal(got, want) {
			t.Errorf("rulers of %q = %v, want %v", text, got, want)
		}
	}
}

func TestEditorSnippetsMatchTheirFiles(t *testing.T) {
	for _, test := range []struct {
		files, name string
		want        bool
	}{
		{"", "a/b.txt", true}, {".go, .ts", "a/b.go", true}, {"*.go", "b.GO", true},
		{".go", "b.gox", false}, {"Dockerfile", "x/Dockerfile", true}, {"Dockerfile", "x/Dockerfile.old", false},
	} {
		if got := (editorSnippet{Files: test.files}).matches(test.name); got != test.want {
			t.Errorf("%q for %s = %v", test.files, test.name, got)
		}
	}
}

func TestEditorSnippetsAreCheckedAndNormalized(t *testing.T) {
	for _, bad := range []editorSnippet{
		{Body: "x"}, {Prefix: "a b", Body: "x"}, {Prefix: "a"}, {Prefix: strings.Repeat("a", 65), Body: "x"},
	} {
		if _, err := bad.parse(); err == nil {
			t.Errorf("%+v was taken", bad)
		}
	}
	kept := normalizeEditorSnippets([]editorSnippet{{Prefix: " f ", Files: ".go  .ts", Body: "a\r\nb"}, {Prefix: "x"}, {Body: "x"}})
	if len(kept) != 1 || kept[0] != (editorSnippet{Prefix: "f", Files: ".go, .ts", Body: "a\nb"}) {
		t.Fatalf("kept %+v", kept)
	}
}

func TestEditorSnippetsOfTheFileAreOffered(t *testing.T) {
	h := menuTestApp(t)
	h.app.settings.EditorSnippets = []editorSnippet{
		{Prefix: "iferr", Description: "check", Files: ".go", Body: "if err != nil {\n\treturn ${1:err}\n}$0"},
		{Prefix: "iferr", Body: "second"},
		{Prefix: "log", Files: ".ts", Body: "console.log($1)"},
	}
	buffer := editor.NewBuffer("if")
	buffer.SetLanguage(editor.LanguageFor("main.go"))
	document := &codeDocument{path: "main.go", state: &editor.State{Buffer: buffer}}
	h.app.applyEditorSnippets(document)
	if len(document.state.Snippets) != 1 || !strings.HasPrefix(document.state.Snippets["iferr"].Text(), "if err") {
		t.Fatalf("snippets = %v", document.state.Snippets)
	}
	part := h.app.editorSnippetCompletions(document, editor.CompletionRequest{Prefix: "IF"})
	if len(part.items) != 2 || part.items[0].Detail != "check" || part.items[0].Snippet == nil || len(part.entries) != 2 {
		t.Fatalf("offered %+v", part.items)
	}
	if part := h.app.editorSnippetCompletions(document, editor.CompletionRequest{}); len(part.items) != 0 {
		t.Fatal("snippets were offered before anything was typed")
	}
	h.app.settings.EditorSnippets = nil
	h.app.applyEditorSnippets(document)
	if document.state.Snippets != nil {
		t.Fatal("removed snippets are still expanded")
	}
}

func TestEditorSnippetsAreWrittenInSettings(t *testing.T) {
	h := menuTestApp(t)
	h.app.openSettingsSection(settingsPageCodeEditor)
	h.refresh()
	click := func(label string) {
		t.Helper()
		scrollSettingIntoView(t, h.tester, h.refresh, label)
		if err := h.tester.Click(label); err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		h.refresh()
	}
	click("Add snippet")
	h.tester.Type("todo")
	h.refresh()
	click("Save snippet")
	if len(h.app.settings.EditorSnippets) != 0 || h.app.settingsUI.snippetForm.err == "" {
		t.Fatal("a snippet without text was saved")
	}
	click("Snippet text")
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		h.finishFrames()
		saveScreenshot(t, shots, "snippet-form", h.tester)
	}
	h.tester.Type("// TODO: $0")
	h.refresh()
	click("Save snippet")
	if got := h.app.settings.EditorSnippets; len(got) != 1 || got[0] != (editorSnippet{Prefix: "todo", Body: "// TODO: $0"}) {
		t.Fatalf("saved %+v", got)
	}
	click("Edit snippet todo")
	click("Snippet description")
	h.tester.Type("A note")
	h.refresh()
	click("Save snippet")
	if got := h.app.settings.EditorSnippets; len(got) != 1 || got[0].Description != "A note" {
		t.Fatalf("edited %+v", got)
	}
	click("Delete snippet todo")
	if len(h.app.settings.EditorSnippets) != 0 {
		t.Fatal("the snippet was not deleted")
	}
}

func TestEditorShortcutActionsAreDistinct(t *testing.T) {
	seen, labels := map[string]bool{}, map[string]bool{}
	for _, action := range editorShortcutActions() {
		if seen[action.id] || labels[action.label] {
			t.Errorf("%s (%s) is listed twice", action.id, action.label)
		}
		seen[action.id], labels[action.label] = true, true
	}
	resolution := resolveEditorShortcutOverrides(nil)
	if resolution.issue != nil {
		t.Fatal(resolution.issue)
	}
}

func TestEditorShortcutsOfTwoKeys(t *testing.T) {
	binding, err := parseEditorShortcut("ctrl+k ctrl+u")
	if err != nil || binding.ThenKey != ui.KeyU || binding.ThenMods != ui.Ctrl {
		t.Fatalf("parsed %+v, %v", binding, err)
	}
	if text := editorShortcutChord(binding); text != "ctrl+k ctrl+u" {
		t.Fatalf("written as %q", text)
	}
	if text := editorShortcutDisplay(binding); text != "Ctrl+K Ctrl+U" {
		t.Fatalf("shown as %q", text)
	}
	// On a Mac Ctrl+K alone cuts to the line's end, and chords begin with Cmd+K.
	chord := "ctrl+k ctrl+u"
	if runtime.GOOS == "darwin" {
		chord = "cmd+k cmd+u"
	}
	resolution := resolveEditorShortcutOverrides(map[string][]string{editor.SortLines.String(): {chord}})
	if resolution.issue != nil || resolution.byID[editor.SortLines.String()][0].ThenKey != ui.KeyU {
		t.Fatalf("resolved %+v, %v", resolution.byID[editor.SortLines.String()], resolution.issue)
	}
	// The app's own actions hear one key at a time.
	if resolveEditorShortcutOverrides(map[string][]string{editorShortcutFormatID: {chord}}).issue == nil {
		t.Fatal("an action of the app took two keys")
	}
}

func TestEveryEditorShortcutCanBeMovedAlone(t *testing.T) {
	for _, action := range editorShortcutActions() {
		resolution := resolveEditorShortcutOverrides(map[string][]string{action.id: {"ctrl+alt+shift+f11"}})
		if resolution.issue != nil {
			t.Errorf("%s: %v", action.label, resolution.issue)
			continue
		}
		if action.command == editor.NoCommand {
			continue
		}
		// Every default it had is taken away.
		for _, old := range editor.DefaultBindings() {
			if old.Command == action.command && !slices.ContainsFunc(resolution.native, func(b editor.Binding) bool {
				return b.Mods == old.Mods && b.Key == old.Key && b.ThenMods == old.ThenMods && b.ThenKey == old.ThenKey
			}) {
				t.Errorf("%s keeps its old key %s", action.label, editorShortcutDisplay(old))
			}
		}
	}
}

func TestEditorShortcutSettingsRecordTwoKeys(t *testing.T) {
	h := editorShortcutSettingsHarness(t, "Sort lines")
	id := editor.SortLines.String()
	recordEditorShortcutInSettings(t, h, id, 0, ui.Cmd, ui.KeyK)
	if h.app.code.shortcutFirst.Key != ui.KeyK || h.app.code.shortcutRecording != id {
		t.Fatal("the recorder does not wait for the second key")
	}
	h.tester.Key(ui.Cmd, ui.KeyU)
	h.refresh()
	want := editorShortcutChord(editor.Binding{Mods: ui.Cmd, Key: ui.KeyK, ThenMods: ui.Cmd, ThenKey: ui.KeyU})
	if got := h.app.settings.EditorKeyBindings[id]; len(got) != 1 || got[0] != want {
		t.Fatalf("recorded %v, want %s (%s)", got, want, h.app.code.shortcutError)
	}
}
