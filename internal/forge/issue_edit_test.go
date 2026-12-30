package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// fieldRunner is a server with labels, people, milestones and one issue.
type fieldRunner struct {
	tool    string
	answers map[string]string // by "METHOD endpoint", or its beginning
	fails   map[string]error
	writes  []string
}

func (r *fieldRunner) PullRequestTool(context.Context) (string, error) { return r.tool, nil }

func (r *fieldRunner) RunHostingCommand(ctx context.Context, tool string, args []string) (string, error) {
	return r.RunHostingInput(ctx, tool, args, "")
}

func (r *fieldRunner) RunHostingInput(_ context.Context, _ string, args []string, input string) (string, error) {
	call := "GET " + args[1]
	if args[1] == "--method" {
		call = args[2] + " " + args[3]
		if at := slices.Index(args, "--body"); at > 0 {
			input = args[at+1]
		}
		r.writes = append(r.writes, strings.TrimSpace(call+" "+input))
	}
	if err := r.fails[call]; err != nil {
		return "", err
	}
	best := ""
	for prefix := range r.answers {
		if strings.HasPrefix(call, prefix) && len(prefix) > len(best) {
			best = prefix
		}
	}
	if best == "" {
		return "", fmt.Errorf("unexpected call %s", call)
	}
	return r.answers[best], nil
}

const oddLabel = "good, first/issue: 新?"

func people(names ...string) []Person {
	var list []Person
	for i, name := range names {
		list = append(list, Person{ID: fmt.Sprint(i + 1), Username: name})
	}
	return list
}

func TestEditGitHubIssue(t *testing.T) {
	const path = "repos/{owner}/{repo}/issues/3"
	names, _ := json.Marshal(oddLabel)
	r := &fieldRunner{tool: "gh", answers: map[string]string{
		"GET repos/{owner}/{repo}/labels": `[{"name":` + string(names) + `,"color":"ff0000"}]`,
		"DELETE " + path + "/labels/":     `[]`,
		"POST " + path + "/labels":        `[{"name":` + string(names) + `}]`,
		"POST " + path + "/assignees":     `{"assignees":[{"login":"Mira"}]}`,
		"DELETE " + path + "/assignees":   `{"assignees":[{"login":"Mira"}]}`,
		"PATCH " + path:                   `{"milestone":{"id":900,"number":4,"title":"v1"}}`,
	}, fails: map[string]error{"DELETE " + path + "/labels/gone": errors.New("gh: Label does not exist (HTTP 404)")}}
	client, issue := NewIssueClient(r), Issue{Provider: GitHub, Number: 3}
	err := client.EditIssue(context.Background(), issue, IssueChange{
		AddLabels: []string{oddLabel}, RemoveLabels: []string{"gone", "a b/é,?"},
		AddAssignees: people("mira"), RemoveAssignees: people("sam"), Milestone: &Milestone{ID: "4"},
	})
	want := []string{
		"DELETE " + path + "/labels/gone",
		"DELETE " + path + "/labels/a%20b%2F%C3%A9%2C%3F",
		"POST " + path + "/labels {\"labels\":[" + string(names) + "]}",
		"DELETE " + path + `/assignees {"assignees":["sam"]}`,
		"POST " + path + `/assignees {"assignees":["mira"]}`,
		"PATCH " + path + ` {"milestone":4}`,
	}
	if err != nil || !slices.Equal(r.writes, want) {
		t.Fatalf("err %v, wrote\n%s\nwant\n%s", err, strings.Join(r.writes, "\n"), strings.Join(want, "\n"))
	}

	// Taking the milestone off sends null, and is checked too: GitHub ignores
	// what the account may not set.
	r.writes = nil
	if err := client.EditIssue(context.Background(), issue, IssueChange{Milestone: &Milestone{}}); !errors.Is(err, ErrIssueNotTaken) {
		t.Errorf("a milestone that stayed: %v", err)
	}
	if want := "PATCH " + path + ` {"milestone":null}`; len(r.writes) != 1 || r.writes[0] != want {
		t.Errorf("wrote %q, want %q", r.writes, want)
	}
	r.answers["PATCH "+path] = `{"milestone":null}`
	if err := client.EditIssue(context.Background(), issue, IssueChange{Milestone: &Milestone{}}); err != nil {
		t.Error(err)
	}
	if err := client.EditIssue(context.Background(), issue, IssueChange{AddAssignees: people("nobody")}); !errors.Is(err, ErrIssueNotTaken) {
		t.Errorf("an assignee that was left out: %v", err)
	}

	// Such a name would be the path of all labels.
	r.writes = nil
	if err := client.EditIssue(context.Background(), issue, IssueChange{RemoveLabels: []string{".."}}); err == nil || len(r.writes) != 0 {
		t.Errorf("err %v, wrote %q", err, r.writes)
	}
}

