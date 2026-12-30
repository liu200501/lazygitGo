package forge

import (
	"slices"
	"testing"
)

// The servers refuse a line sent as a string, and glab refuses bracket keys.
func TestLineCommentsSendTheTypesTheServersTake(t *testing.T) {
	line := Mutation{Kind: MutationLineComment, Body: "note", Line: LineTarget{Path: "a.go", OldLine: 2, BaseSHA: "b", StartSHA: "s", HeadSHA: "h"}}
	for _, test := range []struct {
		build func(ChangeRequest, Mutation) ([]string, error)
		want  string
	}{
		{githubMutationArgs, "line=2"},
		{gitlabMutationArgs, `position={"base_sha":"b","head_sha":"h","new_path":"a.go","old_line":2,"old_path":"a.go","position_type":"text","start_sha":"s"}`},
	} {
		args, err := test.build(ChangeRequest{Number: 1}, line)
		if err != nil {
			t.Fatal(err)
		}
		if i := slices.Index(args, test.want); i < 1 || args[i-1] != "--field" {
			t.Errorf("args = %q, want --field %s", args, test.want)
		}
	}
	if !githubDiscussion(githubComment{Path: "a.go", Side: "LEFT"}).OldSide {
		t.Error("a comment on a removed line was read as one on the new version")
	}
}
