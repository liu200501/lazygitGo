package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
)

// issueFieldSession is issueSession with labels, people and milestones to
// choose from. A write waits for gate, where there is one, and fails with
// refuse.
type issueFieldSession struct {
	*issueSession
	fields sync.Mutex
	sent   []string
	labels string // the issue's, once changed
	refuse error
	gate   chan struct{}
}

func (s *issueFieldSession) RunHostingCommand(ctx context.Context, tool string, args []string) (string, error) {
	path := args[1]
	if path == "--method" && args[2] == "DELETE" {
		return s.RunHostingInput(ctx, tool, args, "")
	}
	s.fields.Lock()
	labels := s.labels
	s.fields.Unlock()
	switch {
	case strings.HasPrefix(path, "repos/{owner}/{repo}/labels"):
		return `[{"name":"bug","color":"d73a4a"},{"name":"needs, triage 新","color":"0e8a16"},{"name":"wontfix","color":"ffffff"}]`, nil
	case strings.HasPrefix(path, "repos/{owner}/{repo}/milestones"):
		return `[{"id":900,"number":4,"title":"v1.52"},{"id":901,"number":5,"title":"v1.53"}]`, nil
	case path == "graphql":
		return `{"data":{"repository":{"assignableUsers":{"nodes":[{"login":"octo"},{"login":"mira"},{"login":"sam","name":"Sam Lee"}]}}}}`, nil
	case path == "repos/{owner}/{repo}/issues/12":
		answer, err := s.issueSession.RunHostingCommand(ctx, tool, args)
		answer = strings.Replace(answer, `"milestone":{"title"`, `"milestone":{"id":900,"number":4,"title"`, 1)
		if at := strings.Index(answer, `"labels":[`); labels != "" && at > 0 {
			end := at + strings.Index(answer[at:], "]")
			answer = answer[:at] + `"labels":` + labels + answer[end+1:]
		}
		return answer, err
	}
	return s.issueSession.RunHostingCommand(ctx, tool, args)
}

func (s *issueFieldSession) RunHostingInput(_ context.Context, _ string, args []string, input string) (string, error) {
	s.fields.Lock()
	gate := s.gate
	s.fields.Unlock()
	if gate != nil {
		<-gate
	}
	s.fields.Lock()
	defer s.fields.Unlock()
	s.sent = append(s.sent, strings.TrimSpace(args[2]+" "+args[3]+" "+input))
	if s.refuse != nil {
		return "", s.refuse
	}
	switch {
	case strings.HasSuffix(args[3], "/labels"):
		s.labels = `[{"name":"needs, triage 新","color":"0e8a16"}]`
		return s.labels, nil
	case strings.HasSuffix(args[3], "/assignees"):
		return `{"assignees":[{"login":"sam"}]}`, nil
	}
	return `{"milestone":null}`, nil
}

func (s *issueFieldSession) requests() []string {
	s.fields.Lock()
	defer s.fields.Unlock()
	return slices.Clone(s.sent)
}

func openIssueFields(t *testing.T) (*harness, *issueFieldSession) {
	t.Helper()
	h, base := openIssuesHarness(t)
	session := &issueFieldSession{issueSession: base}
	h.app.session = session
	h.app.loadIssueDetail(true)
	h.waitFor(t, "the issue again", func() bool { return !h.app.issues.reading && h.app.issues.detail.Issue.MilestoneID == "4" })
	h.refresh()
	return h, session
}

func (h *harness) click(t *testing.T, name string) {
	t.Helper()
	if err := h.tester.Click(name); err != nil {
		t.Fatalf("%v: %q", err, h.texts())
	}
	h.refresh()
}

func (h *harness) pickerReady(t *testing.T) {
	t.Helper()
	h.waitFor(t, "the choices", func() bool { return h.app.picker.open && !h.app.picker.busy })
	h.refresh()
}

