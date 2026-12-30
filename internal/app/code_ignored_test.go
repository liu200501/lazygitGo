package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func TestIgnoredFilesAndFoldersAreListedAndOpenedLazily(t *testing.T) {
	root := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q")
	write := func(name, content string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".gitignore", ".env\n.venv/\n.cache/\n")
	write(".env", "A=1\n")
	write(".venv/bin/python", "x")
	write(".venv/lib/site.py", "x")
	write("src/main.py", "print(1)\n")
	run("add", ".gitignore", "src/main.py")

	files, directories := listCodeIgnored(root)
	if !reflect.DeepEqual(files, []string{".env"}) || !reflect.DeepEqual(directories, []string{".venv"}) {
		t.Fatalf("ignored files %v, folders %v; want [.env] and [.venv]", files, directories)
	}

	h := menuTestApp(t)
	h.app.snapshot.Root = root
	h.app.code.files = []string{".gitignore", "src/main.py"}
	h.app.code.ignoredFiles = files
	h.app.code.ignoredDirs = map[string]bool{".venv": false}
	h.app.syncCodeTree()
	has := func(path string) bool {
		for _, row := range h.app.code.rows {
			if row.path == path {
				return true
			}
		}
		return false
	}
	if !has(".env") || !has(".venv") || has(".venv/bin") {
		t.Fatalf("the tree must show .env and a folded .venv: %+v", h.app.code.rows)
	}
	h.app.toggleFileTreeDirectory(codeFileTreeScope, ".venv")
	h.app.syncCodeTree()
	if !has(".venv/bin") || !has(".venv/lib") {
		t.Fatalf("opening .venv did not list its folders: %+v", h.app.code.rows)
	}
	for _, file := range h.app.code.files {
		if file == ".env" {
			t.Fatal("ignored files must stay out of the search list")
		}
	}
}

func TestFilteringTheExplorerLeavesIgnoredEntriesOut(t *testing.T) {
	h := menuTestApp(t)
	h.app.code.files = []string{"src/oxc.go"}
	h.app.code.ignoredFiles = []string{".oxc.env"}
	h.app.code.ignoredDirs = map[string]bool{"build/oxc-cache": false}
	h.app.code.filter = "oxc"
	h.app.syncCodeTree()
	for _, row := range h.app.code.rows {
		if row.path == ".oxc.env" || row.path == "build/oxc-cache" {
			t.Fatalf("a filter listed the ignored entry %q", row.path)
		}
	}
	if len(h.app.code.rows) == 0 {
		t.Fatal("the filter lost the ordinary match")
	}
}

func TestBinaryFilesAreRecognisedWithoutReadingThem(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if !sniffBinaryFile(write("pack.zip", []byte("PK"))) {
		t.Fatal("a .zip is binary by its name")
	}
	if !sniffBinaryFile(write("image.out", []byte("ab\x00cd"))) {
		t.Fatal("a file with a zero byte is binary")
	}
	if sniffBinaryFile(write("notes.out", []byte("plain text\n"))) || sniffBinaryFile(write("empty.txt", nil)) {
		t.Fatal("a text file was taken for binary")
	}
	if sniffBinaryFile(write("utf16.out", []byte("h\x00i\x00!\x00"))) {
		t.Fatal("UTF-16 text was taken for binary")
	}
	if sniffBinaryFile(filepath.Join(dir, "missing.zip")) {
		t.Fatal("a missing file must be left to the normal read, which reports it")
	}
	// Opening one shows the binary notice without ever calling the file reader.
	h := menuTestApp(t)
	root := useRealCodeWorkspace(t, h, map[string]string{"main.go": "package main\n"})
	if err := os.WriteFile(filepath.Join(root, "big.zip"), []byte("PK\x03\x04"), 0o644); err != nil {
		t.Fatal(err)
	}
	read := readWorkingFile
	t.Cleanup(func() { readWorkingFile = read })
	readWorkingFile = func(name string) ([]byte, error) {
		if filepath.Base(name) == "big.zip" {
			t.Error("a binary file was read into memory")
		}
		return read(name)
	}
	document := openRealCodeDocument(t, h, "big.zip")
	if !document.binary {
		t.Fatal("the archive was not shown as binary")
	}
}

func TestIgnoredFileSetFollowsTheList(t *testing.T) {
	var state codeState
	state.ignoredFiles = []string{".env"}
	first := state.ignoredFileSet()
	if !first[".env"] || testing.AllocsPerRun(10, func() { state.ignoredFileSet() }) != 0 {
		t.Fatalf("the set was not kept: %v", first)
	}
	state.ignoredFiles = append(state.ignoredFiles, "cache/a")
	if !state.ignoredFileSet()["cache/a"] {
		t.Fatal("an appended file is not in the set")
	}
	state.ignoredFiles = []string{"other", "names"}
	if set := state.ignoredFileSet(); set[".env"] || !set["other"] {
		t.Fatalf("a replaced list left the old set: %v", set)
	}
	state.ignoredFiles = nil
	if len(state.ignoredFileSet()) != 0 {
		t.Fatal("an emptied list left files in the set")
	}
}
