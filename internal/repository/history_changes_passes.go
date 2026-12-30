package repository

import (
	"fmt"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
)

// searchPasses are the runs of Git that make one search. A commit that any of
// them finds is a hit.
type searchPasses struct {
	// all run over every candidate.
	all [][]string
	// wide look for the text in other encodings. Counting those in every
	// commit is slow, so they run only over the candidates that gate finds.
	gate []string
	wide [][]string
	// env is added to Git's environment.
	env []string
}

// legacyEncodings are the encodings, besides UTF-8, that source files are
// commonly still in.
var legacyEncodings = []encoding.Encoding{
	simplifiedchinese.GB18030, traditionalchinese.Big5, japanese.ShiftJIS, japanese.EUCJP, korean.EUCKR, charmap.Windows1252,
}

// utf16Limit is the longest text also looked for in UTF-16 files.
const utf16Limit = 500

// literal writes one character as a regular expression, or reports that it has
// no form there.
type literal func(rune) (string, bool)

func utf8Literal(r rune) (string, bool) { return regexp.QuoteMeta(string(r)), true }

// legacyLiterals are the ways to write text in the encodings that write it
// other than UTF-8 does. Windows cannot hand Git those bytes.
func legacyLiterals(text string) []literal {
	if runtime.GOOS == "windows" || isASCII(text) {
		return nil
	}
	letters := 0
	for _, r := range text {
		if r < utf8.RuneSelf && unicode.IsLetter(r) {
			letters++
		}
	}
	var forms []literal
	seen := map[string]bool{text: true}
	for _, encoded := range legacyEncodings {
		// One byte stands for é in Windows-1252, and alone it is also part of
		// many characters of UTF-8.
		if encoded == charmap.Windows1252 && letters < 3 {
			continue
		}
		whole, err := encoded.NewEncoder().String(text)
		if err != nil || seen[whole] || strings.ContainsRune(whole, 0) {
			continue
		}
		seen[whole] = true
		forms = append(forms, func(r rune) (string, bool) {
			bytes, err := encoded.NewEncoder().String(string(r))
			return regexp.QuoteMeta(bytes), err == nil
		})
	}
	return forms
}

func isASCII(text string) bool {
	return !strings.ContainsFunc(text, func(r rune) bool { return r >= utf8.RuneSelf })
}

// utf16NUL is a regular expression for a NUL byte, which no argument can hold.
func utf16NUL() string {
	if runtime.GOOS == "windows" {
		return "[^[:print:][:space:]]"
	}
	return "[^[:print:][:space:]\x80-\xff]"
}

func utf16Literal(bigEndian bool) literal {
	return func(r rune) (string, bool) {
		var out strings.Builder
		for _, unit := range utf16.Encode([]rune{r}) {
			pair := [2]byte{byte(unit), byte(unit >> 8)}
			if bigEndian {
				pair[0], pair[1] = pair[1], pair[0]
			}
			for _, b := range pair {
				switch {
				case b == 0:
					out.WriteString(utf16NUL())
				case b == '\n' || b >= utf8.RuneSelf && runtime.GOOS == "windows":
					return "", false
				default:
					out.WriteString(regexp.QuoteMeta(string([]byte{b})))
				}
			}
		}
		return out.String(), true
	}
}

// spacelessExpression writes text so that blanks may come or go between any two
// of its words and marks, except that two words stay two. space is one blank.
func spacelessExpression(text string, write literal, space string) (string, bool) {
	word := func(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }
	var pattern strings.Builder
	var last rune
	spaced := false
	for _, r := range text {
		if unicode.IsSpace(r) {
			spaced = true
			continue
		}
		switch {
		case last == 0:
		case word(last) && word(r):
			if spaced {
				pattern.WriteString(space + "+")
			}
		default:
			pattern.WriteString(space + "*")
		}
		written, ok := write(r)
		if !ok {
			return "", false
		}
		pattern.WriteString(written)
		last, spaced = r, false
	}
	return pattern.String(), pattern.Len() > 0
}

// SpacelessPattern is a POSIX regular expression for text however it is spaced
// or wrapped. It is "" for text of blanks alone.
func SpacelessPattern(text string) string {
	pattern, _ := spacelessExpression(text, utf8Literal, "[[:space:]]")
	return pattern
}

// exactExpression writes text as it is, lines ending in newline or in a
// carriage return and newline.
func exactExpression(text string, write literal, newline string) (string, bool) {
	var pattern strings.Builder
	returned, ok := write('\r')
	if !ok {
		return "", false
	}
	for i, line := range strings.Split(text, "\n") {
		if i > 0 {
			pattern.WriteString("(" + returned + ")?" + newline)
		}
		for _, r := range line {
			written, ok := write(r)
			if !ok {
				return "", false
			}
			pattern.WriteString(written)
		}
	}
	return pattern.String(), true
}

// alternatives puts patterns into as few searches as their length allows.
func alternatives(patterns []string, filter func(string) []string) [][]string {
	joined := strings.Join(patterns, "|")
	if len(patterns) > 1 && (strings.Count(joined, "[[:space:]]") > spacelessLimit || len(joined) > searchArgumentLimit()-100) {
		var each [][]string
		for _, pattern := range patterns {
			each = append(each, filter(pattern))
		}
		return each
	}
	return [][]string{filter(joined)}
}

func countFilter(pattern string) []string { return []string{"-S" + pattern, "--pickaxe-regex"} }
func lineFilter(pattern string) []string  { return []string{"-G" + pattern} }

