package app

import (
	"strings"

	"github.com/egoist/mygo/ui/editor"
)

// hoverBlock is one piece of a hover: a read-only buffer, or a divider.
type hoverBlock struct {
	state   *editor.State
	divider bool
}

func newHoverState(content string, language *editor.Language, theme *editor.Theme) *editor.State {
	buffer := editor.NewBuffer(content)
	buffer.SetLanguage(language)
	return &editor.State{
		BracketColors: true, Buffer: buffer, ReadOnly: true, FitContent: true, SoftWrap: true,
		LineNumbers: editor.LineNumbersOff, NoFolding: true, NoActiveLine: true, NoScrollbars: true,
		Label: tr("Hover details"),
		// The code colors of the chosen theme, as the editor itself.
		Theme: theme,
	}
}

// hoverBlocksFor splits a Markdown hover into its fenced code, shown in the
// colors of the code's language as VS Code does, its prose, and its rules
// (---). It returns nothing when the hover is not a mix of code and prose, which
// the one-buffer view already shows well.
func hoverBlocksFor(content string, theme *editor.Theme) []hoverBlock {
	var blocks []hoverBlock
	var prose []string
	flush := func() {
		if text := strings.Trim(strings.Join(prose, "\n"), "\n"); strings.TrimSpace(text) != "" {
			blocks = append(blocks, hoverBlock{state: newHoverState(text, editor.LanguageNamed("markdown"), theme)})
		}
		prose = nil
	}
	coloured := false
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	for index := 0; index < len(lines); index++ {
		trimmed := strings.TrimSpace(lines[index])
		switch {
		case strings.HasPrefix(trimmed, "```"):
			info := strings.Fields(strings.TrimPrefix(trimmed, "```"))
			var code []string
			for index++; index < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[index]), "```"); index++ {
				code = append(code, lines[index])
			}
			flush()
			language := editor.LanguageNamed("markdown")
			if len(info) > 0 {
				if named := editor.LanguageNamed(info[0]); named != nil {
					language, coloured = named, true
				}
			}
			blocks = append(blocks, hoverBlock{state: newHoverState(strings.Join(code, "\n"), language, theme)})
		case trimmed == "---" || trimmed == "***" || trimmed == "___":
			flush()
			blocks = append(blocks, hoverBlock{divider: true})
		default:
			prose = append(prose, lines[index])
		}
	}
	flush()
	if !coloured || len(blocks) < 2 {
		return nil
	}
	return blocks
}
