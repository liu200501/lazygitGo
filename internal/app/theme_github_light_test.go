package app

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// GitHub Light keeps the values github.com's light stylesheet serves, except
// for an accent softened from #0969da, and colors code with its prettylights
// tokens.
func TestGitHubLightMatchesGitHub(t *testing.T) {
	theme := themeForSettings(appSettings{Theme: "GitHub Light"}, false)
	if theme.Dark {
		t.Fatal("GitHub Light was built as a dark palette")
	}
	for name, got := range map[string]struct{ got, want style.Color }{
		"background": {theme.Background, style.Hex("#ffffff")},
		"surface":    {theme.Surface, style.Hex("#f6f8fa")},
		"border":     {theme.Border, style.Hex("#d1d9e0")},
		"text":       {theme.Text, style.Hex("#1f2328")},
		"muted text": {theme.TextMuted, style.Hex("#59636e")},
		"accent":     {theme.Accent, style.Hex("#4a7fc1")},
		"danger":     {theme.Danger, style.Hex("#d1242f")},
		"warning":    {theme.Warning, style.Hex("#9a6700")},
		"success":    {theme.Success, style.Hex("#1a7f37")},
	} {
		if got.got != got.want {
			t.Errorf("%s = %v, want %v", name, got.got, got.want)
		}
	}
	colors := themeSyntax["GitHub Light"]
	for key, want := range map[string]string{
		"keyword": "#cf222e", "function": "#6639ba", "type": "#6639ba", "constant": "#0550ae",
		"number": "#0550ae", "string": "#0a3069", "comment": "#59636e", "tag": "#0550ae",
	} {
		if colors[key] != want {
			t.Errorf("syntax %s = %q, want %q", key, colors[key], want)
		}
	}
	if _, retired := retiredLightThemes["GitHub Light"]; retired {
		t.Error("GitHub Light is still mapped to a successor, so a saved choice would never reach it")
	}
}
