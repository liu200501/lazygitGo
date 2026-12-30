// Package forge presents GitHub, Bitbucket and Gitea pull requests and GitLab
// merge requests through one model. Provider-specific commands and response shapes stay
// behind Client so the application does not need to understand either CLI.
package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

type Provider string

const (
	GitHub    Provider = "github"
	GitLab    Provider = "gitlab"
	Bitbucket Provider = "bitbucket"
	// Gitea covers Gitea and Forgejo, which share one API.
	Gitea  Provider = "gitea"
	Gerrit Provider = "gerrit"
)

type State string

const (
	StateOpen   State = "open"
	StateClosed State = "closed"
	StateMerged State = "merged"
)

// ChangeRequest is the provider-neutral summary needed by the workspace page.
// Number is scoped to the repository, just like a GitHub PR number or GitLab IID.
type ChangeRequest struct {
	Provider Provider
	Number   int
	Title    string
	State    State
	Draft    bool
	// PatchSet is the current review revision number when the provider has one.
	PatchSet     int
	URL          string
	Author       string
	AuthorAvatar string
	SourceBranch string
	TargetBranch string
	// CrossRepo is set when the source branch lives in another repository (a
	// fork). SourceRepoURL is that repository's web address when the provider's
	// listing names it; empty means it is unknown, never "the same repository".
	CrossRepo      bool
	SourceRepoURL  string
	ReviewDecision string
	Labels         []string
	// LabelStyles are the labels' colors, where the listing gives them.
	LabelStyles map[string]LabelStyle
	// CreatedAt is when it was opened, zero when the provider does not say.
	CreatedAt time.Time
	UpdatedAt time.Time
	// EndedAt is when a merged or closed request ended; zero while it is open
	// or when the provider does not say. UpdatedAt moves with any later activity.
	EndedAt time.Time
}

// addLabel records a label and, where the server gave one, its color.
func (r *ChangeRequest) addLabel(name, color, textColor string) {
	if name = strings.TrimSpace(name); name == "" {
		return
	}
	r.Labels = append(r.Labels, name)
	if color == "" {
		return
	}
	if r.LabelStyles == nil {
		r.LabelStyles = map[string]LabelStyle{}
	}
	r.LabelStyles[name] = LabelStyle{Color: "#" + strings.TrimPrefix(color, "#"), TextColor: textColor}
}

// CommandRunner is the internal seam between the forge module and the local or
// SSH repository transport. Implementations choose the matching authenticated
// CLI and run it in the repository's working directory.
type CommandRunner interface {
	PullRequestTool(context.Context) (string, error)
	RunHostingCommand(context.Context, string, []string) (string, error)
}

// inputRunner is a transport that can hand a command its standard input: a
// request as long as a file does not fit into arguments.
type inputRunner interface {
	RunHostingInput(ctx context.Context, tool string, args []string, input string) (string, error)
}

// Client hides provider discovery, CLI arguments and incompatible JSON shapes.
// List returns at most the requested number of requests, newest first.
type Client interface {
	List(context.Context, int) ([]ChangeRequest, error)
	ListByState(context.Context, StateFilter, int) ([]ChangeRequest, error)
	Search(context.Context, Query, int) ([]ChangeRequest, error)
	SearchPage(ctx context.Context, query Query, after string, limit int) (RequestPage, error)
	ReviewDecisions(ctx context.Context, undecided []string) (map[int]string, error)
	Get(context.Context, ChangeRequest) (Detail, error)
	Mutate(context.Context, ChangeRequest, Mutation) error
	Capabilities(context.Context) (Capabilities, error)
	// Standing says what can be done to a request now; Perform does it.
	Standing(context.Context, ChangeRequest) (Standing, error)
	Perform(context.Context, ChangeRequest, Action) error
	// Review sends a verdict with what it says and its comments on the diff.
	Review(context.Context, ChangeRequest, Review) error
	ReviewerCandidates(ctx context.Context, request ChangeRequest, text string) (people []Person, more bool, err error)
	SetReviewers(context.Context, ChangeRequest, ReviewerChange) error
	EditRequest(context.Context, ChangeRequest, RequestEdit) error
	// ApplySuggestion commits the lines a comment proposes to the source branch.
	ApplySuggestion(context.Context, ChangeRequest, SuggestionChoice) error
	CreateOptions(context.Context) (CreateOptions, error)
	Create(context.Context, NewRequest) (ChangeRequest, error)
	Fork(context.Context) (Fork, error)
	Facets(context.Context) (Facets, error)
}

