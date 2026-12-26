package app

import (
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// terminalPreviewState is the Settings page's static terminal sample, made
// once per app and retuned as the settings change.
type terminalPreviewState struct {
	pane    *terminal.Terminal
	font    terminal.Font
	theme   terminal.Theme
	text    string
	err     error
	started bool
}

// terminalPreviewConn holds a static terminal open without starting a shell,
// as Kero's previewConn does.
type terminalPreviewConn struct {
	done chan struct{}
	once sync.Once
}

func (p *terminalPreviewConn) Read([]byte) (int, error) {
	<-p.done
	return 0, io.EOF
}

func (p *terminalPreviewConn) Write(data []byte) (int, error) { return len(data), nil }

func (p *terminalPreviewConn) Close() error {
	p.once.Do(func() { close(p.done) })
	return nil
}

// Resize keeps the sample's fixed grid while its view clips to the space available.
func (p *terminalPreviewConn) Resize(cols, rows int) error { return nil }

func (a *app) closeTerminalPreview() {
	if a.termPreview.pane != nil {
		_ = a.termPreview.pane.Close()
	}
	a.termPreview = terminalPreviewState{}
}

// terminalSettings is the Settings sidebar's "Terminal (Kero)" page: Kero's
// terminal appearance and behavior, with a live preview.
func (a *app) terminalSettings() {
	settingsSection(func() {
		settingsGroup(terminalIcon, "Terminal (Kero)", "Kero terminal appearance and behavior",
			func() {
				iconTextButton("Restore defaults", "Restore the Kero terminal defaults", refreshIcon, false, a.resetTerminalSettings)
			})
		settingsChoiceCard("Terminal preview", "Live preview of the terminal font and theme", func() {
			a.terminalPreview()
		})
		ui.Divider()
		settingsGroup(fontIcon, "Font", "")
		settingRow("Font family", "", func() {
			a.terminalFontFamilySelect()
		})
		settingRow("Font size", "", func() {
			a.terminalChoiceSelect("Font size", []string{"10", "11", "12", "13", "14", "15", "16", "18", "20", "22", "24", "28"},
				func() string { return formatTerminalNumber(float64(a.terminalFontSizeOrDefault())) },
				func(v string) {
					if n, err := strconv.ParseFloat(v, 32); err == nil {
						a.settings.TerminalFontSize = float32(n)
						a.settingsChanged()
					}
				})
		})
		settingRow("Font weight", "", func() {
			a.terminalChoiceSelect("Font weight", []string{"300", "400", "500", "600"},
				func() string { return strconv.Itoa(a.terminalFontWeightOrDefault()) },
				func(v string) {
					if n, err := strconv.Atoi(v); err == nil {
						a.settings.TerminalFontWeight = n
						a.settingsChanged()
					}
				})
		})
		a.terminalFloatSlider("Cell width", 0.8, 2, 0.01,
			func() float64 { return float64(a.terminalCellWidthOrDefault()) },
			func(v float64) { a.settings.TerminalCellWidth = float32(int(v*100+0.5)) / 100 })
		a.terminalFloatSlider("Line height", 1, 2, 0.01,
			func() float64 { return float64(a.terminalLineHeightOrDefault()) },
			func(v float64) { a.settings.TerminalLineHeight = float32(int(v*100+0.5)) / 100 })
		settingRow("Ligatures", "", func() {
			settingsSwitch("Ligatures", "Ligatures", bindFunc(func() bool { return a.settings.TerminalLigatures }, func(on bool) {
				a.settings.TerminalLigatures = on
				a.settingsChanged()
			}))
		})
		settingRow("Font features", "Comma-separated OpenType tags, such as ss01, -calt", func() {
			a.terminalFontFeaturesField()
		})
		settingRow("Thicken", "", func() {
			settingsSwitch("Thicken", "Thicken", bindFunc(func() bool { return a.settings.TerminalThicken }, func(on bool) {
				a.settings.TerminalThicken = on
				a.settingsChanged()
			}))
		})
		settingRow("Dim unfocused terminals", "", func() {
			settingsSwitch("Dim unfocused terminals", "Dim unfocused terminals", bindFunc(func() bool { return a.settings.TerminalDimUnfocused }, func(on bool) {
				a.settings.TerminalDimUnfocused = on
				a.settingsChanged()
			}))
		})
		a.terminalFloatSlider("Minimum contrast", 1, 21, 0.5,
			func() float64 { return float64(a.terminalMinContrastOrDefault()) },
			func(v float64) { a.settings.TerminalMinContrast = float32(int(v*10+0.5)) / 10 })
		ui.Divider()
		settingsGroup(settingsIcon, "Cursor", "")
		settingRow("Cursor shape", "", func() {
			a.terminalChoiceSelect("Cursor shape", terminalCursorChoices,
				func() string { return a.terminalCursorOrDefault() },
				func(v string) { a.settings.TerminalCursor = v; a.settingsChanged() })
		})
		settingRow("Blink", "", func() {
			settingsSwitch("Blink", "Blink", bindFunc(func() bool { return a.settings.TerminalCursorBlink }, func(on bool) {
				a.settings.TerminalCursorBlink = on
				a.settingsChanged()
			}))
		})
		ui.Divider()
		settingsGroup(terminalIcon, "Input", "")
		settingRow("Option as Alt", "", func() {
			settingsSwitch("Option as Alt", "Option as Alt", bindFunc(func() bool { return a.settings.TerminalOptionAsAlt }, func(on bool) {
				a.settings.TerminalOptionAsAlt = on
				a.settingsChanged()
			}))
		})
		settingRow("Copy on select", "", func() {
			settingsSwitch("Copy on select", "Copy on select", bindFunc(func() bool { return a.settings.TerminalCopyOnSelect }, func(on bool) {
				a.settings.TerminalCopyOnSelect = on
				a.settingsChanged()
			}))
		})
		settingRow("Right click action", "", func() {
			a.terminalChoiceSelect("Right click action", terminalRightClickChoices,
				func() string { return a.terminalRightClickOrDefault() },
				func(v string) { a.settings.TerminalRightClick = v; a.settingsChanged() })
		})
		settingRow("Clipboard read", "", func() {
			a.terminalChoiceSelect("Clipboard read", terminalClipboardChoices,
				func() string { return a.terminalClipboardOrDefault() },
				func(v string) { a.settings.TerminalClipboard = v; a.settingsChanged() })
		})
		ui.Divider()
		settingsGroup(settingsIcon, "Scrolling", "")
		settingRow("Wheel scroll rows", "", func() {
			a.terminalChoiceSelect("Wheel scroll rows", []string{"1", "2", "3", "4", "5", "6", "8", "10"},
				func() string { return formatTerminalNumber(float64(a.terminalScrollDiscreteOrDefault())) },
				func(v string) {
					if n, err := strconv.ParseFloat(v, 32); err == nil {
						a.settings.TerminalScrollDiscrete = float32(n)
						a.settingsChanged()
					}
				})
		})
		a.terminalFloatSlider("Trackpad scroll multiplier", 0.25, 3, 0.05,
			func() float64 { return float64(a.terminalScrollPrecisionOrDefault()) },
			func(v float64) { a.settings.TerminalScrollPrecision = float32(int(v*20+0.5)) / 20 })
		ui.Divider()
		settingsGroup(themeIcon, "Terminal theme", "")
		settingRow("Light theme", "", func() {
			a.terminalThemeSelect("Light theme", func() string {
				if v := strings.TrimSpace(a.settings.TerminalLightTheme); v != "" {
					return v
				}
				return defaultTerminalLightTheme
			}, func(v string) {
				a.settings.TerminalLightTheme = v
				a.settingsChanged()
			})
		})
		settingRow("Dark theme", "", func() {
			a.terminalThemeSelect("Dark theme", func() string {
				if v := strings.TrimSpace(a.settings.TerminalDarkTheme); v != "" {
					return v
				}
				return defaultTerminalDarkTheme
			}, func(v string) {
				a.settings.TerminalDarkTheme = v
				a.settingsChanged()
			})
		})
		settingsNote(tr("Follows the app theme instead"), 1).Style(s.MaxWidth(480))
	})
}

func (a *app) resetTerminalSettings() {
	s := a.settings
	s.TerminalConfigured = false
	a.settings = normalizeTerminalSettings(s)
	a.settingsChanged()
}

func formatTerminalNumber(v float64) string {
	if v == float64(int(v)) {
		return strconv.Itoa(int(v))
	}
	return strconv.FormatFloat(v, 'f', -1, 32)
}

func (a *app) terminalFontSizeOrDefault() float32 {
	if a.settings.TerminalFontSize > 0 {
		return a.settings.TerminalFontSize
	}
	return defaultTerminalFontSize
}

func (a *app) terminalFontWeightOrDefault() int {
	if a.settings.TerminalFontWeight > 0 {
		return a.settings.TerminalFontWeight
	}
	return defaultTerminalFontWeight
}

func (a *app) terminalCellWidthOrDefault() float32 {
	if a.settings.TerminalCellWidth > 0 {
		return a.settings.TerminalCellWidth
	}
	return defaultTerminalCellWidth
}

func (a *app) terminalLineHeightOrDefault() float32 {
	if a.settings.TerminalLineHeight > 0 {
		return a.settings.TerminalLineHeight
	}
	return defaultTerminalLineHeight
}

func (a *app) terminalMinContrastOrDefault() float32 {
	if a.settings.TerminalMinContrast >= 1 {
		return a.settings.TerminalMinContrast
	}
	return defaultTerminalMinContrast
}

func (a *app) terminalCursorOrDefault() string {
	if slices.Contains(terminalCursorChoices, a.settings.TerminalCursor) {
		return a.settings.TerminalCursor
	}
	return defaultTerminalCursor
}

func (a *app) terminalClipboardOrDefault() string {
	if slices.Contains(terminalClipboardChoices, a.settings.TerminalClipboard) {
		return a.settings.TerminalClipboard
	}
	return defaultTerminalClipboard
}

func (a *app) terminalRightClickOrDefault() string {
	if slices.Contains(terminalRightClickChoices, a.settings.TerminalRightClick) {
		return a.settings.TerminalRightClick
	}
	return defaultTerminalRightClick
}

func (a *app) terminalScrollPrecisionOrDefault() float32 {
	if a.settings.TerminalScrollPrecision > 0 {
		return a.settings.TerminalScrollPrecision
	}
	return defaultTerminalScrollPrecision
}

func (a *app) terminalScrollDiscreteOrDefault() float32 {
	if a.settings.TerminalScrollDiscrete > 0 {
		return a.settings.TerminalScrollDiscrete
	}
	return defaultTerminalScrollDiscrete
}

func terminalLabelChoice(label string) string {
	switch label {
	case "block":
		return "Block"
	case "bar":
		return "Bar"
	case "underline":
		return "Underline"
	case "menu":
		return "Context menu"
	case "paste":
		return "Paste"
	case "copyOrPaste":
		return "Copy or paste"
	case "ask":
		return "Ask"
	case "allow":
		return "Allow"
	case "deny":
		return "Deny"
	case "background":
		return "Background"
	case "extend":
		return "Extend"
	case "extend-always":
		return "Extend always"
	default:
		return label
	}
}

func terminalChoiceValue(label string, choices []string) string {
	for _, choice := range choices {
		if tr(terminalLabelChoice(choice)) == label || choice == label {
			return choice
		}
	}
	return label
}

func (a *app) terminalChoiceSelect(name string, choices []string, get func() string, set func(string)) {
	labels := func() []string {
		out := make([]string, 0, len(choices)+1)
		for _, choice := range choices {
			out = append(out, tr(terminalLabelChoice(choice)))
		}
		current := terminalLabelChoice(get())
		if !slices.Contains(out, current) {
			out = append(out, current)
		}
		return out
	}
	choice := bindFunc(func() string { return tr(terminalLabelChoice(get())) }, func(label string) {
		set(terminalChoiceValue(label, choices))
	})
	recordedInput(ui.Select(choice, live(labels))).Label(tr(name)).Style(s.Grow(1))
}

func (a *app) terminalFloatSlider(label string, lo, hi, step float64, get func() float64, set func(float64)) {
	settingRow(label, "", func() {
		ui.Text(live(func() string { return fmt.Sprintf("%.2f", get()) })).
			Style(s.TextColor(s.Palette.TextMuted), s.Width(44))
		recordedInput(ui.Slider(bindFunc(get, func(v float64) {
			set(v)
			a.settingsChanged()
		}), lo, hi).Step(step).Label(tr(label)).Style(s.Width(170)))
	})
}

func terminalFontFamilyLabel(family string) string {
	if strings.TrimSpace(family) == "" || strings.EqualFold(strings.TrimSpace(family), "monospace") {
		return tr("System font")
	}
	return family
}

func terminalFontFamilyValue(label string) string {
	if label == tr("System font") {
		return "monospace"
	}
	return label
}

func terminalFontFamilyChoices(current string) []string {
	out := []string{tr("System font")}
	seen := map[string]bool{}
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" || seen[name] || strings.EqualFold(name, "monospace") {
			return
		}
		seen[name] = true
		out = append(out, name)
	}
	if current != "" && !strings.EqualFold(current, "monospace") {
		add(current)
	}
	add(defaultTerminalFontFamily)
	for _, family := range ui.FontFamilies() {
		if family.Monospaced {
			add(family.Name)
		}
	}
	return out
}

