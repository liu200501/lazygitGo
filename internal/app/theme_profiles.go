package app

import (
	"math"

	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A profile shares semantic colors across the workspace, code, graph and shell.
// Light syntax and muted text are adjusted for contrast on the page.
type themeProfile struct {
	// classic squares the corners of every control, as the Windows 9x look had.
	classic                                                bool
	dark                                                   bool
	background, surface, hover, pressed, border            string
	text, muted, accent, danger, warning, success          string
	keyword, typ, function, number, str, property, comment string
}

// Accents fill whole rows and buttons. Keep them softer than the small
// syntax and status marks that share their hue.
var themeProfiles = map[string]themeProfile{
	// The Grok themes are near black or white with neutral grays, over a sky of
	// stars (space.go). Chosen rows are gray and the accent marks actions.
	"Grok Light": {
		background: "#eeeeee", surface: "#f5f5f5", hover: "#e6e6e6", pressed: "#dedede", border: "#dedede",
		text: "#262626", muted: "#626262", accent: "#4a6fbd", danger: "#cd3048", warning: "#a27612", success: "#378e23",
		keyword: "#8a3fc0", typ: "#14748a", function: "#756a14", number: "#46762f", str: "#a84f1b", property: "#2f5fa8", comment: "#767676",
	},
	"Grok Dark": {
		dark:       true,
		background: "#181818", surface: "#1c1c1c", hover: "#222222", pressed: "#2a2a2a", border: "#242424",
		text: "#e1e1e1", muted: "#858585", accent: "#7aa2f7", danger: "#f7768e", warning: "#e0af68", success: "#9ece6a",
		keyword: "#c792ea", typ: "#7cc7d6", function: "#dcdcaa", number: "#b5cea8", str: "#e8a57c", property: "#9cc4f8", comment: "#6c6c6c",
	},
	"Windows 98": {
		classic:    true,
		background: "#dededb", surface: "#c0c0c0", hover: "#d2d2d2", pressed: "#adadad", border: "#808080",
		text: "#111118", muted: "#45454b", accent: "#46629c", danger: "#982929", warning: "#774700", success: "#00634e",
		keyword: "#000080", typ: "#00565b", function: "#263f80", number: "#702878", str: "#851f26", property: "#005e60", comment: "#49624a",
	},
	"Windows 98 Dark": {
		classic:    true,
		dark:       true,
		background: "#24272c", surface: "#393d44", hover: "#474d57", pressed: "#30343a", border: "#626872",
		text: "#e4e6e9", muted: "#abb2ba", accent: "#809dce", danger: "#ef8c88", warning: "#e4b870", success: "#78cbb0",
		keyword: "#93b6ff", typ: "#7bcac5", function: "#aec9ff", number: "#d4a4da", str: "#efaaa1", property: "#8fd3da", comment: "#8ca69d",
	},
	// Handheld themes take the plastic shell as the page and the buttons as the
	// accents: a red console with black keys, and a clear one over its circuit
	// board with red, blue, green and yellow buttons.
	"Handheld Clear": {
		dark:       false,
		background: "#e8eef4", surface: "#d6e0ea", hover: "#c9d6e2", pressed: "#bccbda", border: "#9fb2c4",
		text: "#1b2430", muted: "#4c5b6b", accent: "#2f66c8", danger: "#c23a30", warning: "#8a6400", success: "#1f7a3f",
		keyword: "#b3261e", typ: "#8a5a00", function: "#2057b8", number: "#7a3fb0", str: "#1f7a3f", property: "#00697a", comment: "#667587",
	},
	"GitHub Light Colorblind": {
		dark:       false,
		background: "#ffffff", surface: "#f6f8fa", hover: "#eaeef2", pressed: "#d8dee4", border: "#c5ccd4",
		text: "#1f2328", muted: "#59636e", accent: "#526f94", danger: "#bc4c00", warning: "#866000", success: "#0969da",
		keyword: "#a40e26", typ: "#825000", function: "#6639ba", number: "#0550ae", str: "#0a3069", property: "#116466", comment: "#6e7781",
	},
	"Everforest Light": {
		dark:       false,
		background: "#fdf6e3", surface: "#f3ead3", hover: "#eae1c7", pressed: "#e1d7bc", border: "#c0b79f",
		text: "#4b565c", muted: "#626b61", accent: "#60734f", danger: "#ad3f42", warning: "#88600d", success: "#526e27",
		keyword: "#a03a3f", typ: "#805409", function: "#456728", number: "#855078", str: "#516919", property: "#246866", comment: "#777e6b",
	},
	"Catppuccin Latte": {
		dark:       false,
		background: "#eff1f5", surface: "#e6e9ef", hover: "#dce0e8", pressed: "#ccd0da", border: "#bcc0cc",
		text: "#4c4f69", muted: "#62657a", accent: "#536da5", danger: "#c31b3b", warning: "#955300", success: "#29752a",
		keyword: "#7e22ce", typ: "#805400", function: "#1b57bd", number: "#9d3811", str: "#247028", property: "#066476", comment: "#76798e",
	},
	"Rosé Pine Dawn": {
		dark:       false,
		background: "#faf4ed", surface: "#fffaf3", hover: "#f2e9e1", pressed: "#dfdad9", border: "#cecacd",
		text: "#464261", muted: "#6d6784", accent: "#796687", danger: "#a64161", warning: "#925614", success: "#367369",
		keyword: "#754d89", typ: "#8c5315", function: "#286983", number: "#a33e5f", str: "#376875", property: "#4d577d", comment: "#797593",
	},
	"Cyberpunk Light": {
		dark:       false,
		background: "#f5f7ff", surface: "#e8edff", hover: "#dce4ff", pressed: "#ccd7fb", border: "#a4b5e7",
		text: "#17183b", muted: "#505580", accent: "#73639e", danger: "#c20063", warning: "#975000", success: "#006b69",
		keyword: "#b00072", typ: "#5131b5", function: "#004ccd", number: "#a03400", str: "#006664", property: "#00628c", comment: "#697396",
	},
	"GitHub Dark Dimmed": {
		dark:       true,
		background: "#22272e", surface: "#2d333b", hover: "#373e47", pressed: "#444c56", border: "#505966",
		text: "#adbac7", muted: "#929eaa", accent: "#809fbe", danger: "#f47067", warning: "#c69026", success: "#57ab5a",
		keyword: "#f47067", typ: "#eac55f", function: "#dcbdfb", number: "#6cb6ff", str: "#96d0ff", property: "#76e3ea", comment: "#82909d",
	},
	"GitHub Dark Colorblind": {
		dark:       true,
		background: "#0d1117", surface: "#161b22", hover: "#21262d", pressed: "#30363d", border: "#39424d",
		text: "#e6edf3", muted: "#9198a1", accent: "#85a7cb", danger: "#ff9b50", warning: "#e3b341", success: "#58a6ff",
		keyword: "#ff9b50", typ: "#f2cc60", function: "#d2a8ff", number: "#79c0ff", str: "#a5d6ff", property: "#76e3ea", comment: "#8b949e",
	},
	"Cyberpunk Dark": {
		dark:       true,
		background: "#0a0e17", surface: "#121926", hover: "#1c2638", pressed: "#25324a", border: "#3a4a66",
		text: "#e3eaff", muted: "#9aa6c4", accent: "#b79cf2", danger: "#ff488d", warning: "#ffdb47", success: "#37f6ae",
		keyword: "#ff59bc", typ: "#ffdf51", function: "#34ecff", number: "#c693ff", str: "#54efb3", property: "#69bfff", comment: "#7d8aa8",
	},
}

func (p themeProfile) build() *ui.Theme {
	var t *ui.Theme
	if p.dark {
		t = ui.DarkTheme()
	} else {
		t = ui.LightTheme()
	}
	t.Background = s.Hex(p.background)
	t.Surface = s.Hex(p.surface)
	t.SurfaceHover = s.Hex(p.hover)
	t.SurfacePressed = s.Hex(p.pressed)
	t.Border = s.Hex(p.border)
	t.Text = s.Hex(p.text)
	t.TextMuted = s.Hex(p.muted)
	t.Danger = s.Hex(p.danger)
	t.Warning = s.Hex(p.warning)
	t.Success = s.Hex(p.success)
	applyAccent(t, s.Hex(p.accent))
	if p.classic {
		t.Radius = 0
	}
	return t
}

func (p themeProfile) syntax() map[string]string {
	return map[string]string{
		"keyword": p.keyword, "type": p.typ, "function": p.function, "variable": p.text, "property": p.property,
		"constant": p.number, "number": p.number, "string": p.str, "escape": p.property, "regexp": p.str,
		"comment": p.comment, "operator": p.keyword, "tag": p.keyword, "attribute": p.typ, "meta": p.number,
		"heading": p.function, "link": p.property,
	}
}

// grokSyntax are the code colors of the Grok themes that a profile does not name.
var grokSyntax = map[string]map[string]string{
	"Grok Light": {
		"variable": "#2f5fa8", "constant": "#8a3fc0", "operator": "#555555", "tag": "#2f5fa8",
		"attribute": "#2f5fa8", "escape": "#756a14", "link": "#14748a",
	},
	"Grok Dark": {
		"variable": "#9cc4f8", "constant": "#c792ea", "operator": "#b4b4b4", "tag": "#9cc4f8",
		"attribute": "#9cc4f8", "escape": "#dcdcaa", "link": "#7cc7d6",
	},
}

// Cache lanes once, outside the graph's per-row paint loop.
var profileLanes = map[string][8]s.Color{}

func init() {
	for name, p := range themeProfiles {
		themeChoices[name] = themeChoice{build: p.build}
		themeSyntax[name] = p.syntax()
		// Grok's code colors part operators and tags from keywords.
		for field, hex := range grokSyntax[name] {
			themeSyntax[name][field] = hex
		}
		// Retain distinct lane hues even for nearly monochrome editor palettes.
		hues := [8]string{p.accent, p.warning, p.function, p.success, p.keyword, p.property, p.danger, p.number}
		lanes := defaultGraphLanes
		for i, hue := range hues {
			lanes[i] = lanes[i].Mix(s.Hex(hue), 0.38)
			if p.dark {
				lanes[i] = lanes[i].Mix(s.Hex(p.text), 0.22)
			} else {
				lanes[i] = lanes[i].Mix(s.Hex(p.text), 0.18)
			}
		}
		profileLanes[name] = lanes
	}
}

func (p themeProfile) terminalTheme() *terminal.Theme {
	page := p.build()
	th := &terminal.Theme{Background: page.Background, Foreground: page.Text, Cursor: page.Accent, CursorText: page.AccentText, Selection: page.Selection}
	// Programs use white for ordinary text. On light pages both white
	// slots need a darker neutral, just like the toolkit's light terminal.
	th.Palette = herdrPalette(p.dark)
	strongest := s.Hex("#000000")
	if p.dark {
		strongest = s.Hex("#ffffff")
	}
	th.Palette[1], th.Palette[2], th.Palette[3] = page.Danger, page.Success, page.Warning
	// Blue, magenta and cyan are the theme's own, where it has such a color:
	// functions may be yellow, and would turn blue to gray.
	for i := 4; i <= 6; i++ {
		if own, ok := p.nearestHue(th.Palette[i]); ok {
			th.Palette[i] = th.Palette[i].Mix(own, 0.75)
		}
	}
	for i := 1; i <= 6; i++ {
		th.Palette[i+8] = th.Palette[i].Mix(page.Text, 0.24)
	}
	th.Palette[8] = page.TextMuted
	if p.dark {
		th.Palette[7] = page.Text
	} else {
		th.Palette[7] = page.Text.Mix(page.TextMuted, 0.45)
		th.Palette[15] = page.Text.Mix(strongest, 0.4) // strong text
	}
	readableScheme(th, strongest)
	return th
}

// nearestHue is the color of the profile that is most like one of the 16, false
// where none has nearly that hue.
func (p themeProfile) nearestHue(want s.Color) (s.Color, bool) {
	const near = 20
	target, _, _ := hslOf(want)
	best, least := s.Color{}, float64(near)
	for _, hex := range []string{p.accent, p.keyword, p.typ, p.function, p.number, p.property} {
		color := s.Hex(hex)
		hue, saturation, _ := hslOf(color)
		away := math.Abs(math.Mod(hue-target+540, 360) - 180)
		if saturation >= 0.2 && away < least {
			best, least = color, away
		}
	}
	return best, least < near
}
