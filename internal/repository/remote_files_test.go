package repository

import "testing"

func TestParseRemoteStatusFiles(t *testing.T) {
	t.Parallel()
	status, err := parseStatusV2("1 .M N... 100644 100644 100644 a b tracked.txt\x002 R. N... 100644 100644 100644 a b R100 new name.txt\x00old name.txt\x00u UU N... 100644 100644 100644 100644 a b c conflict.txt\x00? untracked.bin\x00")
	if err != nil {
		t.Fatal(err)
	}
	files := status.files
	if len(files) != 4 {
		t.Fatalf("files = %#v", files)
	}
	if files[0].Path != "tracked.txt" || !files[0].Tracked || !files[0].HasUnstagedChanges || files[0].HasStagedChanges {
		t.Errorf("modified file = %#v", files[0])
	}
	if files[1].Path != "new name.txt" || files[1].PreviousPath != "old name.txt" || !files[1].HasStagedChanges {
		t.Errorf("rename = %#v", files[1])
	}
	if !files[2].HasMergeConflicts || !files[2].HasInlineMergeConflicts {
		t.Errorf("conflict = %#v", files[2])
	}
	if files[3].Path != "untracked.bin" || files[3].Tracked || files[3].HasStagedChanges || !files[3].HasUnstagedChanges {
		t.Errorf("untracked = %#v", files[3])
	}
}

func TestParseRemoteStatusFilesRejectsTruncatedRename(t *testing.T) {
	t.Parallel()
	if _, err := parseStatusV2("2 R. N... 100644 100644 100644 a b R100 new.txt\x00"); err == nil {
		t.Fatal("truncated rename was accepted")
	}
}
