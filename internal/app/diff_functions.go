package app

import (
	"regexp"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	s "github.com/egoist/mygo/style"
)

// diffFoldFunctions is whether diffs fold the changes of each function into one
// line with its name, to open one at a time.
var diffFoldFunctions atomic.Bool

// diffFoldBytes is the size of a text past which its functions are not looked
// for.
const diffFoldBytes = 4 << 20

// foldDiffFunctions gives a diff the functions of its two texts, folded, or
// takes them away. A diff that can be edited keeps its lines in place.
func foldDiffFunctions(state *editor.DiffState) {
	if state == nil || state.Old == nil || state.New == nil {
		return
	}
	if !diffFoldFunctions.Load() || state.Editable || state.EditableOriginal {
		state.SetSections(nil, nil)
		return
	}
	state.SetSections(codeFunctions(state.Old), codeFunctions(state.New))
	state.FoldSections(true)
}

func codeFunctions(buffer *editor.Buffer) []editor.DiffSection {
	language := buffer.Language()
	if language == nil {
		return nil
	}
	text := buffer.String()
	if len(text) > diffFoldBytes {
		return nil
	}
	return textFunctions(language.Name, text)
}

// functionSyntax is how a language starts its functions, one pattern to a kind,
// each with its name as the groups that matched, joined with dots.
type functionSyntax struct {
	starts []*regexp.Regexp
	// not is what a line that looks like a start is not.
	not *regexp.Regexp
	// indented says a function ends where the text is indented no more than its
	// first line, with no closing line of its own.
	indented bool
	// lead matches the lines above a function that belong to it.
	lead *regexp.Regexp
	// raw encloses strings of several lines, whose indentation says nothing.
	raw string
}

func patterns(sources ...string) []*regexp.Regexp {
	out := make([]*regexp.Regexp, len(sources))
	for i, source := range sources {
		out[i] = regexp.MustCompile(source)
	}
	return out
}

