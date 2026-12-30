package app

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// uploadAsks counts how often a session is asked what its server takes, which
// runs Git for a real one, and answers once let to.
type uploadAsks struct {
	asked  atomic.Int32
	answer chan struct{}
}

func (u *uploadAsks) HostingUploads(ctx context.Context) repository.UploadKinds {
	u.asked.Add(1)
	select {
	case <-u.answer:
		return repository.UploadsFiles
	case <-ctx.Done():
		return repository.UploadsNothing
	}
}

func (*uploadAsks) HostingAccepts(context.Context, string, int64) error { return nil }
func (*uploadAsks) HostingAttaches(context.Context) bool                { return false }
func (*uploadAsks) HostingUpload(context.Context, string, []byte) (repository.HostedFile, error) {
	return repository.HostedFile{}, nil
}

type askedIssues struct {
	*issueSession
	*uploadAsks
}

type askedRequests struct {
	*changeRequestListSession
	*uploadAsks
}

// Dragging the divider beside the list redraws the page for each step. The
// comment box on it must not run Git each time, nor wait for it.
func TestDraggingAListDividerNeverWaitsForGit(t *testing.T) {
	for _, page := range []struct {
		name string
		open func(*testing.T, *uploadAsks) (*harness, *float32)
	}{
		{"issues", func(t *testing.T, asks *uploadAsks) (*harness, *float32) {
			h, session := openIssuesHarness(t)
			h.app.session = askedIssues{session, asks}
			return h, &h.app.issues.listWidth
		}},
		{"pull requests", func(t *testing.T, asks *uploadAsks) (*harness, *float32) {
			h, session := actionTestApp(t)
			h.app.session = askedRequests{session, asks}
			cr := &h.app.changeRequests
			cr.detail, cr.detailLoading = &forge.Detail{HeadSHA: "abc", Description: "What it does."}, false
			return h, &cr.listWidth
		}},
	} {
		t.Run(page.name, func(t *testing.T) {
			asks := &uploadAsks{answer: make(chan struct{})}
			h, width := page.open(t, asks)
			h.refresh()
			h.waitFor(t, "the server to be asked", func() bool { return asks.asked.Load() > 0 })
			var grip ui.Rect
			for _, item := range h.tester.AccessAll() {
				if item.Name == "Drag to resize" && item.Bounds.H > item.Bounds.W && item.Bounds.X > grip.X {
					grip = item.Bounds
				}
			}
			before, asked := *width, asks.asked.Load()
			at := ui.Point{X: grip.X + grip.W/2, Y: grip.Y + grip.H/2}
			// The answer is still out: waiting for it here would hang.
			h.tester.Press(at, 0)
			for range 30 {
				at.X -= 2
				h.tester.MoveTo(at)
				h.tester.Frame()
			}
			h.tester.Release(at)
			if *width != before-60 {
				t.Fatalf("the list went from %v to %v wide", before, *width)
			}
			if now := asks.asked.Load(); now != asked {
				t.Errorf("30 steps of the drag asked the server's kinds %d times", now-asked)
			}
			close(asks.answer)
			h.waitFor(t, "the answer", func() bool { return h.app.uploads() == repository.UploadsFiles })

			// Another reading of the repository, or other access, asks again.
			h.app.hostingAccessRevision++
			h.refresh()
			h.waitFor(t, "a new answer", func() bool { return asks.asked.Load() == asked+1 })
			if h.app.uploads() != repository.UploadsFiles {
				t.Error("the known answer went away while a new one is read")
			}
		})
	}
}
