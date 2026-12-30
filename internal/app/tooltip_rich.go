package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// richTip is the content of a tooltip that needs more than one plain sentence:
	// a title with its shortcut as a key badge, an explanation, and identifiers such
	// as hashes or paths in badges of their own. Short single-sentence tooltips keep
	// using Element.Tooltip, whose look matches the rest of the toolkit.
)

type richTip struct {
	Title    string
	Body     string
	Shortcut string
	// Mono holds the identifiers (hashes, refs, paths, commands), one badge each.
	Mono []string
	// Font is the family of the Mono badges; empty keeps the default.
	Font string
	// Notice is a warning set apart from the body, in the warning color with
	// an icon, for the one thing the reader must not miss.
	Notice string
	// Icon makes the tip a colourful one: the icon, the title, the border
	// and the Mono badges take the accent colour.
	Icon *ui.SVG
	// Borderless draws the Mono badges as tints alone, for a tip that is one
	// badge and nothing else, where a second outline only boxes the first.
	Borderless bool
}

// richTooltip gives anchor a tooltip of several parts. The tip is made each
// time it shows, from what tip says as the anchor is made.
func richTooltip(anchor ui.Element, tip richTip) {
	if tip.Title != "" {
		anchor.Description(tip.Title)
	}
	richTooltipBase(anchor, tip.Title, func() richTip { return tip })
}

// richTooltipFunc is richTooltip for a tip read each time it shows. name
// describes the anchor; without one the toolkit shows no tooltip at all.
func richTooltipFunc(anchor ui.Element, name string, tip func() richTip) {
	anchor.Description(name)
	richTooltipBase(anchor, name, tip)
}

func richTooltipBase(anchor ui.Element, name string, read func() richTip) {
	small := themed(func(t *ui.Theme) s.Attr { return s.FontSize(t.FontSize - 1) })
	rounded := themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })
	ui.TooltipBase(anchor, name, func(t ui.Element) {
		tip := read()
		t.Style(s.Padding(8, 10), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Shadow(s.BoxShadow{Y: 2, Blur: 10, Color: s.RGBA(0, 0, 0, 0.25)}), s.Margin(0, 0, 6, 0), s.MaxWidth(440),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 2)) }))
		title, mono, fill, border := s.Palette.Text, s.Palette.Text, float32(0.12), float32(0.3)
		if tip.Icon != nil {
			title, mono, fill, border = s.Palette.Accent, s.Palette.Accent, 0.2, 0.65
			t.Style(s.BorderColor(s.Palette.Accent.Alpha(0.7)))
		}
		edge := float32(1)
		if tip.Borderless {
			edge = 0
		}
		t.Children(func() {
			ui.Column().Style(s.Gap(6)).Children(func() {
				if tip.Title != "" || tip.Shortcut != "" {
					ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
						if tip.Icon != nil {
							ui.Icon(tip.Icon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent), s.NoShrink(true))
						}
						if tip.Title != "" {
							ui.Text(tip.Title).Style(s.FontWeight(s.Bold), s.TextColor(title), s.Grow(1))
						}
						if tip.Shortcut != "" {
							pickerKeyHint(tip.Shortcut)
						}
					})
				}
				if tip.Notice != "" {
					ui.Row().Style(s.Align(s.Start), s.Gap(8), s.Padding(7, 9), s.Background(s.Palette.Warning.Alpha(0.14)),
						s.BorderWidth(1), s.BorderColor(s.Palette.Warning.Alpha(0.5)), rounded).Children(func() {
						ui.Icon(softResetIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Warning), s.NoShrink(true))
						ui.Text(tip.Notice).Style(s.TextColor(s.Palette.Text), small, s.Grow(1), s.MinWidth(0))
					})
				}
				if tip.Body != "" {
					ui.Text(tip.Body).Style(s.TextColor(s.Palette.TextMuted), small)
				}
				if len(tip.Mono) > 0 {
					ui.Column().Style(s.Gap(4)).Children(func() {
						for _, value := range tip.Mono {
							ui.Box().Style(s.Padding(2, 7), rounded, s.Background(s.Palette.Accent.Alpha(fill)),
								s.BorderWidth(edge), s.BorderColor(s.Palette.Accent.Alpha(border))).Children(func() {
								text := ui.Text(value).Style(small, s.TextColor(mono))
								if tip.Font != "" {
									text.Style(s.Font(tip.Font))
								}
							})
						}
					})
				}
			})
		})
	})
}

// pickerKeyHint draws a key's name in a small keycap.
func pickerKeyHint(key string) {
	ui.Box().Style(s.Padding(1, 4), s.Align(s.Center), s.Justify(s.Center), cornerRadius(4),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
		ui.Text(key).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	})
}
