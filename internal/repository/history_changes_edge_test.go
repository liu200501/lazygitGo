package repository

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// edgeRepo makes a repository and commits one file at a time, the subject
// naming what the commit is for.
func edgeRepo(t *testing.T) (dir string, git func(...string), commit func(name, text, subject string), search func(HistoryChangeQuery) []string) {
	t.Helper()
	dir = t.TempDir()
	git = func(args ...string) { t.Helper(); runGit(t, dir, args...) }
	git("init", "-q", "--initial-branch=main")
	git("config", "user.email", "test@example.com")
	git("config", "user.name", "Test")
	git("config", "core.autocrlf", "false")
	commit = func(name, text, subject string) {
		t.Helper()
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		git("add", "-A")
		git("commit", "-q", "--allow-empty", "-m", subject)
	}
	var session Session
	search = func(query HistoryChangeQuery) []string {
		t.Helper()
		if session == nil {
			session = absorbSession(t, dir)
		}
		var found []string
		cursor := HistoryChangeCursor{}
		for {
			page, err := session.(HistoryChangeSession).SearchHistoryChanges(context.Background(), query, cursor, nil)
			if err != nil {
				t.Fatalf("%q: %v", query.Text, err)
			}
			for _, hit := range page.Hits {
				found = append(found, hit.Commit.Subject)
			}
			if !page.More {
				slices.Sort(found)
				return found
			}
			cursor = page.Next
		}
	}
	return dir, git, commit, search
}

func expectHits(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("%s: got %q, want %q", what, got, want)
	}
}

// The text is matched exactly: spaces, tabs, case and line breaks all count.
func TestHistoryChangeSearchMatchesExactly(t *testing.T) {
	t.Parallel()
	_, _, commit, search := edgeRepo(t)
	commit("a", "value = 1;\n", "one space")
	commit("b", "value  = 1;\n", "two spaces")
	commit("c", "value=1;\n", "no spaces")
	commit("d", "value\t=\t1;\n", "tabs")
	commit("e", "Value = 1;\n", "capital")
	commit("f", "value =\n1;\n", "wrapped")
	commit("g", "value = 1; \n", "trailing space")
	commit("h", "value\u00a0= 1;\n", "no-break space")
	for _, occurrences := range []bool{false, true} {
		find := func(text string) []string { return search(HistoryChangeQuery{Text: text, Occurrences: occurrences}) }
		expectHits(t, "one space", find("value = 1;"), "one space", "trailing space")
		expectHits(t, "two spaces", find("value  = 1;"), "two spaces")
		expectHits(t, "no spaces", find("value=1;"), "no spaces")
		expectHits(t, "tabs", find("value\t=\t1;"), "tabs")
		expectHits(t, "leading space", find(" = 1;"), "one space", "two spaces", "capital", "trailing space")
		expectHits(t, "trailing space", find("1; "), "trailing space")
		expectHits(t, "case", find("Value"), "capital")
	}
	expectHits(t, "wrapped", search(HistoryChangeQuery{Text: "value =\n1;", Occurrences: true}), "wrapped")
}

// Every printable character is matched as itself.
func TestHistoryChangeSearchTakesEveryCharacterLiterally(t *testing.T) {
	t.Parallel()
	_, _, commit, search := edgeRepo(t)
	commit("plain", "xy\n", "plain")
	var marks []rune
	for c := '!'; c <= '~'; c++ {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			marks = append(marks, c)
		}
	}
	for i, c := range marks {
		commit("m"+string(rune('a'+i%26))+string(rune('a'+i/26)), "x"+string(c)+"y\n", "mark "+string(c))
	}
	for _, occurrences := range []bool{false, true} {
		for _, c := range marks {
			expectHits(t, "x"+string(c)+"y", search(HistoryChangeQuery{Text: "x" + string(c) + "y", Occurrences: occurrences}), "mark "+string(c))
			alone := search(HistoryChangeQuery{Text: string(c) + "y", Occurrences: occurrences})
			expectHits(t, string(c)+"y", alone, "mark "+string(c))
		}
		expectHits(t, "a list", search(HistoryChangeQuery{Text: "x[y", Occurrences: occurrences}), "mark [")
	}
}

func TestHistoryChangeSearchReadsUnusualContent(t *testing.T) {
	t.Parallel()
	_, _, commit, search := edgeRepo(t)
	commit("crlf.txt", "first\r\nsecond\r\n", "crlf")
	commit("noeol.txt", "no newline needle", "no final newline")
	commit("uni.txt", "中文内容 🎉 naïve\n", "unicode")
	commit("long.txt", strings.Repeat("x", 3<<20)+"needle-at-the-end\n", "a very long line")
	commit("dir with space/é file.txt", "path needle\n", "odd path")
	commit("-dash", "-S --all\n", "dashes")
	for _, occurrences := range []bool{false, true} {
		find := func(text string) []string { return search(HistoryChangeQuery{Text: text, Occurrences: occurrences}) }
		expectHits(t, "crlf", find("second"), "crlf")
		expectHits(t, "no newline", find("newline needle"), "no final newline")
		expectHits(t, "chinese", find("文内"), "unicode")
		expectHits(t, "emoji", find("🎉"), "unicode")
		expectHits(t, "long", find("needle-at-the-end"), "a very long line")
		expectHits(t, "odd path", find("path needle"), "odd path")
		expectHits(t, "dashes", find("-S --all"), "dashes")
	}
	expectHits(t, "lines of a CRLF file", search(HistoryChangeQuery{Text: "first\nsecond", Occurrences: true}), "crlf")
}

