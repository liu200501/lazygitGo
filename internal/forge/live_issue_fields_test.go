package forge_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
)

// TestLiveIssueFields sets, changes and clears the labels, assignees and
// milestone of an issue of its own. The labels and the milestone it needs are
// made once and stay in the project.
func TestLiveIssueFields(t *testing.T) {
	for _, target := range liveTargets(t) {
		if !forge.HasIssues(forge.Provider(target.Provider)) {
			continue
		}
		t.Run(target.Name, func(t *testing.T) { openLive(t, target).issueFields() })
	}
}

func (l *live) issueFields() {
	client := forge.NewIssueClient(l.session.(forge.CommandRunner))
	names := []string{"live area/ui 新", "live second?"}
	if l.provider() == forge.Gitea {
		// The others have no comma in a name.
		names[1] = "live, second?"
	}
	const milestoneTitle = "Live fields 里程碑"
	runner := l.session.(forge.CommandRunner)
	tool, err := runner.PullRequestTool(l.ctx)
	l.must("find the tool", err)
	base := map[string]string{"gh": "repos/{owner}/{repo}", "glab": "projects/:fullpath", "gitea": "{repository}"}[tool]
	create := func(what string, fields [][2]string) {
		args := []string{"api", "--method", "POST", base + "/" + what}
		if tool == "gitea" {
			var body []string
			for _, field := range fields {
				body = append(body, fmt.Sprintf("%q:%q", field[0], field[1]))
			}
			args = append(args, "--body", "{"+strings.Join(body, ",")+"}")
		} else {
			for _, field := range fields {
				args = append(args, "--raw-field", field[0]+"="+field[1])
			}
		}
		_, err := runner.RunHostingCommand(l.ctx, tool, args)
		l.must("create "+what, err)
	}
	color := "#d73a4a"
	if tool == "gh" {
		color = "d73a4a"
	}
	labels, err := client.IssueLabels(l.ctx)
	l.must("list the labels", err)
	for _, name := range names {
		if !slices.ContainsFunc(labels, func(label forge.ProjectLabel) bool { return label.Name == name }) {
			create("labels", [][2]string{{"name", name}, {"color", color}})
		}
	}
	var milestone forge.Milestone
	find := func() bool {
		milestones, err := client.IssueMilestones(l.ctx)
		l.must("list the milestones", err)
		at := slices.IndexFunc(milestones, func(m forge.Milestone) bool { return m.Title == milestoneTitle })
		if at >= 0 {
			milestone = milestones[at]
		}
		return at >= 0
	}
	if !find() {
		create("milestones", [][2]string{{"title", milestoneTitle}})
		l.eventually("listing the milestone", func() (bool, string) { return find(), "not listed" })
	}
	l.eventually("listing the labels", func() (bool, string) {
		labels, err := client.IssueLabels(l.ctx)
		l.must("list the labels", err)
		found := 0
		for _, label := range labels {
			if slices.Contains(names, label.Name) && strings.EqualFold(label.Style.Color, "#d73a4a") {
				found++
			}
		}
		return found == len(names), fmt.Sprintf("%+v", labels)
	})

	issue, err := client.CreateIssue(l.ctx, "Live issue fields "+l.stamp, "")
	l.must("create an issue", err)
	defer func() { l.must("close the issue", client.SetIssueOpen(l.ctx, issue, false)) }()
	about, err := client.GetIssue(l.ctx, issue)
	l.must("read the issue", err)
	candidates, _, err := client.IssueAssignees(l.ctx, about.Viewer)
	l.must("list the people", err)
	at := slices.IndexFunc(candidates, func(p forge.Person) bool { return strings.EqualFold(p.Username, about.Viewer) })
	if at < 0 {
		l.Fatalf("%q is not among %+v", about.Viewer, candidates)
	}
	me := candidates[at : at+1]

	edit := func(what string, change forge.IssueChange, want []string, assigned int, milestoneID string) {
		l.Helper()
		if err := client.EditIssue(l.ctx, issue, change); err != nil {
			l.Errorf("%s: %v", what, err)
			return
		}
		l.eventually(what, func() (bool, string) {
			detail, err := client.GetIssue(l.ctx, issue)
			l.must("read the issue", err)
			now := detail.Issue
			return slices.Equal(slices.Sorted(slices.Values(now.Labels)), slices.Sorted(slices.Values(want))) &&
				len(now.Assignees) == assigned && now.MilestoneID == milestoneID, fmt.Sprintf("%+v", now)
		})
	}
	edit("setting everything", forge.IssueChange{AddLabels: names[:1], AddAssignees: me, Milestone: &milestone}, names[:1], 1, milestone.ID)
	edit("adding a label", forge.IssueChange{AddLabels: names[1:]}, names, 1, milestone.ID)
	edit("removing a label", forge.IssueChange{RemoveLabels: names[:1]}, names[1:], 1, milestone.ID)
	edit("removing a label that is off", forge.IssueChange{RemoveLabels: names[:1]}, names[1:], 1, milestone.ID)
	edit("clearing everything", forge.IssueChange{RemoveLabels: names[1:], RemoveAssignees: me, Milestone: &forge.Milestone{}}, nil, 0, "")
	if err := client.EditIssue(l.ctx, issue, forge.IssueChange{AddLabels: []string{"live never made " + l.stamp}}); err != forge.ErrLabelGone {
		l.Errorf("a label that does not exist: %v", err)
	}
}