func (a *app) terminalFontFamilySelect() {
	choice := bindFunc(func() string { return terminalFontFamilyLabel(a.settings.TerminalFontFamily) }, func(label string) {
		a.settings.TerminalFontFamily = terminalFontFamilyValue(label)
		a.settingsChanged()
	})
	options := live(func() []string { return terminalFontFamilyChoices(a.settings.TerminalFontFamily) })
	recordedInput(ui.Select(choice, options)).Label(tr("Font family")).Style(s.Grow(1))
}

func (a *app) terminalThemeSelect(name string, get func() string, set func(string)) {
	options := live(func() []string {
		names := terminalThemeNames()
		if current := get(); current != "" && !slices.Contains(names, current) {
			names = append([]string{current}, names...)
		}
		return names
	})
	choice := bindFunc(get, set)
	recordedInput(ui.Select(choice, options)).Label(tr(name)).Style(s.Grow(1))
}

func (a *app) terminalFontFeaturesField() {
	if !a.settingsUI.terminalFontFeaturesEditing {
		a.settingsUI.terminalFontFeaturesDraft = strings.Join(a.settings.TerminalFontFeatures, ", ")
	}
	input := ui.TextInput(bind(&a.settingsUI.terminalFontFeaturesDraft))
	input.Label(tr("Font features")).Style(s.Grow(1))
	recordedField(input.Element)
	a.settingsUI.terminalFontFeaturesEditing = input.Focused()
	apply := func() {
		features := parseTerminalFontFeatures(a.settingsUI.terminalFontFeaturesDraft)
		if !slices.Equal(features, a.settings.TerminalFontFeatures) {
			a.settings.TerminalFontFeatures = features
			a.settingsChanged()
		}
	}
	input.OnSubmit(handler(apply))
	if !a.settingsUI.terminalFontFeaturesEditing {
		apply()
	}
}

