package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
)

// Another system is asked in the background, not all the time, and what it said
// stands for a while after it stops answering.
func TestAwayPlacesDoNotWait(t *testing.T) {
	answer := make(chan error)
	asked := make(chan struct{}, 10)
	shells := []awayShell{{shell: -1, place: "host", mark: "one", run: func(context.Context, string) (string, error) {
		asked <- struct{}{}
		return "", <-answer
	}}, {shell: -2, place: "other"}}
	var places awayPlaces
	idle := func() {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
			places.mu.Lock()
			busy := places.places["host"].busy
			places.mu.Unlock()
			if !busy {
				return
			}
			if time.Now().After(end) {
				t.Fatal("still asking")
			}
		}
	}
	now := time.Now()
	if found := places.find(shells, nil, nil, now); len(found) != 0 || len(places.places) != 1 {
		t.Fatalf("found %v at %v", found, places.places)
	}
	<-asked
	places.find(shells, nil, nil, now.Add(time.Minute))
	if len(asked) != 0 {
		t.Fatal("asked while an answer is awaited")
	}
	answer <- nil
	idle()
	place := places.places["host"]
	place.found = map[string]agents.Running{"one": {Kind: agents.Kind{ID: "claude"}, Away: true}}
	if found := places.find(shells, nil, nil, now.Add(awayReadEvery/2)); found[-1].ID != "claude" || len(asked) != 0 {
		t.Fatalf("found %v, asked %d", found, len(asked))
	}
	places.find(shells, nil, nil, now.Add(awayReadEvery))
	<-asked
	answer <- errors.New("lost")
	idle()
	if found := places.find(shells, nil, nil, now.Add(2*awayReadEvery)); found[-1].ID != "claude" || len(asked) != 0 {
		t.Fatalf("after one failure: %v, asked %d", found, len(asked))
	}
	if found := places.find(shells[1:], nil, nil, now); len(found) != 0 || len(places.places) != 0 {
		t.Fatalf("a system without terminals is kept: %v", places.places)
	}
}