type cliClient struct{ runner CommandRunner }

func NewCLIClient(runner CommandRunner) Client { return &cliClient{runner: runner} }

// StateFilter chooses which requests a listing asks the provider for, so a
// tab like Merged is answered by the server rather than from a newest-100 slice.
type StateFilter string

const (
	FilterOpen   StateFilter = "open"
	FilterMerged StateFilter = "merged"
	FilterClosed StateFilter = "closed"
	FilterAll    StateFilter = "all"
)

func (c *cliClient) List(ctx context.Context, limit int) ([]ChangeRequest, error) {
	return c.ListByState(ctx, FilterAll, limit)
}

func (c *cliClient) ListByState(ctx context.Context, filter StateFilter, limit int) ([]ChangeRequest, error) {
	return c.Search(ctx, Query{State: filter}, limit)
}

// Search lists requests narrowed by text and filters, all answered by the
// provider. A query with only a state uses the plain list commands.
func (c *cliClient) Search(ctx context.Context, query Query, limit int) ([]ChangeRequest, error) {
	filter := query.State
	if filter == "" {
		filter = FilterAll
	}
	if c == nil || c.runner == nil {
		return nil, errors.New("forge command runner is unavailable")
	}
	if limit <= 0 {
		limit = 100
	}
	tool, err := c.runner.PullRequestTool(ctx)
	if err != nil {
		return nil, err
	}
	if isBitbucketTool(tool) {
		return c.searchBitbucket(ctx, tool, query, filter, limit)
	}
	if tool == giteaTool {
		return c.searchGitea(ctx, query, filter, limit)
	}
	if tool == gerritTool {
		return c.searchGerrit(ctx, query, limit)
	}
	page := max(query.Page, 1)
	var args []string
	switch tool {
	case "gh":
		return c.searchGitHub(ctx, query, filter, limit, page)
	case "glab":
		if query.filtered() {
			args = []string{"api", query.gitlabEndpoint(filter, limit)}
			break
		}
		args = []string{"mr", "list"}
		switch filter {
		case FilterMerged:
			args = append(args, "--merged")
		case FilterClosed:
			args = append(args, "--closed")
		case FilterAll:
			args = append(args, "--all")
		}
		args = append(args, "--per-page", strconv.Itoa(limit), "--page", strconv.Itoa(page), "--output", "json")
	default:
		return nil, fmt.Errorf("unsupported hosting tool %q", tool)
	}
	output, err := c.runner.RunHostingCommand(ctx, tool, args)
	if err != nil {
		return nil, err
	}
	return parseGitLab([]byte(output))
}

func (c *cliClient) searchGitHub(ctx context.Context, query Query, filter StateFilter, limit, page int) ([]ChangeRequest, error) {
	searches := query.githubSearches()
	found := make([][]ChangeRequest, len(searches))
	errs := make([]error, len(searches))
	var reads safego.Group
	for i, search := range searches {
		reads.Go(func() {
			// gh has no page option: read everything up to this page, drop the rest.
			output, err := c.runner.RunHostingCommand(ctx, "gh", []string{"pr", "list", "--state", string(filter), "--limit", strconv.Itoa(limit * page),
				"--json", githubRequestFields,
				"--search", search})
			if err == nil {
				found[i], err = readGitHubList(ctx, []byte(output))
			}
			errs[i] = err
		})
	}
	if err := reads.Wait(); err != nil {
		return nil, err
	}
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	items := slices.Concat(found...)
	if len(searches) > 1 {
		field, direction := query.sortValues()
		slices.SortStableFunc(items, func(x, y ChangeRequest) int {
			order := x.UpdatedAt.Compare(y.UpdatedAt)
			if field == SortCreated {
				order = x.CreatedAt.Compare(y.CreatedAt)
			}
			if direction == SortDescending {
				order = -order
			}
			return order
		})
	}
	return items[min(limit*(page-1), len(items)):min(limit*page, len(items))], nil
}

