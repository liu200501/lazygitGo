package app

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui/editor"
)

func contrastRatio(a, b float64) float64 {
	hi, lo := math.Max(a, b), math.Min(a, b)
	return (hi + 0.05) / (lo + 0.05)
}

// Every built-in theme's code colors must stay readable on its own page.
func TestBuiltInSyntaxColorsAreReadableOnTheirPage(t *testing.T) {
	for _, name := range themeNames {
		if name == "System" {
			continue
		}
		page := themeChoices[name].build()
		named := themeSyntax[name]
		if named == nil && !page.Dark {
			t.Errorf("%s: light theme has no code palette", name)
			continue
		}
		colors := effectiveSyntaxColors(named, page)
		background := colorBrightness(page.Background)
		for _, field := range syntaxFields {
			color, _ := parseCustomAccent(colors[field.key])
			// Official dark palettes are kept as their authors made them, a little
			// under AA at worst; the light ones are ours and meet it.
			need := 4.0
			if !page.Dark {
				need = 4.5
			}
			if field.key == "comment" {
				need = 3.0
			}
			if got := contrastRatio(colorBrightness(color), background); got < need {
				t.Errorf("%s: %s %s has contrast %.2f on %s, want at least %.1f", name, field.key, colors[field.key], got, formatCustomAccent(page.Background), need)
			}
		}
	}
}

func TestSyntaxPaletteSelectionAndCustomColors(t *testing.T) {
	h := menuTestApp(t)
	h.app.settings.Theme = "Dracula"
	if got := h.app.syntaxTheme().Tokens[editor.TokenKeyword].Color; formatCustomAccent(got) != "#ff79c6" {
		t.Fatalf("Dracula keyword %s", formatCustomAccent(got))
	}
	if h.app.syntaxTheme() != h.app.syntaxTheme() {
		t.Fatal("the code theme must be the same value while the palette is")
	}
	h.app.settings.CustomThemes = []namedCustomTheme{{Name: "Mine", customThemeSetting: customThemeSetting{
		Base: "dark", Colors: map[string]string{"background": "#101010"}, Syntax: map[string]string{"keyword": "#112233", "bogus": "#ffffff"},
	}}}
	h.app.settings.CustomThemes = normalizeCustomThemes(h.app.settings.CustomThemes)
	h.app.settings.Theme = customThemeValue("Mine")
	if got := h.app.syntaxTheme().Tokens[editor.TokenKeyword].Color; formatCustomAccent(got) != "#112233" {
		t.Fatalf("custom keyword %s", formatCustomAccent(got))
	}
	if _, ok := h.app.settings.CustomThemes[0].Syntax["bogus"]; ok {
		t.Fatal("unknown code color kept")
	}
	copied := h.app.customThemeFrom("Nord", themeChoices["Nord"].build())
	if copied.Syntax["string"] != "#a3be8c" || len(copied.Syntax) != len(syntaxFields) {
		t.Fatalf("copy from Nord: %v", copied.Syntax)
	}
}
