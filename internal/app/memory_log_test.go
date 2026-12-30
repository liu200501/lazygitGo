package app

import (
	"context"
	"testing"
	"time"

	"github.com/FleetingEcho/flit"
)

func TestOnlyOneCodeSearchIndexBuildsAtATime(t *testing.T) {
	release, ok := flit.AcquireBuildSlot(context.Background())
	if !ok {
		t.Fatal("the free slot was refused")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, ok := flit.AcquireBuildSlot(ctx); ok {
		t.Fatal("a second build started beside the first")
	}
	release()
	again, ok := flit.AcquireBuildSlot(context.Background())
	if !ok {
		t.Fatal("the released slot was refused")
	}
	again()
}
