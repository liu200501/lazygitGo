package forge

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type githubAdapter struct{ c *cliClient }

type githubRepoSettings struct {
	FullName      string `json:"full_name"`
	DefaultBranch string `json:"default_branch"`
	AllowMerge    bool   `json:"allow_merge_commit"`
	AllowSquash   bool   `json:"allow_squash_merge"`
	AllowRebase   bool   `json:"allow_rebase_merge"`
	AllowAuto     bool   `json:"allow_auto_merge"`
	// DeleteOnMerge means GitHub deletes merged branches by itself.
	DeleteOnMerge bool   `json:"delete_branch_on_merge"`
	Archived      bool   `json:"archived"`
	URL           string `json:"html_url"`
	Parent        struct {
		FullName string `json:"full_name"`
	} `json:"parent"`
	// Requests is nil on servers that cannot turn them off; Creation says who
	// may open one: all, or collaborators_only.
	Requests    *bool  `json:"has_pull_requests"`
	Creation    string `json:"pull_request_creation_policy"`
	Permissions struct {
		Pull   bool `json:"pull"`
		Push   bool `json:"push"`
		Triage bool `json:"triage"`
	} `json:"permissions"`
}

type githubPullState struct {
	NodeID         string `json:"node_id"`
	State          string `json:"state"`
	Draft          bool   `json:"draft"`
	Merged         bool   `json:"merged"`
	Mergeable      *bool  `json:"mergeable"`
	MergeableState string `json:"mergeable_state"`
	// Locked leaves the conversation to those with write access.
	Locked bool `json:"locked"`
	// AutoMerge is set while GitHub waits to merge it.
	AutoMerge *struct{} `json:"auto_merge"`
	User      struct {
		Login string `json:"login"`
	} `json:"user"`
	Head struct {
		SHA  string `json:"sha"`
		Ref  string `json:"ref"`
		Repo *struct {
			FullName string `json:"full_name"`
		} `json:"repo"`
	} `json:"head"`
}

func (a githubAdapter) get(ctx context.Context, endpoint string, out any) error {
	return a.c.run(ctx, "gh", []string{"api", endpoint}, out)
}

func githubPullPath(number int) string {
	return fmt.Sprintf("repos/{owner}/{repo}/pulls/%d", number)
}

// githubView is what GitHub's own page knows about who reads a request.
type githubView struct {
	Author           bool `json:"viewerDidAuthor"`
	CanUpdateBranch  bool `json:"viewerCanUpdateBranch"`
	CanApplyProposal bool `json:"viewerCanApplySuggestion"`
	BaseRef          *struct {
		Compare *struct {
			BehindBy int `json:"behindBy"`
		} `json:"compare"`
	} `json:"baseRef"`
	Reviews struct {
		Nodes []struct {
			State string `json:"state"`
			Mine  bool   `json:"viewerDidAuthor"`
		} `json:"nodes"`
	} `json:"latestOpinionatedReviews"`
}

const githubViewQuery = `query($owner:String!,$name:String!,$number:Int!,$head:String!){repository(owner:$owner,name:$name){pullRequest(number:$number){viewerDidAuthor viewerCanUpdateBranch viewerCanApplySuggestion baseRef{compare(headRef:$head){behindBy}} latestOpinionatedReviews(first:100){nodes{state viewerDidAuthor}}}}}`

func (a githubAdapter) view(ctx context.Context, number int) (*githubView, error) {
	var answer struct {
		Data struct {
			Repository struct {
				PullRequest *githubView `json:"pullRequest"`
			} `json:"repository"`
		} `json:"data"`
	}
	err := a.c.run(ctx, "gh", []string{"api", "graphql", "--field", "owner={owner}", "--field", "name={repo}",
		"--field", "number=" + strconv.Itoa(number), "--raw-field", fmt.Sprintf("head=refs/pull/%d/head", number),
		"--raw-field", "query=" + githubViewQuery}, &answer)
	return answer.Data.Repository.PullRequest, err
}

