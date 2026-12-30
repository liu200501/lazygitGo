package forge

import (
	"strings"
	"testing"
)

func TestDeleteCommentArgs(t *testing.T) {
	request := ChangeRequest{Number: 7}
	for _, test := range []struct {
		build func(ChangeRequest, Mutation) ([]string, error)
		kind  DiscussionKind
		want  string
	}{
		{githubMutationArgs, DiscussionGeneral, "api --method DELETE repos/{owner}/{repo}/issues/comments/12"},
		{githubMutationArgs, DiscussionCode, "api --method DELETE repos/{owner}/{repo}/pulls/comments/12"},
		{gitlabMutationArgs, DiscussionThread, "api --method DELETE projects/:fullpath/merge_requests/7/notes/12"},
	} {
		args, err := test.build(request, Mutation{Kind: MutationDelete, Discussion: Discussion{Kind: test.kind, CommentID: "12"}})
		if err != nil || strings.Join(args, " ") != test.want {
			t.Errorf("args = %q, %v; want %q", args, err, test.want)
		}
	}
}
