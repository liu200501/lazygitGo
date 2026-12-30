package app

import (
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A custom theme's terminal has the user's colors, and readable ones for the rest.
func TestCustomThemeTerminalColors(t *testing.T) {
	setting := normalizeCustomTheme(customThemeSetting{Base: "dark", Colors: map[string]string{"background": "#101010"},
		Terminal: map[string]string{"blue": "#ABCDEF", "bogus": "#ffffff", "red": "nope"}})
	if len(setting.Terminal) != 1 || setting.Terminal["blue"] != "#abcdef" {
		t.Fatalf("kept %v", setting.Terminal)
	}
	settings := appSettings{Theme: customThemeValue("Mine"), TerminalFollowTheme: true,
		CustomThemes: []namedCustomTheme{{Name: "Mine", customThemeSetting: setting}}}
	th, _ := terminalSchemes(settings)
	if formatCustomAccent(th.Palette[4]) != "#abcdef" || th.Palette[1] != herdrGraphite.Palette[1] || formatCustomAccent(th.Background) != "#101010" {
		t.Fatalf("blue %v, red %v on %v", th.Palette[4], th.Palette[1], th.Background)
	}
	before := themeSignature(settings)
	// A light terminal in a dark theme gets dark text and colors.
	setting.Terminal = map[string]string{"background": "#ffffff"}
	settings.CustomThemes[0].customThemeSetting = setting
	if themeSignature(settings) == before {
		t.Error("open terminals are not told of the change")
	}
	th, _ = terminalSchemes(settings)
	if colorContrastRatio(th.Foreground, th.Background) < terminalTextContrast || th.Palette[4] != herdrPaper.Palette[4] {
		t.Errorf("text %v and blue %v on white", th.Foreground, th.Palette[4])
	}
}

func TestThemeEditorSetsTerminalColors(t *testing.T) {
	h := menuTestApp(t)
	copied := h.app.customThemeFrom("Dracula", themeChoices["Dracula"].build())
	if len(copied.Terminal) != 16 || copied.Terminal["magenta"] != "#ff79c6" {
		t.Fatalf("copied from Dracula: %v", copied.Terminal)
	}
	copied.Terminal["blue"] = "#abcdef"
	h.app.settings.CustomThemes = []namedCustomTheme{{Name: "Mine", customThemeSetting: copied}}
	h.app.settings.Theme = customThemeValue("Mine")
	h.app.openThemeEditor()
	h.refresh()
	for _, label := range []string{"Terminal colors", "Terminal text", "ANSI blue", "Bright white", "#abcdef"} {
		if !h.tester.HasText(label) {
			t.Errorf("the editor has no %q", label)
		}
	}
	if theme, problem := h.app.validateThemeJSON(`{"name":"Mine","base":"dark","colors":{"text":"#ffffff"},"terminal":{"blue":"#ABCDEF"}}`); problem != "" || theme.Terminal["blue"] != "#abcdef" {
		t.Errorf("JSON: %q %v", problem, theme.Terminal)
	}
	if _, problem := h.app.validateThemeJSON(`{"name":"Mine","base":"dark","colors":{"text":"#ffffff"},"terminal":{"bleu":"#ABCDEF"}}`); problem == "" {
		t.Error("an unknown terminal color was taken")
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		h.tester.Scroll(ui.Point{X: 450, Y: 450}, 0, 2250)
		h.refresh()
		saveScreenshot(t, dir, "theme-terminal", h.tester)
	}
}
