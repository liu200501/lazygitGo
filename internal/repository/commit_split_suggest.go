package repository

import (
	"cmp"
	"math"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// splitCommit is a commit of the history the suggestion learns from.
type splitCommit struct {
	subject string
	paths   []string
}

func parseSplitHistory(log string) []splitCommit {
	var commits []splitCommit
	for record := range strings.SplitSeq(log, "\x01") {
		subject, rest, ok := strings.Cut(record, "\x02")
		if !ok {
			continue
		}
		commit := splitCommit{subject: subject}
		for name := range strings.SplitSeq(rest, "\x00") {
			if name = strings.Trim(name, "\n"); name != "" {
				commit.paths = append(commit.paths, name)
			}
		}
		commits = append(commits, commit)
	}
	return commits
}

const (
	// splitJoin is how alike two groups must be, on average, to become one.
	splitJoin = 0.35
	// splitCompareFiles is how many files are compared with each other; more
	// are grouped by their folder alone.
	splitCompareFiles = 300
	// splitWideCommit is the size from which an old commit says nothing about
	// which of its files belong together.
	splitWideCommit = 40
)

type splitKind int

const (
	splitDependencies splitKind = iota
	splitPipeline
	splitCode
	splitDocs
)

var splitManifests = map[string]bool{
	"go.mod": true, "go.sum": true, "go.work": true, "go.work.sum": true,
	"package.json": true, "package-lock.json": true, "yarn.lock": true, "pnpm-lock.yaml": true, "bun.lock": true, "bun.lockb": true,
	"cargo.toml": true, "cargo.lock": true, "gemfile": true, "gemfile.lock": true, "composer.json": true, "composer.lock": true,
	"pyproject.toml": true, "poetry.lock": true, "uv.lock": true, "requirements.txt": true, "pipfile": true, "pipfile.lock": true,
	"pom.xml": true, "build.gradle": true, "build.gradle.kts": true, "gradle.lockfile": true,
}

func splitKindOf(name string) splitKind {
	lower := strings.ToLower(name)
	base := path.Base(lower)
	switch {
	case splitManifests[base]:
		return splitDependencies
	case strings.HasPrefix(lower, ".github/workflows/"), strings.HasPrefix(lower, ".circleci/"),
		base == ".gitlab-ci.yml", base == "jenkinsfile", base == "azure-pipelines.yml":
		return splitPipeline
	}
	switch path.Ext(base) {
	case ".md", ".mdx", ".rst", ".adoc":
		return splitDocs
	}
	if strings.HasPrefix(lower, "docs/") || strings.HasPrefix(lower, "doc/") {
		return splitDocs
	}
	return splitCode
}

// splitCommonWords are parts of file names that say what kind of file it is,
// not what it is about.
var splitCommonWords = map[string]bool{
	"test": true, "tests": true, "spec": true, "view": true, "index": true, "main": true, "mod": true, "init": true,
	"util": true, "utils": true, "helper": true, "helpers": true, "types": true, "type": true, "style": true, "styles": true,
	"common": true, "base": true, "impl": true, "module": true, "the": true, "of": true,
}

// splitWords are the words of a file's name, without what its extension and
// words such as "test" add.
func splitWords(name string) []string {
	base := path.Base(name)
	if dot := strings.IndexByte(base[min(1, len(base)):], '.'); dot >= 0 {
		// Button.test.tsx and Button.module.css are about Button.
		base = base[:dot+1]
	}
	var words []string
	var word []rune
	flush := func() {
		if text := strings.ToLower(string(word)); len(word) > 1 && !splitCommonWords[text] && !slices.Contains(words, text) {
			words = append(words, text)
		}
		word = word[:0]
	}
	runes := []rune(base)
	for i, r := range runes {
		if !unicode.IsLetter(r) {
			flush()
			continue
		}
		if unicode.IsUpper(r) && i > 0 && (unicode.IsLower(runes[i-1]) || i+1 < len(runes) && unicode.IsLower(runes[i+1])) {
			flush()
		}
		word = append(word, r)
	}
	flush()
	return words
}

func splitIsTest(name string) bool {
	lower := strings.ToLower(name)
	base := path.Base(lower)
	stem := strings.TrimSuffix(base, path.Ext(base))
	return strings.HasSuffix(stem, "_test") || strings.HasPrefix(stem, "test_") || strings.HasSuffix(stem, ".test") ||
		strings.HasSuffix(stem, ".spec") || strings.HasSuffix(stem, "_spec") || strings.Contains(path.Base(name), "Test.") ||
		strings.Contains("/"+lower, "/__tests__/")
}

// suggestCommitParts divides files into groups that look like one change each,
// and names every group.
func suggestCommitParts(files []SplitFile, history []splitCommit) []CommitPart {
	groups := splitGroups(files, history)
	style := splitSubjectStyle(history)
	parts := make([]CommitPart, 0, len(groups))
	for _, group := range groups {
		parts = append(parts, CommitPart{Files: group, Summary: splitSummary(files, group, style)})
	}
	return parts
}

func splitGroups(files []SplitFile, history []splitCommit) [][]int {
	kinds := make([]splitKind, len(files))
	for i, file := range files {
		kinds[i] = splitKindOf(file.Path)
	}
	groups := make([][]int, len(files))
	for i := range files {
		groups[i] = []int{i}
	}
	if len(files) <= splitCompareFiles {
		groups = joinAlike(groups, splitLikeness(files, kinds, history))
	}
	// What is left alone goes with the others left alone in its folder, and
	// documents and dependencies with their own kind.
	type place struct {
		kind splitKind
		dir  string
	}
	home := map[place]int{}
	var result [][]int
	for _, group := range groups {
		if len(group) > 1 {
			result = append(result, group)
			continue
		}
		at := place{kind: kinds[group[0]]}
		if at.kind == splitCode {
			at.dir = path.Dir(files[group[0]].Path)
		}
		if n, ok := home[at]; ok {
			result[n] = append(result[n], group[0])
			continue
		}
		home[at] = len(result)
		result = append(result, group)
	}
	rank := func(group []int) splitKind {
		lowest := splitDocs
		for _, i := range group {
			// Code that brings a dependency along is still about the code.
			if kinds[i] == splitCode {
				return splitCode
			}
			lowest = min(lowest, kinds[i])
		}
		return lowest
	}
	for _, group := range result {
		slices.Sort(group)
	}
	slices.SortStableFunc(result, func(a, b []int) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(a[0], b[0]))
	})
	return result
}

