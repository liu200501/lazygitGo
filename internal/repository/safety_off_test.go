package repository

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// With the journal off nothing is recorded, not even what the essential level
// records: staging and ignore rules.
func TestSafetyOffRecordsNothing(t *testing.T) {
	previous := CurrentSafetyLevel()
	t.Cleanup(func() { SetSafetyLevel(previous) })
	for level, want := range map[SafetyLevel]int{SafetyOff: 0, SafetyEssential: 2} {
		root, session := recoveryRepository(t)
		SetSafetyLevel(level)
		if err := os.WriteFile(filepath.Join(root, "new.txt"), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := session.StageFiles(context.Background(), []File{{Path: "new.txt"}}); err != nil {
			t.Fatal(err)
		}
		if err := session.IgnoreFile(context.Background(), File{Path: "new.txt"}); err != nil {
			t.Fatal(err)
		}
		records, err := session.Operations(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if len(records) != want {
			t.Errorf("level %d recorded %d entries, want %d", level, len(records), want)
		}
	}
}

// A Custom Patch history edit needs its record while it runs. With the journal
// off, nothing of it is left once it finishes.
func TestSafetyOffForgetsAFinishedHistoryPatch(t *testing.T) {
	previous := CurrentSafetyLevel()
	t.Cleanup(func() { SetSafetyLevel(previous) })
	f := newHistoryPatchFixture(t)
	SetSafetyLevel(SafetyOff)
	writePatchImportFile(t, f.dir, "b.txt", []byte("unsaved\n"))
	f.apply(t, f.request(HistoryPatchRemove))
	records, err := f.session.Operations(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 0 {
		t.Errorf("records left: %#v", records)
	}
	if refs := gitOutput(t, f.dir, "for-each-ref", "--format=%(refname)", "refs/lazygit-desktop", "refs/lazygitgo"); refs != "" {
		t.Errorf("refs left: %s", refs)
	}
}
