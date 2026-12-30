package hooks

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func run(t *testing.T, h Hook, f Facts) Result {
	t.Helper()
	h.Enabled = true
	if err := Validate(h); err != nil {
		t.Fatalf("validate: %v", err)
	}
	return Evaluate(context.Background(), []Hook{h}, f, nil)
}

func commits(subjects ...string) []Commit {
	var out []Commit
	for i, s := range subjects {
		out = append(out, Commit{Hash: strings.Repeat(string(rune('a'+i)), 10), Subject: s, Author: Person{"Me", "me@x.com"}, Committer: Person{"Me", "me@x.com"}})
	}
	return out
}

func TestEveryPresetExpandsIntoValidRules(t *testing.T) {
	for _, kind := range Kinds {
		h := Template(kind)
		if len(h.Rules) == 0 {
			t.Errorf("%s has no rules", kind)
			continue
		}
		if err := Validate(h); err != nil {
			t.Errorf("%s: %v", kind, err)
		}
	}
}

func TestWIPRulesFindUnfinishedSubjects(t *testing.T) {
	r := run(t, Template(KindWIP), Facts{Commits: commits("feat: ok", "WIP: half", "fixup! x", "wipe the disk")})
	if len(r.Findings) != 1 || r.Findings[0].Count != 2 {
		t.Fatalf("findings = %+v", r.Findings)
	}
}

func TestMessageRuleAcceptsFormatAndFlagsTheRest(t *testing.T) {
	r := run(t, Template(KindMessage), Facts{Commits: commits("feat: add", "random words", "fixup! x")})
	if len(r.Findings) != 1 || r.Findings[0].Count != 1 || r.Findings[0].Items[0].Primary == "" {
		t.Fatalf("findings = %+v", r.Findings)
	}
}

func TestSecretsRuleReadsTheHistory(t *testing.T) {
	added := "+++ b/a.go\n+key := \"AKIAABCDEFGHIJKLMNOP\"\n+nothing\n+++ b/b.go\n+x := 1\n"
	r := run(t, Template(KindSecrets), Facts{History: added})
	if len(r.Findings) != 1 || r.Findings[0].Rule != "AWS access key" || r.Findings[0].Items[0].Primary != "a.go" {
		t.Fatalf("findings = %+v", r.Findings)
	}
}

func TestFilesRuleSeesFoldersAndNotDeletions(t *testing.T) {
	h := Template(KindFiles)
	h.Rules[0].Glob = []string{".env", "legacy/*"}
	r := run(t, h, Facts{Paths: []string{"gone/.env"}, HistoryPaths: []string{"src/a.go", "deploy/.env", "legacy/old/x.go"}})
	if len(r.Findings) != 1 || r.Findings[0].Count != 2 {
		t.Fatalf("findings = %+v", r.Findings)
	}
}

func TestExpressionRuleSeesTheFacts(t *testing.T) {
	h := Hook{Name: "x", Severity: Warn, Rules: []Rule{{Message: "big", Expr: "total > 2 && branch == 'main' && !force"}}}
	if r := run(t, h, Facts{Branch: "main", Total: 3}); len(r.Findings) != 1 {
		t.Fatalf("findings = %+v", r.Findings)
	}
	if r := run(t, h, Facts{Branch: "dev", Total: 3}); len(r.Findings) != 0 {
		t.Fatalf("findings = %+v", r.Findings)
	}
	bad := Hook{Name: "x", Rules: []Rule{{Expr: "totl > 2"}}}
	if err := Validate(bad); err == nil {
		t.Fatal("a misspelt name was accepted")
	}
}

func TestPerCommitExpression(t *testing.T) {
	h := Hook{Name: "x", Severity: Warn, Rules: []Rule{{Targets: []string{TargetCommits}, Expr: "len(commit.coAuthors) > 0"}}}
	cs := commits("a", "b")
	cs[1].CoAuthors = []Person{{"Bob", "bob@x.com"}}
	r := run(t, h, Facts{Commits: cs})
	if len(r.Findings) != 1 || r.Findings[0].Count != 1 {
		t.Fatalf("findings = %+v", r.Findings)
	}
}

