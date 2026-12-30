package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// HostedRepository is a repository an account can reach, as a list to clone
// from shows it.
type HostedRepository struct {
	// FullName is owner/name, with every group on GitLab.
	FullName    string
	Description string
	HTTPS, SSH  string
	WebURL      string
	Private     bool
	Archived    bool
	Fork        bool
	UpdatedAt   time.Time
}

// RepositoryOwner is who a new repository can belong to: the account itself or
// an organisation or group it may create them in.
type RepositoryOwner struct {
	Name string
	// Self is the account's own space.
	Self bool
	// group is GitLab's namespace number.
	group int
}

type Visibility string

const (
	VisibilityPrivate Visibility = "private"
	// VisibilityInternal is GitLab's: anyone signed in to the server.
	VisibilityInternal Visibility = "internal"
	VisibilityPublic   Visibility = "public"
)

// NewRepository describes an empty repository to create.
type NewRepository struct {
	Owner       RepositoryOwner
	Name        string
	Description string
	Visibility  Visibility
}

// HostedRepositoryLimit is how many repositories are listed, latest first.
const HostedRepositoryLimit = 1000

// CanHostRepositories says the app can list and create repositories there.
func CanHostRepositories(provider Provider) bool {
	return provider == GitHub || provider == GitLab || provider == Gitea
}

// RepositoryHost lists and creates the repositories of one account.
type RepositoryHost struct{ c *cliClient }

func NewRepositoryHost(runner CommandRunner) RepositoryHost {
	return RepositoryHost{&cliClient{runner: runner}}
}

type githubRepository struct {
	FullName    string `json:"full_name"`
	Description string `json:"description"`
	HTTPS       string `json:"clone_url"`
	SSH         string `json:"ssh_url"`
	WebURL      string `json:"html_url"`
	Private     bool   `json:"private"`
	Internal    bool   `json:"internal"`
	Archived    bool   `json:"archived"`
	Fork        bool   `json:"fork"`
	UpdatedAt   string `json:"updated_at"`
	PushedAt    string `json:"pushed_at"`
}

// hosted reads GitHub's shape, which Gitea shares.
func (r githubRepository) hosted() HostedRepository {
	updated := parseTime(r.PushedAt)
	if updated.IsZero() {
		updated = parseTime(r.UpdatedAt)
	}
	return HostedRepository{FullName: r.FullName, Description: oneLine(r.Description), HTTPS: r.HTTPS, SSH: r.SSH,
		WebURL: safeWebURL(r.WebURL), Private: r.Private || r.Internal, Archived: r.Archived, Fork: r.Fork, UpdatedAt: updated}
}

type gitlabRepository struct {
	FullName    string    `json:"path_with_namespace"`
	Description string    `json:"description"`
	HTTPS       string    `json:"http_url_to_repo"`
	SSH         string    `json:"ssh_url_to_repo"`
	WebURL      string    `json:"web_url"`
	Visibility  string    `json:"visibility"`
	Archived    bool      `json:"archived"`
	Fork        *struct{} `json:"forked_from_project"`
	UpdatedAt   string    `json:"last_activity_at"`
}

func (r gitlabRepository) hosted() HostedRepository {
	return HostedRepository{FullName: r.FullName, Description: oneLine(r.Description), HTTPS: r.HTTPS, SSH: r.SSH,
		WebURL: safeWebURL(r.WebURL), Private: r.Visibility != "" && r.Visibility != "public", Archived: r.Archived,
		Fork: r.Fork != nil, UpdatedAt: parseTime(r.UpdatedAt)}
}

func oneLine(text string) string { return strings.Join(strings.Fields(text), " ") }

// List reads the account's repositories a page at a time, handing each page to
// found as it arrives. more says there are others past the limit.
func (h RepositoryHost) List(ctx context.Context, found func([]HostedRepository)) (more bool, err error) {
	tool, err := h.c.runner.PullRequestTool(ctx)
	if err != nil {
		return false, err
	}
	size, endpoint := 100, ""
	switch tool {
	case "gh":
		endpoint = "user/repos?sort=pushed&per_page=100&page=%d"
	case "glab":
		endpoint = "projects?membership=true&order_by=last_activity_at&per_page=100&page=%d"
	case giteaTool:
		// Servers cap a page at 50 unless told otherwise.
		size, endpoint = 50, "user/repos?limit=50&page=%d"
	default:
		return false, errNoWrite
	}
	total := 0
	for page := 1; ; page++ {
		repositories, err := h.page(ctx, tool, fmt.Sprintf(endpoint, page))
		if err != nil {
			return false, explainRepositoryAccess(err)
		}
		if len(repositories) > 0 {
			found(repositories)
		}
		total += len(repositories)
		// A Gitea server may be set to smaller pages than asked for, so there
		// only an empty one is the last.
		if len(repositories) == 0 || tool != giteaTool && len(repositories) < size {
			return false, nil
		}
		if total >= HostedRepositoryLimit {
			return true, nil
		}
	}
}

