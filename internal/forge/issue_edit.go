package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// The labels, assignees and milestone of an issue: what a project offers, and
// changing what one issue has. Labels and people are sent as what is added and
// removed, so that someone else's change meanwhile is kept.

// ProjectLabel is a label a project defines.
type ProjectLabel struct {
	Name  string
	Style LabelStyle
	// id is what Gitea and Forgejo ask for in place of the name.
	id int64
}

// Milestone is a milestone of a project. ID is what its server asks for: the
// number on GitHub, its own key elsewhere.
type Milestone struct{ ID, Title string }

// IssueChange is what to change of an issue. A nil Milestone keeps the one it
// has, and one without an ID takes it off.
type IssueChange struct {
	AddLabels, RemoveLabels       []string
	AddAssignees, RemoveAssignees []Person
	Milestone                     *Milestone
}

// Empty says that there is nothing to change.
func (c IssueChange) Empty() bool {
	return len(c.AddLabels)+len(c.RemoveLabels)+len(c.AddAssignees)+len(c.RemoveAssignees) == 0 && c.Milestone == nil
}

// IssueEditor changes what an issue carries.
type IssueEditor interface {
	// IssueLabels are all labels of the project.
	IssueLabels(ctx context.Context) ([]ProjectLabel, error)
	// IssueAssignees are people an issue can be assigned to, those whose name
	// has text in it, and whether the server has more.
	IssueAssignees(ctx context.Context, text string) ([]Person, bool, error)
	// IssueMilestones are the project's open milestones.
	IssueMilestones(ctx context.Context) ([]Milestone, error)
	EditIssue(ctx context.Context, issue Issue, change IssueChange) error
}

// HintIssueFieldsNoAccess is for an account that may write issues, but not
// sort them.
const HintIssueFieldsNoAccess = "Your account or token is not allowed to change the labels, assignees or milestone of an issue. It needs write access to the project's issues, and at least the Triage role on GitHub or Planner on GitLab."

const (
	// ErrLabelGone refuses a label the project no longer has: GitHub and GitLab
	// would make a new one of that name.
	ErrLabelGone = Notice("The project no longer has a label you chose. Open the list again to see its labels")
	// ErrAssigneeNotTaken is a server that kept only some of the assignees.
	ErrAssigneeNotTaken = Notice("The server did not take every assignee. Its plan may allow only one for each issue")
	// ErrIssueNotTaken is an answer without the change in it: servers leave out
	// what the account may not set, and say nothing.
	ErrIssueNotTaken = Notice("The server accepted the request but did not make the whole change. Your account may need more access to the project, or its label rules do not allow it")
)

func issuePath(tool string, number int) string { return issueBase(tool) + "/" + strconv.Itoa(number) }

// issueList reads a whole list of the project.
func issueList[T any](ctx context.Context, c *cliClient, tool, endpoint string) ([]T, error) {
	var items []T
	if tool == giteaTool {
		err := c.giteaPaged(ctx, endpoint, decodeGiteaPage(&items))
		return items, err
	}
	separator := "?"
	if strings.Contains(endpoint, "?") {
		separator = "&"
	}
	data, err := c.readPages(ctx, tool, endpoint+separator+"per_page=100")
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &items); err != nil {
		return nil, fmt.Errorf("decode the hosting server's answer: %w", err)
	}
	return items, nil
}

func (c *cliClient) IssueLabels(ctx context.Context) ([]ProjectLabel, error) {
	tool, err := c.issueTool(ctx)
	if err != nil {
		return nil, err
	}
	labels, err := c.projectLabels(ctx, tool)
	return labels, Explain(err)
}