func TestStagesSelectHooks(t *testing.T) {
	push := Template(KindWIP)
	push.Events = []Event{EventPrePush}
	commit := Template(KindWIP)
	commit.Events = []Event{EventPreCommit}
	both := Template(KindWIP)
	list := Normalize([]Hook{push, commit, both})
	if n := len(ActiveAt(EventPreCommit, list, "main")); n != 2 {
		t.Fatalf("commit hooks = %d", n)
	}
	if n := len(Active(list, "main")); n != 2 {
		t.Fatalf("push hooks = %d", n)
	}
}

func TestLegacyHooksAreExpandedIntoRules(t *testing.T) {
	var list []Hook
	text := `[{"id":"x","name":"Small","kind":"commit-count","event":"pre-push","enabled":true,"severity":"warn","params":{"max":"3"}},
	  {"id":"y","name":"Mine","kind":"command","enabled":true,"severity":"block","command":"./c.sh","timeout":10},
	  {"id":"z","name":"Odd","kind":"nonsense","enabled":true}]`
	if err := json.Unmarshal([]byte(text), &list); err != nil {
		t.Fatal(err)
	}
	list = Normalize(list)
	if len(list) != 2 || list[0].Kind != "" || list[0].Rules[0].Expr != "total > 3" || list[1].Rules[0].Command != "./c.sh" || list[1].Rules[0].Timeout != 10 {
		t.Fatalf("list = %+v", list)
	}
}

func TestDefaultsAndNormalize(t *testing.T) {
	defaults := Defaults()
	on := 0
	for _, h := range defaults {
		if h.Enabled {
			on++
		}
		if err := Validate(h); err != nil {
			t.Fatalf("%s: %v", h.Name, err)
		}
	}
	if on != 1 || len(defaults) < len(Kinds)-1 {
		t.Fatalf("defaults: %d on of %d", on, len(defaults))
	}
	if Normalize(nil) != nil {
		t.Fatal("nil must stay nil: it means the defaults")
	}
	if got := Normalize([]Hook{}); got == nil || len(got) != 0 {
		t.Fatalf("an emptied list must stay empty: %v", got)
	}
}

func TestPromptExamplesAreValidHooks(t *testing.T) {
	prompt := Prompt()
	start := strings.Index(prompt, "Examples:\n") + len("Examples:\n")
	end := strings.Index(prompt, "\n\nWhat I want")
	var list []Hook
	if err := json.Unmarshal([]byte(prompt[start:end]), &list); err != nil {
		t.Fatal(err)
	}
	for _, h := range Normalize(list) {
		if err := Validate(h); err != nil {
			t.Errorf("%s: %v", h.Name, err)
		}
	}
	if len(Normalize(list)) != len(list) {
		t.Fatal("an example was dropped")
	}
}

func TestGlobAndLists(t *testing.T) {
	if !Glob("release/*", "release/1.0/x") || Glob("main", "mainline") || !MatchAnyFold([]string{"*@X.com"}, "a@x.COM") {
		t.Fatal("glob")
	}
	if got := List("a, b;c\n d"); len(got) != 4 {
		t.Fatalf("list = %v", got)
	}
}

func TestFileSizeRuleUsesTheSizesOfFiles(t *testing.T) {
	h := Template(KindBigFiles)
	f := Facts{Paths: []string{"a.bin", "b.txt", "gone.bin"}, Sizes: map[string]int64{"a.bin": 6 << 20, "b.txt": 10}}
	r := run(t, h, f)
	if len(r.Findings) != 1 || r.Findings[0].Count != 1 || r.Findings[0].Items[0].Extra != "6.0 MB" {
		t.Fatalf("findings = %+v", r.Findings)
	}
	if n := NeedsOf([]Hook{h}); !n.Sizes || !n.Paths {
		t.Fatalf("needs = %+v", n)
	}
	if n := NeedsOf([]Hook{Template(KindFiles)}); n.Sizes {
		t.Fatal("a glob rule asked for sizes")
	}
}

