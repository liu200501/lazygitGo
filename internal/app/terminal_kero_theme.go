package app

import (
	"math"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo/plugins/terminal"
	st "github.com/egoist/mygo/style"
)

// Kero's terminal themes, ported from Kero's theme.go: the washes Kero names
// and the terminal colors they generate, plus Ghostty's themes through
// terminal.GhosttyTheme. The defaults follow the Kero configuration the user
// already has: light plain, dark meadow.

type terminalKeroTone struct {
	hue, tint, vivid, accent float32
}

var terminalKeroTones = map[string]terminalKeroTone{
	"petal":   {350, 1, 0.95, 350},
	"rex":     {350, 1, 0.95, 350},
	"mist":    {255, 1, 0.8, 255},
	"meadow":  {140, 1, 0.9, 140},
	"dusk":    {315, 1, 1.1, 315},
	"tide":    {205, 1, 0.85, 205},
	"apricot": {50, 1, 1.05, 50},
	"aurora":  {170, 1, 1.15, 170},
	"dune":    {80, 0.7, 0.55, 80},
	"paper":   {260, 0, 0.9, 262},
}

var terminalKeroThemeOrder = []string{"petal", "mist", "meadow", "dusk", "tide", "apricot", "aurora", "dune", "paper", "plain"}

// terminalThemeNames lists the names the theme selectors offer: Kero's themes
// first, then Ghostty's.
var (
	terminalThemeNamesOnce  sync.Once
	terminalThemeNamesCache []string
)

func terminalThemeNames() []string {
	terminalThemeNamesOnce.Do(func() {
		names := slices.Clone(terminalKeroThemeOrder)
		for _, name := range terminal.GhosttyThemes() {
			if !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
		terminalThemeNamesCache = names
	})
	return terminalThemeNamesCache
}

// terminalThemeByName resolves a theme name as Kero does: one of Kero's own
// themes by its lowercase name, else a Ghostty theme (shipped or the user's),
// else paper, Kero's fallback.
func terminalThemeByName(name string, dark bool) *terminal.Theme {
	name = strings.TrimSpace(name)
	if th := terminalKeroThemeByName(name, dark); th != nil {
		return th
	}
	if th, err := terminal.GhosttyTheme(name); err == nil {
		return th
	}
	return terminalKeroThemeByName("paper", dark)
}

func terminalKeroThemeByName(name string, dark bool) *terminal.Theme {
	switch name {
	case "plain":
		if dark {
			return terminalKeroDarkPlainTheme()
		}
		return terminalKeroLightPlainTheme()
	}
	if t, ok := terminalKeroTones[name]; ok {
		th, _ := terminalKeroToneTheme(t, dark)
		return th
	}
	return nil
}

func terminalKeroLightPlainTheme() *terminal.Theme {
	return &terminal.Theme{
		Foreground:    st.Hex("#1d1d1f"),
		Background:    st.Hex("#ffffff"),
		Cursor:        st.Hex("#1d1d1f"),
		CursorText:    st.Hex("#ffffff"),
		Selection:     st.Hex("#cfdcfb"),
		SelectionText: st.Hex("#1d1d1f"),
		Palette: [16]st.Color{
			st.Hex("#1d1d1f"), st.Hex("#d3302f"), st.Hex("#22863a"), st.Hex("#b08800"),
			st.Hex("#2f5bd8"), st.Hex("#a033c4"), st.Hex("#0f8199"), st.Hex("#8e8e93"),
			st.Hex("#5f5f66"), st.Hex("#ef4444"), st.Hex("#2fa84f"), st.Hex("#d4a017"),
			st.Hex("#3b82f6"), st.Hex("#c04ee0"), st.Hex("#14a3bf"), st.Hex("#b4b4bb"),
		},
	}
}

func terminalKeroDarkPlainTheme() *terminal.Theme {
	return &terminal.Theme{
		Foreground:    st.Hex("#e6e6ea"),
		Background:    st.Hex("#232328"),
		Cursor:        st.Hex("#e6e6ea"),
		CursorText:    st.Hex("#161618"),
		Selection:     st.Hex("#2f4170"),
		SelectionText: st.Hex("#ffffff"),
		Palette: [16]st.Color{
			st.Hex("#3a3a40"), st.Hex("#ff6b64"), st.Hex("#4fd17a"), st.Hex("#f2c14e"),
			st.Hex("#6b9bff"), st.Hex("#d07cf0"), st.Hex("#4cc9e0"), st.Hex("#c9c9cf"),
			st.Hex("#6c6c78"), st.Hex("#ff8a84"), st.Hex("#74e397"), st.Hex("#ffd479"),
			st.Hex("#8fb3ff"), st.Hex("#e09cf7"), st.Hex("#7fdcec"), st.Hex("#f5f5f7"),
		},
	}
}

// terminalKeroToneTheme is Kero's toneTheme: a theme's terminal colors, and
// its accent: its cards and text tinted with its hue, the programs' colors
// muted to sit with them, the cursor and selection in its hue.
func terminalKeroToneTheme(t terminalKeroTone, dark bool) (*terminal.Theme, st.Color) {
	tint := func(l, c float32) st.Color { return st.Oklch(l, c*t.tint, t.hue) }
	hues := [6]float32{28, 145, 85, 255, 325, 195}
	ls := [6]float32{0.56, 0.56, 0.62, 0.54, 0.54, 0.56}
	cs := [6]float32{0.15, 0.13, 0.12, 0.13, 0.14, 0.09}
	bright := float32(0.05)
	th := &terminal.Theme{}
	var accent st.Color
	if dark {
		ls = [6]float32{0.70, 0.74, 0.80, 0.70, 0.72, 0.76}
		cs = [6]float32{0.14, 0.13, 0.12, 0.12, 0.13, 0.10}
		bright = 0.06
		th.Background, th.Foreground = tint(0.255, 0.02), tint(0.92, 0.015)
		th.Palette[0], th.Palette[7], th.Palette[8], th.Palette[15] = tint(0.36, 0.02), tint(0.82, 0.012), tint(0.5, 0.02), tint(0.96, 0.01)
		th.Selection = st.Oklch(0.38, 0.06, t.accent)
		accent = st.Oklch(0.74, 0.13, t.accent)
	} else {
		paper := 0.978 + 0.022*max(0, 1-t.tint/0.5)
		th.Background, th.Foreground = tint(paper, 0.012), tint(0.28, 0.03)
		th.Palette[0], th.Palette[7], th.Palette[8], th.Palette[15] = th.Foreground, tint(0.7, 0.02), tint(0.52, 0.02), tint(0.8, 0.015)
		th.Selection = st.Oklch(0.9, 0.045, t.accent)
		accent = st.Oklch(0.55, 0.13, t.accent)
	}
	for i := range 6 {
		d := float32(math.Remainder(float64(t.hue-hues[i]), 360))
		h := hues[i] + d*0.35*(1-abs32(d)/180)
		c := cs[i] * t.vivid * (1 + 0.45*max(0, 1-abs32(d)/60))
		th.Palette[1+i] = st.Oklch(ls[i], c, h)
		th.Palette[9+i] = st.Oklch(ls[i]+bright, c+0.01, h)
	}
	th.Cursor, th.CursorText, th.SelectionText = accent, th.Background, th.Foreground
	return th, accent
}
