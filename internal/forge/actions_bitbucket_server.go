package forge

import (
	"cmp"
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

// bitbucketServerAdapter writes to Bitbucket Data Center through the app's own
// client. A pull request and a comment have a version there, which a change
// names; the server refuses one made from an older version.
type bitbucketServerAdapter struct{ c *cliClient }

const (
	bitbucketServerRepos  = "rest/api/latest/projects/{owner}/repos/{slug}"
	bitbucketServerBranch = "rest/branch-utils/latest/projects/{owner}/repos/{slug}/branches"
)

func bitbucketServerPath(number int) string {
	return fmt.Sprintf("{repository}/pull-requests/%d", number)
}

func (a bitbucketServerAdapter) get(ctx context.Context, endpoint string, out any) error {
	return a.c.run(ctx, bitbucketServerTool, []string{"api", endpoint}, out)
}

func (a bitbucketServerAdapter) send(ctx context.Context, method, endpoint string, body, out any) error {
	return a.c.sendBody(ctx, bitbucketServerTool, method, endpoint, body, out)
}

// sendBody sends one call of a built-in client with a JSON body, or none.
func (c *cliClient) sendBody(ctx context.Context, tool, method, endpoint string, body, out any) error {
	args := []string{"api", "--method", method, endpoint}
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		args = append(args, "--body", string(data))
	}
	return c.run(ctx, tool, args, out)
}

type bitbucketServerRepository struct {
	ID       int64  `json:"id"`
	Archived bool   `json:"archived"`
	Slug     string `json:"slug"`
	Project  struct {
		Key string `json:"key"`
	} `json:"project"`
	Links struct {
		Self []struct {
			Href string `json:"href"`
		} `json:"self"`
		Clone []struct {
			Name string `json:"name"`
			Href string `json:"href"`
		} `json:"clone"`
	} `json:"links"`
	// Origin is what it was forked from.
	Origin *struct {
		Slug    string `json:"slug"`
		Project struct {
			Key string `json:"key"`
		} `json:"project"`
	} `json:"origin"`
}

type bitbucketServerMerge struct {
	CanMerge   bool   `json:"canMerge"`
	Conflicted bool   `json:"conflicted"`
	Outcome    string `json:"outcome"`
	Vetoes     []struct {
		Summary string `json:"summaryMessage"`
		Detail  string `json:"detailedMessage"`
	} `json:"vetoes"`
}

func (m bitbucketServerMerge) conflicts() bool { return m.Conflicted || m.Outcome == "CONFLICTED" }

type bitbucketStrategy struct {
	ID      string `json:"id"`
	Enabled bool   `json:"enabled"`
}

// method is the way of merging a strategy is one of.
func (s bitbucketStrategy) method() MergeMethod {
	switch {
	case strings.Contains(s.ID, "squash"):
		return MergeSquash
	case strings.HasPrefix(s.ID, "rebase"):
		return MergeRebase
	}
	return MergeCommit
}

// bitbucketServerFacts is what the offers of a pull request depend on.
type bitbucketServerFacts struct {
	pull       bitbucketServerPull
	repository bitbucketServerRepository
	merge      bitbucketServerMerge
	viewer     bitbucketServerUser
	// strategies are the enabled ways of merging, the default first.
	strategies []bitbucketStrategy
	// drafts says the server knows drafts.
	drafts bool
	// write says the account may push to the repository.
	write bool
	// waits says merging later is switched on, and waiting that this one does.
	waits, waiting bool
	// behind says the target has commits the source has not, and that the
	// server can rebase it.
	behind        bool
	defaultBranch string
}

// account is whose credential it is; empty for an anonymous reader.
func (a bitbucketServerAdapter) account(ctx context.Context) (bitbucketServerUser, error) {
	var who bitbucketServerUser
	if err := a.get(ctx, "whoami", &who); err != nil || who.Name == "" {
		return who, err
	}
	// The name in the header is all it says. The person has a picture, and a
	// slug to address them by.
	var found struct {
		Values []bitbucketServerUser `json:"values"`
	}
	if a.get(ctx, "rest/api/latest/users?limit=100&avatarSize=64&filter="+url.QueryEscape(who.Name), &found) == nil {
		for _, user := range found.Values {
			if strings.EqualFold(user.Name, who.Name) {
				return user, nil
			}
		}
	}
	who.Slug = strings.ToLower(who.Name)
	return who, nil
}

