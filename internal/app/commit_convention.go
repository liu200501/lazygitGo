package app

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// commitSummaryLimit is the length past which a summary line gets cut off by
// most Git hosts and log views.
const commitSummaryLimit = 72

// commitType is one Conventional Commits type the commit form offers as a
// one-click prefix.
type commitType struct {
	Name string
	Hint string
}

// commitTypes lists the types in the order the chips show them.
var commitTypes = []commitType{
	{"feat", "Add, adjust or remove a feature"},
	{"fix", "Fix a bug"},
	{"refactor", "Restructure code without changing behaviour"},
	{"perf", "Improve performance"},
	{"style", "Formatting only, no change in meaning"},
	{"test", "Add or correct tests"},
	{"build", "Build tooling, CI or dependencies"},
	{"ci", "CI configuration and pipelines"},
	{"docs", "Documentation only"},
	{"chore", "Miscellaneous upkeep"},
	{"revert", "Revert an earlier commit"},
}

// commitPrefixPattern matches the "type(scope)!: " lead of a summary.
var commitPrefixPattern = regexp.MustCompile(`^(\w+)(\([^()]*\))?(!)?:\s*`)

// summaryCommitType names the known type a summary starts with, or "".
func summaryCommitType(summary string) string {
	m := commitPrefixPattern.FindStringSubmatch(summary)
	if m == nil {
		return ""
	}
	for _, t := range commitTypes {
		if t.Name == m[1] {
			return t.Name
		}
	}
	return ""
}

// withCommitType sets the type prefix of a summary. A prefix of another known
// type is replaced and keeps its scope and breaking mark; choosing the type
// the summary already has takes the prefix off again.
func withCommitType(summary, name string) string {
	if m := commitPrefixPattern.FindStringSubmatch(summary); m != nil && summaryCommitType(summary) != "" {
		rest := summary[len(m[0]):]
		if m[1] == name {
			return rest
		}
		return name + m[2] + m[3] + ": " + rest
	}
	return name + ": " + summary
}

// summaryLength counts the characters of the summary line.
func summaryLength(summary string) int {
	return utf8.RuneCountInString(strings.TrimSpace(summary))
}

// commitTypeChips is the row of type prefixes above the summary field.
// setSummary takes the summary with the chosen type on it.
func (a *app) commitTypeChips(setSummary func(string)) {
	ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
		for _, kind := range commitTypes {
			chip := settingsChoiceChip(kind.Name, tr(kind.Hint), func() bool {
				return summaryCommitType(a.commitTitle()) == kind.Name
			})
			chip.Children(func() { ui.Text(kind.Name).Style(s.SingleLine(true)) })
			chip.OnClick(handler(func() { setSummary(withCommitType(a.commitTitle(), kind.Name)) }))
		}
	})
}

// commitSummaryCounter shows the summary length against the usual limit, and
// says what the summary and the description are for.
func (a *app) commitSummaryCounter() {
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		missesPattern := live(a.summaryMissesPattern)
		ui.Show(missesPattern, func() {
			ui.Text(tr("Doesn't match your commit format")).Style(s.TextColor(s.Palette.Warning), smallText(1))
		}, func() {
			ui.Text(tr("Summary says what changed; the description says why.")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		})
		ui.Spacer()
		flatIconButton("Commit format check", tr("Check summaries against this repository's own pattern"), filterIcon, 13, 4,
			nil, a.openCommitPattern)
		length := live(func() int { return summaryLength(a.commitTitle()) })
		ui.Text(func() string { return fmt.Sprintf("%d/%d", length(), commitSummaryLimit) }).Style(smallText(1), s.Dynamic(func() s.Attr {
			if length() > commitSummaryLimit {
				return s.Of(s.TextColor(s.Palette.Danger), s.FontWeight(s.Bold))
			}
			return s.TextColor(s.Palette.TextMuted)
		})).Tooltip(tr("Summaries over 72 characters get cut off in most Git tools"))
	})
}
