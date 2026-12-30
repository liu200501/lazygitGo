package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// codeLineEnding is how the document's lines end, as the header names it: LF,
// CRLF or CR, or Mixed where the file has more than one.
func codeLineEnding(document *codeDocument) string {
	if document == nil || document.state == nil || document.state.Buffer == nil {
		return ""
	}
	buffer := document.state.Buffer
	if buffer.MixedLineEndings() {
		return "Mixed"
	}
	switch buffer.LineEnding() {
	case "\r\n":
		return "CRLF"
	case "\r":
		return "CR"
	}
	return "LF"
}

// convertCodeLineEndings makes every line of the open file end in code.
func (a *app) convertCodeLineEndings(document *codeDocument, code string) {
	if document != nil && document.state != nil && !document.readOnly {
		document.state.Buffer.SetLineEnding(code)
		a.changed()
	}
}

// lineEndingCommandState allows a conversion while the Editor has a file that
// can be changed open.
func lineEndingCommandState(ctx commandContext) commandState {
	state := readyAppState(ctx)
	if !state.Enabled {
		return state
	}
	if document := ctx.App.activeCodeDocument(); document == nil || document.readOnly || document.state == nil || ctx.App.workspaceTab != sectionCode {
		state.Enabled, state.DisabledReason = false, "Open a file in the Editor first."
	}
	return state
}

// codeLineEndingButton shows the line ending beside the document's other
// buttons and opens a menu that converts every line to another one. A file
// that mixes endings is flagged, since Git then shows lines as changed that
// only differ in how they end. Converting is a change to the file like any
// other: it is saved, or not, by the user.
func (a *app) codeLineEndingButton(document *codeDocument) {
	label := live(func() string {
		if document.state != nil {
			document.state.Version() // follows the edits
		}
		return codeLineEnding(document)
	})
	ui.DynamicOn(label, func(ending string) {
		if ending == "" {
			return
		}
		button := quietButton(6).Style(wideButtonSize())
		button.Label(tr("Line endings")).Disabled(liveBool(func() bool { return document.readOnly }))
		tip := trf("Line endings: %s. Click to convert the file.", ending)
		if ending == "Mixed" {
			tip = tr("This file mixes line endings, which Git shows as changed lines. Click to make them all alike.")
		}
		button.Tooltip(tip)
		button.Children(func() {
			colour := s.TextColor(s.Palette.TextMuted)
			if ending == "Mixed" {
				colour = s.TextColor(s.Palette.Warning)
			}
			ui.Text(ending).Style(smallText(1), colour, s.SingleLine(true))
		})
		button.PopoverMenuButton(safeEvent(func(m *ui.Menu) {
			for _, choice := range []struct{ name, code string }{{"LF", "\n"}, {"CRLF", "\r\n"}, {"CR", "\r"}} {
				choice := choice
				item := m.Item(choice.name).OnClick(handler(func() {
					a.convertCodeLineEndings(document, choice.code)
				}))
				if ending == choice.name {
					item.Icon(activeGroupDot())
				}
			}
		}))
	})
}
