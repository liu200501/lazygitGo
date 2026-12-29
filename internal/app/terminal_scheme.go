package app

import (
	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The terminals' colors: the page and the text of the app's theme, and the 16
// colors of programs that go with it. Themes known elsewhere have their own,
// from Ghostty; the others have those of herdr (herdr-app, src/settings.rs).

// herdrGraphite is for dark pages.
var herdrGraphite = terminal.Theme{
	Background: s.Hex("#17191d"), Foreground: s.Hex("#d2d4d9"), Selection: s.Hex("#394454"),
	Palette: [16]s.Color{
		s.Hex("#45484f"), s.Hex("#dc8c95"), s.Hex("#a6bd91"), s.Hex("#d8be87"),
		s.Hex("#96b2d7"), s.Hex("#b5a2ce"), s.Hex("#8cbdc3"), s.Hex("#d2d4d9"),
		s.Hex("#818793"), s.Hex("#f0a5ad"), s.Hex("#bad5a2"), s.Hex("#ead2a1"),
		s.Hex("#b0cbef"), s.Hex("#cbb7e6"), s.Hex("#a4d5db"), s.Hex("#f0f0f2"),
	},
}

// herdrPaper is for light pages. Its bright white is ink, which programs write
// strong text in.
var herdrPaper = terminal.Theme{
	Background: s.Hex("#ffffff"), Foreground: s.Hex("#25272c"), Selection: s.Hex("#cfdcf5"), Cursor: s.Hex("#25272c"),
	Palette: [16]s.Color{
		s.Hex("#25272c"), s.Hex("#c62a2a"), s.Hex("#1a7f37"), s.Hex("#8f5d00"),
		s.Hex("#1f62d0"), s.Hex("#7a45c8"), s.Hex("#0f6f74"), s.Hex("#5f6068"),
		s.Hex("#7b7e87"), s.Hex("#d1242f"), s.Hex("#1f883d"), s.Hex("#9a6700"),
		s.Hex("#0969da"), s.Hex("#8250df"), s.Hex("#1b7c83"), s.Hex("#111214"),
	},
}

// herdrInk is for the blue-black page of GitHub Dark, near to its own.
var herdrInk = [16]s.Color{
	s.Hex("#414b5a"), s.Hex("#e58c9a"), s.Hex("#89c5aa"), s.Hex("#d9be82"),
	s.Hex("#91b6ee"), s.Hex("#b9a0e2"), s.Hex("#85c4d0"), s.Hex("#cdd6e4"),
	s.Hex("#7f91a7"), s.Hex("#f5a5b2"), s.Hex("#a5dec3"), s.Hex("#edd39c"),
	s.Hex("#accbfa"), s.Hex("#d0b7f4"), s.Hex("#a0dce5"), s.Hex("#f0f5fc"),
}

// ghosttyPalettes names Ghostty's version of a theme.
var ghosttyPalettes = map[string]string{
	"Ayu Mirage":           "Ayu Mirage",
	"Catppuccin Frappé":    "Catppuccin Frappe",
	"Catppuccin Macchiato": "Catppuccin Macchiato",
	"Catppuccin Mocha":     "Catppuccin Mocha",
	"Dracula":              "Dracula",
	"GitHub Light":         "GitHub Light Default",
	"Gruvbox Dark":         "Gruvbox Dark",
	"Nord":                 "Nord",
	"One Dark":             "Atom One Dark",
	"Rosé Pine":            "Rose Pine",
	"Tokyo Night":          "TokyoNight Night",
	"Tokyo Night Storm":    "TokyoNight Storm",
}

// The least contrast of a terminal's text and of the colors of programs with
// the page. Some themes have a blue too dark to read.
const (
	terminalTextContrast  = 4.5
	terminalColorContrast = 3
)

// herdrPalette has the colors for a dark or a light page.
func herdrPalette(dark bool) [16]s.Color {
	if dark {
		return herdrGraphite.Palette
	}
	return herdrPaper.Palette
}

// terminalPaletteOf has the 16 colors of a theme by its name.
func terminalPaletteOf(name string, dark bool) [16]s.Color {
	if name == "GitHub Dark" {
		return herdrInk
	}
	if known, ok := ghosttyPalettes[name]; ok {
		if th, err := terminal.GhosttyTheme(known); err == nil {
			return th.Palette
		}
	}
	return herdrPalette(dark)
}

// terminalSchemeOn are the colors of a terminal on the page of a theme.
func terminalSchemeOn(name string, page *ui.Theme) *terminal.Theme {
	th := &terminal.Theme{Background: page.Background, Selection: page.Selection, Palette: terminalPaletteOf(name, page.Dark)}
	strongest := s.Hex("#000000")
	if page.Dark {
		strongest = s.Hex("#ffffff")
	}
	th.Foreground = readableOn(page.Text, page.Background, strongest, terminalTextContrast)
	// Black is a background more often than text, and stays as it is.
	for i := 1; i < len(th.Palette); i++ {
		th.Palette[i] = readableOn(th.Palette[i], page.Background, strongest, terminalColorContrast)
	}
	return th
}

// readableOn moves a color toward the strongest there is on a page, no further
// than it takes to have the contrast.
func readableOn(color, page, strongest s.Color, least float64) s.Color {
	for step := range 21 {
		if c := color.Mix(strongest, float32(step)/20); schemeContrast(c, page) >= least {
			return c
		}
	}
	return strongest
}

// schemeContrast is the contrast of two colors, from 1 to 21, as WCAG has it.
func schemeContrast(a, b s.Color) float64 {
	x, y := colorBrightness(a), colorBrightness(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

// terminalSchemes are the terminal's colors in light and in dark windows, which
// differ only for the theme that follows the system.
func terminalSchemes(settings appSettings) (light, dark *terminal.Theme) {
	if !settings.TerminalFollowTheme {
		return &herdrGraphite, &herdrGraphite
	}
	if i := customThemeIndex(settings.CustomThemes, settings.Theme); i >= 0 {
		th := customTerminalScheme(settings.CustomThemes[i].customThemeSetting)
		return th, th
	}
	if profile, ok := themeProfiles[settings.Theme]; ok {
		th := profile.terminalTheme()
		return th, th
	}
	return terminalSchemeOn(settings.Theme, themeForSettings(settings, false)), terminalSchemeOn(settings.Theme, themeForSettings(settings, true))
}

// applyTerminalScheme gives the session's terminal the colors, the font and the
// mouse of the settings, when those changed.
func (a *app) applyTerminalScheme(session *terminalSessionState) {
	a.applyTerminalMouse(session)
	a.applyTerminalFont(session)
	if session == nil || session.pane == nil {
		return
	}
	light, dark := terminalSchemes(a.settings)
	if scheme := [2]terminal.Theme{*light, *dark}; session.scheme != scheme || session.schemePane != session.pane {
		session.scheme, session.schemePane = scheme, session.pane
		session.pane.SetTheme(light, dark)
	}
}
