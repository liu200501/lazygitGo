package app

import "testing"

func TestWithCommitType(t *testing.T) {
	cases := []struct{ in, typ, want string }{
		{"", "feat", "feat: "},
		{"add chips", "fix", "fix: add chips"},
		{"fix: add chips", "feat", "feat: add chips"},
		{"fix(ui)!: add chips", "feat", "feat(ui)!: add chips"},
		{"feat: add chips", "feat", "add chips"},
		{"wip: add chips", "feat", "feat: wip: add chips"},
		{"add chips", "ci", "ci: add chips"},
		{"ci: add chips", "revert", "revert: add chips"},
	}
	for _, tc := range cases {
		if got := withCommitType(tc.in, tc.typ); got != tc.want {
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
