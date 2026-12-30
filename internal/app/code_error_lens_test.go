package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"
)

func TestErrorLensLinesKeepsTheWorstMessageAndCountsTheRest(t *testing.T) {
	diagnostics := []editor.Diagnostic{
		{Start: 12, Severity: editor.SeverityWarning, Message: "declared and not used"},
		{Start: 15, Severity: editor.SeverityError, Message: "undefined: foo\nsecond line"},
		{Start: 2, Severity: editor.SeverityHint, Message: "a hint"},
		{Start: 40, Severity: editor.SeverityWarning, Message: "   "},
	}
	lineOf := func(offset int) int { return offset / 10 }

	lines := errorLensLines(diagnostics, lineOf, 1<<editor.SeverityError|1<<editor.SeverityWarning)
	if len(lines) != 1 {
		t.Fatalf("lines = %+v, want one: the hint and the blank message are hidden", lines)
	}
	if got := lines[0]; got.line != 1 || got.severity != editor.SeverityError || got.message != "undefined: foo" || got.more != 1 {
		t.Fatalf("line = %+v, want the error on line 1 with one more", got)
	}

	withHints := errorLensLines(diagnostics, lineOf, 0b1111)
	if len(withHints) != 2 || withHints[0].line != 0 {
		t.Fatalf("lines with hints = %+v, want lines 0 and 1 in order", withHints)
	}
}

func TestErrorLensMessageIsCut(t *testing.T) {
	got := errorLensMessage(strings.Repeat("x", errorLensMaxMessage+30))
	if runes := []rune(got); len(runes) != errorLensMaxMessage+1 || runes[len(runes)-1] != '…' {
		t.Fatalf("message length = %d, want it cut with an ellipsis", len(runes))
	}
}

func TestErrorLensSeveritiesDefaultToErrorsAndWarnings(t *testing.T) {
	if !errorLensHas(nil, "error") || !errorLensHas(nil, "warning") || errorLensHas(nil, "info") || errorLensHas(nil, "hint") {
		t.Fatal("unset severities should mean errors and warnings")
	}
	chosen := errorLensToggle(nil, "hint", true)
	if got := strings.Join(chosen, ","); got != "error,warning,hint" {
		t.Fatalf("after turning hints on = %q", got)
	}
	chosen = errorLensToggle(chosen, "error", false)
	chosen = errorLensToggle(chosen, "warning", false)
	chosen = errorLensToggle(chosen, "hint", false)
	if chosen == nil || len(chosen) != 0 {
		t.Fatalf("all off = %#v, want an empty, non-nil list so it is not read as the default", chosen)
	}
}

func TestErrorLensTooltipListsTheWorstFirstAndCapsTheRest(t *testing.T) {
	diagnostics := []editor.Diagnostic{{Start: 1, Severity: editor.SeverityWarning, Message: "w"}, {Start: 2, Severity: editor.SeverityError, Message: "e"}}
	lines := errorLensLines(diagnostics, func(int) int { return 0 }, 0b1111)
	if got := errorLensTooltip(lines[0].all); got != "error: e\nwarning: w" {
		t.Fatalf("tooltip = %q", got)
	}
	many := make([]errorLensTip, 8)
	if got := errorLensTooltip(many); !strings.HasSuffix(got, "…and 2 more") || strings.Count(got, "\n") != 6 {
		t.Fatalf("tooltip = %q, want six lines then a count", got)
	}
}

func TestCodeProblemCountsCountErrorsAndWarningsOfAnOpenFile(t *testing.T) {
	a := &app{}
	a.code.documents = map[string]*codeDocument{"x.go": {languageDiagnostics: map[string][]editor.Diagnostic{
		"one": {{Severity: editor.SeverityError}, {Severity: editor.SeverityWarning}},
		"two": {{Severity: editor.SeverityError}, {Severity: editor.SeverityInfo}},
	}}}
	if e, w := a.codeProblemCounts("x.go"); e != 2 || w != 1 {
		t.Fatalf("errors=%d warnings=%d", e, w)
	}
	if e, w := a.codeProblemCounts("other.go"); e != 0 || w != 0 {
		t.Fatal("a file that is not open has no problems to show")
	}
}