// Changes that only a merge made, or that a merge threw away, are still
// changes someone committed.
func TestHistoryChangeSearchSeesMergesAndDiscardedBranches(t *testing.T) {
	t.Parallel()
	dir, git, commit, search := edgeRepo(t)
	commit("f", "one\ntwo\nthree\n", "start")
	git("checkout", "-q", "-b", "side")
	commit("f", "one\ndiscarded-needle\nthree\n", "thrown away")
	git("checkout", "-q", "main")
	commit("other", "x\n", "unrelated")
	git("merge", "-q", "--no-ff", "-s", "ours", "side", "-m", "merge ours")
	git("checkout", "-q", "-b", "second")
	commit("g", "g\n", "g")
	git("checkout", "-q", "main")
	git("merge", "-q", "--no-ff", "--no-commit", "second")
	writeFile(t, filepath.Join(dir, "f"), "one\ntwo\nmerge-needle\n")
	git("add", "-A")
	git("commit", "-q", "-m", "evil merge")
	for _, occurrences := range []bool{false, true} {
		for _, path := range []string{"", "f"} {
			what := "path " + path
			expectHits(t, "discarded, "+what, search(HistoryChangeQuery{Text: "discarded-needle", Path: path, Occurrences: occurrences}), "thrown away", "merge ours")
			expectHits(t, "merge, "+what, search(HistoryChangeQuery{Text: "merge-needle", Path: path, Occurrences: occurrences}), "evil merge")
		}
	}
}

// Ignoring whitespace matches however the code is spaced or wrapped, without
// running two words together.
func TestHistoryChangeSearchIgnoringWhitespace(t *testing.T) {
	t.Parallel()
	_, _, commit, search := edgeRepo(t)
	commit("a", "value = 1;\n", "one space")
	commit("b", "value  =  1 ;\n", "spread")
	commit("c", "value=1;\n", "none")
	commit("d", "value\t=\r\n\t1;\n", "wrapped")
	commit("e", "Value = 1;\n", "capital")
	commit("f", "int x;\n", "two words")
	commit("g", "intx;\n", "one word")
	commit("h", "va lue = 1;\n", "split word")
	for _, occurrences := range []bool{false, true} {
		find := func(text string) []string {
			return search(HistoryChangeQuery{Text: text, Occurrences: occurrences, IgnoreSpace: true})
		}
		for _, typed := range []string{"value=1;", "value = 1 ;", "  value   =1;", "value =\n1;"} {
			expectHits(t, typed, find(typed), "one space", "spread", "none", "wrapped")
		}
		expectHits(t, "two words", find("int  x"), "two words")
		expectHits(t, "one word", find("intx"), "one word")
	}
	// Spacing the code anew changes its lines but not how often the text is in
	// it.
	// Text typed over two lines is still found on one line that was edited.
	commit("j", "value = 2;\n", "other value")
	commit("j", "value = 2; // why\n", "comment added")
	expectHits(t, "wrapped text, one line", search(HistoryChangeQuery{Text: "value =\n2;", IgnoreSpace: true, Path: "j"}), "other value", "comment added")
	commit("a", "value=1;\n", "reformatted")
	expectHits(t, "lines", search(HistoryChangeQuery{Text: "value=1", IgnoreSpace: true, Path: "a"}), "one space", "reformatted")
	expectHits(t, "count", search(HistoryChangeQuery{Text: "value=1", IgnoreSpace: true, Occurrences: true, Path: "a"}), "one space")
}

// A pasted block of many lines is searched for as it is, or refused in words
// when Git cannot take it.
func TestHistoryChangeSearchTakesLongBlocks(t *testing.T) {
	t.Parallel()
	_, _, commit, search := edgeRepo(t)
	block := func(n int) string {
		var lines []string
		for i := range n {
			lines = append(lines, "\tif (v["+strconv.Itoa(i)+"] != NULL) { call(x, v); }")
		}
		return strings.Join(lines, "\n")
	}
	commit("unix", block(100)+"\n", "unix block")
	commit("dos", strings.ReplaceAll(block(100), "\n", "\r\n")+"\r\n", "dos block")
	for _, query := range []HistoryChangeQuery{
		{Text: block(100), Occurrences: true}, {Text: block(100), IgnoreSpace: true, Occurrences: true}, {Text: block(100), IgnoreSpace: true},
	} {
		expectHits(t, "100 lines", search(query), "unix block", "dos block")
	}
	// Windows takes a much shorter command line.
	long := 1200
	if runtime.GOOS == "windows" {
		long = 500
	}
	commit("big", block(long)+"\n", "big")
	expectHits(t, "a long block exactly", search(HistoryChangeQuery{Text: block(long), Occurrences: true}), "big")
}

func TestHistoryChangeSearchRefusesTooMuchText(t *testing.T) {
	t.Parallel()
	_, _, commit, _ := edgeRepo(t)
	commit("a", "a\n", "a")
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	session := absorbSession(t, dir).(HistoryChangeSession)
	runGit(t, dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "x")
	for _, query := range []HistoryChangeQuery{
		{Text: strings.Repeat("x;", 5000), IgnoreSpace: true}, {Text: strings.Repeat("x", 200000)},
	} {
		if _, err := session.SearchHistoryChanges(context.Background(), query, HistoryChangeCursor{}, nil); !errors.Is(err, ErrSearchTextTooLong) {
			t.Errorf("%d bytes: %v", len(query.Text), err)
		}
	}
}
