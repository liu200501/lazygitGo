package app

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui/mdeditor"
)

// The block editor writes the whole draft in its own style: another mark for
// lists, no size on a picture, a list that began at 3 begins at 1. That is fine
// for what the reader wrote, and not for the parts of someone's description they
// left alone: those keep the words they were read with.

// draftSource is what a draft said when the editor took it, block by block.
type draftSource struct {
	text   string
	ready  bool
	blocks []draftSourceBlock
}

// draftSourceBlock is a block as it was written, and what the editor makes of
// it, which can be several.
type draftSourceBlock struct {
	text    string
	written []string
}

// draftBlocks splits Markdown at its blank lines, but for those in fenced code.
func draftBlocks(text string) []string {
	var blocks, block []string
	fence := ""
	for line := range strings.SplitSeq(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if fence == "" && trimmed == "" {
			if len(block) > 0 {
				blocks, block = append(blocks, strings.Join(block, "\n")), nil
			}
			continue
		}
		block = append(block, line)
		mark := trimmed[:len(trimmed)-len(strings.TrimLeft(trimmed, "`~"))]
		switch {
		case fence == "":
			// A line of code in the text can begin with ``` as well.
			if len(mark) >= 3 && strings.Count(mark, mark[:1]) == len(mark) && !strings.Contains(trimmed[len(mark):], "`") {
				fence = mark
			}
		case mark == trimmed && strings.HasPrefix(mark, fence) && strings.Count(mark, fence[:1]) == len(mark):
			fence = ""
		}
	}
	if len(block) > 0 {
		blocks = append(blocks, strings.Join(block, "\n"))
	}
	return blocks
}

// keep gives text, as the editor wrote it, with every block that still says what
// it said at first as it was written then.
func (d *draftSource) keep(text string) string {
	if strings.TrimSpace(d.text) == "" {
		return text
	}
	if !d.ready {
		d.ready = true
		for _, block := range draftBlocks(d.text) {
			written := draftBlocks(bareLinks(mdeditor.NewDocument(htmlImagesToMarkdown(block)).Markdown()))
			if len(written) > 0 && !slices.Equal(written, []string{block}) {
				d.blocks = append(d.blocks, draftSourceBlock{block, written})
			}
		}
	}
	if len(d.blocks) == 0 {
		return text
	}
	now := draftBlocks(text)
	used, kept := make([]bool, len(d.blocks)), false
	for at := 0; at < len(now); at++ {
		for i, block := range d.blocks {
			end := at + len(block.written)
			if used[i] || end > len(now) || !slices.Equal(now[at:end], block.written) {
				continue
			}
			used[i], kept = true, true
			now = slices.Replace(now, at, end, block.text)
			break
		}
	}
	if !kept {
		return text
	}
	tail := text[len(strings.TrimRight(text, "\n")):]
	return strings.Join(now, "\n\n") + tail
}
