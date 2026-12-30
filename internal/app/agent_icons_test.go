package app

import (
	"image/color"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
)

func TestAgentLogos(t *testing.T) {
	files, err := agentLogoFiles.ReadDir("assets/agents")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		id := strings.TrimSuffix(file.Name(), ".svg")
		if agentLogo(id) == nil {
			t.Errorf("%s cannot be drawn", file.Name())
		}
	}
	for _, id := range []string{"pi", "claude", "codex", "opencode", "gemini"} {
		if agentLogo(id) == nil {
			t.Errorf("%s has no logo", id)
		}
	}
	if agentLogo("aider") != nil || agentLogo("also:my/../tool") != nil {
		t.Error("a logo for an agent without one")
	}
}

// The logos keep their colors, and what has none follows the theme.
func TestAgentLogosKeepTheirColors(t *testing.T) {
	files, _ := agentLogoFiles.ReadDir("assets/agents")
	for name, dark := range map[string]bool{"dark": true, "light": false} {
		tt := ui.NewTesterWith(func() {
			ui.Row().Style(s.Gap(10), s.Padding(10), s.Background(s.Palette.Surface)).Children(func() {
				for _, file := range files {
					agentIcon(agents.Kind{ID: strings.TrimSuffix(file.Name(), ".svg")}, 18)
				}
				agentIcon(agents.Kind{ID: "aider", Name: "Aider"}, 18)
			})
		}, 600, 40, ui.TesterOptions{Dark: dark})
		hostedShot(t, "agent-logos-"+name, tt)
		has := func(id string, want color.RGBA) {
			t.Helper()
			for i, file := range files {
				if file.Name() != id+".svg" {
					continue
				}
				img := tt.Image()
				scale := img.Bounds().Dx() / 600
				for y := 10 * scale; y < 28*scale; y++ {
					for x := (10 + i*28) * scale; x < (28+i*28)*scale; x++ {
						if img.RGBAAt(x, y) == want {
							return
						}
					}
				}
			}
			t.Errorf("%s, %s: nothing in %v", name, id, want)
		}
		has("claude", color.RGBA{0xd9, 0x77, 0x57, 255})
		has("kimi", color.RGBA{0x17, 0x83, 0xff, 255})
		text := ui.LightTheme().Text
		if dark {
			text = ui.DarkTheme().Text
		}
		has("opencode", color.RGBA{text.R, text.G, text.B, 255})
	}
}
