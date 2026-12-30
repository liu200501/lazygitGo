package forge

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type gitlabAdapter struct{ c *cliClient }

const gitlabProject = "projects/:fullpath"

// gitlabDeveloper is the lowest access level that may change merge requests.
const gitlabDeveloper = 30

type gitlabProjectSettings struct {
	Path          string `json:"path_with_namespace"`
	DefaultBranch string `json:"default_branch"`
	// MergeMethod is merge, rebase_merge or ff.
	MergeMethod string `json:"merge_method"`
	// SquashOption is never, always, default_on or default_off.
	SquashOption string `json:"squash_option"`
	Archived     bool   `json:"archived"`
	ID           int64  `json:"id"`
	URL          string `json:"web_url"`
	// Requests says who can use merge requests: disabled, private or enabled.
	Requests string `json:"merge_requests_access_level"`
	// Template is the description each merge request begins with; only paid
	// plans have one.
	Template string `json:"merge_requests_template"`
	Parent   struct {
		Path string `json:"path_with_namespace"`
	} `json:"forked_from_project"`
	Permissions struct {
		Project *gitlabAccess `json:"project_access"`
		Group   *gitlabAccess `json:"group_access"`
	} `json:"permissions"`
}

type gitlabAccess struct {
	Level int `json:"access_level"`
}

type gitlabState struct {
	State         string `json:"state"`
	Draft         bool   `json:"draft"`
	Title         string `json:"title"`
	MergeStatus   string `json:"detailed_merge_status"`
	SHA           string `json:"sha"`
	RemoveBranch  bool   `json:"force_remove_source_branch"`
	SourceProject int    `json:"source_project_id"`
	TargetProject int    `json:"target_project_id"`
	SourceBranch  string `json:"source_branch"`
	Author        struct {
		Username string `json:"username"`
	} `json:"author"`
	User struct {
		CanMerge bool `json:"can_merge"`
	} `json:"user"`
	// Behind counts the commits of the target the branch does not have.
	Behind int  `json:"diverged_commits_count"`
	Locked bool `json:"discussion_locked"`
	// AutoMerge is set while GitLab waits to merge it.
	AutoMerge bool `json:"merge_when_pipeline_succeeds"`
	Pipeline  *struct {
		Status string `json:"status"`
	} `json:"head_pipeline"`
}

type gitlabApprovalState struct {
	CanApprove  bool `json:"user_can_approve"`
	HasApproved bool `json:"user_has_approved"`
}

func (a gitlabAdapter) get(ctx context.Context, endpoint string, out any) error {
	return a.c.run(ctx, "glab", []string{"api", endpoint}, out)
}

func gitlabRequestPath(number int) string {
	return fmt.Sprintf("%s/merge_requests/%d", gitlabProject, number)
}

func (a gitlabAdapter) standing(ctx context.Context, request ChangeRequest) (Standing, error) {
	var project gitlabProjectSettings
	var merge gitlabState
	var viewer gitlabUser
	var read gitlabApprovalState
	path, noApprovals := gitlabRequestPath(request.Number), false
	err := atOnce(
		func() error { return a.get(ctx, gitlabProject, &project) },
		func() error { return a.get(ctx, path+"?include_diverged_commits_count=true", &merge) },
		func() error { return a.get(ctx, "user", &viewer) },
		func() error {
			noApprovals = a.get(ctx, path+"/approvals", &read) != nil
			return nil
		},
	)
	if err != nil {
		return Standing{}, err
	}
	// Some servers have no approvals; then approving is left to the server.
	var approvals *gitlabApprovalState
	view := a.view(ctx, project.Path, request.Number)
	if !noApprovals {
		approvals = &read
		// The approvals say no for an author even where the project lets
		// authors approve, and the server would accept.
		approvals.CanApprove = read.CanApprove || view != nil && view.Permissions.CanApprove
	}
	standing := gitlabStanding(project, merge, approvals, viewer.Username)
	if standing.ReadOnly == "" {
		standing.addGitLabView(view, project, merge, viewer.Username)
	}
	standing.Viewer, standing.ViewerAvatar = viewer.Username, safeWebURL(viewer.AvatarURL)
	return standing, nil
}