func TestIssueLabelsAreChangedBesideIt(t *testing.T) {
	h, session := openIssueFields(t)
	h.click(t, "Choose labels")
	h.pickerReady(t)
	issueShot(t, h, "issue-labels")
	h.click(t, "needs, triage 新")
	h.click(t, "bug")

	// A refusal keeps the dialog and what was chosen in it.
	session.refuse = errors.New("gh: Must have triage access (HTTP 403)")
	h.click(t, "Save")
	h.waitFor(t, "the refusal", func() bool { return h.app.picker.sendErr != "" && !h.app.issues.reading })
	h.refresh()
	issueShot(t, h, "issue-labels-refused")
	if !h.app.picker.open || !hasPick(h.app.picker.now, "needs, triage 新") || hasPick(h.app.picker.now, "bug") {
		t.Fatalf("the choice was lost: %+v", h.app.picker.now)
	}
	if !strings.Contains(h.app.picker.sendErr, "Triage role") {
		t.Errorf("it says %q", h.app.picker.sendErr)
	}

	// While it is sent the choice stays as it is.
	session.fields.Lock()
	session.refuse, session.sent, session.gate = nil, nil, make(chan struct{})
	session.fields.Unlock()
	h.click(t, "Save")
	if !h.app.picker.sending || h.app.issues.busy == "" {
		t.Fatal("nothing says that it is being sent")
	}
	issueShot(t, h, "issue-labels-sending")
	h.click(t, "wontfix")
	if hasPick(h.app.picker.now, "wontfix") {
		t.Error("the choice changed while it was sent")
	}
	close(session.gate)
	h.waitFor(t, "the change", func() bool { return !h.app.picker.open && !h.app.issues.reading && h.app.issues.busy == "" })
	want := []string{"DELETE repos/{owner}/{repo}/issues/12/labels/bug", `POST repos/{owner}/{repo}/issues/12/labels {"labels":["needs, triage 新"]}`}
	if got := session.requests(); !slices.Equal(got, want) {
		t.Errorf("sent %q, want %q", got, want)
	}
	// The detail and its row have been read again.
	row, _ := h.app.selectedIssue()
	for _, issue := range []forge.Issue{row, h.app.issues.detail.Issue} {
		if !slices.Equal(issue.Labels, []string{"needs, triage 新"}) {
			t.Errorf("labels = %q", issue.Labels)
		}
	}
}

func TestIssueMilestoneAndAssignees(t *testing.T) {
	h, session := openIssueFields(t)
	h.click(t, "Choose a milestone")
	h.pickerReady(t)
	issueShot(t, h, "issue-milestone")
	h.click(t, "v1.53")
	h.click(t, "No milestone")
	if now := h.app.picker.now; len(now) != 1 || now[0].key != "" {
		t.Fatalf("chosen = %+v", now)
	}
	h.click(t, "Save")
	h.waitFor(t, "the milestone", func() bool { return !h.app.picker.open && !h.app.issues.reading })
	h.refresh()

	h.click(t, "Choose assignees")
	h.pickerReady(t)
	h.click(t, "Sam Lee")
	issueShot(t, h, "issue-assignees")
	h.click(t, "Save")
	h.waitFor(t, "the assignees", func() bool { return !h.app.picker.open && !h.app.issues.reading })
	want := []string{`PATCH repos/{owner}/{repo}/issues/12 {"milestone":null}`, `POST repos/{owner}/{repo}/issues/12/assignees {"assignees":["sam"]}`}
	if got := session.requests(); !slices.Equal(got, want) {
		t.Errorf("sent %q, want %q", got, want)
	}
}

func TestIssueFieldsOfAnotherIssueAreLeftAlone(t *testing.T) {
	h, session := openIssueFields(t)
	h.app.chooseIssueField(issueLabels)
	h.pickerReady(t)
	h.click(t, "wontfix")
	// The page behind has gone on to another issue.
	h.app.chooseIssueRow(1)
	h.waitFor(t, "the other issue", func() bool { return h.app.issues.detail != nil && h.app.issues.detail.Issue.Number == 11 })
	h.app.acceptPicker()
	if h.app.picker.sending || h.app.picker.sendErr == "" || len(session.requests()) != 0 {
		t.Fatalf("sent %q, says %q", session.requests(), h.app.picker.sendErr)
	}

	// The answer to a dialog that was closed does not touch the next one.
	h.app.closePicker()
	session.gate = make(chan struct{})
	h.app.chooseIssueRow(0)
	h.waitFor(t, "the first issue", func() bool { return h.app.issues.detail != nil && h.app.issues.detail.Issue.Number == 12 })
	h.app.chooseIssueField(issueLabels)
	h.pickerReady(t)
	h.click(t, "needs, triage 新")
	h.app.acceptPicker()
	h.app.closePicker()
	h.app.chooseIssueRow(1)
	h.app.openPicker(pickerRequest{icon: personIcon, title: "Choose labels", search: "Search labels", none: "No labels found", save: "Save",
		read: func(context.Context, string) ([]pickItem, bool, error) { return nil, false, nil }})
	close(session.gate)
	h.waitFor(t, "the change", func() bool { return len(session.requests()) == 1 && h.app.issues.busy == "" })
	if !h.app.picker.open {
		t.Error("another dialog was closed")
	}
	h.waitFor(t, "the second issue", func() bool { return h.app.issues.detail != nil && !h.app.issues.reading })
	if got := h.app.issues.detail.Issue.Number; got != 11 {
		t.Errorf("issue %d is on screen", got)
	}
}