func (a bitbucketServerAdapter) strategies(ctx context.Context) ([]bitbucketStrategy, error) {
	var settings struct {
		Merge struct {
			Default    bitbucketStrategy   `json:"defaultStrategy"`
			Strategies []bitbucketStrategy `json:"strategies"`
		} `json:"mergeConfig"`
	}
	if err := a.get(ctx, "{repository}/settings/pull-requests", &settings); err != nil {
		return nil, err
	}
	enabled := slices.DeleteFunc(settings.Merge.Strategies, func(s bitbucketStrategy) bool { return !s.Enabled })
	slices.SortStableFunc(enabled, func(x, y bitbucketStrategy) int {
		rank := func(s bitbucketStrategy) int {
			if s.ID == settings.Merge.Default.ID {
				return 0
			}
			return 1
		}
		return cmp.Compare(rank(x), rank(y))
	})
	return enabled, nil
}

// writes lists the repositories of about this name the account may push to.
func (a bitbucketServerAdapter) writes(ctx context.Context) []bitbucketServerRepository {
	var found struct {
		Values []bitbucketServerRepository `json:"values"`
	}
	_ = a.get(ctx, "rest/api/latest/repos?limit=100&permission=REPO_WRITE&projectkey={owner}&name={slug}", &found)
	return found.Values
}

func (a bitbucketServerAdapter) standing(ctx context.Context, request ChangeRequest) (Standing, error) {
	path := bitbucketServerPath(request.Number)
	var facts bitbucketServerFacts
	var writes []bitbucketServerRepository
	err := atOnce(
		func() error {
			data, err := a.c.api(ctx, bitbucketServerTool, path+"?avatarSize=64")
			if err != nil {
				return err
			}
			var known struct {
				Draft *bool `json:"draft"`
			}
			if err := errors.Join(json.Unmarshal(data, &facts.pull), json.Unmarshal(data, &known)); err != nil {
				return fmt.Errorf("decode Bitbucket pull request: %w", err)
			}
			facts.drafts = known.Draft != nil
			return nil
		},
		func() (err error) { facts.viewer, err = a.account(ctx); return err },
		func() error { return a.get(ctx, "{repository}", &facts.repository) },
		// Each of these is only a part of what can be offered.
		func() error { _ = a.get(ctx, path+"/merge", &facts.merge); return nil },
		func() error { writes = a.writes(ctx); return nil },
		func() error { facts.strategies, _ = a.strategies(ctx); return nil },
		func() error { facts.defaultBranch, _ = a.defaultBranch(ctx); return nil },
		func() error {
			var settings struct {
				Enabled bool `json:"enabled"`
			}
			facts.waits = a.get(ctx, "{repository}/settings/auto-merge", &settings) == nil && settings.Enabled
			return nil
		},
		func() error {
			answer, err := a.c.quiet(ctx, bitbucketServerTool, "api", path+"/auto-merge")
			facts.waiting = err == nil && strings.TrimSpace(answer) != ""
			return nil
		},
		func() error {
			var rebase struct {
				Can bool `json:"canRebase"`
				May bool `json:"canWrite"`
			}
			answer, err := a.c.quiet(ctx, bitbucketServerTool, "api", bitbucketServerRebase(request.Number))
			facts.behind = err == nil && json.Unmarshal([]byte(answer), &rebase) == nil && rebase.Can && rebase.May
			return nil
		},
	)
	if err != nil {
		return Standing{}, err
	}
	facts.behind = facts.behind && a.behind(ctx, facts.pull)
	facts.write = slices.ContainsFunc(writes, func(r bitbucketServerRepository) bool { return r.ID == facts.repository.ID })
	standing := bitbucketServerStanding(facts)
	root := bitbucketServerRoot(facts.pull.webURL())
	standing.Viewer = facts.viewer.username()
	standing.ViewerAvatar = bitbucketServerAvatar(root, facts.viewer.AvatarURL)
	return standing, nil
}

