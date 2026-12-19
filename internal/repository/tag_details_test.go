package repository

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func tagDetailsTestRepository(t *testing.T) (string, interface {
	TagDetails(context.Context, string) (TagDetails, error)
	MergeTag(context.Context, string, string, string) error
}) {
	t.Helper()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Tag Tester")
	runGit(t, dir, "config", "user.email", "tag@example.com")
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "history.txt"), []byte(text+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		runGit(t, dir, "add", "history.txt")
		runGit(t, dir, "commit", "-m", text)
	}
	write("base")
	runGit(t, dir, "tag", "v-base")
	write("current")
	write("next")
	runGit(t, dir, "tag", "-a", "v-next", "-m", "Next release")
	runGit(t, dir, "reset", "--hard", "HEAD~1")

	opened, err := (Opener{}).Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if closer, ok := opened.(interface{ Close() error }); ok {
		t.Cleanup(func() { _ = closer.Close() })
	}
	session, ok := opened.(interface {
		TagDetails(context.Context, string) (TagDetails, error)
		MergeTag(context.Context, string, string, string) error
	})
	if !ok {
		t.Fatal("repository session does not expose tag details")
	}
	return dir, session
}

func TestTagDetailsReadsOnlyTheSelectedTargetAndHEADRelation(t *testing.T) {
	t.Parallel()
	_, session := tagDetailsTestRepository(t)
	ctx := context.Background()

	base, err := session.TagDetails(ctx, "v-base")
	if err != nil {
		t.Fatal(err)
	}
	if base.Annotated || base.Commit.Subject != "base" || base.Relation != TagRelationContained || base.Ahead != 1 || base.Behind != 0 {
		t.Fatalf("base tag details = %#v", base)
	}

	next, err := session.TagDetails(ctx, "v-next")
	if err != nil {
		t.Fatal(err)
	}
	if !next.Annotated || next.TaggerName != "Tag Tester" || next.Commit.Subject != "next" ||
		next.Relation != TagRelationFastForward || next.Ahead != 0 || next.Behind != 1 {
		t.Fatalf("next tag details = %#v", next)
	}
}

func TestMergeTagUsesTheReviewedTargetAndHEAD(t *testing.T) {
	dir, session := tagDetailsTestRepository(t)
	ctx := context.Background()
	previous := SafetyJournalEnabled()
	SetSafetyJournalEnabled(false)
	t.Cleanup(func() { SetSafetyJournalEnabled(previous) })

	detail, err := session.TagDetails(ctx, "v-next")
	if err != nil {
		t.Fatal(err)
	}
	if err := session.MergeTag(ctx, "v-next", detail.Commit.Hash, detail.HeadHash); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD")); got != detail.Commit.Hash {
		t.Fatalf("HEAD = %s, want tag target %s", got, detail.Commit.Hash)
	}
}

func TestMergeTagRejectsAStaleConfirmation(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name string
		move func(*testing.T, string)
		want string
	}{
		{
			name: "head moved",
			move: func(t *testing.T, dir string) {
				if err := os.WriteFile(filepath.Join(dir, "later.txt"), []byte("later\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				runGit(t, dir, "add", "later.txt")
				runGit(t, dir, "commit", "-m", "later")
			},
			want: "HEAD moved",
		},
		{
			name: "tag moved",
			move: func(t *testing.T, dir string) {
				runGit(t, dir, "tag", "-f", "v-next", "v-base")
			},
			want: "tag moved",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir, session := tagDetailsTestRepository(t)
			detail, err := session.TagDetails(context.Background(), "v-next")
			if err != nil {
				t.Fatal(err)
			}
			test.move(t, dir)
			err = session.MergeTag(context.Background(), "v-next", detail.Commit.Hash, detail.HeadHash)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("MergeTag error = %v, want %q", err, test.want)
			}
		})
	}
}
