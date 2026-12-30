package forge

import (
	"context"
	"strings"
	"testing"
)

func TestGerritThreadsSurviveTiedTimes(t *testing.T) {
	at := "2026-12-23 05:16:32.000000000"
	threads := gerritDiscussions(map[string][]gerritComment{"a.go": {
		{ID: "root", Message: "note", Updated: at, Line: 3, Unresolved: true},
		{ID: "done", InReplyTo: "reply", Message: "Done", Updated: at},
		{ID: "reply", InReplyTo: "root", Message: "reply", Updated: at, Unresolved: true},
	}}, 1, "", "")
	if len(threads) != 1 || len(threads[0].Replies) != 2 || !threads[0].Resolved {
		t.Fatalf("threads = %+v", threads)
	}
	review, err := gerritReview(Mutation{Kind: MutationResolve, Discussion: threads[0]})
	if err != nil {
		t.Fatal(err)
	}
	sent := review["comments"].(map[string]any)["a.go"].([]any)[0].(map[string]any)
	if sent["in_reply_to"] != "done" {
		t.Fatalf("answers %v, want the thread's last comment", sent["in_reply_to"])
	}
}

func TestGerritAnswersAThreadOnItsPatchSet(t *testing.T) {
	threads := gerritDiscussions(map[string][]gerritComment{"a.go": {
		{ID: "root", PatchSet: 1, Line: 3, Message: "Why?", Unresolved: true, Updated: "2026-01-02 05:00:00.000000000"},
		{ID: "answer", PatchSet: 2, Line: 3, InReplyTo: "root", Message: "So", Unresolved: true, Updated: "2026-01-02 06:00:00.000000000"},
	}}, 3, "", "")
	if len(threads) != 1 || !threads[0].Outdated {
		t.Fatalf("threads = %+v", threads)
	}
	for _, kind := range []MutationKind{MutationReply, MutationResolve} {
		runner := &gerritMutationRunner{}
		if err := NewCLIClient(runner).Mutate(t.Context(), ChangeRequest{Provider: Gerrit, Number: 7},
			Mutation{Kind: kind, Body: "ok", Resolved: true, Discussion: threads[0]}); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(runner.args, " "); !strings.Contains(got, "changes/7/revisions/2/review") {
			t.Errorf("%s went to %s", kind, got)
		}
	}
}

type gerritMutationRunner struct{ args []string }

func (*gerritMutationRunner) PullRequestTool(context.Context) (string, error) { return gerritTool, nil }
func (r *gerritMutationRunner) RunHostingCommand(_ context.Context, _ string, args []string) (string, error) {
	r.args = args
	return "{}", nil
}
