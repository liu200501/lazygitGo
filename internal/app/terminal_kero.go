package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/transfer"
)

// Kero terminal defaults. They are the values the user configured in Kero's
// own config file (font Comic Mono 16, line height 1.27, cell width 0.93,
// weight 400, ligatures on, bar cursor, copy on select, copy-or-paste right
// click, clipboard read allowed, scroll 1/1, light plain, dark meadow); the
// rest are Kero's built-in defaults.
const (
	defaultTerminalFontFamily      = "Comic Mono"
	defaultTerminalFontSize        = float32(16)
	defaultTerminalFontWeight      = 400
	defaultTerminalCellWidth       = float32(0.93)
	defaultTerminalLineHeight      = float32(1.27)
	defaultTerminalMinContrast     = float32(3)
	defaultTerminalPaddingColor    = "extend"
	defaultTerminalCursor          = "bar"
	defaultTerminalClipboard       = "allow"
	defaultTerminalRightClick      = "copyOrPaste"
	defaultTerminalScrollPrecision = float32(1)
	defaultTerminalScrollDiscrete  = float32(1)
	defaultTerminalScrollback      = 4
	defaultTerminalImageLimit      = 64
	defaultTerminalLightTheme      = "plain"
	defaultTerminalDarkTheme       = "meadow"
)

var (
	terminalPaddingColorChoices = []string{"background", "extend", "extend-always"}
	terminalCursorChoices       = []string{"block", "bar", "underline"}
	terminalClipboardChoices    = []string{"ask", "allow", "deny"}
	terminalRightClickChoices   = []string{"menu", "paste", "copyOrPaste"}
)

func normalizeTerminalSettings(s appSettings) appSettings {
	if !s.TerminalConfigured {
		s.TerminalConfigured = true
		s.TerminalFontFamily = defaultTerminalFontFamily
		s.TerminalFontSize = defaultTerminalFontSize
		s.TerminalFontWeight = defaultTerminalFontWeight
		s.TerminalCellWidth = defaultTerminalCellWidth
		s.TerminalLineHeight = defaultTerminalLineHeight
		s.TerminalLigatures = true
		s.TerminalMinContrast = defaultTerminalMinContrast
		s.TerminalDimUnfocused = true
		s.TerminalPaddingColor = defaultTerminalPaddingColor
		s.TerminalCursor = defaultTerminalCursor
		s.TerminalCursorBlink = true
		s.TerminalCopyOnSelect = true
		s.TerminalFontZoom = true
		s.TerminalClipboard = defaultTerminalClipboard
		s.TerminalRightClick = defaultTerminalRightClick
		s.TerminalScrollPrecision = defaultTerminalScrollPrecision
		s.TerminalScrollDiscrete = defaultTerminalScrollDiscrete
		s.TerminalScrollback = defaultTerminalScrollback
		s.TerminalImageLimit = defaultTerminalImageLimit
		s.TerminalLightTheme = defaultTerminalLightTheme
		s.TerminalDarkTheme = defaultTerminalDarkTheme
	}
	if strings.TrimSpace(s.TerminalFontFamily) == "" {
		s.TerminalFontFamily = "monospace"
	}
	if s.TerminalFontSize < 8 || s.TerminalFontSize > 36 {
		s.TerminalFontSize = defaultTerminalFontSize
	}
	s.TerminalFontWeight = normalizeFontWeight(s.TerminalFontWeight, defaultTerminalFontWeight)
	if s.TerminalCellWidth < 0.5 || s.TerminalCellWidth > 3 {
		s.TerminalCellWidth = defaultTerminalCellWidth
	}
	if s.TerminalLineHeight < 0.8 || s.TerminalLineHeight > 3 {
		s.TerminalLineHeight = defaultTerminalLineHeight
	}
	if s.TerminalMinContrast < 1 || s.TerminalMinContrast > 21 {
		s.TerminalMinContrast = defaultTerminalMinContrast
	}
	if !slices.Contains(terminalPaddingColorChoices, s.TerminalPaddingColor) {
		s.TerminalPaddingColor = defaultTerminalPaddingColor
	}
	if !slices.Contains(terminalCursorChoices, s.TerminalCursor) {
		s.TerminalCursor = defaultTerminalCursor
	}
	if !slices.Contains(terminalClipboardChoices, s.TerminalClipboard) {
		s.TerminalClipboard = defaultTerminalClipboard
	}
	if !slices.Contains(terminalRightClickChoices, s.TerminalRightClick) {
		s.TerminalRightClick = defaultTerminalRightClick
	}
	if s.TerminalScrollPrecision < 0.01 || s.TerminalScrollPrecision > 10 {
		s.TerminalScrollPrecision = defaultTerminalScrollPrecision
	}
	if s.TerminalScrollDiscrete < 0.01 || s.TerminalScrollDiscrete > 100 {
		s.TerminalScrollDiscrete = defaultTerminalScrollDiscrete
	}
	if s.TerminalScrollback < 1 || s.TerminalScrollback > 1024 {
		s.TerminalScrollback = defaultTerminalScrollback
	}
	if s.TerminalImageLimit < 1 || s.TerminalImageLimit > 4096 {
		s.TerminalImageLimit = defaultTerminalImageLimit
	}
	s.TerminalFontFeatures = normalizeTerminalFontFeatures(s.TerminalFontFeatures)
	if strings.TrimSpace(s.TerminalLightTheme) == "" {
		s.TerminalLightTheme = defaultTerminalLightTheme
	}
	if strings.TrimSpace(s.TerminalDarkTheme) == "" {
		s.TerminalDarkTheme = defaultTerminalDarkTheme
	}
	return s
}