var (
	slashLead = regexp.MustCompile(`^\s*(//|/\*|\*|@\w|#\[|\[[A-Z]\w*.*\]\s*$|///)`)
	hashLead  = regexp.MustCompile(`^\s*(#|@\w)`)
	// notFunctions are statements that look like a function being called or
	// defined.
	notFunctions = regexp.MustCompile(`^\s*(\}?\s*else\b|if|for|foreach|while|switch|catch|return|throw|new|using|lock|do|try|await|yield|delete|sizeof|case|defer|go|assert|typedef|namespace|import|package)\b`)

	scriptSyntax = functionSyntax{starts: patterns(
		`^\s*(?:export\s+)?(?:default\s+)?(?:declare\s+)?(?:async\s+)?function\b\s*\*?\s*([\w$]*)`,
		`^\s*(?:export\s+)?(?:const|let|var)\s+([\w$]+)\s*(?::[^=]+)?=\s*(?:async\s*)?(?:function\b|\([^)]*$|\([^)]*\)\s*(?::[^=]+)?=>|[\w$]+\s*=>|(?:React\.)?(?:memo|forwardRef|useCallback)\b)`,
		`^\s*(?:export\s+)?(?:declare\s+)?(?:interface|enum)\s+([\w$]+)`,
		`^\s*(?:export\s+)?(?:declare\s+)?type\s+([\w$]+)[^=]*=\s*[{|(]?\s*$`,
		`^\s*(?:it|test)(?:\.\w+)*\(\s*['"`+"`"+`](.+?)['"`+"`"+`]\s*,`,
		`^\s+(?:(?:public|private|protected|static|override|async|get|set|readonly|abstract)\s+)*\*?(#?[\w$]+)\s*(?:<[^>]*>)?\((?:\s*$|[^;]*\)\s*(?::[^{;]+)?\{\s*$)`,
	), not: notFunctions, lead: slashLead, raw: "`"}
	// curlySyntax is for languages that write a method as its type, its name
	// and its parameters: Java, C# and those after them.
	curlySyntax = functionSyntax{starts: patterns(
		`^\s*(?:(?:public|private|protected|internal|export|sealed|final|static)\s+)*(?:enum|record)\s+(?:class\s+|struct\s+)?(\w+)`,
		`^\s+(?:[\w<>\[\],.?*&@]+\s+)+(~?\w+)\s*(?:<[^>]*>)?\([^;=]*$`,
		`^\s+(?:public|private|protected|internal)\s+(\w+)\s*\([^;=]*$`,
	), not: notFunctions, lead: slashLead}
	cSyntax = functionSyntax{starts: patterns(
		`^(?:[A-Za-z_][\w:<>,*&\[\]]*[\s*&]+)+((?:[\w~]+(?:<[^>]*>)?::)*(?:operator\s*\S+|~?\w+))\s*\([^;]*$`,
		`^((?:[\w~]+(?:<[^>]*>)?::)+~?\w+)\s*\([^;]*$`,
		`^\s*(?:typedef\s+)?(?:enum(?:\s+class)?|struct|union)\s+(\w+)[^;()]*$`,
	), not: regexp.MustCompile(`^\s*(\}?\s*else\b|if|for|while|switch|return|do|case|using|namespace|extern\s+"C"\s*\{)\b`), lead: slashLead}
	funcKeyword = func(words, containers string) functionSyntax {
		starts := []string{`^\s*(?:[\w()@.]+\s+)*?(?:` + words + `)\s+(?:<[^>]*>\s*)?(?:[\w<>?]+\.)?(\w+)\s*[<(\[]`}
		if containers != "" {
			starts = append(starts, `^\s*(?:[\w()]+\s+)*?(?:`+containers+`)\s+(\w+)`)
		}
		return functionSyntax{starts: patterns(starts...), not: notFunctions, lead: slashLead}
	}

	functionSyntaxes = map[string]functionSyntax{
		"go": {starts: patterns(
			`^func\s+(?:\((?:\w+\s+)?\*?(\w+)[^)]*\)\s*)?(\w+)`,
			`^type\s+(\w+)`,
		), lead: slashLead, raw: "`"},
		"python": {starts: patterns(`^\s*(?:async\s+)?def\s+(\w+)`), indented: true, lead: hashLead, raw: `"""`},
		"ruby":   {starts: patterns(`^\s*def\s+([\w.?!=\[\]]+)`), lead: hashLead},
		"shell":  {starts: patterns(`^\s*function\s+([\w:.-]+)`, `^\s*([\w:.-]+)\s*\(\)`), not: notFunctions, lead: hashLead},
		"rust": {starts: patterns(
			`^\s*(?:pub(?:\([^)]*\))?\s+)?(?:(?:default|const|async|unsafe|extern(?:\s+"[^"]*")?)\s+)*fn\s+(\w+)`,
			`^\s*(?:pub(?:\([^)]*\))?\s+)?(?:struct|enum|union)\s+(\w+)`,
			`^\s*macro_rules!\s+(\w+)`,
		), lead: slashLead},
		"javascript": scriptSyntax, "typescript": scriptSyntax, "jsx": scriptSyntax, "tsx": scriptSyntax,
		"java": curlySyntax, "c#": curlySyntax, "dart": curlySyntax,
		"c": cSyntax, "c++": cSyntax, "objective-c": cSyntax,
		"kotlin": funcKeyword("fun", "enum class|data class"),
		"swift":  funcKeyword("func|init", "enum|struct"),
		"php":    funcKeyword("function", "enum"),
		"scala":  funcKeyword("def", ""),
		"zig":    funcKeyword("fn", ""),
		"lua":    {starts: patterns(`^\s*(?:local\s+)?function\s+([\w.:]+)`), lead: regexp.MustCompile(`^\s*--`)},
	}
)

