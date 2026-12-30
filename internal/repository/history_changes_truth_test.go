package repository

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// changedBlob is one file a commit changed: its two blobs, "" where it has none.
type changedBlob struct{ old, new, path string }

// searchTruth says which commits a search must find, from the blobs alone and
// without any of the search's own commands.
type searchTruth struct {
	t     *testing.T
	dir   string
	blobs map[string]string
	patch map[string]string
	// renamed remembers the names of a path.
	renamed map[string][]string
}

func (s *searchTruth) git(args ...string) string { return absorbRawGit(s.t, s.dir, "", args...) }

// changes are what commit changed: against its parent, or for a merge against
// what merging its parents gives by itself.
func (s *searchTruth) changes(commit string, parents []string, path string) []changedBlob {
	args := []string{"diff-tree", "-r", "-z", "--no-commit-id", "--no-abbrev", "-M50%"}
	switch len(parents) {
	case 0:
		args = append(args, "--root", commit)
	case 1:
		args = append(args, parents[0], commit)
	default:
		// merge-tree exits with an error on a conflict and still gives the tree.
		out, _ := exec.Command("git", "-C", s.dir, "merge-tree", "--write-tree", "--no-messages", "--allow-unrelated-histories", parents[0], parents[1]).Output()
		tree, _, _ := strings.Cut(string(out), "\n")
		args = append(args, tree, commit+"^{tree}")
	}
	// A path limits what Git compares, so a rename into or out of it is an
	// addition or a deletion there.
	if path != "" {
		args = append(append(args, "--"), s.names(path)...)
	}
	var changes []changedBlob
	fields := strings.Split(s.git(args...), "\x00")
	for i := 0; i+1 < len(fields); i++ {
		header := strings.Fields(fields[i])
		if len(header) != 5 || !strings.HasPrefix(header[0], ":") {
			continue
		}
		change := changedBlob{old: header[2], new: header[3], path: fields[i+1]}
		i++
		if header[4][0] == 'R' || header[4][0] == 'C' {
			change.path = fields[i+1]
			i++
		}
		if strings.Trim(change.old, "0") == "" {
			change.old = ""
		}
		if strings.Trim(change.new, "0") == "" {
			change.new = ""
		}
		changes = append(changes, change)
	}
	return changes
}

// names are path and what it was called before, from every rename of the
// history.
func (s *searchTruth) names(path string) []string {
	if found, ok := s.renamed[path]; ok {
		return found
	}
	fields := strings.Split(s.git("log", "--all", "-M50%", "-l0", "--diff-filter=R", "--diff-merges=separate", "--name-status", "-z", "--format="), "\x00")
	names := []string{path}
	under := func(name string) bool {
		return slices.ContainsFunc(names, func(n string) bool { return name == n || strings.HasPrefix(name, n+"/") })
	}
	for grew := true; grew; {
		grew = false
		for i := 0; i+2 < len(fields); i++ {
			if !strings.HasPrefix(strings.TrimLeft(fields[i], "\n"), "R") {
				continue
			}
			before, after := fields[i+1], fields[i+2]
			i += 2
			if under(after) && !under(before) {
				names, grew = append(names, before), true
			}
		}
	}
	if s.renamed == nil {
		s.renamed = map[string][]string{}
	}
	s.renamed[path] = names
	return names
}

func (s *searchTruth) blob(id string) string {
	if id == "" {
		return ""
	}
	if _, ok := s.blobs[id]; !ok {
		s.blobs[id] = s.git("cat-file", "blob", id)
	}
	return s.blobs[id]
}

// changedLines are the lines a change removes and adds.
func (s *searchTruth) changedLines(change changedBlob) []string {
	if change.old == change.new {
		return nil
	}
	old, new := change.old, change.new
	if old == "" {
		old = strings.TrimSpace(absorbRawGit(s.t, s.dir, "", "hash-object", "-w", "--stdin"))
	}
	if new == "" {
		new = strings.TrimSpace(absorbRawGit(s.t, s.dir, "", "hash-object", "-w", "--stdin"))
	}
	if _, ok := s.patch[old+new]; !ok {
		s.patch[old+new] = s.git("diff", "--no-ext-diff", "--no-color", "-U0", old, new)
	}
	var lines []string
	inHunk := false
	for line := range strings.SplitSeq(s.patch[old+new], "\n") {
		if strings.HasPrefix(line, "@@") {
			inHunk = true
		} else if inHunk && (strings.HasPrefix(line, "+") || strings.HasPrefix(line, "-")) {
			lines = append(lines, line[1:])
		}
	}
	return lines
}