func normalizeTerminalFontFeatures(features []string) []string {
	var out []string
	for _, f := range features {
		for _, part := range strings.FieldsFunc(f, func(r rune) bool { return r == ',' || r == ';' || r == '\n' || r == '\r' }) {
			if part = strings.TrimSpace(part); part != "" {
				out = append(out, part)
			}
		}
	}
	return out
}

func parseTerminalFontFeatures(text string) []string {
	return normalizeTerminalFontFeatures([]string{text})
}

// terminalFontFeatures builds the font's OpenType features as Kero does:
// ligatures off unless wanted, then the user's font-feature, which wins for
// the tags it names.
func terminalFontFeatures(ligatures bool, features []string) []string {
	var fs []string
	if !ligatures {
		for _, tag := range []string{"calt", "liga", "dlig"} {
			if !slices.ContainsFunc(features, func(f string) bool { return terminalFeatureTag(f) == tag }) {
				fs = append(fs, "-"+tag)
			}
		}
	}
	return append(fs, features...)
}

func terminalFeatureTag(f string) string {
	tag, _, _ := strings.Cut(strings.TrimLeft(strings.TrimSpace(f), "+-"), "=")
	return tag
}

// terminalFont is the font the terminals use, from the settings with Kero's
// defaults for anything a fresh app leaves zero.
func (a *app) terminalFont() terminal.Font {
	s := a.settings
	family := strings.TrimSpace(s.TerminalFontFamily)
	if family == "" {
		family = defaultTerminalFontFamily
	}
	size := s.TerminalFontSize
	if size <= 0 {
		size = defaultTerminalFontSize
	}
	weight := s.TerminalFontWeight
	if weight <= 0 {
		weight = defaultTerminalFontWeight
	}
	cellWidth := s.TerminalCellWidth
	if cellWidth <= 0 {
		cellWidth = defaultTerminalCellWidth
	}
	lineHeight := s.TerminalLineHeight
	if lineHeight <= 0 {
		lineHeight = defaultTerminalLineHeight
	}
	return terminal.Font{
		Family:     family,
		Size:       size,
		Weight:     weight,
		Features:   terminalFontFeatures(s.TerminalLigatures, s.TerminalFontFeatures),
		CellWidth:  cellWidth,
		LineHeight: lineHeight,
		Thicken:    s.TerminalThicken,
	}
}

