package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestThemeProfileIntegration(t *testing.T) {
	for name, p := range themeProfiles {
		t.Run(name, func(t *testing.T) {
			settings := normalizeSettings(appSettings{Theme: name})
			if settings.Theme != name {
				t.Fatalf("saved choice changed to %s", settings.Theme)
			}
			page := themeForSettings(settings, !p.dark)
			if page.Dark != p.dark || len(themeSyntax[name]) != len(syntaxFields) {
				t.Fatal("incomplete theme")
			}
			for role, pair := range map[string][2]s.Color{
				"text": {page.Text, page.Background}, "surface": {page.Text, page.Surface}, "muted": {page.TextMuted, page.Background}, "accent": accentPair(page),
			} {
				if r := colorContrastRatio(pair[0], pair[1]); r < 4.5 {
					t.Errorf("%s contrast %.2f", role, r)
				}
			}
			a := &app{settings: settings}
			code := a.syntaxTheme()
			if code == nil || code.Added != page.Success || code.Deleted != page.Danger || code.Modified == code.Added || code.Modified == code.Deleted {
				t.Fatal("change colors do not follow the palette")
			}
			term := p.terminalTheme()
			if term.Background != page.Background || term.Foreground != page.Text {
				t.Fatal("terminal page differs")
			}
			for i, c := range term.Palette {
				if i != 0 && colorContrastRatio(c, term.Background) < 3 {
					t.Errorf("ANSI %d has insufficient contrast %.2f", i, colorContrastRatio(c, term.Background))
				}
				if c.A == 0 {
					t.Errorf("missing ANSI color %d", i)
				}
			}
			seen := map[s.Color]bool{}
			for _, lane := range profileLanes[name] {
				if seen[lane] || lane.A == 0 {
					t.Fatal("missing or repeated graph lane")
				}
				seen[lane] = true
			}
		})
	}
}

func TestClassicThemeBackdrop(t *testing.T) {
	for name, want := range map[string]string{"Windows 98": "#008080", "Windows 98 Dark": "#005556"} {
		page := themeForSettings(appSettings{Theme: name, Accent: "Violet"}, false)
		if !classicDesktop(page) || islandBackdrop(page) != s.Hex(want) {
			t.Errorf("%s lost its classic desktop with an accent override", name)
		}
	}
}

// accentPair is the ink drawn on the accent: a Grok theme's buttons write in
// the page's color, and keep AccentText for their gray chosen rows.
func accentPair(page *ui.Theme) [2]s.Color {
	if spaceTheme(page) {
		return [2]s.Color{spaceButtonInk(page), page.Accent}
	}
	return [2]s.Color{page.AccentText, page.Accent}
}

// Blue, magenta and cyan look so in every profile, and strong text is not gray.
func TestProfileTerminalsKeepTheHues(t *testing.T) {
	for name, profile := range themeProfiles {
		th := profile.terminalTheme()
		for i, want := range map[int][2]float64{4: {200, 235}, 5: {250, 325}, 6: {170, 205}} {
			if hue, saturation, _ := hslOf(th.Palette[i]); hue < want[0] || hue > want[1] || saturation < 0.15 {
				t.Errorf("%s: ANSI %d is %v, hue %.0f, saturation %.2f", name, i, th.Palette[i], hue, saturation)
			}
		}
		if strong, text := schemeContrast(th.Palette[15], th.Background), schemeContrast(th.Foreground, th.Background); strong < text {
			t.Errorf("%s: strong text has contrast %.1f, less than text with %.1f", name, strong, text)
		}
	}
}