func (c *cliClient) projectLabels(ctx context.Context, tool string) ([]ProjectLabel, error) {
	type wireLabel struct {
		ID        int64  `json:"id"`
		Name      string `json:"name"`
		Color     string `json:"color"`
		TextColor string `json:"text_color"`
		Archived  bool   `json:"is_archived"`
	}
	endpoint := map[string]string{"gh": "repos/{owner}/{repo}/labels", "glab": "projects/:fullpath/labels", giteaTool: "{repository}/labels"}[tool]
	wires, err := issueList[wireLabel](ctx, c, tool, endpoint)
	if err != nil {
		return nil, err
	}
	if tool == giteaTool {
		// An organization shares labels with its projects. A user has none, and
		// a token may not be allowed to read them.
		shared, err := issueList[wireLabel](ctx, c, tool, "orgs/{owner}/labels")
		if err == nil {
			wires = append(wires, shared...)
		} else if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	var labels []ProjectLabel
	seen := map[string]bool{}
	for _, wire := range wires {
		if wire.Name == "" || wire.Archived || seen[wire.Name] {
			continue
		}
		seen[wire.Name] = true
		label := ProjectLabel{Name: wire.Name, id: wire.ID}
		if wire.Color != "" {
			label.Style = LabelStyle{Color: "#" + strings.TrimPrefix(wire.Color, "#"), TextColor: wire.TextColor}
		}
		labels = append(labels, label)
	}
	slices.SortFunc(labels, func(x, y ProjectLabel) int { return strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name)) })
	return labels, nil
}

func (c *cliClient) IssueAssignees(ctx context.Context, text string) ([]Person, bool, error) {
	tool, err := c.issueTool(ctx)
	if err != nil {
		return nil, false, err
	}
	text = strings.TrimSpace(text)
	var people []Person
	more := false
	switch tool {
	case "gh":
		people, more, err = githubAdapter{c}.reviewerCandidates(ctx, ChangeRequest{}, text)
		people = slices.DeleteFunc(people, func(p Person) bool { return p.Team })
	case "glab":
		people, more, err = gitlabAdapter{c}.reviewerCandidates(ctx, ChangeRequest{}, text)
	default:
		// Its answer holds everyone.
		var users []giteaUser
		err = c.run(ctx, tool, []string{"api", "{repository}/assignees"}, &users)
		for _, user := range users {
			people = append(people, user.person())
		}
		people = matching(people, text)
	}
	if err != nil {
		return nil, false, Explain(err)
	}
	return people, more, nil
}

func (c *cliClient) IssueMilestones(ctx context.Context) ([]Milestone, error) {
	tool, err := c.issueTool(ctx)
	if err != nil {
		return nil, err
	}
	endpoint := map[string]string{
		"gh":      "repos/{owner}/{repo}/milestones?state=open",
		"glab":    "projects/:fullpath/milestones?state=active&include_ancestors=true",
		giteaTool: "{repository}/milestones?state=open",
	}[tool]
	wires, err := issueList[issueMilestone](ctx, c, tool, endpoint)
	if err != nil {
		return nil, Explain(err)
	}
	var milestones []Milestone
	for _, wire := range wires {
		if id := wire.key(toolProvider(tool)); id != "" {
			milestones = append(milestones, Milestone{ID: id, Title: wire.Title})
		}
	}
	return milestones, nil
}

func (c *cliClient) EditIssue(ctx context.Context, issue Issue, change IssueChange) error {
	if change.Empty() {
		return nil
	}
	tool, err := c.issueToolFor(ctx, issue)
	if err != nil {
		return err
	}
	milestone := int64(0)
	if change.Milestone != nil && change.Milestone.ID != "" {
		if milestone, err = strconv.ParseInt(change.Milestone.ID, 10, 64); err != nil || milestone <= 0 {
			return errors.New("the milestone is not known")
		}
	}
	// What is added has to exist: the list may have been read a while ago.
	var labels []ProjectLabel
	if len(change.AddLabels) > 0 {
		if labels, err = c.projectLabels(ctx, tool); err != nil {
			return Explain(err)
		}
		for _, name := range change.AddLabels {
			if !slices.ContainsFunc(labels, func(l ProjectLabel) bool { return l.Name == name }) {
				return ErrLabelGone
			}
		}
	}
	switch tool {
	case "gh":
		err = c.editGitHubIssue(ctx, issue.Number, change, milestone)
	case "glab":
		err = c.editGitLabIssue(ctx, issue.Number, change, milestone)
	default:
		err = c.editGiteaIssue(ctx, issue.Number, change, milestone, labels)
	}
	if accessForbidden(err) {
		return explain(err, HintIssueFieldsNoAccess, "")
	}
	return c.explainWrite(ctx, toolProvider(tool), err)
}