// gitlabView is what GitLab's own page asks about who reads a merge request.
type gitlabView struct {
	Permissions struct {
		CanApprove bool `json:"canApprove"`
		Update     bool `json:"updateMergeRequest"`
		Push       bool `json:"pushToSourceBranch"`
		Note       bool `json:"createNote"`
	} `json:"userPermissions"`
	Reviewers struct {
		Nodes []struct {
			Username string `json:"username"`
			Part     struct {
				State string `json:"reviewState"`
			} `json:"mergeRequestInteraction"`
		} `json:"nodes"`
	} `json:"reviewers"`
}

// view is nil where the server is too old to answer.
func (a gitlabAdapter) view(ctx context.Context, project string, number int) *gitlabView {
	if project == "" {
		return nil
	}
	var answer struct {
		Project struct {
			MergeRequest *gitlabView `json:"mergeRequest"`
		} `json:"project"`
	}
	const query = "query($project:ID!,$number:String!){project(fullPath:$project){mergeRequest(iid:$number){userPermissions{canApprove updateMergeRequest pushToSourceBranch createNote} reviewers(first:100){nodes{username mergeRequestInteraction{reviewState}}}}}}"
	if a.graphql(ctx, project, number, query, &answer) != nil {
		return nil
	}
	return answer.Project.MergeRequest
}

// addGitLabView adds the offers that depend on more than the account's role in
// the project, and corrects those that were only read from it.
func (s *Standing) addGitLabView(view *gitlabView, project gitlabProjectSettings, merge gitlabState, viewer string) {
	developer := project.level() >= gitlabDeveloper
	own := viewer != "" && strings.EqualFold(viewer, merge.Author.Username)
	if view == nil {
		view = &gitlabView{}
		view.Permissions.Update, view.Permissions.Note = developer || own, true
		view.Permissions.Push = developer && merge.SourceProject == merge.TargetProject
	}
	add := func(kind ActionKind, blocked string) {
		if _, there := s.Offer(kind); !there {
			s.Offers = append(s.Offers, Offer{kind, blocked})
		}
	}
	if !view.Permissions.Note {
		for i, offer := range s.Offers {
			switch offer.Kind {
			case ActionComment, ActionReply, ActionLineComment:
				s.Offers[i].Blocked = BlockedNoComment
				if merge.Locked {
					s.Offers[i].Blocked = BlockedLocked
				}
			}
		}
	}
	if view.Permissions.Update {
		add(ActionEdit, "")
		add(ActionResolve, "")
	}
	if merge.State == "merged" {
		return
	}
	if merge.State != "opened" {
		if view.Permissions.Update {
			add(ActionReopen, "")
		}
		return
	}
	if view.Permissions.Update {
		add(ActionReviewers, "")
		add(ActionClose, "")
		if merge.Draft {
			add(ActionReady, "")
		} else {
			add(ActionDraft, "")
		}
	}
	for _, reviewer := range view.Reviewers.Nodes {
		if s.Verdict == "" && reviewer.Username == viewer && reviewer.Part.State == "REQUESTED_CHANGES" {
			s.Verdict = VerdictChanges
		}
	}
	if s.Verdict != "" {
		add(ActionWithdraw, "")
	}
	if view.Permissions.Push {
		add(ActionSuggestion, "")
		if merge.Behind > 0 {
			s.UpdateMethods = []MergeMethod{MergeRebase}
			add(ActionUpdateBranch, "")
		}
	}
}

// level is the account's highest access to a project.
func (p gitlabProjectSettings) level() int {
	level := 0
	for _, access := range []*gitlabAccess{p.Permissions.Project, p.Permissions.Group} {
		if access != nil {
			level = max(level, access.Level)
		}
	}
	return level
}

