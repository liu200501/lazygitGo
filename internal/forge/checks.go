package forge

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// The logs of CI checks and running them again. What a host can do differs, so
// each check carries what can be done with it, found out while the request is
// read; one with no actions still opens in the browser.

// CheckActions says what the host can do with a check.
type CheckActions uint8

const (
	// CheckLog reads the check's log.
	CheckLog CheckActions = 1 << iota
	// CheckRerun runs this one check again.
	CheckRerun
	// CheckRerunFailed runs the failed checks of its run again.
	CheckRerunFailed
	// CheckRerunAll runs its whole run again.
	CheckRerunAll
)

// Can says the host offers every one of the actions.
func (c Check) Can(action CheckActions) bool { return c.Actions&action == action }

// Failed says the check has ended and keeps the request from being good.
func (c Check) Failed() bool {
	return c.Status == "completed" &&
		slices.Contains([]string{"failure", "timed_out", "cancelled", "action_required", "startup_failure"}, c.Conclusion)
}

var (
	// ErrNoCheckLog says the server has no log to give: it never had one, has
	// deleted it, or has not written it yet.
	ErrNoCheckLog = errors.New("the server has no log of this check")
	// ErrCheckLogTooLarge says a log is over what the app reads at once.
	ErrCheckLogTooLarge = errors.New("the log of this check is too large to read here")
	// ErrNoCheckRerun says the server cannot run these checks again.
	ErrNoCheckRerun = errors.New("the server cannot run these checks again")
)

// CheckRunner reads the logs of checks and runs them again.
type CheckRunner interface {
	// CheckLog is the text of a check's log, as the host sent it.
	CheckLog(context.Context, Check) (string, error)
	// RerunChecks runs checks of a request again: with CheckRerun those given,
	// with CheckRerunFailed those of them that failed, and with CheckRerunAll
	// their whole runs.
	RerunChecks(context.Context, ChangeRequest, []Check, CheckActions) error
}

// CanRerunFailed says every failed check here that can run again at all can do
// so without running those that passed, and that there is one.
func CanRerunFailed(checks []Check) bool {
	return slices.ContainsFunc(checks, func(c Check) bool { return c.Failed() && (c.Can(CheckRerunFailed) || c.Can(CheckRerun)) })
}

// CanRerunAll says a run of these checks has ended and can run again as a whole.
func CanRerunAll(checks []Check) bool {
	return slices.ContainsFunc(checks, func(c Check) bool { return c.Can(CheckRerunAll) })
}

// checkRerun is one call to make: for a job, or for a run where job is empty.
type checkRerun struct {
	run, job string
	action   CheckActions
}

// planReruns works out the calls that run checks again, each run and job once.
func planReruns(checks []Check, action CheckActions) []checkRerun {
	var calls []checkRerun
	add := func(call checkRerun) {
		if !slices.Contains(calls, call) {
			calls = append(calls, call)
		}
	}
	for _, check := range checks {
		switch {
		case action == CheckRerunAll && check.Can(CheckRerunAll):
			add(checkRerun{run: check.Run, action: CheckRerunAll})
		case action == CheckRerunFailed && check.Failed() && check.Can(CheckRerunFailed):
			add(checkRerun{run: check.Run, action: CheckRerunFailed})
		case action == CheckRerunFailed && check.Failed() && check.Can(CheckRerun),
			action == CheckRerun && check.Can(CheckRerun):
			add(checkRerun{run: check.Run, job: check.Job, action: CheckRerun})
		}
	}
	return calls
}

// quietRunner runs a command without writing it to the command log: a probe
// whose refusal is its answer, or a log as long as a file.
type quietRunner interface {
	RunQuietHostingCommand(context.Context, string, []string) (string, error)
}

func (c *cliClient) quiet(ctx context.Context, tool string, args ...string) (string, error) {
	if runner, ok := c.runner.(quietRunner); ok {
		return runner.RunQuietHostingCommand(ctx, tool, args)
	}
	return c.runner.RunHostingCommand(ctx, tool, args)
}

var (
	missingPattern  = regexp.MustCompile(`http 40[45]|http 410|http 501|40[45] (page )?not (found|allowed)|410 gone`)
	tooLargePattern = regexp.MustCompile(`response is too large`)
	// An old gh refuses the flag; a new one refuses colours without it.
	unknownFlagPattern = regexp.MustCompile(`unknown flag: --allow-escape-sequences`)
)

