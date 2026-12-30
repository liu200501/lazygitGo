package app

import (
	"strings"

	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
)

// terminalColorField is one color of the terminals a custom theme can set. The
// ones it leaves out follow its page and text, or are those of herdr.
type terminalColorField struct {
	key, label, hint string
	color            func(*terminal.Theme) *s.Color
}

func ansiColor(i int) func(*terminal.Theme) *s.Color {
	return func(th *terminal.Theme) *s.Color { return &th.Palette[i] }
}

// terminalColorFields are in the order the theme editor lists them.
var terminalColorFields = []terminalColorField{
	{"text", "Terminal text", "Text that programs give no color", func(th *terminal.Theme) *s.Color { return &th.Foreground }},
	{"background", "Terminal background", "The page behind the text", func(th *terminal.Theme) *s.Color { return &th.Background }},
	{"cursor", "Terminal cursor", "Where you type", func(th *terminal.Theme) *s.Color { return &th.Cursor }},
	{"selection", "Terminal selection", "Behind selected text", func(th *terminal.Theme) *s.Color { return &th.Selection }},
	{"black", "ANSI black", "Dark blocks and borders", ansiColor(0)},
	{"red", "ANSI red", "Errors and deleted lines", ansiColor(1)},
	{"green", "ANSI green", "Success, added lines and programs", ansiColor(2)},
	{"yellow", "ANSI yellow", "Warnings and changed files", ansiColor(3)},
	{"blue", "ANSI blue", "Folders in file lists", ansiColor(4)},
	{"magenta", "ANSI magenta", "Images and special files", ansiColor(5)},
	{"cyan", "ANSI cyan", "Links and paths in prompts", ansiColor(6)},
	{"white", "ANSI white", "Plain text of some programs", ansiColor(7)},
	{"brightBlack", "Bright black", "Suggestions and comments", ansiColor(8)},
	{"brightRed", "Bright red", "A stronger red", ansiColor(9)},
	{"brightGreen", "Bright green", "A stronger green", ansiColor(10)},
	{"brightYellow", "Bright yellow", "A stronger yellow", ansiColor(11)},
	{"brightBlue", "Bright blue", "A stronger blue", ansiColor(12)},
	{"brightMagenta", "Bright magenta", "A stronger magenta", ansiColor(13)},
	{"brightCyan", "Bright cyan", "A stronger cyan", ansiColor(14)},
	{"brightWhite", "Bright white", "Text that should stand out", ansiColor(15)},
}

func terminalColorFieldIndex(key string) int {
	for i, field := range terminalColorFields {
		if field.key == key {
			return i
		}
	}
	return -1
}

// normalizeTerminalColors keeps the known colors that are well formed.
func normalizeTerminalColors(colors map[string]string) map[string]string {
	var out map[string]string
	for key, value := range colors {
		color, ok := parseCustomAccent(strings.ToLower(strings.TrimSpace(value)))
		if !ok || terminalColorFieldIndex(key) < 0 {
			continue
		}
		if out == nil {
			out = map[string]string{}
		}
		out[key] = formatCustomAccent(color)
	}
	return out
}

// customTerminalScheme are the terminal's colors in a custom theme: the user's
// as they are, and readable ones for the rest.
func customTerminalScheme(setting customThemeSetting) *terminal.Theme {
	page := *buildCustomTheme(setting)
	if background, ok := parseCustomAccent(setting.Terminal["background"]); ok {
		page.Background, page.Dark = background, colorBrightness(background) <= 0.18
	}
	th := terminalSchemeOn("", &page)
	for _, field := range terminalColorFields {
		if color, ok := parseCustomAccent(setting.Terminal[field.key]); ok {
			*field.color(th) = color
		}
	}
	return th
}

// terminalFieldColor is a color of a scheme as the editor shows it: opaque, and
// that of the text for a cursor without one.
func terminalFieldColor(th *terminal.Theme, field terminalColorField) s.Color {
	color := *field.color(th)
	switch {
	case field.key == "cursor" && color.A == 0:
		color = th.Foreground
	case color.A < 255:
		color = th.Background.Mix(s.RGB(color.R, color.G, color.B), float32(color.A)/255)
	}
	return s.RGB(color.R, color.G, color.B)
}

// terminalColorsOf are the 16 colors of programs in a theme, for a custom one
// to start from. The rest go on following its page and text.
func terminalColorsOf(th *terminal.Theme) map[string]string {
	colors := make(map[string]string, len(th.Palette))
	for _, field := range terminalColorFields[len(terminalColorFields)-len(th.Palette):] {
		colors[field.key] = formatCustomAccent(terminalFieldColor(th, field))
	}
	return colors
}