func (h RepositoryHost) page(ctx context.Context, tool, endpoint string) ([]HostedRepository, error) {
	args := []string{"api", endpoint}
	if tool == "glab" {
		return decodeHosted[gitlabRepository](ctx, h.c, tool, args)
	}
	return decodeHosted[githubRepository](ctx, h.c, tool, args)
}

func decodeHosted[T interface{ hosted() HostedRepository }](ctx context.Context, c *cliClient, tool string, args []string) ([]HostedRepository, error) {
	var items []T
	if err := c.run(ctx, tool, args, &items); err != nil {
		return nil, err
	}
	repositories := make([]HostedRepository, len(items))
	for i, item := range items {
		repositories[i] = item.hosted()
	}
	return repositories, nil
}

// explainRepositoryAccess is explainAccess for calls about no one repository,
// which need other permissions.
func explainRepositoryAccess(err error) error {
	if accessForbidden(err) {
		return &AccessError{HintNoRepositories, err}
	}
	return explainAccess("", err)
}

// Owners are where the account can create a repository, itself first. Where its
// organisations cannot be read it comes with the error.
func (h RepositoryHost) Owners(ctx context.Context) ([]RepositoryOwner, error) {
	tool, err := h.c.runner.PullRequestTool(ctx)
	if err != nil {
		return nil, err
	}
	var self struct {
		Login    string `json:"login"`
		Username string `json:"username"`
	}
	if err := h.c.run(ctx, tool, []string{"api", "user"}, &self); err != nil {
		return nil, explainRepositoryAccess(err)
	}
	name := self.Login
	if name == "" {
		name = self.Username
	}
	owners := []RepositoryOwner{{Name: name, Self: true}}
	var groups []struct {
		ID       int    `json:"id"`
		Login    string `json:"login"`
		Username string `json:"username"`
		FullPath string `json:"full_path"`
	}
	endpoint := "user/orgs?per_page=100"
	switch tool {
	case "glab":
		// Developers and up may create projects, unless the group says otherwise.
		endpoint = "groups?min_access_level=30&per_page=100&order_by=path"
	case giteaTool:
		endpoint = "user/orgs?limit=50"
	}
	if err := h.c.run(ctx, tool, []string{"api", endpoint}, &groups); err != nil {
		return owners, explainRepositoryAccess(err)
	}
	for _, group := range groups {
		owner := RepositoryOwner{Name: group.Login, group: group.ID}
		if tool == "glab" {
			owner.Name = group.FullPath
		} else if owner.Name == "" {
			owner.Name = group.Username
		}
		if owner.Name != "" {
			owners = append(owners, owner)
		}
	}
	return owners, nil
}

// Create makes an empty repository, with no first commit that a push of an
// existing one would collide with.
func (h RepositoryHost) Create(ctx context.Context, request NewRepository) (HostedRepository, error) {
	request.Name = strings.TrimSpace(request.Name)
	request.Description = strings.TrimSpace(request.Description)
	if request.Name == "" || request.Owner.Name == "" {
		return HostedRepository{}, errors.New("an owner and a name are required")
	}
	tool, err := h.c.runner.PullRequestTool(ctx)
	if err != nil {
		return HostedRepository{}, err
	}
	created, err := h.create(ctx, tool, request)
	return created, explainRepositoryAccess(err)
}

func (h RepositoryHost) create(ctx context.Context, tool string, request NewRepository) (HostedRepository, error) {
	private := request.Visibility != VisibilityPublic
	switch tool {
	case "gh":
		endpoint := "user/repos"
		if !request.Owner.Self {
			endpoint = "orgs/" + request.Owner.Name + "/repos"
		}
		args := writeAPIFields(http.MethodPost, endpoint, [][2]string{{"name", request.Name}, {"description", request.Description}})
		var created githubRepository
		err := h.c.run(ctx, tool, append(args, "--field", fmt.Sprintf("private=%t", private)), &created)
		return created.hosted(), err
	case "glab":
		visibility := request.Visibility
		if visibility == "" {
			visibility = VisibilityPrivate
		}
		fields := [][2]string{{"name", request.Name}, {"path", request.Name}, {"description", request.Description}, {"visibility", string(visibility)}}
		if !request.Owner.Self {
			fields = append(fields, [2]string{"namespace_id", fmt.Sprint(request.Owner.group)})
		}
		var created gitlabRepository
		err := h.c.run(ctx, tool, writeAPIFields(http.MethodPost, "projects", fields), &created)
		return created.hosted(), err
	case giteaTool:
		endpoint := "user/repos"
		if !request.Owner.Self {
			endpoint = "orgs/" + request.Owner.Name + "/repos"
		}
		body, err := json.Marshal(map[string]any{"name": request.Name, "description": request.Description, "private": private, "auto_init": false})
		if err != nil {
			return HostedRepository{}, err
		}
		var created githubRepository
		err = h.c.run(ctx, tool, []string{"api", "--method", http.MethodPost, endpoint, "--body", string(body)}, &created)
		return created.hosted(), err
	}
	return HostedRepository{}, errNoWrite
}
