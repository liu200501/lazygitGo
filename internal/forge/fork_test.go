package forge

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// answering is a runner that answers each call as the test says.
type answering struct {
	tool   string
	answer func(call string) (string, error)
	calls  []string
}

func (r *answering) PullRequestTool(context.Context) (string, error) { return r.tool, nil }
func (r *answering) RunHostingCommand(_ context.Context, _ string, args []string) (string, error) {
	call := strings.Join(args, " ")
	r.calls = append(r.calls, call)
	return r.answer(call)
}

func TestForkAnswersTheViewersCopy(t *testing.T) {
	forkPause = time.Millisecond
	looks := 0
	refused := errors.New("409 already forked")
	for _, test := range []struct {
		name, tool string
		answer     func(call string) (string, error)
	}{
		{"github waits for the copy", "gh", func(call string) (string, error) {
			if strings.Contains(call, "--method POST repos/{owner}/{repo}/forks") {
				return `{"full_name":"me/app","ssh_url":"git@h:me/app.git","clone_url":"https://h/me/app.git"}`, nil
			}
			if looks++; looks < 3 {
				return "", errors.New("404")
			}
			return `[{"name":"main"}]`, nil
		}},
		{"gitlab has one", "glab", func(call string) (string, error) {
			if strings.Contains(call, "/forks?owned=true") {
				return `[{"id":7,"path_with_namespace":"me/app","ssh_url_to_repo":"git@h:me/app.git","http_url_to_repo":"https://h/me/app.git","import_status":"finished"}]`, nil
			}
			return "", errors.New("asked for a second one: " + call)
		}},
		{"gitlab makes one", "glab", func(call string) (string, error) {
			switch {
			case strings.Contains(call, "/forks?owned=true"):
				return `[]`, nil
			case strings.Contains(call, "POST") && strings.HasSuffix(call, "/fork"):
				return `{"id":7,"path_with_namespace":"me/app","import_status":"scheduled"}`, nil
			}
			return `{"id":7,"path_with_namespace":"me/app","ssh_url_to_repo":"git@h:me/app.git","http_url_to_repo":"https://h/me/app.git","import_status":"finished"}`, nil
		}},
		{"gitea makes one", giteaTool, func(string) (string, error) {
			return `{"full_name":"me/app","ssh_url":"git@h:me/app.git","clone_url":"https://h/me/app.git"}`, nil
		}},
		{"gitea has one", giteaTool, func(call string) (string, error) {
			switch {
			case strings.Contains(call, "POST"):
				return "", refused
			case strings.HasSuffix(call, " user"):
				return `{"login":"me"}`, nil
			}
			return `[{"full_name":"you/app","owner":{"login":"you"}},{"full_name":"me/app","owner":{"login":"me"},"ssh_url":"git@h:me/app.git","clone_url":"https://h/me/app.git"}]`, nil
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			runner := &answering{tool: test.tool, answer: test.answer}
			fork, err := NewCLIClient(runner).Fork(context.Background())
			if want := (Fork{"me", "app", "git@h:me/app.git", "https://h/me/app.git"}); err != nil || fork != want {
				t.Fatalf("%+v, %v after %q", fork, err, runner.calls)
			}
		})
	}
}

func TestForkAddressReachesTheServerAsTheProjectDoes(t *testing.T) {
	fork := Fork{"me", "app-1", "git@github.com:me/app-1.git", "https://github.com/me/app-1.git"}
	server := Fork{"~ME", "app", "ssh://git@bb.example.com:7999/~me/app.git", "https://bb.example.com/scm/~me/app.git"}
	for _, test := range []struct {
		base string
		fork Fork
		want string
	}{
		{"git@github.com:octo/app.git", fork, "git@github.com:me/app-1.git"},
		{"git@github.com-work:octo/app.git", fork, "git@github.com-work:me/app-1.git"},
		{"https://github.com/octo/app", fork, "https://github.com/me/app-1.git"},
		{"https://me@github.com/octo/app.git", fork, "https://me@github.com/me/app-1.git"},
		{"ssh://git@10.0.0.4:7999/octo/app.git", server, "ssh://git@10.0.0.4:7999/~me/app.git"},
		{"http://10.0.0.4:7990/scm/octo/app.git", server, "http://10.0.0.4:7990/scm/~me/app.git"},
		{"/srv/git/octo/app.git", Fork{SSH: "/srv/git/me/app.git"}, "/srv/git/me/app.git"},
	} {
		if got, err := ForkAddress(test.base, test.fork); err != nil || got != test.want {
			t.Errorf("%s: %s, %v; want %s", test.base, got, err, test.want)
		}
	}
	if _, err := ForkAddress("git@github.com:octo/app.git", Fork{}); err == nil {
		t.Error("no address is taken for one")
	}
}

func TestTemplateSettings(t *testing.T) {
	text, settings := TemplateText("\ufeff---\r\nname: \"Bug report\"\r\ntitle: '[Bug] '\r\n---\r\n\r\nSteps:\r\n")
	if text != "Steps:" || settings["name"] != "Bug report" || settings["title"] != "[Bug] " {
		t.Errorf("%q %q", text, settings)
	}
	if text, settings := TemplateText("Text\n---\nmore\n"); text != "Text\n---\nmore" || settings != nil {
		t.Errorf("%q %q", text, settings)
	}
}
