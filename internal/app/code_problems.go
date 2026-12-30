package app

import (
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	s "github.com/egoist/mygo/style"
)

// codeProblem is one diagnostic of an open file, placed by line and column.
type codeProblem struct {
	severity editor.Severity
	message  string
	source   string
	line     int // from 1
	column   int // from 1
}

// codeProblemFile is a file's problems, worst first by position.
type codeProblemFile struct {
	path     string
	problems []codeProblem
}

// codeProblemFiles lists the problems of every open file the language servers
// have reported on, files in path order.
func (a *app) codeProblemFiles() []codeProblemFile {
	return a.codeProblemsNow().files
}

// codeProblemCache is the problems of the open files read once, with the
// counts and what the list shows of them, for as long as nothing they depend on
// changes: reading a hundred thousand diagnostics for each of the status bar's
// counts and the list would be most of a frame.
type codeProblemCache struct {
	key    codeProblemKey
	files  []codeProblemFile
	errors int
	warns  int
	other  int
	// shown is files with the list's filters applied, made for shownKey.
	shown      []codeProblemFile
	shownKey   codeProblemShownKey
	shownValid bool
	valid      bool
}

type codeProblemKey struct {
	rev       uint64
	documents int
	versions  uint64
}

type codeProblemShownKey struct {
	query string
	level int
	only  string
}

// codeProblemsNow is the cached read of every open file's problems. Edits move
// the lines problems are on, so the buffers' versions are part of its key.
func (a *app) codeProblemsNow() *codeProblemCache {
	key := codeProblemKey{rev: a.code.problemsRev, documents: len(a.code.documents)}
	for _, document := range a.code.documents {
		if document != nil && document.state != nil && document.state.Buffer != nil {
			key.versions += uint64(document.state.Buffer.Version())
		}
	}
	cache := &a.code.problemsCache
	if cache.valid && cache.key == key {
		return cache
	}
	files := a.readCodeProblemFiles()
	errors, warnings, other := codeProblemTotals(files)
	*cache = codeProblemCache{key: key, files: files, errors: errors, warns: warnings, other: other, valid: true}
	return cache
}

func (a *app) readCodeProblemFiles() []codeProblemFile {
	var files []codeProblemFile
	for path, document := range a.code.documents {
		if document == nil || document.state == nil || document.state.Buffer == nil || len(document.languageDiagnostics) == 0 {
			continue
		}
		snapshot := document.state.Buffer.Snapshot()
		file := codeProblemFile{path: path}
		for _, diagnostics := range document.languageDiagnostics {
			for _, d := range diagnostics {
				pos := snapshot.Pos(min(max(d.Start, 0), snapshot.Len()))
				file.problems = append(file.problems, codeProblem{
					severity: d.Severity, message: d.Message, source: d.Source, line: pos.Line + 1, column: pos.Col + 1,
				})
			}
		}
		if len(file.problems) == 0 {
			continue
		}
		sort.SliceStable(file.problems, func(i, j int) bool {
			if file.problems[i].severity != file.problems[j].severity {
				return file.problems[i].severity < file.problems[j].severity
			}
			return file.problems[i].line < file.problems[j].line
		})
		files = append(files, file)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].path < files[j].path })
	return files
}

// filterCodeProblems keeps the problems that match text (in the message, the
// source or the file's path), whose severity is not hidden, and, when only is
// set, that are in that file. Files left with none are dropped.
func filterCodeProblems(files []codeProblemFile, query string, hidden map[editor.Severity]bool, only string) []codeProblemFile {
	query = strings.ToLower(strings.TrimSpace(query))
	var out []codeProblemFile
	for _, file := range files {
		if only != "" && file.path != only {
			continue
		}
		kept := codeProblemFile{path: file.path}
		for _, problem := range file.problems {
			if hidden[problem.severity] {
				continue
			}
			if query != "" && !strings.Contains(strings.ToLower(problem.message+"\n"+problem.source+"\n"+file.path), query) {
				continue
			}
			kept.problems = append(kept.problems, problem)
		}
		if len(kept.problems) > 0 {
			out = append(out, kept)
		}
	}
	return out
}

// problemLevelHidden is the severities a level of the list's menu leaves out:
// 0 is all of them, then errors, warnings, information and hints alone.
func problemLevelHidden(level int) map[editor.Severity]bool {
	if level <= 0 {
		return nil
	}
	only := [][]editor.Severity{nil, {editor.SeverityError}, {editor.SeverityWarning}, {editor.SeverityInfo}, {editor.SeverityHint}}
	if level >= len(only) {
		return nil
	}
	hidden := map[editor.Severity]bool{}
	for _, severity := range []editor.Severity{editor.SeverityError, editor.SeverityWarning, editor.SeverityInfo, editor.SeverityHint} {
		hidden[severity] = !slices.Contains(only[level], severity)
	}
	return hidden
}

