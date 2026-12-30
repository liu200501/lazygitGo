package forge

import (
	"context"
	"testing"
)

func TestReadRequest(t *testing.T) {
	for tool, response := range map[string]string{
		"gh":                `{"number":7,"title":"Fuel","state":"OPEN","url":"https://github.com/octo/app/pull/7"}`,
		"glab":              `{"iid":7,"title":"Fuel","state":"opened","web_url":"https://gitlab.com/octo/app/-/merge_requests/7"}`,
		giteaTool:           `{"number":7,"title":"Fuel","state":"open"}`,
		bitbucketCloudTool:  `{"id":7,"title":"Fuel","state":"OPEN"}`,
		bitbucketServerTool: `{"id":7,"title":"Fuel","state":"OPEN"}`,
	} {
		runner := &fakeRunner{tool: tool, out: response}
		got, err := ReadRequest(context.Background(), runner, 7)
		if err != nil || got.Number != 7 || got.Title != "Fuel" || got.State != StateOpen || got.Provider != toolProvider(tool) {
			t.Errorf("%s: %+v, %v", tool, got, err)
		}
		if _, err := ReadRequest(context.Background(), runner, 8); err == nil {
			t.Errorf("%s: an answer for another request was taken", tool)
		}
		runner.out = "[]"
		if _, err := ReadRequest(context.Background(), runner, 7); err == nil {
			t.Errorf("%s: an empty answer was taken", tool)
		}
	}
	if _, err := ReadRequest(context.Background(), &fakeRunner{tool: "gh"}, -1); err == nil {
		t.Error("a negative number was asked for")
	}
}
