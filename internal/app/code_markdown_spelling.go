package app

import (
	"html"
	"regexp"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui/mdeditor"
	"github.com/egoist/mygo/ui/richtext"
)

// The preview writes Markdown its own way: HTML on one line, its own escapes,
// blank lines and markers. The file keeps the author's spelling of everything
// whose meaning an edit did not change.

// markdownSpelling is how the author wrote the file, as it last came from the
// file or the code editor.
type markdownSpelling struct {
	mdx bool
	// source is that text, and meaning what the preview reads it as, written
	// its own way.
	source, meaning string
	// blocks is the author's spelling of each block, by its meaning.
	blocks map[string]string
	// read caches the meaning of a block.
	read map[string]string
}

func newMarkdownSpelling(source string, mdx bool) *markdownSpelling {
	return &markdownSpelling{mdx: mdx, source: source}
}

// meaningOf is Markdown read by the preview and written its own way: two texts
// of one meaning give the same.
func (m *markdownSpelling) meaningOf(markdown string) (string, bool) {
	doc := mdeditor.NewDocument("")
	if m.mdx {
		doc = mdeditor.NewMDXDocument("")
	}
	source, err := richtext.NewMarkdownSourceWithOptions(doc.Rich(), nil,
		richtext.MarkdownSourceOptions{PreserveSoftBreaks: true, Extensions: true, MDX: m.mdx})
	if err != nil {
		return "", false
	}
	source.Raw().Set(markdown)
	if _, err := source.Sync(); err != nil {
		return "", false
	}
	return doc.Rich().Text().Markdown(), true
}

func (m *markdownSpelling) blockMeaning(block string) (string, bool) {
	if meaning, ok := m.read[block]; ok {
		return meaning, true
	}
	meaning, ok := m.meaningOf(block)
	if ok {
		if m.read == nil {
			m.read = map[string]string{}
		}
		m.read[block] = meaning
	}
	return meaning, ok
}

func (m *markdownSpelling) learn() {
	if m.blocks != nil {
		return
	}
	m.blocks = map[string]string{}
	m.meaning, _ = m.meaningOf(m.source)
	for _, block := range markdownBlocks(m.source) {
		if block.text == "" {
			continue
		}
		if meaning, ok := m.blockMeaning(block.text); ok && meaning != "" {
			if _, first := m.blocks[meaning]; !first {
				m.blocks[meaning] = block.text
			}
		}
	}
}

// keep is what the file gets of the preview's Markdown, written: the author's
// own text where the meaning is as it was. document is the preview's whole
// document written its own way.
func (m *markdownSpelling) keep(document, written string) string {
	m.learn()
	// Everything is back as it was, as after a move there and back, or an
	// undo: so is the file, byte for byte.
	if m.meaning != "" && document == m.meaning {
		return m.source
	}
	blocks := markdownBlocks(written)
	changed := false
	var out strings.Builder
	for _, block := range blocks {
		text := block.text
		if meaning, ok := m.blockMeaning(text); text != "" && ok {
			if spelled, ok := m.blocks[meaning]; ok {
				text, changed = spelled, changed || spelled != text
			} else if laid := m.layOutHTML(text, meaning); laid != text {
				text, changed = laid, true
			}
		}
		out.WriteString(text)
		out.WriteString(block.gap)
	}
	if !changed {
		return written
	}
	// A block can read differently among its neighbors than alone, as one that
	// uses a link's definition does: the result must mean what was written.
	want, wantOK := m.meaningOf(written)
	got, gotOK := m.meaningOf(out.String())
	if !wantOK || !gotOK || want != got {
		return written
	}
	return out.String()
}

// markdownBlock is lines with no blank line between them, and the line endings
// and blank lines after them.
type markdownBlock struct{ text, gap string }

// markdownBlocks splits Markdown at its blank lines, but not at those of a
// code fence. The blocks and gaps together are the whole text.
func markdownBlocks(markdown string) []markdownBlock {
	var blocks []markdownBlock
	var text, gap strings.Builder
	fence := ""
	flush := func() {
		body := text.String()
		trimmed := strings.TrimRight(body, "\r\n")
		if body != "" || gap.Len() > 0 {
			blocks = append(blocks, markdownBlock{trimmed, body[len(trimmed):] + gap.String()})
		}
		text.Reset()
		gap.Reset()
	}
	for _, line := range strings.SplitAfter(markdown, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" && fence == "" {
			gap.WriteString(line)
			continue
		}
		if gap.Len() > 0 {
			flush()
		}
		text.WriteString(line)
		switch {
		case fence != "":
			if strings.HasPrefix(trimmed, fence) && strings.Trim(trimmed, fence[:1]) == "" {
				fence = ""
			}
		case strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~"):
			fence = trimmed[:len(trimmed)-len(strings.TrimLeft(trimmed, trimmed[:1]))]
		}
	}
	flush()
	return blocks
}

