package app

import (
	"slices"
	"testing"
)

func TestEditorPresetsCanBeDeletedAndAddedBack(t *testing.T) {
	a := &app{}
	a.settings = defaultSettings()
	names := func() []string {
		var out []string
		for _, editor := range a.externalEditors() {
			out = append(out, editor.Name)
		}
		return out
	}
	a.settings.EditorCommand = editorPresets[2].Command
	a.removeEditorPreset(editorPresets[2])
	if got := names(); !slices.Equal(got, []string{"VS Code", "Neovim"}) {
		t.Fatalf("after deleting Zed: %v", got)
	}
	if a.settings.EditorCommand != builtInEditorCommand {
		t.Fatalf("deleting the chosen editor left %q", a.settings.EditorCommand)
	}
	// Its name is free again, and stays so across a restart.
	own := []editorPreset{{Name: "Zed", Command: "zeditor {{filename}}"}}
	if got := normalizeExternalEditors(own, a.settings.RemovedEditorPresets...); !slices.Equal(got, own) {
		t.Fatalf("a deleted preset's name was still taken: %v", got)
	}
	a.settings.ExternalEditors = own
	a.removeEditorPreset(own[0])
	if got := names(); !slices.Equal(got, []string{"VS Code", "Neovim"}) {
		t.Fatalf("after deleting the added editor: %v", got)
	}
	a.removeEditorPreset(editorPresets[0])
	if a.allEditorPresets()[0].Command != builtInEditorCommand {
		t.Fatal("the built-in editor must not be deletable")
	}
}

func TestExplorerFileMenuOffersBothEditors(t *testing.T) {
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"main.go": "package main\n"})
	h.rightClick(t, "Open main.go")
	for _, label := range []string{"Open in built-in editor", "Open in editor"} {
		if !h.tester.HasText(label) {
			t.Fatalf("the file menu has no %q", label)
		}
	}
}
