package app

import (
	"encoding/json"
	"strings"
	"unicode/utf16"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// signatureCallScan bounds how much text around the caret is read to find the
// call it is in.
const signatureCallScan = 4000

// languageSignature is what a server says of the call the caret is in.
type languageSignature struct {
	label string
	// start and end are the active parameter in label, equal when none is.
	start, end    int
	documentation string
	index, count  int // of the overloads
}

// languageSignatureCard is the signature on screen and the call it is of.
type languageSignatureCard struct {
	shown    bool
	open     int // where the call's parenthesis is
	argument int
	value    languageSignature
}

func parseLanguageServerSignatureHelp(raw json.RawMessage) (languageSignature, bool) {
	type parameter struct {
		Label         json.RawMessage `json:"label"`
		Documentation json.RawMessage `json:"documentation"`
	}
	var help struct {
		Signatures []struct {
			Label           string          `json:"label"`
			Documentation   json.RawMessage `json:"documentation"`
			Parameters      []parameter     `json:"parameters"`
			ActiveParameter *int            `json:"activeParameter"`
		} `json:"signatures"`
		ActiveSignature int  `json:"activeSignature"`
		ActiveParameter *int `json:"activeParameter"`
	}
	if json.Unmarshal(raw, &help) != nil || len(help.Signatures) == 0 {
		return languageSignature{}, false
	}
	index := max(0, min(help.ActiveSignature, len(help.Signatures)-1))
	signature := help.Signatures[index]
	if signature.Label == "" {
		return languageSignature{}, false
	}
	value := languageSignature{label: signature.Label, index: index, count: len(help.Signatures)}
	var notes []string
	// The signature's own active parameter goes before the reply's, and
	// neither means the first.
	active := 0
	if signature.ActiveParameter != nil {
		active = *signature.ActiveParameter
	} else if help.ActiveParameter != nil {
		active = *help.ActiveParameter
	}
	if active >= 0 && active < len(signature.Parameters) {
		value.start, value.end = languageSignatureParameter(signature.Label, signature.Parameters[active].Label)
		if note := languageServerMarkupText(signature.Parameters[active].Documentation); note != "" {
			notes = append(notes, note)
		}
	}
	if note := languageServerMarkupText(signature.Documentation); note != "" {
		notes = append(notes, note)
	}
	value.documentation = languageServerHoverWithoutFences(strings.Join(notes, "\n\n"))
	return value, true
}

// languageSignatureParameter finds a parameter in the signature: the protocol
// gives either its text or its range in UTF-16 units.
func languageSignatureParameter(label string, raw json.RawMessage) (start, end int) {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		// The name of a function can hold that of its parameter.
		from := strings.IndexByte(label, '(') + 1
		if at := strings.Index(label[from:], text); text != "" && at >= 0 {
			return from + at, from + at + len(text)
		}
		return 0, 0
	}
	var units []int
	if json.Unmarshal(raw, &units) != nil || len(units) != 2 || units[0] < 0 || units[1] < units[0] ||
		units[1] > len(utf16.Encode([]rune(label))) {
		return 0, 0
	}
	return languageServerUTF16ColumnToByte(label, units[0]), languageServerUTF16ColumnToByte(label, units[1])
}

// languageCallAt finds the call whose arguments offset is in: where its
// parenthesis is and which argument it is. Text in quotes is passed over.
func languageCallAt(buffer *editor.Buffer, offset int) (open, argument int, ok bool) {
	from := max(0, offset-signatureCallScan)
	text := buffer.Slice(from, offset)
	type bracket struct {
		char     byte
		at, args int
	}
	var stack []bracket
	for i := 0; i < len(text); i++ {
		switch c := text[i]; c {
		case '"', '\'', '`':
			end := i + 1
			for end < len(text) && text[end] != c && (c == '`' || text[end] != '\n') {
				if text[end] == '\\' && c != '`' {
					end++
				}
				end++
			}
			if end >= len(text) {
				// The caret is in the string, or a lone quote is no string.
				continue
			}
			if text[end] == c {
				i = end
			}
		case '(', '[', '{':
			stack = append(stack, bracket{char: c, at: from + i})
		case ')', ']', '}':
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case ',':
			if len(stack) > 0 {
				stack[len(stack)-1].args++
			}
		}
	}
	for i := len(stack) - 1; i >= 0; i-- {
		switch stack[i].char {
		case '(':
			return stack[i].at, stack[i].args, true
		case '{':
			// The body of a function given as an argument is its own code.
			return 0, 0, false
		}
	}
	return 0, 0, false
}

