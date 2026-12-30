package forge

import (
	"context"
	"testing"
)

type faultyRunner struct{ tool string }

func (r faultyRunner) PullRequestTool(context.Context) (string, error) { return r.tool, nil }
func (faultyRunner) RunHostingCommand(context.Context, string, []string) (string, error) {
	panic("boom")
}

// Reads made side by side run on goroutines that no recover of the caller
// covers: their faults come back as errors.
func TestSideBySideReadsReturnFaults(t *testing.T) {
	ctx := context.Background()
	for _, tool := range []string{"gh", "glab"} {
		c := &cliClient{runner: faultyRunner{tool}}
		read := c.getGitHub
		if tool == "glab" {
			read = c.getGitLab
		}
		if _, err := read(ctx, 1); err == nil {
			t.Errorf("%s: a request with a faulty read had no error", tool)
		}
		if _, err := c.Facets(ctx); err == nil {
			t.Errorf("%s: facets with a faulty read had no error", tool)
		}
	}
	c := &cliClient{runner: faultyRunner{"gh"}}
	if _, err := c.searchGitHub(ctx, Query{}, "open", 10, 1); err == nil {
		t.Error("a search with a faulty read had no error")
	}
	if checks, err := c.gitlabChecks(ctx, &gitlabPipeline{ID: 1, ProjectID: 1}); len(checks) != 0 || err == nil {
		t.Errorf("checks = %v", checks)
	}
}
