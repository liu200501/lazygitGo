package app

import "testing"

// The Home page's header buttons are in this order, left to right.
func TestHomeHeaderOrdersKeyboardShortcutsBeforeTheme(t *testing.T) {
	h := menuTestApp(t)
	keys, found := h.tester.Find("Keyboard shortcuts")
	if !found {
		t.Fatal("no Keyboard shortcuts button")
	}
	theme, found := h.tester.Find("Theme")
	if !found {
		t.Fatal("no Theme button")
	}
	settings, found := h.tester.Find("Settings")
	if !found {
		t.Fatal("no Settings button")
	}
	if !(keys.X < theme.X && theme.X < settings.X) {
		t.Fatalf("header order: keyboard %v, theme %v, settings %v", keys, theme, settings)
	}
}
