package repository

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// attachmentLimit bounds one file attached to a comment.
const attachmentLimit = 10 << 20

var (
	gitlabUploadPath       = regexp.MustCompile(`(?:^|/)uploads/([0-9a-f]{32})/([^/?#]+)$`)
	giteaAttachmentPath    = regexp.MustCompile(`/attachments/([0-9a-fA-F-]{36})$`)
	bitbucketAttachmentRef = regexp.MustCompile(`^attachment:[0-9]+/([0-9]+)$|/repos/[^/]+/attachments/([0-9]+)$`)
)

// quietHostingKey keeps a command out of the command log: its answer is a file.
type quietHostingKey struct{}

// ErrNoAttachment says an address is not one the hosting server has to be
// asked for with its access.
var ErrNoAttachment = errors.New("not an attachment of the hosting server")

// escapedName is a file's name for an address, whether or not it already was
// one. A plus sign may be read as a space.
func escapedName(name string) string {
	if plain, err := url.PathUnescape(name); err == nil {
		name = plain
	}
	return strings.ReplaceAll(url.PathEscape(name), "+", "%2B")
}

// HostingAttachment reads a file attached to a comment, with the access of the
// hosting settings. ref is the address as the comment gives it: of a GitLab
// upload, or of an attachment of Gitea, Forgejo or Bitbucket Data Center. Only
// its path is used, so the access goes to the repository's own server.
func (s *gitSession) HostingAttachment(ctx context.Context, ref string) ([]byte, error) {
	tool, err := s.PullRequestTool(ctx)
	if err != nil {
		return nil, err
	}
	ctx = s.routed(ctx)
	switch tool {
	case "glab":
		match := gitlabUploadPath.FindStringSubmatch(ref)
		if match == nil {
			return nil, ErrNoAttachment
		}
		output, err := s.runHosting(context.WithValue(ctx, quietHostingKey{}, true), tool,
			[]string{"api", "projects/:fullpath/uploads/" + match[1] + "/" + escapedName(match[2])})
		if err != nil {
			return nil, err
		}
		if len(output) > attachmentLimit {
			return nil, errors.New("the attachment is too large")
		}
		return []byte(output), nil
	case GiteaTool:
		match := giteaAttachmentPath.FindStringSubmatch(ref)
		target := s.giteaTarget()
		if match == nil || target.root == "" {
			return nil, ErrNoAttachment
		}
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, target.root+"/attachments/"+match[1], nil)
		if err != nil {
			return nil, err
		}
		request.Header.Set("User-Agent", "lazygitGo")
		if target.token != "" {
			request.Header.Set("Authorization", "token "+target.token)
		}
		response, err := hostingClient(ctx, giteaHTTPClient).Do(request)
		if err != nil {
			return nil, fmt.Errorf("gitea: %w", err)
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("gitea: the attachment is not readable (HTTP %d)", response.StatusCode)
		}
		data, err := io.ReadAll(io.LimitReader(response.Body, attachmentLimit+1))
		if err != nil {
			return nil, err
		}
		if len(data) > attachmentLimit {
			return nil, errors.New("the attachment is too large")
		}
		return data, nil
	case BitbucketServerTool:
		match := bitbucketAttachmentRef.FindStringSubmatch(ref)
		if match == nil {
			return nil, ErrNoAttachment
		}
		output, _, err := sendBitbucket(ctx, s.bitbucketTarget(), http.MethodGet, "{repository}/attachments/"+match[1]+match[2], "", nil)
		if err != nil {
			return nil, err
		}
		if len(output) > attachmentLimit {
			return nil, errors.New("the attachment is too large")
		}
		return []byte(output), nil
	}
	return nil, ErrNoAttachment
}