func TestEditIssueRefusesALabelThatIsGone(t *testing.T) {
	for tool, provider := range map[string]Provider{"gh": GitHub, "glab": GitLab, giteaTool: Gitea} {
		r := &fieldRunner{tool: tool, answers: map[string]string{"GET ": `[{"id":1,"name":"bug"}]`}}
		err := NewIssueClient(r).EditIssue(context.Background(), Issue{Provider: provider, Number: 3}, IssueChange{AddLabels: []string{"bug", "Bug"}})
		if !errors.Is(err, ErrLabelGone) || len(r.writes) != 0 {
			t.Errorf("%s: err %v, wrote %q", tool, err, r.writes)
		}
	}
}

func TestEditIssueGoesOnAfterAFailureAndSaysWhatIsMissing(t *testing.T) {
	const path = "repos/{owner}/{repo}/issues/3"
	r := &fieldRunner{tool: "gh", answers: map[string]string{"PATCH " + path: `{"milestone":{"number":4}}`},
		fails: map[string]error{"POST " + path + "/assignees": errors.New("gh: Must have triage access (HTTP 403)")}}
	err := NewIssueClient(r).EditIssue(context.Background(), Issue{Provider: GitHub, Number: 3}, IssueChange{AddAssignees: people("mira"), Milestone: &Milestone{ID: "4"}})
	var known *AccessError
	if !errors.As(err, &known) || known.Hint != HintIssueFieldsNoAccess {
		t.Errorf("err = %v", err)
	}
	if len(r.writes) != 2 {
		t.Errorf("wrote %q", r.writes)
	}
}

func TestEditGitLabIssue(t *testing.T) {
	const path = "projects/:fullpath/issues/3"
	r := &fieldRunner{tool: "glab", answers: map[string]string{
		"GET projects/:fullpath/labels": `[{"id":1,"name":"to do 新"},{"id":2,"name":"kind::bug"}]`,
		"GET " + path:                   `{"iid":3,"assignees":[{"id":1,"username":"mira"},{"id":7,"username":"new-one"}]}`,
		"PUT " + path:                   `{"iid":3,"labels":["to do 新","kind::bug"],"assignees":[{"id":7,"username":"new-one"},{"id":9,"username":"sam"}],"milestone":{"id":55,"iid":1,"title":"v1"}}`,
	}}
	client, issue := NewIssueClient(r), Issue{Provider: GitLab, Number: 3}
	edit := func(change IssueChange) (map[string]any, error) {
		r.writes = nil
		err := client.EditIssue(context.Background(), issue, change)
		var body map[string]any
		if len(r.writes) == 1 {
			_ = json.Unmarshal([]byte(strings.TrimPrefix(r.writes[0], "PUT "+path+" ")), &body)
		}
		return body, err
	}
	// new-one was assigned by someone else after the page was read, and stays.
	body, err := edit(IssueChange{AddLabels: []string{"to do 新", "kind::bug"}, RemoveLabels: []string{"old"},
		AddAssignees: []Person{{ID: "9", Username: "sam"}}, RemoveAssignees: people("mira"), Milestone: &Milestone{ID: "55"}})
	if err != nil || body["add_labels"] != "to do 新,kind::bug" || body["remove_labels"] != "old" ||
		fmt.Sprint(body["assignee_ids"]) != "[7 9]" || body["milestone_id"] != 55.0 {
		t.Fatalf("err %v, body %v", err, body)
	}

	// The free plan keeps one.
	r.answers["PUT "+path] = `{"assignees":[{"id":1,"username":"mira"}]}`
	if _, err := edit(IssueChange{AddAssignees: []Person{{ID: "9", Username: "sam"}}}); !errors.Is(err, ErrAssigneeNotTaken) {
		t.Errorf("one assignee of two: %v", err)
	}

	r.answers["GET "+path] = `{"assignees":[{"id":1,"username":"mira"}]}`
	r.answers["PUT "+path] = `{"assignees":[],"milestone":null}`
	body, err = edit(IssueChange{RemoveAssignees: people("mira"), Milestone: &Milestone{}})
	if err != nil || fmt.Sprint(body["assignee_ids"]) != "[0]" || body["milestone_id"] != 0.0 {
		t.Errorf("clearing: err %v, body %v", err, body)
	}

	if body, err := edit(IssueChange{RemoveLabels: []string{"a,b"}}); err == nil || body != nil {
		t.Errorf("a comma would name two labels: err %v, body %v", err, body)
	}
}

