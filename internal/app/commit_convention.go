package app

import (
	"fmt"
	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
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

// withCommitType sets the type prefix of a summary, written as word. A prefix
// of another known type is replaced and keeps its scope and breaking mark;
// choosing the type the summary already has takes the prefix off again.
func withCommitType(summary, name, word string) string {
	subject, ok := parseCommitSubject(summary)
	switch {
	case !ok, subject.sentence, subject.kind == "merge":
		return word + ": " + summary
	case subject.kind == name:
		return subject.lead + subject.text
	}
	return subject.with(word)
}

// rewordCommitType writes a summary's type as say does. A spelling the form
// does not offer, such as "hotfix", is the author's choice and stays.
func rewordCommitType(summary string, say func(name string) string) string {
	subject, ok := parseCommitSubject(summary)
	if !ok || subject.sentence || !offeredCommitTypeWord(subject.word) {
		return summary
	}
	return subject.with(say(subject.kind))
}

// summaryLength counts the characters of the summary line.
func summaryLength(summary string) int {
	return utf8.RuneCountInString(strings.TrimSpace(summary))
}

// commitTypeChips is the row of type prefixes above the summary field, and the
// language they are written in. setSummary takes the summary with the chosen
// type on it.
func (a *app) commitTypeChips(setSummary func(string)) {
	ui.Row().Style(s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
		ui.DynamicOn(live(a.commitTypeLanguage), func(string) {
			for _, kind := range commitTypes {
				a.commitTypeChip(kind, setSummary)
			}
		})
		a.commitTypeLanguageButton(setSummary)
	})
}

func (a *app) commitTypeChip(kind commitType, setSummary func(string)) {
	word := a.commitTypeWord(kind.Name)
	chosen := func() bool { return summaryCommitType(a.commitTitle()) == kind.Name }
	chip := settingsChoiceChip(word, tr(kind.Hint), chosen)
	// The colors are those of the tag the commit will have in the lists; the
	// chosen type is filled with its own.
	chip.Style(restyled(func(t *ui.Theme) s.Attr {
		c := a.commitTypeTag(kind.Name).color(t)
		if chosen() {
			on := s.Hex("#ffffff")
			if t.Dark {
				on = s.Hex("#14161a")
			}
			return s.Of(s.Background(c), s.BorderColor(c), s.TextColor(on), s.Hover(s.Background(c.Alpha(0.88))))
		}
		return s.Of(s.Background(c.Alpha(0.18)), s.BorderColor(c.Alpha(0.45)), s.TextColor(c), s.Hover(s.Background(c.Alpha(0.3))))
	}))
	chip.Children(func() { ui.Text(word).Style(s.SingleLine(true), s.FontWeight(s.Bold)) })
	chip.OnClick(handler(func() { setSummary(withCommitType(a.commitTitle(), kind.Name, word)) }))
}

// commitTypeLanguageButton chooses the language the types are written in. A
// type already on the summary changes with it.
func (a *app) commitTypeLanguageButton(setSummary func(string)) {
	name := func() string {
		for _, choice := range i18n.Choices {
			if choice.Code == a.commitTypeLanguage() {
				return choice.Name
			}
		}
		return ""
	}
	button := navButtonBase().Label(tr("Language of commit types")).
		Tooltip(live(func() string {
			return tr("Language of commit types") + " · " + name() + "\n" +
				tr("The language the type is written in. Release tools and commit checks often read only the English ones.")
		}))
	button.Style(s.Width(28), s.Height(28), s.Padding(0), s.Align(s.Center), s.Justify(s.Center), cornerRadius(6), s.NoShrink(true),
		s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	button.PopoverMenuButton(safeEvent(func(m *ui.Menu) {
		for _, choice := range i18n.Choices {
			m.Item(choice.Name).Radio(choice.Code == a.commitTypeLanguage()).OnClick(handler(func() {
				a.settings.CommitTypeLanguage = choice.Code
				a.saveSettings()
				if summary := a.commitTitle(); rewordCommitType(summary, a.commitTypeWord) != summary {
					setSummary(rewordCommitType(summary, a.commitTypeWord))
				}
			}))
		}
	}))
	button.Children(func() { ui.Icon(languageIcon).Style(s.FontSize(16)) })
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