// terminalThemes returns the light and dark terminal themes the settings
// choose, from Kero's themes or Ghostty's.
func (a *app) terminalThemes() (light, dark *terminal.Theme) {
	lightName := strings.TrimSpace(a.settings.TerminalLightTheme)
	if lightName == "" {
		lightName = defaultTerminalLightTheme
	}
	darkName := strings.TrimSpace(a.settings.TerminalDarkTheme)
	if darkName == "" {
		darkName = defaultTerminalDarkTheme
	}
	return terminalThemeByName(lightName, false), terminalThemeByName(darkName, true)
}

// terminalThemeKey identifies the chosen terminal theme pair, so a session
// applies a new theme only once.
func (a *app) terminalThemeKey() string {
	if a.settings.TerminalFollowTheme {
		return "app"
	}
	light := strings.TrimSpace(a.settings.TerminalLightTheme)
	if light == "" {
		light = defaultTerminalLightTheme
	}
	dark := strings.TrimSpace(a.settings.TerminalDarkTheme)
	if dark == "" {
		dark = defaultTerminalDarkTheme
	}
	return light + "|" + dark
}

func terminalCursorStyle(name string) terminal.CursorStyle {
	switch name {
	case "bar":
		return terminal.CursorBar
	case "underline":
		return terminal.CursorUnderline
	default:
		return terminal.CursorBlock
	}
}

func terminalClipboardAccess(name string) terminal.ClipboardAccess {
	switch name {
	case "allow":
		return terminal.ClipboardAllow
	case "ask":
		return terminal.ClipboardAsk
	default:
		return terminal.ClipboardDeny
	}
}

func terminalRightClickAction(name string) terminal.RightClickAction {
	switch name {
	case "paste":
		return terminal.RightClickPaste
	case "copyOrPaste":
		return terminal.RightClickCopyOrPaste
	default:
		return terminal.RightClickContextMenu
	}
}

func terminalPaddingColor(name string) terminal.PaddingColor {
	switch name {
	case "background":
		return terminal.PaddingBackground
	case "extend-always":
		return terminal.PaddingExtendAlways
	default:
		return terminal.PaddingExtend
	}
}

func terminalScrollbackBytes(megabytes int) int {
	if megabytes < 1 {
		megabytes = defaultTerminalScrollback
	}
	return megabytes << 20
}

func terminalImageLimitBytes(megabytes int) int64 {
	if megabytes < 1 {
		megabytes = defaultTerminalImageLimit
	}
	return int64(megabytes) << 20
}

// applyTerminalOptions fills the options every new terminal receives from the
// settings, as Kero's termOptions does.
func (a *app) applyTerminalOptions(o *terminal.Options) {
	s := a.settings
	o.Font = a.terminalFont()
	if !s.TerminalFollowTheme {
		light, dark := a.terminalThemes()
		o.Theme, o.DarkTheme = light, dark
	}
	o.Cursor = terminalCursorStyle(s.TerminalCursor)
	o.NoBlink = !s.TerminalCursorBlink
	o.OptionAsAlt = s.TerminalOptionAsAlt
	o.ClipboardRead = terminalClipboardAccess(s.TerminalClipboard)
	o.RightClick = terminalRightClickAction(s.TerminalRightClick)
	o.Padding = terminal.Padding{X: 16, Y: 6}
	o.PaddingColor = terminalPaddingColor(s.TerminalPaddingColor)
	contrast := s.TerminalMinContrast
	if contrast < 1 {
		contrast = defaultTerminalMinContrast
	}
	o.MinimumContrast = contrast
	precision := s.TerminalScrollPrecision
	if precision <= 0 {
		precision = defaultTerminalScrollPrecision
	}
	discrete := s.TerminalScrollDiscrete
	if discrete <= 0 {
		discrete = defaultTerminalScrollDiscrete
	}
	o.ScrollMultiplier = terminal.ScrollMultiplier{Precision: precision, Discrete: discrete}
	o.Scrollback = terminalScrollbackBytes(s.TerminalScrollback)
	o.ImageLimit = terminalImageLimitBytes(s.TerminalImageLimit)
}