func newSearchPasses(query HistoryChangeQuery) (searchPasses, error) {
	var passes searchPasses
	if query.Regex {
		filter := lineFilter(query.Text)
		if query.Occurrences {
			filter = countFilter(query.Text)
		}
		passes.all = [][]string{filter}
		return passes, passes.check()
	}
	// Bytes are compared, so that other encodings can be written out.
	passes.env = []string{"LC_ALL=C"}
	text := strings.ReplaceAll(query.Text, "\r\n", "\n")
	forms := append([]literal{utf8Literal}, legacyLiterals(text)...)
	written := func(write func(literal) (string, bool)) []string {
		var patterns []string
		for _, form := range forms {
			if pattern, ok := write(form); ok {
				patterns = append(patterns, pattern)
			}
		}
		return patterns
	}
	multiline := strings.Contains(text, "\n")
	switch {
	case query.IgnoreSpace:
		// Git gives -G one line of a diff at a time. A match that is wrapped
		// over lines is found by the change in how often it appears.
		plain := SpacelessPattern(text)
		if plain == "" {
			return passes, fmt.Errorf("enter valid text to search")
		}
		if strings.Count(plain, "[[:space:]]") > spacelessLimit {
			return passes, ErrSearchTextTooLong
		}
		patterns := written(func(form literal) (string, bool) { return spacelessExpression(text, form, "[[:space:]]") })
		if !strings.Contains(plain, "[[:space:]]") {
			// One word or mark has no blanks to allow, and Git finds fixed
			// text much faster.
			passes.all = [][]string{{"-S" + strings.TrimSpace(text)}}
		} else {
			passes.all = [][]string{countFilter(plain)}
		}
		if len(patterns) > 1 {
			passes.wide = alternatives(patterns[1:], countFilter)
		}
		// A few wrapped lines can stand on one line of a diff. A long block
		// does not, and looking for it there costs seconds.
		if !query.Occurrences && strings.Count(plain, "[[:space:]]") <= spacelessLineLimit {
			passes.all = append(passes.all, alternatives(patterns, lineFilter)...)
		}
	case !query.Occurrences:
		passes.all = alternatives(written(func(form literal) (string, bool) { return exactExpression(text, form, "\n") }), lineFilter)
	case multiline:
		// Fixed text may be of any length. Lines end in CR LF in some files,
		// which what is typed does not say.
		texts := []string{text}
		if runtime.GOOS != "windows" && !isASCII(text) {
			for _, encoded := range legacyEncodings {
				if other, err := encoded.NewEncoder().String(text); err == nil && !slices.Contains(texts, other) && !strings.ContainsRune(other, 0) {
					texts = append(texts, other)
				}
			}
		}
		for i, each := range texts {
			filters := [][]string{{"-S" + each}, {"-S" + strings.ReplaceAll(each, "\n", "\r\n")}}
			if i == 0 {
				passes.all = filters
			} else {
				passes.wide = append(passes.wide, filters...)
			}
		}
	default:
		passes.all = [][]string{{"-S" + text}}
		if len(forms) > 1 {
			patterns := written(func(form literal) (string, bool) { return exactExpression(text, form, "\n") })
			passes.wide = alternatives(patterns[1:], countFilter)
		}
	}
	passes.addOthers(query, text, forms[1:])
	return passes, passes.check()
}

// addOthers looks in UTF-16 files, which hold NUL bytes: Git takes them for
// binary, and no fixed text can name a NUL. It also makes the gate of the
// searches for other encodings.
func (p *searchPasses) addOthers(query HistoryChangeQuery, text string, legacy []literal) {
	var patterns, characters []string
	seen := map[string]bool{}
	note := func(form literal, ascii bool) {
		for _, r := range text {
			if unicode.IsSpace(r) || !ascii && r < utf8.RuneSelf {
				continue
			}
			if written, ok := form(r); ok && !seen[written] {
				seen[written] = true
				characters = append(characters, written)
			}
		}
	}
	// Every match in another encoding holds bytes of a character outside ASCII.
	for _, form := range legacy {
		note(form, false)
	}
	utf16Wanted := utf8.RuneCountInString(text) <= utf16Limit
	for _, bigEndian := range []bool{false, true} {
		if !utf16Wanted {
			break
		}
		form := utf16Literal(bigEndian)
		// The NUL of a blank or a line break is on the side it is for any
		// ASCII character.
		space, newline := "([[:space:]]"+utf16NUL()+")", "\n"+utf16NUL()
		if bigEndian {
			space, newline = "("+utf16NUL()+"[[:space:]])", utf16NUL()+"\n"
		}
		pattern, ok := "", false
		if query.IgnoreSpace {
			pattern, ok = spacelessExpression(text, form, space)
		} else {
			pattern, ok = exactExpression(text, form, newline)
		}
		if ok {
			patterns = append(patterns, pattern)
		}
		note(form, true)
	}
	if len(characters) == 0 {
		return
	}
	// Only a change holding some such character can hold the text.
	p.gate = []string{"--text", "-G" + strings.Join(characters, "|")}
	if len(patterns) == 0 {
		return
	}
	if query.Occurrences || query.IgnoreSpace {
		p.wide = append(p.wide, alternatives(patterns, countFilter)...)
	}
	if !query.Occurrences && !strings.Contains(text, "\n") {
		p.wide = append(p.wide, alternatives(patterns, func(pattern string) []string { return []string{"--text", "-G" + pattern} })...)
	}
}

func (p *searchPasses) check() error {
	for _, filter := range slices.Concat(p.all, p.wide, [][]string{p.gate}) {
		for _, argument := range filter {
			if len(argument) > searchArgumentLimit() {
				return ErrSearchTextTooLong
			}
		}
	}
	return nil
}