// serverLacks says the server answered that what was asked for is not there.
func serverLacks(err error) bool {
	return err != nil && missingPattern.MatchString(strings.ToLower(err.Error()))
}

func (c *cliClient) CheckLog(ctx context.Context, check Check) (string, error) {
	if c == nil || c.runner == nil {
		return "", errors.New("forge command runner is unavailable")
	}
	if !check.Can(CheckLog) || check.Job == "" {
		return "", ErrNoCheckLog
	}
	tool, err := c.runner.PullRequestTool(ctx)
	if err != nil {
		return "", err
	}
	var output string
	switch tool {
	case "gh":
		endpoint := "repos/{owner}/{repo}/actions/jobs/" + url.PathEscape(check.Job) + "/logs"
		output, err = c.quiet(ctx, tool, "api", endpoint, "--allow-escape-sequences")
		if err != nil && unknownFlagPattern.MatchString(output+err.Error()) {
			output, err = c.quiet(ctx, tool, "api", endpoint)
		}
	case "glab":
		project, _, _ := strings.Cut(check.Run, "/")
		output, err = c.quiet(ctx, tool, "api", "projects/"+url.PathEscape(project)+"/jobs/"+url.PathEscape(check.Job)+"/trace")
	case giteaTool:
		output, err = c.quiet(ctx, tool, "api", "{repository}/actions/jobs/"+url.PathEscape(check.Job)+"/logs")
	case bitbucketCloudTool:
		output, err = c.quiet(ctx, tool, "api", "{repository}/pipelines/"+url.PathEscape(check.Run)+"/steps/"+url.PathEscape(check.Job)+"/log")
	default:
		return "", ErrNoCheckLog
	}
	switch {
	case err != nil && ctx.Err() != nil:
		return "", ctx.Err()
	case serverLacks(err), err == nil && strings.TrimSpace(output) == "":
		return "", ErrNoCheckLog
	case err != nil && tooLargePattern.MatchString(err.Error()):
		return "", ErrCheckLogTooLarge
	}
	return output, err
}

