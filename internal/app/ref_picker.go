package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// refPickerLimit is how many matching refs the picker lists. A large repository
// has tens of thousands, and a row for each one freezes the window.
const refPickerLimit = 100

// refPicker is a field for a base ref that searches the branches and tags. Any
// other revision can be typed.
func (a *app) refPicker(label string, value *string) ui.Element {
	combo := ui.ComboboxBase(bind(value))
	combo.Input.Placeholder(tr(label))
	matches := func() []string {
		typed := ""
		if combo.Filtering() {
			typed = strings.ToLower(strings.TrimSpace(combo.Filter()))
		}
		var found []string
		for _, ref := range a.worktreeRefOptions() {
			if typed == "" || strings.Contains(strings.ToLower(ref), typed) {
				found = append(found, ref)
			}
		}
		return found
	}
	// Enter while typing takes the best match.
	combo.Input.OnSubmit(handler(func() {
		if found := matches(); combo.Open() && combo.Filtering() && len(found) > 0 {
			*value = found[0]
			combo.Close()
		}
	}))
	rounded := themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })
	field := recordedInput(sunken(combo.Input.Element)).Label(tr(label)).Style(s.Width(s.Fill), s.MinWidth(0),
		s.Padding(7, 10), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), rounded)
	window := ui.Current()
	combo.Popup(func(panel ui.Element) {
		panel.Style(s.Padding(4), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), rounded)
		filterPopupList(ui.Untrack(window.Theme), func() {
			ui.DynamicOn(live(func() string {
				found := matches()
				shown := found[:min(len(found), refPickerLimit)]
				more := ""
				if rest := len(found) - len(shown); rest > 0 {
					more = trf("%d more — type to narrow the list", rest)
				}
				return more + "\x00" + strings.Join(shown, "\x00")
			}), func(key string) {
				parts := strings.Split(key, "\x00")
				for _, ref := range parts[1:] {
					if ref == "" {
						continue
					}
					combo.Item(ref).Style(s.Padding(7, 10), s.Checked(s.Background(s.Palette.SurfaceHover))).
						Children(func() { ui.Text(ref).Style(s.SingleLine(true)).Tooltip(ref) })
				}
				if parts[0] != "" {
					ui.Row().Style(s.Padding(7, 10)).Children(func() {
						ui.Text(parts[0]).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
					})
				}
			})
			comboEmpty(combo, tr("No matches"))
		})
	})
	return field
}
