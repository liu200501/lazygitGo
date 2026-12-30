package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
)

// giteaAdapter writes to Gitea and Forgejo through the app's own client.
type giteaAdapter struct{ c *cliClient }

type giteaRepoSettings struct {
	FullName      string `json:"full_name"`
	DefaultBranch string `json:"default_branch"`
	AllowMerge    bool   `json:"allow_merge_commits"`
	AllowSquash   bool   `json:"allow_squash_merge"`
	AllowRebase   bool   `json:"allow_rebase"`
	DefaultStyle  string `json:"default_merge_style"`
	// DeleteAfterMerge is the project's default for deleting the branch.
	DeleteAfterMerge bool   `json:"default_delete_branch_after_merge"`
	AllowRebaseTo    bool   `json:"allow_rebase_update"`
	Archived         bool   `json:"archived"`
	URL              string `json:"html_url"`
	Requests         *bool  `json:"has_pull_requests"`
	Parent           *struct {
		FullName string `json:"full_name"`
	} `json:"parent"`
	Permissions struct {
		Pull  bool `json:"pull"`
		Push  bool `json:"push"`
		Admin bool `json:"admin"`
	} `json:"permissions"`
}

func giteaPullPath(number int) string {
	return fmt.Sprintf("{repository}/pulls/%d", number)
}

func (a giteaAdapter) get(ctx context.Context, endpoint string, out any) error {
	return a.c.run(ctx, giteaTool, []string{"api", endpoint}, out)
}

func (a giteaAdapter) send(ctx context.Context, method, endpoint string, body map[string]any, out any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	return a.c.run(ctx, giteaTool, []string{"api", "--method", method, endpoint, "--body", string(data)}, out)
}

func (a giteaAdapter) standing(ctx context.Context, request ChangeRequest) (Standing, error) {
	var repo giteaRepoSettings
	var pull giteaPull
	var viewer giteaUser
	var reviews []giteaReview
	var token giteaToken
	err := atOnce(
		func() error { return a.get(ctx, "{repository}", &repo) },
		func() error { return a.get(ctx, giteaPullPath(request.Number), &pull) },
		func() error {
			// A token may be allowed to work on repositories and not to read
			// its account.
			if err := a.get(ctx, "user", &viewer); !accessForbidden(err) {
				return err
			}
			return nil
		},
		func() error {
			reviews, _ = a.reviews(ctx, request.Number)
			return nil
		},
		func() error {
			token = a.token(ctx)
			return nil
		},
	)
	if err != nil {
		return Standing{}, err
	}
	standing := giteaStanding(repo, pull, viewer.Login, reviews)
	standing.Viewer, standing.ViewerAvatar = viewer.Login, safeWebURL(viewer.AvatarURL)
	if standing.limit(token); standing.ReadOnly != "" {
		return standing, nil
	}
	if merge, ok := standing.Offer(ActionMerge); ok {
		// Without these two reads there is only no merging later.
		waiting, err := a.autoMerging(ctx, request.Number)
		switch {
		case err != nil:
		case waiting:
			standing.AutoMerging = true
			standing.Offers = append(standing.Offers, Offer{Kind: ActionCancelAutoMerge})
		case merge.Blocked == "" && a.waitsForChecks(ctx, pull.Base.Ref, pull.Head.SHA):
			standing.Offers = append(standing.Offers, Offer{Kind: ActionAutoMerge})
		}
	}
	return standing, nil
}

func (a giteaAdapter) reviews(ctx context.Context, number int) ([]giteaReview, error) {
	var reviews []giteaReview
	err := a.c.giteaPaged(ctx, giteaPullPath(number)+"/reviews", decodeGiteaPage(&reviews))
	return reviews, err
}

// giteaToken is what an access token was made for. The server does not say:
// its answers name the account's own rights, which the token may not have.
type giteaToken struct {
	// NoTalk refuses comments on the conversation, NoCode everything else.
	NoTalk, NoCode bool
}

// token tries two calls that change nothing, as no request has the number 0:
// the server looks at the token first.
func (a giteaAdapter) token(ctx context.Context) (token giteaToken) {
	refused := func(endpoint string) bool {
		_, err := a.c.quiet(ctx, giteaTool, "api", "--method", http.MethodPost, endpoint, "--body", "{}")
		return err != nil && giteaScopePattern.MatchString(err.Error())
	}
	_ = atOnce(
		func() error { token.NoTalk = refused("{repository}/issues/0/comments"); return nil },
		func() error { token.NoCode = refused("{repository}/pulls/0/merge"); return nil },
	)
	return token
}

var giteaScopePattern = regexp.MustCompile(`does not have at least one of required scope`)

