package forge

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

// Capabilities says what the connected credentials may do, so the UI can hide
// controls that would only fail. Only what the server positively says counts:
// where it does not tell, a change is let through, and says why it failed.
type Capabilities struct {
	// ReadOnly says, as UI text, why nothing of a request can be changed, and
	// Issues the same of issues. They are empty where something can.
	ReadOnly, Issues string
	Scopes           []string
}

func readOnly(hint string) Capabilities { return Capabilities{ReadOnly: hint, Issues: hint} }

// Capabilities asks what the token was made for. GitLab reports that, GitHub
// does for its classic tokens; Gitea and Forgejo are tried with calls that
// change nothing.
func (c *cliClient) Capabilities(ctx context.Context) (Capabilities, error) {
	if c == nil || c.runner == nil {
		return Capabilities{}, errors.New("forge command runner is unavailable")
	}
	tool, err := c.runner.PullRequestTool(ctx)
	if err != nil {
		return Capabilities{}, err
	}
	switch tool {
	case "gh":
		// A failure here is told by the calls that matter.
		output, err := c.quiet(ctx, tool, "api", "-i", "user")
		if err != nil {
			return Capabilities{}, nil
		}
		return parseGitHubCapabilities(output), nil
	case "glab":
		output, err := c.quiet(ctx, tool, "api", "personal_access_tokens/self")
		if err != nil {
			return Capabilities{}, nil
		}
		return parseGitLabCapabilities([]byte(output)), nil
	case giteaTool:
		// Its requests are read without an account too, but not written. A 403
		// only means that the token may not read the account.
		if _, err := c.quiet(ctx, tool, "api", "user"); credentialsRejected(err) {
			return readOnly(HintAnonymousAccess), nil
		}
		return (giteaAdapter{c}).token(ctx).capabilities(), nil
	case gerritTool:
		// Gerrit answers an anonymous account request with 403.
		if _, err := c.quiet(ctx, tool, "api", "accounts/self"); credentialsRejected(err) || accessForbidden(err) {
			return readOnly(HintAnonymousAccess), nil
		}
	case bitbucketServerTool:
		who, err := (bitbucketServerAdapter{c}).account(ctx)
		if err == nil && who.Name == "" {
			return readOnly(HintAnonymousAccess), nil
		}
	}
	return Capabilities{}, nil
}

func (t giteaToken) capabilities() Capabilities {
	switch {
	case t.NoTalk && t.NoCode:
		return readOnly(HintGiteaReadOnly)
	case t.NoTalk:
		return Capabilities{Issues: HintGiteaNoIssues}
	}
	return Capabilities{}
}

// parseGitHubCapabilities reads the headers of an answer. GitHub names the
// scopes of a classic token there; it leaves the header out for the others,
// whose permissions it does not tell.
func parseGitHubCapabilities(answer string) Capabilities {
	for line := range strings.Lines(answer) {
		line = strings.TrimSpace(line)
		if line == "" {
			break
		}
		name, value, _ := strings.Cut(line, ":")
		if !strings.EqualFold(name, "X-Oauth-Scopes") {
			continue
		}
		scopes := strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ' ' })
		if !slices.Contains(scopes, "repo") && !slices.Contains(scopes, "public_repo") {
			known := readOnly(HintGitHubReadOnly)
			known.Scopes = scopes
			return known
		}
		return Capabilities{Scopes: scopes}
	}
	return Capabilities{}
}

func parseGitLabCapabilities(data []byte) Capabilities {
	var token struct {
		Scopes []string `json:"scopes"`
		// Granular tokens have permissions one by one in place of scopes.
		Granular bool `json:"granular"`
	}
	if json.Unmarshal(data, &token) != nil || len(token.Scopes) == 0 || token.Granular || slices.Contains(token.Scopes, "api") {
		return Capabilities{Scopes: token.Scopes}
	}
	known := readOnly(HintGitLabReadOnly)
	known.Scopes = token.Scopes
	return known
}