func TestEditGiteaIssue(t *testing.T) {
	const path = "{repository}/issues/3"
	r := &fieldRunner{tool: giteaTool, answers: map[string]string{
		"GET {repository}/labels":      `[{"id":5,"name":"a, b 新"},{"id":6,"name":"old","is_archived":true}]`,
		"GET orgs/{owner}/labels":      `[{"id":70,"name":"shared"},{"id":71,"name":"a, b 新"}]`,
		"GET " + path:                  `{"number":3,"labels":[{"id":8,"name":"gone here"},{"id":9,"name":"kept"}],"assignees":[{"login":"mira"},{"login":"new-one"}]}`,
		"DELETE " + path + "/labels/8": ``,
		"POST " + path + "/labels":     `[{"id":5,"name":"a, b 新"},{"id":70,"name":"shared"}]`,
		"PATCH " + path:                `{"assignees":[{"login":"new-one"},{"login":"sam"}],"milestone":{"id":12,"title":"v1"}}`,
	}}
	client, issue := NewIssueClient(r), Issue{Provider: Gitea, Number: 3}
	err := client.EditIssue(context.Background(), issue, IssueChange{
		AddLabels: []string{"a, b 新", "shared"}, RemoveLabels: []string{"gone here", "already off"},
		AddAssignees: people("sam"), RemoveAssignees: people("Mira"), Milestone: &Milestone{ID: "12"},
	})
	want := []string{"DELETE " + path + "/labels/8", "POST " + path + `/labels {"labels":[5,70]}`,
		"PATCH " + path + ` {"assignees":["new-one","sam"]}`, "PATCH " + path + ` {"milestone":12}`}
	if err != nil || !slices.Equal(r.writes, want) {
		t.Fatalf("err %v, wrote\n%s", err, strings.Join(r.writes, "\n"))
	}

	r.writes = nil
	r.answers["PATCH "+path] = `{"assignees":null,"milestone":null}`
	err = client.EditIssue(context.Background(), issue, IssueChange{RemoveAssignees: people("mira", "new-one"), Milestone: &Milestone{}})
	want = []string{"PATCH " + path + ` {"assignees":[]}`, "PATCH " + path + ` {"milestone":0}`}
	if err != nil || !slices.Equal(r.writes, want) {
		t.Errorf("clearing: err %v, wrote %q", err, r.writes)
	}
}

func TestIssueChoicesAreReadWhole(t *testing.T) {
	ctx := context.Background()
	// glab prints each page as a list of its own.
	r := &fieldRunner{tool: "glab", answers: map[string]string{
		"GET projects/:fullpath/labels":      `[{"name":"b","color":"#112233","text_color":"#FFFFFF"}][{"name":"A"}]`,
		"GET projects/:fullpath/milestones?": `[{"id":55,"iid":1,"title":"v1"}][{"id":56,"iid":2,"title":"v2"}]`,
	}}
	labels, err := NewIssueClient(r).IssueLabels(ctx)
	if err != nil || len(labels) != 2 || labels[0].Name != "A" || labels[1].Style != (LabelStyle{Color: "#112233", TextColor: "#FFFFFF"}) {
		t.Errorf("labels %+v, %v", labels, err)
	}
	milestones, err := NewIssueClient(r).IssueMilestones(ctx)
	if err != nil || !slices.Equal(milestones, []Milestone{{"55", "v1"}, {"56", "v2"}}) {
		t.Errorf("milestones %+v, %v", milestones, err)
	}

	page := func(from, to int) string {
		var items []string
		for n := from; n <= to; n++ {
			items = append(items, fmt.Sprintf(`{"id":%d,"name":"l%d","title":"m%d"}`, n, n, n))
		}
		return "[" + strings.Join(items, ",") + "]"
	}
	// A user's project has no organization to share labels.
	r = &fieldRunner{tool: giteaTool, answers: map[string]string{
		"GET {repository}/labels?limit=50&page=1":                page(1, 50),
		"GET {repository}/labels?limit=50&page=2":                page(51, 53),
		"GET {repository}/milestones?state=open&limit=50&page=1": page(1, 50),
		"GET {repository}/milestones?state=open&limit=50&page=2": page(51, 51),
		"GET {repository}/assignees":                             `[{"login":"mira","full_name":"Mira K"},{"login":"sam"}]`,
	}}
	labels, err = NewIssueClient(r).IssueLabels(ctx)
	if err != nil || len(labels) != 53 {
		t.Errorf("%d labels, %v", len(labels), err)
	}
	milestones, err = NewIssueClient(r).IssueMilestones(ctx)
	if err != nil || len(milestones) != 51 || milestones[50] != (Milestone{"51", "m51"}) {
		t.Errorf("%d milestones, %v", len(milestones), err)
	}
	found, more, err := NewIssueClient(r).IssueAssignees(ctx, "mira k")
	if err != nil || more || len(found) != 1 || found[0].Username != "mira" {
		t.Errorf("found %+v, %v, %v", found, more, err)
	}
}
