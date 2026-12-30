package app

import (
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
)

func TestWithCommitType(t *testing.T) {
	cases := []struct{ in, typ, word, want string }{
		{"", "feat", "feat", "feat: "},
		{"add chips", "fix", "fix", "fix: add chips"},
		{"fix: add chips", "feat", "feat", "feat: add chips"},
		{"fix(ui)!: add chips", "feat", "feat", "feat(ui)!: add chips"},
		{"feat: add chips", "feat", "feat", "add chips"},
		{"wip: add chips", "feat", "feat", "feat: wip: add chips"},
		{"add chips", "ci", "ci", "ci: add chips"},
		{"ci: add chips", "revert", "revert", "revert: add chips"},
		{"fix(ui)!: add chips", "fix", "修复", "add chips"},
		{"feat(ui)!: add chips", "fix", "修复", "修复(ui)!: add chips"},
		{"修复: 保留输出", "feat", "功能", "功能: 保留输出"},
		{"修复：保留输出", "fix", "fix", "保留输出"},
		{"[fix] x", "feat", "feat", "feat: x"},
		{"✨ FIX : x", "feat", "feat", "✨ feat: x"},
		{"Merge branch 'a'", "feat", "feat", "feat: Merge branch 'a'"},
		{"说明: 保留输出", "fix", "修复", "修复: 说明: 保留输出"},
	}
	for _, tc := range cases {
		if got := withCommitType(tc.in, tc.typ, tc.word); got != tc.want {
			t.Errorf("withCommitType(%q, %q) = %q, want %q", tc.in, tc.typ, got, tc.want)
		}
	}
}

func TestSummaryCommitType(t *testing.T) {
	if got := summaryCommitType("refactor(core): split"); got != "refactor" {
		t.Errorf("got %q", got)
	}
	if got := summaryCommitType("wip: x"); got != "" {
		t.Errorf("unknown type should not count, got %q", got)
	}
}

func TestSummaryLengthCountsCharacters(t *testing.T) {
	if got := summaryLength("  修复提交  "); got != 4 {
		t.Errorf("got %d, want 4", got)
	}
}

func TestCommitPatternSoftCheck(t *testing.T) {
	a := &app{pathUserData: t.TempDir()}
	a.commitSummary = "wip stuff"
	if a.summaryMissesPattern() {
		t.Fatal("no pattern applied: nothing to miss")
	}
	a.path = "/repo"
	a.setCommitPattern(conventionalCommitPattern)
	if !a.summaryMissesPattern() {
		t.Fatal("a plain summary should miss the Conventional Commits pattern")
	}
	a.commitSummary = "feat(ui)!: add chips"
	if a.summaryMissesPattern() {
		t.Fatal("a conventional summary should match")
	}
	a.commitSummary = "修复(终端): 保留输出"
	if a.summaryMissesPattern() {
		t.Fatal("a type in Chinese should match")
	}
	a.setCommitPattern(asciiCommitPattern)
	if a.summaryMissesPattern() {
		t.Fatal("a repository that took the older pattern should match it too")
	}
	a.commitSummary = ""
	if a.summaryMissesPattern() {
		t.Fatal("an empty summary is not warned about")
	}
	a.setCommitPattern("([")
	a.commitSummary = "x"
	if a.summaryMissesPattern() {
		t.Fatal("a pattern that does not compile counts as none")
	}
}

func TestCommitPatternIsPerRepository(t *testing.T) {
	a := &app{pathUserData: t.TempDir()}
	a.path = "/repo/one"
	a.setCommitPattern(`^feat:`)
	a.path = "/repo/two"
	if got := a.commitPattern(); got != "" {
		t.Fatalf("another repository should have no pattern, got %q", got)
	}
	a.path = "/repo/one"
	if got := a.commitPattern(); got != `^feat:` {
		t.Fatalf("got %q", got)
	}
	a.setCommitPattern("")
	if got := a.commitPattern(); got != "" {
		t.Fatalf("turning off should clear it, got %q", got)
	}
}

// Every language has a word for every type, and no word stands for two.
func TestCommitTypeWords(t *testing.T) {
	for _, choice := range i18n.Choices[1:] {
		words := commitTypeWords[choice.Code]
		for _, kind := range commitTypes {
			word := words[kind.Name]
			if word == "" || summaryCommitType(word+": x") != kind.Name {
				t.Errorf("%s: %q for %s is read as %q", choice.Code, word, kind.Name, summaryCommitType(word+": x"))
			}
			if tag, _, rest, ok := splitTaggedSubject(word + "(a)!: x"); !ok || tag.word != word || rest != "a: x" {
				t.Errorf("%s: no tag for %q", choice.Code, word)
			}
		}
	}
}

func TestRewordCommitType(t *testing.T) {
	say := func(name string) string { return commitTypeWords["zh-Hans"][name] }
	for in, want := range map[string]string{
		"fix(ui)!: x": "修复(ui)!: x", "FIX: x": "修复: x", "corrección: x": "修复: x",
		"hotfix: x": "hotfix: x", "release: 1": "release: 1", "x": "x", "Merge branch 'a'": "Merge branch 'a'", "": "",
	} {
		if got := rewordCommitType(in, say); got != want {
			t.Errorf("%q becomes %q, want %q", in, got, want)
		}
	}
}

// A menu's "More" is a word of its own, apart from the end of a scale.
func TestMoreIsNotTheEndOfAScale(t *testing.T) {
	language := currentLanguage
	t.Cleanup(func() { currentLanguage = language })
	for code, want := range map[string][2]string{"en": {"More", "More"}, "zh-Hans": {"更多", "多"}, "zh-Hant": {"更多", "多"}, "ja": {"その他", "多"}} {
		currentLanguage = code
		if got := [2]string{tr("More"), scaleMoreLabel()}; got != want {
			t.Errorf("%s: %q, want %q", code, got, want)
		}
	}
}
