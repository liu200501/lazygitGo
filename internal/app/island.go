package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// The interface as islands: every pane is a rounded card floating a gap
	// off its neighbours over the window's darker backdrop, the way VS Code
	// and other modern shells draw their workspaces. The panes keep the
	// theme's own Background face, so every control sits on the face it was
	// designed for; the depth comes from the gap, the corner and the shadow.
)

const islandGap float32 = 1

// maxIslandGap is the widest gap the settings allow between two panels.
const maxIslandGap = 5

// cardGap is the open window between two islands: islandGap while the raised
// edges are on, whose own dark edge makes the gap look wider, and twice that
// while they are off.
func cardGap() float32 {
	if gap := currentChrome().gap; gap > 0 {
		return gap
	}
	if currentChrome().bevel {
		return islandGap
	}
	return islandGap * 2
}

// islandRegionGap is what sets two regions of a page apart on top of the gap their
// cards keep, as a terminal from what is beside it: enough to be seen as one.
func islandRegionGap() float32 { return max(cardGap(), 4) }

// islandCard dresses a pane as an island: the card's face and outline,
// a corner a step rounder than the controls', a soft shadow lifting it
// off the backdrop, and half the gap as the margin around it so two
// islands meet at exactly islandGap of open window.
//
// A pane that fills its island sizes itself with Grow(1), not Fill: Fill
// is 100% of the pane's room and the island's margin rides outside that,
// which overflows the split's clip and shaves the island's far edges.
// Grow leaves the margins their room, and the column's stretch gives the
// width the same way.
func islandCard(pane ui.Element) ui.Element {
	return withBackdrop(recordGroup(pane), drawSpaceCard).Style(s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Margin(islandGap/2),
		themed(func(t *ui.Theme) s.Attr {
			style := currentChrome()
			radius := chromeRadius(t.Radius + 4)
			attrs := []s.Attr{s.Background(t.Background), s.Radius(radius), s.Margin(cardGap() / 2)}
			var shadows []s.BoxShadow
			if style.bevel {
				edge, highlight, shadow := s.Hex("#404040"), s.Hex("#ffffff"), t.Border
				if t.Dark {
					// The edge is the backdrop a step darker, so it joins the gap
					// instead of drawing a black line round every card.
					edge, highlight, shadow = islandBackdrop(t).Mix(black, 0.35), t.Border, islandBackdrop(t).Mix(black, 0.2)
				}
				attrs = append(attrs, s.BorderColor(edge))
				shadows = append(shadows, s.BoxShadow{Inset: true, X: 1, Y: 1, Color: highlight}, s.BoxShadow{Inset: true, X: -1, Y: -1, Color: shadow})
			}
			if style.shadows {
				shadows = append(shadows, s.BoxShadow{Y: 1, Blur: 3, Color: islandShadow(t)})
			}
			if len(shadows) > 0 {
				attrs = append(attrs, s.Shadow(shadows[0], shadows[1:]...))
			}
			return s.Of(attrs...)
		}))
}

// terminalIslandCard dresses a terminal surface with the local Kero fork's
// corner: the theme's radius plus four, independent of the official chrome
// sharpness switch, so terminal pages keep their rounded corners.
func terminalIslandCard(pane ui.Element) ui.Element {
	return islandCard(pane).Style(themed(func(t *ui.Theme) s.Attr {
		return s.Radius(t.Radius + 4)
	}))
}

// islandShadow is the shadow under an island: heavier in a dark theme,
// where a light shadow only muddies the cards' edges.
func islandShadow(theme *ui.Theme) s.Color {
	if theme.Dark {
		return s.RGBA(0, 0, 0, 0.18)
	}
	return s.RGBA(0, 0, 0, 0.05)
}

// statusCard is the island of a status bar, a step the rain can land on.
func statusCard(bar ui.Element) ui.Element {
	return withBackdrop(islandCard(bar), func(p *ui.Painter, r ui.Rect) {
		noteBackdropStep(p, r)
		drawSpaceCard(p, r)
	})
}

// islandBackdrop is the wash the islands float over, the window's own
// background pushed a step darker so the cards read as lifted. It is
// opaque: surfaces that float over the workspace, like the file history
// drawer, wear it as their own face.
func islandBackdrop(theme *ui.Theme) s.Color {
	if classicDesktop(theme) {
		if theme.Dark {
			return s.Hex("#005556")
		}
		return s.Hex("#008080")
	}
	// The Grok themes part their panels with a step of neutral gray.
	if spaceTheme(theme) {
		if theme.Dark {
			return s.Hex("#0e0e0e")
		}
		return s.Hex("#e2e2e2")
	}
	if theme.Dark {
		return theme.Background.Mix(black, 0.28)
	}
	return theme.Background.Mix(black, 0.06)
}

var black = s.RGBA(0, 0, 0, 1)

// Pane styles receive the resolved palette, including any user accent override.
var classicLight = themeProfiles["Windows 98"].build()
var classicDark = themeProfiles["Windows 98 Dark"].build()

func classicDesktop(t *ui.Theme) bool {
	classicColors := classicLight
	if t.Dark {
		classicColors = classicDark
	}
	return t.Background == classicColors.Background && t.Surface == classicColors.Surface && t.Border == classicColors.Border && t.Text == classicColors.Text
}

// cornerRadius is a corner radius that the classic themes, and a theme set to
// sharp corners, square off, so a surface with its own radius still looks like
// the rest of the window.
func cornerRadius(radius float32) s.Attr {
	return themed(func(t *ui.Theme) s.Attr { return s.Radius(themeRadius(t, radius)) })
}

