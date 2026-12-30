package app

import (
	"strings"

	"github.com/egoist/mygo/ui/editor"
)

// replaceTextEdits are the edits that turn old, which starts at offset of a
// text, into text: only of the lines that differ, so the caret, the folds and
// the marks of the others stay where they are.
func replaceTextEdits(old string, offset int, text string) []editor.Edit {
	if old == text {
		return nil
	}
	whole := []editor.Edit{{Start: offset, End: offset + len(old), Text: text}}
	starts := []int{0}
	for i := range len(old) {
		if old[i] == '\n' {
			starts = append(starts, i+1)
		}
	}
	lineStart := func(line int) int {
		if line < len(starts) {
			return starts[line]
		}
		return len(old)
	}
	var edits []editor.Edit
	for _, hunk := range editor.DiffPatch("a", "a", old, text).Hunks {
		line := hunk.OldStart - 1
		if hunk.OldLines == 0 {
			line = hunk.OldStart // the line it follows
		}
		first, added := line, strings.Builder{}
		changed := false
		flush := func() {
			if changed {
				edits = append(edits, trimTextEdit(old, lineStart(first), lineStart(line), added.String()))
			}
			added.Reset()
			changed = false
		}
		for _, raw := range hunk.Lines {
			if raw == "" {
				return whole
			}
			switch raw[0] {
			case '\\':
				// Which side has no last line end is told by the check below.
				return whole
			case '-', '+':
				if !changed {
					first, changed = line, true
				}
				if raw[0] == '-' {
					line++
				} else {
					added.WriteString(raw[1:] + "\n")
				}
			default:
				flush()
				line++
			}
		}
		flush()
	}
	// What the edits make is checked: a formatter must never lose text.
	var made strings.Builder
	at := 0
	for i, edit := range edits {
		if edit.Start < at || edit.End < edit.Start {
			return whole
		}
		made.WriteString(old[at:edit.Start])
		made.WriteString(edit.Text)
		at = edit.End
		edits[i].Start += offset
		edits[i].End += offset
	}
	made.WriteString(old[at:])
	if made.String() != text {
		return whole
	}
	return edits
}

// trimTextEdit leaves out of an edit what it would put back as it was.
func trimTextEdit(old string, start, end int, text string) editor.Edit {
	boundary := func(s string, i int) bool { return i <= 0 || i >= len(s) || s[i]&0xC0 != 0x80 }
	before := old[start:end]
	head := 0
	for head < len(before) && head < len(text) && before[head] == text[head] {
		head++
	}
	for !boundary(before, head) || !boundary(text, head) {
		head--
	}
	tail := 0
	for tail < len(before)-head && tail < len(text)-head && before[len(before)-1-tail] == text[len(text)-1-tail] {
		tail++
	}
	for tail > 0 && (!boundary(before, len(before)-tail) || !boundary(text, len(text)-tail)) {
		tail--
	}
	return editor.Edit{Start: start + head, End: end - tail, Text: text[head : len(text)-tail]}
}
