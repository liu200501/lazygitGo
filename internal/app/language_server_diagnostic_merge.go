package app

import (
	"sort"
	"strings"

	"github.com/egoist/mygo/ui/editor"
)

// mergeLanguageServerDiagnostics joins what several servers report for one
// document. Two servers often flag the same words (oxc and TypeScript both
// object to a stray token): a repeated message shows once, and different
// messages over the same range share one marker, each line saying who said it.
func mergeLanguageServerDiagnostics(byServer map[string][]editor.Diagnostic) []editor.Diagnostic {
	ids := make([]string, 0, len(byServer))
	for id := range byServer {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	type span struct{ start, end int }
	var order []span
	groups := make(map[span][]editor.Diagnostic)
	for _, id := range ids {
		for _, diagnostic := range byServer[id] {
			key := span{diagnostic.Start, diagnostic.End}
			if _, seen := groups[key]; !seen {
				order = append(order, key)
			}
			groups[key] = append(groups[key], diagnostic)
		}
	}
	merged := make([]editor.Diagnostic, 0, len(order))
	for _, key := range order {
		group := groups[key]
		if len(group) == 1 {
			merged = append(merged, group[0])
			continue
		}
		result := group[0]
		result.Message, result.Source = "", ""
		var lines []string
		seen := make(map[string]int)
		for _, diagnostic := range group {
			result.Severity = min(result.Severity, diagnostic.Severity)
			text := strings.TrimSpace(diagnostic.Message)
			norm := strings.ToLower(strings.TrimRight(text, ". "))
			if i, ok := seen[norm]; ok {
				if source := diagnostic.Source; source != "" && !strings.Contains(lines[i], "("+source) && !strings.Contains(lines[i], ", "+source) {
					lines[i] = strings.TrimSuffix(lines[i], ")") + ", " + source + ")"
				}
				continue
			}
			line := text
			if diagnostic.Source != "" {
				line += " (" + diagnostic.Source + ")"
			}
			seen[norm] = len(lines)
			lines = append(lines, line)
		}
		result.Message = strings.Join(lines, "\n")
		merged = append(merged, result)
	}
	return merged
}