// splitLikeness is how much each pair of files looks like one change, from 0
// to 1: by the words of their names, by how often they were committed together
// and, a little, by sharing a folder.
func splitLikeness(files []SplitFile, kinds []splitKind, history []splitCommit) [][]float64 {
	at := map[string]int{}
	words := make([][]string, len(files))
	for i, file := range files {
		at[file.Path] = i
		if file.PreviousPath != "" {
			at[file.PreviousPath] = i
		}
		words[i] = splitWords(file.Path)
	}
	alone := make([]int, len(files))
	together := map[[2]int]int{}
	for _, commit := range history {
		if len(commit.paths) > splitWideCommit {
			continue
		}
		var touched []int
		for _, name := range commit.paths {
			if i, ok := at[name]; ok && !slices.Contains(touched, i) {
				touched = append(touched, i)
			}
		}
		slices.Sort(touched)
		for n, i := range touched {
			alone[i]++
			for _, j := range touched[n+1:] {
				together[[2]int{i, j}]++
			}
		}
	}
	alike := make([][]float64, len(files))
	for i := range alike {
		alike[i] = make([]float64, len(files))
	}
	for i := range files {
		for j := i + 1; j < len(files); j++ {
			score := 0.0
			if kinds[i] == kinds[j] {
				score = splitNameLikeness(files[i].Path, files[j].Path, words[i], words[j])
				if kinds[i] == splitDependencies && path.Dir(files[i].Path) == path.Dir(files[j].Path) {
					score = 1
				}
			}
			// Once together is chance; a file that every commit touches is
			// not close to any of them.
			if n := together[[2]int{i, j}]; n > 1 {
				score += 0.6 * float64(n) / math.Sqrt(float64(alone[i]*alone[j]))
			}
			alike[i][j] = min(score, 1)
			alike[j][i] = alike[i][j]
		}
	}
	return alike
}

func splitNameLikeness(a, b string, wordsA, wordsB []string) float64 {
	sameDir := path.Dir(a) == path.Dir(b)
	if sameDir && len(wordsA) > 0 && slices.Equal(wordsA, wordsB) {
		return 1 // a test and its code, a header and its source
	}
	score := 0.0
	if sameDir {
		score = 0.15
	}
	shared := 0
	for _, word := range wordsA {
		if slices.Contains(wordsB, word) {
			shared++
		}
	}
	if shared == 0 {
		return score
	}
	overlap := float64(shared) / float64(min(len(wordsA), len(wordsB)))
	if shared == 1 {
		overlap *= 0.75
	}
	return score + 0.5*overlap
}