func (c *cliClient) RerunChecks(ctx context.Context, request ChangeRequest, checks []Check, action CheckActions) error {
	if c == nil || c.runner == nil {
		return errors.New("forge command runner is unavailable")
	}
	tool, err := c.runner.PullRequestTool(ctx)
	if err != nil {
		return err
	}
	if !providerMatchesTool(request.Provider, tool) {
		return errors.New("change request provider does not match repository")
	}
	calls := planReruns(checks, action)
	if len(calls) == 0 {
		return ErrNoCheckRerun
	}
	var failures []error
	for _, call := range calls {
		var err error
		switch tool {
		case "gh":
			err = c.rerunGitHub(ctx, call)
		case "glab":
			err = c.rerunGitLab(ctx, request, call)
		case giteaTool:
			err = c.rerunGitea(ctx, call)
		case bitbucketCloudTool:
			err = c.rerunBitbucket(ctx, call)
		default:
			err = ErrNoCheckRerun
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if serverLacks(err) {
			err = fmt.Errorf("%w: %w", ErrNoCheckRerun, err)
		}
		failures = append(failures, explainRerun(err))
	}
	return errors.Join(failures...)
}

// rerunRefusal is a refusal about the run itself, which some servers answer
// with the status of a missing permission.
var rerunRefusal = regexp.MustCompile(`already running|month ago|cannot be (retried|rerun|re-run)|not (yet )?(done|completed|finished)|is not retryable`)

func explainRerun(err error) error {
	if accessForbidden(err) && !rerunRefusal.MatchString(strings.ToLower(err.Error())) {
		return &AccessError{HintRerunNoAccess, err}
	}
	if credentialsRejected(err) {
		return &AccessError{HintSignInRejected, err}
	}
	return err
}

// holdRunningRuns takes away running again where a check of the same run has
// not ended: GitHub, Gitea and Forgejo refuse it until all have.
func holdRunningRuns(checks []Check) {
	running := map[string]bool{}
	for _, check := range checks {
		if check.Run != "" && check.Status != "completed" {
			running[check.Run] = true
		}
	}
	for i := range checks {
		if running[checks[i].Run] {
			checks[i].Actions &^= CheckRerun | CheckRerunFailed | CheckRerunAll
		}
	}
}

// ---------------------------------------------------------------- GitHub

func (c *cliClient) rerunGitHub(ctx context.Context, call checkRerun) error {
	endpoint := "repos/{owner}/{repo}/actions/"
	switch call.action {
	case CheckRerun:
		endpoint += "jobs/" + url.PathEscape(call.job) + "/rerun"
	case CheckRerunFailed:
		endpoint += "runs/" + url.PathEscape(call.run) + "/rerun-failed-jobs"
	default:
		endpoint += "runs/" + url.PathEscape(call.run) + "/rerun"
	}
	return c.run(ctx, "gh", []string{"api", "--method", http.MethodPost, endpoint}, nil)
}

var githubJobPath = regexp.MustCompile(`/actions/runs/(\d+)/job/(\d+)`)

// githubCheckActions names the job of GitHub Actions a check run is. Those of
// other services keep their logs and their own way to run again.
func githubCheckActions(check *Check, app, link string) {
	match := githubJobPath.FindStringSubmatch(link)
	if app != "github-actions" || match == nil {
		return
	}
	check.Run, check.Job = match[1], match[2]
	// A job has its log once it has ended.
	if check.Status == "completed" {
		check.Actions = CheckRerun | CheckRerunFailed | CheckRerunAll
		if check.Conclusion != "skipped" {
			check.Actions |= CheckLog
		}
	}
}

// ---------------------------------------------------------------- GitLab

type gitlabPipeline struct {
	ID        int64  `json:"id"`
	ProjectID int64  `json:"project_id"`
	Source    string `json:"source"`
	Ref       string `json:"ref"`
	Status    string `json:"status"`
}

type gitlabJob struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Stage        string `json:"stage"`
	Status       string `json:"status"`
	AllowFailure bool   `json:"allow_failure"`
	Archived     bool   `json:"archived"`
	WebURL       string `json:"web_url"`
	Downstream   *struct {
		WebURL string `json:"web_url"`
	} `json:"downstream_pipeline"`
}

// gitlabRerunSources are the pipelines another like them can be started for.
var gitlabRerunSources = []string{"merge_request_event", "push", "web", "api", "schedule", "trigger"}

// gitlabChecks reads the jobs of a request's pipeline and those that start
// pipelines elsewhere. The error is of a part that is left out.
func (c *cliClient) gitlabChecks(ctx context.Context, pipeline *gitlabPipeline) ([]Check, error) {
	if pipeline == nil || pipeline.ID <= 0 || pipeline.ProjectID <= 0 {
		return nil, nil
	}
	base := fmt.Sprintf("projects/%d/pipelines/%d", pipeline.ProjectID, pipeline.ID)
	kinds := []string{"jobs", "bridges"}
	read, failed := make([][]gitlabJob, len(kinds)), make([]error, len(kinds))
	var reading safego.Group
	for i, kind := range kinds {
		reading.Go(func() {
			data, err := c.readPages(ctx, "glab", base+"/"+kind+"?per_page=100")
			if err == nil {
				read[i], err = decodePart[gitlabJob](data)
			}
			failed[i] = err
		})
	}
	fault := reading.Wait()
	var checks []Check
	for i, jobs := range read {
		for _, job := range jobs {
			checks = append(checks, gitlabCheck(*pipeline, job, kinds[i] == "bridges"))
		}
	}
	return checks, cmp.Or(fault, failed[0], failed[1])
}

