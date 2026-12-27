package app

import (
	"fmt"
	"strings"
	"sync"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

// The terminals' own text: a family, size, weight and line spacing apart from
// those of the interface and of code. The icons of prompts and file listers are
// not in most families, so an installed Nerd Font stands in for what the chosen
// one lacks.

const (
	defaultTerminalFontSize = 13.0
	// Rows touch by default, for the lines and blocks that programs draw.
	defaultTerminalLineHeight = 1.0
)

// installedIconFont is the installed family to take icons from, empty for none.
var installedIconFont = sync.OnceValue(func() string { return iconFontAmong(ui.FontFamilies()) })

// iconFontAmong prefers the family of nothing but symbols, then one whose icons
// keep to a cell, then any Nerd Font.
func iconFontAmong(families []ui.FontFamily) string {
	best, rank := "", 0
	for _, family := range families {
		name, score := family.Name, 0
		switch {
		case strings.Contains(name, ","):
		case name == "Symbols Nerd Font Mono":
			score = 5
		case strings.HasPrefix(name, "Symbols Nerd Font"):
			score = 4
		case strings.HasSuffix(name, "Nerd Font Mono"), strings.HasSuffix(name, " NFM"):
			score = 3
		case strings.HasSuffix(name, "Nerd Font"), strings.HasSuffix(name, " NF"):
			score = 2
		case strings.Contains(name, "Nerd Font"):
			score = 1
		}
		if score > rank {
			best, rank = name, score
		}
	}
	return best
}

// terminalFontFamily is the chosen family and those for what it lacks.
func terminalFontFamily(chosen, icons string) string {
	if chosen = strings.TrimSpace(chosen); chosen == "" || chosen == "System" {
		chosen = "monospace"
	}
	if icons == "" || icons == chosen {
		return chosen
	}
	return chosen + ", " + icons
}

// applyTerminalFont gives the terminal the font of the settings when those
// changed, and so leaves alone what was zoomed since.
func (a *app) applyTerminalFont(session *terminalSessionState) {
	if session == nil || session.pane == nil {
		return
	}
	font := terminal.Font{Family: terminalFontFamily(a.settings.TerminalFont, installedIconFont()), Size: float32(a.settings.TerminalFontSize),
		Weight: a.settings.TerminalFontWeight, LineHeight: float32(a.settings.TerminalLineHeight)}
	key := fmt.Sprint(font)
	if session.font != key || session.fontPane != session.pane {
		session.font, session.fontPane = key, session.pane
		session.pane.SetFont(font)
	}
}
