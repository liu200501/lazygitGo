package forge

import (
	"context"
	"net/url"
	"strings"
)

// InboxKind is why a request is in the account's inbox.
type InboxKind string

const (
	// InboxReview are open requests whose review the account is asked for.
	InboxReview InboxKind = "review"
	// InboxCreated are the account's own open requests.
	InboxCreated InboxKind = "created"
	// InboxAssigned are open requests assigned to the account.
	InboxAssigned InboxKind = "assigned"
)

// InboxItem is a request of any repository the account can reach.
type InboxItem struct {
	ChangeRequest
	// Repository is owner/name, with every group on GitLab.
	Repository string
}

// InboxLimit is how many requests of a kind are listed, latest change first.
const InboxLimit = 50

// Inbox lists the account's open requests of one kind, across repositories. It
// leaves out those the app cannot read, for CountSkipped to tell of.
func (h RepositoryHost) Inbox(ctx context.Context, kind InboxKind) ([]InboxItem, error) {
	tool, err := h.c.runner.PullRequestTool(ctx)
	if err != nil {
		return nil, err
	}
	var items []InboxItem
	switch tool {
	case "gh":
		items, err = h.githubInbox(ctx, tool, kind)
	case "glab":
		items, err = h.gitlabInbox(ctx, tool, kind)
	case giteaTool:
		items, err = h.giteaInbox(ctx, tool, kind)
	default:
		return nil, errNoWrite
	}
	return items, explainRepositoryAccess(err)
}

func (h RepositoryHost) githubInbox(ctx context.Context, tool string, kind InboxKind) ([]InboxItem, error) {
	who := map[InboxKind]string{InboxReview: "review-requested:@me", InboxCreated: "author:@me", InboxAssigned: "assignee:@me"}[kind]
	query := url.Values{"q": {"is:pr is:open archived:false " + who}, "sort": {"updated"}, "order": {"desc"}, "per_page": {"50"}}
	var found struct {
		Items partialList[struct {
			Number    int        `json:"number"`
			Title     string     `json:"title"`
			URL       string     `json:"html_url"`
			Draft     bool       `json:"draft"`
			User      githubUser `json:"user"`
			CreatedAt string     `json:"created_at"`
			UpdatedAt string     `json:"updated_at"`
		}] `json:"items"`
	}
	if err := h.c.run(ctx, tool, []string{"api", "search/issues?" + query.Encode()}, &found); err != nil {
		return nil, err
	}
	requests, err := found.Items.listed(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]InboxItem, 0, len(requests))
	for _, item := range requests {
		address := safeWebURL(item.URL)
		items = append(items, InboxItem{Repository: requestRepository(address), ChangeRequest: ChangeRequest{
			Provider: GitHub, Number: item.Number, Title: item.Title, State: StateOpen, Draft: item.Draft, URL: address,
			Author: item.User.Login, AuthorAvatar: safeWebURL(item.User.AvatarURL),
			CreatedAt: parseTime(item.CreatedAt), UpdatedAt: parseTime(item.UpdatedAt)}})
	}
	return items, nil
}

func (h RepositoryHost) gitlabInbox(ctx context.Context, tool string, kind InboxKind) ([]InboxItem, error) {
	query := url.Values{"state": {"opened"}, "order_by": {"updated_at"}, "per_page": {"50"}}
	switch kind {
	case InboxCreated:
		query.Set("scope", "created_by_me")
	case InboxAssigned:
		query.Set("scope", "assigned_to_me")
	default:
		// The scope for reviews is newer than many servers; the name is not.
		var self gitlabUser
		if err := h.c.run(ctx, tool, []string{"api", "user"}, &self); err != nil {
			return nil, err
		}
		query.Set("scope", "all")
		query.Set("reviewer_username", self.Username)
	}
	var found partialList[struct {
		Number       int        `json:"iid"`
		Title        string     `json:"title"`
		URL          string     `json:"web_url"`
		Draft        bool       `json:"draft"`
		Author       gitlabUser `json:"author"`
		SourceBranch string     `json:"source_branch"`
		TargetBranch string     `json:"target_branch"`
		Source       int        `json:"source_project_id"`
		Target       int        `json:"target_project_id"`
		CreatedAt    string     `json:"created_at"`
		UpdatedAt    string     `json:"updated_at"`
	}]
	if err := h.c.run(ctx, tool, []string{"api", "merge_requests?" + query.Encode()}, &found); err != nil {
		return nil, err
	}
	requests, err := found.listed(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]InboxItem, 0, len(requests))
	for _, item := range requests {
		address := safeWebURL(item.URL)
		items = append(items, InboxItem{Repository: requestRepository(address), ChangeRequest: ChangeRequest{
			Provider: GitLab, Number: item.Number, Title: item.Title, State: StateOpen, Draft: item.Draft, URL: address,
			Author: item.Author.Username, AuthorAvatar: safeWebURL(item.Author.AvatarURL),
			SourceBranch: item.SourceBranch, TargetBranch: item.TargetBranch, CrossRepo: item.Source != item.Target,
			CreatedAt: parseTime(item.CreatedAt), UpdatedAt: parseTime(item.UpdatedAt)}})
	}
	return items, nil
}

func (h RepositoryHost) giteaInbox(ctx context.Context, tool string, kind InboxKind) ([]InboxItem, error) {
	who := map[InboxKind]string{InboxReview: "review_requested", InboxCreated: "created", InboxAssigned: "assigned"}[kind]
	query := url.Values{"type": {"pulls"}, "state": {"open"}, "limit": {"50"}, who: {"true"}}
	var found partialList[struct {
		Number     int       `json:"number"`
		Title      string    `json:"title"`
		URL        string    `json:"html_url"`
		User       giteaUser `json:"user"`
		CreatedAt  string    `json:"created_at"`
		UpdatedAt  string    `json:"updated_at"`
		Repository struct {
			FullName string `json:"full_name"`
		} `json:"repository"`
		Pull struct {
			Draft bool `json:"draft"`
		} `json:"pull_request"`
	}]
	if err := h.c.run(ctx, tool, []string{"api", "repos/issues/search?" + query.Encode()}, &found); err != nil {
		return nil, err
	}
	requests, err := found.listed(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]InboxItem, 0, len(requests))
	for _, item := range requests {
		items = append(items, InboxItem{Repository: item.Repository.FullName, ChangeRequest: ChangeRequest{
			Provider: Gitea, Number: item.Number, Title: item.Title, State: StateOpen,
			Draft: giteaDraft(item.Pull.Draft, item.Title), URL: safeWebURL(item.URL),
			Author: item.User.Login, AuthorAvatar: safeWebURL(item.User.AvatarURL),
			CreatedAt: parseTime(item.CreatedAt), UpdatedAt: parseTime(item.UpdatedAt)}})
	}
	return items, nil
}

// RequestProjectURL is the web address of the repository a request's address is
// in, "" when the address is not one of a request.
func RequestProjectURL(address string) string {
	for _, part := range []string{"/-/merge_requests/", "/merge_requests/", "/pull/", "/pulls/", "/pull-requests/"} {
		if at := strings.LastIndex(address, part); at > 0 {
			return address[:at]
		}
	}
	return ""
}

func requestRepository(address string) string {
	parsed, err := url.Parse(RequestProjectURL(address))
	if err != nil {
		return ""
	}
	return strings.Trim(parsed.Path, "/")
}
