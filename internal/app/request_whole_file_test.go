package app

import (
	"context"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestExpandPatchHoldsTheWholeFile(t *testing.T) {
	header := "--- a/f\n+++ b/f\n"
	got, err := expandPatch(header+"@@ -2,2 +2,2 @@\n b\n-c\n+C\n@@ -5 +4,0 @@\n-e\n", "a\nb\nC\nd\nf\n")
	if err != nil {
		t.Fatal(err)
	}
	want := header + "@@ -1,6 +1,5 @@\n a\n b\n-c\n+C\n d\n-e\n f\n"
	if got != want {
		t.Fatalf("expanded patch:\n%q\nwant:\n%q", got, want)
	}
	if _, err := expandPatch(header+"@@ -1 +1 @@\n-x\n+y\n", "z\n"); err == nil {
		t.Fatal("a file that does not match its diff was accepted")
	}
}

type wholeFileRequestSession struct{ countingListSession }

func (s *wholeFileRequestSession) RunHostingCommand(ctx context.Context, program string, args []string) (string, error) {
	if args[0] == "api" {
		switch {
		case args[1] == "repos/{owner}/{repo}/pulls/42":
			return `{"head":{"sha":"abc123"}}`, nil
		case strings.HasPrefix(args[1], "repos/{owner}/{repo}/pulls/42/files"):
			return `[{"filename":"dir/f.txt","status":"modified","patch":"@@ -1 +1 @@\n-x\n+a\n@@ -9 +9 @@\n-y\n+i"}]`, nil
		case strings.Contains(args[1], "/check-runs"):
			// An answer that cannot be read is told of in a notification, which
			// covers the diff's buttons where the text is wide.
			return `{"check_runs":[]}`, nil
		case args[1] == "repos/{owner}/{repo}/contents/dir/f.txt?ref=abc123":
			// "a" to "i", one letter on each line.
			return `{"encoding":"base64","content":"YQpiCmMKZAplCmYKZwpoCmkK"}`, nil
		}
	}
	return s.countingListSession.RunHostingCommand(ctx, program, args)
}

func TestPullRequestDiffShowsTheWholeFile(t *testing.T) {
	h := menuTestApp(t)
	snapshot := repository.Snapshot{Branch: "feature", Root: t.TempDir()}
	h.app.snapshot = snapshot
	h.app.session = &wholeFileRequestSession{countingListSession{fakeSession: fakeSession{snapshot: snapshot}}}
	h.app.state = stateReady
	h.app.setWorkspaceTab(sectionPullRequests)
	h.waitFor(t, "the request's files", func() bool {
		detail := h.app.changeRequests.detail
		return detail != nil && len(detail.Files) == 1
	})
	h.app.changeRequests.diffMax = true
	cr := &h.app.changeRequests
	h.refresh()
	h.waitFor(t, "the diff", func() bool { return cr.diffState != nil })
	usual := cr.diffState
	if err := h.tester.Click("Show whole file"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the whole file", func() bool { return cr.diffState != usual })
	var patch string
	for _, read := range cr.wholeFiles {
		patch = read
	}
	if !strings.Contains(patch, "\n e\n") || cr.diffState == nil {
		t.Fatalf("the diff does not hold the lines between the changes: %q", patch)
	}
	if err := h.tester.Click("Show whole file"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if cr.diffState != usual {
		t.Fatal("turning the toggle off did not bring the usual diff back")
	}
}
