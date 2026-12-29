package repository

import (
	"context"
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// SourceFile is one source file of the checked-out commit.
type SourceFile struct {
	Path  string
	Lines int
	Bytes int64
	// Language is an index into SourceFiles.Languages.
	Language uint8
	Test     bool
}

// SourceFiles is every file LanguageStats counts, one by one and with its lines.
type SourceFiles struct {
	// Tree is what was read: the same tree has the same files.
	Tree      string
	Languages []string
	Files     []SourceFile
	// LinesError tells why the lines are not known. The sizes still are.
	LinesError error
}

// SourceFiles reads the source files of HEAD. known is the Tree of an earlier
// answer: when HEAD still has it, nothing is read and same is true.
//
// Two Git processes run side by side, one for the sizes and one for the lines,
// and only files of a known language are opened.
func (s *gitSession) SourceFiles(ctx context.Context, known string) (files SourceFiles, same bool, err error) {
	if err := ctx.Err(); err != nil {
		return SourceFiles{}, false, err
	}
	out, err := s.cmd.New([]string{"git", "rev-parse", "--verify", "--quiet", "HEAD^{tree}"}).DontLog().RunWithOutput()
	tree := strings.TrimSpace(out)
	if err != nil || tree == "" {
		// No commit yet.
		return SourceFiles{}, false, nil
	}
	if tree == known {
		return SourceFiles{}, true, nil
	}

	lines := map[string]int{}
	var linesErr error
	var counting sync.WaitGroup
	counting.Go(func() { linesErr = s.countLines(ctx, tree, lines) })
	files = SourceFiles{Tree: tree}
	numbers := map[string]uint8{}
	_, err = s.readOverviewRecords(ctx, "\x00", func(entry string) {
		file, name, size, ok := sourceTreeEntry(entry)
		if !ok {
			return
		}
		number, seen := numbers[name]
		if !seen {
			number = uint8(len(files.Languages))
			numbers[name] = number
			files.Languages = append(files.Languages, name)
		}
		files.Files = append(files.Files, SourceFile{Path: file, Bytes: size, Language: number, Test: isTestPath(file)})
	}, "ls-tree", "-r", "-l", "-z", tree)
	counting.Wait()
	if err != nil {
		return SourceFiles{}, false, fmt.Errorf("read source files: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return SourceFiles{}, false, err
	}
	// Git grep fails where nothing matches, which without files is no failure.
	if linesErr != nil && len(files.Files) > 0 {
		files.LinesError = linesErr
		return files, false, nil
	}
	for i := range files.Files {
		files.Files[i].Lines = lines[files.Files[i].Path]
	}
	return files, false, nil
}

// countLines counts the lines of the source files of a tree, by path.
func (s *gitSession) countLines(ctx context.Context, tree string, lines map[string]int) error {
	file := ""
	take := func(record string) {
		// "<tree>:path" NUL "count" newline: after the first record each starts
		// with the count of the one before.
		if file != "" {
			count, rest, _ := strings.Cut(record, "\n")
			if n, err := strconv.Atoi(count); err == nil {
				lines[file] = n
			}
			record = rest
		}
		_, file, _ = strings.Cut(record, ":")
	}
	out := &overviewRecords{separator: "\x00", consume: take}
	// -a, as attributes may call a source file binary to keep its diff short.
	args := append([]string{"grep", "-a", "-c", "-z", "--full-name", "--no-color", "--no-recurse-submodules", "-F", "-e", "", tree, "--"},
		sourcePathspecs()...)
	if err := s.streamGitOutput(ctx, "git grep", noLazyFetch, "", out, args...); err != nil {
		return err
	}
	if out.pending.Len() > 0 {
		take(out.pending.String())
	}
	return nil
}

// sourcePathspecs match the files languageOfPath knows, and maybe a few more.
var sourcePathspecs = sync.OnceValue(func() []string {
	var specs []string
	for _, extension := range slices.Sorted(maps.Keys(languageByExtension)) {
		specs = append(specs, ":(top,icase)*"+extension)
	}
	for _, name := range slices.Sorted(maps.Keys(languageByName)) {
		specs = append(specs, ":(top,glob)**/"+name)
	}
	for _, dir := range slices.Sorted(maps.Keys(skippedLanguageDirs)) {
		specs = append(specs, ":(top,exclude,glob)**/"+dir+"/**")
	}
	return specs
})

// sourceTreeEntry reads one line of `git ls-tree -r -l` when it is a file that
// is counted.
func sourceTreeEntry(entry string) (file, language string, size int64, ok bool) {
	meta, file, ok := strings.Cut(entry, "\t")
	if !ok {
		return "", "", 0, false
	}
	_, rest, _ := strings.Cut(meta, " ")
	rest, blob := strings.CutPrefix(rest, "blob ")
	_, sizeText, ok := strings.Cut(rest, " ")
	if !ok || !blob {
		return "", "", 0, false
	}
	size, err := strconv.ParseInt(strings.TrimSpace(sizeText), 10, 64)
	if err != nil || size <= 0 {
		return "", "", 0, false
	}
	language = languageOfPath(file)
	return file, language, size, language != ""
}

var testDirs = map[string]bool{
	"test": true, "tests": true, "__tests__": true, "spec": true, "specs": true, "e2e": true, "androidtest": true,
}

// isTestPath tells the tests by the names the common tools look for.
func isTestPath(file string) bool {
	dir, base := path.Split(file)
	for part := range strings.SplitSeq(strings.ToLower(dir), "/") {
		if testDirs[part] {
			return true
		}
	}
	name := strings.TrimSuffix(base, path.Ext(base))
	lower := strings.ToLower(name)
	for _, end := range []string{"_test", "_tests", "_spec", ".test", ".spec", "-test", "-spec"} {
		if strings.HasSuffix(lower, end) {
			return true
		}
	}
	if strings.HasPrefix(lower, "test_") || lower == "conftest" {
		return true
	}
	// FooTest.java, FooTests.cs: the capital tells it from "latest".
	switch strings.ToLower(path.Ext(base)) {
	case ".java", ".kt", ".cs", ".swift", ".scala", ".groovy", ".php", ".m", ".mm":
		return strings.HasSuffix(name, "Test") || strings.HasSuffix(name, "Tests") || strings.HasSuffix(name, "Spec")
	}
	return false
}
