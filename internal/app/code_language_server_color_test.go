package app

import (
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"

	s "github.com/egoist/mygo/style"
)

// A language server that is not here is an offer, not a warning. One the user
// set up that cannot run, or one being installed, still stands out.
func TestMissingLanguageServerIsNoWarning(t *testing.T) {
	for name, test := range map[string]struct {
		state func(a *app, server *managedLanguageServer)
		warns bool
	}{
		"missing":    {func(_ *app, server *managedLanguageServer) { server.missing = true }, false},
		"installing": {func(a *app, _ *managedLanguageServer) { a.lsp.installing = map[string]bool{"tailwind": true} }, true},
	} {
		t.Run(name, func(t *testing.T) {
			h := menuTestApp(t)
			useRealCodeWorkspace(t, h, map[string]string{"src/main.tsx": "export const app = true\n"})
			for _, profile := range languageServerProfiles {
				h.app.settings.LanguageServers[profile.ID] = languageServerSettings{Disabled: true}
			}
			openRealCodeDocument(t, h, "src/main.tsx")
			profile, _ := languageServerProfileByID("tailwind")
			h.app.settings.LanguageServers["tailwind"] = languageServerSettings{}
			server := &managedLanguageServer{profile: profile}
			h.app.lsp.additional["tailwind"] = server
			test.state(h.app, server)
			h.refresh()
			button, found := h.tester.Find("Language servers")
			if !found {
				t.Fatal("no status button")
			}
			h.tester.MoveTo(ui.Point{X: button.X + button.W/2, Y: button.Y + button.H/2})
			h.refresh()
			hostedShot(t, "language-servers-"+name, h.tester)
			row, found := h.tester.Find("Language servers: " + profile.Name)
			if !found {
				t.Fatalf("no row: %q", h.texts())
			}
			warning := themeForSettings(h.app.settings, true).Warning
			if got := showsColor(h.tester, button, warning); got != test.warns {
				t.Errorf("the icon warns: %v", got)
			}
			row.W = 24 // its dot
			if got := showsColor(h.tester, row, warning); got != test.warns {
				t.Errorf("the row warns: %v", got)
			}
		})
	}
}

func showsColor(tt *ui.Tester, r ui.Rect, want s.Color) bool {
	img := tt.Image()
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			c := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
			near := func(a, b uint8) bool { return max(a, b)-min(a, b) < 12 }
			if near(c.R, want.R) && near(c.G, want.G) && near(c.B, want.B) {
				return true
			}
		}
	}
	return false
}
