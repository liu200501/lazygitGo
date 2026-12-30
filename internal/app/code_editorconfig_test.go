package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui/editor"
)

func writeEditorConfigTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestEditorConfigSectionsMergeFromTheNearestFile(t *testing.T) {
	root := writeEditorConfigTree(t, map[string]string{
		".editorconfig":     "root = true\n# comment\n[*]\nindent_style = space\nindent_size = 2\ntrim_trailing_whitespace = true\n\n[*.go]\nindent_style = tab\ntab_width = 8\n\n[Makefile]\nindent_style = tab\n\n[*.{js,ts}]\nindent_size = 4\n",
		"web/.editorconfig": "[*.ts]\nindent_size = 3\nend_of_line = crlf\ninsert_final_newline = true\n\n[/lib/*.js]\ntrim_trailing_whitespace = unset\n",
		"web/a.ts":          "", "web/lib/b.js": "", "main.go": "", "sub/Makefile": "",
	})
	for _, test := range []struct {
		path string
		want editorConfigSettings
		eol  string
	}{
		{"main.go", editorConfigSettings{indentStyle: "tab", tabWidth: 8, indentSize: 2}, ""},
		{"sub/Makefile", editorConfigSettings{indentStyle: "tab", indentSize: 2, tabWidth: 2}, ""},
		{"web/a.ts", editorConfigSettings{indentStyle: "space", indentSize: 3, endOfLine: "crlf"}, "crlf"},
	} {
		got := editorConfigFor(root, test.path)
		if got.indentStyle != test.want.indentStyle || got.indentSize != test.want.indentSize ||
			got.tabWidth != test.want.tabWidth || got.endOfLine != test.want.endOfLine {
			t.Errorf("%s = %+v, want %+v", test.path, got, test.want)
		}
		if got.trimTrailing == nil || !*got.trimTrailing {
			t.Errorf("%s did not inherit trim_trailing_whitespace", test.path)
		}
	}
	if got := editorConfigFor(root, "web/a.ts"); got.insertFinalNewline == nil || !*got.insertFinalNewline {
		t.Errorf("web/a.ts insert_final_newline = %v", got.insertFinalNewline)
	}
	if got := editorConfigFor(root, "web/lib/b.js"); got.indentSize != 4 {
		t.Errorf("web/lib/b.js indent_size = %d, want 4", got.indentSize)
	}
}

func TestEditorConfigRootStopsTheSearch(t *testing.T) {
	root := writeEditorConfigTree(t, map[string]string{
		".editorconfig":     "[*]\nindent_size = 8\n",
		"pkg/.editorconfig": "root = true\n[*]\nend_of_line = lf\n",
		"pkg/a.txt":         "",
	})
	got := editorConfigFor(root, "pkg/a.txt")
	if got.indentSize != 0 || got.endOfLine != "lf" {
		t.Fatalf("got %+v, want only the root = true file's settings", got)
	}
}

func TestEditorConfigSetsIndentationAndAppliesOnSave(t *testing.T) {
	h := menuTestApp(t)
	root := useRealCodeWorkspace(t, h, map[string]string{
		".editorconfig": "[*.txt]\nindent_style = space\nindent_size = 2\nend_of_line = crlf\ntrim_trailing_whitespace = true\ninsert_final_newline = true\n",
		"a.txt":         "one  \n  two\t\nthree",
	})
	document := openRealCodeDocument(t, h, "a.txt")
	h.app.applyEditorConfig(document)
	if document.state.Indent != editor.IndentSpaces || document.state.TabSize != 2 {
		t.Fatalf("indent=%v tabSize=%d, want spaces and 2", document.state.Indent, document.state.TabSize)
	}
	document.state.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "zero\n"})
	h.app.saveCodeDocument(document)
	data, err := os.ReadFile(filepath.Join(root, "a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "zero\r\none\r\n  two\r\nthree\r\n"; string(data) != want {
		t.Fatalf("saved %q, want %q", data, want)
	}
}

func TestEditorConfigCanRemoveTheFinalNewline(t *testing.T) {
	h := menuTestApp(t)
	root := useRealCodeWorkspace(t, h, map[string]string{".editorconfig": "[*]\ninsert_final_newline = false\n", "a.txt": "x\n"})
	document := openRealCodeDocument(t, h, "a.txt")
	document.state.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "y"})
	h.app.saveCodeDocument(document)
	if data, _ := os.ReadFile(filepath.Join(root, "a.txt")); string(data) != "yx" {
		t.Fatalf("saved %q, want %q", data, "yx")
	}
}

func TestEditorConfigIsReadAgainAfterItIsSaved(t *testing.T) {
	h := menuTestApp(t)
	root := useRealCodeWorkspace(t, h, map[string]string{".editorconfig": "[*]\nindent_size = 2\n", "a.txt": "x\n"})
	document := openRealCodeDocument(t, h, "a.txt")
	if got := h.app.documentEditorConfig(document).indentSize; got != 2 {
		t.Fatalf("indent_size = %d", got)
	}
	config := openRealCodeDocument(t, h, ".editorconfig")
	config.state.Buffer.Reset("[*]\nindent_size = 6\n")
	config.state.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "# \n"})
	h.app.saveCodeDocument(config)
	if got := h.app.documentEditorConfig(document).indentSize; got != 6 {
		t.Fatalf("after saving .editorconfig indent_size = %d, want 6 (root %s)", got, root)
	}
}
