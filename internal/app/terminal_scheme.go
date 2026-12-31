package app

import (
	"math"
	"strings"

	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The terminals' colors: the page and the text of the app's theme, and the 16
// colors of programs that go with it. Themes known elsewhere have their own,
// from Ghostty; the others have those of herdr (herdr-app, src/settings.rs).

// The 1.1.2 terminal followed the toolkit's own fixed dark/light schemes when
// the app theme was followed. Newer MyGo versions changed those defaults, so
// keep the original VS Code dark palette and #18181b page explicitly.
func terminalLegacyLightTheme() *terminal.Theme {
	return &terminal.Theme{
		Foreground: s.Hex("#18181b"),
		Background: s.Hex("#ffffff"),
		Palette: [16]s.Color{
			s.Hex("#000000"), s.Hex("#cd3131"), s.Hex("#00bc00"), s.Hex("#949800"),
			s.Hex("#0451a5"), s.Hex("#bc05bc"), s.Hex("#0598bc"), s.Hex("#555555"),
			s.Hex("#666666"), s.Hex("#cd3131"), s.Hex("#14ce14"), s.Hex("#b5ba00"),
			s.Hex("#0451a5"), s.Hex("#bc05bc"), s.Hex("#0598bc"), s.Hex("#a5a5a5"),
		},
	}
}

func terminalLegacyDarkTheme() *terminal.Theme {
	return &terminal.Theme{
		Foreground: s.Hex("#f4f4f5"),
		Background: s.Hex("#18181b"),
		Palette: [16]s.Color{
			s.Hex("#000000"), s.Hex("#cd3131"), s.Hex("#0dbc79"), s.Hex("#e5e510"),
			s.Hex("#2472c8"), s.Hex("#bc3fbc"), s.Hex("#11a8cd"), s.Hex("#e5e5e5"),
			s.Hex("#666666"), s.Hex("#f14c4c"), s.Hex("#23d18b"), s.Hex("#f5f543"),
			s.Hex("#3b8eea"), s.Hex("#d670d6"), s.Hex("#29b8db"), s.Hex("#ffffff"),
		},
	}
}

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

// The least contrast of a terminal's text, and of the 16 colors, with the page.
// Some themes have a blue too dark to read, or a yellow too light.
const terminalTextContrast = 4.5

// terminalCellContrast is the least contrast of any text with what is behind it,
// whichever colors a program gives them: white on a pale block, faint text.
const terminalCellContrast = 3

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
	if !page.Dark {
		// Programs write strong text in bright white, which is ink on paper.
		th.Palette[15] = th.Foreground.Mix(strongest, 0.4)
	}
	readableScheme(th, strongest)
	return th
}

// readableScheme gives the 16 colors the contrast of text, and selected text
// that with the selection. Black is a background more often than text, and
// stays as it is.
func readableScheme(th *terminal.Theme, strongest s.Color) {
	for range 20 {
		under := th.Background.Mix(s.RGB(th.Selection.R, th.Selection.G, th.Selection.B), float32(th.Selection.A)/255)
		if schemeContrast(th.Foreground, under) >= terminalTextContrast {
			break
		}
		th.Selection = under.Mix(th.Background, 0.1)
	}
	for i := 1; i < len(th.Palette); i++ {
		th.Palette[i] = readableOn(th.Palette[i], th.Background, strongest, terminalTextContrast)
	}
}

// readableOn makes a color lighter on a dark page or darker on a light one, no
// further than it takes to have the contrast. It keeps its hue, and stays as
// strong a color: mixed with white, a red would turn to pink.
func readableOn(color, page, strongest s.Color, least float64) s.Color {
	if schemeContrast(color, page) >= least {
		return color
	}
	hue, saturation, lightness := hslOf(color)
	end := 0.0
	if strongest.R > 0 {
		end = 1
	}
	for step := 1; step <= 50; step++ {
		c := colorOfHSL(hue, saturation, lightness+(end-lightness)*float64(step)/50)
		if schemeContrast(c, page) >= least {
			return c
		}
	}
	return strongest
}

// hslOf is a color's hue in degrees, and its saturation and lightness up to 1.
func hslOf(c s.Color) (hue, saturation, lightness float64) {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	high, low := max(r, g, b), min(r, g, b)
	lightness = (high + low) / 2
	d := high - low
	if d == 0 {
		return 0, 0, lightness
	}
	saturation = d / (1 - math.Abs(2*lightness-1))
	switch high {
	case r:
		hue = math.Mod((g-b)/d+6, 6)
	case g:
		hue = (b-r)/d + 2
	default:
		hue = (r-g)/d + 4
	}
	return hue * 60, saturation, lightness
}

func colorOfHSL(hue, saturation, lightness float64) s.Color {
	part := func(n float64) uint8 {
		k := math.Mod(n+hue/30, 12)
		v := lightness - saturation*min(lightness, 1-lightness)*max(-1, min(k-3, 9-k, 1))
		return uint8(math.Round(min(max(v, 0), 1) * 255))
	}
	return s.RGB(part(0), part(8), part(4))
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
		if strings.TrimSpace(settings.TerminalLightTheme) == "" && strings.TrimSpace(settings.TerminalDarkTheme) == "" {
			return &herdrGraphite, &herdrGraphite
		}
		lightName := strings.TrimSpace(settings.TerminalLightTheme)
		if lightName == "" {
			lightName = defaultTerminalLightTheme
		}
		darkName := strings.TrimSpace(settings.TerminalDarkTheme)
		if darkName == "" {
			darkName = defaultTerminalDarkTheme
		}
		return terminalThemeByName(lightName, false), terminalThemeByName(darkName, true)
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
	key := a.terminalThemeKey()
	if session.themeKey == key {
		return
	}
	if a.settings.TerminalFollowTheme {
		session.pane.SetTheme(terminalLegacyLightTheme(), terminalLegacyDarkTheme())
	} else {
		light, dark := a.terminalThemes()
		session.pane.SetTheme(light, dark)
	}
	session.themeKey = key
	session.fixedDark = !a.settings.TerminalFollowTheme
}