func (a githubAdapter) standing(ctx context.Context, request ChangeRequest) (Standing, error) {
	var repo githubRepoSettings
	var pull githubPullState
	var viewer githubUser
	var view *githubView
	// Read at once: the buttons wait for the slowest, not for the sum.
	err := atOnce(
		func() error { return a.get(ctx, "repos/{owner}/{repo}", &repo) },
		func() error { return a.get(ctx, githubPullPath(request.Number), &pull) },
		func() error {
			// The token of a CI job has no account, and may still write.
			if err := a.get(ctx, "user", &viewer); !accessForbidden(err) {
				return err
			}
			return nil
		},
		func() error {
			// Without it, an old server's, the rest still stands.
			view, _ = a.view(ctx, request.Number)
			return nil
		},
	)
	if err != nil {
		return Standing{}, err
	}
	standing := githubStanding(repo, pull, viewer.Login)
	if view == nil {
		same := pull.Head.Repo != nil && strings.EqualFold(pull.Head.Repo.FullName, repo.FullName)
		view = &githubView{CanApplyProposal: repo.Permissions.Push && same, CanUpdateBranch: repo.Permissions.Push && pull.MergeableState == "behind"}
	}
	standing.addGitHubView(*view, pull, repo.Permissions.Push)
	standing.Viewer, standing.ViewerAvatar = viewer.Login, safeWebURL(viewer.AvatarURL)
	return standing, nil
}

// behind says the target has commits the source branch has not.
func (v githubView) behind() bool {
	return v.BaseRef != nil && v.BaseRef.Compare != nil && v.BaseRef.Compare.BehindBy > 0
}

// addGitHubView adds the offers that depend on who reads.
func (s *Standing) addGitHubView(view githubView, pull githubPullState, push bool) {
	if s.ReadOnly != "" || pull.Merged || pull.State != "open" {
		return
	}
	for _, review := range view.Reviews.Nodes {
		if !review.Mine {
			continue
		}
		switch review.State {
		case "APPROVED":
			s.Verdict = VerdictApprove
		case "CHANGES_REQUESTED":
			s.Verdict = VerdictChanges
		}
	}
	if s.Verdict != "" && push {
		s.Offers = append(s.Offers, Offer{Kind: ActionWithdraw})
	}
	if view.CanApplyProposal {
		s.Offers = append(s.Offers, Offer{Kind: ActionSuggestion})
	}
	// GitHub says that the branch can be updated only where the project asks
	// for that; it does so for whoever can push to it.
	if view.CanUpdateBranch || view.CanApplyProposal && view.behind() {
		s.UpdateMethods = []MergeMethod{MergeCommit, MergeRebase}
		s.Offers = append(s.Offers, Offer{Kind: ActionUpdateBranch})
	}
}

func githubStanding(repo githubRepoSettings, pull githubPullState, viewer string) Standing {
	s := Standing{Head: pull.Head.SHA, CanRerun: repo.Permissions.Push, SeveralLines: true}
	if repo.Archived {
		return Standing{Head: pull.Head.SHA, ReadOnly: ReadOnlyArchived}
	}
	own := viewer != "" && strings.EqualFold(viewer, pull.User.Login)
	push := repo.Permissions.Push
	edit := push || own
	offer := func(kind ActionKind, blocked string) { s.Offers = append(s.Offers, Offer{kind, blocked}) }
	talk := ""
	if pull.Locked && !push {
		talk = BlockedLocked
	}

	offer(ActionComment, talk)
	offer(ActionReply, talk)
	if edit {
		offer(ActionResolve, "")
		offer(ActionEdit, "")
	}
	if pull.Merged {
		return s
	}
	offer(ActionLineComment, talk)
	if pull.State != "open" {
		if edit {
			offer(ActionReopen, "")
		}
		return s
	}
	if own {
		offer(ActionApprove, BlockedOwnRequest)
		offer(ActionRequestChanges, BlockedOwnChanges)
	} else {
		offer(ActionApprove, talk)
		offer(ActionRequestChanges, talk)
	}
	if push || repo.Permissions.Triage {
		offer(ActionReviewers, "")
	}
	if edit {
		offer(ActionClose, "")
		if pull.Draft {
			offer(ActionReady, "")
		} else {
			offer(ActionDraft, "")
		}
	}
	if !push {
		return s
	}
	for _, method := range []struct {
		allowed bool
		method  MergeMethod
	}{{repo.AllowMerge, MergeCommit}, {repo.AllowSquash, MergeSquash}, {repo.AllowRebase, MergeRebase}} {
		if method.allowed {
			s.Methods = append(s.Methods, method.method)
		}
	}
	if len(s.Methods) == 0 {
		return s
	}
	sameRepo := pull.Head.Repo != nil && strings.EqualFold(pull.Head.Repo.FullName, repo.FullName)
	s.CanDeleteBranch = sameRepo && !repo.DeleteOnMerge && pull.Head.Ref != repo.DefaultBranch
	blocked := ""
	switch {
	case pull.Draft:
		blocked = BlockedDraft
	case pull.Mergeable == nil:
		blocked = BlockedChecking
	case !*pull.Mergeable || pull.MergeableState == "dirty":
		blocked = BlockedConflicts
	case pull.MergeableState == "behind":
		blocked = BlockedBehind
	case pull.MergeableState == "blocked":
		blocked = BlockedRules
	}
	offer(ActionMerge, blocked)
	s.AutoMerging = pull.AutoMerge != nil
	switch {
	case s.AutoMerging:
		offer(ActionCancelAutoMerge, "")
	case repo.AllowAuto && blocked == BlockedRules:
		// GitHub refuses to wait where nothing required is missing.
		offer(ActionAutoMerge, "")
	}
	return s
}

