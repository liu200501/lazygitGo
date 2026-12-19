package repository

import "strings"

// remoteDefaultBranches names the branch each remote's HEAD points at, as far
// as this repository has recorded it: a clone writes refs/remotes/<name>/HEAD,
// and it can lag behind the server. A remote with none is left out. Nothing is
// asked of the server.
func (s *gitSession) remoteDefaultBranches(remotes []Remote) map[string]string {
	if len(remotes) == 0 {
		return nil
	}
	args := []string{"for-each-ref", "--format=%(refname)%09%(symref)"}
	for _, remote := range remotes {
		args = append(args, "refs/remotes/"+remote.Name+"/HEAD")
	}
	out, err := s.gitText(args...)
	if err != nil {
		return nil
	}
	defaults := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		head, target, found := strings.Cut(strings.TrimSpace(line), "\t")
		prefix := strings.TrimSuffix(head, "HEAD")
		if branch, ok := strings.CutPrefix(target, prefix); found && ok {
			defaults[strings.TrimSuffix(strings.TrimPrefix(prefix, "refs/remotes/"), "/")] = branch
		}
	}
	return defaults
}