func gitlabStanding(project gitlabProjectSettings, merge gitlabState, approvals *gitlabApprovalState, viewer string) Standing {
	s := Standing{Head: merge.SHA, FastForward: project.MergeMethod == "ff", SeveralLines: true}
	if project.Archived {
		return Standing{Head: merge.SHA, ReadOnly: ReadOnlyArchived}
	}
	own := viewer != "" && strings.EqualFold(viewer, merge.Author.Username)
	s.CanRerun = project.level() >= gitlabDeveloper
	edit := s.CanRerun || own
	offer := func(kind ActionKind, blocked string) { s.Offers = append(s.Offers, Offer{kind, blocked}) }

	offer(ActionComment, "")
	offer(ActionReply, "")
	if edit {
		offer(ActionResolve, "")
	}
	if merge.State == "merged" {
		return s
	}
	offer(ActionLineComment, "")
	if merge.State != "opened" {
		if edit {
			offer(ActionReopen, "")
		}
		return s
	}
	switch {
	case approvals == nil:
		offer(ActionApprove, "")
		offer(ActionRequestChanges, "")
	case approvals.HasApproved:
		s.Verdict = VerdictApprove
		offer(ActionApprove, BlockedApproved)
		offer(ActionRequestChanges, "")
	case approvals.CanApprove:
		offer(ActionApprove, "")
		offer(ActionRequestChanges, "")
	case own:
		offer(ActionApprove, BlockedOwnRequest)
		offer(ActionRequestChanges, BlockedOwnChanges)
	default:
		offer(ActionApprove, BlockedNoApproval)
		offer(ActionRequestChanges, BlockedNoApproval)
	}
	if edit {
		offer(ActionClose, "")
		if merge.Draft {
			offer(ActionReady, "")
		} else {
			offer(ActionDraft, "")
		}
	}
	if !merge.User.CanMerge {
		return s
	}
	switch project.SquashOption {
	case "never":
		s.Methods = []MergeMethod{MergeCommit}
	case "always":
		s.Methods = []MergeMethod{MergeSquash}
	case "default_on":
		s.Methods = []MergeMethod{MergeSquash, MergeCommit}
	default:
		s.Methods = []MergeMethod{MergeCommit, MergeSquash}
	}
	s.CanDeleteBranch = merge.SourceProject == merge.TargetProject && merge.SourceBranch != project.DefaultBranch
	s.DeleteBranch = s.CanDeleteBranch && merge.RemoveBranch
	offer(ActionMerge, gitlabBlocked(merge))
	s.AutoMerging = merge.AutoMerge
	switch {
	case s.AutoMerging:
		offer(ActionCancelAutoMerge, "")
	case merge.pipelineRunning() && !slices.Contains([]string{BlockedDraft, BlockedConflicts, BlockedBehind}, gitlabBlocked(merge)):
		offer(ActionAutoMerge, "")
	}
	return s
}

// pipelineRunning says the request's pipeline has yet to end.
func (m gitlabState) pipelineRunning() bool {
	return m.Pipeline != nil && slices.Contains([]string{"created", "waiting_for_resource", "preparing", "pending", "running", "scheduled"}, m.Pipeline.Status)
}

func gitlabBlocked(merge gitlabState) string {
	if merge.Draft {
		return BlockedDraft
	}
	switch merge.MergeStatus {
	case "mergeable", "":
		return ""
	case "unchecked", "checking", "preparing", "approvals_syncing":
		return BlockedChecking
	case "conflict", "broken_status", "commits_status":
		return BlockedConflicts
	case "need_rebase":
		return BlockedBehind
	case "ci_must_pass", "ci_still_running":
		return BlockedPipeline
	case "discussions_not_resolved":
		return BlockedDiscussions
	case "not_approved":
		return BlockedApprovals
	case "requested_changes":
		return BlockedChanges
	}
	return BlockedRules
}

var gitlabDraftPrefix = regexp.MustCompile(`(?i)^\s*(\[draft\]|\(draft\)|draft:)\s*`)

// gitlabDraftTitle is a title with GitLab's draft marker added or removed; the
// marker is how the API sets a merge request's draft state.
func gitlabDraftTitle(title string, draft bool) string {
	for gitlabDraftPrefix.MatchString(title) {
		title = gitlabDraftPrefix.ReplaceAllString(title, "")
	}
	if draft {
		return "Draft: " + title
	}
	return title
}

