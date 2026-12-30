package app

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// TypeScript puts types and names in the middle of its sentences, between
// single quotes. They are taken out here, to show as code.

// tsMessagePart is prose, or the code between two quotes.
type tsMessagePart struct {
	text string
	code bool
}

// tsMessageParts splits a line of a TypeScript message.
func tsMessageParts(line string) []tsMessagePart {
	var parts []tsMessagePart
	from := 0
	for i := 0; i < len(line); i++ {
		if line[i] != '\'' || i > 0 && !strings.ContainsRune(" ([", rune(line[i-1])) {
			continue
		}
		end := tsQuoteEnd(line, i)
		if end < 0 {
			continue
		}
		if i > from {
			parts = append(parts, tsMessagePart{text: line[from:i]})
		}
		parts = append(parts, tsMessagePart{text: line[i+1 : end], code: true})
		from, i = end+1, end
	}
	if from < len(line) {
		parts = append(parts, tsMessagePart{text: line[from:]})
	}
	return parts
}

// tsQuoteEnd is where the quote opened at start closes, or -1. A type can hold
// quotes of its own, inside its strings and brackets.
func tsQuoteEnd(line string, start int) int {
	closes := func(i int) bool {
		return i+1 == len(line) || strings.IndexByte(" .,;:)?!]", line[i+1]) >= 0
	}
	next := strings.IndexByte(line[start+1:], '\'')
	if next <= 0 {
		return -1
	}
	next += start + 1
	// "'{' expected": a token and not a type.
	if inner := line[start+1 : next]; !strings.ContainsFunc(inner, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) && closes(next) {
		return next
	}
	depth := 0
	for i := start + 1; i < len(line); i++ {
		switch line[i] {
		case '"', '`':
			end := codeStringEnd(line, i)
			if end < 0 {
				return next
			}
			i = end
		case '{', '(', '[':
			depth++
		case '}', ')', ']':
			depth--
		case '\'':
			if depth <= 0 && closes(i) {
				return i
			}
		}
	}
	return next
}

// codeStringEnd is the closing quote of the string that starts at start, or -1.
func codeStringEnd(text string, start int) int {
	for i := start + 1; i < len(text); i++ {
		switch text[i] {
		case '\\':
			i++
		case text[start]:
			return i
		}
	}
	return -1
}

// tsTypeNode is a stretch of a type's text, or an object type with its members.
type tsTypeNode struct {
	text    string
	object  bool
	members [][]tsTypeNode
}

func parseTSType(text string, at int, inside bool) (members [][]tsTypeNode, end int, ok bool) {
	var member []tsTypeNode
	from, nested := at, 0
	flush := func(to int) {
		if to > from {
			member = append(member, tsTypeNode{text: text[from:to]})
		}
	}
	finish := func() {
		if len(member) > 0 && !(len(member) == 1 && !member[0].object && strings.TrimSpace(member[0].text) == "") {
			members = append(members, member)
		}
		member = nil
	}
	for i := at; i < len(text); i++ {
		switch text[i] {
		case '"', '`':
			closing := codeStringEnd(text, i)
			if closing < 0 {
				return nil, 0, false
			}
			i = closing
		case '(', '[':
			nested++
		case ')', ']':
			nested--
		case '{':
			flush(i)
			inner, closing, valid := parseTSType(text, i+1, true)
			if !valid {
				return nil, 0, false
			}
			member = append(member, tsTypeNode{object: true, members: inner})
			i, from = closing, closing+1
		case '}':
			if !inside {
				return nil, 0, false
			}
			flush(i)
			finish()
			return members, i, true
		case ';':
			if inside && nested == 0 {
				flush(i)
				finish()
				from = i + 1
			}
		}
	}
	if inside {
		return nil, 0, false
	}
	flush(len(text))
	finish()
	return members, len(text), true
}

func flatTSType(nodes []tsTypeNode) string {
	var out strings.Builder
	for _, node := range nodes {
		if !node.object {
			out.WriteString(node.text)
			continue
		}
		if len(node.members) == 0 {
			out.WriteString("{}")
			continue
		}
		out.WriteString("{ ")
		for i, member := range node.members {
			if i > 0 {
				out.WriteString("; ")
			}
			out.WriteString(strings.TrimSpace(flatTSType(member)))
		}
		out.WriteString(" }")
	}
	return out.String()
}