func TestSecretsRulesKnowTheShapesOfKeys(t *testing.T) {
	random := strings.Repeat("a1B2c3D4", 5)
	for text, want := range map[string]bool{
		`password = "` + random + `"`:                       true,
		`DB_PASSWORD = "` + random + `"`:                    true,
		`"client_secret": "` + random + `"`:                 true,
		`token := "` + random + `"`:                         true,
		`API_KEY=` + random:                                 true,
		`export AWS_SECRET_ACCESS_KEY=` + random:            true,
		`  db_password: ` + random:                          true,
		"github_pat_" + random:                              true,
		"glpat-" + random[:20]:                              true,
		"sk-ant-api03-" + random:                            true,
		"sk-proj-" + random:                                 true,
		"npm_" + random[:36]:                                true,
		strings.Repeat("y", 5000) + " AKIAABCDEFGHIJKLMNOP": true,
		// Code and placeholders are not keys.
		`password = "${DATABASE_PASSWORD_VALUE}"`:   false,
		`token = self.config.access_token_value2_3`: false,
		`token = getTokenFromTheRequestContext`:     false,
		`API_KEY=`:                                  false,
		`const tokenLimit = 200000`:                 false,
	} {
		r := run(t, Template(KindSecrets), Facts{History: "+++ b/f\n+" + text + "\n"})
		if got := len(r.Findings) > 0; got != want || len(r.Failures) > 0 {
			t.Errorf("%.60q: found = %v, want %v; failures %v", text, got, want, r.Failures)
		}
	}
}

func TestALongLineShowsWhereTheKeyIs(t *testing.T) {
	r := run(t, Template(KindSecrets), Facts{History: "commit abcdef0123\n+++ b/min.js\n+" + strings.Repeat("y", 5000) + " AKIAABCDEFGHIJKLMNOP\n"})
	if len(r.Findings) != 1 || !strings.Contains(r.Findings[0].Items[0].Extra, "AKIAABCDEFGHIJKLMNOP") || r.Findings[0].Items[0].Primary != "min.js @ abcdef0" {
		t.Fatalf("findings = %+v", r.Findings)
	}
}

func TestConflictRuleLeavesHeadingsAlone(t *testing.T) {
	if r := run(t, Template(KindConflict), Facts{Added: "+++ b/README.md\n+Install\n+=======\n"}); len(r.Findings) != 0 {
		t.Fatalf("a heading was flagged: %+v", r.Findings)
	}
	r := run(t, Template(KindConflict), Facts{Added: "+++ b/a\n+<<<<<<< HEAD\n+=======\n+>>>>>>> topic\n"})
	if len(r.Findings) != 1 || r.Findings[0].Count != 2 {
		t.Fatalf("findings = %+v", r.Findings)
	}
}

func TestWhatWasNotReadIsSaid(t *testing.T) {
	r := run(t, Template(KindSecrets), Facts{HistoryTruncated: true})
	if len(r.Findings) != 1 || r.Findings[0].Rule != PartialRule || r.Worst() != Warn {
		t.Fatalf("findings = %+v", r.Findings)
	}
	r = run(t, Template(KindWIP), Facts{Commits: commits("fine"), Total: 3000})
	if len(r.Findings) != 1 || r.Findings[0].Rule != PartialRule {
		t.Fatalf("findings = %+v", r.Findings)
	}
	// A hook that reads none of it has nothing to say.
	if r = run(t, Template(KindBehind), Facts{AddedTruncated: true, HistoryTruncated: true, Commits: commits("a"), Total: 3000}); len(r.Findings) != 0 {
		t.Fatalf("findings = %+v", r.Findings)
	}
}

func TestUpgradePresetsKeepsWhatTheUserChanged(t *testing.T) {
	old := Hook{ID: "s", Name: "Keys", Rules: append([]Rule(nil), oldSecretRules...)}
	for i := range old.Rules {
		old.Rules[i].Targets = []string{TargetAddedLines}
	}
	old.Rules[0].Severity = Info
	mine := Hook{ID: "m", Name: "Mine", Rules: []Rule{{Name: "AWS access key", Regex: "AKIA", Targets: []string{TargetAddedLines}}}}
	files := Hook{ID: "f", Name: "Files", Rules: []Rule{{Name: "Files not allowed", Targets: []string{TargetPaths}, Glob: []string{"secrets/*"}}}}
	conflict := Hook{ID: "c", Name: "Conflicts", Rules: []Rule{{Regex: oldConflictRegex, Targets: []string{TargetAddedLines}, Hint: []string{"======="}}}}
	list := UpgradePresets([]Hook{old, mine, files, conflict})
	if got, want := len(list[0].Rules), len(Template(KindSecrets).Rules); got != want {
		t.Fatalf("secret rules = %d, want %d", got, want)
	}
	for _, r := range list[0].Rules {
		if r.Targets[0] != TargetHistoryLines {
			t.Errorf("%s reads %v", r.Name, r.Targets)
		}
	}
	if list[0].Rules[0].Severity != Info || list[1].Rules[0].Regex != "AKIA" || list[1].Rules[0].Targets[0] != TargetAddedLines {
		t.Fatalf("a change of the user was lost: %+v %+v", list[0].Rules[0], list[1].Rules)
	}
	if list[2].Rules[0].Targets[0] != TargetHistoryPaths || list[2].Rules[0].Glob[0] != "secrets/*" || list[3].Rules[0].Regex != conflictRegex {
		t.Fatalf("files %+v, conflict %+v", list[2].Rules, list[3].Rules)
	}
	if old.Rules[0].Targets[0] != TargetAddedLines {
		t.Fatal("the list given was changed")
	}
}

