package forge

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// FileReader reads a file of the repository as it is at a commit. A request's
// diff carries only the lines around each change, so showing a changed file
// whole needs the file itself.
type FileReader interface {
	FileAt(ctx context.Context, path, ref string) (string, error)
}

func (c *cliClient) FileAt(ctx context.Context, path, ref string) (string, error) {
	if c == nil || c.runner == nil {
		return "", errors.New("forge command runner is unavailable")
	}
	if path == "" || ref == "" {
		return "", errors.New("a file path and a commit are required")
	}
	tool, err := c.runner.PullRequestTool(ctx)
	if err != nil {
		return "", err
	}
	segments := strings.Split(path, "/")
	for i, segment := range segments {
		segments[i] = url.PathEscape(segment)
	}
	escaped, at := strings.Join(segments, "/"), url.QueryEscape(ref)
	var endpoint string
	switch tool {
	case "gh":
		endpoint = "repos/{owner}/{repo}/contents/" + escaped + "?ref=" + at
	case giteaTool:
		endpoint = "{repository}/contents/" + escaped + "?ref=" + at
	case "glab":
		endpoint = "projects/:fullpath/repository/files/" + url.PathEscape(path) + "?ref=" + at
	case bitbucketCloudTool:
		endpoint = "{repository}/src/" + url.PathEscape(ref) + "/" + escaped
	case bitbucketServerTool:
		endpoint = "{repository}/raw/" + escaped + "?at=" + at
	default:
		return "", fmt.Errorf("unsupported hosting tool %q", tool)
	}
	data, err := c.api(ctx, tool, endpoint)
	if err != nil {
		return "", err
	}
	// Bitbucket answers with the file itself; the others wrap it in JSON.
	if tool == bitbucketCloudTool || tool == bitbucketServerTool {
		return string(data), nil
	}
	var file struct {
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return "", fmt.Errorf("decode file content: %w", err)
	}
	// GitHub leaves the content out of a file over its size limit.
	if file.Encoding != "base64" {
		return "", errors.New("the host did not send the file content")
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(file.Content, "\n", ""))
	if err != nil {
		return "", fmt.Errorf("decode file content: %w", err)
	}
	return string(decoded), nil
}
