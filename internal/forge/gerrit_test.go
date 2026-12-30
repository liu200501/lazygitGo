package forge

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

type gerritForgeRunner struct {
	root, project string
	output        string
	err           error
	endpoint      string
	endpoints     []string
	respond       func(string) (string, error)
	calls         int
}

func (r *gerritForgeRunner) PullRequestTool(context.Context) (string, error) {
	return gerritTool, nil
}

func (r *gerritForgeRunner) GerritTarget(context.Context) (string, string, error) {
	return r.root, r.project, nil
}

func (r *gerritForgeRunner) RunHostingCommand(_ context.Context, tool string, arguments []string) (string, error) {
	r.calls++
	r.endpoint = strings.Join(arguments, " ")
	r.endpoints = append(r.endpoints, r.endpoint)
	if r.respond != nil {
		return r.respond(r.endpoint)
	}
	return r.output, r.err
}

func TestGerritSearchMapsChangesAndVotes(t *testing.T) {
	runner := &gerritForgeRunner{root: "https://review.example.com/gerrit", project: "platform/tools", output: `[
		{
			"id":"platform/tools~main~Itest", "project":"platform/tools", "branch":"main",
			"change_id":"Itest", "subject":"Fix the parser", "status":"NEW", "work_in_progress":true,
			"hashtags":["ready","backend"], "updated":"2025-01-02 03:04:05.000000000", "_number":42,
			"owner":{"username":"alice", "avatars":[{"url":"/avatar.png", "height":64}]},
			"labels":{
				"Code-Review":{"all":[{"username":"bob","value":-2},{"username":"carol","value":2},{"username":"carol","value":0}]},
				"Verified":{"all":[{"username":"robot","value":1}]}
			}
		}
	]`}
	client := NewCLIClient(runner)
	items, err := client.Search(context.Background(), Query{State: FilterOpen, Page: 3}, 25)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("items = %#v", items)
	}
	item := items[0]
	if item.Provider != Gerrit || item.Number != 42 || item.Title != "Fix the parser" || !item.Draft {
		t.Errorf("summary = %#v", item)
	}
	if item.SourceBranch != "" || item.TargetBranch != "main" {
		t.Errorf("branches = %q -> %q", item.SourceBranch, item.TargetBranch)
	}
	if !reflect.DeepEqual(item.Labels, []string{"ready", "backend"}) {
		t.Errorf("hashtags = %q", item.Labels)
	}
	if item.ReviewDecision != "Code-Review -2 · Verified +1" {
		t.Errorf("decision = %q", item.ReviewDecision)
	}
	if item.URL != "https://review.example.com/gerrit/c/platform%2Ftools/+/42" {
		t.Errorf("URL = %q", item.URL)
	}
	if item.Author != "alice" || item.AuthorAvatar != "https://review.example.com/avatar.png" {
		t.Errorf("owner = %q, %q", item.Author, item.AuthorAvatar)
	}
	values, err := url.ParseQuery(strings.SplitN(runner.endpoint, "?", 2)[1])
	if err != nil {
		t.Fatal(err)
	}
	if values.Get("S") != "50" || values.Get("n") != "25" {
		t.Errorf("paging = %q", runner.endpoint)
	}
}

func TestGerritQueryUsesSupportedOperators(t *testing.T) {
	inZone(t, 0)
	endpoint, err := gerritChangeQuery(Query{
		State: FilterOpen, Text: "fix parser", Author: "@alice", Reviewer: "@bob",
		TargetBranch: "refs/heads/main", Label: "ready",
		UpdatedAfter: "2025-01-01", UpdatedBefore: "2025-01-31", Draft: DraftOnly,
		Page: 3,
	}, "platform/tools", 25)
	if err != nil {
		t.Fatal(err)
	}
	values, err := url.ParseQuery(strings.SplitN(endpoint, "?", 2)[1])
	if err != nil {
		t.Fatal(err)
	}
	query := values.Get("q")
	for _, expected := range []string{
		`project:"platform/tools"`, "status:open", `message:"fix parser"`,
		`owner:"alice"`, `reviewer:"bob"`, `branch:"refs/heads/main"`, `hashtag:"ready"`,
		`after:"2025-01-01 00:00:00 +0000"`, `before:"2025-01-31 23:59:59.999 +0000"`, "is:wip",
	} {
		if !strings.Contains(query, expected) {
			t.Errorf("query %q does not contain %q", query, expected)
		}
	}
	if values.Get("S") != "50" {
		t.Errorf("offset = %q", values.Get("S"))
	}
}