func TestMergeSaysWhatTwoBranchesShareOnce(t *testing.T) {
	a := Result{Findings: []Finding{{HookID: "x", Rule: "r", Template: "Found: {count}", Target: TargetSubject, Count: 1, Items: []Item{{Primary: "one"}}}}}
	b := Result{Findings: []Finding{{HookID: "x", Rule: "r", Template: "Found: {count}", Target: TargetSubject, Count: 2, Items: []Item{{Primary: "one"}, {Primary: "two"}}},
		{HookID: "y", Rule: "u", Title: "Unpublished"}}}
	r := a.Merge(b.For("topic"))
	if len(r.Findings) != 2 || r.Findings[0].Count != 2 || r.Findings[0].Title != "Found: 2" || r.Findings[1].Items[0].Primary != "topic" {
		t.Fatalf("findings = %+v", r.Findings)
	}
}

func BenchmarkSecretsOverALargePush(b *testing.B) {
	text := "+++ b/f.go\n" + strings.Repeat("+	if token, err := a.keyFor(ctx, name); err != nil { return token }\n+	plain line of code without a hint in it\n", 280000)
	b.SetBytes(int64(len(text)))
	h := Template(KindSecrets)
	for b.Loop() {
		Evaluate(context.Background(), []Hook{h}, Facts{History: text}, nil)
	}
}

func TestACommandThatDoesNotPassUsesTheSeverity(t *testing.T) {
	for _, severity := range []Severity{Info, Warn, Block} {
		h := Hook{ID: "c", Name: "lint", Enabled: true, Severity: severity, Rules: []Rule{{Command: "lint"}}}
		judge := func(code int, err error) Result {
			return Evaluate(context.Background(), []Hook{h}, Facts{}, func(context.Context, Hook, Facts) (string, int, error) { return "bad", code, err })
		}
		if r := judge(0, nil); len(r.Findings)+len(r.Failures) != 0 {
			t.Fatalf("exit 0: %+v", r)
		}
		for _, code := range []int{1, 2} {
			if r := judge(code, nil); r.Worst() != severity {
				t.Fatalf("exit %d under %s: %s", code, severity, r.Worst())
			}
		}
		if r := judge(0, &TimeoutError{"too slow"}); r.Worst() != severity || r.Findings[0].Items[0].Primary != "too slow" {
			t.Fatalf("a timeout under %s: %+v", severity, r)
		}
		if r := judge(0, context.Canceled); len(r.Findings) != 0 || len(r.Failures) != 1 {
			t.Fatalf("a command that never ran: %+v", r)
		}
	}
}

func TestPrintingInGoIsNotADebugLeftover(t *testing.T) {
	text := Facts{Added: "+++ b/main.go\n+\tfmt.Println(\"usage\")\n"}
	if r := run(t, Template(KindDebug), text); len(r.Findings) != 0 {
		t.Fatalf("findings = %+v", r.Findings)
	}
	old := Hook{ID: "d", Name: "Debug", Rules: []Rule{{Name: "Debug leftovers", Targets: []string{TargetAddedLines}, Words: List(oldTerms)}}}
	mine := Hook{ID: "e", Name: "Mine", Rules: []Rule{{Name: "Debug leftovers", Targets: []string{TargetAddedLines}, Words: []string{"fmt.Println("}}}}
	list := UpgradePresets([]Hook{old, mine})
	if len(run(t, list[0], text).Findings) != 0 || len(run(t, list[1], text).Findings) != 1 {
		t.Fatalf("list = %+v", list)
	}
}
