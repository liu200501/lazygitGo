package app

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

func TestCommitTagRulesMatchTheStartOfASubject(t *testing.T) {
	m := newCommitTagMatcher([]commitTagRule{
		{Starts: "MR", Label: "Request", Color: "Blue"},
		{Starts: "MR!, 合入", Label: "merge", Color: "Violet"},
		{Starts: "[WIP]", Label: "WIP", Color: "Slate"},
		{Starts: "fix", Label: "Repair", Color: "Red"},
		{Starts: "v1", Label: "Release", Color: "Green"},
	})
	for _, test := range []struct {
		subject, word, rest string
		breaking            bool
	}{
		{"MR! add login", "merge", "add login", false},
		{"mr! add login", "merge", "add login", false},
		{"  MR！add login", "merge", "add login", false},
		{"MR!: add login", "merge", "add login", false},
		{"MR!", "merge", "", false},
		// The longest start wins, whatever the order of the rules.
		{"MR add login", "Request", "add login", false},
		{"MR !12 add login", "Request", "!12 add login", false},
		{"MR(ui)!: add login", "Request", "ui: add login", true},
		{"MR - add login", "Request", "add login", false},
		{"[wip] add login", "WIP", "add login", false},
		{"合入登录功能", "merge", "登录功能", false},
		// The user's rule comes before the type.
		{"fix(ui): x", "Repair", "ui: x", false},
		// Part of a word, a longer number, code and later words are no match.
		{"MRI scan", "", "MRI scan", false},
		{"fix-up x", "", "fix-up x", false},
		{"v12 out", "", "v12 out", false},
		{"fix::run", "", "fix::run", false},
		{"fix://x", "", "fix://x", false},
		{"see MR! x", "", "see MR! x", false},
		{"M", "", "M", false},
		{"", "", "", false},
	} {
		tag, breaking, rest, ok := m.split(test.subject)
		if ok != (test.word != "") || tag.word != test.word || breaking != test.breaking || rest != test.rest {
			t.Errorf("%q = %q %v %q %v", test.subject, tag.word, breaking, rest, ok)
		}
	}
	if _, _, rest, ok := (*commitTagMatcher)(nil).split("MR! x"); ok || rest != "MR! x" {
		t.Error("a tag without rules")
	}
}

// The types can be for other titles, and have another text and color.
func TestCommitTypesCanBeChanged(t *testing.T) {
	starts := commitTypeStarts()
	if !slices.Contains(starts["feat"], "feature") || !slices.Contains(starts["fix"], "修复") || starts["merge"][0] != "merge" {
		t.Fatalf("the words of the types: %v", starts)
	}
	without := func(name, word string) string {
		return strings.Join(slices.DeleteFunc(slices.Clone(starts[name]), func(other string) bool { return other == word }), ", ")
	}
	m := newCommitTagMatcher(normalizeCommitTagRules([]commitTagRule{
		{Type: "merge", Starts: strings.Join(starts["merge"], ", ") + ", MR!"},
		{Type: "feat", Starts: without("feat", "feature"), Color: "#ff0000"},
		{Type: "docs", Starts: strings.Join(starts["docs"], ", ") + ", feature", Label: "Paper"},
		{Type: "chore", Starts: without("chore", "release")},
	}))
	for _, test := range []struct{ subject, word, rest string }{
		{"MR! add login", "merge", "add login"},
		{"Merge branch 'work'", "Merge", "branch 'work'"},
		{"feat: x", "feat", "x"},
		{"feature(ui): x", "Paper", "ui: x"},
		{"doc: x", "Paper", "x"},
		{"feature list", "", "feature list"}, // a type's word needs its mark
		{"release: 1.2", "", "release: 1.2"},
		{"✨ fix(ui): x", "fix", "✨ ui: x"},
	} {
		tag, _, rest, ok := m.split(test.subject)
		if ok != (test.word != "") || tag.word != test.word || rest != test.rest {
			t.Errorf("%q = %q %q %v", test.subject, tag.word, rest, ok)
		}
	}
	if m.types["feat"].dark == commitTypeTags["feat"].dark || m.types["fix"].dark != commitTypeTags["fix"].dark {
		t.Error("only the color of feat was changed")
	}
	// What is as it was is not kept.
	if got := normalizeCommitTagRules([]commitTagRule{{Type: "fix", Starts: strings.Join(starts["fix"], ", ")}, {Type: "nonsense", Label: "x"}}); got != nil {
		t.Errorf("kept %+v", got)
	}
	// Subjects without a rule of their own read as they did before.
	same := newCommitTagMatcher([]commitTagRule{{Starts: "MR!", Label: "merge", Color: "Violet"}})
	for name, words := range starts {
		for _, word := range words {
			for _, subject := range []string{word + ": x", "[" + word + "] x", word + " x"} {
				a, _, restA, okA := splitTaggedSubject(subject)
				b, _, restB, okB := same.split(subject)
				if a != b || restA != restB || okA != okB {
					t.Errorf("%s: %q is %+v, was %+v", name, subject, b, a)
				}
			}
		}
	}
}