// formatTSType lays a type out over lines, the members of an object that does
// not fit in width each on one of its own. Text it cannot read stays as it is.
func formatTSType(text string, width int) string {
	members, _, ok := parseTSType(text, 0, false)
	if !ok || len(members) != 1 {
		return text
	}
	var out strings.Builder
	column := 0
	write := func(part string) {
		out.WriteString(part)
		if at := strings.LastIndexByte(part, '\n'); at >= 0 {
			column = utf8.RuneCountInString(part[at+1:])
		} else {
			column += utf8.RuneCountInString(part)
		}
	}
	var print func(nodes []tsTypeNode, indent string)
	print = func(nodes []tsTypeNode, indent string) {
		for i, node := range nodes {
			if !node.object {
				part := node.text
				if i == 0 {
					part = strings.TrimLeft(part, " ")
				}
				if i == len(nodes)-1 {
					part = strings.TrimRight(part, " ")
				}
				write(part)
				continue
			}
			flat := flatTSType([]tsTypeNode{node})
			if len(node.members) == 0 || column+utf8.RuneCountInString(flat) <= width {
				write(flat)
				continue
			}
			write("{")
			for _, member := range node.members {
				write("\n" + indent + "  ")
				print(member, indent+"  ")
				write(";")
			}
			write("\n" + indent + "}")
		}
	}
	print(members[0], "")
	return out.String()
}

var tsTypeWords = map[string]editor.TokenKind{
	"string": editor.TokenType, "number": editor.TokenType, "boolean": editor.TokenType, "bigint": editor.TokenType,
	"symbol": editor.TokenType, "object": editor.TokenType, "any": editor.TokenType, "unknown": editor.TokenType,
	"never": editor.TokenType, "void": editor.TokenType,
	"null": editor.TokenConstant, "undefined": editor.TokenConstant, "true": editor.TokenConstant, "false": editor.TokenConstant,
	"typeof": editor.TokenKeyword, "keyof": editor.TokenKeyword, "readonly": editor.TokenKeyword, "extends": editor.TokenKeyword,
	"infer": editor.TokenKeyword, "new": editor.TokenKeyword, "import": editor.TokenKeyword, "is": editor.TokenKeyword,
	"in": editor.TokenKeyword, "asserts": editor.TokenKeyword, "abstract": editor.TokenKeyword, "unique": editor.TokenKeyword,
}

type tsToken struct {
	text string
	kind editor.TokenKind
}

// tsTypeTokens colors a type. It stands alone, where the editor's own TypeScript
// grammar would read an object type as a block of statements.
func tsTypeTokens(text string) []tsToken {
	var tokens []tsToken
	add := func(part string, kind editor.TokenKind) {
		if part != "" {
			tokens = append(tokens, tsToken{part, kind})
		}
	}
	word := func(r rune) bool { return r == '_' || r == '$' || unicode.IsLetter(r) || unicode.IsDigit(r) }
	for i := 0; i < len(text); {
		switch c := text[i]; {
		case c == '"':
			end := codeStringEnd(text, i)
			if end < 0 {
				end = len(text) - 1
			}
			add(text[i:end+1], editor.TokenString)
			i = end + 1
		case c == '`':
			end := codeStringEnd(text, i)
			if end < 0 {
				end = len(text) - 1
			}
			for i <= end {
				open := strings.Index(text[i:end+1], "${")
				if open < 0 {
					break
				}
				closing := strings.IndexByte(text[i+open:end+1], '}')
				if closing < 0 {
					break
				}
				add(text[i:i+open+2], editor.TokenString)
				tokens = append(tokens, tsTypeTokens(text[i+open+2:i+open+closing])...)
				i += open + closing
			}
			add(text[i:end+1], editor.TokenString)
			i = end + 1
		case strings.HasPrefix(text[i:], "=>"):
			add("=>", editor.TokenKeyword)
			i += 2
		default:
			r, size := utf8.DecodeRuneInString(text[i:])
			if !word(r) {
				kind := editor.TokenPunctuation
				if unicode.IsSpace(r) {
					kind = editor.TokenText
				}
				add(text[i:i+size], kind)
				i += size
				continue
			}
			end := i
			for end < len(text) {
				next, width := utf8.DecodeRuneInString(text[end:])
				if !word(next) {
					break
				}
				end += width
			}
			name, rest := text[i:end], strings.TrimPrefix(text[end:], "?")
			kind, known := tsTypeWords[name]
			switch {
			case strings.HasPrefix(rest, ":"):
				kind = editor.TokenProperty
			case known:
			case unicode.IsDigit(r):
				kind = editor.TokenNumber
			case strings.HasPrefix(rest, "("):
				kind = editor.TokenFunction
			case unicode.IsUpper(r):
				kind = editor.TokenType
			default:
				kind = editor.TokenText
			}
			add(name, kind)
			i = end
		}
	}
	return tokens
}

func tsTypeSpans(text, family string, theme *editor.Theme, look ...style.Attr) []ui.Span {
	var spans []ui.Span
	for _, token := range tsTypeTokens(text) {
		color := theme.Tokens[token.kind].Color
		if !color.IsSet() {
			color = theme.Text
		}
		attrs := append([]style.Attr{s.Font(family), s.TextColor(color)}, look...)
		spans = append(spans, ui.Span{Text: token.text, Style: style.Of(attrs...)})
	}
	return spans
}
