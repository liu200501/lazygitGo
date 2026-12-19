package repository

import (
	"context"
	"strings"
)

// JJBookmarkState augments the shared branch rows without synthesizing Git
// upstreams. A remote may still be tracked after its local bookmark is gone.
type JJBookmarkState struct {
	Tracked, PendingDeletion, WorkingCopy bool
	Target                                string // full commit ID when the bookmark has one unambiguous target
	ConflictTargets                       string // full IDs separated by commas, or '-' for a deletion
}

const jjBookmarkTemplate = `"{\"name\":" ++ json(name) ++ ",\"remote\":" ++ json(remote) ++
 ",\"tracked\":" ++ json(tracked) ++ ",\"trackingPresent\":" ++ json(tracking_present) ++
 ",\"present\":" ++ json(present) ++ ",\"conflict\":" ++ json(conflict) ++
 ",\"workingCopy\":" ++ json(if(normal_target, normal_target.current_working_copy(), false)) ++
 ",\"subject\":" ++ json(if(normal_target, normal_target.description().first_line(), "")) ++
 ",\"targets\":" ++ json(added_targets.map(|c| if(c, c.commit_id(), "-"))) ++ "}\n"`

type jjBookmarkEntry struct {
	Name, Remote, Subject                                    string
	Tracked, TrackingPresent, Present, Conflict, WorkingCopy bool
	Targets                                                  []string
}

func (s *gitSession) jjBookmarks(ctx context.Context, remotes []Remote) ([]Branch, []Remote, error) {
	output, err := s.jjRead(ctx, "bookmark", "list", "--all-remotes", "-T", jjBookmarkTemplate)
	if err != nil {
		return nil, nil, err
	}
	entries, err := parseJSONLines[jjBookmarkEntry](output)
	if err != nil {
		return nil, nil, err
	}
	byRemote := make(map[string]int, len(remotes))
	for i, r := range remotes {
		byRemote[r.Name] = i
	}
	var branches []Branch
	for _, e := range entries {
		if e.Remote == "git" {
			continue
		}
		state := JJBookmarkState{Tracked: e.Tracked, WorkingCopy: e.WorkingCopy}
		if e.Conflict {
			state.ConflictTargets = strings.Join(e.Targets, ", ")
		} else if len(e.Targets) == 1 && e.Targets[0] != "-" {
			state.Target = e.Targets[0]
		}
		if e.Remote == "" {
			if e.Present {
				branches = append(branches, Branch{Name: e.Name, Subject: e.Subject, JJBookmark: state})
			}
			continue
		}
		state.PendingDeletion = e.Tracked && !e.TrackingPresent
		i, ok := byRemote[e.Remote]
		if !ok {
			i = len(remotes)
			byRemote[e.Remote] = i
			remotes = append(remotes, Remote{Name: e.Remote})
		}
		remotes[i].Branches = append(remotes[i].Branches, RemoteBranch{Name: e.Name, RemoteName: e.Remote, JJBookmark: state})
	}
	return branches, remotes, nil
}
