package app

import (
	"strconv"
	"strings"
)

// pairedLines gives, for each deleted line of a block of changes, the added
// line that replaces it, or -1. It pairs them as the diff viewer does when it
// marks the changed words (alignBySimilarity in MyGo's ui/editor): in order,
// the shorter side moved down to where its lines are most alike.
func pairedLines(deleted, added []string) []int {
	offset := pairOffset(deleted, added)
	pairs := make([]int, len(deleted))
	for i := range pairs {
		pair := i - offset
		if len(deleted) < len(added) {
			pair = i + offset
		}
		if pair < 0 || pair >= len(added) {
			pair = -1
		}
		pairs[i] = pair
	}
	return pairs
}

func pairOffset(a, b []string) int {
	short, long := a, b
	if len(a) > len(b) {
		short, long = b, a
	}
	if len(short) == len(long) || len(short) == 0 || len(short)*(len(long)-len(short)+1) > 4096 {
		return 0
	}
	squeeze := func(lines []string) []string {
		out := make([]string, len(lines))
		for i, line := range lines {
			out[i] = strings.Join(strings.Fields(line), "")
		}
		return out
	}
	short, long = squeeze(short), squeeze(long)
	score := func(offset int) float64 {
		sum := 0.0
		for i, line := range short {
			sum += lineSimilarity(line, long[i+offset])
		}
		return sum
	}
	best, bestScore := 0, score(0)
	for offset := 1; offset <= len(long)-len(short); offset++ {
		if sum := score(offset); sum > bestScore+0.5*float64(len(short)) {
			best, bestScore = offset, sum
		}
	}
	return best
}

// lineSimilarity is the share of two lines their common start and end make up.
func lineSimilarity(a, b string) float64 {
	longest := max(len(a), len(b))
	if a == b || longest == 0 {
		return 1
	}
	start := 0
	for start < len(a) && start < len(b) && a[start] == b[start] {
		start++
	}
	end := 0
	for end < len(a)-start && end < len(b)-start && a[len(a)-1-end] == b[len(b)-1-end] {
		end++
	}
	return float64(start+end) / float64(longest)
}

// pairChangedLines puts each added line of a file's patch right after the
// deleted line it replaces. Git writes a block's deletions first, then its
// additions, which leaves no place between them: taking the middle one of three
// changed lines would put it after the third. The patch means the same.
//
// A block with a "\ No newline" marker stays as Git wrote it. Only all of it
// can be taken, see splitsFinalNewlineChange.
func pairChangedLines(text string) string {
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	oldLeft, newLeft := 0, 0
	for i := 0; i < len(lines); {
		line := lines[i]
		if oldLeft <= 0 && newLeft <= 0 {
			oldLeft, newLeft = hunkLengths(line)
			out = append(out, line)
			i++
			continue
		}
		if !strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "+") {
			if !strings.HasPrefix(line, `\`) {
				oldLeft--
				newLeft--
			}
			out = append(out, line)
			i++
			continue
		}
		start := i
		var deleted, added []string
		for i < len(lines) && strings.HasPrefix(lines[i], "-") && oldLeft > 0 {
			deleted = append(deleted, lines[i])
			oldLeft--
			i++
		}
		for i < len(lines) && strings.HasPrefix(lines[i], "+") && newLeft > 0 {
			added = append(added, lines[i])
			newLeft--
			i++
		}
		if i == start { // not a patch Git writes
			return text
		}
		if len(deleted) == 0 || len(added) == 0 || i < len(lines) && strings.HasPrefix(lines[i], `\`) {
			out = append(out, lines[start:i]...)
			continue
		}
		content := func(lines []string) []string {
			texts := make([]string, len(lines))
			for i, line := range lines {
				texts[i] = line[1:]
			}
			return texts
		}
		next := 0
		for i, pair := range pairedLines(content(deleted), content(added)) {
			if pair >= 0 {
				// Lines added above the first pair.
				out = append(out, added[next:pair]...)
				next = pair + 1
			}
			out = append(out, deleted[i])
			if pair >= 0 {
				out = append(out, added[pair])
			}
		}
		out = append(out, added[next:]...)
	}
	return strings.Join(out, "\n")
}

// hunkLengths reads how many old and new lines follow a hunk's header, or none
// when line is not one.
func hunkLengths(line string) (oldLines, newLines int) {
	fields := strings.Fields(line)
	if len(fields) < 4 || fields[0] != "@@" || fields[3] != "@@" {
		return 0, 0
	}
	length := func(field string) int {
		_, count, ok := strings.Cut(field, ",")
		if !ok {
			return 1
		}
		n, _ := strconv.Atoi(count)
		return n
	}
	return length(fields[1]), length(fields[2])
}