// githubAutoMerge turns waiting to merge on or off, which only GraphQL can.
func (a githubAdapter) githubAutoMerge(ctx context.Context, request ChangeRequest, action Action) error {
	var pull githubPullState
	if err := a.get(ctx, githubPullPath(request.Number), &pull); err != nil {
		return err
	}
	args := []string{"api", "graphql", "--raw-field", "id=" + pull.NodeID}
	if action.Kind == ActionCancelAutoMerge {
		return a.c.run(ctx, "gh", append(args, "--raw-field",
			"query=mutation($id:ID!){disablePullRequestAutoMerge(input:{pullRequestId:$id}){pullRequest{number}}}"), nil)
	}
	declared, input := "$id:ID!,$method:PullRequestMergeMethod!,$head:GitObjectID!", "pullRequestId:$id,mergeMethod:$method,expectedHeadOid:$head"
	args = append(args, "--raw-field", "method="+strings.ToUpper(string(action.Method)), "--raw-field", "head="+action.ExpectedHead)
	if action.Message != "" && action.Method != MergeRebase {
		title, body, _ := strings.Cut(action.Message, "\n")
		declared += ",$title:String!,$body:String!"
		input += ",commitHeadline:$title,commitBody:$body"
		args = append(args, "--raw-field", "title="+strings.TrimSpace(title), "--raw-field", "body="+strings.TrimSpace(body))
	}
	query := fmt.Sprintf("query=mutation(%s){enablePullRequestAutoMerge(input:{%s}){pullRequest{number}}}", declared, input)
	return a.c.run(ctx, "gh", append(args, "--raw-field", query), nil)
}