// shownCodeProblems are the files the list shows now, filters applied.
func (a *app) shownCodeProblems() []codeProblemFile {
	only := ""
	if a.code.problemsCurrentOnly {
		only = a.code.active
	}
	cache := a.codeProblemsNow()
	key := codeProblemShownKey{query: a.code.problemsApplied, level: a.code.problemsLevel, only: only}
	if !cache.shownValid || cache.shownKey != key {
		cache.shown = filterCodeProblems(cache.files, key.query, problemLevelHidden(key.level), only)
		cache.shownKey, cache.shownValid = key, true
	}
	return cache.shown
}

// problemsPageSize is how many more problems each "Show more" draws.
const problemsPageSize = 300

func (a *app) problemsDrawLimit() int {
	return max(a.code.problemsLimit, problemsPageSize)
}

// limitCodeProblems keeps the first limit problems of files, cutting the file
// the limit falls in. total is how many there were.
func limitCodeProblems(files []codeProblemFile, limit int) (out []codeProblemFile, total int) {
	for _, file := range files {
		total += len(file.problems)
	}
	if total <= limit {
		return files, total
	}
	left := limit
	for _, file := range files {
		if left <= 0 {
			break
		}
		if len(file.problems) > left {
			file = codeProblemFile{path: file.path, problems: file.problems[:left]}
		}
		out = append(out, file)
		left -= len(file.problems)
	}
	return out, total
}

// setProblemsQuery follows the filter field at once and the list a moment
// later, once typing has stopped.
func (a *app) setProblemsQuery(query string) {
	a.code.problemsQuery = query
	a.code.problemsSeq++
	sequence := a.code.problemsSeq
	if query == "" {
		a.code.problemsApplied, a.code.problemsLimit = "", 0
		return
	}
	scheduleCodeSearch(problemsFilterDelay, func() {
		a.updateChanged(func() bool {
			if sequence != a.code.problemsSeq {
				return false
			}
			a.code.problemsApplied, a.code.problemsLimit = a.code.problemsQuery, 0
			return a.code.problemsOpen
		})
	})
}

const problemsFilterDelay = 180 * time.Millisecond

// codeProblemTotals counts the problems of the open files by kind: errors,
// warnings, and everything else (information and hints).
func codeProblemTotals(files []codeProblemFile) (errors, warnings, other int) {
	for _, file := range files {
		for _, problem := range file.problems {
			switch problem.severity {
			case editor.SeverityError:
				errors++
			case editor.SeverityWarning:
				warnings++
			default:
				other++
			}
		}
	}
	return errors, warnings, other
}

func codeProblemIcon(severity editor.Severity) (*ui.SVG, s.Color) {
	switch severity {
	case editor.SeverityError:
		return errorIcon, s.Palette.Danger
	case editor.SeverityWarning:
		return warningIcon, s.Palette.Warning
	case editor.SeverityHint:
		return hintIcon, s.Palette.TextMuted
	}
	return infoIcon, s.Palette.Accent
}

// codeProblemsShown says whether the status bar has the problems summary: the
// Editor is showing and Error Lens is on.
func (a *app) codeProblemsShown() bool {
	return a.workspaceTab == sectionCode && a.settings.EditorErrorLens && a.settings.EditorErrorLensStatusBar && len(a.code.documents) > 0
}

