package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// ActionKind names something a user can do to a change request.
type ActionKind string

const (
	ActionMerge       ActionKind = "merge"
	ActionClose       ActionKind = "close"
	ActionReopen      ActionKind = "reopen"
	ActionReady       ActionKind = "ready"
	ActionDraft       ActionKind = "draft"
	ActionApprove     ActionKind = "approve"
	ActionComment     ActionKind = "comment"
	ActionReply       ActionKind = "reply"
	ActionLineComment ActionKind = "line-comment"
	ActionResolve     ActionKind = "resolve"
	// ActionAutoMerge has the server merge once what it waits for is done, and
	// ActionCancelAutoMerge takes that back.
	ActionAutoMerge       ActionKind = "auto-merge"
	ActionCancelAutoMerge ActionKind = "cancel-auto-merge"
	// ActionUpdateBranch has the server bring the source branch up to date
	// with its target.
	ActionUpdateBranch ActionKind = "update-branch"

	ActionRequestChanges ActionKind = "request-changes"
	// ActionWithdraw takes back the account's own approval, or its request for
	// changes.
	ActionWithdraw ActionKind = "withdraw"
	// ActionReviewers is to change who is asked to review.
	ActionReviewers ActionKind = "reviewers"
	// ActionEdit is to change the title and the description.
	ActionEdit ActionKind = "edit"
	// ActionSuggestion is to commit what a comment suggests.
	ActionSuggestion ActionKind = "suggestion"
)

type MergeMethod string

const (
	// MergeCommit keeps the branch's commits. How they land (a merge commit or
	// a fast-forward) is the project's setting on GitLab.
	MergeCommit MergeMethod = "merge"
	MergeSquash MergeMethod = "squash"
	MergeRebase MergeMethod = "rebase"
)

// Why an action cannot run now. The values are English UI text, so the app
// translates them like any other string.
const (
	BlockedDraft       = "Mark it as ready before merging"
	BlockedConflicts   = "Resolve the conflicts with the target branch first"
	BlockedChecking    = "The server is still checking whether this can merge. Refresh in a moment"
	BlockedBehind      = "Update the branch from its target first"
	BlockedRules       = "The target branch's rules do not allow this merge yet"
	BlockedPipeline    = "The pipeline has to succeed first"
	BlockedDiscussions = "Resolve all discussions first"
	BlockedApprovals   = "More approvals are required"
	BlockedChanges     = "A reviewer has requested changes"
	BlockedOwnRequest  = "You cannot approve your own request"
	BlockedApproved    = "You have already approved this"
	BlockedNoApproval  = "You are not allowed to approve this"
	BlockedOwnChanges  = "You cannot request changes on your own request"
	BlockedLocked      = "The conversation is locked: only people with write access can write in it"
	BlockedNoComment   = "You are not allowed to comment here"
	BlockedNoRequests  = "This project takes no pull or merge requests"
	BlockedNoOpening   = "Your account may not open requests in this project"
)

// Why nothing at all can be changed, as English UI text too.
const (
	ReadOnlyArchived = "This repository is archived, so nothing in it can be changed."
)

// Offer is an action the signed-in account may take on a request. Blocked is
// empty when it can run now, else why it cannot.
type Offer struct {
	Kind    ActionKind
	Blocked string
}

// Standing is what can be done to one request right now. A provider this app
// cannot write to has no offers.
type Standing struct {
	Offers []Offer
	// Methods are the ways of merging the project allows, the default first.
	Methods []MergeMethod
	// FastForward says MergeCommit moves the target without a merge commit.
	FastForward bool
	// CanDeleteBranch says a merge may also delete the source branch;
	// DeleteBranch is the project's default for it.
	CanDeleteBranch bool
	DeleteBranch    bool
	// Head is the source commit this standing was read at. A merge or an
	// approval names it, so the server refuses if the branch has moved.
	Head string
	// Viewer is the account the token belongs to, as comments name their
	// authors; empty when unknown.
	Viewer string
	// ViewerAvatar is their picture; empty when the host gives none.
	ViewerAvatar string
	// ServerMerges says the server decides how a merge lands and writes its
	// own commit, so there is no method or message to choose.
	ServerMerges bool
	// CanRerun says the account may run the request's checks again.
	CanRerun bool
	// AutoMerging says the server merges the request by itself later.
	AutoMerging bool
	// Verdict is what the account's own review says now; empty where it has
	// none, or where the server does not tell.
	Verdict Verdict
	// ReadOnly says why nothing at all can be changed, as UI text.
	ReadOnly string
	// SeveralLines says a comment on the diff can be on more than one line.
	SeveralLines bool
	// UpdateMethods are the ways the server can bring the source branch up to
	// date, the usual first: MergeCommit merges the target into it.
	UpdateMethods []MergeMethod
}

// Offer returns the offer of the given kind.
func (s Standing) Offer(kind ActionKind) (Offer, bool) {
	i := slices.IndexFunc(s.Offers, func(o Offer) bool { return o.Kind == kind })
	if i < 0 {
		return Offer{}, false
	}
	return s.Offers[i], true
}

// Action is a change to a request's own state. Review actions (comments,
// approvals) are Mutations.
type Action struct {
	// Kind is ActionMerge, ActionAutoMerge, ActionCancelAutoMerge, ActionClose,
	// ActionReopen, ActionReady, ActionDraft or ActionUpdateBranch.
	Kind ActionKind
	// Method is how to merge, or how to update the branch.
	Method MergeMethod
	// Message is the commit message of a merge; empty keeps the server's.
	Message      string
	DeleteBranch bool
	ExpectedHead string
}