// spacelessTruth is the matching "ignore whitespace" promises, written apart
// from the search's own pattern: words and marks, blanks between them free,
// two words staying two.
func spacelessTruth(text string) *regexp.Regexp {
	tokens := regexp.MustCompile(`[\p{L}\p{N}_]+|[^\s\p{L}\p{N}_]`).FindAllString(text, -1)
	word := regexp.MustCompile(`^[\p{L}\p{N}_]`)
	var pattern strings.Builder
	for i, token := range tokens {
		if i > 0 {
			if word.MatchString(tokens[i-1]) && word.MatchString(token) {
				pattern.WriteString(`\s+`)
			} else {
				pattern.WriteString(`\s*`)
			}
		}
		pattern.WriteString(regexp.QuoteMeta(token))
	}
	compiled := regexp.MustCompile(pattern.String())
	compiled.Longest()
	return compiled
}

func (s *searchTruth) matches(change changedBlob, query HistoryChangeQuery) bool {
	if query.IgnoreSpace {
		pattern := spacelessTruth(query.Text)
		count := func(text string) int { return len(pattern.FindAllStringIndex(text, -1)) }
		if count(s.blob(change.old)) != count(s.blob(change.new)) {
			return true
		}
		return !query.Occurrences && slices.ContainsFunc(s.changedLines(change), pattern.MatchString)
	}
	if query.Occurrences {
		count := func(text string) int {
			return strings.Count(strings.ReplaceAll(text, "\r\n", "\n"), query.Text)
		}
		return count(s.blob(change.old)) != count(s.blob(change.new))
	}
	return slices.ContainsFunc(s.changedLines(change), func(line string) bool {
		return strings.Contains(line, query.Text)
	})
}

