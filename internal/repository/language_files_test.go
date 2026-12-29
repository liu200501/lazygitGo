package repository

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestSourceFilesCountsLinesByFile(t *testing.T) {
	ctx := context.Background()
	dir, full := recoveryRepository(t)
	session := full.(*gitSession)
	for name, content := range map[string]string{
		"main.go":                 "package main\n\nfunc main() {}\n",
		"no newline.GO":           "a\nb",
		"sub/a:b 中文.py":           "x\n",
		"sub/main_test.go":        "package sub\n",
		"sub/quiet.json":          "{\n}\n",
		"Makefile":                "all:\n",
		"sub/Makefile":            "all:\n\ttrue\n",
		"empty.go":                "",
		"picture.png":             "\x00\x01\n",
		"vendor/dep/dep.go":       "package dep\n",
		"web/node_modules/a/b.js": "1\n",
		".gitattributes":          "*.json -diff\n",
	} {
		if name == "sub/a:b 中文.py" && filepath.Separator == '\\' {
			name = "sub/a b 中文.py"
		}
		file := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	runGit(t, dir, "add", "-A", "-f")
	runGit(t, dir, "-c", "user.name=T", "-c", "user.email=t@example.com", "commit", "-m", "files")
	// What is not committed is not counted.
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("one line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Settings of the user's own do not change the answer.
	for _, setting := range []string{"grep.column", "grep.lineNumber", "grep.fullName", "color.grep"} {
		value := "true"
		if setting == "color.grep" {
			value = "always"
		}
		runGit(t, dir, "config", setting, value)
	}

	files, same, err := session.SourceFiles(ctx, "")
	if err != nil || same || files.LinesError != nil {
		t.Fatalf("read: same %v, %v, lines %v", same, err, files.LinesError)
	}
	got := map[string]SourceFile{}
	for _, file := range files.Files {
		got[file.Path] = file
	}
	python := "sub/a:b 中文.py"
	if filepath.Separator == '\\' {
		python = "sub/a b 中文.py"
	}
	for name, want := range map[string]struct {
		language string
		lines    int
		test     bool
	}{
		"main.go": {"Go", 3, false}, "no newline.GO": {"Go", 2, false}, python: {"Python", 1, false},
		"sub/main_test.go": {"Go", 1, true}, "sub/quiet.json": {"JSON", 2, false},
		"Makefile": {"Makefile", 1, false}, "sub/Makefile": {"Makefile", 2, false},
	} {
		file, ok := got[name]
		if !ok || files.Languages[file.Language] != want.language || file.Lines != want.lines || file.Test != want.test {
			t.Errorf("%s: %+v (%v), want %+v", name, file, ok, want)
		}
	}
	for _, name := range []string{"empty.go", "picture.png", "vendor/dep/dep.go", "web/node_modules/a/b.js"} {
		if _, ok := got[name]; ok {
			t.Errorf("%s is counted", name)
		}
	}
	stats, err := session.LanguageStats(ctx)
	if err != nil || stats.TotalFiles != len(files.Files) {
		t.Errorf("the card counts %d files, the list %d (%v)", stats.TotalFiles, len(files.Files), err)
	}
	if _, same, err := session.SourceFiles(ctx, files.Tree); !same || err != nil {
		t.Errorf("the same tree was read again (%v)", err)
	}
}

func TestSourceFilesWithoutCommitsOrSource(t *testing.T) {
	ctx := context.Background()
	dir, full := recoveryRepository(t)
	session := full.(*gitSession)
	runGit(t, dir, "checkout", "--orphan", "bare")
	runGit(t, dir, "rm", "-rf", "--quiet", ".")
	if files, same, err := session.SourceFiles(ctx, ""); err != nil || same || len(files.Files) != 0 {
		t.Fatalf("no commit: %+v, %v, %v", files, same, err)
	}
	commitFile(t, dir, "note.txt", "x\n", "note", "2026-01-01T00:00:00Z")
	if files, _, err := session.SourceFiles(ctx, ""); err != nil || files.LinesError != nil || len(files.Files) != 0 {
		t.Fatalf("no source: %+v, %v", files, err)
	}
}

func TestIsTestPath(t *testing.T) {
	t.Parallel()
	for path, want := range map[string]bool{
		"a/b_test.go": true, "src/x.test.tsx": true, "src/x.spec.ts": true, "tests/util.py": true, "test_a.py": true,
		"src/__tests__/a.js": true, "src/test/java/A.java": true, "A/FooTests.cs": true, "FooTest.kt": true, "a_spec.rb": true,
		"latest.go": false, "Latest.java": false, "contest.py": false, "testing.go": false, "src/attest/a.go": false, "main.go": false,
	} {
		if got := isTestPath(path); got != want {
			t.Errorf("%s: %v", path, got)
		}
	}
}

// BenchmarkSourceFiles reads the repository named by LAZYGITGO_BENCH_REPO.
func BenchmarkSourceFiles(b *testing.B) {
	path := os.Getenv("LAZYGITGO_BENCH_REPO")
	if path == "" {
		b.Skip("set LAZYGITGO_BENCH_REPO")
	}
	full, err := openFullRepositorySessionForTest((Opener{}).Open(b.Context(), path))
	if err != nil {
		b.Fatal(err)
	}
	session := full.(*gitSession)
	for b.Loop() {
		if files, _, err := session.SourceFiles(b.Context(), ""); err != nil || files.LinesError != nil || len(files.Files) == 0 {
			b.Fatal(len(files.Files), err, files.LinesError)
		}
	}
}
