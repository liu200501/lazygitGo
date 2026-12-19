package app

import (
	"testing"
)

func TestStaleWorkingTreeDiffDoesNotRepaint(t *testing.T) {
	h := menuTestApp(t)
	session := &controlledChangePublicationSession{diffStarted: make(chan struct{}), diffRelease: make(chan struct{})}
	h.app.session = session
	acknowledged := acknowledgeAsyncPublications(h.app)
	h.app.beginDiff()
	<-session.diffStarted
	h.app.diffGeneration++
	close(session.diffRelease)
	if <-acknowledged {
		t.Fatal("a stale working-tree diff requested a repaint")
	}
}