// githubRequestFields are what gh is asked for to fill in a githubRequest.
const githubRequestFields = "number,title,state,isDraft,url,author,headRefName,baseRefName,headRepository,headRepositoryOwner,isCrossRepository,createdAt,updatedAt,mergedAt,closedAt,reviewDecision,labels"

type githubRequest struct {
	Number         int    `json:"number"`
	Title          string `json:"title"`
	State          string `json:"state"`
	Draft          bool   `json:"isDraft"`
	URL            string `json:"url"`
	HeadRefName    string `json:"headRefName"`
	BaseRefName    string `json:"baseRefName"`
	IsCrossRepo    bool   `json:"isCrossRepository"`
	HeadRepository *struct {
		Name string `json:"name"`
	} `json:"headRepository"`
	HeadOwner *struct {
		Login string `json:"login"`
	} `json:"headRepositoryOwner"`
	UpdatedAt      string `json:"updatedAt"`
	MergedAt       string `json:"mergedAt"`
	ClosedAt       string `json:"closedAt"`
	ReviewDecision string `json:"reviewDecision"`
	Author         struct {
		Login string `json:"login"`
	} `json:"author"`
	CreatedAt string `json:"createdAt"`
	// Not a giteaLabel: gh gives a label's id as a string, "LA_kwDO…".
	Labels []struct {
		Name  string `json:"name"`
		Color string `json:"color"`
	} `json:"labels"`
}

func parseGitHub(data []byte) ([]ChangeRequest, error) {
	return readGitHubList(context.Background(), data)
}

func readGitHubList(ctx context.Context, data []byte) ([]ChangeRequest, error) {
	raw, _, err := decodeList[githubRequest](ctx, data)
	if err != nil {
		return nil, fmt.Errorf("decode GitHub pull requests: %w", err)
	}
	requests := make([]ChangeRequest, 0, len(raw))
	for _, item := range raw {
		requests = append(requests, item.changeRequest())
	}
	return requests, nil
}

func (item githubRequest) changeRequest() ChangeRequest {
	sourceRepo := ""
	if item.IsCrossRepo && item.HeadRepository != nil && item.HeadOwner != nil {
		sourceRepo = githubRepoURL(item.URL, item.HeadOwner.Login, item.HeadRepository.Name)
	}
	request := ChangeRequest{
		CrossRepo: item.IsCrossRepo, SourceRepoURL: sourceRepo,
		Provider: GitHub, Number: item.Number, Title: item.Title,
		State: normalizeState(item.State, false), Draft: item.Draft, URL: safeWebURL(item.URL),
		Author: item.Author.Login, AuthorAvatar: githubAvatar(item.URL, item.Author.Login), SourceBranch: item.HeadRefName, TargetBranch: item.BaseRefName,
		ReviewDecision: normalizeWords(item.ReviewDecision), Labels: []string{},
		CreatedAt: parseTime(item.CreatedAt), UpdatedAt: parseTime(item.UpdatedAt),
		EndedAt: endedTime(item.MergedAt, item.ClosedAt),
	}
	for _, label := range item.Labels {
		request.addLabel(label.Name, label.Color, "")
	}
	return request
}