func terminalFontsEqual(a, b terminal.Font) bool {
	return a.Family == b.Family && a.Size == b.Size && a.Weight == b.Weight &&
		slices.Equal(a.Features, b.Features) && a.CellWidth == b.CellWidth &&
		a.LineHeight == b.LineHeight && a.Thicken == b.Thicken
}

// ensureTerminalPreview makes or retunes the static sample terminal.
func (a *app) ensureTerminalPreview(font terminal.Font, th *terminal.Theme) {
	if a.termPreview.pane == nil && !a.termPreview.started {
		a.termPreview.started = true
		conn := &terminalPreviewConn{done: make(chan struct{})}
		pane, err := terminal.New(terminal.Options{
			Conn: conn, ResizeByConn: true,
			Font: font, Theme: th, DarkTheme: th,
			Padding: terminal.Padding{X: -1, Y: -1}, Scrollback: -1,
		})
		if err != nil {
			_ = conn.Close()
			a.termPreview.err = err
			return
		}
		pane.Resize(80, 3)
		// Nerd Fonts' folder and branch icons expose missing font coverage.
		pane.Feed([]byte("\x1b[?25l\x1b[34m\uf07b ~/dev/kero \x1b[35m\ue0a0 main \x1b[32m✔\x1b[0mgit status\r\n" +
			"modified:   \x1b[31msettings_view.go\x1b[0m\r\n" +
			"\x1b[35mfunc \x1b[34mmain\x1b[0m() { x := a != b && c >= d => ok }"))
		a.termPreview.pane = pane
		a.termPreview.font = font
		a.termPreview.theme = *th
		a.termPreview.text = strings.TrimSpace(pane.Text())
		return
	}
	if a.termPreview.pane == nil {
		return
	}
	if !terminalFontsEqual(a.termPreview.font, font) {
		a.termPreview.pane.SetFont(font)
		a.termPreview.font = font
	}
	if a.termPreview.theme != *th {
		a.termPreview.pane.SetTheme(th, th)
		a.termPreview.theme = *th
	}
}

