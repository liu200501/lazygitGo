package forge

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// bitbucketCloudAdapter writes to bitbucket.org through the app's own client,
// by its published API. A declined pull request cannot be opened again there,
// and applying a suggestion is something only its own page does.
type bitbucketCloudAdapter struct{ c *cliClient }

func bitbucketCloudPath(number int) string {
	return fmt.Sprintf("{repository}/pullrequests/%d", number)
}

func (a bitbucketCloudAdapter) get(ctx context.Context, endpoint string, out any) error {
	return a.c.run(ctx, bitbucketCloudTool, []string{"api", endpoint}, out)
}

func (a bitbucketCloudAdapter) send(ctx context.Context, method, endpoint string, body, out any) error {
	return a.c.sendBody(ctx, bitbucketCloudTool, method, endpoint, body, out)
}

type bitbucketCloudRepository struct {
	Main struct {
		Name string `json:"name"`
	} `json:"mainbranch"`
	FullName string `json:"full_name"`
	Links    struct {
		HTML struct {
			Href string `json:"href"`
		} `json:"html"`
	} `json:"links"`
	Parent *struct {
		FullName string `json:"full_name"`
	} `json:"parent"`
}

// bitbucketCloudCheck is one of the things Bitbucket looks at before a merge.
type bitbucketCloudCheck struct {
	Type        string `json:"type"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Blocking    bool   `json:"blocking"`
}

// bitbucketCloudFacts is what the offers of a pull request depend on.
type bitbucketCloudFacts struct {
	pull       bitbucketCloudPull
	repository bitbucketCloudRepository
	viewer     bitbucketCloudUser
	// role is read, write or admin; empty where the token may not ask.
	role   string
	checks []bitbucketCloudCheck
}

func (a bitbucketCloudAdapter) standing(ctx context.Context, request ChangeRequest) (Standing, error) {
	path := bitbucketCloudPath(request.Number)
	var facts bitbucketCloudFacts
	err := atOnce(
		func() error { return a.get(ctx, path, &facts.pull) },
		func() error {
			// The token of a repository or a workspace has no account to read.
			if err := a.get(ctx, "user", &facts.viewer); !accessForbidden(err) && !serverLacks(err) {
				return err
			}
			return nil
		},
		func() error { _ = a.get(ctx, "{repository}", &facts.repository); return nil },
		func() error { facts.role = a.role(ctx); return nil },
		func() error {
			var checks struct {
				Values []bitbucketCloudCheck `json:"values"`
			}
			if a.get(ctx, path+"/mergeability/checks", &checks) == nil {
				facts.checks = checks.Values
			}
			return nil
		},
	)
	if err != nil {
		if credentialsRejected(err) {
			// Reading needs no account where the repository is public.
			if a.get(ctx, path, &facts.pull) == nil {
				return Standing{Head: facts.pull.Source.Commit.Hash, ReadOnly: HintAnonymousAccess, CanRerun: true}, nil
			}
		}
		return Standing{}, err
	}
	standing := bitbucketCloudStanding(facts)
	standing.Viewer, standing.ViewerAvatar = facts.viewer.name(), safeWebURL(facts.viewer.Links.Avatar.Href)
	return standing, nil
}

func bitbucketCloudStanding(f bitbucketCloudFacts) Standing {
	// The server refuses to run a pipeline for who may not.
	s := Standing{Head: f.pull.Source.Commit.Hash, SeveralLines: true, CanRerun: true}
	own := f.viewer.UUID != "" && f.viewer.UUID == f.pull.Author.UUID
	write := f.role != "read" && f.role != "none"
	offer := func(kind ActionKind, blocked string) { s.Offers = append(s.Offers, Offer{kind, blocked}) }

	offer(ActionComment, "")
	offer(ActionReply, "")
	offer(ActionResolve, "")
	offer(ActionLineComment, "")
	if bitbucketState(f.pull.State) != StateOpen {
		return s
	}
	approve, changes := "", ""
	for _, participant := range f.pull.Participants {
		if f.viewer.UUID == "" || participant.User.UUID != f.viewer.UUID {
			continue
		}
		switch {
		case participant.State == "changes_requested":
			s.Verdict = VerdictChanges
		case participant.Approved:
			s.Verdict, approve = VerdictApprove, BlockedApproved
		}
	}
	if own {
		approve, changes = BlockedOwnRequest, BlockedOwnChanges
	}
	offer(ActionApprove, approve)
	offer(ActionRequestChanges, changes)
	if s.Verdict != "" {
		offer(ActionWithdraw, "")
	}
	if own || write {
		offer(ActionEdit, "")
		offer(ActionReviewers, "")
		offer(ActionClose, "")
		if f.pull.Draft {
			offer(ActionReady, "")
		} else {
			offer(ActionDraft, "")
		}
	}
	if !write {
		return s
	}
	for _, strategy := range f.pull.strategies() {
		if method := bitbucketCloudMethod(strategy); !slices.Contains(s.Methods, method) {
			s.Methods = append(s.Methods, method)
			if method == MergeCommit {
				s.FastForward = strategy == "fast_forward"
			}
		}
	}
	source, target := f.pull.Source.Repository, f.pull.Destination.Repository
	s.CanDeleteBranch = source != nil && target != nil && strings.EqualFold(source.FullName, target.FullName) && f.pull.Source.Branch.Name != f.repository.Main.Name
	s.DeleteBranch = s.CanDeleteBranch && f.pull.CloseBranch
	blocked := ""
	if f.pull.Draft {
		blocked = BlockedDraft
	} else if i := slices.IndexFunc(f.checks, func(c bitbucketCloudCheck) bool { return c.Blocking }); i >= 0 {
		check := f.checks[i]
		blocked = cmp.Or(check.Description, check.Name, BlockedRules)
		if check.Type == "git_mergeability_check" {
			blocked = BlockedConflicts
		}
	}
	offer(ActionMerge, blocked)
	return s
}

// strategies are the ways the target branch can be merged into, the default
// first; an answer without them leaves the choice to the server.
func (p bitbucketCloudPull) strategies() []string {
	branch := p.Destination.Branch
	listed := slices.Clone(branch.Strategies)
	if i := slices.Index(listed, branch.DefaultStrategy); i > 0 {
		listed = slices.Insert(slices.Delete(listed, i, i+1), 0, branch.DefaultStrategy)
	}
	if len(listed) == 0 {
		return []string{cmp.Or(branch.DefaultStrategy, "merge_commit"), "squash", "rebase_merge"}
	}
	return listed
}

func bitbucketCloudMethod(strategy string) MergeMethod {
	switch {
	case strings.HasPrefix(strategy, "squash"):
		return MergeSquash
	case strings.HasPrefix(strategy, "rebase"):
		return MergeRebase
	}
	return MergeCommit
}

func (a bitbucketCloudAdapter) pull(ctx context.Context, number int) (bitbucketCloudPull, error) {
	var pull bitbucketCloudPull
	err := a.get(ctx, bitbucketCloudPath(number), &pull)
	return pull, err
}

// seen refuses where the branch has other commits than the ones read. Cloud
// shortens a commit's name.
func (p bitbucketCloudPull) seen(head string) error {
	if hash := p.Source.Commit.Hash; hash == "" || !strings.HasPrefix(head, hash) && !strings.HasPrefix(hash, head) {
		return ErrHeadMoved
	}
	return nil
}

// update changes a pull request. Its reviewers are always named: the server
// takes a list that is left out as an empty one.
func (a bitbucketCloudAdapter) update(ctx context.Context, number int, change func(pull *bitbucketCloudPull, body map[string]any) error) error {
	pull, err := a.pull(ctx, number)
	if err != nil {
		return err
	}
	body := map[string]any{"title": pull.Title}
	if err := change(&pull, body); err != nil {
		return err
	}
	reviewers := []any{}
	for _, reviewer := range pull.Reviewers {
		reviewers = append(reviewers, map[string]any{"uuid": reviewer.UUID})
	}
	body["reviewers"] = reviewers
	return a.send(ctx, http.MethodPut, bitbucketCloudPath(number), body, nil)
}

func (a bitbucketCloudAdapter) perform(ctx context.Context, request ChangeRequest, action Action) error {
	path := bitbucketCloudPath(request.Number)
	switch action.Kind {
	case ActionClose:
		return a.send(ctx, http.MethodPost, path+"/decline", nil, nil)
	case ActionReady, ActionDraft:
		return a.update(ctx, request.Number, func(_ *bitbucketCloudPull, body map[string]any) error {
			body["draft"] = action.Kind == ActionDraft
			return nil
		})
	case ActionMerge:
		pull, err := a.pull(ctx, request.Number)
		if err != nil {
			return err
		}
		if err := pull.seen(action.ExpectedHead); err != nil {
			return err
		}
		strategies := pull.strategies()
		i := slices.IndexFunc(strategies, func(s string) bool { return bitbucketCloudMethod(s) == action.Method })
		if i < 0 {
			return errors.New("this repository does not allow this way of merging")
		}
		body := map[string]any{"type": "pullrequest_merge_parameters", "merge_strategy": strategies[i], "close_source_branch": action.DeleteBranch}
		if action.Message != "" && action.Method != MergeRebase {
			body["message"] = action.Message
		}
		return a.send(ctx, http.MethodPost, path+"/merge", body, nil)
	}
	return errors.New("unsupported action")
}

// role is what the account may do with the repository: read, write or admin,
// and empty where the server does not tell.
func (a bitbucketCloudAdapter) role(ctx context.Context) string {
	var found struct {
		Values []struct {
			Permission string `json:"permission"`
		} `json:"values"`
	}
	query := "user/workspaces/{owner}/permissions/repositories?q=" + url.QueryEscape(`repository.name="`) + "{slug}" + url.QueryEscape(`"`)
	if a.get(ctx, query, &found) != nil || len(found.Values) != 1 {
		return ""
	}
	return found.Values[0].Permission
}

func (a bitbucketCloudAdapter) createOptions(ctx context.Context) (CreateOptions, error) {
	var repository bitbucketCloudRepository
	err := a.get(ctx, "{repository}", &repository)
	options := CreateOptions{DefaultTarget: repository.Main.Name, Project: repository.FullName, URL: safeWebURL(repository.Links.HTML.Href),
		NoPush: err == nil && a.role(ctx) == "read"}
	if repository.Parent != nil {
		options.Parent = repository.Parent.FullName
	}
	return options, err
}

// defaultReviewers are the people the project asks to review by itself. Its
// page fills them in; its API leaves that to who calls it, and refuses the
// author among them.
func (a bitbucketCloudAdapter) defaultReviewers(ctx context.Context) []any {
	reviewers := []any{}
	var viewer bitbucketCloudUser
	var people struct {
		Values []struct {
			User bitbucketCloudUser `json:"user"`
		} `json:"values"`
	}
	if a.get(ctx, "user", &viewer) != nil || a.get(ctx, "{repository}/effective-default-reviewers?pagelen=100", &people) != nil {
		return reviewers
	}
	for _, person := range people.Values {
		if person.User.UUID != "" && person.User.UUID != viewer.UUID {
			reviewers = append(reviewers, map[string]any{"uuid": person.User.UUID})
		}
	}
	return reviewers
}

func (a bitbucketCloudAdapter) create(ctx context.Context, request NewRequest) (ChangeRequest, error) {
	branch := func(name string) map[string]any { return map[string]any{"branch": map[string]any{"name": name}} }
	source := branch(request.Source)
	if request.SourceProject != "" {
		source["repository"] = map[string]any{"full_name": request.SourceProject}
	}
	body := map[string]any{"title": request.Title, "description": request.Body, "draft": request.Draft,
		"source": source, "destination": branch(request.Target), "reviewers": a.defaultReviewers(ctx)}
	var created bitbucketCloudPull
	if err := a.send(ctx, http.MethodPost, "{repository}/pullrequests", body, &created); err != nil {
		return ChangeRequest{}, err
	}
	result := created.changeRequest()
	if result.UpdatedAt.IsZero() {
		result.UpdatedAt = time.Now()
	}
	return result, nil
}

func (a bitbucketCloudAdapter) mutate(ctx context.Context, request ChangeRequest, mutation Mutation) error {
	path := bitbucketCloudPath(request.Number)
	comments := path + "/comments"
	post := func(fields map[string]any) error {
		fields["content"] = map[string]any{"raw": mutation.Body}
		return a.send(ctx, http.MethodPost, comments, fields, nil)
	}
	switch mutation.Kind {
	case MutationComment:
		return post(map[string]any{})
	case MutationReply:
		parent, err := strconv.ParseInt(cmp.Or(mutation.Discussion.ReplyID, mutation.Discussion.ID), 10, 64)
		if err != nil || parent <= 0 {
			return post(map[string]any{})
		}
		return post(map[string]any{"parent": map[string]any{"id": parent}})
	case MutationLineComment:
		line := mutation.Line
		first, last := line.span()
		place := map[string]any{"path": line.Path}
		side, start := "to", "start_to"
		if line.oldSide() {
			side, start = "from", "start_from"
		}
		place[side] = last
		if line.several() {
			place[start] = first
		}
		return post(map[string]any{"inline": place})
	case MutationResolve:
		if !mutation.Discussion.Resolvable {
			return errors.New("this is not a comment thread")
		}
		method := http.MethodPost
		if !mutation.Resolved {
			method = http.MethodDelete
		}
		return a.send(ctx, method, comments+"/"+url.PathEscape(mutation.Discussion.ID)+"/resolve", nil, nil)
	case MutationApprove:
		if mutation.HeadSHA != "" {
			pull, err := a.pull(ctx, request.Number)
			if err != nil {
				return err
			}
			if err := pull.seen(mutation.HeadSHA); err != nil {
				return err
			}
		}
		return a.send(ctx, http.MethodPost, path+"/approve", nil, nil)
	case MutationWithdraw:
		verdict := "/approve"
		if mutation.Verdict == VerdictChanges {
			verdict = "/request-changes"
		}
		return a.send(ctx, http.MethodDelete, path+verdict, nil, nil)
	case MutationEdit:
		return a.send(ctx, http.MethodPut, comments+"/"+mutation.Discussion.CommentID, map[string]any{"content": map[string]any{"raw": mutation.Body}}, nil)
	case MutationDelete:
		return a.send(ctx, http.MethodDelete, comments+"/"+mutation.Discussion.CommentID, nil, nil)
	}
	return fmt.Errorf("unsupported mutation %q", mutation.Kind)
}

func (a bitbucketCloudAdapter) review(ctx context.Context, request ChangeRequest, review Review) error {
	pull, err := a.pull(ctx, request.Number)
	if err != nil {
		return err
	}
	if err := pull.seen(review.HeadSHA); err != nil {
		return err
	}
	return reviewSingly(ctx, a, request, review, func() error {
		verdict := "/approve"
		if review.Verdict == VerdictChanges {
			verdict = "/request-changes"
		}
		return a.send(ctx, http.MethodPost, bitbucketCloudPath(request.Number)+verdict, nil, nil)
	})
}

func (a bitbucketCloudAdapter) reviewerCandidates(ctx context.Context, request ChangeRequest, text string) ([]Person, bool, error) {
	var people []Person
	next := "workspaces/{owner}/members?pagelen=100"
	for page := 0; next != "" && page < bitbucketCloudMemberPages; page++ {
		var members struct {
			Next   string `json:"next"`
			Values []struct {
				User bitbucketCloudUser `json:"user"`
			} `json:"values"`
		}
		if err := a.get(ctx, next, &members); err != nil {
			return nil, false, err
		}
		for _, member := range members.Values {
			if member.User.UUID != "" && member.User.name() != request.Author {
				people = append(people, member.User.person())
			}
		}
		next = bitbucketCloudNext(members.Next)
	}
	return matching(people, text), next != "", nil
}

// bitbucketCloudMemberPages bounds how much of a workspace is read to choose
// a reviewer from.
const bitbucketCloudMemberPages = 5

func (a bitbucketCloudAdapter) setReviewers(ctx context.Context, request ChangeRequest, change ReviewerChange) error {
	has := func(people []Person, uuid string) bool {
		return slices.ContainsFunc(people, func(p Person) bool { return p.ID == uuid })
	}
	return a.update(ctx, request.Number, func(pull *bitbucketCloudPull, _ map[string]any) error {
		pull.Reviewers = slices.DeleteFunc(pull.Reviewers, func(u bitbucketCloudUser) bool { return has(change.Remove, u.UUID) })
		for _, person := range change.Add {
			if person.ID == "" {
				return errors.New("the server did not say who this reviewer is")
			}
			if !slices.ContainsFunc(pull.Reviewers, func(u bitbucketCloudUser) bool { return u.UUID == person.ID }) {
				pull.Reviewers = append(pull.Reviewers, bitbucketCloudUser{UUID: person.ID})
			}
		}
		return nil
	})
}

func (a bitbucketCloudAdapter) edit(ctx context.Context, request ChangeRequest, edit RequestEdit) error {
	return a.update(ctx, request.Number, func(pull *bitbucketCloudPull, body map[string]any) error {
		newTitle, newBody, err := edit.changed(pull.Title, pull.Description)
		if err != nil {
			return err
		}
		if newTitle {
			body["title"] = edit.Title
		}
		if newBody {
			body["description"] = edit.Body
		}
		if target := edit.newTarget(); target != "" {
			body["destination"] = map[string]any{"branch": map[string]any{"name": target}}
		}
		return nil
	})
}

func (a bitbucketCloudAdapter) applySuggestion(context.Context, ChangeRequest, SuggestionChoice) error {
	return Notice("Bitbucket Cloud applies a suggestion only on its own page")
}