// codeProblemsButton is the status bar's summary of the open files' problems,
// as VS Code has it: error, warning and information counts. Pressed, it lists
// them all, and a row opens its place.
func (a *app) codeProblemsButton() {
	totals := func() (int, int, int) {
		cache := a.codeProblemsNow()
		return cache.errors, cache.warns, cache.other
	}
	button := compactTextButton(navButtonBase())
	button.Label(tr("Problems")).Tooltip(tr("Show problems in the open files"))
	button.Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			count := func(icon *ui.SVG, color s.Color, pick func(e, w, o int) int) {
				ui.Row().Style(s.Align(s.Center), s.Gap(3)).Children(func() {
					ui.Icon(icon).Style(s.FontSize(13), s.TextColor(color))
					ui.Text(live(func() string {
						e, w, o := totals()
						return strconv.Itoa(pick(e, w, o))
					})).Style(smallText(1))
				})
			}
			count(errorIcon, s.Palette.Danger, func(e, _, _ int) int { return e })
			count(warningIcon, s.Palette.Warning, func(_, w, _ int) int { return w })
			count(infoIcon, s.Palette.Accent, func(_, _, o int) int { return o })
		})
	})
	open := bindFunc(func() bool { return a.code.problemsOpen }, func(v bool) { a.code.problemsOpen = v })
	button.OnClick(handler(func() {
		a.code.problemsOpen = !a.code.problemsOpen
		a.code.problemsLimit = 0
	}))
	ui.Popover(button, open, func(ui.Element) {
		ui.Column().Style(s.Gap(4), s.Padding(4), s.Width(560), s.Height(460)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(3, 5)).Children(func() {
				// Off removes the summary from the status bar at once, and with
				// it this card. A scan in progress is not touched: it runs on
				// until the user stops it.
				recordedInput(ui.Switch(bindFunc(func() bool { return a.settings.EditorErrorLensStatusBar }, func(on bool) {
					a.settings.EditorErrorLensStatusBar = on
					if !on {
						a.code.problemsOpen = false
					}
					a.settingsChanged()
				}), "")).Label(tr("Show problems in the status bar")).Tooltip(tr("Turn off to remove the problem counts from the status bar"))
				ui.Text(tr("Problems")).Style(s.FontWeight(s.Bold))
				pillBadge(live(func() string {
					e, w, o := totals()
					return strconv.Itoa(e + w + o)
				}))
				ui.Box().Style(s.Grow(1))
				a.problemScanButton()
				bareIconButton("Close problems", "Close the list; loading files carries on", closeIcon, func() { a.code.problemsOpen = false })
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Padding(0, 2)).Children(func() {
				field := recordedField(searchField(bindFunc(func() string { return a.code.problemsQuery }, a.setProblemsQuery)).Placeholder(tr("Filter (e.g. text, source, file)")).Element).
					Label(tr("Filter problems"))
				field.Style(s.Grow(1), s.MinWidth(0))
				levels := []string{"All", "Errors", "Warnings", "Information", "Hints"}
				names := make([]string, len(levels))
				for i, level := range levels {
					names[i] = tr(level)
				}
				level := bindFunc(func() string { return names[min(max(a.code.problemsLevel, 0), len(names)-1)] }, func(name string) {
					if i := slices.Index(names, name); i >= 0 {
						a.code.problemsLevel = i
					}
				})
				recordedButton(selectField(level, names)).Label(tr("Severity")).Style(s.Width(130), s.NoShrink(true))
				flatToggleIconButton("Current file only", "Show only the problems of the file in front", fileIcon, 14, 5,
					func() bool { return a.code.problemsCurrentOnly }, func() { a.code.problemsCurrentOnly = !a.code.problemsCurrentOnly })
			})
			ui.Show(live(func() bool { return len(a.shownCodeProblems()) == 0 }), func() {
				// Nothing to list: the message sits in the middle of the room.
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text(live(func() string {
						if e, w, o := totals(); e+w+o == 0 {
							return tr("No problems have been detected in the open files.")
						}
						return tr("No problems match the filter.")
					})).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
				})
			}, func() {
				ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Overflow(s.Scroll)).Children(func() {
					ui.For(live(func() []codeProblemFile {
						files, _ := limitCodeProblems(a.shownCodeProblems(), a.problemsDrawLimit())
						return files
					}), func(file codeProblemFile) string { return file.path + "\x00" + strconv.Itoa(len(file.problems)) }, a.codeProblemFileView)
					ui.Show(live(func() bool {
						_, total := limitCodeProblems(a.shownCodeProblems(), a.problemsDrawLimit())
						return total > a.problemsDrawLimit()
					}), func() {
						more := compactTextButton(navButton("")).Style(s.AlignSelf(s.Center))
						more.Label(tr("Show more problems"))
						more.OnClick(handler(func() { a.code.problemsLimit = a.problemsDrawLimit() + problemsPageSize }))
						more.Children(func() {
							ui.Text(live(func() string {
								_, total := limitCodeProblems(a.shownCodeProblems(), a.problemsDrawLimit())
								return trf("Show more (%d of %d shown)", a.problemsDrawLimit(), total)
							})).Style(smallText(1), s.SingleLine(true))
						})
					})
				})
			})
		})
	})
}

func (a *app) codeProblemFileView(file codeProblemFile) {
	name := file.path
	dir := ""
	if i := strings.LastIndexByte(file.path, '/'); i >= 0 {
		name, dir = file.path[i+1:], file.path[:i]
	}
	ui.Column().Style(s.Gap(1)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(7), s.Padding(3, 5)).Children(func() {
			ui.Text(name).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.NoShrink(true))
			ui.Text(dir).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Grow(1))
			pillBadge(strconv.Itoa(len(file.problems)))
		})
		for _, problem := range file.problems {
			icon, color := codeProblemIcon(problem.severity)
			row := navButtonBase().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Start), s.Gap(7), s.Padding(3, 5, 3, 18),
				s.Hover(s.Background(s.Palette.SurfaceHover)))
			row.Label(tr("Go to problem") + ": " + errorLensMessage(problem.message)).Tooltip(problem.message)
			row.OnClick(handler(func() {
				a.code.problemsOpen = false
				a.openCodeLocation(file.path, problem.line, problem.column-1)
			}))
			row.Children(func() {
				ui.Icon(icon).Style(s.FontSize(13), s.TextColor(color), s.NoShrink(true))
				ui.Text(errorLensMessage(problem.message)).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Grow(1), s.Shrink(1), s.TextAlign(s.Start))
				if problem.source != "" {
					ui.Text(problem.source).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true), s.NoShrink(true))
				}
				ui.Text("[Ln "+strconv.Itoa(problem.line)+", Col "+strconv.Itoa(problem.column)+"]").
					Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true), s.NoShrink(true))
			})
		}
	})
}