// terminalPreview uses the terminals' renderer for the font, cell geometry
// and colors of the current appearance, as Kero's terminal preview does.
func (a *app) terminalPreview() {
	window := ui.Current()
	light, dark := a.terminalThemes()
	th := light
	if window.Theme().Dark {
		th = dark
	}
	font := a.terminalFont()
	a.ensureTerminalPreview(font, th)
	box := ui.Column().Style(s.Padding(16, 18), s.Gap(0), s.Radius(12), s.Background(th.Background),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
		metrics := (ui.Font{Family: font.Family, Size: font.Size, Weight: font.Weight, Thicken: font.Thicken}).Metrics()
		rowHeight := float32(math.Ceil(float64((metrics.Ascent + metrics.Descent + metrics.LineGap) * font.LineHeight)))
		switch {
		case a.termPreview.err != nil:
			ui.Text(trf("The terminal preview could not be loaded: %s", safeError(a.termPreview.err))).
				Style(s.TextColor(s.Palette.TextMuted))
		case a.termPreview.pane != nil:
			terminal.View(a.termPreview.pane).
				Style(s.Height(3*rowHeight), s.NoShrink(true)).
				IgnoreInput(liveBool(func() bool { return true })).
				Role(ui.RoleText).Label(a.termPreview.text)
		default:
			ui.Box().Style(s.Height(3*rowHeight), s.NoShrink(true))
		}
		ui.Row().Style(s.Gap(4), s.Margin(10, 0, 0, 0)).Children(func() {
			for i := range 16 {
				ui.Box().Style(s.Width(16), s.Height(10), s.Radius(3), s.Background(th.Palette[i]))
			}
		})
	})
	box.Label(tr("Terminal preview"))
}