// zoomTerminal makes every terminal's text bigger or smaller, which Settings
// remembers as the terminal font size.
func (a *app) zoomTerminal(steps int, reset bool) {
	if !a.settings.TerminalFontZoom {
		return
	}
	size := a.settings.TerminalFontSize
	if size <= 0 {
		size = defaultTerminalFontSize
	}
	if reset {
		size = defaultTerminalFontSize
	} else {
		size += float32(steps)
	}
	size = min(max(size, 8), 36)
	if size == a.settings.TerminalFontSize {
		return
	}
	a.settings.TerminalFontSize = size
	a.settingsChanged()
}

// terminalAppliedSettings is what the live terminals last received, so a
// settings change retunes them once and only for what changed.
type terminalAppliedSettings struct {
	set             bool
	fontFamily      string
	fontSize        float32
	fontWeight      int
	cellWidth       float32
	lineHeight      float32
	ligatures       bool
	fontFeatures    []string
	thicken         bool
	themeKey        string
	minContrast     float32
	scrollPrecision float32
	scrollDiscrete  float32
	copyOnSelect    bool
}

func (a *app) terminalAppliedSnapshot() terminalAppliedSettings {
	s := a.settings
	return terminalAppliedSettings{
		fontFamily:      s.TerminalFontFamily,
		fontSize:        s.TerminalFontSize,
		fontWeight:      s.TerminalFontWeight,
		cellWidth:       s.TerminalCellWidth,
		lineHeight:      s.TerminalLineHeight,
		ligatures:       s.TerminalLigatures,
		fontFeatures:    slices.Clone(s.TerminalFontFeatures),
		thicken:         s.TerminalThicken,
		themeKey:        a.terminalThemeKey(),
		minContrast:     s.TerminalMinContrast,
		scrollPrecision: s.TerminalScrollPrecision,
		scrollDiscrete:  s.TerminalScrollDiscrete,
		copyOnSelect:    s.TerminalCopyOnSelect,
	}
}

func terminalFontSettingsEqual(a, b terminalAppliedSettings) bool {
	return a.fontFamily == b.fontFamily && a.fontSize == b.fontSize && a.fontWeight == b.fontWeight &&
		a.cellWidth == b.cellWidth && a.lineHeight == b.lineHeight && a.ligatures == b.ligatures &&
		slices.Equal(a.fontFeatures, b.fontFeatures) && a.thicken == b.thicken
}

// applyTerminalSettings gives every open terminal the settings that changed:
// font, theme, minimum contrast, scroll multiplier and copy on select. Options
// a terminal only takes at creation (cursor, clipboard, right click, padding
// color, scrollback, image limit) apply to terminals opened afterwards.
func (a *app) applyTerminalSettings() {
	next := a.terminalAppliedSnapshot()
	prev := a.terminalApplied
	if prev.set && terminalFontSettingsEqual(prev, next) && prev.themeKey == next.themeKey &&
		prev.minContrast == next.minContrast && prev.scrollPrecision == next.scrollPrecision &&
		prev.scrollDiscrete == next.scrollDiscrete && prev.copyOnSelect == next.copyOnSelect {
		return
	}
	first := !prev.set
	a.terminalApplied = next
	a.terminalApplied.set = true
	for i := range a.term.sessions {
		session := &a.term.sessions[i]
		if session.pane == nil {
			continue
		}
		if first || !terminalFontSettingsEqual(prev, next) {
			session.pane.SetFont(a.terminalFont())
		}
		if first || prev.themeKey != next.themeKey {
			a.applyTerminalScheme(session)
		}
		if first || prev.minContrast != next.minContrast {
			session.pane.SetMinimumContrast(next.minContrast)
		}
		if first || prev.scrollPrecision != next.scrollPrecision || prev.scrollDiscrete != next.scrollDiscrete {
			session.pane.SetScrollMultiplier(terminal.ScrollMultiplier{Precision: next.scrollPrecision, Discrete: next.scrollDiscrete})
		}
		if first || prev.copyOnSelect != next.copyOnSelect {
			mode := terminal.CopyOnSelectNone
			if next.copyOnSelect {
				mode = terminal.CopyOnSelectClipboard
			}
			session.pane.SetCopyOnSelect(mode)
		}
	}
}