// layOutHTML is an HTML block the preview wrote, on one line, as the file gets
// it: in the lines and indentation of the block of the source it was, or else
// broken into lines. It is written as it is unless the result means the same.
func (m *markdownSpelling) layOutHTML(written, meaning string) string {
	if !strings.HasPrefix(written, "<") {
		return written
	}
	now := htmlTokens(written)
	best, shared := "", 0.5
	for _, spelled := range m.blocks {
		if !strings.HasPrefix(spelled, "<") {
			continue
		}
		old := htmlTokens(spelled)
		common := len(matchHTMLTokens(old, now))
		// Of two as alike, the choice must not hang on the map's order.
		if part := 2 * float64(common) / float64(len(old)+len(now)); part > shared || part == shared && spelled < best {
			best, shared = spelled, part
		}
	}
	for _, laid := range []string{inHTMLLayout(best, now), formatHTML(written)} {
		if laid == "" || laid == written {
			continue
		}
		if got, ok := m.blockMeaning(laid); ok && got == meaning {
			return laid
		}
	}
	return written
}

// htmlToken is a tag or a word, the space before it, and what it says however
// it is spelled.
type htmlToken struct{ space, text, key string }

var (
	htmlTokenPattern     = regexp.MustCompile(`(\s*)(<!--(?s:.*?)-->|<(?:[^>"']|"[^"]*"|'[^']*')*>|[^<\s]+|<)`)
	htmlTagPattern       = regexp.MustCompile(`^<(/?[A-Za-z][A-Za-z0-9-]*)((?s:.*?))/?>$`)
	htmlAttributePattern = regexp.MustCompile(`[^\s=/"']+(?:\s*=\s*(?:"[^"]*"|'[^']*'|[^\s"'>]+))?`)
)

func htmlTokens(block string) []htmlToken {
	var tokens []htmlToken
	for _, found := range htmlTokenPattern.FindAllStringSubmatch(block, -1) {
		key := found[2]
		if tag := htmlTagPattern.FindStringSubmatch(key); tag != nil {
			attributes := htmlAttributePattern.FindAllString(tag[2], -1)
			slices.Sort(attributes)
			key = "<" + strings.ToLower(tag[1]) + " " + strings.Join(attributes, " ") + ">"
		}
		tokens = append(tokens, htmlToken{found[1], found[2], html.UnescapeString(key)})
	}
	return tokens
}

// matchHTMLTokens is the longest run of tokens old and now have in the same
// order: the index in old of each such token of now.
func matchHTMLTokens(old, now []htmlToken) map[int]int {
	if len(old)*len(now) > 1<<20 {
		return nil
	}
	length := make([][]int, len(old)+1)
	for i := range length {
		length[i] = make([]int, len(now)+1)
	}
	for i := len(old) - 1; i >= 0; i-- {
		for j := len(now) - 1; j >= 0; j-- {
			if old[i].key == now[j].key {
				length[i][j] = length[i+1][j+1] + 1
			} else {
				length[i][j] = max(length[i+1][j], length[i][j+1])
			}
		}
	}
	matched := map[int]int{}
	for i, j := 0, 0; i < len(old) && j < len(now); {
		switch {
		case old[i].key == now[j].key:
			matched[j] = i
			i, j = i+1, j+1
		case length[i+1][j] >= length[i][j+1]:
			i++
		default:
			j++
		}
	}
	return matched
}

// inHTMLLayout writes now with the spelling and spacing of old where they say
// the same, and a changed token where the one it replaces stood.
func inHTMLLayout(old string, now []htmlToken) string {
	if old == "" {
		return ""
	}
	was := htmlTokens(old)
	matched := matchHTMLTokens(was, now)
	kept := map[int]bool{} // the tokens of old that now still has
	for _, i := range matched {
		kept[i] = true
	}
	var out strings.Builder
	next := 0 // the token of old after the last one used
	for j, token := range now {
		if i, ok := matched[j]; ok {
			space := was[i].space
			// After something put in, the space is the edit's.
			if _, before := matched[j-1]; j > 0 && !before && i > 0 && kept[i-1] {
				space = token.space
			}
			out.WriteString(space + was[i].text)
			next = i + 1
			continue
		}
		// A token in another's place stands where that one stood. One put in
		// between has the space it was written with.
		space := token.space
		if next < len(was) && !kept[next] {
			space = was[next].space
			next++
		}
		out.WriteString(space + token.text)
	}
	return out.String()
}

// formatHTML breaks a paragraph or a division written on one line into a line
// for each element, indented. It breaks only where space changes nothing: just
// inside the container, and where there is space already.
func formatHTML(block string) string {
	if strings.Contains(block, "\n") || len(block) < 80 {
		return ""
	}
	tokens := htmlTokens(block)
	if len(tokens) < 3 {
		return ""
	}
	first, last := tokens[0].key, tokens[len(tokens)-1].key
	if !(strings.HasPrefix(first, "<p ") && last == "</p >" || strings.HasPrefix(first, "<div ") && last == "</div >") {
		return ""
	}
	var out strings.Builder
	out.WriteString(tokens[0].text)
	for i := 1; i < len(tokens)-1; i++ {
		token, before := tokens[i], tokens[i-1]
		switch {
		case i == 1 || token.space != "" && strings.HasPrefix(token.text, "<") && (strings.HasSuffix(before.text, ">") || before.text == "·"):
			out.WriteString("\n  ")
		default:
			out.WriteString(token.space)
		}
		out.WriteString(token.text)
	}
	out.WriteString("\n" + tokens[len(tokens)-1].text)
	return out.String()
}