// limit takes back the offers a token was not made for.
func (s *Standing) limit(token giteaToken) {
	if s.ReadOnly != "" || !token.NoTalk && !token.NoCode {
		return
	}
	if token.NoTalk && token.NoCode {
		*s = Standing{Head: s.Head, Viewer: s.Viewer, ViewerAvatar: s.ViewerAvatar, ReadOnly: HintGiteaReadOnly}
		return
	}
	s.CanRerun = s.CanRerun && !token.NoCode
	for i, offer := range s.Offers {
		talk := offer.Kind == ActionComment || offer.Kind == ActionReply
		if offer.Blocked == "" && (talk && token.NoTalk || !talk && token.NoCode) {
			s.Offers[i].Blocked = HintGiteaNoAccess
		}
	}
}

// canPush says the account can commit to the source branch.
func (p giteaPull) canPush(own, push bool) bool {
	if p.Head.Repo == nil {
		return false
	}
	if p.Base.Repo != nil && strings.EqualFold(p.Head.Repo.FullName, p.Base.Repo.FullName) {
		return push
	}
	return own || p.MaintainerEdit && push
}

// giteaVerdict is the account's own last word in the reviews that counts.
func giteaVerdict(reviews []giteaReview, viewer string) (Verdict, giteaReview) {
	for _, review := range slices.Backward(reviews) {
		if viewer == "" || !strings.EqualFold(review.User.Login, viewer) {
			continue
		}
		switch strings.ToUpper(review.State) {
		case "APPROVED":
			if !review.Dismissed {
				return VerdictApprove, review
			}
			return "", giteaReview{}
		case "REQUEST_CHANGES":
			if !review.Dismissed {
				return VerdictChanges, review
			}
			return "", giteaReview{}
		}
	}
	return "", giteaReview{}
}

// bare says a review is only its verdict: it can be deleted without losing
// what someone wrote.
func (r giteaReview) bare() bool { return r.Comments == 0 && strings.TrimSpace(r.Body) == "" }

