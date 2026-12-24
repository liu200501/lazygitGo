package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// githubWorkflow is one workflow GitHub reports for the repository.
type githubWorkflow struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Path    string `json:"path"`
	State   string `json:"state"`
	HTMLURL string `json:"html_url"`
}

type githubWorkflowList struct {
	Workflows []githubWorkflow `json:"workflows"`
}

// githubWorkflowRun is one recent run of a workflow.
type githubWorkflowRun struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	DisplayTitle string    `json:"display_title"`
	RunNumber    int       `json:"run_number"`
	WorkflowID   int64     `json:"workflow_id"`
	HeadBranch   string    `json:"head_branch"`
	HeadSHA      string    `json:"head_sha"`
	Event        string    `json:"event"`
	Status       string    `json:"status"`
	Conclusion   string    `json:"conclusion"`
	HTMLURL      string    `json:"html_url"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	RunStartedAt time.Time `json:"run_started_at"`
}

type githubWorkflowRuns struct {
	WorkflowRuns []githubWorkflowRun `json:"workflow_runs"`
}

type githubJobStep struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	Number     int    `json:"number"`
}

type githubJob struct {
	ID          int64           `json:"id"`
	Name        string          `json:"name"`
	Status      string          `json:"status"`
	Conclusion  string          `json:"conclusion"`
	StartedAt   *time.Time      `json:"started_at"`
	CompletedAt *time.Time      `json:"completed_at"`
	HTMLURL     string          `json:"html_url"`
	Steps       []githubJobStep `json:"steps"`
}

type githubJobList struct {
	Jobs []githubJob `json:"jobs"`
}

// githubWorkflowInput is one input declared under on.workflow_dispatch.
type githubWorkflowInput struct {
	Name        string
	Description string
	Required    bool
	Default     string
	Type        string
	Options     []string
}

// workflowDispatchSpec says whether a workflow can be triggered manually and
// which inputs it accepts when it can.
type workflowDispatchSpec struct {
	CanDispatch bool
	Inputs      []githubWorkflowInput
}

// githubActionsUIState is the GitHub Actions page's state. Its work context
// is cancelled whenever another repository replaces the one it read.
type githubActionsUIState struct {
	workContext    context.Context
	cancelWork     context.CancelFunc
	waitingDetails bool

	token     uint64
	loading   bool
	loaded    bool
	errTitle  string
	err       string
	workflows []githubWorkflow
	runs      []githubWorkflowRun
	filterID  int64
	selected  int
	list      listState
	listWidth float32

	detailToken   uint64
	detailRunID   int64
	detailLoading bool
	detailLoaded  bool
	detailErr     string
	jobs          []githubJob

	actionToken uint64
	actionBusy  bool
	actionErr   string

	dispatchOpen       bool
	dispatchVersion    int
	dispatchToken      uint64
	dispatchWorkflowID int64
	dispatchRef        string
	dispatchLoading    bool
	dispatchErr        string
	dispatchCanRun     bool
	dispatchInputs     []githubWorkflowInput
	dispatchValues     map[string]string
	dispatchBusy       bool
	dispatchFailure    string
}

// resetGitHubActions drops everything the Actions page read and cancels any
// request still running for the previous repository.
func (a *app) resetGitHubActions() {
	if a.actions.cancelWork != nil {
		a.actions.cancelWork()
		a.actions.workContext, a.actions.cancelWork = nil, nil
	}
	a.actions.waitingDetails = false
	a.actions.token++
	a.actions.loading = false
	a.actions.loaded = false
	a.actions.errTitle, a.actions.err = "", ""
	a.actions.workflows = nil
	a.actions.runs = nil
	a.actions.filterID = 0
	a.actions.selected = -1
	a.actions.detailToken++
	a.actions.detailRunID = 0
	a.actions.detailLoading = false
	a.actions.detailLoaded = false
	a.actions.detailErr = ""
	a.actions.jobs = nil
	a.actions.actionToken++
	a.actions.actionBusy = false
	a.actions.actionErr = ""
	a.actions.dispatchToken++
	a.actions.dispatchOpen = false
	a.actions.dispatchBusy = false
	a.actions.dispatchLoading = false
	a.actions.dispatchErr = ""
	a.actions.dispatchFailure = ""
	a.actions.dispatchCanRun = false
	a.actions.dispatchInputs = nil
	a.actions.dispatchValues = nil
	a.actions.dispatchVersion++
	a.actions.dispatchWorkflowID = 0
	a.actions.dispatchRef = ""
}

func (a *app) actionsWorkContext() context.Context {
	state := &a.actions
	if state.workContext == nil {
		state.workContext, state.cancelWork = context.WithCancel(a.repositoryWork.Context())
	}
	return state.workContext
}

// visibleActionRuns are the runs the chosen workflow filter leaves.
func (a *app) visibleActionRuns() []githubWorkflowRun {
	state := &a.actions
	if state.filterID == 0 {
		return state.runs
	}
	filtered := make([]githubWorkflowRun, 0, len(state.runs))
	for _, run := range state.runs {
		if run.WorkflowID == state.filterID {
			filtered = append(filtered, run)
		}
	}
	return filtered
}

func (a *app) workflowByID(id int64) (githubWorkflow, bool) {
	for _, workflow := range a.actions.workflows {
		if workflow.ID == id {
			return workflow, true
		}
	}
	return githubWorkflow{}, false
}

// refreshGitHubActions reads the workflow list and recent runs again.
func (a *app) refreshGitHubActions() {
	if a.session == nil || a.actions.loading {
		return
	}
	a.loadGitHubActions(true)
}

// loadGitHubActions reads workflows and recent runs off the UI thread. The
// first read is started when the Actions page opens; refreshes and mutations
// ask for it explicitly.
func (a *app) loadGitHubActions(force bool) {
	if a.session == nil {
		return
	}
	if a.hostingNotApplied() {
		a.actions.token++
		a.actions.loading = false
		a.actions.loaded = true
		a.actions.errTitle = tr(hostingNotAppliedMessage)
		a.actions.err = ""
		a.actions.workflows = nil
		a.actions.runs = nil
		a.actions.selected = -1
		a.notifyHostingNotApplied()
		return
	}
	if a.actions.loading {
		return
	}
	if a.repositoryDetailsLoading {
		a.actions.waitingDetails = true
		a.actions.loading = true
		a.actions.errTitle = ""
		a.actions.err = ""
		return
	}
	runner, ok := a.session.(forgeCommandSession)
	if !ok {
		a.actions.loaded = true
		a.actions.errTitle = "Unable to load GitHub Actions"
		a.actions.err = tr("This repository session cannot access hosting requests.")
		return
	}
	a.applyHostingHints(a.session)
	a.actions.token++
	token := a.actions.token
	generation := a.generation
	ctx := a.actionsWorkContext()
	a.actions.loading = true
	a.actions.errTitle = ""
	a.actions.err = ""
	go func() {
		defer a.recoverBackground()
		workflows, runs, err := readGitHubActionsOverview(ctx, runner)
		if ctx.Err() != nil && err != nil {
			return
		}
		a.updateChanged(func() bool {
			if token != a.actions.token || generation != a.generation {
				return false
			}
			a.actions.loading = false
			a.actions.loaded = true
			if err != nil {
				if errors.Is(err, errActionsNotGitHub) {
					a.actions.errTitle = "GitHub Actions are available only for GitHub repositories"
					a.actions.err = ""
				} else {
					a.actions.errTitle = "Unable to load GitHub Actions"
					a.actions.err = safeError(err)
				}
				return a.workspaceTab == sectionActions
			}
			a.actions.workflows = workflows
			a.actions.runs = runs
			if a.actions.filterID != 0 {
				if _, found := a.workflowByID(a.actions.filterID); !found {
					a.actions.filterID = 0
				}
			}
			a.syncActionSelection(force)
			return a.workspaceTab == sectionActions
		})
	}()
}

func readGitHubActionsOverview(ctx context.Context, runner forgeCommandSession) ([]githubWorkflow, []githubWorkflowRun, error) {
	tool, err := runner.PullRequestTool(ctx)
	if err != nil {
		return nil, nil, err
	}
	if tool != "gh" {
		return nil, nil, errActionsNotGitHub
	}
	workflowsOutput, err := runner.RunHostingCommand(ctx, "gh", []string{"api", "repos/{owner}/{repo}/actions/workflows?per_page=100"})
	if err != nil {
		return nil, nil, err
	}
	var workflowList githubWorkflowList
	if err := json.Unmarshal([]byte(workflowsOutput), &workflowList); err != nil {
		return nil, nil, fmt.Errorf("read workflow list: %w", err)
	}
	runsOutput, err := runner.RunHostingCommand(ctx, "gh", []string{"api", "repos/{owner}/{repo}/actions/runs?per_page=50"})
	if err != nil {
		return nil, nil, err
	}
	var runList githubWorkflowRuns
	if err := json.Unmarshal([]byte(runsOutput), &runList); err != nil {
		return nil, nil, fmt.Errorf("read workflow runs: %w", err)
	}
	return workflowList.Workflows, runList.WorkflowRuns, nil
}

var errActionsNotGitHub = errors.New("GitHub Actions are available only for GitHub repositories")

// syncActionSelection keeps the chosen run valid for the rows now listed and
// reads its detail again, in force mode after a refresh.
func (a *app) syncActionSelection(force bool) {
	runs := a.visibleActionRuns()
	if len(runs) == 0 {
		a.actions.selected = -1
		a.actions.detailToken++
		a.actions.detailRunID = 0
		a.actions.detailLoading = false
		a.actions.detailLoaded = false
		a.actions.detailErr = ""
		a.actions.jobs = nil
		return
	}
	if a.actions.selected < 0 || a.actions.selected >= len(runs) {
		a.actions.selected = 0
		force = true
	}
	a.requestActionRunDetail(runs[a.actions.selected].ID, force)
}

// selectActionRun chooses a row in the Actions run list and reads its jobs.
func (a *app) selectActionRun(row int) {
	runs := a.visibleActionRuns()
	if row < 0 || row >= len(runs) {
		return
	}
	a.actions.selected = row
	a.requestActionRunDetail(runs[row].ID, false)
	redraw()
}

func (a *app) setActionWorkflowFilter(id int64) {
	if a.actions.filterID == id {
		return
	}
	a.actions.filterID = id
	a.actions.selected = -1
	a.syncActionSelection(true)
	redraw()
}

// requestActionRunDetail reads the jobs and steps of one run off the UI
// thread. An already loaded run is not read again unless force asks.
func (a *app) requestActionRunDetail(runID int64, force bool) {
	if runID == 0 {
		return
	}
	if !force && a.actions.detailRunID == runID && (a.actions.detailLoading || a.actions.detailLoaded) {
		return
	}
	if a.session == nil {
		return
	}
	runner, ok := a.session.(forgeCommandSession)
	if !ok {
		return
	}
	a.applyHostingHints(a.session)
	a.actions.detailToken++
	token := a.actions.detailToken
	generation := a.generation
	a.actions.detailRunID = runID
	a.actions.detailLoading = true
	a.actions.detailLoaded = false
	a.actions.detailErr = ""
	a.actions.jobs = nil
	ctx := a.actionsWorkContext()
	endpoint := "repos/{owner}/{repo}/actions/runs/" + strconv.FormatInt(runID, 10) + "/jobs?per_page=100"
	go func() {
		defer a.recoverBackground()
		output, err := runner.RunHostingCommand(ctx, "gh", []string{"api", endpoint})
		if ctx.Err() != nil && err != nil {
			return
		}
		var jobs []githubJob
		if err == nil {
			var parsed githubJobList
			if decodeErr := json.Unmarshal([]byte(output), &parsed); decodeErr != nil {
				err = fmt.Errorf("read workflow jobs: %w", decodeErr)
			} else {
				jobs = parsed.Jobs
			}
		}
		a.updateChanged(func() bool {
			if token != a.actions.detailToken || generation != a.generation {
				return false
			}
			a.actions.detailLoading = false
			if err != nil {
				a.actions.detailErr = safeError(err)
				return a.workspaceTab == sectionActions
			}
			a.actions.jobs = jobs
			a.actions.detailLoaded = true
			return a.workspaceTab == sectionActions
		})
	}()
}

// selectedActionRun is the run the detail pane shows.
func (a *app) selectedActionRun() (githubWorkflowRun, bool) {
	runs := a.visibleActionRuns()
	if a.actions.selected < 0 || a.actions.selected >= len(runs) {
		return githubWorkflowRun{}, false
	}
	return runs[a.actions.selected], true
}

// mutateGitHubActionRun cancels or re-runs a run. action is "cancel" or
// "rerun".
func (a *app) mutateGitHubActionRun(run githubWorkflowRun, action string) {
	if a.session == nil || a.actions.actionBusy || run.ID == 0 {
		return
	}
	runner, ok := a.session.(forgeCommandSession)
	if !ok {
		return
	}
	a.applyHostingHints(a.session)
	a.actions.actionToken++
	token := a.actions.actionToken
	generation := a.generation
	a.actions.actionBusy = true
	a.actions.actionErr = ""
	redraw()
	ctx := a.actionsWorkContext()
	endpoint := "repos/{owner}/{repo}/actions/runs/" + strconv.FormatInt(run.ID, 10) + "/" + action
	args := []string{"api", "--method", "POST", endpoint}
	go func() {
		defer a.recoverBackground()
		_, err := runner.RunHostingCommand(ctx, "gh", args)
		if ctx.Err() != nil && err != nil {
			return
		}
		a.updateChanged(func() bool {
			if token != a.actions.actionToken || generation != a.generation {
				return false
			}
			a.actions.actionBusy = false
			if err != nil {
				a.actions.actionErr = safeError(err)
				a.notifyError(err)
				return true
			}
			a.actions.actionErr = ""
			if action == "cancel" {
				a.notify("success", "Workflow run cancellation requested", "")
			} else {
				a.notify("success", "Workflow run re-run requested", "")
			}
			a.loadGitHubActions(true)
			return true
		})
	}()
}

// openActionDispatchModal opens the form that triggers a workflow.
func (a *app) openActionDispatchModal() {
	if len(a.actions.workflows) == 0 {
		return
	}
	a.actions.dispatchOpen = true
	a.actions.dispatchRef = a.currentBranchName()
	if a.actions.dispatchRef == "" {
		a.actions.dispatchRef = "main"
	}
	a.actions.dispatchFailure = ""
	chosen := a.actions.filterID
	if chosen == 0 {
		chosen = a.actions.workflows[0].ID
	} else if _, found := a.workflowByID(chosen); !found {
		chosen = a.actions.workflows[0].ID
	}
	a.selectDispatchWorkflow(chosen)
	redraw()
}

// selectDispatchWorkflow reads the chosen workflow's definition to learn
// whether it accepts workflow_dispatch and which inputs it declares.
func (a *app) selectDispatchWorkflow(id int64) {
	a.actions.dispatchWorkflowID = id
	a.actions.dispatchToken++
	token := a.actions.dispatchToken
	a.actions.dispatchLoading = true
	a.actions.dispatchErr = ""
	a.actions.dispatchCanRun = false
	a.actions.dispatchInputs = nil
	a.actions.dispatchValues = map[string]string{}
	a.actions.dispatchFailure = ""
	a.actions.dispatchVersion++
	workflow, found := a.workflowByID(id)
	if !found || a.session == nil {
		a.actions.dispatchLoading = false
		a.actions.dispatchVersion++
		return
	}
	runner, ok := a.session.(forgeCommandSession)
	if !ok {
		a.actions.dispatchLoading = false
		a.actions.dispatchVersion++
		return
	}
	a.applyHostingHints(a.session)
	generation := a.generation
	ctx := a.actionsWorkContext()
	go func() {
		defer a.recoverBackground()
		spec, err := readWorkflowDispatchSpec(ctx, runner, workflow)
		if ctx.Err() != nil && err != nil {
			return
		}
		a.updateChanged(func() bool {
			if token != a.actions.dispatchToken || generation != a.generation {
				return false
			}
			a.actions.dispatchLoading = false
			if err != nil {
				a.actions.dispatchErr = safeError(err)
				a.actions.dispatchVersion++
				return true
			}
			a.actions.dispatchCanRun = spec.CanDispatch
			a.actions.dispatchInputs = spec.Inputs
			values := make(map[string]string, len(spec.Inputs))
			for _, input := range spec.Inputs {
				value := input.Default
				if input.Type == "boolean" {
					if strings.EqualFold(value, "true") {
						value = "true"
					} else {
						value = "false"
					}
				}
				values[input.Name] = value
			}
			a.actions.dispatchValues = values
			a.actions.dispatchVersion++
			return true
		})
	}()
}

func readWorkflowDispatchSpec(ctx context.Context, runner forgeCommandSession, workflow githubWorkflow) (workflowDispatchSpec, error) {
	path := strings.TrimPrefix(workflow.Path, "/")
	segments := strings.Split(path, "/")
	for index := range segments {
		segments[index] = url.PathEscape(segments[index])
	}
	endpoint := "repos/{owner}/{repo}/contents/" + strings.Join(segments, "/")
	output, err := runner.RunHostingCommand(ctx, "gh", []string{"api", endpoint})
	if err != nil {
		return workflowDispatchSpec{}, err
	}
	var file struct {
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
	}
	if err := json.Unmarshal([]byte(output), &file); err != nil {
		return workflowDispatchSpec{}, fmt.Errorf("read workflow file: %w", err)
	}
	cleaned := strings.NewReplacer("\n", "", "\r", "", " ", "", "\t", "").Replace(file.Content)
	data, err := base64.StdEncoding.DecodeString(cleaned)
	if err != nil {
		return workflowDispatchSpec{}, fmt.Errorf("decode workflow file: %w", err)
	}
	return parseWorkflowDispatch(string(data))
}

func yamlMapValue(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for index := 0; index+1 < len(node.Content); index += 2 {
		if node.Content[index].Value == key {
			return node.Content[index+1]
		}
	}
	return nil
}

// parseWorkflowDispatch reads the on: section of a workflow file and returns
// the inputs workflow_dispatch declares. A workflow without
// workflow_dispatch returns CanDispatch false.
func parseWorkflowDispatch(text string) (workflowDispatchSpec, error) {
	var document yaml.Node
	if err := yaml.Unmarshal([]byte(text), &document); err != nil {
		return workflowDispatchSpec{}, err
	}
	root := &document
	if document.Kind == yaml.DocumentNode && len(document.Content) > 0 {
		root = document.Content[0]
	}
	if root.Kind != yaml.MappingNode {
		return workflowDispatchSpec{}, nil
	}
	onNode := yamlMapValue(root, "on")
	if onNode == nil {
		return workflowDispatchSpec{}, nil
	}
	var spec workflowDispatchSpec
	switch onNode.Kind {
	case yaml.ScalarNode:
		spec.CanDispatch = onNode.Value == "workflow_dispatch"
		return spec, nil
	case yaml.SequenceNode:
		for _, item := range onNode.Content {
			if item.Value == "workflow_dispatch" {
				spec.CanDispatch = true
			}
		}
		return spec, nil
	case yaml.MappingNode:
		dispatch := yamlMapValue(onNode, "workflow_dispatch")
		if dispatch == nil {
			return spec, nil
		}
		spec.CanDispatch = true
		inputs := yamlMapValue(dispatch, "inputs")
		if inputs == nil || inputs.Kind != yaml.MappingNode {
			return spec, nil
		}
		for index := 0; index+1 < len(inputs.Content); index += 2 {
			nameNode, definition := inputs.Content[index], inputs.Content[index+1]
			input := githubWorkflowInput{Name: nameNode.Value, Type: "string"}
			if definition.Kind == yaml.MappingNode {
				if node := yamlMapValue(definition, "description"); node != nil {
					input.Description = node.Value
				}
				if node := yamlMapValue(definition, "required"); node != nil {
					input.Required = strings.EqualFold(node.Value, "true")
				}
				if node := yamlMapValue(definition, "default"); node != nil {
					input.Default = node.Value
				}
				if node := yamlMapValue(definition, "type"); node != nil && node.Value != "" {
					input.Type = strings.ToLower(node.Value)
				}
				if options := yamlMapValue(definition, "options"); options != nil && options.Kind == yaml.SequenceNode {
					for _, option := range options.Content {
						input.Options = append(input.Options, option.Value)
					}
				}
			}
			if input.Type == "choice" && len(input.Options) > 0 && input.Default == "" {
				input.Default = input.Options[0]
			}
			spec.Inputs = append(spec.Inputs, input)
		}
		return spec, nil
	}
	return spec, nil
}

// actionDispatchReady reports whether the trigger form has everything it
// needs to ask GitHub to start the workflow.
func (a *app) actionDispatchReady() bool {
	state := &a.actions
	if state.dispatchBusy || state.dispatchLoading || !state.dispatchCanRun {
		return false
	}
	if strings.TrimSpace(state.dispatchRef) == "" {
		return false
	}
	for _, input := range state.dispatchInputs {
		if input.Required && strings.TrimSpace(state.dispatchValues[input.Name]) == "" {
			return false
		}
	}
	return true
}

// submitActionDispatch starts the chosen workflow on GitHub.
func (a *app) submitActionDispatch() {
	if a.session == nil || a.actions.dispatchBusy {
		return
	}
	ref := strings.TrimSpace(a.actions.dispatchRef)
	if ref == "" {
		a.actions.dispatchFailure = tr("Enter a branch or tag to run the workflow on.")
		redraw()
		return
	}
	for _, input := range a.actions.dispatchInputs {
		if input.Required && strings.TrimSpace(a.actions.dispatchValues[input.Name]) == "" {
			a.actions.dispatchFailure = tr("Fill in every required workflow input.")
			redraw()
			return
		}
	}
	if !a.actionDispatchReady() {
		return
	}
	workflowID := a.actions.dispatchWorkflowID
	if workflowID == 0 {
		return
	}
	runner, ok := a.session.(forgeCommandSession)
	if !ok {
		return
	}
	args := []string{"workflow", "run", strconv.FormatInt(workflowID, 10), "--ref", ref}
	for _, input := range a.actions.dispatchInputs {
		value := strings.TrimSpace(a.actions.dispatchValues[input.Name])
		if input.Type == "boolean" {
			if strings.EqualFold(value, "true") {
				value = "true"
			} else {
				value = "false"
			}
			args = append(args, "-F", input.Name+"="+value)
		} else {
			args = append(args, "-f", input.Name+"="+value)
		}
	}
	a.applyHostingHints(a.session)
	a.actions.dispatchToken++
	token := a.actions.dispatchToken
	generation := a.generation
	a.actions.dispatchBusy = true
	a.actions.dispatchFailure = ""
	redraw()
	ctx := a.actionsWorkContext()
	go func() {
		defer a.recoverBackground()
		_, err := runner.RunHostingCommand(ctx, "gh", args)
		if ctx.Err() != nil && err != nil {
			return
		}
		a.updateChanged(func() bool {
			if token != a.actions.dispatchToken || generation != a.generation {
				return false
			}
			a.actions.dispatchBusy = false
			if err != nil {
				a.actions.dispatchFailure = safeError(err)
				return true
			}
			a.actions.dispatchOpen = false
			a.actions.dispatchFailure = ""
			a.notify("success", "Workflow run started", "")
			a.loadGitHubActions(true)
			return true
		})
	}()
}