// behind says the target has a commit the source has not. The server's word on
// whether a rebase can be made does not depend on that.
func (a bitbucketServerAdapter) behind(ctx context.Context, pull bitbucketServerPull) bool {
	target, source := pull.ToRef.repositoryKey(), pull.FromRef.repositoryKey()
	repository, from := "{repository}", ""
	if source != target {
		// The fork has the source's commits; the target's are looked up.
		project, slug, _ := strings.Cut(source, "/")
		repository = "rest/api/latest/projects/" + url.PathEscape(project) + "/repos/" + url.PathEscape(slug)
		from = "&fromRepo=" + url.QueryEscape(target)
	}
	var missing struct {
		Size int `json:"size"`
	}
	err := a.get(ctx, fmt.Sprintf("%s/compare/commits?limit=1&from=%s&to=%s%s", repository, pull.ToRef.LatestCommit, pull.FromRef.LatestCommit, from), &missing)
	return err == nil && missing.Size > 0
}

func bitbucketServerRebase(number int) string {
	return fmt.Sprintf("rest/git/latest/projects/{owner}/repos/{slug}/pull-requests/%d/rebase", number)
}

func bitbucketServerStanding(f bitbucketServerFacts) Standing {
	s := Standing{Head: f.pull.FromRef.LatestCommit, SeveralLines: true}
	switch {
	case f.repository.Archived:
		s.ReadOnly = ReadOnlyArchived
		return s
	case f.viewer.Name == "":
		s.ReadOnly = HintAnonymousAccess
		return s
	}
	own := strings.EqualFold(f.viewer.Name, f.pull.Author.User.Name)
	edit := own || f.write
	offer := func(kind ActionKind, blocked string) { s.Offers = append(s.Offers, Offer{kind, blocked}) }

	offer(ActionComment, "")
	offer(ActionReply, "")
	offer(ActionResolve, "")
	offer(ActionLineComment, "")
	switch bitbucketState(f.pull.State) {
	case StateMerged:
		return s
	case StateClosed:
		offer(ActionReopen, "")
		return s
	}
	approve, changes := "", ""
	for _, participant := range append(slices.Clone(f.pull.Reviewers), f.pull.Participants...) {
		if !strings.EqualFold(participant.User.Name, f.viewer.Name) {
			continue
		}
		switch participant.Status {
		case "APPROVED":
			s.Verdict, approve = VerdictApprove, BlockedApproved
		case "NEEDS_WORK":
			s.Verdict = VerdictChanges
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
	// Bitbucket lets everyone decline and reopen who can read.
	offer(ActionClose, "")
	same := f.pull.FromRef.repositoryKey() == f.pull.ToRef.repositoryKey()
	if same && f.write || !same && own {
		offer(ActionSuggestion, "")
	}
	if edit {
		offer(ActionEdit, "")
		offer(ActionReviewers, "")
		if f.pull.Draft {
			offer(ActionReady, "")
		} else if f.drafts {
			offer(ActionDraft, "")
		}
	}
	if f.behind {
		s.UpdateMethods = []MergeMethod{MergeRebase}
		offer(ActionUpdateBranch, "")
	}
	if !f.write || len(f.strategies) == 0 {
		return s
	}
	for _, strategy := range f.strategies {
		if method := strategy.method(); !slices.Contains(s.Methods, method) {
			s.Methods = append(s.Methods, method)
			if method == MergeCommit {
				s.FastForward = strings.HasPrefix(strategy.ID, "ff")
			}
		}
	}
	s.CanDeleteBranch = same && f.pull.FromRef.DisplayID != f.defaultBranch
	blocked := ""
	switch {
	case f.pull.Draft:
		blocked = BlockedDraft
	case f.merge.conflicts():
		blocked = BlockedConflicts
	case !f.merge.CanMerge:
		blocked = BlockedRules
		// The server's own words say which of its rules it is.
		if len(f.merge.Vetoes) > 0 {
			blocked = cmp.Or(f.merge.Vetoes[0].Detail, f.merge.Vetoes[0].Summary, BlockedRules)
		}
	}
	offer(ActionMerge, blocked)
	s.AutoMerging = f.waiting
	switch {
	case f.waiting:
		offer(ActionCancelAutoMerge, "")
	case f.waits && !f.merge.CanMerge && !f.merge.conflicts() && !f.pull.Draft:
		offer(ActionAutoMerge, "")
	}
	return s
}

func (a bitbucketServerAdapter) pull(ctx context.Context, number int) (bitbucketServerPull, error) {
	var pull bitbucketServerPull
	err := a.get(ctx, bitbucketServerPath(number), &pull)
	return pull, err
}

// update changes a pull request. The server takes a part that is not named as
// one to remove, so all of them are.
func (a bitbucketServerAdapter) update(ctx context.Context, number int, change func(*bitbucketServerPull) error) error {
	for attempt := 0; ; attempt++ {
		pull, err := a.pull(ctx, number)
		if err != nil {
			return err
		}
		if err := change(&pull); err != nil {
			return err
		}
		reviewers := []any{}
		for _, reviewer := range pull.Reviewers {
			reviewers = append(reviewers, map[string]any{"user": map[string]any{"name": reviewer.User.Name}})
		}
		body := map[string]any{"version": pull.Version, "title": pull.Title, "description": pull.Description, "draft": pull.Draft,
			"reviewers": reviewers, "toRef": map[string]any{"id": pull.ToRef.ID}}
		err = a.send(ctx, http.MethodPut, bitbucketServerPath(number), body, nil)
		if attempt < bitbucketRetries && bitbucketOutdated(err) {
			// Someone changed it in between: start from what it is now.
			continue
		}
		return err
	}
}

// bitbucketRetries bounds how often a change is made again from the newest
// version. The server counts its own work as a change too, as after a push.
const bitbucketRetries = 3

// bitbucketOutdated says the server has a newer version than the one named.
func bitbucketOutdated(err error) bool {
	return err != nil && strings.Contains(err.Error(), "(HTTP 409)") && strings.Contains(err.Error(), "out-of-date")
}

func (a bitbucketServerAdapter) perform(ctx context.Context, request ChangeRequest, action Action) error {
	for attempt := 0; ; attempt++ {
		err := a.performOnce(ctx, request, action)
		if attempt >= bitbucketRetries || !bitbucketOutdated(err) || errors.Is(err, ErrBranchNotDeleted) {
			return err
		}
	}
}

func (a bitbucketServerAdapter) performOnce(ctx context.Context, request ChangeRequest, action Action) error {
	path := bitbucketServerPath(request.Number)
	pull, err := a.pull(ctx, request.Number)
	if err != nil {
		return err
	}
	if action.ExpectedHead != "" && pull.FromRef.LatestCommit != action.ExpectedHead {
		return ErrHeadMoved
	}
	version := "?version=" + strconv.Itoa(pull.Version)
	switch action.Kind {
	case ActionClose:
		return a.send(ctx, http.MethodPost, path+"/decline"+version, map[string]any{}, nil)
	case ActionReopen:
		return a.send(ctx, http.MethodPost, path+"/reopen"+version, map[string]any{}, nil)
	case ActionReady, ActionDraft:
		return a.update(ctx, request.Number, func(p *bitbucketServerPull) error {
			p.Draft = action.Kind == ActionDraft
			return nil
		})
	case ActionUpdateBranch:
		return a.send(ctx, http.MethodPost, bitbucketServerRebase(request.Number), map[string]any{"version": pull.Version}, nil)
	case ActionCancelAutoMerge:
		return a.send(ctx, http.MethodDelete, path+"/auto-merge", nil, nil)
	case ActionMerge, ActionAutoMerge:
		strategies, err := a.strategies(ctx)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(strategies, func(s bitbucketStrategy) bool { return s.method() == action.Method })
		if i < 0 {
			return errors.New("this repository does not allow this way of merging")
		}
		body := map[string]any{"strategyId": strategies[i].ID}
		if action.Message != "" && action.Method != MergeRebase {
			body["message"] = action.Message
		}
		if action.Kind == ActionAutoMerge {
			var merge bitbucketServerMerge
			if err := a.get(ctx, path+"/merge", &merge); err != nil {
				return err
			}
			if merge.CanMerge {
				return ErrNothingToWaitFor
			}
			body["autoMerge"] = true
		}
		if err := a.send(ctx, http.MethodPost, path+"/merge"+version, body, nil); err != nil || action.Kind == ActionAutoMerge || !action.DeleteBranch {
			return err
		}
		branch := map[string]any{"name": pull.FromRef.ID, "endPoint": pull.FromRef.LatestCommit, "dryRun": false}
		if err := a.send(ctx, http.MethodDelete, bitbucketServerBranch, branch, nil); err != nil {
			return fmt.Errorf("%w: %w", ErrBranchNotDeleted, err)
		}
		return nil
	}
	return errors.New("unsupported action")
}

func (a bitbucketServerAdapter) defaultBranch(ctx context.Context) (string, error) {
	var branch struct {
		Name string `json:"displayId"`
	}
	err := a.get(ctx, bitbucketServerRepos+"/default-branch", &branch)
	if serverLacks(err) {
		err = a.get(ctx, "{repository}/branches/default", &branch)
	}
	return branch.Name, err
}

func (a bitbucketServerAdapter) createOptions(ctx context.Context) (CreateOptions, error) {
	var repository bitbucketServerRepository
	if err := a.get(ctx, "{repository}", &repository); err != nil {
		return CreateOptions{}, err
	}
	options := CreateOptions{Project: repository.Project.Key + "/" + repository.Slug}
	if links := repository.Links.Self; len(links) > 0 {
		options.URL = safeWebURL(strings.TrimSuffix(links[0].Href, "/browse"))
	}
	if origin := repository.Origin; origin != nil {
		options.Parent = origin.Project.Key + "/" + origin.Slug
	}
	if repository.Archived {
		options.Blocked = ReadOnlyArchived
	}
	options.NoPush = !slices.ContainsFunc(a.writes(ctx), func(r bitbucketServerRepository) bool { return r.ID == repository.ID })
	var err error
	options.DefaultTarget, err = a.defaultBranch(ctx)
	return options, err
}

func (a bitbucketServerAdapter) create(ctx context.Context, request NewRequest) (ChangeRequest, error) {
	source, target := "refs/heads/"+request.Source, "refs/heads/"+request.Target
	from := map[string]any{"id": source}
	owner, name := request.sourceOwner()
	if owner != "" {
		from["repository"] = map[string]any{"slug": name, "project": map[string]any{"key": owner}}
	}
	body := map[string]any{"title": request.Title, "description": request.Body, "fromRef": from, "toRef": map[string]any{"id": target},
		"reviewers": a.defaultReviewers(ctx, owner, name, source, target)}
	if request.Draft {
		body["draft"] = true
	}
	var created bitbucketServerPull
	if err := a.send(ctx, http.MethodPost, "{repository}/pull-requests", body, &created); err != nil {
		return ChangeRequest{}, err
	}
	return created.changeRequest(), nil
}

// defaultReviewers are the people the repository asks to review by itself. Its
// page fills them in; its API leaves that to who calls it. owner and name say
// which fork the source is in, and are empty for the repository itself.
func (a bitbucketServerAdapter) defaultReviewers(ctx context.Context, owner, name, source, target string) []any {
	reviewers := []any{}
	var repository, fork bitbucketServerRepository
	viewer, err := a.account(ctx)
	if err != nil || a.get(ctx, "{repository}", &repository) != nil || repository.ID == 0 {
		return reviewers
	}
	fork.ID = repository.ID
	if owner != "" && a.get(ctx, "rest/api/latest/projects/"+url.PathEscape(owner)+"/repos/"+url.PathEscape(name), &fork) != nil {
		return reviewers
	}
	query := url.Values{"sourceRepoId": {strconv.FormatInt(fork.ID, 10)}, "targetRepoId": {strconv.FormatInt(repository.ID, 10)},
		"sourceRefId": {source}, "targetRefId": {target}}
	var people []bitbucketServerUser
	if a.get(ctx, "rest/default-reviewers/latest/projects/{owner}/repos/{slug}/reviewers?"+query.Encode(), &people) != nil {
		return reviewers
	}
	for _, person := range people {
		if person.Name != "" && !strings.EqualFold(person.Name, viewer.Name) {
			reviewers = append(reviewers, map[string]any{"user": map[string]any{"name": person.Name}})
		}
	}
	return reviewers
}

// bitbucketServerAnchorOf names the lines of a comment. A comment on several
// needs both a marker for its first line and the span it covers on each side.
func bitbucketServerAnchorOf(line LineTarget) map[string]any {
	kind := func(old, next int) string {
		switch {
		case old <= 0:
			return "ADDED"
		case next <= 0:
			return "REMOVED"
		}
		return "CONTEXT"
	}
	first, last := line.span()
	anchor := map[string]any{"path": line.Path, "line": last, "lineType": kind(line.OldLine, line.NewLine), "fileType": "TO", "diffType": "EFFECTIVE"}
	if line.oldSide() {
		anchor["fileType"] = "FROM"
	}
	if line.PreviousPath != "" && line.PreviousPath != line.Path {
		anchor["srcPath"] = line.PreviousPath
	}
	if !line.several() {
		return anchor
	}
	anchor["multilineMarker"] = map[string]any{"startLine": first, "startLineType": kind(line.StartOldLine, line.StartNewLine)}
	span := map[string]any{}
	side := func(name string, first, last int) {
		if first > 0 && last >= first {
			span[name+"SpanStart"], span[name+"SpanEnd"] = first, last
		}
	}
	oldFirst, newFirst := patchPlace(line.Patch, line.StartOldLine, line.StartNewLine)
	oldLast, newLast := line.OldLine, line.NewLine
	if oldLast <= 0 || newLast <= 0 {
		// The side the last line is not on ends before the next one there.
		atOld, atNew := patchPlace(line.Patch, line.OldLine, line.NewLine)
		if oldLast <= 0 {
			oldLast = atOld - 1
		}
		if newLast <= 0 {
			newLast = atNew - 1
		}
	}
	side("src", oldFirst, oldLast)
	side("dst", newFirst, newLast)
	anchor["multilineSpan"] = span
	return anchor
}

func (a bitbucketServerAdapter) comment(ctx context.Context, number int, id string) (path string, comment bitbucketServerComment, err error) {
	path = bitbucketServerPath(number) + "/comments/" + id
	err = a.get(ctx, path, &comment)
	return path, comment, err
}

func (a bitbucketServerAdapter) mutate(ctx context.Context, request ChangeRequest, mutation Mutation) error {
	comments := bitbucketServerPath(request.Number) + "/comments"
	post := func(body map[string]any) error {
		body["text"] = mutation.Body
		return a.send(ctx, http.MethodPost, comments, body, nil)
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
		return post(map[string]any{"anchor": bitbucketServerAnchorOf(mutation.Line)})
	case MutationApprove:
		return a.say(ctx, request.Number, VerdictApprove, mutation.HeadSHA)
	case MutationWithdraw:
		return a.say(ctx, request.Number, "", "")
	case MutationResolve:
		if !mutation.Discussion.Resolvable {
			return errors.New("this is not a comment thread")
		}
		path, comment, err := a.comment(ctx, request.Number, mutation.Discussion.ID)
		if err != nil {
			return err
		}
		change := map[string]any{"version": comment.Version}
		if comment.Severity == "BLOCKER" {
			// A task is done or open, where a thread is resolved or not.
			change["state"] = "OPEN"
			if mutation.Resolved {
				change["state"] = "RESOLVED"
			}
		} else {
			change["threadResolved"] = mutation.Resolved
		}
		return a.send(ctx, http.MethodPut, path, change, nil)
	case MutationEdit, MutationDelete:
		path, comment, err := a.comment(ctx, request.Number, mutation.Discussion.CommentID)
		if err != nil {
			return err
		}
		if mutation.Kind == MutationDelete {
			return a.send(ctx, http.MethodDelete, path+"?version="+strconv.Itoa(comment.Version), nil, nil)
		}
		return a.send(ctx, http.MethodPut, path, map[string]any{"version": comment.Version, "text": mutation.Body}, nil)
	}
	return fmt.Errorf("unsupported mutation %q", mutation.Kind)
}

var bitbucketServerStatus = map[Verdict]string{VerdictApprove: "APPROVED", VerdictChanges: "NEEDS_WORK", "": "UNAPPROVED"}

// say records the account's verdict; an empty one takes the last back.
func (a bitbucketServerAdapter) say(ctx context.Context, number int, verdict Verdict, head string) error {
	viewer, err := a.account(ctx)
	if err != nil {
		return err
	}
	body := map[string]any{"status": bitbucketServerStatus[verdict]}
	if head != "" {
		pull, err := a.pull(ctx, number)
		if err != nil {
			return err
		}
		if pull.FromRef.LatestCommit != head {
			return ErrHeadMoved
		}
		body["lastReviewedCommit"] = head
	}
	return a.send(ctx, http.MethodPut, bitbucketServerPath(number)+"/participants/"+url.PathEscape(viewer.Slug), body, nil)
}

// review sends the comments as drafts and publishes them with the verdict and
// the text, as one review.
func (a bitbucketServerAdapter) review(ctx context.Context, request ChangeRequest, review Review) error {
	path := bitbucketServerPath(request.Number)
	pull, err := a.pull(ctx, request.Number)
	if err != nil {
		return err
	}
	// The place of a comment is a place in the diff as it is now.
	if pull.FromRef.LatestCommit != review.HeadSHA {
		return ErrHeadMoved
	}
	var waiting struct {
		Values []json.RawMessage `json:"values"`
	}
	err = a.get(ctx, path+"/review?limit=1", &waiting)
	if err != nil && !serverLacks(err) {
		return err
	}
	if err != nil || len(waiting.Values) > 0 || len(review.Comments) == 0 {
		// An old server has no drafts, and publishing would send the ones the
		// account has already begun on the page.
		return a.reviewSingly(ctx, request, review)
	}
	var ids []int64
	for _, comment := range review.Comments {
		var draft bitbucketServerComment
		body := map[string]any{"text": comment.Body, "state": "PENDING", "anchor": bitbucketServerAnchorOf(comment.Line)}
		if err := a.send(ctx, http.MethodPost, path+"/comments", body, &draft); err != nil {
			a.discard(ctx, request.Number, ids)
			return err
		}
		ids = append(ids, draft.ID)
	}
	finish := map[string]any{"lastReviewedCommit": review.HeadSHA}
	if review.Body != "" {
		finish["commentText"] = review.Body
	}
	if review.Verdict != VerdictComment {
		finish["participantStatus"] = bitbucketServerStatus[review.Verdict]
	}
	if err := a.send(ctx, http.MethodPut, path+"/review", finish, nil); err != nil {
		a.discard(ctx, request.Number, ids)
		return err
	}
	return nil
}

// discard deletes drafts that were not published.
func (a bitbucketServerAdapter) discard(ctx context.Context, number int, ids []int64) {
	ctx = context.WithoutCancel(ctx)
	for _, id := range ids {
		if path, comment, err := a.comment(ctx, number, strconv.FormatInt(id, 10)); err == nil && comment.State == "PENDING" {
			_ = a.send(ctx, http.MethodDelete, path+"?version="+strconv.Itoa(comment.Version), nil, nil)
		}
	}
}

func (a bitbucketServerAdapter) reviewSingly(ctx context.Context, request ChangeRequest, review Review) error {
	return reviewSingly(ctx, a, request, review, func() error {
		return a.say(ctx, request.Number, review.Verdict, review.HeadSHA)
	})
}

// reviewSingly posts what a review says one after another, and then the
// verdict, for the servers that take no review as a whole.
func reviewSingly(ctx context.Context, a adapter, request ChangeRequest, review Review, say func() error) error {
	for i, comment := range review.Comments {
		if err := a.mutate(ctx, request, Mutation{Kind: MutationLineComment, Body: comment.Body, Line: comment.Line, HeadSHA: review.HeadSHA}); err != nil {
			return partlySent(i, false, err)
		}
	}
	if review.Body != "" {
		if err := a.mutate(ctx, request, Mutation{Kind: MutationComment, Body: review.Body}); err != nil {
			return partlySent(len(review.Comments), false, err)
		}
	}
	if review.Verdict == VerdictComment {
		return nil
	}
	return partlySent(len(review.Comments), review.Body != "", say())
}

func (a bitbucketServerAdapter) reviewerCandidates(ctx context.Context, request ChangeRequest, text string) ([]Person, bool, error) {
	endpoint := "rest/api/latest/users?limit=100&avatarSize=64&permission.1=REPO_READ&permission.1.projectKey={owner}&permission.1.repositorySlug={slug}"
	if text != "" {
		endpoint += "&filter=" + url.QueryEscape(text)
	}
	var found struct {
		Values []bitbucketServerUser `json:"values"`
		Last   bool                  `json:"isLastPage"`
	}
	if err := a.get(ctx, endpoint, &found); err != nil {
		return nil, false, err
	}
	root := bitbucketServerRoot(request.URL)
	var people []Person
	for _, user := range found.Values {
		if !strings.EqualFold(user.Name, request.Author) {
			people = append(people, user.person(root))
		}
	}
	return people, !found.Last, nil
}

func (a bitbucketServerAdapter) setReviewers(ctx context.Context, request ChangeRequest, change ReviewerChange) error {
	removed, added := usernames(change.Remove), usernames(change.Add)
	named := func(names []string, name string) bool {
		return slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(n, name) })
	}
	// One who has answered is asked again by taking them off first.
	pull, err := a.pull(ctx, request.Number)
	if err != nil {
		return err
	}
	answered := func(r bitbucketServerParticipant) bool {
		return named(added, r.User.Name) && r.Status != "" && r.Status != "UNAPPROVED"
	}
	if slices.ContainsFunc(pull.Reviewers, answered) {
		err := a.update(ctx, request.Number, func(p *bitbucketServerPull) error {
			p.Reviewers = slices.DeleteFunc(p.Reviewers, answered)
			return nil
		})
		if err != nil {
			return err
		}
	}
	return a.update(ctx, request.Number, func(p *bitbucketServerPull) error {
		p.Reviewers = slices.DeleteFunc(p.Reviewers, func(r bitbucketServerParticipant) bool { return named(removed, r.User.Name) })
		for _, name := range added {
			if !slices.ContainsFunc(p.Reviewers, func(r bitbucketServerParticipant) bool { return strings.EqualFold(r.User.Name, name) }) {
				p.Reviewers = append(p.Reviewers, bitbucketServerParticipant{User: bitbucketServerUser{Name: name}})
			}
		}
		return nil
	})
}

