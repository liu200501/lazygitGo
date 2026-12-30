package workbench

import (
	"context"
	"os"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestWSLReadRepo(t *testing.T) {
	root := os.Getenv("TEST_WSL_REPO")
	if root == "" {
		t.Skip("set TEST_WSL_REPO to a WSL repository")
	}
	data, err := Git{}.ReadRepo(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok := repository.WSLLocation(data.ID); !ok || len(data.Worktrees) == 0 || len(data.Branches) == 0 {
		t.Fatalf("%+v", data)
	}
	for _, worktree := range data.Worktrees {
		if _, _, ok := repository.WSLLocation(worktree.Path); !ok || worktree.Missing {
			t.Fatalf("%+v", worktree)
		}
		if _, err := (Git{}).ReadStatus(context.Background(), worktree.Path); err != nil {
			t.Fatal(err)
		}
	}
}