// Random histories with branches, merges, merges edited by hand, renames and
// both kinds of line ending: the search finds exactly the commits, and files,
// that hold the change.
func TestHistoryChangeSearchAgainstTruthOnRandomHistories(t *testing.T) {
	t.Parallel()
	seeds := 3
	if n, err := strconv.Atoi(os.Getenv("LAZYGITGO_SEARCH_SEEDS")); err == nil {
		seeds = n
	}
	words := []string{"alpha", "beta", "a = 1", "a  = 1", "a=1", "a =", "foo bar", "foobar", "f( x )", "x.y", "f(x)", "[0]", "中文", "}", "Alpha", "\ttab"}
	queries, found, merges := 0, 0, 0
	for seed := range seeds {
		r := rand.New(rand.NewPCG(uint64(seed), 11))
		dir := t.TempDir()
		git := func(args ...string) string { t.Helper(); return absorbRawGit(t, dir, "", args...) }
		git("init", "-q", "--initial-branch=main")
		git("config", "user.name", "Test")
		git("config", "user.email", "test@example.com")
		git("config", "core.autocrlf", "false")
		names := []string{"a.txt", "d/b.txt", "d/c c.txt", "crlf.txt"}
		line := func() string {
			parts := []string{words[r.IntN(len(words))]}
			if r.IntN(2) == 0 {
				parts = append(parts, words[r.IntN(len(words))])
			}
			return strings.Join(parts, " ")
		}
		read := func(name string) []string {
			data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
			if err != nil {
				return nil
			}
			return strings.Split(strings.TrimSuffix(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n"), "\n")
		}
		write := func(name string, lines []string) {
			t.Helper()
			end := "\n"
			if name == "crlf.txt" {
				end = "\r\n"
			}
			full := filepath.Join(dir, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(strings.Join(lines, end)+end), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		edit := func() {
			name := names[r.IntN(len(names))]
			lines := read(name)
			at := r.IntN(len(lines) + 1)
			removed := min(r.IntN(3), len(lines)-at)
			var added []string
			for range r.IntN(3) {
				added = append(added, line())
			}
			write(name, slices.Replace(lines, at, at+removed, added...))
		}
		commit := func(message string) {
			git("add", "-A")
			git("commit", "-q", "--allow-empty", "-m", message)
		}
		for _, name := range names {
			write(name, []string{line(), line(), line(), line(), line(), line()})
		}
		commit("base")
		for c := range 30 {
			switch r.IntN(8) {
			case 0:
				git("checkout", "-q", "-B", fmt.Sprintf("side%d", r.IntN(3)))
				edit()
				commit(fmt.Sprintf("side %d", c))
				git("checkout", "-q", "main")
			case 1, 2:
				side := fmt.Sprintf("side%d", r.IntN(3))
				if exec.Command("git", "-C", dir, "rev-parse", "-q", "--verify", side).Run() != nil {
					edit()
					commit(fmt.Sprintf("main %d", c))
					continue
				}
				args := []string{"-C", dir, "merge", "-q", "--no-ff", "--no-commit", side}
				if r.IntN(4) == 0 {
					args = append(args, "-s", "ours")
				}
				_ = exec.Command("git", args...).Run()
				// Resolve whatever conflicts, and now and then edit by hand.
				for _, name := range names {
					lines := read(name)
					if slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, "<<<<<<<") }) {
						lines = slices.DeleteFunc(lines, func(l string) bool {
							return strings.HasPrefix(l, "<<<<<<<") || strings.HasPrefix(l, "=======") || strings.HasPrefix(l, ">>>>>>>")
						})
						write(name, lines)
					}
				}
				if r.IntN(3) == 0 {
					edit()
				}
				commit(fmt.Sprintf("merge %d", c))
			case 3:
				from := names[r.IntN(2)]
				to := from + ".moved"
				if os.Rename(filepath.Join(dir, from), filepath.Join(dir, to)) == nil {
					commit(fmt.Sprintf("rename %d", c))
					_ = os.Rename(filepath.Join(dir, to), filepath.Join(dir, from))
					commit(fmt.Sprintf("rename back %d", c))
				}
			default:
				edit()
				commit(fmt.Sprintf("main %d", c))
			}
		}

		truth := &searchTruth{t: t, dir: dir, blobs: map[string]string{}, patch: map[string]string{}}
		type listed struct {
			hash    string
			parents []string
		}
		var history []listed
		for line := range strings.Lines(git("log", "--format=%H %P", "HEAD")) {
			fields := strings.Fields(line)
			if len(fields) > 2 {
				merges++
			}
			history = append(history, listed{fields[0], fields[1:]})
		}
		session := absorbSession(t, dir).(HistoryChangeSession)
		for range 40 {
			text := words[r.IntN(len(words))]
			switch r.IntN(4) {
			case 0:
				text += " " + words[r.IntN(len(words))]
			case 1:
				if runes := []rune(text); len(runes) > 1 {
					text = string(runes[1:])
				}
			}
			query := HistoryChangeQuery{Text: text, Occurrences: r.IntN(2) == 0}
			if query.Occurrences && r.IntN(4) == 0 {
				query.Text = text + "\n" + words[r.IntN(len(words))]
			}
			if r.IntN(3) == 0 {
				query.IgnoreSpace = true
				if !query.Occurrences && r.IntN(3) == 0 {
					query.Text = text + "\n" + words[r.IntN(len(words))]
				}
			}
			if r.IntN(3) == 0 {
				query.Path = []string{"a.txt", "d", "d/c c.txt", "crlf.txt"}[r.IntN(4)]
			}
			want := map[string][]string{}
			for _, commit := range history {
				for _, change := range truth.changes(commit.hash, commit.parents, query.Path) {
					if truth.matches(change, query) {
						want[commit.hash] = append(want[commit.hash], change.path)
					}
				}
			}
			got := map[string][]string{}
			cursor := HistoryChangeCursor{}
			for {
				page, err := session.SearchHistoryChanges(context.Background(), query, cursor, nil)
				if err != nil {
					t.Fatalf("seed %d %+v: %v", seed, query, err)
				}
				for _, hit := range page.Hits {
					if _, again := got[hit.Commit.Hash]; again {
						t.Fatalf("seed %d %+v: %s twice", seed, query, hit.Commit.Subject)
					}
					got[hit.Commit.Hash] = hit.Files
				}
				if !page.More {
					break
				}
				cursor = page.Next
			}
			queries++
			found += len(want)
			for _, commit := range history {
				expected, actual := slices.Clone(want[commit.hash]), slices.Clone(got[commit.hash])
				slices.Sort(expected)
				slices.Sort(actual)
				if !slices.Equal(slices.Compact(expected), actual) {
					t.Errorf("seed %d %+v\n%s: want %q, got %q", seed, query,
						git("log", "-1", "--format=%h %s (%p)", commit.hash), expected, actual)
				}
			}
			if t.Failed() {
				return
			}
		}
	}
	t.Logf("%d searches, %d commits expected in all, %d merges in the histories", queries, found, merges)
}