func (a *app) requestLanguageSignature(document *codeDocument) {
	offset, ok := codeLanguageOffset(document)
	if !ok || document.state.ReadOnly || a.workspaceTab != sectionCode || !a.codeInColumn(document) {
		return
	}
	const method = "textDocument/signatureHelp"
	open, argument, ok := languageCallAt(document.state.Buffer, offset)
	document.signatureWanted = false
	if !ok || !a.languageServerDocumentFeatureSupported(document, method) {
		a.closeLanguageSignature(document)
		return
	}
	params := languageServerTextPosition{
		TextDocument: languageServerTextDocument{URI: languageServerFileURI(a.workingFilePath(document.path))},
		Position:     languageServerPositionAt(document.state.Buffer.String(), offset),
	}
	document.signatureWanted = true
	a.languageServerActionRequest(document, &document.signatureSeq, method, params, func(raw json.RawMessage, err error) bool {
		document.signatureWanted = false
		value, ok := parseLanguageServerSignatureHelp(raw)
		if err != nil || !ok {
			a.closeLanguageSignature(document)
			return false
		}
		document.signature = languageSignatureCard{shown: true, open: open, argument: argument, value: value}
		// The editor takes the card away as the caret passes its end, which
		// typing an argument would do: followLanguageSignature is what knows
		// the call's end.
		document.state.ShowSignatureHelp(open, open+signatureCallScan, value.label, nil)
		return false
	})
}

func (a *app) closeLanguageSignature(document *codeDocument) {
	if document.signature.shown {
		document.signature = languageSignatureCard{}
		// A range the caret is never in closes the card.
		document.state.ShowSignatureHelp(-1, -1, "", nil)
	}
}

// followLanguageSignature takes the card away as the caret leaves the call, and
// asks again as it goes to another argument or call.
func (a *app) followLanguageSignature(document *codeDocument) {
	if document.state == nil || !document.signature.shown {
		return
	}
	offset, ok := codeLanguageOffset(document)
	if ok {
		var open, argument int
		if open, argument, ok = languageCallAt(document.state.Buffer, offset); ok {
			if open != document.signature.open || argument != document.signature.argument {
				document.signature.open, document.signature.argument = open, argument
				a.requestLanguageSignature(document)
			}
			return
		}
	}
	document.signatureSeq++
	document.signatureWanted = false
	a.closeLanguageSignature(document)
}

func renderLanguageSignature(panel ui.Element, card *editor.SignatureCard, document *codeDocument) {
	value, font, theme := document.signature.value, card.Font(), card.Theme()
	panel.Style(s.Padding(6, 8), s.MaxWidth(640))
	if value.label != card.Text() || card.Text() == "" {
		return
	}
	ui.Column().Style(s.Gap(4)).Children(func() {
		if value.count > 1 {
			ui.Text(trf("%d of %d", value.index+1, value.count)).Style(smallText(2), s.TextColor(s.Palette.TextMuted))
		}
		spans := []ui.Span{{Text: value.label[:value.start]}}
		if value.end > value.start {
			spans = append(spans, ui.Span{Text: value.label[value.start:value.end], Style: s.Of(s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent))})
		}
		spans = append(spans, ui.Span{Text: value.label[value.end:]})
		ui.Spans(spans).Style(s.Font(font.Family), s.FontSize(font.Size), s.TextColor(theme.Text)).Selectable()
		if value.documentation != "" {
			ui.ScrollView().Style(s.MaxHeight(140)).Children(func() {
				ui.Text(value.documentation).Style(smallText(1), s.TextColor(s.Palette.TextMuted)).Selectable()
			})
		}
	})
}
