package forge

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// Facets are the names a filter can pick from: people who can author, be
// assigned or review, and the labels the project defines.
type Facets struct {
	People []string
	Labels []string
	// Viewer is the account the token belongs to; empty when unknown.
	Viewer string
}

// facetViewer is the username of the account in use, or "" when it cannot be read.
func (c *cliClient) facetViewer(ctx context.Context, tool string) string {
	var viewer struct {
		Login    string `json:"login"`
		Username string `json:"username"`
	}
	data, err := c.api(ctx, tool, "user")
	if err != nil || json.Unmarshal(data, &viewer) != nil {
		return ""
	}
	if tool == "glab" {
		return viewer.Username
	}
	return viewer.Login
}

// facetNames reads the names of a whole list. One too long to read in time
// still gives its first page.
func (c *cliClient) facetNames(ctx context.Context, tool, path string, keys []string) ([]string, error) {
	data, err := c.readPages(ctx, tool, path)
	if err != nil && ctx.Err() == nil {
		data, err = c.api(ctx, tool, path)
	}
	if err != nil {
		return nil, err
	}
	return namesFrom(data, keys), nil
}

// Facets reads people and labels from the provider. A part that cannot be read
// (a token without membership access, say) comes back empty rather than failing
// the other, so filters still offer what is known.
func (c *cliClient) Facets(ctx context.Context) (Facets, error) {
	if c == nil || c.runner == nil {
		return Facets{}, errors.New("forge command runner is unavailable")
	}
	tool, err := c.runner.PullRequestTool(ctx)
	if err != nil {
		return Facets{}, err
	}
	if isBitbucketTool(tool) {
		return c.bitbucketFacets(ctx, tool)
	}
	if tool == giteaTool {
		return c.giteaFacets(ctx)
	}
	if tool == gerritTool {
		// Gerrit's account directory may require privileges unavailable to an
		// otherwise readable change, so don't make filtering depend on it.
		return Facets{}, nil
	}
	var peoplePath, labelsPath string
	var personKeys []string
	switch tool {
	case "gh":
		peoplePath, labelsPath, personKeys = "repos/{owner}/{repo}/assignees?per_page=100", "repos/{owner}/{repo}/labels?per_page=100", []string{"login"}
	case "glab":
		peoplePath, labelsPath, personKeys = "projects/:fullpath/members/all?per_page=100", "projects/:fullpath/labels?per_page=100", []string{"username"}
	default:
		return Facets{}, errors.New("unsupported hosting tool " + tool)
	}
	var facets Facets
	var peopleErr, labelsErr error
	var reads safego.Group
	reads.Go(func() { facets.People, peopleErr = c.facetNames(ctx, tool, peoplePath, personKeys) })
	reads.Go(func() { facets.Labels, labelsErr = c.facetNames(ctx, tool, labelsPath, []string{"name"}) })
	reads.Go(func() { facets.Viewer = c.facetViewer(ctx, tool) })
	if err := reads.Wait(); err != nil {
		return Facets{}, err
	}
	if len(facets.People) == 0 && len(facets.Labels) == 0 {
		if peopleErr != nil {
			return facets, peopleErr
		}
		return facets, labelsErr
	}
	return facets, nil
}

func namesFrom(data []byte, keys []string) []string {
	var items []map[string]json.RawMessage
	if json.Unmarshal(data, &items) != nil {
		return nil
	}
	var names []string
	for _, item := range items {
		if name := strings.TrimSpace(stringField(item, keys...)); name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}