// ErrBranchNotDeleted wraps a failure that came after a successful merge.
var ErrBranchNotDeleted = errors.New("merged, but the source branch was not deleted")

// ErrNothingToWaitFor is a request to merge later that would merge now: the
// checks ended between the question and the answer.
const ErrNothingToWaitFor = Notice("The checks have finished meanwhile. Look at the result, then merge")

// ErrHeadMoved refuses to judge or merge commits the reader has not seen.
const ErrHeadMoved = Notice("The branch has new commits since you read it. Refresh, then look at them first")

// adapter is one provider's way of writing. Everything provider specific about
// changing a request lives behind it.
type adapter interface {
	standing(context.Context, ChangeRequest) (Standing, error)
	perform(context.Context, ChangeRequest, Action) error
	mutate(context.Context, ChangeRequest, Mutation) error
	// commentText is what a comment says on the server now.
	commentText(context.Context, ChangeRequest, Discussion) (string, error)
	createOptions(context.Context) (CreateOptions, error)
	create(context.Context, NewRequest) (ChangeRequest, error)
	review(context.Context, ChangeRequest, Review) error
	reviewerCandidates(ctx context.Context, request ChangeRequest, text string) ([]Person, bool, error)
	setReviewers(context.Context, ChangeRequest, ReviewerChange) error
	edit(context.Context, ChangeRequest, RequestEdit) error
	applySuggestion(context.Context, ChangeRequest, SuggestionChoice) error
}

// writable lists the providers this app can change requests on.
func writable(provider Provider) bool {
	return provider == GitHub || provider == GitLab || provider == Gitea || provider == Gerrit || provider == Bitbucket
}

// CanWrite says the app has the write side of a provider.
func CanWrite(provider Provider) bool { return writable(provider) }

// CanCreate says the app can also open a request there. A Gerrit change is
// opened by pushing, not through its API.
func CanCreate(provider Provider) bool { return writable(provider) && provider != Gerrit }

var errNoWrite = errors.New("this hosting service is read-only in this app")

func (c *cliClient) adapter(ctx context.Context) (adapter, string, error) {
	if c == nil || c.runner == nil {
		return nil, "", errors.New("forge command runner is unavailable")
	}
	tool, err := c.runner.PullRequestTool(ctx)
	if err != nil {
		return nil, "", err
	}
	switch tool {
	case "gh":
		return githubAdapter{c}, tool, nil
	case "glab":
		return gitlabAdapter{c}, tool, nil
	case giteaTool:
		return giteaAdapter{c}, tool, nil
	case gerritTool:
		return gerritAdapter{c}, tool, nil
	case bitbucketServerTool:
		return bitbucketServerAdapter{c}, tool, nil
	case bitbucketCloudTool:
		return bitbucketCloudAdapter{c}, tool, nil
	}
	return nil, tool, errNoWrite
}

func (c *cliClient) requestAdapter(ctx context.Context, request ChangeRequest) (adapter, error) {
	if request.Number <= 0 {
		return nil, errors.New("change request number is required")
	}
	return c.providerAdapter(ctx, request.Provider)
}

// providerAdapter is the repository's adapter, which has to be provider's.
func (c *cliClient) providerAdapter(ctx context.Context, provider Provider) (adapter, error) {
	a, tool, err := c.adapter(ctx)
	if err != nil {
		return nil, err
	}
	if !providerMatchesTool(provider, tool) {
		return nil, errors.New("change request provider does not match repository")
	}
	return a, nil
}

func (c *cliClient) Standing(ctx context.Context, request ChangeRequest) (Standing, error) {
	a, err := c.requestAdapter(ctx, request)
	if errors.Is(err, errNoWrite) {
		return Standing{}, nil
	}
	if err != nil {
		return Standing{}, err
	}
	return a.standing(ctx, request)
}

func (c *cliClient) Perform(ctx context.Context, request ChangeRequest, action Action) error {
	switch action.Kind {
	case ActionMerge, ActionAutoMerge:
		if action.ExpectedHead == "" {
			return errors.New("the commit being merged is unknown; refresh the request")
		}
		if !slices.Contains([]MergeMethod{MergeCommit, MergeSquash, MergeRebase}, action.Method) {
			return fmt.Errorf("unsupported merge method %q", action.Method)
		}
		action.Message = strings.TrimSpace(action.Message)
	case ActionUpdateBranch:
		if action.ExpectedHead == "" {
			return errors.New("the commit being updated is unknown; refresh the request")
		}
	case ActionClose, ActionReopen, ActionReady, ActionDraft, ActionCancelAutoMerge:
	default:
		return fmt.Errorf("unsupported action %q", action.Kind)
	}
	a, err := c.requestAdapter(ctx, request)
	if err != nil {
		return err
	}
	return c.explainWrite(ctx, request.Provider, a.perform(ctx, request, action))
}

// run sends one call and decodes its JSON answer into out, when out is not nil.
func (c *cliClient) run(ctx context.Context, tool string, args []string, out any) error {
	output, err := c.runner.RunHostingCommand(ctx, tool, args)
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal([]byte(output), out); err != nil {
		return fmt.Errorf("decode the hosting server's answer: %w", err)
	}
	return nil
}