// Any color can be chosen, and the tag can be read in dark and light themes.
func TestCommitTagColorsAreLegible(t *testing.T) {
	for _, color := range append(slices.Clone(accentNames), "#000000", "#ffffff", "#0000ff", "#ffff00") {
		tag := commitTagRule{Starts: "x", Label: "x", Color: color}.tag()
		if relativeLuminance(tag.dark) < 0.29 || relativeLuminance(tag.light) > 0.17 {
			t.Errorf("%s is %v in dark and %v in light themes", color, tag.dark, tag.light)
		}
	}
}

func TestCommitTagRulesAreNormalized(t *testing.T) {
	got := normalizeCommitTagRules([]commitTagRule{
		{Starts: "  MR! ", Label: "merge", Color: "Violet"}, {Starts: "mr！", Label: "x", Color: "Red"}, {Starts: " ", Label: "x", Color: "Red"},
		{Starts: "a", Color: "Red"}, {Starts: "b", Label: "x"}, {Starts: "c", Label: "x", Color: "nonsense"},
		{Starts: "d", Label: strings.Repeat("l", maxCommitTagLabel+1), Color: "Red"}, {Starts: "Ship  it", Label: " Go\nlive ", Color: "#12AB34"},
	})
	want := []commitTagRule{{Starts: "MR!", Label: "merge", Color: "Violet"}, {Starts: "Ship it", Label: "Go live", Color: "#12ab34"}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v", got)
	}
	// They come back from the settings file as they were.
	data, err := json.Marshal(appSettings{CommitTagRules: want})
	if err != nil {
		t.Fatal(err)
	}
	var read appSettings
	if err := json.Unmarshal(data, &read); err != nil || !slices.Equal(normalizeSettings(read).CommitTagRules, want) {
		t.Fatalf("read %+v, %v", read.CommitTagRules, err)
	}
}

func TestCommitTagMatcherIsMadeOnce(t *testing.T) {
	a := &app{}
	if a.commitTagMatcher() != nil {
		t.Fatal("a matcher without rules")
	}
	a.settings.CommitTagRules = []commitTagRule{{Starts: "MR!", Label: "merge", Color: "Violet"}}
	first := a.commitTagMatcher()
	if first == nil || a.commitTagMatcher() != first {
		t.Fatal("the matcher was made again")
	}
	if n := testing.AllocsPerRun(20, func() { a.commitTagMatcher() }); n != 0 {
		t.Errorf("asking for it allocates %v times", n)
	}
	a.settings.CommitTagRules = []commitTagRule{{Starts: "MR!", Label: "merge", Color: "Red"}}
	if a.commitTagMatcher() == first {
		t.Fatal("a changed rule kept the old matcher")
	}
}

