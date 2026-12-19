package app

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// lineReferenceText is a file and lines as people paste them: path:12,
// path:12-20, path:12:5 (a column follows), or GitHub's path#L12-L20.
var lineReferenceText = regexp.MustCompile(`^(.+?)(?::(\d+)(?:[-–](\d+))?(?::\d+)?|#L(\d+)(?:-L?(\d+))?)$`)

// typedLineReference is what the command palette read from a typed reference.
type typedLineReference struct {
	path        string
	first, last int
	// ref is a branch to follow the lines onto, from a branch: word.
	ref string
}

// parseLineReference reads "path:12-20" with an optional "branch:origin/main"
// after it. It takes only text that names lines, so an ordinary search such as
// "step:3" is not mistaken for one.
func parseLineReference(text string) (typedLineReference, bool) {
	words := splitSearchWords(strings.TrimSpace(text))
	if len(words) == 0 || len(words) > 2 {
		return typedLineReference{}, false
	}
	match := lineReferenceText.FindStringSubmatch(words[0])
	if match == nil {
		return typedLineReference{}, false
	}
	reference := typedLineReference{path: strings.Trim(match[1], `"`)}
	numbers := []string{match[2], match[3]}
	if match[2] == "" {
		numbers = []string{match[4], match[5]}
	}
	reference.first, _ = strconv.Atoi(numbers[0])
	reference.last = reference.first
	if numbers[1] != "" {
		reference.last, _ = strconv.Atoi(numbers[1])
	}
	if reference.first < 1 || reference.path == "" || strings.HasPrefix(reference.path, "-") {
		return typedLineReference{}, false
	}
	if reference.last < reference.first {
		reference.first, reference.last = reference.last, reference.first
	}
	if len(words) == 2 {
		ref, ok := strings.CutPrefix(words[1], "branch:")
		if !ok || ref == "" || strings.HasPrefix(ref, "-") {
			return typedLineReference{}, false
		}
		reference.ref = ref
	}
	return reference, true
}

// lineReferenceFiles are the repository files a typed path can mean: the file
// itself, or else the files that end with it, so "user.c:12" finds
// kernel/user.c. When the file list is not read yet the path is taken as typed
// if it looks like one.
func (a *app) lineReferenceFiles(path string) []string {
	const limit = 5
	path = strings.TrimPrefix(path, "./")
	if !a.code.filesLoaded {
		if strings.ContainsAny(path, "/.") {
			return []string{path}
		}
		return nil
	}
	var matches []string
	for _, file := range a.code.files {
		if file == path {
			return []string{file}
		}
		if strings.HasSuffix(file, "/"+path) && len(matches) < limit {
			matches = append(matches, file)
		}
	}
	return matches
}

// lineHistorySpecs are the palette's offers for a typed file and lines: one
// for each file the path can mean.
func lineHistorySpecs(a *app, reference typedLineReference) []commandSpec {
	var specs []commandSpec
	for _, file := range a.lineReferenceFiles(reference.path) {
		file := file
		detail := lineReference(file, reference.first, reference.last)
		if reference.ref != "" {
			detail += " · " + reference.ref
		}
		specs = append(specs, commandSpec{
			ID: commandID("history/lines/" + detail), Label: lineHistoryLabel, Detail: detail, Group: commandGroupHistory,
			Glyph: historyIcon, NoFilter: true, Resolve: lineHistoryCommandState,
			Run: func(ctx commandContext) {
				ctx.Shell.closeCommandPalette(true)
				ctx.App.openLineHistoryAt(file, reference.first, reference.last, reference.ref)
			},
		})
	}
	return specs
}

func lineHistoryCommandState(ctx commandContext) commandState {
	state := repositoryStateAllowBusy(ctx)
	if state.Enabled && ctx.App != nil {
		if _, ok := ctx.App.session.(repository.LineHistorySession); !ok {
			state.Enabled = false
			state.DisabledReason = "This repository cannot show the history of lines"
		}
	}
	return state
}