func gitlabCheck(pipeline gitlabPipeline, job gitlabJob, bridge bool) Check {
	check := Check{
		Name: job.Name, App: "GitLab CI", Status: "completed", Summary: job.Stage, URL: safeWebURL(job.WebURL),
		Run: fmt.Sprintf("%d/%d", pipeline.ProjectID, pipeline.ID),
	}
	hasLog, retry := true, true
	switch job.Status {
	case "success":
		check.Conclusion = "success"
	case "failed":
		check.Conclusion = "failure"
		if job.AllowFailure {
			check.Conclusion = "allowed_failure"
		}
	case "canceled":
		check.Conclusion = "cancelled"
	case "skipped", "manual":
		check.Conclusion, hasLog, retry = job.Status, false, false
	case "running", "canceling":
		check.Status, retry = "in_progress", false
	default:
		check.Status, hasLog, retry = "queued", false, false
	}
	if bridge {
		if job.Downstream != nil && safeWebURL(job.Downstream.WebURL) != "" {
			check.URL = safeWebURL(job.Downstream.WebURL)
		}
		hasLog, retry = false, false
	} else {
		check.Job = strconv.FormatInt(job.ID, 10)
	}
	if hasLog {
		check.Actions |= CheckLog
	}
	if job.Archived {
		return check
	}
	if retry {
		check.Actions |= CheckRerun
		if check.Failed() {
			check.Actions |= CheckRerunFailed
		}
	}
	if slices.Contains([]string{"success", "failed", "canceled", "skipped", "manual"}, pipeline.Status) && slices.Contains(gitlabRerunSources, pipeline.Source) {
		check.Actions |= CheckRerunAll
	}
	return check
}

func (c *cliClient) rerunGitLab(ctx context.Context, request ChangeRequest, call checkRerun) error {
	project, id, ok := strings.Cut(call.run, "/")
	if !ok {
		return ErrNoCheckRerun
	}
	project = "projects/" + url.PathEscape(project)
	post := func(endpoint string) error {
		return c.run(ctx, "glab", []string{"api", "--method", http.MethodPost, endpoint}, nil)
	}
	switch call.action {
	case CheckRerun:
		return post(project + "/jobs/" + url.PathEscape(call.job) + "/retry")
	case CheckRerunFailed:
		return post(project + "/pipelines/" + url.PathEscape(id) + "/retry")
	}
	// GitLab repeats no finished pipeline: another is started as this one was.
	var pipeline gitlabPipeline
	if err := c.run(ctx, "glab", []string{"api", project + "/pipelines/" + url.PathEscape(id)}, &pipeline); err != nil {
		return err
	}
	if pipeline.Source == "merge_request_event" {
		return post(gitlabRequestPath(request.Number) + "/pipelines")
	}
	return post(project + "/pipeline?ref=" + url.QueryEscape(pipeline.Ref))
}

// ---------------------------------------------------------------- Gitea and Forgejo

var giteaJobPath = regexp.MustCompile(`/actions/runs/\d+/jobs/\d+`)

type giteaJob struct {
	ID      int64  `json:"id"`
	RunID   int64  `json:"run_id"`
	Status  string `json:"status"`
	HTMLURL string `json:"html_url"`
}

// giteaCheckActions finds the jobs behind the commit statuses of the server's
// own Actions. Servers gained the parts of this one by one, and Gitea and
// Forgejo at different times, so each part is asked for and not told from the
// version. A server without any leaves the checks as they are.
func (c *cliClient) giteaCheckActions(ctx context.Context, sha string, checks []Check) {
	byPath := map[string][]int{}
	for i, check := range checks {
		if path := giteaJobPath.FindString(check.URL); path != "" {
			byPath[path] = append(byPath[path], i)
		}
	}
	if len(byPath) == 0 {
		return
	}
	var runs struct {
		Runs []struct {
			ID int64 `json:"id"`
		} `json:"workflow_runs"`
	}
	output, err := c.quiet(ctx, giteaTool, "api", "{repository}/actions/runs?limit=50&head_sha="+url.QueryEscape(sha))
	if err != nil || json.Unmarshal([]byte(output), &runs) != nil {
		return
	}
	found := 0
	var run, job string
	for _, item := range runs.Runs {
		if found == len(byPath) {
			break
		}
		for _, entry := range c.giteaJobs(ctx, item.ID) {
			path := giteaJobPath.FindString(entry.HTMLURL)
			if len(byPath[path]) == 0 {
				continue
			}
			found++
			run, job = strconv.FormatInt(item.ID, 10), strconv.FormatInt(entry.ID, 10)
			for _, i := range byPath[path] {
				checks[i].Run, checks[i].Job = run, job
				// Forgejo puts the outcome into the status.
				if !slices.Contains([]string{"queued", "waiting", "blocked", "pending", "skipped"}, entry.Status) && checks[i].Conclusion != "skipped" {
					checks[i].Actions = CheckLog
				}
			}
		}
	}
	if found == 0 {
		return
	}
	offered := c.giteaReruns(ctx, run, job)
	for i := range checks {
		if checks[i].Job != "" && checks[i].Status == "completed" {
			checks[i].Actions |= offered
		}
	}
	holdRunningRuns(checks)
}

