package forge_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
)

const (
	liveGitHubCI = `name: CI
on: pull_request
jobs:
  passes:
    runs-on: ubuntu-latest
    steps:
      - run: echo "all good"
  breaks:
    runs-on: ubuntu-latest
    steps:
      - run: printf '\033[31mred text\033[0m\n'; echo "about to fail"; exit 3
`
	liveGitLabCI = `workflow:
  rules:
    - if: $CI_PIPELINE_SOURCE == "merge_request_event"
passes:
  script: echo "all good"
breaks:
  script:
    - echo "about to fail"
    - exit 3
`
)

// TestLiveChecks reads the log of a check that failed and runs it again. A
// Gitea or Forgejo target needs a runner that takes ubuntu-latest.
func TestLiveChecks(t *testing.T) {
	for _, target := range liveTargets(t) {
		file, text := "", liveGitHubCI
		switch target.Provider {
		case "github":
			file = ".github/workflows/ci.yml"
		case "gitlab":
			file, text = ".gitlab-ci.yml", liveGitLabCI
		case "gitea":
			file = ".gitea/workflows/ci.yml"
			if target.Name == "forgejo" {
				file = ".forgejo/workflows/ci.yml"
			}
		default:
			continue
		}
		t.Run(target.Name, func(t *testing.T) {
			t.Parallel()
			l := openLive(t, target)
			l.checks(file, text)
		})
	}
}

func (l *live) checks(file, text string) {
	request := l.create(l.branch("live/"+l.stamp+"/checks", file, text), "Live checks "+l.stamp, false)
	defer l.perform(request, forge.Action{Kind: forge.ActionClose})
	runner := l.client.(forge.CheckRunner)
	find := func(name string) (forge.Check, bool) {
		checks := l.detail(request).Checks
		i := slices.IndexFunc(checks, func(c forge.Check) bool { return strings.Contains(c.Name, name) })
		if i < 0 {
			return forge.Check{}, false
		}
		return checks[i], true
	}
	ended := func(name, not string) forge.Check {
		var check forge.Check
		for range 60 {
			var ok bool
			if check, ok = find(name); ok && check.Status == "completed" && check.Job != not {
				return check
			}
			time.Sleep(3 * time.Second)
		}
		l.Fatalf("%s did not end: %+v", name, check)
		return check
	}
	// job "none" never matches, so the first reading takes any.
	broken := ended("breaks", "none")
	l.Logf("failed check: %+v", broken)
	if !broken.Failed() || broken.URL == "" {
		l.Fatalf("the check should have failed and have a page: %+v", broken)
	}
	if !broken.Can(forge.CheckLog) {
		// An older server: nothing is offered, and asking is no failure either.
		if _, err := runner.CheckLog(l.ctx, broken); !errors.Is(err, forge.ErrNoCheckLog) {
			l.Fatalf("log of a server without logs: %v", err)
		}
		if err := runner.RerunChecks(l.ctx, request, []forge.Check{broken}, forge.CheckRerunFailed); !errors.Is(err, forge.ErrNoCheckRerun) {
			l.Fatalf("rerun on a server without it: %v", err)
		}
		l.Log("this server has neither logs nor re-runs; both were left out")
		return
	}
	log, err := runner.CheckLog(l.ctx, broken)
	l.must("read the log", err)
	if !strings.Contains(log, "about to fail") {
		l.Fatalf("log: %q", log)
	}
	if !l.standing(request).CanRerun {
		l.Fatal("the owner may run checks again")
	}
	for _, action := range []forge.CheckActions{forge.CheckRerun, forge.CheckRerunFailed, forge.CheckRerunAll} {
		offered := func() bool {
			return broken.Can(action) || action == forge.CheckRerunFailed && forge.CanRerunFailed([]forge.Check{broken})
		}
		// A run can go again once all of it has ended.
		for i := 0; i < 20 && !offered(); i++ {
			time.Sleep(3 * time.Second)
			broken = ended("breaks", "none")
		}
		checks := []forge.Check{broken}
		if !offered() {
			l.Logf("not offered: %d", action)
			continue
		}
		l.must("run again", runner.RerunChecks(l.ctx, request, checks, action))
		// GitHub and GitLab give the new job a new id; Gitea may keep it.
		if l.target.Provider == "gitea" {
			time.Sleep(4 * time.Second)
			broken = ended("breaks", "none")
		} else {
			broken = ended("breaks", broken.Job)
		}
		l.Logf("ran again (%d): %+v", action, broken)
	}
}