// pasteImage takes a paste of the clipboard that holds an image and no text,
// as a screenshot copied to the clipboard does, and pastes the path of a file
// with the image instead, as Kero's pasteImage does. Files with no text paste
// as their paths; text pastes as it is.
func (a *app) terminalPasteImage(session *terminalSessionState, d transfer.Data) bool {
	if session == nil || session.pane == nil {
		return false
	}
	if len(d.Formats()) == 0 {
		a.notify("error", "Pasted image", tr("The clipboard could not be read."))
		return true
	}
	if text, _ := d.Read(transfer.Text); len(text) > 0 {
		return false
	}
	if files, _ := d.Files(); len(files) > 0 {
		quoted := make([]string, len(files))
		for i, file := range files {
			quoted[i] = terminalQuotePath(session.shell, file)
		}
		session.pane.Paste(strings.Join(quoted, " "))
		return true
	}
	format, ok := terminalImageToPaste(d)
	if !ok {
		return false
	}
	ext, ok := terminalPasteImageTypes[format]
	if !ok {
		a.notify("error", "Pasted image", tr("The clipboard image format is not supported."))
		return true
	}
	image, err := d.Read(format)
	if err == nil && len(image) == 0 {
		err = errors.New("the image is empty")
	}
	var path string
	if err == nil {
		path, err = savePastedImage(image, ext)
	}
	if err != nil {
		a.notify("error", "Pasted image", trf("Could not save the pasted image: %s", safeError(err)))
		return true
	}
	session.pane.Paste(terminalQuotePath(session.shell, path))
	return true
}

func terminalImageToPaste(d transfer.Data) (transfer.Format, bool) {
	formats := d.Formats()
	if slices.Contains(formats, transfer.PNG) {
		return transfer.PNG, true
	}
	for _, f := range formats {
		if strings.HasPrefix(string(f), "image/") {
			return f, true
		}
	}
	return "", false
}

var terminalPasteImageTypes = map[transfer.Format]string{
	transfer.PNG: ".png",
	"image/jpeg": ".jpg",
	"image/gif":  ".gif",
	"image/webp": ".webp",
}

// terminalPasteDir is where images pasted into terminals are kept as files a
// program takes by their paths.
func terminalPasteDir() string {
	return filepath.Join(os.TempDir(), "lazygitgo-paste")
}

func savePastedImage(data []byte, ext string) (string, error) {
	dir := terminalPasteDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	name := fmt.Sprintf("paste-%d%s", time.Now().UnixNano(), ext)
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// terminalQuotePath writes a path as one word of a shell: of PowerShell on
// Windows, of cmd when that is the shell, else POSIX single quotes.
func terminalQuotePath(shell, path string) string {
	if runtime.GOOS != "windows" {
		return shellQuote(path)
	}
	name := strings.ToLower(strings.TrimSuffix(filepath.Base(strings.ReplaceAll(shell, `\`, "/")), ".exe"))
	switch name {
	case "cmd":
		return `"` + path + `"`
	case "pwsh", "powershell":
		return "'" + strings.ReplaceAll(path, "'", "''") + "'"
	default:
		if strings.Contains(name, "powershell") || strings.Contains(name, "pwsh") {
			return "'" + strings.ReplaceAll(path, "'", "''") + "'"
		}
		return "'" + strings.ReplaceAll(path, "'", "''") + "'"
	}
}