// GitLab has changed some glab JSON field names over time. A small custom
// decoder accepts both API-style snake_case and CLI-style alternatives without
// exposing that compatibility work to callers.
func parseGitLab(data []byte) ([]ChangeRequest, error) {
	var raw []map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("decode GitLab merge requests: %w", err)
	}
	requests := make([]ChangeRequest, 0, len(raw))
	for _, item := range raw {
		number := intField(item, "iid", "number", "id")
		title := stringField(item, "title")
		stateText := stringField(item, "state")
		sourceProject, targetProject := intField(item, "source_project_id"), intField(item, "target_project_id")
		request := ChangeRequest{
			CrossRepo: sourceProject != 0 && targetProject != 0 && sourceProject != targetProject,
			Provider:  GitLab, Number: number, Title: title,
			State: normalizeState(stateText, boolField(item, "merged")),
			Draft: boolField(item, "draft", "work_in_progress") || strings.HasPrefix(strings.ToLower(strings.TrimSpace(title)), "draft:"),
			URL:   safeWebURL(stringField(item, "web_url", "webUrl", "url")), Author: nestedStringField(item, "author", "username", "login", "name"),
			AuthorAvatar: safeWebURL(nestedStringField(item, "author", "avatar_url", "avatarUrl")),
			SourceBranch: stringField(item, "source_branch", "sourceBranch"), TargetBranch: stringField(item, "target_branch", "targetBranch"),
			ReviewDecision: normalizeWords(stringField(item, "detailed_merge_status", "merge_status", "mergeStatus")),
			CreatedAt:      parseTime(stringField(item, "created_at", "createdAt")),
			UpdatedAt:      parseTime(stringField(item, "updated_at", "updatedAt")),
			EndedAt:        endedTime(stringField(item, "merged_at", "mergedAt"), stringField(item, "closed_at", "closedAt")),
		}
		var labels []gitlabLabel
		_ = json.Unmarshal(item["labels"], &labels)
		for _, label := range labels {
			request.addLabel(label.Name, label.Color, label.TextColor)
		}
		requests = append(requests, request)
	}
	return requests, nil
}

func normalizeState(value string, merged bool) State {
	if merged || strings.EqualFold(value, "merged") {
		return StateMerged
	}
	if strings.EqualFold(value, "closed") {
		return StateClosed
	}
	return StateOpen
}

func normalizeWords(value string) string {
	value = strings.TrimSpace(strings.ReplaceAll(value, "_", " "))
	if value == "" {
		return ""
	}
	return strings.ToUpper(value[:1]) + strings.ToLower(value[1:])
}

func parseTime(value string) time.Time {
	parsed, _ := time.Parse(time.RFC3339Nano, strings.TrimSpace(value))
	return parsed
}

func safeWebURL(value string) string {
	value = strings.TrimSpace(value)
	parsed, err := url.ParseRequestURI(value)
	if err != nil || parsed.Host == "" || parsed.User != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return ""
	}
	return value
}

func stringField(item map[string]json.RawMessage, names ...string) string {
	for _, name := range names {
		var value string
		if raw, ok := item[name]; ok && json.Unmarshal(raw, &value) == nil {
			return value
		}
	}
	return ""
}

func intField(item map[string]json.RawMessage, names ...string) int {
	for _, name := range names {
		var value int
		if raw, ok := item[name]; ok && json.Unmarshal(raw, &value) == nil {
			return value
		}
	}
	return 0
}

func boolField(item map[string]json.RawMessage, names ...string) bool {
	for _, name := range names {
		var value bool
		if raw, ok := item[name]; ok && json.Unmarshal(raw, &value) == nil && value {
			return true
		}
	}
	return false
}

func nestedStringField(item map[string]json.RawMessage, object string, names ...string) string {
	var nested map[string]json.RawMessage
	if raw, ok := item[object]; !ok || json.Unmarshal(raw, &nested) != nil {
		return ""
	}
	return stringField(nested, names...)
}

// githubAvatar is the picture GitHub serves for a login, on the same server as
// the pull request (github.com or an enterprise host).
func githubAvatar(requestURL, login string) string {
	parsed, err := url.Parse(requestURL)
	if login == "" || err != nil || parsed.Host == "" {
		return ""
	}
	return safeWebURL(parsed.Scheme + "://" + parsed.Host + "/" + url.PathEscape(login) + ".png?size=96")
}

// githubRepoURL is the web address of owner/name on the host of a pull request
// URL, or "" when the pieces do not make a safe address.
func githubRepoURL(requestURL, owner, name string) string {
	parsed, err := url.Parse(requestURL)
	if err != nil || parsed.Host == "" || owner == "" || name == "" {
		return ""
	}
	return safeWebURL(parsed.Scheme + "://" + parsed.Host + "/" + url.PathEscape(owner) + "/" + url.PathEscape(name))
}

// endedTime is the first of the given times that is set: when a request was
// merged, else when it was closed.
func endedTime(values ...string) time.Time {
	for _, value := range values {
		if t := parseTime(value); !t.IsZero() {
			return t
		}
	}
	return time.Time{}
}