// everyStep runs every step, though one fails, and returns the first failure: a
// person that cannot be assigned does not cost the milestone.
func everyStep(steps ...func() error) error {
	var failed error
	for _, step := range steps {
		if err := step(); err != nil && failed == nil {
			failed = err
		}
	}
	return failed
}

// changedAs says whether a list has all that was added and nothing that was
// removed.
func changedAs(have, added, removed []string) bool {
	return !slices.ContainsFunc(added, func(name string) bool { return !slices.Contains(have, name) }) &&
		!slices.ContainsFunc(removed, func(name string) bool { return slices.Contains(have, name) })
}

// checkPeople compares the issue a server answered with to the change of its
// assignees.
func (c IssueChange) checkPeople(now Issue) error {
	// Servers may answer a username in other letters.
	named := func(people []Person) []string {
		names := usernames(people)
		for i := range names {
			names[i] = strings.ToLower(names[i])
		}
		return names
	}
	listed, removed := named(now.Assignees), named(c.RemoveAssignees)
	if changedAs(listed, named(c.AddAssignees), removed) {
		return nil
	}
	if now.Provider == GitLab && len(listed) > 0 && changedAs(listed, nil, removed) {
		return ErrAssigneeNotTaken
	}
	return ErrIssueNotTaken
}

func (c IssueChange) checkMilestone(now Issue) error {
	if c.Milestone != nil && c.Milestone.ID != now.MilestoneID {
		return ErrIssueNotTaken
	}
	return nil
}

func (c *cliClient) editGitHubIssue(ctx context.Context, number int, change IssueChange, milestone int64) error {
	path := issuePath("gh", number)
	people := func(method string, names []Person, check IssueChange) func() error {
		return func() error {
			if len(names) == 0 {
				return nil
			}
			var now githubIssue
			if err := c.sendJSON(ctx, "gh", method, path+"/assignees", map[string]any{"assignees": usernames(names)}, &now); err != nil {
				return err
			}
			return check.checkPeople(now.issue())
		}
	}
	return everyStep(
		func() error {
			for _, name := range change.RemoveLabels {
				if strings.Trim(name, ".") == "" {
					// Such a path would name the whole list.
					return errors.New("this label can only be removed on GitHub's own page")
				}
				_, err := c.runner.RunHostingCommand(ctx, "gh", []string{"api", "--method", http.MethodDelete, path + "/labels/" + url.PathEscape(name)})
				if err != nil && !strings.Contains(strings.ToLower(err.Error()), "label does not exist") {
					return err
				}
			}
			return nil
		},
		func() error {
			if len(change.AddLabels) == 0 {
				return nil
			}
			var now []giteaLabel
			if err := c.sendJSON(ctx, "gh", http.MethodPost, path+"/labels", map[string]any{"labels": change.AddLabels}, &now); err != nil {
				return err
			}
			if !changedAs(labelNames(now), change.AddLabels, nil) {
				return ErrIssueNotTaken
			}
			return nil
		},
		people(http.MethodDelete, change.RemoveAssignees, IssueChange{RemoveAssignees: change.RemoveAssignees}),
		people(http.MethodPost, change.AddAssignees, IssueChange{AddAssignees: change.AddAssignees}),
		func() error {
			if change.Milestone == nil {
				return nil
			}
			var number any
			if milestone > 0 {
				number = milestone
			}
			var now githubIssue
			if err := c.sendJSON(ctx, "gh", http.MethodPatch, path, map[string]any{"milestone": number}, &now); err != nil {
				return err
			}
			return change.checkMilestone(now.issue())
		},
	)
}

func labelNames(labels []giteaLabel) []string {
	names := make([]string, len(labels))
	for i, label := range labels {
		names[i] = label.Name
	}
	return names
}