// giteaJobs lists the jobs of a run; Gitea wraps the list and pages it, Forgejo
// does neither.
func (c *cliClient) giteaJobs(ctx context.Context, run int64) []giteaJob {
	var jobs []giteaJob
	for page := 1; page <= 20; page++ {
		output, err := c.quiet(ctx, giteaTool, "api", fmt.Sprintf("{repository}/actions/runs/%d/jobs?limit=50&page=%d", run, page))
		if err != nil {
			return jobs
		}
		var list []giteaJob
		if json.Unmarshal([]byte(output), &list) == nil {
			return list
		}
		var wrapped struct {
			Jobs  []giteaJob `json:"jobs"`
			Total int        `json:"total_count"`
		}
		if json.Unmarshal([]byte(output), &wrapped) != nil || len(wrapped.Jobs) == 0 {
			return jobs
		}
		jobs = append(jobs, wrapped.Jobs...)
		if len(jobs) >= wrapped.Total {
			return jobs
		}
	}
	return jobs
}

var wrongMethodPattern = regexp.MustCompile(`http 405`)

// giteaReruns asks which ways to run again the server has. Reading an address
// that only takes a POST changes nothing, and is answered with 405 where the
// server knows the address and 404 where it does not.
func (c *cliClient) giteaReruns(ctx context.Context, run, job string) CheckActions {
	probes := []struct {
		endpoint string
		action   CheckActions
	}{
		{giteaRerunPath(checkRerun{run: run, action: CheckRerunAll}), CheckRerunAll},
		{giteaRerunPath(checkRerun{run: run, action: CheckRerunFailed}), CheckRerunFailed},
		{giteaRerunPath(checkRerun{run: run, job: job, action: CheckRerun}), CheckRerun},
		{forgejoRerunPath(job), CheckRerun},
	}
	offered := make([]CheckActions, len(probes))
	var asking safego.Group
	for i, probe := range probes {
		asking.Go(func() {
			_, err := c.quiet(ctx, giteaTool, "api", probe.endpoint)
			if err != nil && wrongMethodPattern.MatchString(strings.ToLower(err.Error())) {
				offered[i] = probe.action
			}
		})
	}
	// A way whose question failed is not offered.
	_ = asking.Wait()
	var all CheckActions
	for _, action := range offered {
		all |= action
	}
	return all
}

func giteaRerunPath(call checkRerun) string {
	base := "{repository}/actions/runs/" + url.PathEscape(call.run)
	switch call.action {
	case CheckRerun:
		return base + "/jobs/" + url.PathEscape(call.job) + "/rerun"
	case CheckRerunFailed:
		return base + "/rerun-failed-jobs"
	}
	return base + "/rerun"
}

func forgejoRerunPath(job string) string {
	return "{repository}/actions/jobs/" + url.PathEscape(job) + "/rerun"
}

func (c *cliClient) rerunGitea(ctx context.Context, call checkRerun) error {
	post := func(endpoint string) error {
		return c.run(ctx, giteaTool, []string{"api", "--method", http.MethodPost, endpoint}, nil)
	}
	// Gitea names a job under its run, Forgejo by itself.
	if call.action == CheckRerun {
		_, err := c.quiet(ctx, giteaTool, "api", forgejoRerunPath(call.job))
		if err != nil && wrongMethodPattern.MatchString(strings.ToLower(err.Error())) {
			return post(forgejoRerunPath(call.job))
		}
	}
	return post(giteaRerunPath(call))
}

// ---------------------------------------------------------------- Bitbucket Cloud

var bitbucketPipelinePath = regexp.MustCompile(`^https://bitbucket\.org/.+/pipelines/results/(\d+)`)

type bitbucketStep struct {
	UUID     string `json:"uuid"`
	Name     string `json:"name"`
	Pipeline struct {
		UUID string `json:"uuid"`
	} `json:"pipeline"`
	Trigger struct {
		Type string `json:"type"`
	} `json:"trigger"`
	State struct {
		Name   string `json:"name"`
		Result struct {
			Name string `json:"name"`
		} `json:"result"`
	} `json:"state"`
}

