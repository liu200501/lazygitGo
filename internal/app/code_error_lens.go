package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui/editor"
)

// errorLensLine is what Error Lens shows for one line: the message of its most
// severe diagnostic, and how many more the line has.
type errorLensLine struct {
	line     int
	severity editor.Severity
	message  string
	more     int
	// all are every message on the line, worst first, for the gutter tooltip.
	all []errorLensTip
}

type errorLensTip struct {
	severity editor.Severity
	message  string
}

// errorLensMaxMessage keeps a long message from pushing the code away; the
// whole message stays in the hover card.
const errorLensMaxMessage = 120

// errorLensMask is a set of severities, one bit for each.
type errorLensMask uint8

func (m errorLensMask) has(severity editor.Severity) bool { return m&(1<<severity) != 0 }

var errorLensKeys = []struct {
	key      string
	severity editor.Severity
}{
	{"error", editor.SeverityError}, {"warning", editor.SeverityWarning},
	{"info", editor.SeverityInfo}, {"hint", editor.SeverityHint},
}

// errorLensDefault is what Error Lens shows until the settings choose.
var errorLensDefault = []string{"error", "warning"}

func errorLensHas(chosen []string, key string) bool {
	if chosen == nil {
		chosen = errorLensDefault
	}
	return slices.Contains(chosen, key)
}

// errorLensToggle adds or removes key, keeping the keys in severity order.
func errorLensToggle(chosen []string, key string, on bool) []string {
	out := []string{}
	for _, k := range errorLensKeys {
		if k.key == key && on || k.key != key && errorLensHas(chosen, k.key) {
			out = append(out, k.key)
		}
	}
	return out
}

// errorLensLines groups diagnostics by the line they start on, leaving out the
// severities not in shownMask.
func errorLensLines(diagnostics []editor.Diagnostic, lineOf func(offset int) int, shownMask errorLensMask) []errorLensLine {
	byLine := map[int]*errorLensLine{}
	var order []int
	for _, d := range diagnostics {
		if !shownMask.has(d.Severity) || strings.TrimSpace(d.Message) == "" {
			continue
		}
		line := lineOf(d.Start)
		shown, ok := byLine[line]
		if !ok {
			byLine[line] = &errorLensLine{line: line, severity: d.Severity, message: errorLensMessage(d.Message),
				all: []errorLensTip{{d.Severity, errorLensMessage(d.Message)}}}
			order = append(order, line)
			continue
		}
		shown.all = append(shown.all, errorLensTip{d.Severity, errorLensMessage(d.Message)})
		shown.more++
		if d.Severity < shown.severity {
			shown.severity, shown.message = d.Severity, errorLensMessage(d.Message)
		}
	}
	slices.Sort(order)
	for _, shown := range byLine {
		slices.SortStableFunc(shown.all, func(a, b errorLensTip) int { return int(a.severity) - int(b.severity) })
	}
	out := make([]errorLensLine, 0, len(order))
	for _, line := range order {
		out = append(out, *byLine[line])
	}
	return out
}

// errorLensMessage is the first line of a message, cut to a readable length.
func errorLensMessage(message string) string {
	message = strings.TrimSpace(message)
	if i := strings.IndexByte(message, '\n'); i >= 0 {
		message = strings.TrimSpace(message[:i])
	}
	if runes := []rune(message); len(runes) > errorLensMaxMessage {
		message = string(runes[:errorLensMaxMessage]) + "…"
	}
	return message
}

func errorLensColor(severity editor.Severity) style.Color {
	switch severity {
	case editor.SeverityError:
		return style.Palette.Danger
	case editor.SeverityWarning:
		return style.Palette.Warning
	default:
		return style.Palette.TextMuted
	}
}

// errorLensTooltip is the gutter card of a line: each message with its
// severity, and a count of those that did not fit.
func errorLensTooltip(tips []errorLensTip) string {
	const most = 6
	var lines []string
	for i, tip := range tips {
		if i == most {
			lines = append(lines, fmt.Sprintf("…and %d more", len(tips)-most))
			break
		}
		lines = append(lines, errorLensSeverityName(tip.severity)+": "+tip.message)
	}
	return strings.Join(lines, "\n")
}

func errorLensSeverityName(severity editor.Severity) string {
	for _, k := range errorLensKeys {
		if k.severity == severity {
			return k.key
		}
	}
	return "problem"
}

func errorLensIcon(severity editor.Severity) editor.GutterIcon {
	switch severity {
	case editor.SeverityError:
		return editor.GutterError
	case editor.SeverityWarning:
		return editor.GutterWarning
	default:
		return editor.GutterInfo
	}
}

// errorLensSeverities are the severities the settings ask to see, and whether
// Error Lens is on at all.
func (a *app) errorLensSeverities() (errorLensMask, bool) {
	if !a.settings.EditorErrorLens {
		return 0, false
	}
	var mask errorLensMask
	for _, k := range errorLensKeys {
		if errorLensHas(a.settings.EditorErrorLensSeverities, k.key) {
			mask |= 1 << k.severity
		}
	}
	return mask, true
}

// syncErrorLens tints the lines that have diagnostics and ends each with its
// message, as the Error Lens extension does. It does nothing while neither the
// text, the diagnostics nor the settings have changed.
func (a *app) syncErrorLens(document *codeDocument) {
	if document == nil || document.state == nil || document.state.Buffer == nil {
		return
	}
	mask, on := a.errorLensSeverities()
	var diagnostics []editor.Diagnostic
	if on {
		diagnostics = document.state.Diagnostics()
	}
	version := document.state.Buffer.Version()
	if document.lensVersion == version && document.lensOn == on && document.lensMask == mask &&
		slices.Equal(document.lensSource, diagnostics) {
		return
	}
	document.lensVersion, document.lensOn, document.lensMask, document.lensSource = version, on, mask, diagnostics

	var inlays []editor.Inlay
	var backgrounds []editor.LineBackground
	var marks []editor.GutterMark
	if on {
		snapshot := document.state.Buffer.Snapshot()
		lines := errorLensLines(diagnostics, func(offset int) int { return document.state.Buffer.Pos(offset).Line }, mask)
		for _, shown := range lines {
			text := "  " + shown.message
			if shown.more > 0 {
				text += fmt.Sprintf("  +%d", shown.more)
			}
			color := errorLensColor(shown.severity)
			inlays = append(inlays, editor.Inlay{
				Offset: snapshot.LineEnd(shown.line), Text: text, Trailing: true, Ellipsis: "…", Color: color,
			})
			backgrounds = append(backgrounds, editor.LineBackground{First: shown.line, Last: shown.line, Color: color.Alpha(0.10)})
			marks = append(marks, editor.GutterMark{Line: shown.line, Color: color, Icon: errorLensIcon(shown.severity), Tooltip: errorLensTooltip(shown.all)})
		}
	}
	document.lensInlays = inlays
	document.state.LineBackgrounds = backgrounds
	document.lensMarks = marks
	a.applyCodeGutterMarks(document)
	syncCodeDocumentInlays(document)
}

// codeProblemCounts is how many errors and warnings the language servers
// report for an open file; a file that is not open has none to show.
func (a *app) codeProblemCounts(path string) (errors, warnings int) {
	if a.settings.EditorErrorLensHideInExplorer {
		return 0, 0
	}
	document := a.code.documents[path]
	if document == nil {
		return 0, 0
	}
	for _, diagnostics := range document.languageDiagnostics {
		for _, d := range diagnostics {
			switch d.Severity {
			case editor.SeverityError:
				errors++
			case editor.SeverityWarning:
				warnings++
			}
		}
	}
	return errors, warnings
}