func (c *cliClient) editGitLabIssue(ctx context.Context, number int, change IssueChange, milestone int64) error {
	path, fields := issuePath("glab", number), map[string]any{}
	for field, names := range map[string][]string{"add_labels": change.AddLabels, "remove_labels": change.RemoveLabels} {
		if slices.ContainsFunc(names, func(name string) bool { return strings.Contains(name, ",") }) {
			// GitLab has no such label, and would read two of it.
			return errors.New("a GitLab label has no comma in its name")
		}
		if len(names) > 0 {
			fields[field] = strings.Join(names, ",")
		}
	}
	if len(change.AddAssignees)+len(change.RemoveAssignees) > 0 {
		var now gitlabIssue
		if err := c.run(ctx, "glab", []string{"api", path}, &now); err != nil {
			return err
		}
		ids := []int64{}
		for _, person := range change.assignees(now.issue().Assignees) {
			id, err := strconv.ParseInt(person.ID, 10, 64)
			if err != nil || id <= 0 {
				return errors.New("GitLab did not say who " + person.Username + " is")
			}
			ids = append(ids, id)
		}
		if len(ids) == 0 {
			ids = append(ids, 0)
		}
		fields["assignee_ids"] = ids
	}
	if change.Milestone != nil {
		fields["milestone_id"] = milestone
	}
	var answer gitlabIssue
	if err := c.sendJSON(ctx, "glab", http.MethodPut, path, fields, &answer); err != nil {
		return err
	}
	now := answer.issue()
	if !changedAs(now.Labels, change.AddLabels, change.RemoveLabels) {
		return ErrIssueNotTaken
	}
	return everyStep(func() error { return change.checkPeople(now) }, func() error { return change.checkMilestone(now) })
}

// assignees applies the change to those an issue has now, for a server that
// takes only the whole list.
func (c IssueChange) assignees(now []Person) []Person {
	among := func(people []Person, one Person) bool {
		return slices.ContainsFunc(people, func(p Person) bool { return strings.EqualFold(p.Username, one.Username) })
	}
	var then []Person
	for _, person := range slices.Concat(now, c.AddAssignees) {
		if !among(c.RemoveAssignees, person) && !among(then, person) {
			then = append(then, person)
		}
	}
	return then
}

func (c *cliClient) editGiteaIssue(ctx context.Context, number int, change IssueChange, milestone int64, labels []ProjectLabel) error {
	path, a := issuePath(giteaTool, number), giteaAdapter{c}
	var before giteaIssue
	if len(change.RemoveLabels)+len(change.AddAssignees)+len(change.RemoveAssignees) > 0 {
		if err := a.get(ctx, path, &before); err != nil {
			return err
		}
	}
	return everyStep(
		func() error {
			for _, label := range before.Labels {
				if !slices.Contains(change.RemoveLabels, label.Name) {
					continue
				}
				if label.ID <= 0 {
					return errors.New("gitea: the server did not name the label")
				}
				if err := c.run(ctx, giteaTool, []string{"api", "--method", http.MethodDelete, path + "/labels/" + strconv.FormatInt(label.ID, 10)}, nil); err != nil {
					return err
				}
			}
			return nil
		},
		func() error {
			var ids []int64
			for _, label := range labels {
				if slices.Contains(change.AddLabels, label.Name) {
					ids = append(ids, label.id)
				}
			}
			if len(ids) == 0 {
				return nil
			}
			var now []giteaLabel
			if err := a.send(ctx, http.MethodPost, path+"/labels", map[string]any{"labels": ids}, &now); err != nil {
				return err
			}
			if !changedAs(labelNames(now), change.AddLabels, nil) {
				return ErrIssueNotTaken
			}
			return nil
		},
		func() error {
			if len(change.AddAssignees)+len(change.RemoveAssignees) == 0 {
				return nil
			}
			var now giteaIssue
			names := usernames(change.assignees(before.issue().Assignees))
			if err := a.send(ctx, http.MethodPatch, path, map[string]any{"assignees": names}, &now); err != nil {
				return err
			}
			return change.checkPeople(now.issue())
		},
		func() error {
			if change.Milestone == nil {
				return nil
			}
			var now giteaIssue
			if err := a.send(ctx, http.MethodPatch, path, map[string]any{"milestone": milestone}, &now); err != nil {
				return err
			}
			return change.checkMilestone(now.issue())
		},
	)
}