// themeRadius is the radius cornerRadius gives in t, for a style that has to be
// constant, as a text span's.
func themeRadius(t *ui.Theme, radius float32) float32 {
	// A theme whose corner radius is 0 has sharp corners, and so has what
	// asks for a radius of its own: it follows the setting, not a fixed number.
	if c := currentChrome(); c.square || c.sharp || t.Radius <= 0 {
		return 0
	}
	return radius
}

// classicBevel is the raised or sunken edge of a control in the classic
// themes: a light edge on one side and a dark one on the other. Other themes
// get nothing.
func classicBevel(raised bool) s.Attr {
	return themed(func(t *ui.Theme) s.Attr {
		if !currentChrome().bevel {
			return s.Of()
		}
		highlight, shadow := s.Hex("#ffffff"), t.Border
		if t.Dark {
			highlight, shadow = t.Border, s.Hex("#14171b")
		}
		if !raised {
			highlight, shadow = shadow, highlight
		}
		return s.Of(s.Shadow(s.BoxShadow{Inset: true, X: 1, Y: 1, Color: highlight}, s.BoxShadow{Inset: true, X: -1, Y: -1, Color: shadow}))
	})
}

// classicBevelFor is classicBevel for a control whose edge changes while the
// edge is read: a tab, raised or sunken as it is open or not.
func classicBevelFor(t *ui.Theme, raised bool) s.Attr {
	if !currentChrome().bevel {
		return s.Of()
	}
	highlight, shadow := s.Hex("#ffffff"), t.Border
	if t.Dark {
		highlight, shadow = t.Border, s.Hex("#14171b")
	}
	if !raised {
		highlight, shadow = shadow, highlight
	}
	return s.Of(s.Shadow(s.BoxShadow{Inset: true, X: 1, Y: 1, Color: highlight}, s.BoxShadow{Inset: true, X: -1, Y: -1, Color: shadow}))
}

// classicFrame outlines a button in the classic themes, square and with the
// same edge as every other button, so a bar of them has no bare member.
func classicFrame() s.Attr {
	return themed(func(t *ui.Theme) s.Attr {
		if !currentChrome().borders {
			return s.Of()
		}
		// A disabled button keeps its outline, only dimmed.
		// The edge is a little stronger than a panel's, so it shows on a hovered
		// card too, and lights up under the pointer.
		edge := t.Border.Mix(t.Text, 0.2)
		// One face for every framed button, so a bar of them is not part light
		// and part dark depending on which helper made each.
		return s.Of(s.Background(t.Surface), s.TextColor(readableOnFace(t.Surface)), s.BorderWidth(1), s.BorderColor(edge), s.Hover(s.BorderColor(t.Accent)),
			s.Disabled(s.BorderWidth(1), s.BorderColor(edge)))
	})
}

// iconButtonGap is the room between neighboring icon buttons, everywhere.
const iconButtonGap float32 = 4

// iconFrame is classicFrame for a button that is only an icon. With Button
// borders off it also takes away the outline and face the framework gives a
// button, so every icon button looks alike. A button with no raised edge either
// is bare: its glyph takes the color of what it sits on, which keeps it
// readable on a selected row.
func iconFrame() s.Attr {
	return s.Of(cockpitRadius(0), classicFrame(), themed(func(t *ui.Theme) s.Attr {
		c := currentChrome()
		// The glyph is the theme's text color, as on the toolbars that set it
		// themselves, so a row's buttons do not differ from theirs.
		if c.borders {
			return s.TextColor(t.Text)
		}
		// A raised edge needs a face of its own to be the edge of: see-through,
		// it would take a selected row's color and look unlike its neighbors.
		if c.bevel {
			return s.Of(s.Background(t.Surface), s.TextColor(t.Text), s.BorderWidth(0), s.Disabled(s.BorderWidth(0)),
				s.Hover(s.Background(t.SurfaceHover)))
		}
		none := s.RGBA(0, 0, 0, 0)
		return s.Of(s.Background(none), s.BorderWidth(0), s.Disabled(s.BorderWidth(0), s.Background(none)),
			s.Hover(s.Background(t.Text.Alpha(0.14))), s.Pressed(s.Background(t.Text.Alpha(0.22))))
	}))
}

// readableOnFace is black on a light button face and white on a dark one, so a
// label never fades into the face whatever the theme.
func readableOnFace(face s.Color) s.Color {
	luma := 0.2126*float64(face.R) + 0.7152*float64(face.G) + 0.0722*float64(face.B)
	if luma >= 128 {
		return s.Hex("#000000")
	}
	return s.Hex("#ffffff")
}

// iconButtonWidth and iconButtonHeight are the one size of an icon button, in
// every toolbar and every theme.
const (
	iconButtonWidth  float32 = 26
	iconButtonHeight float32 = 26
)

// iconButtonSize fixes an icon button to that size, whatever its glyph.
func iconButtonSize() s.Attr {
	return s.Of(s.Width(iconButtonWidth), s.Height(iconButtonHeight), s.NoShrink(true), s.Padding(0), s.Align(s.Center), s.Justify(s.Center))
}

// wideButtonSize is iconButtonSize for a button that holds more than one glyph:
// as tall, but as wide as what is in it.
func wideButtonSize() s.Attr {
	return s.Of(s.Width(s.Auto), s.MinWidth(iconButtonWidth), s.Padding(0, 6))
}

// pillBadge is a count or short label in a pill that follows the corner radius:
// square where the surface style is, as every other control then is.
func pillBadge[V ui.StringValue](text V) ui.Element {
	return ui.Badge(text).Style(cornerRadius(999))
}

// chromeRadius is a radius derived from the theme's (its radius plus a few
// points), flattened to zero where corners are square.
func chromeRadius(radius float32) float32 {
	if c := currentChrome(); c.square || c.sharp {
		return 0
	}
	return radius
}