// textFunctions finds the functions, methods and small type declarations of a
// text by how their first lines look and how they are indented. It does not
// parse: text it does not recognize is in no function, and a function inside
// another is part of it. A class is not one, but its methods are.
func textFunctions(language, text string) []editor.DiffSection {
	syntax, ok := functionSyntaxes[strings.ToLower(language)]
	if !ok {
		return nil
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var sections []editor.DiffSection
	free := 0 // the first line in no function yet
	for i := 0; i < len(lines); i++ {
		name, ok := syntax.name(lines[i])
		if !ok {
			continue
		}
		end, ok := syntax.end(lines, i)
		if !ok {
			continue
		}
		start := i
		indent := lineIndentWidth(lines[i])
		for start > free && strings.TrimSpace(lines[start-1]) != "" && syntax.lead != nil &&
			syntax.lead.MatchString(lines[start-1]) && lineIndentWidth(lines[start-1]) >= indent {
			start--
		}
		sections = append(sections, editor.DiffSection{Name: name, Start: start, End: end})
		i, free = end, end+1
	}
	return sections
}

func (f functionSyntax) name(line string) (string, bool) {
	if len(line) > 2000 || f.not != nil && f.not.MatchString(line) {
		return "", false
	}
	for _, start := range f.starts {
		match := start.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		parts := slices.DeleteFunc(match[1:], func(part string) bool { return part == "" })
		if len(parts) > 0 {
			return strings.Join(parts, "."), true
		}
		return strings.TrimSpace(strings.TrimRight(strings.TrimSpace(match[0]), "({")), true
	}
	return "", false
}

// end is the last line of the function starting at line start: the first line
// indented no more than that one which closes it. Lines that only carry its
// parameters on, as ") error {", do not. Text at the left inside an open body,
// as of a raw string or an #ifdef, does not end it either. A declaration
// without a body has no end.
func (f functionSyntax) end(lines []string, start int) (int, bool) {
	inside := f.raw != "" && f.endsInRaw(lines[start], false)
	indent := lineIndentWidth(lines[start])
	last := start
	opened := f.opens(lines[start])
	for i := start + 1; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if f.raw != "" {
			was := inside
			if inside = f.endsInRaw(lines[i], inside); was {
				last = i
				continue
			}
		}
		if line == "" {
			continue
		}
		width := lineIndentWidth(lines[i])
		if width > indent {
			last = i
			continue
		}
		closing := strings.ContainsRune(")]}", rune(line[0]))
		if width == indent {
			if !opened && (line == "where" || strings.HasPrefix(line, "where ")) {
				continue
			}
			if f.opens(line) && (closing || line == "{") {
				opened, last = true, i
				continue
			}
			if !f.indented && (closing || line == "end" || strings.HasPrefix(line, "end ")) {
				return i, true
			}
		}
		if f.indented || !opened || closing {
			break
		}
	}
	if inside {
		// A quote the scan took for the start of a string.
		f.raw = ""
		return f.end(lines, start)
	}
	return last, last > start || strings.HasSuffix(strings.TrimSpace(lines[start]), "}")
}

// endsInRaw reports whether a string of several lines is open after line, which
// starts inside one or not.
func (f functionSyntax) endsInRaw(line string, inside bool) bool {
	for i := 0; i < len(line); {
		switch {
		case strings.HasPrefix(line[i:], f.raw):
			inside = !inside
			i += len(f.raw)
		case inside:
			i++
		case line[i] == '"' || line[i] == '\'':
			quote := line[i]
			for i++; i < len(line) && line[i] != quote; i++ {
				if line[i] == '\\' {
					i++
				}
			}
			i++
		case f.indented && line[i] == '#', !f.indented && strings.HasPrefix(line[i:], "//"):
			return false
		default:
			i++
		}
	}
	return inside
}

func (f functionSyntax) opens(line string) bool {
	line = strings.TrimSpace(line)
	return line != "" && strings.ContainsRune("{([:", rune(line[len(line)-1]))
}

func lineIndentWidth(line string) int {
	width := 0
	for _, r := range line {
		switch r {
		case ' ':
			width++
		case '\t':
			width += 4 - width%4
		default:
			return width
		}
	}
	return width
}

// foldLiveDiffs has the diffs on screen follow the setting. A conflict shows
// its lines whatever the setting, as a diff being edited does.
func (a *app) foldLiveDiffs() {
	for _, state := range a.liveDiffs() {
		if state != a.conflictDiffState && state != a.conflictResolver {
			foldDiffFunctions(state)
		}
	}
}

// toggleDiffFoldFunctions folds the changes of every diff by function, or shows
// them all again, on screen and in those opened later.
func (a *app) toggleDiffFoldFunctions() {
	on := !diffFoldFunctions.Load()
	diffFoldFunctions.Store(on)
	a.settings.DiffFoldFunctions = on
	a.foldLiveDiffs()
	a.applyDiffOptions()
	a.saveSettings()
}

func diffFoldFunctionsTooltip(on bool) string {
	if on {
		return "Show every change again"
	}
	return "Fold the changes by function, each under its name"
}

// diffFoldFunctionsButton is the icon beside the wrap toggle; filled
// while diffs fold by function.
func (a *app) diffFoldFunctionsButton() {
	on := func() bool { return diffFoldFunctions.Load() }
	button := toggleIconButton("Fold diffs by function", func() string { return diffFoldFunctionsTooltip(on()) },
		on, a.toggleDiffFoldFunctions)
	button.Children(func() {
		ui.Icon(diffFoldFunctionsIcon).Style(s.FontSize(14))
	})
}