func TestSettingsImportMergesCommitTagRules(t *testing.T) {
	source := defaultSettings()
	source.CommitTagRules = []commitTagRule{{Starts: "mr!", Label: "merge", Color: "Violet"}, {Starts: "Ship", Label: "Release", Color: "Green"}}
	here := defaultSettings()
	here.CommitTagRules = []commitTagRule{{Starts: "Mine", Label: "Mine", Color: "Blue"}, {Starts: "MR!", Label: "merge", Color: "Red"}}
	in := importForTest(t, exportForTest(t, source))
	got, err := mergeSettingsImport(here, in, map[string]bool{transferLayout: true}, nil)
	want := []commitTagRule{{Starts: "Mine", Label: "Mine", Color: "Blue"}, {Starts: "mr!", Label: "merge", Color: "Violet"}, {Starts: "Ship", Label: "Release", Color: "Green"}}
	if err != nil || !slices.Equal(got.CommitTagRules, want) {
		t.Fatalf("got %+v, %v", got.CommitTagRules, err)
	}
	if here.CommitTagRules[1].Starts != "MR!" {
		t.Fatal("the import wrote into the current rules")
	}
}

func TestCommitTagRulesAreWrittenInSettings(t *testing.T) {
	h, _ := historyHarness(t)
	first := h.app.snapshot.Commits[0]
	var commits []repository.Commit
	for i, subject := range []string{"MR! add the login page", "上线 1.58", "feat: open folders from the Dock", "MRI viewer", "Merge branch 'work'", "fix(terminal): keep output"} {
		commit := first
		commit.Subject, commit.Hash, commit.Parents = subject, string(rune('a'+i))+first.Hash[1:], nil
		commit.ShortHash = commit.Hash[:7]
		commits = append(commits, commit)
	}
	for i := range commits[1:] {
		commits[i].Parents = []string{commits[i+1].Hash}
	}
	show := func(section int) {
		t.Helper()
		h.app.setWorkspaceTab(section)
		h.settle(t)
		h.app.snapshot.Commits = commits
		h.app.historyFilter.matches, h.app.graphFilter.matches = commits, commits
		h.app.changed()
		h.refresh()
		h.refresh()
	}
	tags := func(want string) int {
		n := 0
		for _, text := range h.texts() {
			if text == want {
				n++
			}
		}
		return n
	}
	for _, section := range []int{sectionHistory, sectionGraph} {
		show(section)
		if !h.hasExact("MR! add the login page") || h.hasExact("add the login page") || !h.hasExact("feat") {
			t.Fatalf("section %d without rules: %q", section, h.texts())
		}
	}
	before := tags("merge")

	click := func(label string) {
		t.Helper()
		scrollSettingIntoView(t, h.tester, h.refresh, label)
		if err := h.tester.Click(label); err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		h.refresh()
	}
	shot := func(name string) {
		if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
			h.finishFrames()
			saveScreenshot(t, shots, name, h.tester)
		}
	}
	form := &h.app.settingsUI.commitTagForm
	h.app.openSettingsSection(settingsPageBehavior)
	h.refresh()
	if h.hasExact("Recognized types") {
		t.Fatal("the tags are on the page itself")
	}
	click("Manage commit tags")
	click("Add commit tag")
	// Escape closes the dialogs one at a time, from the top.
	escape := func(editor, list bool) {
		t.Helper()
		h.tester.Key(0, ui.KeyEscape)
		h.refresh()
		if form.open != editor || h.app.settingsUI.commitTagsOpen != list || !h.app.settingsUI.open {
			t.Fatalf("after Escape: editor %v, list %v, settings %v", form.open, h.app.settingsUI.commitTagsOpen, h.app.settingsUI.open)
		}
	}
	escape(false, true)
	escape(false, false)
	click("Manage commit tags")
	click("Add commit tag")
	click("Save commit tag")
	if form.err == "" || len(h.app.settings.CommitTagRules) != 0 {
		t.Fatalf("a rule without a start: %+v, %+v", *form, h.app.settings.CommitTagRules)
	}
	click("When a commit title starts with")
	h.tester.Type("MR!")
	h.refresh()
	// Nothing is chosen for the user: the text and the color are theirs.
	click("Save commit tag")
	if form.err != tr("Please enter the text of the tag.") {
		t.Fatalf("without a text: %q", form.err)
	}
	click("Show this tag")
	h.tester.Type("merge")
	h.refresh()
	click("Save commit tag")
	if form.err != tr("Please choose a color for the tag.") || len(h.app.settings.CommitTagRules) != 0 {
		t.Fatalf("without a color: %q", form.err)
	}
	click("Tag color: Violet")
	if form.err != "" {
		t.Fatal("the message stayed after the color was chosen")
	}
	shot("tag-rule-form")
	click("Save commit tag")
	if got := h.app.settings.CommitTagRules; !slices.Equal(got, []commitTagRule{{Starts: "MR!", Label: "merge", Color: "Violet"}}) {
		t.Fatalf("saved %+v", got)
	}
	click("Add commit tag")
	h.tester.Type("mr!")
	h.refresh()
	click("Show this tag")
	h.tester.Type("again")
	h.refresh()
	click("Tag color: Red")
	click("Save commit tag")
	if !strings.Contains(form.err, "merge") || len(h.app.settings.CommitTagRules) != 1 {
		t.Fatalf("a second rule for one start: %q, %+v", form.err, h.app.settings.CommitTagRules)
	}
	shot("tag-rule-duplicate")
	h.app.closeCommitTagRuleForm()
	h.refresh()
	click("Add commit tag")
	h.tester.Type("上线")
	h.refresh()
	click("Show this tag")
	h.tester.Type("Release")
	h.refresh()
	click("Tag color: Green")
	click("Save commit tag")
	if got := h.app.settings.CommitTagRules; len(got) != 2 || got[1] != (commitTagRule{Starts: "上线", Label: "Release", Color: "Green"}) {
		t.Fatalf("saved %+v", got)
	}
	shot("tag-rule-settings")
	if h.hasExact("No tags of your own yet.") {
		t.Fatal("the note stayed beside the tags")
	}

	h.app.settingsUI.close()
	h.refresh()
	for _, section := range []int{sectionGraph, sectionHistory} {
		show(section)
		if !h.hasExact("add the login page") || !h.hasExact("Release") || tags("merge") <= before ||
			!h.hasExact("feat") || !h.hasExact("MRI viewer") {
			t.Fatalf("section %d with rules: %q", section, h.texts())
		}
		shot(map[int]string{sectionHistory: "tag-rule-history", sectionGraph: "tag-rule-graph"}[section])
	}
	// The rows on screen follow a change by themselves.
	h.app.openCommitTagRuleForm(1)
	h.app.settingsUI.commitTagForm.value.Label = "Shipped"
	h.app.saveCommitTagRule()
	h.refresh()
	h.refresh()
	if !h.hasExact("Shipped") || h.hasExact("Release") {
		t.Fatalf("the list kept the old tag: %q", h.texts())
	}
	h.app.openSettingsSection(settingsPageBehavior)
	h.refresh()
	click("Manage commit tags")
	click("Delete commit tag MR!")
	click("Delete commit tag 上线")
	if h.app.settings.CommitTagRules != nil {
		t.Fatalf("after the tags were deleted: %+v", h.app.settings.CommitTagRules)
	}
	// A type takes MR! over, with a text and a color of the user's.
	click("Edit commit tag merge")
	form.value.Starts += ", feature"
	h.refresh()
	click("Save commit tag")
	if !strings.Contains(form.err, "feat") {
		t.Fatalf("a word of another type: %q", form.err)
	}
	form.value.Starts = strings.Replace(form.value.Starts, ", feature", ", MR!", 1)
	h.refresh()
	click("Show this tag")
	h.tester.Type("Merged")
	h.refresh()
	click("Tag color: Red")
	shot("tag-type-form")
	click("Save commit tag")
	if got := h.app.settings.CommitTagRules; len(got) != 1 || got[0].Type != "merge" || got[0].Label != "Merged" || got[0].Color != "Red" || !strings.HasSuffix(got[0].Starts, "MR!") {
		t.Fatalf("saved %+v", got)
	}
	shot("tag-type-settings")
	h.app.settingsUI.close()
	h.refresh()
	h.refresh()
	if tags("Merged") < 2 || h.hasExact("merge") || !h.hasExact("add the login page") {
		t.Fatalf("with the type changed: %q", h.texts())
	}
	shot("tag-type-history")
	h.app.openSettingsSection(settingsPageBehavior)
	h.refresh()
	click("Manage commit tags")
	click("Restore commit tag merge")
	h.app.settingsUI.close()
	h.refresh()
	h.refresh()
	if h.app.settings.CommitTagRules != nil || h.hasExact("add the login page") || h.hasExact("Merged") {
		t.Fatalf("after the type was restored: %+v, %q", h.app.settings.CommitTagRules, h.texts())
	}
	// A type is turned off and on again.
	toggle := func() {
		t.Helper()
		h.app.openSettingsSection(settingsPageBehavior)
		h.refresh()
		click("Manage commit tags")
		click("Enable commit tag fix")
		if err := h.tester.Hover("Enable commit tag refactor"); err != nil {
			t.Fatal(err)
		}
		h.refresh()
		shot("tag-switch")
		h.app.settingsUI.close()
		h.refresh()
		h.refresh()
	}
	toggle()
	if got := h.app.settings.CommitTagRules; !slices.Equal(got, []commitTagRule{{Type: "fix", Off: true}}) || h.hasExact("terminal: keep output") || h.hasExact("fix") || !h.hasExact("feat") {
		t.Fatalf("with fix off: %+v, %q", got, h.texts())
	}
	toggle()
	if h.app.settings.CommitTagRules != nil || !h.hasExact("terminal: keep output") || !h.hasExact("fix") {
		t.Fatalf("with fix on again: %+v, %q", h.app.settings.CommitTagRules, h.texts())
	}
}

