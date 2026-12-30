package forge

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
)

// checkServer answers calls written "METHOD endpoint" or "endpoint", without
// their query, and refuses the rest as a server without them does.
type checkServer struct {
	tool    string
	answers map[string]string
	errs    map[string]error
	mu      sync.Mutex
	calls   []string
}

func (r *checkServer) PullRequestTool(context.Context) (string, error) { return r.tool, nil }

func (r *checkServer) RunHostingCommand(_ context.Context, _ string, args []string) (string, error) {
	r.mu.Lock()
	r.calls = append(r.calls, strings.Join(args, " "))
	r.mu.Unlock()
	method, endpoint := "", ""
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--method":
			method = args[i+1] + " "
			i++
		case "--body":
			i++
		case "--allow-escape-sequences":
		default:
			if endpoint == "" {
				endpoint, _, _ = strings.Cut(args[i], "?")
			}
		}
	}
	if err, ok := r.errs[method+endpoint]; ok {
		return "", err
	}
	if answer, ok := r.answers[method+endpoint]; ok {
		return answer, nil
	}
	return "", errors.New("Not Found (HTTP 404)")
}

func (r *checkServer) sent(call string) bool {
	return slices.ContainsFunc(r.calls, func(c string) bool { return strings.HasPrefix(c, call) })
}

func TestGitHubChecksCarryWhatCanBeDone(t *testing.T) {
	run := func(name, status, conclusion, app, link string) string {
		return `{"name":"` + name + `","status":"` + status + `","conclusion":"` + conclusion + `","html_url":"` + link + `","app":{"name":"x","slug":"` + app + `"}}`
	}
	const at = "https://github.com/o/r/actions/runs/"
	checks, _ := parseGitHubChecks([]byte(`{"check_runs":[` + strings.Join([]string{
		run("broken", "completed", "failure", "github-actions", at+"7/job/70"),
		run("fine", "completed", "success", "github-actions", at+"7/job/71"),
		run("left out", "completed", "skipped", "github-actions", at+"7/job/72"),
		run("other CI", "completed", "failure", "circleci", "https://ci.example.com/1"),
		run("done early", "completed", "failure", "github-actions", at+"8/job/80"),
		run("still going", "in_progress", "", "github-actions", at+"8/job/81"),
	}, ",") + `]}`))
	all := CheckLog | CheckRerun | CheckRerunFailed | CheckRerunAll
	for i, want := range []CheckActions{all, all, all &^ CheckLog, 0, CheckLog, 0} {
		if checks[i].Actions != want {
			t.Errorf("%s: actions = %b, want %b", checks[i].Name, checks[i].Actions, want)
		}
	}
	calls := planReruns(checks, CheckRerunFailed)
	if len(calls) != 1 || calls[0].run != "7" || calls[0].action != CheckRerunFailed {
		t.Errorf("failed checks run again with %+v", calls)
	}
	if calls := planReruns(checks, CheckRerunAll); len(calls) != 1 {
		t.Errorf("one run started %d times", len(calls))
	}
}