// bitbucketPipelineChecks puts the steps of a pipeline of Bitbucket's own in
// place of the one status it reports, as each step has its own log.
func (c *cliClient) bitbucketPipelineChecks(ctx context.Context, checks []Check) []Check {
	var result []Check
	signedIn := sync.OnceValue(func() bool {
		_, err := c.quiet(ctx, bitbucketCloudTool, "api", "user")
		return !credentialsRejected(err)
	})
	for _, check := range checks {
		match := bitbucketPipelinePath.FindStringSubmatch(check.URL)
		if match == nil {
			result = append(result, check)
			continue
		}
		var steps struct {
			Values []bitbucketStep `json:"values"`
		}
		data, err := c.bitbucketAPI(ctx, bitbucketCloudTool, "{repository}/pipelines/"+match[1]+"/steps?pagelen=100")
		if err != nil || json.Unmarshal(data, &steps) != nil || len(steps.Values) == 0 {
			result = append(result, check)
			continue
		}
		ended := check.Status == "completed"
		for i, step := range steps.Values {
			item := bitbucketStepCheck(step, i)
			item.URL = match[0] + "/steps/" + url.PathEscape(step.UUID)
			if ended && signedIn() {
				item.Actions |= CheckRerunAll
			}
			result = append(result, item)
		}
	}
	return result
}

func bitbucketStepCheck(step bitbucketStep, index int) Check {
	check := Check{Name: step.Name, App: "Bitbucket Pipelines", Status: "completed", Run: step.Pipeline.UUID, Job: step.UUID}
	if check.Name == "" {
		check.Name = fmt.Sprintf("Step %d", index+1)
	}
	hasLog := true
	switch step.State.Name {
	case "COMPLETED":
		switch step.State.Result.Name {
		case "SUCCESSFUL":
			check.Conclusion = "success"
		case "FAILED", "ERROR":
			check.Conclusion = "failure"
		case "EXPIRED":
			check.Conclusion = "timed_out"
		case "STOPPED":
			check.Conclusion = "cancelled"
		default:
			check.Conclusion, hasLog = "skipped", false
		}
	case "IN_PROGRESS":
		check.Status = "in_progress"
	default:
		hasLog = false
		check.Status = "queued"
		if step.Trigger.Type == "pipeline_step_trigger_manual" {
			check.Status, check.Conclusion = "completed", "manual"
		}
	}
	if hasLog && check.Run != "" {
		check.Actions = CheckLog
	}
	return check
}

// bitbucketRerunTarget is what a new pipeline is started for: the parts of the
// old one's target that Bitbucket takes, without its links and titles.
type bitbucketRerunTarget struct {
	Type              string           `json:"type"`
	RefType           string           `json:"ref_type,omitempty"`
	RefName           string           `json:"ref_name,omitempty"`
	Source            string           `json:"source,omitempty"`
	Destination       string           `json:"destination,omitempty"`
	DestinationCommit *bitbucketCommit `json:"destination_commit,omitempty"`
	Commit            *bitbucketCommit `json:"commit,omitempty"`
	PullRequest       *struct {
		ID json.Number `json:"id"`
	} `json:"pullrequest,omitempty"`
	Selector *struct {
		Type    string `json:"type"`
		Pattern string `json:"pattern,omitempty"`
	} `json:"selector,omitempty"`
}

type bitbucketCommit struct {
	Type string `json:"type,omitempty"`
	Hash string `json:"hash"`
}

func (c *cliClient) rerunBitbucket(ctx context.Context, call checkRerun) error {
	if call.action != CheckRerunAll {
		return ErrNoCheckRerun
	}
	var pipeline struct {
		Target bitbucketRerunTarget `json:"target"`
	}
	if err := c.run(ctx, bitbucketCloudTool, []string{"api", "{repository}/pipelines/" + url.PathEscape(call.run)}, &pipeline); err != nil {
		return err
	}
	if pipeline.Target.Type == "" {
		return ErrNoCheckRerun
	}
	body, err := json.Marshal(pipeline)
	if err != nil {
		return err
	}
	return c.run(ctx, bitbucketCloudTool, []string{"api", "--method", http.MethodPost, bitbucketPipelinesPath, "--body", string(body)}, nil)
}

