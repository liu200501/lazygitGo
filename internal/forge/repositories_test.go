package forge

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
)

type hostRunner struct {
	tool   string
	answer func(args string) (string, error)
	// mu is held while it answers, as an answer may count the calls.
	mu    sync.Mutex
	calls []string
}

func (r *hostRunner) PullRequestTool(context.Context) (string, error) { return r.tool, nil }

func (r *hostRunner) RunHostingCommand(_ context.Context, _ string, args []string) (string, error) {
	call := strings.Join(args, " ")
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, call)
	return r.answer(call)
}

func TestListReadsEveryPageUpToTheLimit(t *testing.T) {
	page := func(count int) string {
		return "[" + strings.TrimSuffix(strings.Repeat(`{"full_name":"me/app","private":true,"clone_url":"https://github.com/me/app.git","ssh_url":"git@github.com:me/app.git","description":"a\n b","pushed_at":"2026-12-01T10:00:00Z"},`, count), ",") + "]"
	}
	sizes := []int{100, 100, 7}
	runner := &hostRunner{tool: "gh"}
	runner.answer = func(string) (string, error) { return page(sizes[len(runner.calls)-1]), nil }
	var pages []int
	var first HostedRepository
	more, err := NewRepositoryHost(runner).List(context.Background(), func(found []HostedRepository) {
		pages = append(pages, len(found))
		first = found[0]
	})
	if err != nil || more || !slices.Equal(pages, sizes) {
		t.Fatalf("pages = %v, more = %v, err = %v", pages, more, err)
	}
	if first.FullName != "me/app" || !first.Private || first.Description != "a b" || first.HTTPS == "" || first.SSH == "" || first.UpdatedAt.IsZero() {
		t.Fatalf("repository = %+v", first)
	}

	runner = &hostRunner{tool: "gh", answer: func(string) (string, error) { return page(100), nil }}
	more, err = NewRepositoryHost(runner).List(context.Background(), func([]HostedRepository) {})
	if err != nil || !more || len(runner.calls) != HostedRepositoryLimit/100 {
		t.Fatalf("an endless account: more = %v, calls = %d, err = %v", more, len(runner.calls), err)
	}
}

func TestGiteaListSurvivesSmallPages(t *testing.T) {
	// The server may be set to pages smaller than the 50 asked for.
	runner := &hostRunner{tool: giteaTool, answer: func(call string) (string, error) {
		if strings.HasSuffix(call, "page=3") {
			return "[]", nil
		}
		return `[{"full_name":"me/app"}]`, nil
	}}
	total := 0
	if _, err := NewRepositoryHost(runner).List(context.Background(), func(found []HostedRepository) { total += len(found) }); err != nil || total != 2 {
		t.Fatalf("read %d repositories, %v", total, err)
	}
}

func TestOwnersKeepTheAccountWithoutItsGroups(t *testing.T) {
	runner := &hostRunner{tool: "gh", answer: func(call string) (string, error) {
		if call == "api user" {
			return `{"login":"me"}`, nil
		}
		return "", errors.New("gh: HTTP 403")
	}}
	owners, err := NewRepositoryHost(runner).Owners(context.Background())
	if err == nil || len(owners) != 1 || owners[0].Name != "me" || !owners[0].Self {
		t.Fatalf("owners = %+v, %v", owners, err)
	}
}

func TestCreateRepository(t *testing.T) {
	self, group := RepositoryOwner{Name: "me", Self: true}, RepositoryOwner{Name: "team", group: 7}
	for _, test := range []struct {
		tool       string
		owner      RepositoryOwner
		visibility Visibility
		want       string
	}{
		{"gh", self, VisibilityPrivate, "api --method POST user/repos --raw-field name=app --raw-field description=Text --field private=true"},
		{"gh", group, VisibilityPublic, "api --method POST orgs/team/repos --raw-field name=app --raw-field description=Text --field private=false"},
		{"glab", self, "", "api --method POST projects --raw-field name=app --raw-field path=app --raw-field description=Text --raw-field visibility=private"},
		{"glab", group, VisibilityInternal, "api --method POST projects --raw-field name=app --raw-field path=app --raw-field description=Text --raw-field visibility=internal --raw-field namespace_id=7"},
		{giteaTool, group, VisibilityPrivate, `api --method POST orgs/team/repos --body {"auto_init":false,"description":"Text","name":"app","private":true}`},
	} {
		runner := &hostRunner{tool: test.tool, answer: func(string) (string, error) { return "{}", nil }}
		_, err := NewRepositoryHost(runner).Create(context.Background(),
			NewRepository{Owner: test.owner, Name: " app ", Description: "Text", Visibility: test.visibility})
		if err != nil || !slices.Equal(runner.calls, []string{test.want}) {
			t.Errorf("%s: %v\n got %q\nwant %q", test.tool, err, runner.calls, test.want)
		}
	}
	refused := &hostRunner{tool: "gh", answer: func(string) (string, error) { return "", fmt.Errorf("gh: no (HTTP 403)") }}
	_, err := NewRepositoryHost(refused).Create(context.Background(), NewRepository{Owner: self, Name: "app"})
	var access *AccessError
	if !errors.As(err, &access) || access.Hint != HintNoRepositories {
		t.Errorf("refused = %v", err)
	}
}
