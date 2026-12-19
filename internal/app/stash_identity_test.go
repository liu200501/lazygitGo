package app

import (
	"context"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type movedStashes map[string]int

func (m movedStashes) LocateStash(_ context.Context, hash string) (int, error) { return m[hash], nil }

func TestStashActionsUseTheNumberTheStashHasNow(t *testing.T) {
	index, err := stashIndexNow(context.Background(), movedStashes{"abc": 1}, repository.Stash{Index: 0, Hash: "abc"})
	if err != nil || index != 1 {
		t.Fatalf("index = %d, %v; want 1", index, err)
	}
}
