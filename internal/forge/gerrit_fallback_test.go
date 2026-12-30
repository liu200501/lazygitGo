package forge

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestGerritDetailWithoutPatchStillLoads(t *testing.T) {
	const detailJSON = `{
		"project":"platform/tools", "branch":"main", "change_id":"Itest", "subject":"Fix", "status":"NEW", "_number":42,
		"current_revision":"new-sha", "current_revision_number":1,
		"revisions":{"new-sha":{"_number":1,"files":{"file.go":{"status":"M","lines_inserted":1}},
		"commit":{"commit":"new-sha","subject":"Fix","message":"Fix the parser"}}}
	}`
	runner := &gerritForgeRunner{root: "https://review.example.com/gerrit", project: "platform/tools"}
	runner.respond = func(endpoint string) (string, error) {
		switch {
		case strings.HasPrefix(endpoint, "api changes/42/detail?"):
			return detailJSON, nil
		case endpoint == "api changes/42/comments":
			return `{}`, nil
		case endpoint == "api --raw changes/42/revisions/current/patch":
			return "", errors.New("patch too large")
		default:
			t.Fatalf("unexpected endpoint %q", endpoint)
			return "", nil
		}
	}
	detail, err := NewCLIClient(runner).Get(context.Background(), ChangeRequest{Provider: Gerrit, Number: 42})
	if err != nil {
		t.Fatal(err)
	}
	if detail.Description != "Fix the parser" || len(detail.Files) != 1 || !detail.Files[0].Truncated {
		t.Fatalf("detail = %#v", detail)
	}
}