func TestCommitTagsCanBeTurnedOff(t *testing.T) {
	rules := normalizeCommitTagRules([]commitTagRule{{Type: "fix", Off: true}, {Starts: "MR!", Label: "merge", Color: "Red", Off: true}, {Starts: "Ship", Label: "Go", Color: "Red"}})
	if len(rules) != 3 {
		t.Fatalf("kept %+v", rules)
	}
	m := newCommitTagMatcher(rules)
	for subject, want := range map[string]bool{"fix: x": false, "修复: x": false, "MR! x": false, "Ship x": true, "feat: x": true, "Merge branch 'x'": true} {
		if _, _, rest, ok := m.split(subject); ok != want || !ok && rest != subject {
			t.Errorf("%q = %q %v", subject, rest, ok)
		}
	}
}

func TestCommitTagExamplesShowTheTag(t *testing.T) {
	rules := []commitTagRule{{Starts: "MR!", Label: "x", Color: "Red"}, {Type: "merge", Starts: "merge, merged, MR!"}}
	for _, name := range commitTagTypes() {
		rules = append(rules, commitTagRule{Type: name})
	}
	for _, rule := range rules {
		m := newCommitTagMatcher([]commitTagRule{rule})
		for _, title := range rule.examples() {
			if _, _, rest, ok := m.split(title); !ok || rest != tr("Add the login page") {
				t.Errorf("%+v: %q leaves %q", rule, title, rest)
			}
		}
	}
	if got := rules[1].examples(); len(got) != 2 || !strings.HasPrefix(got[1], "MR! ") {
		t.Errorf("the start that was added has no example: %q", got)
	}
}

func BenchmarkCommitTagRules(b *testing.B) {
	var rules []commitTagRule
	for _, prefix := range []string{"MR!", "MR", "[WIP]", "Release", "上线", "Hot", "Story", "Task", "Bug", "Epic"} {
		rules = append(rules, commitTagRule{Starts: prefix, Label: "merge", Color: "Violet"})
	}
	m := newCommitTagMatcher(rules)
	for _, test := range []struct{ name, subject string }{{"match", "MR! add the login page"}, {"none", "Keep the output of the terminal"}} {
		b.Run(test.name, func(b *testing.B) {
			for b.Loop() {
				m.split(test.subject)
			}
		})
	}
	b.Run("built-in", func(b *testing.B) {
		for b.Loop() {
			splitTaggedSubject("Keep the output of the terminal")
		}
	})
}
