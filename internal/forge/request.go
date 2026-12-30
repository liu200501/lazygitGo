package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
)

// ReadRequest reads one request by its number, as a listing would give it.
func ReadRequest(ctx context.Context, runner CommandRunner, number int) (ChangeRequest, error) {
	if runner == nil {
		return ChangeRequest{}, errors.New("forge command runner is unavailable")
	}
	if number <= 0 {
		return ChangeRequest{}, errors.New("change request number is required")
	}
	tool, err := runner.PullRequestTool(ctx)
	if err != nil {
		return ChangeRequest{}, err
	}
	request, err := (&cliClient{runner: runner}).readRequest(ctx, tool, number)
	if err == nil && request.Number != number {
		err = errors.New("the server returned another change request")
	}
	if err != nil {
		return ChangeRequest{}, err
	}
	return request, nil
}

func (c *cliClient) readRequest(ctx context.Context, tool string, number int) (ChangeRequest, error) {
	switch tool {
	case "gh":
		output, err := c.runner.RunHostingCommand(ctx, tool, []string{"pr", "view", strconv.Itoa(number), "--json", githubRequestFields})
		if err != nil {
			return ChangeRequest{}, err
		}
		return onlyRequest(parseGitHub([]byte("[" + output + "]")))
	case "glab":
		data, err := c.api(ctx, tool, fmt.Sprintf("projects/:fullpath/merge_requests/%d", number))
		if err != nil {
			return ChangeRequest{}, err
		}
		return onlyRequest(parseGitLab([]byte("[" + string(data) + "]")))
	case giteaTool:
		pull, err := c.giteaPull(ctx, number)
		return pull.changeRequest(), err
	case bitbucketCloudTool:
		var pull bitbucketCloudPull
		err := c.decodeRequest(ctx, tool, fmt.Sprintf("{repository}/pullrequests/%d", number), &pull)
		return pull.changeRequest(), err
	case bitbucketServerTool:
		var pull bitbucketServerPull
		err := c.decodeRequest(ctx, tool, fmt.Sprintf("{repository}/pull-requests/%d", number), &pull)
		return pull.changeRequest(), err
	case gerritTool:
		root, project, err := c.gerritTarget(ctx)
		if err != nil {
			return ChangeRequest{}, err
		}
		var change gerritChange
		if err := c.decodeRequest(ctx, tool, fmt.Sprintf("changes/%d?o=CURRENT_REVISION&o=DETAILED_ACCOUNTS", number), &change); err != nil {
			return ChangeRequest{}, err
		}
		// Gerrit numbers the changes of all its projects together.
		if change.Project != project {
			return ChangeRequest{}, errors.New("this change is of another Gerrit project")
		}
		return change.changeRequest(root), nil
	}
	return ChangeRequest{}, fmt.Errorf("unsupported hosting tool %q", tool)
}

func (c *cliClient) decodeRequest(ctx context.Context, tool, endpoint string, into any) error {
	data, err := c.api(ctx, tool, endpoint)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, into); err != nil {
		return fmt.Errorf("decode change request: %w", err)
	}
	return nil
}

func onlyRequest(requests []ChangeRequest, err error) (ChangeRequest, error) {
	if err != nil {
		return ChangeRequest{}, err
	}
	if len(requests) != 1 {
		return ChangeRequest{}, errors.New("the server returned no change request")
	}
	return requests[0], nil
}
