package app

import "testing"

// Only the Windows 98 themes have raised tabs: the bevel is on for others too,
// and must not bring the outlines and the full colors back.
func TestRaisedTabsAreForClassicThemes(t *testing.T) {
	for _, c := range []struct {
		theme, bevel string
		want         bool
	}{
		{"GitHub Dark", "on", false},
		{"GitHub Light", "", false},
		{"CLASSIC", "", true},
		{"CLASSIC", "off", false},
	} {
		theme := c.theme
		if theme == "CLASSIC" {
			theme = ""
			for name, profile := range themeProfiles {
				if profile.classic {
					theme = name
				}
			}
		}
		if got := resolveChrome(appSettings{Theme: theme, Bevel: c.bevel}).raisedTabs; got != c.want {
			t.Errorf("%s with bevel %q: raised tabs = %t, want %t", theme, c.bevel, got, c.want)
		}
	}
}