func TestErrorLensIsOffByDefaultAndStatusBarProblemsAreCounted(t *testing.T) {
	if d := defaultSettings(); d.EditorErrorLens || d.EditorErrorLensStatusBar || !d.EditorErrorLensHideInExplorer {
		t.Fatalf("Error Lens, its status bar counts and its explorer marks should all start off: %+v", d)
	}
	files := []codeProblemFile{{path: "a.go", problems: []codeProblem{
		{severity: editor.SeverityError}, {severity: editor.SeverityWarning}, {severity: editor.SeverityInfo}, {severity: editor.SeverityHint},
	}}, {path: "b.go", problems: []codeProblem{{severity: editor.SeverityError}}}}
	if e, w, o := codeProblemTotals(files); e != 2 || w != 1 || o != 2 {
		t.Fatalf("errors=%d warnings=%d other=%d", e, w, o)
	}
}

func TestFilterCodeProblemsByTextSeverityAndFile(t *testing.T) {
	files := []codeProblemFile{
		{path: "a.go", problems: []codeProblem{{severity: editor.SeverityError, message: "Unused variable"}, {severity: editor.SeverityHint, message: "defined here", source: "ts"}}},
		{path: "b/c.go", problems: []codeProblem{{severity: editor.SeverityWarning, message: "Deprecated call"}}},
	}
	if got := filterCodeProblems(files, "UNUSED", nil, ""); len(got) != 1 || len(got[0].problems) != 1 {
		t.Fatalf("text filter: %+v", got)
	}
	if got := filterCodeProblems(files, "", map[editor.Severity]bool{editor.SeverityError: true, editor.SeverityHint: true}, ""); len(got) != 1 || got[0].path != "b/c.go" {
		t.Fatalf("severity filter: %+v", got)
	}
	if got := filterCodeProblems(files, "", nil, "a.go"); len(got) != 1 || got[0].path != "a.go" {
		t.Fatalf("file filter: %+v", got)
	}
	if got := filterCodeProblems(files, "b/c", nil, ""); len(got) != 1 || got[0].path != "b/c.go" {
		t.Fatalf("path filter: %+v", got)
	}
}

func TestProblemScanWithNothingToLoadFinishesAtOnce(t *testing.T) {
	a := &app{}
	a.snapshot.Root = "/repo"
	a.code.files = []string{"notes.unknown-extension"}
	a.updateChanged = func(fn func() bool) { fn() }
	a.startProblemScan()
	if a.code.scan == nil || a.code.scan.running() {
		t.Fatal("a scan with no covered files should finish immediately")
	}
	a.unloadProblemScan()
	if a.code.scan != nil {
		t.Fatal("unloading should forget the scan")
	}
}

func TestProblemLevelHidesTheOtherSeverities(t *testing.T) {
	if problemLevelHidden(0) != nil {
		t.Fatal("All hides nothing")
	}
	hidden := problemLevelHidden(2)
	if hidden[editor.SeverityWarning] || !hidden[editor.SeverityError] || !hidden[editor.SeverityInfo] || !hidden[editor.SeverityHint] {
		t.Fatalf("warnings only: %v", hidden)
	}
}

func TestProblemsInTheExplorerAreHiddenByDefault(t *testing.T) {
	if !defaultSettings().EditorErrorLensHideInExplorer {
		t.Fatal("the explorer's problem marks should be off unless chosen")
	}
}

func TestLimitCodeProblemsCutsTheListAndCountsAll(t *testing.T) {
	file := func(path string, n int) codeProblemFile {
		return codeProblemFile{path: path, problems: make([]codeProblem, n)}
	}
	files := []codeProblemFile{file("a", 5), file("b", 5), file("c", 5)}
	out, total := limitCodeProblems(files, 7)
	if total != 15 || len(out) != 2 || len(out[0].problems) != 5 || len(out[1].problems) != 2 {
		t.Fatalf("limited to %+v of %d", out, total)
	}
	if out, total := limitCodeProblems(files, 15); len(out) != 3 || total != 15 {
		t.Fatalf("a list within its limit changed: %d files of %d", len(out), total)
	}
	if len(files[1].problems) != 5 {
		t.Fatal("limiting must not cut the cached list")
	}
}
