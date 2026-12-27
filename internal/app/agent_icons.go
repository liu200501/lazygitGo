package app

import (
	"embed"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
)

// agentLogoFiles are the agents' own logos, by agent ID, from LobeHub Icons
// (THIRD_PARTY_NOTICES.md). What a logo has in currentColor follows the theme.
//
//go:embed assets/agents/*.svg
var agentLogoFiles embed.FS

var agentLogos sync.Map // agent ID to *ui.SVG, nil for one without a logo

func agentLogo(id string) *ui.SVG {
	if logo, ok := agentLogos.Load(id); ok {
		return logo.(*ui.SVG)
	}
	var logo *ui.SVG
	if data, err := agentLogoFiles.ReadFile("assets/agents/" + id + ".svg"); err == nil {
		logo, _ = ui.ParseSVG(data)
	}
	agentLogos.Store(id, logo)
	return logo
}

// agentIcon is an agent's logo, or a tile with its first letter where it has none.
func agentIcon(kind agents.Kind, size float32) {
	if logo := agentLogo(kind.ID); logo != nil {
		// Icon would draw it in one color.
		ui.Image(logo).Style(s.Width(size), s.Height(size), s.TextColor(s.Palette.Text), s.NoShrink(true))
		return
	}
	ui.Row().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), cornerRadius(4), s.Background(overviewHashColor(kind.Name))).Children(func() {
		ui.Text(initialOf(kind.Name)).Style(s.FontSize(size*0.62), s.FontWeight(s.Bold), s.TextColor(s.RGBA(255, 255, 255, 1)))
	})
}