const bitbucketPipelinesPath = "{repository}/pipelines/"

// ---------------------------------------------------------------- Gerrit

var (
	// Jenkins and Zuul list their builds one to a line: "https://… : SUCCESS",
	// which Zuul puts the job's name before.
	gerritBuildLine = regexp.MustCompile(`(?m)^\s*(?:[-*]\s+)?(?:(\S+)\s+)?(https?://\S+)\s+:\s+([A-Z_]+)\b`)
	gerritVoteLine  = regexp.MustCompile(`^Patch Set \d+:((?:\s+[A-Za-z][\w-]*[+-]\d+)+)`)
	// A label's name may hold a hyphen too; its score ends the word.
	gerritVotedDown = regexp.MustCompile(`-[1-9]\d*(\s|$)`)
	gerritLink      = regexp.MustCompile(`https?://[^\s<>"')]+`)
	gerritStarted   = regexp.MustCompile(`(?i)\b(started|starting|queued)\b`)
)

// gerritChecks reads what CI said of the current patch set. Gerrit leaves CI to
// others and has no list of its own; they all report in messages marked as
// their own, the last of which counts.
func gerritChecks(messages []gerritMessage, patchSet int) []Check {
	latest := map[string]gerritMessage{}
	var order []string
	for _, message := range messages {
		service, ok := strings.CutPrefix(message.Tag, "autogenerated:")
		if !ok || strings.HasPrefix(service, "gerrit:") || message.RevisionNumber != patchSet ||
			!gerritLink.MatchString(message.Message) && !gerritVoteLine.MatchString(message.Message) {
			continue
		}
		key := message.Author.displayName() + "\x00" + service
		if before, ok := latest[key]; !ok {
			order = append(order, key)
		} else if gerritTime(message.Date).Before(gerritTime(before.Date)) {
			continue
		}
		latest[key] = message
	}
	var checks []Check
	for _, key := range order {
		message := latest[key]
		author, service, _ := strings.Cut(key, "\x00")
		if author == "" {
			author = service
		}
		builds := gerritBuildLine.FindAllStringSubmatch(message.Message, -1)
		for _, build := range builds {
			check := Check{Name: build[1], App: author, URL: safeWebURL(build[2]), Status: "completed", Conclusion: gerritConclusion(build[3])}
			if check.Name == "" {
				check.Name = gerritBuildName(build[2], author)
			}
			checks = append(checks, check)
		}
		if len(builds) > 0 {
			continue
		}
		check := Check{Name: author, App: service, URL: safeWebURL(gerritLink.FindString(message.Message)), Status: "completed", Conclusion: "neutral"}
		vote := gerritVoteLine.FindStringSubmatch(message.Message)
		switch {
		case vote != nil && gerritVotedDown.MatchString(vote[1]):
			check.Conclusion = "failure"
		case vote != nil && strings.Contains(vote[1], "+"):
			check.Conclusion = "success"
		case gerritStarted.MatchString(message.Message):
			check.Status, check.Conclusion = "in_progress", ""
		}
		checks = append(checks, check)
	}
	return checks
}

func gerritConclusion(result string) string {
	switch result {
	case "SUCCESS":
		return "success"
	case "ABORTED", "CANCELED", "CANCELLED":
		return "cancelled"
	case "TIMED_OUT":
		return "timed_out"
	case "NOT_BUILT", "SKIPPED":
		return "skipped"
	case "FAILURE", "UNSTABLE", "ERROR", "POST_FAILURE", "RETRY_LIMIT", "NODE_FAILURE", "MERGER_FAILURE", "CONFIG_ERROR", "DISK_FULL":
		return "failure"
	}
	return "neutral"
}

// gerritBuildName reads a job's name from the address of a Jenkins build,
// …/job/folder/job/name/12/.
func gerritBuildName(link, fallback string) string {
	parsed, err := url.Parse(link)
	if err != nil {
		return fallback
	}
	var names []string
	parts := strings.Split(parsed.Path, "/")
	for i := 0; i+1 < len(parts); i++ {
		if parts[i] == "job" {
			names = append(names, parts[i+1])
			i++
		}
	}
	if len(names) == 0 {
		return fallback
	}
	return strings.Join(names, " / ")
}
