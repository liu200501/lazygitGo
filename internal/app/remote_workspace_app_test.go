package app

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

func TestRemoteCodeSaveAwaitsPendingNewerBuffer(t *testing.T) {
	h := menuTestApp(t)
	h.app.location = workspace.Location{Kind: workspace.SSH, ProfileID: "test", Root: "/srv/repo"}
	h.app.snapshot.Root = "/srv/repo"
	client := newRemoteTestClient()
	filename := "/srv/repo/note.txt"
	client.infos[filename] = remoteTestRegular(filename, "original", 1)
	client.contents[filename] = []byte("original")
	firstStarted := make(chan struct{})
	releaseFirst := make(chan struct{})
	var once sync.Once
	client.writeFile = func(_ string, data []byte, _ os.FileMode) error {
		if len(client.atomicWrites) == 0 {
			once.Do(func() { close(firstStarted) })
			<-releaseFirst
		}
		if strings.Contains(string(data), "second-edit") {
			return fmt.Errorf("the second request must wait for the first")
		}
		return nil
	}
	state := &editor.State{Buffer: editor.NewBuffer("original")}
	state.Insert("first-edit\n")
	document := &codeDocument{
		path: "note.txt", state: state,
		remoteStamp: stampRemoteFile(client.infos[filename]), remoteStampKnown: true,
	}
	h.app.code.documents = map[string]*codeDocument{"note.txt": document}
	closed, closeResult := false, false
	h.app.saveRemoteCodeDocumentWithClient(client, document, func(ok bool) {
		closeResult = ok
		closed = true
	})
	// The write starting posts no update, so wait for it directly.
	select {
	case <-firstStarted:
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for the first remote save")
	}
	state.Insert("second-edit\n")
	h.app.saveRemoteCodeDocumentWithClient(client, document, nil)
	// The second request deliberately fails if it is written. Replace its
	// blocker before releasing request one; success then proves ordering.
	client.writeFile = nil
	if closed {
		t.Fatal("Save-and-Close completed while the first request was blocked")
	}
	close(releaseFirst)
	h.waitFor(t, "both remote saves", func() bool { return closed })
	if !closeResult || state.Buffer.Modified() || document.saveError != "" {
		t.Fatalf("save completion ok=%v modified=%v error=%q", closeResult, state.Buffer.Modified(), document.saveError)
	}
	client.mu.Lock()
	defer client.mu.Unlock()
	if len(client.atomicWrites) != 2 || !strings.Contains(string(client.atomicWrites[0]), "first-edit") ||
		strings.Contains(string(client.atomicWrites[0]), "second-edit") || !strings.Contains(string(client.atomicWrites[1]), "second-edit") {
		t.Fatalf("captured remote writes = %q", client.atomicWrites)
	}
}