func TestGerritClosedExcludesMergedAndRejectsUnsupportedFilters(t *testing.T) {
	endpoint, err := gerritChangeQuery(Query{State: FilterClosed}, "p", 50)
	if err != nil {
		t.Fatal(err)
	}
	values, _ := url.ParseQuery(strings.SplitN(endpoint, "?", 2)[1])
	if values.Get("q") != `project:"p" status:abandoned` {
		t.Errorf("closed query = %q", values.Get("q"))
	}
	for _, query := range []Query{
		{SourceBranch: "feature"}, {Assignee: "alice"}, {OrderBy: SortCreated},
	} {
		if _, err := gerritChangeQuery(query, "p", 50); err == nil {
			t.Errorf("query %#v was accepted", query)
		}
	}
}

func TestGerritHasNoFacetsAndNeedsTheApprovedCommit(t *testing.T) {
	runner := &gerritForgeRunner{root: "https://review.example.com", project: "p"}
	client := NewCLIClient(runner)
	facets, err := client.Facets(context.Background())
	if err != nil || len(facets.People) != 0 || len(facets.Labels) != 0 || runner.calls != 0 {
		t.Fatalf("facets = %#v, calls = %d, error = %v", facets, runner.calls, err)
	}
	err = client.Mutate(context.Background(), ChangeRequest{Provider: Gerrit, Number: 42}, Mutation{Kind: MutationApprove})
	if err == nil || !strings.Contains(err.Error(), "commit being approved") || runner.calls != 0 {
		t.Fatalf("mutation error = %v", err)
	}
	if !providerMatchesTool(Gerrit, gerritTool) || providerMatchesTool(GitHub, gerritTool) {
		t.Fatal("Gerrit provider matching is incorrect")
	}
}

func TestGerritQueryRequiresProject(t *testing.T) {
	runner := &gerritForgeRunner{root: "https://review.example.com"}
	_, err := NewCLIClient(runner).Search(context.Background(), Query{}, 50)
	if err == nil || !strings.Contains(err.Error(), "project") {
		t.Fatalf("error = %v", err)
	}
	if !errors.Is(err, context.Canceled) && runner.calls != 0 {
		t.Fatalf("unexpected network calls = %d", runner.calls)
	}
}

