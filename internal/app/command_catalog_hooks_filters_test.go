package app

import "testing"

// The palette reaches the hooks and each page's filter without its buttons.
func TestPaletteOpensHooksAndPageFilters(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	run := func(id string) {
		t.Helper()
		for _, spec := range hookAndFilterCommandSpecs() {
			if string(spec.ID) == id {
				spec.Run(commandContext{App: h.app})
				return
			}
		}
		t.Fatalf("no command %q", id)
	}

	run("hooks/add")
	if h.app.settingsUI.page != settingsPageHooks || !h.app.settingsUI.hookForm.gallery {
		t.Fatalf("Add a hook did not open the gallery on the Hooks page")
	}
	run("hooks/import")
	if !h.app.settingsUI.hookForm.importing || h.app.settingsUI.hookForm.gallery {
		t.Fatalf("Import hooks did not replace the gallery with the import dialog")
	}
	off := h.app.settings.HooksOff
	run("hooks/toggle")
	if h.app.settings.HooksOff == off {
		t.Fatal("Turn hooks on or off changed nothing")
	}

	h.app.workspaceTab = sectionStash
	if !h.app.pageHasFilter() || h.app.pageFilterActive() {
		t.Fatal("the Stash page should have a filter, with none in force")
	}
	run("filter/open")
	if !h.app.stashFilterState.open {
		t.Fatal("Filter this page did not open the stash filter")
	}
	h.app.workspaceTab = sectionChanges
	if h.app.pageHasFilter() {
		t.Fatal("the Changes page has no page filter command")
	}
}
