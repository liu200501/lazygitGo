package app

import (
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The loaded commits can be only the change, its child and its parent, so a
// rebase would have nowhere to go unless the bookmarks are offered too.
func TestJJRebaseDestinationsIncludeBookmarks(t *testing.T) {
	change := repository.Commit{Hash: "cccccccccc", Parents: []string{"pppppppppp"}}
	form := &jjRewriteForm{preview: repository.JJRewritePreview{Affected: []repository.JJPushCommit{{Hash: "cccccccccc"}, {Hash: "dddddddddd"}}}}
	view := repository.Snapshot{
		Branches: []repository.Branch{
			{Name: "main", JJBookmark: repository.JJBookmarkState{Target: "pppppppppp"}},
			{Name: "topic", JJBookmark: repository.JJBookmarkState{Target: "tttttttttt1234"}},
		},
		Remotes: []repository.Remote{{Name: "origin", Branches: []repository.RemoteBranch{
			{Name: "topic", JJBookmark: repository.JJBookmarkState{Target: "tttttttttt1234"}},
			{Name: "old", JJBookmark: repository.JJBookmarkState{Target: "oooooooooo1234"}},
			{Name: "gone", JJBookmark: repository.JJBookmarkState{Target: "gggggggggg", PendingDeletion: true}},
		}}},
	}
	form.destinations(change, []repository.Commit{change, {Hash: "pppppppppp"}}, view)
	want := []string{"topic · tttttttt", "old@origin · oooooooo"}
	if len(form.labels) != len(want) {
		t.Fatalf("labels = %q, want %q", form.labels, want)
	}
	for i, label := range want {
		if form.labels[i] != label {
			t.Errorf("labels[%d] = %q, want %q", i, form.labels[i], label)
		}
	}
	// The present parent can stay beside a new one, but not twice the same.
	if len(form.alsoLabels) != 4 || form.hashes[form.alsoLabels[0]] != "" || form.hashes[form.alsoLabels[1]] != "pppppppppp" {
		t.Errorf("second parents = %q", form.alsoLabels)
	}
	form.loaded, form.destination = true, want[0]
	if !form.ready(repository.JJRebaseRevision) {
		t.Error("a rebase without a second parent is refused")
	}
	if form.also = want[0]; form.ready(repository.JJRebaseRevision) {
		t.Error("the same parent is accepted twice")
	}
	if form.hashes["topic · tttttttt"] != "tttttttttt1234" {
		t.Errorf("topic hash = %q", form.hashes["topic · tttttttt"])
	}
}
