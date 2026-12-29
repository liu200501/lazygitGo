package app

import (
	_ "embed"
	"fmt"
	"strings"
	"sync"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

// The terminals' own text: a family, size, weight and line spacing apart from
// those of the interface and of code. The defaults are herdr's, whose fonts
// come with the app: JetBrains Mono, and the icons of prompts and file listers
// for any family that lacks them.

const (
	defaultTerminalFont       = "JetBrains Mono"
	defaultTerminalFontSize   = 14.0
	defaultTerminalFontWeight = 500
	// Rows touch by default, for the lines and blocks that programs draw.
	defaultTerminalLineHeight = 1.0
	terminalIconFamily        = "Symbols Nerd Font"
)

//go:embed assets/fonts/JetBrainsMono-Variable.ttf
var jetBrainsMono []byte

//go:embed assets/fonts/JetBrainsMono-Italic-Variable.ttf
var jetBrainsMonoItalic []byte

//go:embed assets/fonts/SymbolsNerdFont-Regular.ttf
var symbolsNerdFont []byte

// terminalIcons registers the fonts that come with the app, once, and returns
// the one of icons, nil if it could not be read.
var terminalIcons = sync.OnceValue(func() *terminal.IconFont {
	_ = ui.RegisterFont(jetBrainsMono, defaultTerminalFont)
	_ = ui.RegisterFont(jetBrainsMonoItalic, defaultTerminalFont)
	icons, _ := terminal.NewIconFont(symbolsNerdFont, terminalIconFamily)
	return icons
})

// terminalFontFamily is the chosen family as text takes it.
func terminalFontFamily(chosen string) string {
	if chosen = strings.TrimSpace(chosen); chosen == "" || chosen == "System" {
		return "monospace"
	}
	return chosen
}

// applyTerminalFont gives the terminal the font of the settings when those
// changed, and so leaves alone what was zoomed since.
func (a *app) applyTerminalFont(session *terminalSessionState) {
	if session == nil || session.pane == nil {
		return
	}
	font := terminal.Font{Family: terminalFontFamily(a.settings.TerminalFont), Size: float32(a.settings.TerminalFontSize),
		Weight: a.settings.TerminalFontWeight, LineHeight: float32(a.settings.TerminalLineHeight), Icons: terminalIcons()}
	key := fmt.Sprint(font.Family, "|", font.Size, "|", font.Weight, "|", font.LineHeight)
	if session.font != key || session.fontPane != session.pane {
		session.font, session.fontPane = key, session.pane
		session.pane.SetFont(font)
	}
}