func TestIssueFieldCommandsAndReadOnly(t *testing.T) {
	h, _ := openIssueFields(t)
	ctx := commandContext{App: h.app}
	for _, id := range []commandID{"issues/labels", "issues/assignees", "issues/milestone"} {
		spec := paletteSpec(t, id)
		if state := spec.resolve(ctx); !state.Enabled {
			t.Fatalf("%s is off: %q", id, state.DisabledReason)
		}
		spec.Run(ctx)
		if !h.app.picker.open {
			t.Errorf("%s opened nothing", id)
		}
		h.app.closePicker()
	}
	h.app.issues.readOnly = forge.HintGiteaNoIssues
	h.refresh()
	if state := paletteSpec(t, "issues/labels").resolve(ctx); state.Enabled || state.DisabledReason == "" {
		t.Errorf("a read-only token: %+v", state)
	}
	if _, ok := h.tester.Find("Choose labels"); ok {
		t.Error("a read-only token has the button")
	}
	h.app.chooseIssueField(issueLabels)
	if h.app.picker.open {
		t.Error("a read-only token opened the choice")
	}
}

func TestNewIssueSetsItsFields(t *testing.T) {
	h, session := openIssueFields(t)
	h.app.openNewIssue()
	h.app.issues.newTitle = "With everything"
	h.app.chooseNewIssueField(issueLabels)
	h.pickerReady(t)
	h.click(t, "needs, triage 新")
	h.click(t, "Save")
	h.app.chooseNewIssueField(issueMilestone)
	h.pickerReady(t)
	h.click(t, "v1.53")
	h.click(t, "Save")
	issueShot(t, h, "issue-new-fields")
	if !h.app.issues.creating || h.app.picker.open {
		t.Fatal("the new-issue dialog did not stay under the choice")
	}
	// The smallest window still has the button.
	h.tester.Resize(720, 480)
	h.refresh()
	issueShot(t, h, "issue-new-fields-low")
	h.click(t, "Create issue")
	h.waitFor(t, "the new issue", func() bool {
		made, ok := h.app.selectedIssue()
		return ok && made.Number == 14 && !h.app.issues.loading
	})
	want := []string{`POST repos/{owner}/{repo}/issues/14/labels {"labels":["needs, triage 新"]}`, `PATCH repos/{owner}/{repo}/issues/14 {"milestone":5}`}
	if got := session.requests(); !slices.Equal(got, want) {
		t.Errorf("sent %q, want %q", got, want)
	}
	if h.app.issues.newFields[issueLabels] != nil {
		t.Error("the next issue begins with the last one's labels")
	}
	// The fake left the milestone out, which is told, and not as a failure to
	// create the issue.
	if h.app.issues.creating || h.app.issues.createErr != "" {
		t.Errorf("creating %v: %q", h.app.issues.creating, h.app.issues.createErr)
	}
}

func TestSameIssueFields(t *testing.T) {
	issue := forge.Issue{Labels: []string{"b", "a"}, Assignees: []forge.Person{{Username: "x"}, {Username: "y"}}, Milestone: "v1", UpdatedAt: time.Now()}
	same := forge.Issue{Labels: []string{"a", "b"}, Assignees: []forge.Person{{Username: "y"}, {Username: "x"}}, Milestone: "v1"}
	if !sameIssueFields(issue, same) {
		t.Error("another order is no change")
	}
	same.Labels = []string{"a"}
	if sameIssueFields(issue, same) {
		t.Error("a label less is a change")
	}
}