func TestGerritDetailUsesCurrentPatchSetAndWholeDiff(t *testing.T) {
	const detailJSON = `{
		"id":"platform/tools~main~Itest", "project":"platform/tools", "branch":"main",
		"change_id":"Itest", "subject":"Fix parser", "status":"NEW", "_number":42,
		"submittable":true, "current_revision":"new-sha", "current_revision_number":2,
		"labels":{"Code-Review":{"all":[{"username":"alice","value":2},{"username":"bob","value":-1}]},
		"Verified":{"all":[{"username":"robot","value":1}]}},
		"revisions":{
			"old-sha":{"_number":1,"commit":{"commit":"old-sha","subject":"Old parser"}},
			"new-sha":{"_number":2,"files":{
				"/COMMIT_MSG":{"status":"M"},
				"new.go":{"status":"R","old_path":"old.go","lines_inserted":1,"lines_deleted":1},
				"image.bin":{"binary":true}
			},"commit":{
				"commit":"new-sha", "parents":[{"commit":"base-sha"}],
				"author":{"name":"Alice","date":"2025-01-02 03:04:05.000000000 -0700"},
				"subject":"Fix parser", "message":"Description\n\nChange-Id: Itest\n"}}
		},
		"messages":[{"id":"message-1","tag":"autogenerated:review","author":{"username":"alice"},
		"date":"2025-01-02 04:04:05.000000000","_revision_number":2,"message":"Patch Set 2: Code-Review+2"}]
	}`
	const commentsJSON = `{
		"new.go":[
			{"id":"thread-root","line":1,"patch_set":2,"updated":"2025-01-02 05:04:05.000000000","author":{"username":"bob"},"message":"Please fix","unresolved":true},
			{"id":"thread-reply","in_reply_to":"thread-root","line":1,"patch_set":2,"updated":"2025-01-02 05:05:05.000000000","author":{"username":"alice"},"message":"Done","unresolved":false}
		],
		"/COMMIT_MSG":[{"id":"message-comment","line":1,"patch_set":2,"updated":"2025-01-02 05:06:05.000000000","author":{"username":"bob"},"message":"Clarify this"}]
	}`
	patch := `From new-sha Mon Sep 17 00:00:00 2001
Subject: [PATCH] Fix parser
---
diff --git a/old.go b/new.go
similarity index 90%
rename from old.go
rename to new.go
index 1111111..2222222 100644
--- a/old.go
+++ b/new.go
@@ -1 +1 @@
-old line
+new line
diff --git a/image.bin b/image.bin
index 1111111..2222222 100644
GIT binary patch
literal 0
HcmV?d00001
` + "-- \n" + `2.39.2
`
	runner := &gerritForgeRunner{root: "https://review.example.com/gerrit", project: "platform/tools"}
	runner.respond = func(endpoint string) (string, error) {
		switch {
		case strings.HasPrefix(endpoint, "api changes/42/detail?"):
			return detailJSON, nil
		case endpoint == "api --raw changes/42/revisions/current/patch":
			return base64.StdEncoding.EncodeToString([]byte(patch)), nil
		case endpoint == "api changes/42/comments":
			return commentsJSON, nil
		default:
			return "", fmt.Errorf("unexpected endpoint %q", endpoint)
		}
	}
	detail, err := NewCLIClient(runner).Get(context.Background(), ChangeRequest{Provider: Gerrit, Number: 42})
	if err != nil {
		t.Fatal(err)
	}
	if detail.HeadSHA != "new-sha" || detail.BaseSHA != "base-sha" || detail.StartSHA != "base-sha" {
		t.Errorf("revision SHAs = %#v", detail)
	}
	if detail.ChangeID != "Itest" || detail.PatchSet != 2 || detail.MergeStatus != "Submittable" || len(detail.Commits) != 1 {
		t.Errorf("detail = %#v", detail)
	}
	if detail.Description != "Description\n\nChange-Id: Itest\n" {
		t.Errorf("description = %q", detail.Description)
	}
	if len(detail.Votes) != 3 || detail.Votes[0].Label != "Code-Review" || detail.Votes[0].Score != "+2" {
		t.Errorf("votes = %#v", detail.Votes)
	}
	if len(detail.Files) != 2 {
		t.Fatalf("files = %#v", detail.Files)
	}
	text, binary := detail.Files[1], detail.Files[0]
	if text.Path != "new.go" || text.PreviousPath != "old.go" || text.Status != "Renamed" || text.Truncated {
		t.Errorf("renamed file = %#v", text)
	}
	if !strings.Contains(text.Patch, "+new line") || text.Additions != 1 || text.Deletions != 1 {
		t.Errorf("renamed patch = %#v", text)
	}
	if binary.Path != "image.bin" || binary.Truncated || !strings.Contains(binary.Patch, "GIT binary patch") {
		t.Errorf("binary patch = %#v", binary)
	}
	byID := map[string]Discussion{}
	for _, discussion := range detail.Discussions {
		byID[discussion.ID] = discussion
	}
	thread := byID["thread-root"]
	if thread.Path != "new.go" || !thread.Resolved || thread.ResolvedBy != "alice" || len(thread.Replies) != 1 || thread.Outdated {
		t.Errorf("thread = %#v", thread)
	}
	comment := byID["message-comment"]
	if comment.Path != "" || comment.State != "Commit message" || comment.Kind != DiscussionGeneral {
		t.Errorf("magic comment = %#v", comment)
	}
	if len(runner.endpoints) != 3 {
		t.Errorf("endpoints = %q", runner.endpoints)
	}
}

func TestGerritFileAtDecodesPlainBase64(t *testing.T) {
	runner := &gerritForgeRunner{root: "https://review.example.com/gerrit", project: "platform/tools"}
	runner.respond = func(endpoint string) (string, error) {
		expected := "api --raw projects/{project}/commits/new-sha/files/dir%2Fa%20file.go/content"
		if endpoint != expected {
			return "", fmt.Errorf("endpoint = %q, want %q", endpoint, expected)
		}
		return base64.StdEncoding.EncodeToString([]byte("package sample\n")), nil
	}
	content, err := NewCLIClient(runner).(FileReader).FileAt(context.Background(), "dir/a file.go", "new-sha")
	if err != nil || content != "package sample\n" {
		t.Fatalf("content = %q, %v", content, err)
	}
}

func TestGerritTimeAcceptsTimestampWithoutZone(t *testing.T) {
	change := gerritChange{Updated: "2025-01-02 03:04:05.000000000"}
	if change.changeRequest("https://review.example.com").UpdatedAt.IsZero() {
		t.Fatal("Gerrit timestamp was not parsed")
	}
}
