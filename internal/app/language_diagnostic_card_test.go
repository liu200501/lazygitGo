package app

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestTypeScriptMessagesAreTakenApart(t *testing.T) {
	for line, want := range map[string][]string{
		`Type '() => { a: string; }' is not assignable to type 'F'.`: {"Type ", "<() => { a: string; }>", " is not assignable to type ", "<F>", "."},
		`Property 'user' is missing in type '{ a: "it's"; }'.`:       {"Property ", "<user>", " is missing in type ", `<{ a: "it's"; }>`, "."},
		`'{' or ';' expected.`:               {"<{>", " or ", "<;>", " expected."},
		`Expected '{' to match '}' here.`:    {"Expected ", "<{>", " to match ", "<}>", " here."},
		`You can't do that, and don't try.`:  {"You can't do that, and don't try."},
		`Cannot find module './a b' or its.`: {"Cannot find module ", "<./a b>", " or its."},
		`Unterminated 'x`:                    {"Unterminated 'x"},
		`'''`:                                {"'''"},
	} {
		var got []string
		for _, part := range tsMessageParts(line) {
			if part.code {
				part.text = "<" + part.text + ">"
			}
			got = append(got, part.text)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s\n got %q\nwant %q", line, got, want)
		}
	}
}

func TestTypesAreLaidOut(t *testing.T) {
	for _, test := range []struct {
		width     int
		text, out string
	}{
		{80, "{ a: string; }", "{ a: string }"},
		{40, "() => { person: { a: string; b: string; }; }", "() => {\n  person: { a: string; b: string };\n}"},
		{10, "{}", "{}"},
		{12, "{ a: { b: \"x;{\"; }; c: 1; }[]", "{\n  a: {\n    b: \"x;{\";\n  };\n  c: 1;\n}[]"},
		{5, "{ a: string;", "{ a: string;"},
		{10, "Array<string> | undefined", "Array<string> | undefined"},
	} {
		if got := formatTSType(test.text, test.width); got != test.out {
			t.Errorf("%s\n got %q\nwant %q", test.text, got, test.out)
		}
	}
	const typed = "{ email: `${string}@${string}`; n?: 1 | \"a\"; f(x: Foo): void; } => \"open"
	joined := ""
	for _, token := range tsTypeTokens(typed) {
		joined += token.text
	}
	if joined != typed {
		t.Fatalf("coloring changed the text to %q", joined)
	}
}

func FuzzTypeScriptMessage(f *testing.F) {
	f.Add("Type '{ a: `${x}`; }' is \"not' {")
	f.Fuzz(func(t *testing.T, text string) {
		joined := ""
		for _, part := range tsMessageParts(text) {
			formatTSType(part.text, 20)
			if part.code {
				part.text = "'" + part.text + "'"
			}
			joined += part.text
		}
		if joined != text {
			t.Fatalf("%q became %q", text, joined)
		}
		joined = ""
		for _, token := range tsTypeTokens(text) {
			joined += token.text
		}
		if joined != text {
			t.Fatalf("coloring made %q of %q", joined, text)
		}
	})
}

func TestTypeScriptProblemsShowAsACard(t *testing.T) {
	files := map[string]string{"a.ts": "export const getUser: GetUserFunction = () => {\n  return { person: { fullName: \"a\", email: \"b\" } };\n};\n"}
	server := newFeatureLanguageServer("textDocument/hover")
	stubLanguageServerConnection(t, func(languageServerLaunch) (languageServerConnection, error) { return server, nil })
	stubCodeWorkspace(t, files)
	h := menuTestApp(t)
	openCodePageForTest(t, h, 1)
	h.app.openCodeFile("a.ts", 0)
	document := waitForCodeDocument(t, h, "a.ts")
	message := "Type '() => { person: { fullName: string; email: string; }; }' is not assignable to type 'GetUserFunction'.\n" +
		"  Property 'user' is missing in type '{ person: { fullName: string; email: string; }; }' but required in type '{ user: { name: string; email: `${string}@${string}.${string}`; age: number; }; }'."
	raw, _ := json.Marshal(map[string]any{"uri": languageServerFileURI(h.app.workingFilePath("a.ts")), "diagnostics": []any{
		map[string]any{"range": markRange(0, 13, 20), "severity": 1, "code": 2322, "source": "ts", "message": message, "relatedInformation": []any{
			map[string]any{"message": "'user' is declared here.", "location": map[string]any{
				"uri": languageServerFileURI(h.app.workingFilePath("GetUserFunction.ts")), "range": markRange(1, 2, 6)}},
		}},
	}})
	h.app.handleLanguageServerDiagnostics("typescript", raw, func() bool { return true })
	h.waitFor(t, "the problem", func() bool { return len(document.state.Diagnostics()) == 1 })
	document.state.ShowHover(13, 20, "", nil)
	h.refresh()
	h.tester.Advance(time.Second)
	h.finishFrames()
	for _, text := range []string{"Error", "(TS2322)", "GetUserFunction.ts:2:3"} {
		if !h.tester.HasText(text) {
			t.Errorf("the card has no %q: %q", text, h.texts())
		}
	}
	if !slices.ContainsFunc(h.texts(), func(text string) bool { return strings.Contains(text, "age: number") && strings.Contains(text, "\n") }) {
		t.Errorf("the type is not laid out: %q", h.texts())
	}
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		saveScreenshot(t, shots, "ts-error", h.tester)
	}
	if err := h.tester.Click("Copy the message"); err != nil {
		t.Fatal(err)
	}
	_ = ui.Cmd
}

func TestProblemDetailsFollowTheirMarker(t *testing.T) {
	at := func(start int, message, source, code string) languageDiagnosticDetail {
		return languageDiagnosticDetail{Diagnostic: editor.Diagnostic{Start: start, End: start + 3, Message: message, Source: source}, code: code}
	}
	document := &codeDocument{languageDiagnosticDetails: map[string][]languageDiagnosticDetail{
		"eslint": {at(4, "'x' is not defined.", "eslint", "no-undef"), at(90, "'x' is not defined.", "eslint", "far")},
		"ts":     {at(4, "Cannot find name 'x'.", "ts", "2304")},
	}}
	merged := mergeLanguageServerDiagnostics(map[string][]editor.Diagnostic{
		"eslint": {document.languageDiagnosticDetails["eslint"][0].Diagnostic}, "ts": {document.languageDiagnosticDetails["ts"][0].Diagnostic},
	})[0]
	merged.Start, merged.End = merged.Start+2, merged.End+2
	found := document.languageDiagnosticDetailsOf(merged)
	if len(found) != 2 || found[0].code != "no-undef" || found[1].label() != "TS2304" || found[0].label() != "eslint no-undef" {
		t.Fatalf("found %+v", found)
	}
	if found[0].page() != "" || !strings.HasSuffix(found[1].page(), "/ts2304/") {
		t.Fatalf("pages %q, %q", found[0].page(), found[1].page())
	}
	if other := document.languageDiagnosticDetailsOf(editor.Diagnostic{Message: "else"}); len(other) != 1 || other[0].Message != "else" {
		t.Fatalf("an unknown problem became %+v", other)
	}
}
