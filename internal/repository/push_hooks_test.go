package repository

import (
	"context"
	"github.com/FleetingEcho/lazygitGo/internal/hooks"
	"slices"
	"strings"
	"testing"
)

func TestPushHookFactsReadsAuthorsCoAuthorsAndTotals(t *testing.T) {
	session, _, _, git, write := pushFixture(t)
	write("a.txt", "a\n")
	git("add", "-A")
	git("commit", "-qm", "feat: add a\n\nBody.\n\nCo-authored-by: Bob Builder <bob@example.com>\nCo-Authored-By: Cy <cy@example.com>")
	write("b.txt", "b\n")
	git("add", "-A")
	git("-c", "user.name=Ada", "-c", "user.email=ada@example.com", "commit", "-qm", "fix: b", "--author=Ada <ada@example.com>")

	facts, err := session.PushHookFacts(context.Background(), PushHookRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if facts.Branch != "main" || facts.Remote != "origin" || facts.Target != "main" || facts.NewBranch {
		t.Fatalf("destination = %+v", facts)
	}
	if facts.Total != 2 || len(facts.Commits) != 2 {
		t.Fatalf("commits = %d of %d", len(facts.Commits), facts.Total)
	}
	if facts.User.Email != "test@example.com" || facts.User.Name != "Test" {
		t.Fatalf("user = %+v", facts.User)
	}
	newest, older := facts.Commits[0], facts.Commits[1]
	if newest.Subject != "fix: b" || newest.Author.Email != "ada@example.com" || len(newest.CoAuthors) != 0 {
		t.Fatalf("newest = %+v", newest)
	}
	if older.Subject != "feat: add a" || len(older.CoAuthors) != 2 ||
		older.CoAuthors[0].Email != "bob@example.com" || older.CoAuthors[0].Name != "Bob Builder" ||
		older.CoAuthors[1].Email != "cy@example.com" {
		t.Fatalf("older = %+v", older)
	}
	if facts.Behind != 0 || facts.Added != "" {
		t.Fatalf("extras were read without being asked: behind=%d added=%q", facts.Behind, facts.Added)
	}
}

func TestPushHookFactsReadsTheAddedLinesAndBehindOnlyOnRequest(t *testing.T) {
	session, _, remote, git, write := pushFixture(t)
	write("src/config.go", "package x\nconst key = \"AKIAABCDEFGHIJKLMNOP\"\n")
	git("add", "-A")
	git("commit", "-qm", "add config")
	// Another clone moves the remote ahead.
	other := t.TempDir()
	runGit(t, other, "clone", "-q", remote, ".")
	runGit(t, other, "-c", "user.email=o@x", "-c", "user.name=O", "commit", "-q", "--allow-empty", "-m", "remote work")
	runGit(t, other, "push", "-q", "origin", "main")
	git("fetch", "-q")

	facts, err := session.PushHookFacts(context.Background(), PushHookRequest{Diff: true, Behind: true})
	if err != nil {
		t.Fatal(err)
	}
	if facts.Behind != 1 {
		t.Fatalf("behind = %d", facts.Behind)
	}
	if !strings.Contains(facts.Added, "+++ b/src/config.go") || !strings.Contains(facts.Added, "AKIAABCDEFGHIJKLMNOP") ||
		strings.Contains(facts.Added, "base") {
		t.Fatalf("added = %q", facts.Added)
	}
}

func TestPushHookFactsCapsTheDiffRead(t *testing.T) {
	session, _, _, git, write := pushFixture(t)
	old := PushHookDiffBytes
	PushHookDiffBytes = 200
	defer func() { PushHookDiffBytes = old }()
	write("big.txt", strings.Repeat("line of text that is long enough\n", 100))
	git("add", "-A")
	git("commit", "-qm", "big")
	facts, err := session.PushHookFacts(context.Background(), PushHookRequest{Diff: true})
	if err != nil {
		t.Fatal(err)
	}
	if !facts.AddedTruncated || len(facts.Added) > 300 {
		t.Fatalf("truncated=%v len=%d", facts.AddedTruncated, len(facts.Added))
	}
}

func TestPushHookFactsLimitsTheCommitsButCountsThemAll(t *testing.T) {
	session, _, _, git, _ := pushFixture(t)
	old := PushHookCommitLimit
	PushHookCommitLimit = 3
	defer func() { PushHookCommitLimit = old }()
	for range 5 {
		git("commit", "-q", "--allow-empty", "-m", "empty")
	}
	facts, err := session.PushHookFacts(context.Background(), PushHookRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(facts.Commits) != 3 || facts.Total != 5 {
		t.Fatalf("read %d, total %d", len(facts.Commits), facts.Total)
	}
}

func TestPushHookFactsForANewBranchAndANamedBranch(t *testing.T) {
	session, _, _, git, _ := pushFixture(t)
	git("switch", "-q", "-c", "topic")
	git("commit", "-q", "--allow-empty", "-m", "on topic")
	git("switch", "-q", "main")
	facts, err := session.PushHookFacts(context.Background(), PushHookRequest{Branch: "topic", Diff: true})
	if err != nil {
		t.Fatal(err)
	}
	if facts.Branch != "topic" || !facts.NewBranch || facts.Total != 1 || facts.Commits[0].Subject != "on topic" {
		t.Fatalf("topic = %+v", facts)
	}
	if _, err := session.PushHookFacts(context.Background(), PushHookRequest{Branch: "nope"}); err == nil {
		t.Fatal("an unknown branch was accepted")
	}
}

func TestPushHookFactsStopsWhenCancelled(t *testing.T) {
	session, _, _, _, _ := pushFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := session.PushHookFacts(ctx, PushHookRequest{}); err == nil {
		t.Fatal("a cancelled read returned")
	}
}

func TestParsePerson(t *testing.T) {
	for in, want := range map[string]string{
		"Bob <b@x.io>":     "Bob <b@x.io>",
		"  <only@x.io>":    "only@x.io",
		"No Email":         "No Email",
		"A <b> C <c@x.io>": "A <b> C <c@x.io>",
	} {
		got, ok := parsePerson(in)
		if !ok || got.String() != want {
			t.Errorf("parsePerson(%q) = %v %v, want %q", in, got, ok, want)
		}
	}
	if _, ok := parsePerson("  "); ok {
		t.Error("blank accepted")
	}
}

func hookHistory(t *testing.T, session *gitSession) hooks.Facts {
	t.Helper()
	facts, err := session.PushHookFacts(context.Background(), PushHookRequest{Diff: true, Paths: true, History: true, HistoryPaths: true})
	if err != nil {
		t.Fatal(err)
	}
	return facts
}

func TestPushHookHistoryKeepsWhatALaterCommitRemoved(t *testing.T) {
	session, _, _, git, write := pushFixture(t)
	write("k.txt", "AKIAABCDEFGHIJKLMNOP\n")
	write(".env", "X=1\n")
	git("add", "-A")
	git("commit", "-qm", "add key")
	hash := git("rev-parse", "HEAD")
	git("rm", "-q", "k.txt", ".env")
	git("commit", "-qm", "remove key")
	facts := hookHistory(t, session)
	if strings.Contains(facts.Added, "AKIA") || len(facts.Paths) != 0 {
		t.Fatalf("the final changes hold the removed files: %q %v", facts.Added, facts.Paths)
	}
	if !strings.Contains(facts.History, "commit "+hash+"\n") || !strings.Contains(facts.History, "+++ b/k.txt\n+AKIAABCDEFGHIJKLMNOP\n") {
		t.Fatalf("history = %q", facts.History)
	}
	if !slices.Contains(facts.HistoryPaths, ".env") {
		t.Fatalf("paths = %v", facts.HistoryPaths)
	}
}

func TestPushHookHistoryLeavesOutDeletionsAndPublishedMerges(t *testing.T) {
	session, _, _, git, write := pushFixture(t)
	git("switch", "-qc", "topic")
	git("rm", "-q", "base.txt")
	git("commit", "-qm", "drop base")
	git("push", "-q", "-u", "origin", "topic")
	git("rm", "-q", "old name.txt")
	git("commit", "-qm", "drop the other")
	git("switch", "-q", "main")
	write("main.txt", "published on main\n")
	git("add", "-A")
	git("commit", "-qm", "main work")
	git("push", "-q")
	git("switch", "-q", "topic")
	git("merge", "-q", "--no-edit", "main")
	facts := hookHistory(t, session)
	if facts.History != "" || len(facts.HistoryPaths) != 0 {
		t.Fatalf("history = %q, paths = %v", facts.History, facts.HistoryPaths)
	}
	// What the merge itself writes is new.
	write("main.txt", "AKIAABCDEFGHIJKLMNOP\n")
	git("add", "-A")
	git("commit", "-q", "--amend", "--no-edit")
	if facts = hookHistory(t, session); !strings.Contains(facts.History, "+++ b/main.txt\n+AKIAABCDEFGHIJKLMNOP\n") || !slices.Contains(facts.HistoryPaths, "main.txt") {
		t.Fatalf("history = %q, paths = %v", facts.History, facts.HistoryPaths)
	}
}

func TestPushHookLinesOfAnyLengthNameAndSetting(t *testing.T) {
	session, _, _, git, write := pushFixture(t)
	git("config", "diff.noprefix", "true")
	long := strings.Repeat("y", 300000) + " end"
	write("min.js", long)
	write("密钥 文件.txt", "one\n")
	write("notes.sql", "++ b/looks like a header\nafter\n")
	git("add", "-A")
	git("commit", "-qm", "odd files")
	facts := hookHistory(t, session)
	for name, text := range map[string]string{"added": facts.Added, "history": facts.History} {
		for _, want := range []string{"+++ b/min.js\n+" + long + "\n", "+++ b/密钥 文件.txt\n+one\n", "+++ b/notes.sql\n+ ++ b/looks like a header\n+after\n"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s lacks %.60q", name, want)
			}
		}
	}
	if facts.HistoryTruncated || facts.AddedTruncated {
		t.Error("the read was cut short")
	}
}

func TestPushHookHistorySaysWhenItWasCutShort(t *testing.T) {
	session, _, _, git, write := pushFixture(t)
	old := PushHookDiffBytes
	PushHookDiffBytes = 1000
	defer func() { PushHookDiffBytes = old }()
	write("big.txt", strings.Repeat("a line of text\n", 100000))
	git("add", "-A")
	git("commit", "-qm", "big")
	if facts := hookHistory(t, session); !facts.HistoryTruncated || len(facts.History) > 1100 {
		t.Fatalf("truncated=%v len=%d", facts.HistoryTruncated, len(facts.History))
	}
}

func TestCommitHookFactsReadTheStagedChangesAsHistory(t *testing.T) {
	session, _, _, git, write := pushFixture(t)
	write("new.txt", "fresh\n")
	git("add", "-A")
	git("rm", "-q", "base.txt")
	facts, err := session.CommitHookFacts(context.Background(), CommitHookRequest{Subject: "s", History: true, HistoryPaths: true})
	if err != nil {
		t.Fatal(err)
	}
	if facts.History != "+++ b/new.txt\n+fresh\n" || !slices.Equal(facts.HistoryPaths, []string{"new.txt"}) {
		t.Fatalf("history = %q, paths = %v", facts.History, facts.HistoryPaths)
	}
}

// Bringing the main branch into a topic is not writing it again: only what the
// topic adds itself is judged, once merged and once rebased.
func TestPushHookFactsLeaveOutTheMainBranchBroughtIn(t *testing.T) {
	session, _, _, git, write := pushFixture(t)
	commit := func(name, text string) {
		write(name, text)
		git("add", "-A")
		git("commit", "-qm", "write "+name)
	}
	git("switch", "-qc", "topic")
	commit("topic.txt", "published on topic\n")
	git("push", "-q", "-u", "origin", "topic")
	git("switch", "-q", "main")
	commit("main.js", "console.log(1)\n")
	git("push", "-q")
	git("switch", "-q", "topic")
	check := func(how string, total int) {
		t.Helper()
		facts := hookHistory(t, session)
		if facts.Total != total || !slices.Contains(facts.Paths, "mine.txt") || !strings.Contains(facts.Added, "+mine\n") {
			t.Errorf("%s: total %d, paths %v, added %q", how, facts.Total, facts.Paths, facts.Added)
		}
		if slices.Contains(facts.Paths, "main.js") || strings.Contains(facts.Added, "console.log") {
			t.Errorf("%s: the main branch is judged again: %v %q", how, facts.Paths, facts.Added)
		}
	}
	commit("mine.txt", "mine\n")
	git("merge", "-q", "--no-edit", "main")
	check("merged", 2)
	if facts := hookHistory(t, session); slices.Contains(facts.Paths, "topic.txt") || strings.Contains(facts.Added, "published on topic") {
		t.Errorf("what the topic already published is judged again: %v %q", facts.Paths, facts.Added)
	}
	git("reset", "-q", "--hard", "HEAD~1")
	git("rebase", "-q", "main")
	facts := hookHistory(t, session)
	if strings.Contains(facts.Added, "console.log") || !strings.Contains(facts.Added, "+mine\n") {
		t.Errorf("rebased: %q", facts.Added)
	}
	// Merged into main, the topic's lines are new there although it was pushed.
	git("switch", "-q", "main")
	git("merge", "-q", "--no-ff", "--no-edit", "origin/topic")
	facts = hookHistory(t, session)
	if facts.Total != 2 || !strings.Contains(facts.Added, "+published on topic\n") {
		t.Errorf("into main: total %d, added %q", facts.Total, facts.Added)
	}
}
