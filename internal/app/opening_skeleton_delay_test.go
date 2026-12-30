package app

import (
	"testing"
	"time"
)

func TestOpeningSkeletonRemaining(t *testing.T) {
	if got := openingSkeletonRemaining(time.Time{}); got != 0 {
		t.Fatalf("zero start waited %v", got)
	}
	// Still inside the delay: the placeholders never appeared, so no wait.
	if got := openingSkeletonRemaining(time.Now().Add(-50 * time.Millisecond)); got != 0 {
		t.Fatalf("fast open waited %v", got)
	}
	// Just past the delay: they hold for openingSkeletonHold from first showing.
	got := openingSkeletonRemaining(time.Now().Add(-openingSkeletonDelay - 10*time.Millisecond))
	if got < openingSkeletonHold-60*time.Millisecond || got > openingSkeletonHold {
		t.Fatalf("remaining = %v", got)
	}
	if got := openingSkeletonRemaining(time.Now().Add(-time.Second)); got != 0 {
		t.Fatalf("slow open waited %v", got)
	}
}