func (a gitlabAdapter) perform(ctx context.Context, request ChangeRequest, action Action) error {
	path := gitlabRequestPath(request.Number)
	put := func(endpoint string, fields [][2]string) error {
		return a.c.run(ctx, "glab", writeAPIFields("PUT", endpoint, fields), nil)
	}
	switch action.Kind {
	case ActionUpdateBranch:
		var merge gitlabState
		if err := a.get(ctx, path, &merge); err != nil {
			return err
		}
		if merge.SHA != action.ExpectedHead {
			return ErrHeadMoved
		}
		return a.rebase(ctx, path)
	case ActionClose:
		return put(path, [][2]string{{"state_event", "close"}})
	case ActionReopen:
		return put(path, [][2]string{{"state_event", "reopen"}})
	case ActionReady, ActionDraft:
		// The title is read now, so an edit made meanwhile is kept.
		var merge gitlabState
		if err := a.get(ctx, path, &merge); err != nil {
			return err
		}
		return put(path, [][2]string{{"title", gitlabDraftTitle(merge.Title, action.Kind == ActionDraft)}})
	case ActionCancelAutoMerge:
		return a.c.run(ctx, "glab", []string{"api", "--method", "POST", path + "/cancel_merge_when_pipeline_succeeds"}, nil)
	case ActionMerge, ActionAutoMerge:
		if action.Method == MergeRebase {
			return Notice("GitLab rebases as the project's merge method says")
		}
		squash := action.Method == MergeSquash
		fields := [][2]string{
			{"sha", action.ExpectedHead},
			{"squash", strconv.FormatBool(squash)},
			{"should_remove_source_branch", strconv.FormatBool(action.DeleteBranch)},
		}
		if action.Message != "" {
			key := "merge_commit_message"
			if squash {
				key = "squash_commit_message"
			}
			fields = append(fields, [2]string{key, action.Message})
		}
		if action.Kind == ActionAutoMerge {
			// Asked to wait for a pipeline that has ended, GitLab merges at once.
			var merge gitlabState
			if err := a.get(ctx, path, &merge); err != nil {
				return err
			}
			if !merge.pipelineRunning() {
				return ErrNothingToWaitFor
			}
			// The second is what servers before 17.11 call the first.
			fields = append(fields, [2]string{"auto_merge", "true"}, [2]string{"merge_when_pipeline_succeeds", "true"})
		}
		return put(path+"/merge", fields)
	}
	return errors.New("unsupported action")
}

func (a gitlabAdapter) createOptions(ctx context.Context) (CreateOptions, error) {
	var project gitlabProjectSettings
	err := a.get(ctx, gitlabProject, &project)
	options := CreateOptions{DefaultTarget: project.DefaultBranch, Project: project.Path, URL: safeWebURL(project.URL),
		Parent: project.Parent.Path, Body: strings.TrimSpace(project.Template)}
	switch {
	case project.Archived:
		options.Blocked = ReadOnlyArchived
	case project.Requests == "disabled":
		options.Blocked = BlockedNoRequests
	}
	if err == nil && options.Blocked == "" {
		// Memberships do not say it: a group shared with the project counts too.
		var answer struct {
			Project *struct {
				May struct {
					Push bool `json:"pushCode"`
					Open bool `json:"createMergeRequestIn"`
				} `json:"userPermissions"`
			} `json:"project"`
		}
		const query = `query($project:ID!){project(fullPath:$project){userPermissions{pushCode createMergeRequestIn}}}`
		if a.graphql(ctx, project.Path, 0, query, &answer) == nil && answer.Project != nil {
			options.NoPush = !answer.Project.May.Push
			if !answer.Project.May.Open {
				options.Blocked = BlockedNoOpening
			}
		}
	}
	return options, err
}

func (a gitlabAdapter) create(ctx context.Context, request NewRequest) (ChangeRequest, error) {
	title := request.Title
	if request.Draft {
		title = gitlabDraftTitle(title, true)
	}
	project := gitlabProject
	fields := [][2]string{{"title", title}, {"source_branch", request.Source}, {"target_branch", request.Target}, {"description", request.Body}}
	if request.SourceProject != "" {
		// A merge request is opened from the project its branch is in.
		var target gitlabProjectSettings
		if err := a.get(ctx, gitlabProject, &target); err != nil {
			return ChangeRequest{}, err
		}
		project = "projects/" + url.PathEscape(request.SourceProject)
		fields = append(fields, [2]string{"target_project_id", strconv.FormatInt(target.ID, 10)})
	}
	args := writeAPIFields("POST", project+"/merge_requests", fields)
	var created struct {
		Number int        `json:"iid"`
		URL    string     `json:"web_url"`
		Author gitlabUser `json:"author"`
	}
	if err := a.c.run(ctx, "glab", args, &created); err != nil {
		return ChangeRequest{}, err
	}
	return ChangeRequest{Provider: GitLab, Number: created.Number, URL: safeWebURL(created.URL), Title: title,
		Author: created.Author.Username, AuthorAvatar: safeWebURL(created.Author.AvatarURL), UpdatedAt: time.Now(),
		State: StateOpen, Draft: request.Draft, SourceBranch: request.Source, TargetBranch: request.Target,
		CrossRepo: request.SourceProject != ""}, nil
}
