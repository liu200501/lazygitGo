package app

import (
	"os"
	"slices"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

func TestSplitTaggedSubject(t *testing.T) {
	for _, test := range []struct {
		subject, word, rest string
		breaking            bool
	}{
		{"feat: add tags", "feat", "add tags", false},
		{"Fix: keep output", "Fix", "keep output", false},
		{"fix(terminal): keep output", "fix", "terminal: keep output", false},
		{"refactor(api)!: drop v1", "refactor", "api: drop v1", true},
		{"hotfix: x", "hotfix", "x", false},
		{"fix:修复崩溃", "fix", "修复崩溃", false},
		{"feat：新增标签", "feat", "新增标签", false},
		{"Merge branch 'main' into work", "Merge", "branch 'main' into work", false},
		{"Merge remote-tracking branch 'origin/main'", "Merge", "remote-tracking branch 'origin/main'", false},
		{"Merge pull request #12 from octo/fix", "Merge", "pull request #12 from octo/fix", false},
		{"Merged in fix/ssh (pull request #3)", "Merged", "in fix/ssh (pull request #3)", false},
		{"Merged PR 12: fix: keep output", "Merged", "PR 12: fix: keep output", false},
		{"merge: take main", "merge", "take main", false},
		{"修复（终端）：保留输出", "修复", "终端: 保留输出", false},
		{"優化: 減少繪製", "優化", "減少繪製", false},
		{"说明: 不是类型", "", "说明: 不是类型", false},
		{"Merge the two caches", "", "Merge the two caches", false},
		{"ui: list co-authors", "", "ui: list co-authors", false},
		{"fix the build", "", "fix the build", false},
		{"test::run is slow", "", "test::run is slow", false},
		{"docs://page moved", "", "docs://page moved", false},
		{"", "", "", false},
		// Case and room.
		{"FIX:        keep output", "FIX", "keep output", false},
		{"fix:", "fix", "", false},
		{"FIX:        ", "FIX", "", false},
		{"  fix: x", "fix", "x", false},
		{"fix : x", "fix", "x", false},
		{"fix (ui) : x", "fix", "ui: x", false},
		{"fix( ui ): x", "fix", "ui: x", false},
		{"fix(): x", "fix", "x", false},
		{"fix:x", "fix", "x", false},
		{"fix:\u3000x", "fix", "x", false},
		{"fix(ui,core/list): x", "fix", "ui,core/list: x", false},
		{"feat[ui]: x", "feat", "ui: x", false},
		// A breaking change, on either side of the scope and in either width.
		{"feat!: x", "feat", "x", true},
		{"feat!(ui): x", "feat", "ui: x", true},
		{"功能（界面）！：重做", "功能", "界面: 重做", true},
		// Text that starts with a mark of its own.
		{"fix: /usr/bin is missing", "fix", "/usr/bin is missing", false},
		{"fix: :bug: x", "fix", ":bug: x", false},
		{"fix: a: b", "fix", "a: b", false},
		// Something stands before the type.
		{"fixup! fix(ui): x", "fix", "fixup! ui: x", false},
		{"squash! fixup! feat: x", "feat", "squash! fixup! x", false},
		{"✨ feat: x", "feat", "✨ x", false},
		{"⚡️ perf: x", "perf", "⚡️ x", false},
		{"👩🏽\u200d💻 chore: x", "chore", "👩🏽\u200d💻 x", false},
		{":sparkles: feat: x", "feat", ":sparkles: x", false},
		{"ABC-12 fix: x", "fix", "ABC-12 x", false},
		{"ABC-12: fix: x", "fix", "ABC-12: x", false},
		{"[ABC-12] fix: x", "fix", "[ABC-12] x", false},
		{"[ui] fix: x", "fix", "[ui] x", false},
		{"[ui][fix] x", "fix", "[ui] x", false},
		{"#12 fix: x", "fix", "#12 x", false},
		{"【前端】修复：x", "修复", "【前端】 x", false},
		// Brackets and dashes in place of the colon.
		{"[fix] x", "fix", "x", false},
		{"[FIX]: x", "FIX", "x", false},
		{"[feat](ui) x", "feat", "ui: x", false},
		{"【修复】登录失败", "修复", "登录失败", false},
		{"fix - x", "fix", "x", false},
		{"Docs — x", "Docs", "x", false},
		// Other spellings.
		{"bug-fix: x", "bug-fix", "x", false},
		{"Bug fix: x", "Bug fix", "x", false},
		{"ci/cd: x", "ci/cd", "x", false},
		{"release: 1.2", "release", "1.2", false},
		{"deps: bump x", "deps", "bump x", false},
		{"修正: x", "修正", "x", false},
		{"テスト: x", "テスト", "x", false},
		{"수정: x", "수정", "x", false},
		{"Corrección: x", "Corrección", "x", false},
		{"Fonctionnalité : x", "Fonctionnalité", "x", false},
		// What Git and the hosting sites write.
		{"Revert \"feat: x\"", "Revert", "\"feat: x\"", false},
		{"merge branch 'a'", "merge", "branch 'a'", false},
		{"Merge branches 'a' and 'b'", "Merge", "branches 'a' and 'b'", false},
		{"Merge tag 'v1'", "Merge", "tag 'v1'", false},
		{"Merge commit 'abc'", "Merge", "commit 'abc'", false},
		{"Merge main into work", "Merge", "main into work", false},
		{"Merge upstream/main", "Merge", "upstream/main", false},
		{"Merge !12: x", "Merge", "!12: x", false},
		{"合并分支 'a'", "合并", "分支 'a'", false},
		// Sentences and code stay whole.
		{"Fix the build", "", "Fix the build", false},
		{"Revert to the old parser", "", "Revert to the old parser", false},
		{"Merge tags and labels", "", "Merge tags and labels", false},
		{"Merge in the new parser", "", "Merge in the new parser", false},
		{"合并两个缓存", "", "合并两个缓存", false},
		{"fixing-up: x", "", "fixing-up: x", false},
		{"prefix: x", "", "prefix: x", false},
		{"build-tools: x", "", "build-tools: x", false},
		{"[ui] tidy", "", "[ui] tidy", false},
		{"✨ sparkle", "", "✨ sparkle", false},
		{"12:30 fix", "", "12:30 fix", false},
	} {
		tag, breaking, rest, ok := splitTaggedSubject(test.subject)
		if ok != (test.word != "") || ok && tag.word != test.word || breaking != test.breaking || rest != test.rest {
			t.Errorf("%q = %q %v %q %v", test.subject, tag.word, breaking, rest, ok)
		}
	}
	for _, kind := range commitTypes {
		if _, ok := commitTypeTags[kind.Name]; !ok {
			t.Errorf("the type %q has no tag", kind.Name)
		}
	}
}

func TestCommitListsTagTypesUnlessTurnedOff(t *testing.T) {
	h, _ := historyHarness(t)
	// The tags are the commits' own words in every language.
	language := currentLanguage
	t.Cleanup(func() { currentLanguage = language })
	currentLanguage = "zh-Hans"
	commits := h.app.snapshot.Commits
	first := commits[0]
	subjects := []string{"feat: open folders from the Dock", "fix(terminal): keep output when the shell is lost", "perf: draw less of the aurora", "test: join cache writes",
		"refactor!: drop the old store", "Docs: explain tags", "style: format", "build: update mygo", "ci: cache modules", "chore: tidy", "revert: open folders", "Merge branch 'work'"}
	var tagged []repository.Commit
	for i, subject := range subjects {
		commit := first
		commit.Subject = subject
		commit.Hash = string(rune('a'+i)) + commit.Hash[1:]
		commit.ShortHash = commit.Hash[:7]
		commit.Parents = nil
		if i+1 < len(subjects) {
			commit.Parents = []string{string(rune('a'+i+1)) + first.Hash[1:]}
		}
		tagged = append(tagged, commit)
	}
	for _, section := range []int{sectionHistory, sectionGraph} {
		h.app.settings.HideCommitTypeTags = false
		h.app.setWorkspaceTab(section)
		h.settle(t)
		h.app.snapshot.Commits = tagged
		h.app.historyFilter.matches, h.app.graphFilter.matches = tagged, tagged
		h.app.changed()
		h.refresh()
		h.refresh()
		if !h.hasExact("fix") || !h.hasExact("merge") || h.hasExact("Merge") || !h.hasExact("docs") || !h.hasExact("refactor!") || !h.tester.HasText("terminal: keep output when the shell is lost") || !h.tester.HasText("Merge branch 'work'") {
			t.Fatalf("section %d has no tags: %q", section, h.texts())
		}
		if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
			name := map[int]string{sectionHistory: "history", sectionGraph: "graph"}[section]
			rowShot(t, h, "Tokyo Night", name)
			rowShot(t, h, "GitHub Light", name)
		}
		h.app.settings.HideCommitTypeTags = true
		h.refresh()
		h.refresh()
		if h.hasExact("feat") || h.hasExact("perf") {
			t.Fatalf("section %d still tags the opened commit: %q", section, h.texts())
		}
		if h.tester.HasText("terminal: keep output when the shell is lost") || !h.tester.HasText("fix(terminal): keep output when the shell is lost") {
			t.Fatalf("section %d still tags: %q", section, h.texts())
		}
	}
}

