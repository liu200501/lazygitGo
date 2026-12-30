package repository

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// A page's list read by itself is the one the complete details bring.
func TestSnapshotPartsMatchTheDetails(t *testing.T) {
	t.Parallel()
	dir, full := newThreeCommitHistory(t)
	session := full.(*gitSession)
	ctx := context.Background()
	runGit(t, dir, "branch", "side")
	runGit(t, dir, "tag", "v1")
	if err := os.WriteFile(filepath.Join(dir, "kept.txt"), []byte("kept\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "stash", "push", "--include-untracked", "-m", "kept")
	if err := os.WriteFile(filepath.Join(dir, "kept.txt"), []byte("again\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := session.CreateCheckpoint(ctx, "point"); err != nil {
		t.Fatal(err)
	}
	core, err := session.CoreSnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	details, err := session.WorkspaceDetails(ctx, core, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(details.Branches) != 2 || len(details.Stashes) != 1 || len(details.Tags) != 1 || len(details.WorkSnapshots) != 1 || len(details.Reflog) == 0 {
		t.Fatalf("the fixture lacks a list: %+v", details)
	}
	for part := PartBranches; part <= PartJournal; part++ {
		read, err := session.SnapshotPart(ctx, core, part)
		if err != nil {
			t.Fatalf("part %d: %v", part, err)
		}
		// The two reads may fall in different seconds, which only the age shows.
		for _, snapshot := range []*Snapshot{&details, &read} {
			for i := range snapshot.Stashes {
				snapshot.Stashes[i].Recency = ""
			}
		}
		want := Snapshot{}.WithPart(part, details)
		if got := (Snapshot{}).WithPart(part, read); !reflect.DeepEqual(got, want) {
			t.Errorf("part %d = %+v\nwant %+v", part, got, want)
		}
	}
}