func TestCheckLogsAndReruns(t *testing.T) {
	const bitbucketTarget = `{"target":{"type":"pipeline_ref_target","ref_type":"branch","ref_name":"f","commit":{"hash":"abc","links":{}},"selector":{"type":"default"}}}`
	tests := []struct {
		name, tool string
		provider   Provider
		check      Check
		log        string
		action     CheckActions
		answers    map[string]string
		rerun      string
	}{
		{"github job", "gh", GitHub, Check{Run: "7", Job: "70"}, "repos/{owner}/{repo}/actions/jobs/70/logs", CheckRerun, nil, "POST repos/{owner}/{repo}/actions/jobs/70/rerun"},
		{"github failed", "gh", GitHub, Check{Run: "7", Job: "70"}, "repos/{owner}/{repo}/actions/jobs/70/logs", CheckRerunFailed, nil, "POST repos/{owner}/{repo}/actions/runs/7/rerun-failed-jobs"},
		{"gitlab job", "glab", GitLab, Check{Run: "5/9", Job: "90"}, "projects/5/jobs/90/trace", CheckRerun, nil, "POST projects/5/jobs/90/retry"},
		{"gitlab failed", "glab", GitLab, Check{Run: "5/9", Job: "90"}, "projects/5/jobs/90/trace", CheckRerunFailed, nil, "POST projects/5/pipelines/9/retry"},
		{"gitlab request pipeline", "glab", GitLab, Check{Run: "5/9", Job: "90"}, "projects/5/jobs/90/trace", CheckRerunAll,
			map[string]string{"projects/5/pipelines/9": `{"source":"merge_request_event"}`}, "POST projects/:fullpath/merge_requests/3/pipelines"},
		{"gitlab branch pipeline", "glab", GitLab, Check{Run: "5/9", Job: "90"}, "projects/5/jobs/90/trace", CheckRerunAll,
			map[string]string{"projects/5/pipelines/9": `{"source":"push","ref":"topic/a"}`}, "POST projects/5/pipeline?ref=topic%2Fa"},
		{"gitea job", giteaTool, Gitea, Check{Run: "4", Job: "40"}, "{repository}/actions/jobs/40/logs", CheckRerun, nil, "POST {repository}/actions/runs/4/jobs/40/rerun"},
		{"bitbucket pipeline", bitbucketCloudTool, Bitbucket, Check{Run: "{p}", Job: "{s}"}, "{repository}/pipelines/%7Bp%7D/steps/%7Bs%7D/log", CheckRerunAll,
			map[string]string{"{repository}/pipelines/%7Bp%7D": bitbucketTarget}, "POST {repository}/pipelines/ --body " +
				`{"target":{"type":"pipeline_ref_target","ref_type":"branch","ref_name":"f","commit":{"hash":"abc"},"selector":{"type":"default"}}}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			endpoint, _, _ := strings.Cut(strings.TrimPrefix(test.rerun, "POST "), " --body")
			endpoint, _, _ = strings.Cut(endpoint, "?")
			server := &checkServer{tool: test.tool, answers: map[string]string{test.log: "the log", "POST " + endpoint: "{}"}}
			for key, answer := range test.answers {
				server.answers[key] = answer
			}
			ci := NewCLIClient(server).(CheckRunner)
			check := test.check
			check.Status, check.Conclusion, check.Actions = "completed", "failure", CheckLog|test.action
			if log, err := ci.CheckLog(context.Background(), check); err != nil || log != "the log" {
				t.Errorf("log = %q, %v; calls %q", log, err, server.calls)
			}
			if err := ci.RerunChecks(context.Background(), ChangeRequest{Provider: test.provider, Number: 3}, []Check{check}, test.action); err != nil {
				t.Errorf("rerun: %v; calls %q", err, server.calls)
			}
			if !server.sent("api --method " + test.rerun) {
				t.Errorf("no %q in %q", test.rerun, server.calls)
			}
		})
	}
}

func TestMissingCheckFeaturesAreTold(t *testing.T) {
	ctx := context.Background()
	check := Check{Status: "completed", Conclusion: "failure", Run: "7", Job: "70", Actions: CheckLog | CheckRerun}
	ci := func(errs map[string]error) CheckRunner {
		return NewCLIClient(&checkServer{tool: "gh", errs: errs}).(CheckRunner)
	}
	if _, err := ci(nil).CheckLog(ctx, check); !errors.Is(err, ErrNoCheckLog) {
		t.Errorf("a missing log is %v", err)
	}
	if _, err := ci(nil).CheckLog(ctx, Check{}); !errors.Is(err, ErrNoCheckLog) {
		t.Errorf("a check without a log is %v", err)
	}
	request := ChangeRequest{Provider: GitHub, Number: 3}
	if err := ci(nil).RerunChecks(ctx, request, []Check{check}, CheckRerun); !errors.Is(err, ErrNoCheckRerun) {
		t.Errorf("a missing rerun is %v", err)
	}
	if err := ci(nil).RerunChecks(ctx, request, []Check{{}}, CheckRerunAll); !errors.Is(err, ErrNoCheckRerun) {
		t.Errorf("nothing to rerun is %v", err)
	}
	const rerun = "POST repos/{owner}/{repo}/actions/jobs/70/rerun"
	var access *AccessError
	err := ci(map[string]error{rerun: errors.New("Must have admin rights to Repository. (HTTP 403)")}).RerunChecks(ctx, request, []Check{check}, CheckRerun)
	if !errors.As(err, &access) || access.Hint != HintRerunNoAccess {
		t.Errorf("a refused rerun is %v", err)
	}
	err = ci(map[string]error{rerun: errors.New("The workflow run containing this job is already running (HTTP 403)")}).RerunChecks(ctx, request, []Check{check}, CheckRerun)
	if err == nil || errors.As(err, &access) && strings.Contains(err.Error(), HintRerunNoAccess) {
		t.Errorf("a run still going is taken for a missing permission: %v", err)
	}
}

func TestGitLabJobsBecomeChecks(t *testing.T) {
	const base = "projects/5/pipelines/9"
	server := &checkServer{tool: "glab", answers: map[string]string{
		base + "/jobs": `[{"id":1,"name":"test","stage":"check","status":"failed","web_url":"https://gitlab.com/g/p/-/jobs/1"},
			{"id":2,"name":"lint","status":"failed","allow_failure":true},{"id":3,"name":"deploy","status":"manual"},
			{"id":4,"name":"old","status":"success","archived":true},{"id":5,"name":"odd","status":"waiting_for_resource"}]`,
		base + "/bridges": `[{"id":6,"name":"child","status":"success","downstream_pipeline":{"web_url":"https://gitlab.com/g/q/-/pipelines/10"}}]`,
	}}
	client := NewCLIClient(server).(*cliClient)
	checks, _ := client.gitlabChecks(context.Background(), &gitlabPipeline{ID: 9, ProjectID: 5, Source: "push", Status: "failed"})
	want := []Check{
		{Name: "test", Status: "completed", Conclusion: "failure", Actions: CheckLog | CheckRerun | CheckRerunFailed | CheckRerunAll},
		{Name: "lint", Status: "completed", Conclusion: "allowed_failure", Actions: CheckLog | CheckRerun | CheckRerunAll},
		{Name: "deploy", Status: "completed", Conclusion: "manual", Actions: CheckRerunAll},
		{Name: "old", Status: "completed", Conclusion: "success", Actions: CheckLog},
		{Name: "odd", Status: "queued", Actions: CheckRerunAll},
		{Name: "child", Status: "completed", Conclusion: "success", Actions: CheckRerunAll},
	}
	if len(checks) != len(want) {
		t.Fatalf("checks = %+v", checks)
	}
	for i, w := range want {
		got := checks[i]
		if got.Name != w.Name || got.Status != w.Status || got.Conclusion != w.Conclusion || got.Actions != w.Actions {
			t.Errorf("check %d = %+v, want %+v", i, got, w)
		}
	}
	if checks[5].URL != "https://gitlab.com/g/q/-/pipelines/10" {
		t.Errorf("a pipeline elsewhere opens %q", checks[5].URL)
	}
	if checks, err := client.gitlabChecks(context.Background(), &gitlabPipeline{ID: 1, ProjectID: 1}); len(checks) != 0 || err == nil {
		t.Errorf("an unreadable pipeline gave %+v", checks)
	}
}

func TestGiteaOffersWhatTheServerHas(t *testing.T) {
	status := func() []Check {
		return []Check{{Name: "test", Status: "completed", Conclusion: "failure", URL: "https://git.example.com/t/a/actions/runs/3/jobs/0"}}
	}
	answers := map[string]string{
		"{repository}/actions/runs":         `{"workflow_runs":[{"id":4}]}`,
		"{repository}/actions/runs/4/jobs":  `{"total_count":1,"jobs":[{"id":40,"run_id":4,"status":"completed","html_url":"https://git.example.com/t/a/actions/runs/3/jobs/0"}]}`,
		"{repository}/actions/jobs/40/logs": "log",
	}
	notAllowed := errors.New("Method Not Allowed (HTTP 405)")
	const gitea = "{repository}/actions/runs/4"
	for _, test := range []struct {
		name    string
		answers map[string]string
		errs    map[string]error
		want    CheckActions
		post    string
	}{
		{"nothing", nil, nil, 0, ""},
		{"logs only", answers, nil, CheckLog, ""},
		{"gitea", answers, map[string]error{gitea + "/rerun": notAllowed, gitea + "/rerun-failed-jobs": notAllowed, gitea + "/jobs/40/rerun": notAllowed},
			CheckLog | CheckRerun | CheckRerunFailed | CheckRerunAll, gitea + "/jobs/40/rerun"},
		{"forgejo", answers, map[string]error{gitea + "/rerun": notAllowed, forgejoRerunPath("40"): notAllowed},
			CheckLog | CheckRerun | CheckRerunAll, forgejoRerunPath("40")},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := &checkServer{tool: giteaTool, answers: test.answers, errs: test.errs}
			client := NewCLIClient(server).(*cliClient)
			checks := status()
			client.giteaCheckActions(context.Background(), "abc", checks)
			if checks[0].Actions != test.want {
				t.Fatalf("actions = %b, want %b", checks[0].Actions, test.want)
			}
			if test.post != "" {
				_ = client.RerunChecks(context.Background(), ChangeRequest{Provider: Gitea, Number: 1}, checks, CheckRerun)
				if !server.sent("api --method POST " + test.post) {
					t.Errorf("no POST to %s in %q", test.post, server.calls)
				}
			}
		})
	}
}

func TestBitbucketStepsReplaceTheirPipeline(t *testing.T) {
	checks := []Check{
		{Name: "Pipeline", Status: "completed", Conclusion: "failure", URL: "https://bitbucket.org/team/app/pipelines/results/12"},
		{Name: "Other CI", Status: "completed", Conclusion: "success", URL: "https://ci.example.com/3"},
	}
	const steps = `{"values":[{"uuid":"{s1}","name":"Test","pipeline":{"uuid":"{p}"},"state":{"name":"COMPLETED","result":{"name":"FAILED"}}},
		{"uuid":"{s2}","pipeline":{"uuid":"{p}"},"state":{"name":"COMPLETED","result":{"name":"NOT_RUN"}}}]}`
	server := &checkServer{tool: bitbucketCloudTool, answers: map[string]string{"{repository}/pipelines/12/steps": steps, "user": "{}"}}
	got := NewCLIClient(server).(*cliClient).bitbucketPipelineChecks(context.Background(), checks)
	if len(got) != 3 || got[0].Name != "Test" || got[0].Actions != CheckLog|CheckRerunAll || got[1].Name != "Step 2" || got[1].Conclusion != "skipped" ||
		got[1].Can(CheckLog) || got[2].Name != "Other CI" {
		t.Fatalf("checks = %+v", got)
	}
	server = &checkServer{tool: bitbucketCloudTool, answers: map[string]string{"{repository}/pipelines/12/steps": steps},
		errs: map[string]error{"user": errors.New("Unauthorized (HTTP 401)")}}
	if got = NewCLIClient(server).(*cliClient).bitbucketPipelineChecks(context.Background(), checks); got[0].Can(CheckRerunAll) {
		t.Error("a reader who is not signed in is offered a rerun")
	}
	server = &checkServer{tool: bitbucketCloudTool}
	if got = NewCLIClient(server).(*cliClient).bitbucketPipelineChecks(context.Background(), checks); !slices.Equal(got, checks) {
		t.Errorf("steps that cannot be read changed the checks to %+v", got)
	}
}

func TestGerritMessagesBecomeChecks(t *testing.T) {
	message := func(tag, text, date string, patchSet int) gerritMessage {
		m := gerritMessage{Tag: tag, Message: text, Date: date, RevisionNumber: patchSet}
		m.Author.Name = "Jenkins"
		return m
	}
	checks := gerritChecks([]gerritMessage{
		message("autogenerated:jenkins", "Patch Set 1: Verified-1\n\nhttps://ci.example.com/job/app/1/ : FAILURE", "2026-12-01 10:00:00.000000000", 1),
		message("autogenerated:jenkins", "Build Started https://ci.example.com/job/app/2/", "2026-12-02 10:00:00.000000000", 2),
		message("autogenerated:jenkins", "Patch Set 2: Verified-1\n\nBuild Failed\n\nhttps://ci.example.com/job/app/job/unit/2/ : FAILURE\n\nhttps://ci.example.com/job/lint/2/ : SUCCESS", "2026-12-02 11:00:00.000000000", 2),
		message("autogenerated:gerrit:newPatchSet", "Uploaded patch set 2. https://x.example.com", "2026-12-02 09:00:00.000000000", 2),
		message("", "Patch Set 2: Code-Review+1", "2026-12-02 12:00:00.000000000", 2),
	}, 2)
	if len(checks) != 2 || checks[0].Name != "app / unit" || checks[0].Conclusion != "failure" || checks[1].Name != "lint" ||
		checks[1].Conclusion != "success" || checks[0].URL != "https://ci.example.com/job/app/job/unit/2/" || checks[0].Actions != 0 {
		t.Fatalf("checks = %+v", checks)
	}
}

func TestParseCheckLog(t *testing.T) {
	for _, test := range []struct {
		name, raw, want string
		errors          []int
	}{
		{"github", "\ufeff2026-12-24T03:29:27.3037890Z ##[group]Run go test\n2026-12-24T03:29:27.3Z \x1b[36;1mgo test\x1b[0m\n2026-12-24T03:29:27.3Z ##[endgroup]\n2026-12-24T03:29:28.3Z ##[error]Process completed with exit code 1.\n",
			"Run go test\ngo test\nError: Process completed with exit code 1.", []int{2}},
		{"gitlab", "2026-12-24T03:29:27.303789Z 00O section_start:1:step\r\x1b[0K\x1b[0K\x1b[36;1mRunning\x1b[0;m\n2026-12-24T03:29:27.303789Z 01O 10%\r100%\n2026-12-24T03:29:27.303789Z 01O+ done\n2026-12-24T03:29:27.303789Z 00O section_end:2:step\r\x1b[0K\n2026-12-24T03:29:27.303789Z 00O \x1b[31;1mERROR: Job failed: exit code 1\n",
			"Running\n100% done\nERROR: Job failed: exit code 1", []int{2}},
		{"commands", "::error file=a.go,line=3::broken here\n::warning::careful\nstd::vector<int> x", "Error: broken here\nWarning: careful\nstd::vector<int> x", []int{0}},
		{"plain", "main.c:3:5: error: expected ';'\n--- FAIL: TestX (0.00s)\nno errors found\n0 errors: none", "main.c:3:5: error: expected ';'\n--- FAIL: TestX (0.00s)\nno errors found\n0 errors: none", []int{0, 1}},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := ParseCheckLog(test.raw)
			if got.Text != test.want || !slices.Equal(got.Errors, test.errors) || got.Cut {
				t.Errorf("text = %q, errors %v; want %q, %v", got.Text, got.Errors, test.want, test.errors)
			}
		})
	}
	long := ParseCheckLog("first\n" + strings.Repeat("0123456789\n", checkLogLimit/11+10) + "last")
	if !long.Cut || strings.Contains(long.Text, "first") || !strings.HasSuffix(long.Text, "\nlast") || !strings.HasPrefix(long.Text, "0123456789\n") {
		t.Error("a long log does not keep its end")
	}
}

// A part that failed to be read must not look as if the request had none.
func TestUnreadPartsAreReported(t *testing.T) {
	const pull = "repos/{owner}/{repo}/pulls/7"
	server := &checkServer{tool: "gh", answers: map[string]string{
		pull: `{"state":"open","head":{"sha":"abc"}}`, pull + "/files": `[]`, pull + "/commits": `[]`,
		pull + "/comments": `[]`, pull + "/reviews": `[]`, "repos/{owner}/{repo}/issues/7/comments": `[]`,
	}, errs: map[string]error{"repos/{owner}/{repo}/commits/abc/check-runs": errors.New("gh: Bad Gateway (HTTP 502)")}}
	request := ChangeRequest{Provider: GitHub, Number: 7}
	detail, err := NewCLIClient(server).Get(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Unread) != 1 || detail.Unread[0].Part != PartChecks || !strings.Contains(detail.Unread[0].Err.Error(), "502") {
		t.Errorf("unread = %+v", detail.Unread)
	}
	// A server without checks at all is not a failure.
	server.errs["repos/{owner}/{repo}/commits/abc/check-runs"] = errors.New("gh: Not Found (HTTP 404)")
	if detail, err = NewCLIClient(server).Get(context.Background(), request); err != nil || len(detail.Unread) != 0 {
		t.Errorf("unread = %+v, %v", detail.Unread, err)
	}
}
