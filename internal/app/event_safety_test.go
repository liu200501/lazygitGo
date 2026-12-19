package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A panic in a platform event callback must not escape into the event loop.
// The wrapper reports it to the current page's safe screen instead.
func TestEventHandlerPanicIsContained(t *testing.T) {
	a := newApp(fakeOpener{})
	a.state = stateEmpty
	previousSink := buttonSink
	buttonSink = a
	t.Cleanup(func() { buttonSink = previousSink })

	tt := ui.NewTester(func() {
		ui.PrimaryButton("Boom").OnClick(handler(func() { panic("event boom") }))
	}, 400, 200)
	t.Cleanup(tt.Close)
	tt.Frame()
	if err := tt.Click("Boom"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.crash == "" {
		t.Fatal("the event panic was not recorded")
	}
}

// A background fault before the page has a window cannot report through the
// UI. It must still stay inside its goroutine.
func TestRecoverBackgroundWithoutWindow(t *testing.T) {
	a := newApp(fakeOpener{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer a.recoverBackground()
		panic("no window")
	}()
	<-done
}

func TestUpdateSafelyContainsCallbackPanic(t *testing.T) {
	a := newApp(fakeOpener{})
	if changed := a.updateSafely(func() bool { panic("callback boom") }); changed {
		t.Fatal("a failed callback reported a change")
	}
	if a.crash == "" {
		t.Fatal("the callback panic was not recorded")
	}
}
