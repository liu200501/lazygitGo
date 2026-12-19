package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOxlintStartsInTheOutermostConfiguredFolder(t *testing.T) {
	root := t.TempDir()
	for _, config := range []string{"web/.oxlintrc.json", "web/packages/core/.oxlintrc.json", "other/oxlint.config.ts"} {
		full := filepath.Join(root, filepath.FromSlash(config))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for path, want := range map[string]string{
		"web/src/main.ts":               "web",
		"web/packages/core/src/main.ts": "web",
		"other/main.js":                 "other",
		"main.js":                       "",
		"elsewhere/main.js":             "",
		"../main.js":                    "",
	} {
		expected := ""
		if want != "" {
			expected = filepath.Join(root, want)
		}
		if got := oxlintProjectRoot(root, path); got != expected {
			t.Errorf("%s: root %q, want %q", path, got, expected)
		}
	}

	// The file in view decides, and a file outside any project keeps the
	// project of the others.
	a := newApp(fakeOpener{})
	a.snapshot.Root = root
	server := &managedLanguageServer{}
	documents := map[string]*codeDocument{}
	follow := func(active string, want string) {
		t.Helper()
		a.code.active, documents[active] = active, &codeDocument{}
		a.followOxlintProject(server, documents)
		if server.workspaceKey != filepath.Join(root, want) {
			t.Fatalf("viewing %s: root %q, want %q", active, server.workspaceKey, want)
		}
	}
	follow("main.js", ".")
	follow("web/src/main.ts", "web")
	follow("main.js", "web")
	follow("other/main.js", "other")
}
