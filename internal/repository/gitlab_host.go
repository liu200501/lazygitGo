package repository

import (
	"net/url"
	"strings"
)

type gitlabRemotesKey struct{}

// gitlabRepoOverride returns the GITLAB_REPO entry glab needs when GITLAB_HOST
// names a server none of the remotes is on, "" when it needs none. A company
// may serve Git on git.example.com and the GitLab API on gitlab.example.com:
// glab then refuses to work out the project, though the path is the same. The
// project of the first remote is named on the host the user set.
func gitlabRepoOverride(environment, remoteURLs []string) string {
	values := map[string]string{}
	for _, entry := range environment {
		name, value, _ := strings.Cut(entry, "=")
		values[name] = strings.TrimSpace(value)
	}
	if values["GITLAB_REPO"] != "" {
		return ""
	}
	address := values["GITLAB_HOST"]
	if address == "" {
		address = values["GITLAB_URI"]
	}
	if address == "" {
		address = values["GL_HOST"]
	}
	if address == "" {
		return ""
	}
	if !strings.Contains(address, "://") {
		address = "https://" + address
	}
	server, err := url.Parse(address)
	if err != nil || server.Hostname() == "" || server.User != nil {
		return ""
	}
	project, named := "", false
	for _, remote := range remoteURLs {
		same := strings.EqualFold(remoteURLHost(remote), server.Hostname())
		// With a port in it, glab knows only an HTTP remote of that port.
		if same && (server.Port() == "" || strings.EqualFold(remoteURLAddress(remote), server.Host)) {
			return ""
		}
		if path := remoteURLProject(remote); path != "" && (project == "" || same && !named) {
			project, named = path, same
		}
	}
	if project == "" {
		return ""
	}
	return "GITLAB_REPO=" + strings.TrimRight(server.String(), "/") + "/" + project
}

// remoteURLAddress is the host and port of an HTTP remote, "" for another.
func remoteURLAddress(remoteURL string) string {
	parsed, err := url.Parse(strings.TrimSpace(remoteURL))
	if err != nil || parsed.Scheme != "http" && parsed.Scheme != "https" {
		return ""
	}
	return parsed.Host
}

// remoteURLProject is the group/project path of a network remote, "" for a
// local one.
func remoteURLProject(remoteURL string) string {
	host := remoteURLHost(remoteURL)
	if host == "" {
		return ""
	}
	path := ""
	if parsed, err := url.Parse(strings.TrimSpace(remoteURL)); err == nil && parsed.Hostname() != "" {
		path = parsed.Path
	} else if _, after, ok := strings.Cut(remoteURL, host+":"); ok {
		path = after
	}
	path = strings.TrimSuffix(strings.Trim(strings.TrimSpace(path), "/"), ".git")
	if !strings.Contains(path, "/") {
		return ""
	}
	return path
}