// hasExact says a text on screen is want and nothing more.
func (h *harness) hasExact(want string) bool { return slices.Contains(h.texts(), want) }

// A type button of the commit form puts its type on the summary, and takes it
// off again.
func TestCommitFormTypeButtons(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	h.app.showCommitForm = true
	h.refresh()
	rowShot(t, h, "Windows 98", "commit-form")
	for _, want := range []string{"fix: ", ""} {
		if err := h.tester.Click("fix"); err != nil {
			t.Fatal(err)
		}
		h.refresh()
		if got := h.app.commitTitle(); got != want {
			t.Fatalf("the summary is %q, want %q", got, want)
		}
		if want != "" {
			rowShot(t, h, "Windows 98", "commit-form-chosen")
			rowShot(t, h, "Tokyo Night", "commit-form-chosen")
		}
	}
	// In another language the buttons write its words, and a type already there
	// changes with it.
	if err := h.tester.Click("fix"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if err := h.tester.Click("Language of commit types"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		saveScreenshot(t, shots, "commit-form-languages", h.tester)
	}
	if err := h.tester.Click("简体中文"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if got := h.app.commitTitle(); got != "修复: " {
		t.Fatalf("the summary is %q after the change of language", got)
	}
	rowShot(t, h, "Windows 98", "commit-form-chinese")
	if err := h.tester.Click("功能"); err != nil {
		t.Fatal(err)
	}
	if got := h.app.commitTitle(); got != "功能: " {
		t.Fatalf("the summary is %q, want the type in Chinese", got)
	}
}

// A chosen row changes nothing about a tag: its accent does not show through.
func TestCommitTagsKeepTheirColorOnTheChosenRow(t *testing.T) {
	for _, theme := range []*ui.Theme{ui.LightTheme(), ui.DarkTheme()} {
		for name, tag := range commitTypeTags {
			fill, border := tag.face(theme, false)
			chosenFill, chosenBorder := tag.face(theme, true)
			behind := theme.Resolve(theme.Background)
			if chosenFill != fill.Over(behind) || chosenBorder != border.Over(behind) || chosenFill.A != 255 || chosenBorder.A != 255 {
				t.Errorf("%s looks different when chosen: %v %v", name, chosenFill, chosenBorder)
			}
		}
	}
}