func giteaStanding(repo giteaRepoSettings, pull giteaPull, viewer string, reviews []giteaReview) Standing {
	s := Standing{Head: pull.Head.SHA, CanRerun: repo.Permissions.Push}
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
	verdict, review := giteaVerdict(reviews, viewer)
	s.Verdict = verdict
	// Dismissing a review is for administrators; deleting one is not.
	if verdict != "" && (repo.Permissions.Admin || review.bare()) {
		offer(ActionWithdraw, "")
	}
	if pull.canPush(own, push) {
		offer(ActionSuggestion, "")
		if pull.MergeBase != "" && pull.Base.SHA != "" && pull.MergeBase != pull.Base.SHA {
			s.UpdateMethods = []MergeMethod{MergeCommit}
			if repo.AllowRebaseTo {
				s.UpdateMethods = append(s.UpdateMethods, MergeRebase)
			}
			offer(ActionUpdateBranch, "")
		}
	}
	draft := giteaDraft(pull.Draft, pull.Title)
	if edit {
		offer(ActionReviewers, "")
		offer(ActionClose, "")
		if draft {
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
	if i := slices.Index(s.Methods, MergeMethod(repo.DefaultStyle)); i > 0 {
		preferred := s.Methods[i]
		s.Methods = slices.Insert(slices.Delete(s.Methods, i, i+1), 0, preferred)
	}
	sameRepo := pull.Head.Repo != nil && strings.EqualFold(pull.Head.Repo.FullName, repo.FullName)
	s.CanDeleteBranch = sameRepo && pull.Head.Ref != repo.DefaultBranch
	s.DeleteBranch = s.CanDeleteBranch && repo.DeleteAfterMerge
	blocked := ""
	switch {
	case draft:
		blocked = BlockedDraft
	case !pull.Mergeable:
		blocked = BlockedConflicts
	}
	offer(ActionMerge, blocked)
	return s
}

// giteaDraftPrefix matches the title markers Gitea reads as a draft.
var giteaDraftPrefix = regexp.MustCompile(`(?i)^\s*(wip:|\[wip\])\s*`)

// giteaDraftTitle is a title with the draft marker added or removed.
func giteaDraftTitle(title string, draft bool) string {
	for giteaDraftPrefix.MatchString(title) {
		title = giteaDraftPrefix.ReplaceAllString(title, "")
	}
	if draft {
		return "WIP: " + title
	}
	return title
}

func (a giteaAdapter) perform(ctx context.Context, request ChangeRequest, action Action) error {
	path := giteaPullPath(request.Number)
	switch action.Kind {
	case ActionClose, ActionReopen:
		state := "closed"
		if action.Kind == ActionReopen {
			state = "open"
		}
		return a.send(ctx, http.MethodPatch, path, map[string]any{"state": state}, nil)
	case ActionReady, ActionDraft:
		var pull giteaPull
		if err := a.get(ctx, path, &pull); err != nil {
			return err
		}
		title := giteaDraftTitle(pull.Title, action.Kind == ActionDraft)
		return a.send(ctx, http.MethodPatch, path, map[string]any{"title": title}, nil)
	case ActionUpdateBranch:
		var pull giteaPull
		if err := a.get(ctx, path, &pull); err != nil {
			return err
		}
		if pull.Head.SHA != action.ExpectedHead {
			return ErrHeadMoved
		}
		style := string(MergeCommit)
		if action.Method == MergeRebase {
			style = string(MergeRebase)
		}
		return a.c.run(ctx, giteaTool, []string{"api", "--method", http.MethodPost, path + "/update?style=" + style}, nil)
	case ActionCancelAutoMerge:
		return a.c.run(ctx, giteaTool, []string{"api", "--method", http.MethodDelete, path + "/merge"}, nil)
	case ActionMerge, ActionAutoMerge:
		body := map[string]any{"Do": string(action.Method), "head_commit_id": action.ExpectedHead,
			"delete_branch_after_merge": action.DeleteBranch}
		if action.Message != "" && action.Method != MergeRebase {
			title, message, _ := strings.Cut(action.Message, "\n")
			body["MergeTitleField"] = strings.TrimSpace(title)
			body["MergeMessageField"] = strings.TrimSpace(message)
		}
		if action.Kind == ActionAutoMerge {
			// Asked to wait with nothing to wait for, the server merges at once.
			var pull giteaPull
			if err := a.get(ctx, path, &pull); err != nil {
				return err
			}
			if !a.waitsForChecks(ctx, pull.Base.Ref, action.ExpectedHead) {
				return ErrNothingToWaitFor
			}
			body["merge_when_checks_succeed"] = true
		}
		return a.send(ctx, http.MethodPost, path+"/merge", body, nil)
	}
	return errors.New("unsupported action")
}

// waitsForChecks says a merge told to wait would: a check has yet to end, and
// the target's protection requires checks. Without that rule Gitea and Forgejo
// merge at the next chance, with the checks still running.
func (a giteaAdapter) waitsForChecks(ctx context.Context, target, sha string) bool {
	if target == "" || sha == "" {
		return false
	}
	var branch struct {
		RequiresChecks bool `json:"enable_status_check"`
	}
	if err := a.get(ctx, "{repository}/branches/"+escapePath(target), &branch); err != nil || !branch.RequiresChecks {
		return false
	}
	var status struct {
		State string `json:"state"`
		Total int    `json:"total_count"`
	}
	err := a.get(ctx, "{repository}/commits/"+sha+"/status", &status)
	return err == nil && status.Total > 0 && status.State == "pending"
}

// giteaTimelinePages bounds the reading of a request's history.
const giteaTimelinePages = 40

// autoMerging says the server waits to merge a request. Its API tells of it
// only in the request's timeline, where the last word counts.
func (a giteaAdapter) autoMerging(ctx context.Context, number int) (bool, error) {
	waiting := false
	for page := 1; page <= giteaTimelinePages; page++ {
		var events []struct {
			Type string `json:"type"`
		}
		if err := a.get(ctx, fmt.Sprintf("{repository}/issues/%d/timeline?limit=50&page=%d", number, page), &events); err != nil {
			return false, err
		}
		for _, event := range events {
			switch event.Type {
			case "pull_scheduled_merge":
				waiting = true
			case "pull_cancel_scheduled_merge":
				waiting = false
			}
		}
		if len(events) == 0 {
			break
		}
	}
	return waiting, nil
}

func (a giteaAdapter) createOptions(ctx context.Context) (CreateOptions, error) {
	var repo giteaRepoSettings
	err := a.get(ctx, "{repository}", &repo)
	options := CreateOptions{DefaultTarget: repo.DefaultBranch, Project: repo.FullName, URL: safeWebURL(repo.URL),
		NoPush: repo.Permissions.Pull && !repo.Permissions.Push}
	if repo.Parent != nil {
		options.Parent = repo.Parent.FullName
	}
	switch {
	case repo.Archived:
		options.Blocked = ReadOnlyArchived
	case repo.Requests != nil && !*repo.Requests:
		options.Blocked = BlockedNoRequests
	}
	return options, err
}

func (a giteaAdapter) create(ctx context.Context, request NewRequest) (ChangeRequest, error) {
	title := request.Title
	if request.Draft {
		title = giteaDraftTitle(title, true)
	}
	var created giteaPull
	head := request.Source
	if owner, _ := request.sourceOwner(); owner != "" {
		head = owner + ":" + request.Source
	}
	body := map[string]any{"title": title, "head": head, "base": request.Target, "body": request.Body}
	if err := a.send(ctx, http.MethodPost, "{repository}/pulls", body, &created); err != nil {
		return ChangeRequest{}, err
	}
	result := created.changeRequest()
	if result.UpdatedAt.IsZero() {
		result.UpdatedAt = time.Now()
	}
	if err := a.c.attachGitea(ctx, fmt.Sprintf("issues/%d", created.Number), request.Body); err != nil {
		return result, &FilesError{Posted: true, Err: err}
	}
	return result, nil
}
