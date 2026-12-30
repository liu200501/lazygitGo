package app

import (
	"fmt"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// syntaxField is one color of the code editor a theme can set.
type syntaxField struct {
	key, label, hint string
	kind             editor.TokenKind
}

// syntaxFields are the code colors of the theme editor, in the order it lists them.
var syntaxFields = []syntaxField{
	{"keyword", "Keyword", "if, return, func and other reserved words", editor.TokenKeyword},
	{"type", "Type", "Class, struct and type names", editor.TokenType},
	{"function", "Function", "Function and method names", editor.TokenFunction},
	{"variable", "Variable", "Names of variables and parameters", editor.TokenVariable},
	{"property", "Property", "Fields, keys and members", editor.TokenProperty},
	{"constant", "Constant", "true, null and named constants", editor.TokenConstant},
	{"number", "Number", "Numeric literals", editor.TokenNumber},
	{"string", "String", "Text in quotes", editor.TokenString},
	{"escape", "Escape", "Escape sequences inside strings", editor.TokenEscape},
	{"regexp", "Regular expression", "Patterns between slashes", editor.TokenRegexp},
	{"comment", "Comment", "Notes the code ignores", editor.TokenComment},
	{"operator", "Operator", "+, =, && and the like", editor.TokenOperator},
	{"tag", "Tag", "HTML and JSX tags", editor.TokenTag},
	{"attribute", "Attribute", "Tag attributes and decorators", editor.TokenAttribute},
	{"meta", "Preprocessor", "Imports, directives and annotations", editor.TokenMeta},
	{"heading", "Heading", "Markdown headings", editor.TokenHeading},
	{"link", "Link", "URLs and link text", editor.TokenLink},
}

func syntaxFieldIndex(key string) int {
	for i, field := range syntaxFields {
		if field.key == key {
			return i
		}
	}
	return -1
}

// syn reads a palette written as "key #hex, key #hex". A key left out takes the
// editor's default color for that kind of token.
func syn(spec string) map[string]string {
	colors := map[string]string{}
	for _, entry := range strings.Split(spec, ",") {
		var key, hex string
		if _, err := fmt.Sscan(entry, &key, &hex); err != nil || syntaxFieldIndex(key) < 0 {
			continue
		}
		if _, ok := parseCustomAccent(hex); !ok {
			continue
		}
		colors[key] = hex
	}
	return colors
}

// themeSyntax are the code colors of the built-in themes. They follow each
// theme's own editor palette; the light ones that have no official counterpart
// share one set tuned to stay readable on a pale page. A theme left out uses the
// editor's default (GitHub's dark) colors.
var themeSyntax = map[string]map[string]string{
	"Dark Modern": syn(`keyword #569cd6, type #4ec9b0, function #dcdcaa, variable #9cdcfe, property #9cdcfe,
		constant #4fc1ff, number #b5cea8, string #ce9178, escape #d7ba7d, regexp #d16969, comment #6a9955,
		operator #d4d4d4, tag #569cd6, attribute #9cdcfe, meta #c586c0, heading #569cd6, link #3794ff`),
	"Light Modern": syn(`keyword #0000ff, type #267f99, function #795e26, variable #001080, property #001080,
		constant #0070c1, number #098658, string #a31515, escape #ee0000, regexp #811f3f, comment #008000,
		operator #000000, tag #800000, attribute #e50000, meta #af00db, heading #800000, link #0451a5`),
	"High Contrast": syn(`keyword #569cd6, type #4ec9b0, function #dcdcaa, variable #9cdcfe, property #9cdcfe,
		constant #4fc1ff, number #b5cea8, string #ce9178, escape #d7ba7d, regexp #d16969, comment #7ca668,
		operator #ffffff, tag #569cd6, attribute #9cdcfe, meta #c586c0, heading #569cd6, link #3794ff`),
	// GitHub Light colors code as github.com does (Primer's prettylights):
	// red keywords and operators, purple names of types and functions, blue
	// constants, numbers, properties and tags, deep blue strings, brown
	// variables left to the text color, gray comments.
	"GitHub Light": syn(`keyword #cf222e, type #6639ba, function #6639ba, variable #1f2328, property #0550ae,
		constant #0550ae, number #0550ae, string #0a3069, escape #0a3069, regexp #0a3069, comment #59636e,
		operator #cf222e, tag #0550ae, attribute #6639ba, meta #1f2328, heading #0550ae, link #0a3069`),
	"High Contrast Light": syn(`keyword #0f4a85, type #185e73, function #5e2cbc, variable #001080, property #001080,
		constant #0451a5, number #096d48, string #0f4a85, escape #b5200d, regexp #811f3f, comment #515151,
		operator #292929, tag #0f4a85, attribute #264f78, meta #a21ba1, heading #0f4a85, link #0451a5`),
	"Dracula": syn(`keyword #ff79c6, type #8be9fd, function #50fa7b, variable #f8f8f2, property #f8f8f2,
		constant #bd93f9, number #bd93f9, string #f1fa8c, escape #ff79c6, regexp #ff5555, comment #7c8ab8,
		operator #ff79c6, tag #ff79c6, attribute #50fa7b, meta #ffb86c, heading #bd93f9, link #8be9fd`),
	"One Dark": syn(`keyword #c678dd, type #e5c07b, function #61afef, variable #e06c75, property #e06c75,
		constant #d19a66, number #d19a66, string #98c379, escape #56b6c2, regexp #56b6c2, comment #7f848e,
		operator #56b6c2, tag #e06c75, attribute #d19a66, meta #c678dd, heading #e06c75, link #61afef`),
	"Nord": syn(`keyword #81a1c1, type #8fbcbb, function #88c0d0, variable #d8dee9, property #88c0d0,
		constant #81a1c1, number #b48ead, string #a3be8c, escape #ebcb8b, regexp #ebcb8b, comment #7b88a1,
		operator #81a1c1, tag #81a1c1, attribute #8fbcbb, meta #8fa8c8, heading #88c0d0, link #88c0d0`),
	// Typewriter Dark: earthy inks on the brown page, with terracotta keywords,
	// amber types, a teal-blue for functions and olive strings.
	"Typewriter Dark": syn(`keyword #d98e6e, type #d4a95a, function #7fb0b8, variable #d9cfbd, property #c4b08a,
		constant #c99bb0, number #c99bb0, string #a8b57a, escape #d4a95a, regexp #d9826e, comment #9a8f7a,
		operator #bfa57a, tag #d98e6e, attribute #d4a95a, meta #b59ac4, heading #d4a95a, link #7fb0b8`),
	"Tokyo Night": syn(`keyword #bb9af7, type #2ac3de, function #7aa2f7, variable #c0caf5, property #7dcfff,
		constant #ff9e64, number #ff9e64, string #9ece6a, escape #89ddff, regexp #b4f9f8, comment #6b7497,
		operator #89ddff, tag #f7768e, attribute #bb9af7, meta #7dcfff, heading #7aa2f7, link #73daca`),
	"Tokyo Night Storm": syn(`keyword #bb9af7, type #2ac3de, function #7aa2f7, variable #c0caf5, property #7dcfff,
		constant #ff9e64, number #ff9e64, string #9ece6a, escape #89ddff, regexp #b4f9f8, comment #737aa2,
		operator #89ddff, tag #f7768e, attribute #bb9af7, meta #7dcfff, heading #7aa2f7, link #73daca`),
	"Catppuccin Mocha": syn(`keyword #cba6f7, type #f9e2af, function #89b4fa, variable #cdd6f4, property #b4befe,
		constant #fab387, number #fab387, string #a6e3a1, escape #f5c2e7, regexp #f5c2e7, comment #7f849c,
		operator #89dceb, tag #89b4fa, attribute #f9e2af, meta #f38ba8, heading #89b4fa, link #89dceb`),
	"Catppuccin Macchiato": syn(`keyword #c6a0f6, type #eed49f, function #8aadf4, variable #cad3f5, property #b7bdf8,
		constant #f5a97f, number #f5a97f, string #a6da95, escape #f5bde6, regexp #f5bde6, comment #8087a2,
		operator #91d7e3, tag #8aadf4, attribute #eed49f, meta #ed8796, heading #8aadf4, link #91d7e3`),
	"Catppuccin Frappé": syn(`keyword #ca9ee6, type #e5c890, function #8caaee, variable #c6d0f5, property #babbf1,
		constant #ef9f76, number #ef9f76, string #a6d189, escape #f4b8e4, regexp #f4b8e4, comment #838ba7,
		operator #99d1db, tag #8caaee, attribute #e5c890, meta #e78284, heading #8caaee, link #99d1db`),
	"Gruvbox Dark": syn(`keyword #f07561, type #dfb18b, function #a1b779, variable #ded8cf, property #83a598,
		constant #d3869b, number #d3869b, string #a1b779, escape #e49467, regexp #8ec07c, comment #998e85,
		operator #e49467, tag #8ec07c, attribute #dfb18b, meta #8ec07c, heading #dfb18b, link #83a598`),
	"Ayu Mirage": syn(`keyword #ffa759, type #73d0ff, function #ffd173, variable #cccac2, property #f28779,
		constant #dfbfff, number #dfbfff, string #d5ff80, escape #95e6cb, regexp #95e6cb, comment #8a9199,
		operator #f29e74, tag #5ccfe6, attribute #ffd173, meta #ffa759, heading #ffd173, link #73d0ff`),
	// Rosé Pine: iris keywords, rose functions, foam types, gold strings and love
	// for the literals, so each kind has its own hue.
	"Rosé Pine": syn(`keyword #c4a7e7, type #9ccfd8, function #ebbcba, variable #e0def4, property #e0def4,
		constant #eb6f92, number #eb6f92, string #f6c177, escape #7ab0c8, regexp #7ab0c8, comment #7e7a96,
		operator #908caa, tag #eb6f92, attribute #9ccfd8, meta #7ab0c8, heading #c4a7e7, link #9ccfd8`),
	// Fleeting Dark and Fleeting Night use the syntax colors of the Fleeting
	// theme for Zed.
	"Fleeting Dark": syn(`keyword #f97583, type #5fcac2, function #a4e0a5, variable #f8f8f2, property #f8f8f2,
		constant #ae81ff, number #ae81ff, string #f9dca3, escape #e59a70, regexp #d87f7f, comment #9a9690,
		operator #f97583, tag #f97583, attribute #a4e0a5, meta #9da5b4, heading #a4e0a5, link #a3f0ff`),
	"Fleeting Night": syn(`keyword #f97583, type #97e1f1, function #a4e0a5, variable #f6f6f4, property #f6f6f4,
		constant #ae81ff, number #bf9eee, string #f9dca3, escape #f97583, regexp #ff5555, comment #9a9690,
		operator #f97583, tag #f97583, attribute #a4e0a5, meta #8b8fa3, heading #bf9eee, link #97e1f1`),
}

// paleSyntax is the code palette of the light themes that follow no editor of
// their own. Hues stay apart (purple keywords, gold types, blue functions,
// green strings), each a step deeper than a bright palette so it keeps its
// contrast on a tinted page.
var paleSyntax = syn(`keyword #a626a4, type #8a5a00, function #2b5fd9, variable #383a42, property #0b6e99,
	constant #9a4d00, number #9a4d00, string #276b2b, escape #007080, regexp #007080, comment #6f7785,
	operator #0b6e99, tag #c62828, attribute #8a5a00, meta #7b4ec4, heading #2b5fd9, link #2b5fd9`)

func init() {
	for _, name := range []string{"Tokyo Night Light", "Typewriter"} {
		themeSyntax[name] = paleSyntax
	}
}

// syntaxEditorTheme is an editor theme that colors tokens with the palette;
// kinds it does not name keep the editor's defaults.
func syntaxEditorTheme(colors map[string]string) *editor.Theme {
	t := &editor.Theme{}
	for _, field := range syntaxFields {
		if color, ok := parseCustomAccent(colors[field.key]); ok {
			t.Tokens[field.kind].Color = color
		}
	}
	return t
}

// effectiveSyntaxColors is the palette a theme draws code with, every kind
// filled in: the colors it names, else the editor's defaults for its page.
func effectiveSyntaxColors(named map[string]string, page *ui.Theme) map[string]string {
	defaults := editor.DefaultTheme(page)
	out := make(map[string]string, len(syntaxFields))
	for _, field := range syntaxFields {
		if _, ok := parseCustomAccent(named[field.key]); ok {
			out[field.key] = named[field.key]
			continue
		}
		out[field.key] = formatCustomAccent(defaults.TokenColor(field.kind))
	}
	return out
}

// customSyntax is the palette a saved custom theme draws code with: its own
// colors over the shared light palette or the editor's dark defaults.
func customSyntax(setting customThemeSetting) map[string]string {
	out := map[string]string{}
	if setting.Base == "light" {
		for key, value := range paleSyntax {
			out[key] = value
		}
	}
	for key, value := range setting.Syntax {
		out[key] = value
	}
	return out
}

// syntaxPalette is the named colors for the chosen theme, or nil for the
// editor's defaults. page tells System which appearance it follows.
func (a *app) syntaxPalette(name string, page *ui.Theme) map[string]string {
	if i := customThemeIndex(a.settings.CustomThemes, name); i >= 0 {
		return customSyntax(a.settings.CustomThemes[i].customThemeSetting)
	}
	if name == "System" || themeChoices[name].build == nil {
		if page != nil && !page.Dark {
			return themeSyntax["Light Modern"]
		}
		return nil
	}
	return themeSyntax[name]
}

// syntaxTheme is the code theme the chosen palette brings, or nil to use the
// editor's default colors. The result is kept while the palette stays the same,
// because viewers compare it by identity to tell when to lay text out again.
func (a *app) syntaxTheme() *editor.Theme {
	var page *ui.Theme
	if a.keyWindow != nil {
		page = ui.Untrack(a.keyWindow.Theme)
	}
	colors := a.syntaxPalette(a.settings.Theme, page)
	if colors == nil {
		return nil
	}
	keys := make([]string, 0, len(colors))
	for key := range colors {
		keys = append(keys, key+"="+colors[key])
	}
	sort.Strings(keys)
	signature := a.settings.Theme + "|" + strings.Join(keys, ",")
	if a.syntaxCached != nil && a.syntaxCachedFor == signature {
		return a.syntaxCached
	}
	a.syntaxCached, a.syntaxCachedFor = syntaxEditorTheme(colors), signature
	if profile, ok := themeProfiles[a.settings.Theme]; ok {
		page := profile.build()
		a.syntaxCached.Added = page.Success
		a.syntaxCached.Deleted = page.Danger
		a.syntaxCached.Modified = page.Accent
		// Blue denotes additions in the two colorblind profiles.
		if a.settings.Theme == "GitHub Light Colorblind" || a.settings.Theme == "GitHub Dark Colorblind" {
			a.syntaxCached.Modified = page.Warning
		}
	}
	return a.syntaxCached
}

// effectBehindCode reports whether a background effect or the Home image shows on the panels, for
// the code on them to let through.
func (a *app) effectBehindCode() bool {
	return currentPicture.Load() != nil || a.keyWindow != nil && backdropShows(ui.Untrack(a.keyWindow.Theme).Dark)
}

// panelTheme is theme for an editor or a diff that lies on a panel, whose face
// has the background effect: while one shows, the editor lets it through. A
// theme with a ground of its own keeps it. The result is the same for the same
// theme, because viewers compare it by identity.
func (a *app) panelTheme(theme *editor.Theme) *editor.Theme {
	if theme != nil && theme.Background.IsSet() || !a.effectBehindCode() {
		return theme
	}
	if through := a.effectThemes[theme]; through != nil {
		return through
	}
	through := &editor.Theme{}
	if theme != nil {
		*through = *theme
	}
	through.Transparent = true
	if a.effectThemes == nil || len(a.effectThemes) >= 16 {
		a.effectThemes = make(map[*editor.Theme]*editor.Theme)
	}
	a.effectThemes[theme] = through
	return through
}

// followPanelTheme keeps the theme of a viewer with the default colors, which
// is being mounted on a panel, to panelTheme.
func (a *app) followPanelTheme(theme **editor.Theme, refresh func()) {
	*theme = a.panelTheme(nil)
	ui.Watch(uiRevision().Get, func(_, _ int) {
		if next := a.panelTheme(nil); *theme != next {
			*theme = next
			refresh()
		}
	})
}

// customThemeFrom captures the colors of the built-in or saved theme name, as
// drawn on page, code colors included, so the editor can start from it.
func (a *app) customThemeFrom(name string, page *ui.Theme) customThemeSetting {
	setting := customThemeFromTheme(page)
	setting.Syntax = effectiveSyntaxColors(a.syntaxPalette(name, page), page)
	light, dark := terminalSchemes(appSettings{Theme: name, CustomThemes: a.settings.CustomThemes, TerminalFollowTheme: true})
	if !page.Dark {
		dark = light
	}
	setting.Terminal = terminalColorsOf(dark)
	return setting
}
