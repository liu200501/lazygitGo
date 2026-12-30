package repository

import (
	"slices"
	"strings"
)

type wslRemotesKey struct{}

// wslRepoOverride names the project to gh or glab for a repository inside WSL.
// Left to work it out, they run Windows Git in the folder, which refuses a
// repository it does not own. It returns "" when the user already named one.
func wslRepoOverride(program string, environment, remoteURLs []string) string {
	name := "GH_REPO"
	if program == "glab" {
		name = "GITLAB_REPO"
	}
	for _, entry := range environment {
		if key, value, _ := strings.Cut(entry, "="); strings.EqualFold(key, name) && value != "" {
			return ""
		}
	}
	for _, remote := range remoteURLs {
		host, project := remoteURLHost(remote), remoteURLProject(remote)
		if host == "" || project == "" {
			continue
		}
		if program == "glab" {
			return name + "=https://" + host + "/" + project
		}
		return name + "=" + host + "/" + project
	}
	return ""
}

// upstreamFirstRemoteURLs lists the remotes as gh ranks them: a fork's pull
// requests are on the project it was forked from.
func (s *gitSession) upstreamFirstRemoteURLs() []string {
	urls := s.bitbucketRemoteURLs()
	for _, remote := range s.git.Loaders.RemoteLoader.GetRemotes() {
		if remote.Name == "upstream" {
			return append(slices.Clone(remote.Urls), urls...)
		}
	}
	return urls
}