func (a bitbucketServerAdapter) edit(ctx context.Context, request ChangeRequest, edit RequestEdit) error {
	return a.update(ctx, request.Number, func(p *bitbucketServerPull) error {
		newTitle, newBody, err := edit.changed(p.Title, p.Description)
		if err != nil {
			return err
		}
		if newTitle {
			p.Title = edit.Title
		}
		if newBody {
			p.Description = edit.Body
		}
		if target := edit.newTarget(); target != "" {
			p.ToRef.ID = "refs/heads/" + target
		}
		return nil
	})
}

func (a bitbucketServerAdapter) applySuggestion(ctx context.Context, request ChangeRequest, choice SuggestionChoice) error {
	pull, err := a.pull(ctx, request.Number)
	if err != nil {
		return err
	}
	if pull.FromRef.LatestCommit != choice.HeadSHA {
		return ErrSuggestionMoved
	}
	path, comment, err := a.comment(ctx, request.Number, choice.CommentID)
	if err != nil {
		return err
	}
	// The server has no message of its own for the commit.
	body := map[string]any{"commentVersion": comment.Version, "pullRequestVersion": pull.Version, "suggestionIndex": choice.Index, "message": choice.message()}
	return a.send(ctx, http.MethodPost, path+"/apply-suggestion", body, nil)
}