func (a githubAdapter) perform(ctx context.Context, request ChangeRequest, action Action) error {
	path := githubPullPath(request.Number)
	switch action.Kind {
	case ActionUpdateBranch:
		var pull githubPullState
		if err := a.get(ctx, path, &pull); err != nil {
			return err
		}
		if pull.Head.SHA != action.ExpectedHead {
			return ErrHeadMoved
		}
		method := "MERGE"
		if action.Method == MergeRebase {
			method = "REBASE"
		}
		query := "mutation($id:ID!,$head:GitObjectID!,$method:PullRequestBranchUpdateMethod!){updatePullRequestBranch(input:{pullRequestId:$id,expectedHeadOid:$head,updateMethod:$method}){pullRequest{headRefOid}}}"
		return a.c.run(ctx, "gh", []string{"api", "graphql", "--raw-field", "query=" + query, "--raw-field", "id=" + pull.NodeID,
			"--raw-field", "head=" + action.ExpectedHead, "--raw-field", "method=" + method}, nil)
	case ActionAutoMerge, ActionCancelAutoMerge:
		return a.githubAutoMerge(ctx, request, action)
	case ActionClose, ActionReopen:
		state := "closed"
		if action.Kind == ActionReopen {
			state = "open"
		}
		return a.c.run(ctx, "gh", writeAPIArgsMethod("PATCH", path, "state", state), nil)
	case ActionReady, ActionDraft:
		var pull githubPullState
		if err := a.get(ctx, path, &pull); err != nil {
			return err
		}
		mutation := "markPullRequestReadyForReview"
		if action.Kind == ActionDraft {
			mutation = "convertPullRequestToDraft"
		}
		query := fmt.Sprintf("mutation($id:ID!){%s(input:{pullRequestId:$id}){pullRequest{isDraft}}}", mutation)
		return a.c.run(ctx, "gh", []string{"api", "graphql", "--raw-field", "query=" + query, "--raw-field", "id=" + pull.NodeID}, nil)
	case ActionMerge:
		// The branch is read before the merge: afterwards it is only cleanup.
		var pull githubPullState
		if action.DeleteBranch {
			if err := a.get(ctx, path, &pull); err != nil {
				return err
			}
		}
		fields := [][2]string{{"merge_method", string(action.Method)}, {"sha", action.ExpectedHead}}
		if action.Message != "" && action.Method != MergeRebase {
			title, body, _ := strings.Cut(action.Message, "\n")
			fields = append(fields, [2]string{"commit_title", strings.TrimSpace(title)},
				[2]string{"commit_message", strings.TrimSpace(body)})
		}
		if err := a.c.run(ctx, "gh", writeAPIFields("PUT", path+"/merge", fields), nil); err != nil {
			return err
		}
		if !action.DeleteBranch || pull.Head.Ref == "" {
			return nil
		}
		ref := "repos/{owner}/{repo}/git/refs/heads/" + escapePath(pull.Head.Ref)
		if err := a.c.run(ctx, "gh", []string{"api", "--method", "DELETE", ref}, nil); err != nil {
			return fmt.Errorf("%w: %w", ErrBranchNotDeleted, err)
		}
		return nil
	}
	return errors.New("unsupported action")
}

// escapePath escapes each part of a branch name or a file's path, keeping its
// slashes.
func escapePath(name string) string {
	parts := strings.Split(name, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return strings.Join(parts, "/")
}

func (a githubAdapter) createOptions(ctx context.Context) (CreateOptions, error) {
	var repo githubRepoSettings
	err := a.get(ctx, "repos/{owner}/{repo}", &repo)
	options := CreateOptions{DefaultTarget: repo.DefaultBranch, Project: repo.FullName, URL: safeWebURL(repo.URL), Parent: repo.Parent.FullName,
		NoPush: repo.Permissions.Pull && !repo.Permissions.Push}
	switch {
	case repo.Archived:
		options.Blocked = ReadOnlyArchived
	case repo.Requests != nil && !*repo.Requests, repo.Creation == "collaborators_only" && !repo.Permissions.Push:
		options.Blocked = BlockedNoRequests
	}
	return options, err
}

func (a githubAdapter) create(ctx context.Context, request NewRequest) (ChangeRequest, error) {
	fields := [][2]string{{"title", request.Title}, {"head", request.Source}, {"base", request.Target}, {"body", request.Body}}
	if owner, name := request.sourceOwner(); owner != "" {
		// The name tells two projects of the same owner apart.
		fields[1][1] = owner + ":" + request.Source
		fields = append(fields, [2]string{"head_repo", name})
	}
	args := writeAPIFields("POST", "repos/{owner}/{repo}/pulls", fields)
	// --field sends a boolean; --raw-field would send the word.
	args = append(args, "--field", "draft="+strconv.FormatBool(request.Draft))
	var created struct {
		Number int        `json:"number"`
		URL    string     `json:"html_url"`
		User   githubUser `json:"user"`
		Head   struct {
			Repo struct {
				URL string `json:"html_url"`
			} `json:"repo"`
		} `json:"head"`
	}
	if err := a.c.run(ctx, "gh", args, &created); err != nil {
		return ChangeRequest{}, err
	}
	return ChangeRequest{Provider: GitHub, Number: created.Number, URL: safeWebURL(created.URL), Title: request.Title,
		Author: created.User.Login, AuthorAvatar: safeWebURL(created.User.AvatarURL), UpdatedAt: time.Now(),
		State: StateOpen, Draft: request.Draft, SourceBranch: request.Source, TargetBranch: request.Target,
		CrossRepo: request.SourceProject != "", SourceRepoURL: safeWebURL(created.Head.Repo.URL)}, nil
}