// joinAlike joins the two most alike groups until none are alike enough. Two
// groups are as alike as their files are on average, so that one file between
// two changes does not pull them together.
func joinAlike(groups [][]int, alike [][]float64) [][]int {
	live := make([]bool, len(groups))
	sum := make([][]float64, len(groups))
	for i := range groups {
		live[i], sum[i] = true, slices.Clone(alike[i])
	}
	for {
		best, from, to := splitJoin, -1, -1
		for i := range groups {
			if !live[i] {
				continue
			}
			for j := i + 1; j < len(groups); j++ {
				if !live[j] {
					continue
				}
				if mean := sum[i][j] / float64(len(groups[i])*len(groups[j])); mean >= best && (to < 0 || mean > best) {
					best, to, from = mean, i, j
				}
			}
		}
		if to < 0 {
			break
		}
		groups[to] = append(groups[to], groups[from]...)
		live[from] = false
		for k := range groups {
			sum[to][k] += sum[from][k]
			sum[k][to] = sum[to][k]
		}
	}
	var result [][]int
	for i, group := range groups {
		if live[i] {
			result = append(result, group)
		}
	}
	return result
}

var splitTypedSubject = regexp.MustCompile(`^[a-z]+(\([^()]+\))?!?: \S`)

type splitStyle struct{ typed, lower bool }

// splitSubjectStyle is how the history writes its subjects.
func splitSubjectStyle(history []splitCommit) splitStyle {
	recent := history[:min(len(history), 50)]
	typed, lower := 0, 0
	for _, commit := range recent {
		if splitTypedSubject.MatchString(commit.subject) {
			typed++
		} else if first := []rune(commit.subject); len(first) > 0 && unicode.IsLower(first[0]) {
			lower++
		}
	}
	plain := len(recent) - typed
	return splitStyle{typed: typed*2 > len(recent), lower: lower*2 > plain && plain > 0}
}

// splitSummary is a first line to start from: what happened to the files, and
// what they are about. It does not know why.
func splitSummary(files []SplitFile, group []int, style splitStyle) string {
	count := map[string]int{}
	tests, kinds := 0, map[splitKind]int{}
	code, addedCode := 0, 0
	for _, i := range group {
		file := files[i]
		count[file.Status]++
		kinds[splitKindOf(file.Path)]++
		switch {
		case splitIsTest(file.Path):
			tests++
		case splitKindOf(file.Path) == splitCode:
			code++
			if file.Status == "A" {
				addedCode++
			}
		}
	}
	verb := "Update"
	switch len(group) {
	case count["A"]:
		verb = "Add"
	case count["D"]:
		verb = "Remove"
	case count["R"]:
		verb = "Rename"
	}
	if code > 0 && addedCode == code {
		verb = "Add"
	}
	topic := splitTopic(files, group)
	kind := ""
	switch len(group) {
	case kinds[splitDependencies]:
		kind, verb, topic = "build", "Update", "dependencies"
	case kinds[splitDocs]:
		kind = "docs"
	case kinds[splitPipeline]:
		kind = "ci"
	case tests:
		kind = "test"
		topic += " tests"
	default:
		if code > 0 && addedCode == code {
			kind = "feat"
		}
	}
	if style.typed && kind != "" {
		return kind + ": " + strings.ToLower(verb) + " " + topic
	}
	if style.lower || style.typed {
		verb = strings.ToLower(verb)
	}
	return verb + " " + topic
}

// splitTopic is what most files of a group share in their names, else their
// folder.
func splitTopic(files []SplitFile, group []int) string {
	if len(group) == 1 {
		return path.Base(files[group[0]].Path)
	}
	seen := map[string]int{}
	var order []string
	for _, i := range group {
		for _, word := range splitWords(files[i].Path) {
			if seen[word]++; seen[word] == 1 {
				order = append(order, word)
			}
		}
	}
	var shared []string
	for _, word := range order {
		if seen[word]*3 >= len(group)*2 && len(shared) < 4 {
			shared = append(shared, word)
		}
	}
	if len(shared) > 0 {
		return strings.Join(shared, " ")
	}
	dir := path.Dir(files[group[0]].Path)
	for _, i := range group[1:] {
		for dir != "." && !strings.HasPrefix(files[i].Path, dir+"/") {
			dir = path.Dir(dir)
		}
	}
	if dir == "." {
		return "files"
	}
	return path.Base(dir)
}
