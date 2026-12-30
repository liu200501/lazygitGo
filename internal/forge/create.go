package forge

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
)

// NewRequest describes a request to open. Source must already be on the server.
type NewRequest struct {
	Source, Target string
	// SourceProject is the path of the project the source branch is in, as
	// "owner/name", where that is not the request's own: a fork of it.
	SourceProject string
	Title, Body   string
	Draft         bool
	// Reviewers are asked as soon as the request is open.
	Reviewers []Person
}

// CreateOptions is what a new request starts from.
type CreateOptions struct {
	Provider      Provider
	DefaultTarget string
	// Project is the path of the project the request will be in and URL its
	// page. Parent is the path of the project that one was forked from.
	Project, URL, Parent string
	// Body is a description the project begins every request with.
	Body string
	// NoPush says the account may not push to the project: its branch has to be
	// in a fork. CanFork says that the app can make one.
	NoPush, CanFork bool
	// Blocked says, as UI text, why none can be opened here.
	Blocked string
}

// ErrReviewersNotAsked wraps a failure that came after a request was opened.
var ErrReviewersNotAsked = errors.New("created, but the reviewers were not asked")

func (c *cliClient) CreateOptions(ctx context.Context) (CreateOptions, error) {
	a, tool, err := c.adapter(ctx)
	if errors.Is(err, errNoWrite) {
		return CreateOptions{Provider: toolProvider(tool)}, nil
	}
	if err != nil {
		return CreateOptions{}, err
	}
	options, err := a.createOptions(ctx)
	options.Provider = toolProvider(tool)
	_, options.CanFork = a.(forker)
	return options, explainAccess(options.Provider, err)
}

// Create opens a request, then asks its reviewers. A failure of the second, or
// of a file, comes with the request that was opened all the same.
func (c *cliClient) Create(ctx context.Context, request NewRequest) (ChangeRequest, error) {
	request.Title = strings.TrimSpace(request.Title)
	request.Body = strings.TrimSpace(request.Body)
	switch {
	case request.Title == "":
		return ChangeRequest{}, errors.New("a title is required")
	case request.Source == "" || request.Target == "":
		return ChangeRequest{}, errors.New("source and target branches are required")
	case request.Source == request.Target && request.SourceProject == "":
		return ChangeRequest{}, errors.New("source and target must be different branches")
	}
	a, tool, err := c.adapter(ctx)
	if err != nil {
		return ChangeRequest{}, err
	}
	created, err := a.create(ctx, request)
	err = c.explainWrite(ctx, toolProvider(tool), err)
	if err != nil && !PostedWithoutFiles(err) || len(request.Reviewers) == 0 {
		return created, err
	}
	if asked := c.SetReviewers(ctx, created, ReviewerChange{Add: request.Reviewers}); asked != nil {
		err = errors.Join(err, fmt.Errorf("%w: %w", ErrReviewersNotAsked, asked))
	}
	return created, err
}

// sourceOwner splits the path of a fork into who has it and its name.
func (r NewRequest) sourceOwner() (owner, name string) {
	at := strings.LastIndex(r.SourceProject, "/")
	if at < 0 {
		return "", ""
	}
	return r.SourceProject[:at], r.SourceProject[at+1:]
}

// --- templates ---

// Template is a description a project keeps in its repository to begin a
// request or an issue with.
type Template struct {
	// Name is how it is chosen among several.
	Name string
	Path string
}

// templatePlaces are the folders a provider looks in, the first one first.
func templatePlaces(provider Provider) []string {
	switch provider {
	case GitHub:
		return []string{".github", ".", "docs"}
	case GitLab:
		return []string{".gitlab"}
	case Gitea:
		return []string{".forgejo", ".gitea", ".github", "."}
	}
	return nil
}

// TemplateFolders are the paths of a repository to list for its templates.
func TemplateFolders(provider Provider) []string {
	return templatePlaces(provider)
}

// RequestTemplates are the descriptions among the files of a repository that
// the provider offers for a new request, the one it takes by itself first.
func RequestTemplates(provider Provider, files []string) []Template {
	return templatesAmong(provider, files, "pull_request_template", "merge_request_templates")
}

// IssueTemplates are the same for a new issue. A form made of fields is not
// among them: it cannot be filled in as a text.
func IssueTemplates(provider Provider, files []string) []Template {
	return templatesAmong(provider, files, "issue_template", "issue_templates")
}

func templatesAmong(provider Provider, files []string, name, gitlabFolder string) []Template {
	var found []Template
	if provider == GitLab {
		for _, file := range files {
			if strings.EqualFold(path.Dir(file), ".gitlab/"+gitlabFolder) && strings.EqualFold(path.Ext(file), ".md") {
				found = append(found, Template{Name: strings.TrimSuffix(path.Base(file), path.Ext(file)), Path: file})
			}
		}
		// It fills in the one called Default by itself.
		slices.SortStableFunc(found, func(x, y Template) int {
			return boolOrder(strings.EqualFold(x.Name, "default"), strings.EqualFold(y.Name, "default"))
		})
		return found
	}
	text := func(file string) bool {
		return slices.Contains([]string{".md", ".txt", ""}, strings.ToLower(path.Ext(file)))
	}
	var several []Template
	for _, place := range templatePlaces(provider) {
		for _, file := range files {
			base := strings.TrimSuffix(path.Base(file), path.Ext(file))
			switch {
			case !text(file):
			case path.Dir(file) == place && strings.EqualFold(base, name):
				// Only the first of these counts.
				if len(found) == 0 {
					found = append(found, Template{Name: base, Path: file})
				}
			case path.Dir(path.Dir(file)) == place && strings.EqualFold(path.Base(path.Dir(file)), name) && !strings.EqualFold(base, "config"):
				several = append(several, Template{Name: base, Path: file})
			}
		}
	}
	return append(found, several...)
}

// boolOrder puts what is true before what is not.
func boolOrder(x, y bool) int {
	switch {
	case x == y:
		return 0
	case x:
		return -1
	}
	return 1
}

// TemplateText is what a template file begins a description with, and what its
// settings at the top say, which some have: "name", "title".
func TemplateText(content string) (text string, settings map[string]string) {
	content = strings.TrimPrefix(strings.ReplaceAll(content, "\r\n", "\n"), "\ufeff")
	if rest, ok := strings.CutPrefix(content, "---\n"); ok {
		top, body, closed := strings.Cut(rest+"\n", "\n---\n")
		if closed {
			settings = map[string]string{}
			for line := range strings.Lines(top) {
				key, value, _ := strings.Cut(line, ":")
				value = strings.TrimSpace(value)
				if n := len(value); n > 1 && value[0] == value[n-1] && (value[0] == '"' || value[0] == '\'') {
					value = value[1 : n-1]
				}
				settings[strings.TrimSpace(key)] = value
			}
			content = body
		}
	}
	return strings.TrimSpace(content), settings
}
