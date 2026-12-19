package repository

import (
	"encoding/json"
	"reflect"
	"testing"
	"unsafe"
)

// Saved files hold a commit's fields flat, as before some were grouped.
func TestCommitJSONKeepsItsShape(t *testing.T) {
	saved := `{"Hash":"abc","Subject":"s","LinesAdded":3,"Tags":["v1"],"Refs":[{"Name":"main"}],"ChangeID":"kz","JJDescription":"d","Empty":true}`
	var commit Commit
	if err := json.Unmarshal([]byte(saved), &commit); err != nil {
		t.Fatal(err)
	}
	if commit.Hash != "abc" || commit.LinesAdded != 3 || !commit.Empty || commit.ChangeID() != "kz" || commit.JJDescription() != "d" ||
		!reflect.DeepEqual(commit.Tags(), []string{"v1"}) || len(commit.Refs()) != 1 || commit.Refs()[0].Name != "main" {
		t.Fatalf("read %+v", commit)
	}
	data, err := json.Marshal(commit)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	if fields["ChangeID"] != "kz" || fields["Tags"] == nil || fields["Marks"] != nil || fields["JJ"] != nil {
		t.Fatalf("wrote %s", data)
	}
	var again Commit
	if err := json.Unmarshal(data, &again); err != nil || !reflect.DeepEqual(again, commit) {
		t.Fatalf("again %+v, %v", again, err)
	}
	var plain Commit
	if err := json.Unmarshal([]byte(`{"Hash":"abc"}`), &plain); err != nil || plain.Marks != nil || plain.JJ != nil {
		t.Fatalf("plain %+v, %v", plain, err)
	}
}

// A history list holds hundreds of thousands of these.
func TestCommitStaysSmall(t *testing.T) {
	if size := unsafe.Sizeof(Commit{}); unsafe.Sizeof("") == 16 && size > 152 {
		t.Fatalf("a commit takes %d bytes", size)
	}
}

func TestParentsShareTheHashListedAfter(t *testing.T) {
	commits := parseCommitLog("c\x1fc\x1fn\x1fe\x1f1\x1fb a\x1f\x1fs\nb\x1fb\x1fn\x1fe\x1f1\x1fa\x1f\x1fs\na\x1fa\x1fn\x1fe\x1f1\x1f\x1f\x1fs\n")
	if len(commits) != 3 || !reflect.DeepEqual(commits[0].Parents, []string{"b", "a"}) || !reflect.DeepEqual(commits[1].Parents, []string{"a"}) {
		t.Fatalf("commits = %+v", commits)
	}
	if unsafe.StringData(commits[0].Parents[0]) != unsafe.StringData(commits[1].Hash) || commits[2].Parents != nil || commits[0].Marks != nil {
		t.Fatalf("commits = %+v", commits)
	}
}
