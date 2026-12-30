package app

import (
	"context"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// terminalOnMac says the terminals have the keys of macOS. It is a seam for tests.
var terminalOnMac = runtime.GOOS == "darwin"

// macLineKeys are the keys by which macOS moves and erases in a line of text,
// with what shells and the prompts of agents know for the same. They are those
// of herdr and of Ghostty.
var macLineKeys = map[boundKey]string{
	{ui.Super, ui.KeyLeft}:      "\x01",
	{ui.Super, ui.KeyRight}:     "\x05",
	{ui.Super, ui.KeyBackspace}: "\x15",
	{ui.Alt, ui.KeyLeft}:        "\x1bb",
	{ui.Alt, ui.KeyRight}:       "\x1bf",
	{ui.Alt, ui.KeyBackspace}:   "\x17",
}

// What Option does (appSettings.TerminalOptionKey).
const (
	optionAuto = ""
	optionAlt  = "alt"
	optionText = "text"
)

// keyboardLayout is the ID of the keyboard's layout, also below an input method.
// It is a seam for tests.
var keyboardLayout = func() string {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	out, _ := exec.CommandContext(ctx, "/usr/bin/defaults", "read", "com.apple.HIToolbox", "AppleCurrentKeyboardLayoutInputSourceID").Output()
	return strings.TrimSpace(string(out))
}

// optionIsAlt says whether a new terminal takes Option for Alt. On the layouts
// for English nobody needs it to write; elsewhere it types letters and brackets.
// It may ask the system, off the main thread.
func optionIsAlt(setting string) bool {
	if !terminalOnMac || setting == optionText {
		return false
	}
	return setting == optionAlt || slices.Contains([]string{
		"com.apple.keylayout.US", "com.apple.keylayout.ABC", "com.apple.keylayout.USInternational-PC",
	}, keyboardLayout())
}

func init() {
	if terminalOnMac {
		settingsSearchCatalog = append(settingsSearchCatalog, settingsSearchOption{settingsPageTerminal, "Option key", optionKeyHint})
		settingsSearchKeywords["Option key"] = "alt meta macos keyboard claude"
		settingsChangedFields["Option key"] = []string{"TerminalOptionKey"}
	}
}

const optionKeyHint = "What Option does in terminals. As Alt, it reaches the shortcuts of programs, such as Claude Code. Automatic does so with the US and ABC keyboard layouts. For terminals opened from now on, and all after a restart"

func (a *app) optionKeySetting() {
	if !terminalOnMac {
		return
	}
	settingRow("Option key", optionKeyHint, func() {
		for _, choice := range []struct{ value, label string }{{optionAuto, "Automatic"}, {optionAlt, "Use as Alt"}, {optionText, "Type special characters"}} {
			settingsOptionButton(tr(choice.label), func() bool { return a.settings.TerminalOptionKey == choice.value }).
				Label(tr("Option key") + ": " + tr(choice.label)).
				OnClick(handler(func() {
					a.settings.TerminalOptionKey = choice.value
					a.settingsChanged()
				}))
		}
	})
}
