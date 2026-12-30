package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"regexp"
	"strings"
)

// conventionalCommitPattern is the Conventional Commits shape the pattern
// modal offers as a starting point.
//
// The type may be in any script.
const conventionalCommitPattern = `^(?<type>[\p{L}\p{M}\w]+)(?:\((?<scope>[^()]+)\))?(?<breaking>!)?:\s*(?<description>.+)`

// compileCommitPattern compiles a user pattern. An empty one is no pattern.
func compileCommitPattern(pattern string) (*regexp.Regexp, error) {
	if strings.TrimSpace(pattern) == "" {
		return nil, nil
	}
	return regexp.Compile(pattern)
}

// commitPattern is the pattern set for the open repository, "" when none is.
func (a *app) commitPattern() string {
	key := hostingBindingKey(a.remoteWebRepositoryKey())
	if key == "" {
		return ""
	}
	if pattern := a.settings.CommitPatterns[key]; pattern != asciiCommitPattern {
		return pattern
	}
	return conventionalCommitPattern
}

// asciiCommitPattern is what the modal offered when the form wrote types only
// in English. A repository that took it gets the one offered now.
const asciiCommitPattern = `^(?<type>\w+)(?:\((?<scope>[^()]+)\))?(?<breaking>!)?:\s*(?<description>.+)`

// setCommitPattern stores the open repository's pattern; empty removes it.
func (a *app) setCommitPattern(pattern string) {
	key := hostingBindingKey(a.remoteWebRepositoryKey())
	if key == "" {
		return
	}
	if pattern == "" {
		delete(a.settings.CommitPatterns, key)
	} else {
		if a.settings.CommitPatterns == nil {
			a.settings.CommitPatterns = map[string]string{}
		}
		a.settings.CommitPatterns[key] = pattern
	}
	a.saveSettings()
}

// commitPatternRegexp is the compiled pattern the user applied, kept until it
// changes. A pattern that no longer compiles counts as none.
func (a *app) commitPatternRegexp() *regexp.Regexp {
	if pattern := a.commitPattern(); a.commitPatternSource != pattern {
		a.commitPatternSource = pattern
		a.commitPatternRe, _ = compileCommitPattern(pattern)
	}
	return a.commitPatternRe
}

// summaryMissesPattern says the summary is there and fails the applied
// pattern. It only informs: committing is never blocked by it.
func (a *app) summaryMissesPattern() bool {
	re := a.commitPatternRegexp()
	summary := strings.TrimSpace(a.commitSummary)
	return re != nil && summary != "" && !re.MatchString(summary)
}

// openCommitPattern opens the pattern modal on the pattern in force.
func (a *app) openCommitPattern() {
	a.commitPatternDraft = a.commitPattern()
	a.showCommitPattern = true
}

// applyCommitPattern stores the draft when it compiles, and leaves the modal
// open with the reason when it does not.
func (a *app) applyCommitPattern() {
	draft := strings.TrimSpace(a.commitPatternDraft)
	if _, err := compileCommitPattern(draft); err != nil {
		return
	}
	a.setCommitPattern(draft)
	a.showCommitPattern = false
}

// commitPatternModal lets the user write the pattern their commit summaries
// should follow, and check it against the summary they are typing.
func (a *app) commitPatternModal() {
	a.repositoryFormModal(&a.showCommitPattern, 620, "Commit format check",
		"Warn when a summary does not match this repository's pattern. It never blocks a commit.", filterIcon, func() {
			valid := func() bool { _, err := compileCommitPattern(a.commitPatternDraft); return err == nil }
			field := textInput(bind(&a.commitPatternDraft)).Placeholder(conventionalCommitPattern)
			field.OnSubmit(handler(a.applyCommitPattern))
			recordedField(field.Element).Label(tr("Pattern")).AutoFocus()
			ui.DynamicOn(live(func() int {
				re, err := compileCommitPattern(a.commitPatternDraft)
				summary := strings.TrimSpace(a.commitSummary)
				switch {
				case err != nil:
					return 1
				case strings.TrimSpace(a.commitPatternDraft) == "" || summary == "":
					return 0
				case re.MatchString(summary):
					return 2
				}
				return 3
			}), func(state int) {
				switch state {
				case 1:
					ui.Text(tr("This is not a valid regular expression.")).Style(s.TextColor(s.Palette.Danger), smallText(1))
				case 2:
					ui.Text(tr("Your current summary matches.")).Style(s.TextColor(s.Palette.Success), smallText(1))
				case 3:
					ui.Text(tr("Your current summary does not match.")).Style(s.TextColor(s.Palette.Warning), smallText(1))
				}
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				dialogSecondaryButton(tr("Use Conventional Commits")).OnClick(handler(func() {
					a.commitPatternDraft = conventionalCommitPattern
				}))
				ui.Show(live(func() bool { return a.commitPattern() != "" }), func() {
					dialogSecondaryButton(tr("Turn off")).OnClick(handler(func() {
						a.setCommitPattern("")
						a.showCommitPattern = false
					}))
				})
				ui.Spacer()
				dialogSecondaryButton(tr("Cancel")).OnClick(handler(func() { a.showCommitPattern = false }))
				navPrimaryButton(tr("Apply")).Disabled(liveBool(func() bool { return !valid() })).
					OnClick(handler(a.applyCommitPattern))
			})
		})
}
