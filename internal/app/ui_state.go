package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// revision is the one signal every binding of the app reads. The app keeps its
// state in plain mutable structs; whatever changes what is shown bumps it, and
// the bindings run again. The first view makes it, so tests of the logic touch
// no signals. Signals belong to the UI thread.
var revision *ui.Signal[int]

// newUI forgets the views of an earlier window: the app has one at a time, and
// the signals and registrations below are its own. Each window's root view
// calls it first.
func newUI() {
	revision, windowKeyRevision, windowKeyTables = nil, nil, nil
	resourceUsage = ui.NewSignal[*resourceSnapshot](nil)
	keyStops, keyGroups, buttonSink = nil, nil, nil
	clear(toastExtras)
}

// uiState is embedded in app and shell. rev is nil until a view attaches.
type uiState struct{ rev *ui.Signal[int] }

// attachUI joins the state to the views. Views call it before they bind
// anything of the state's; the shared widgets work without it.
func (u *uiState) attachUI() {
	u.rev = uiRevision()
}

func uiRevision() *ui.Signal[int] {
	if revision == nil {
		revision = ui.NewSignal(0)
	}
	return revision
}

// trackUI makes the binding, memo or effect calling it run again after a
// change. Call it in views only.
func trackUI() { uiRevision().Get() }

// redraw shows what the app's state now says, if any view exists. The shared
// widgets call it after their handlers.
func redraw() {
	if revision != nil {
		revision.Set(revision.Peek() + 1)
	}
}

// track is trackUI for a binding of the state's own.
func (u *uiState) track() { trackUI() }

// changed shows what the state now says. It does nothing until a view attaches.
func (u *uiState) changed() {
	if u != nil && u.rev != nil {
		redraw()
	}
}

// on makes an event handler of fn that shows what it changed.
func (u *uiState) on(fn func()) func() {
	return safeEvent0(func() {
		writeBindings()
		fn()
		u.changed()
	})
}

// handler is on for code without the state: run, then redraw. nil stays nil.
func handler(run func()) func() {
	if run == nil {
		return nil
	}
	return safeEvent0(func() {
		writeBindings()
		run()
		redraw()
	})
}

// Event wrappers are the last boundary before the platform's event loop.
// Without one, a panic in a click, key, drop or lifecycle callback would
// terminate the process instead of reaching the page's safe screen.
func safeEvent0(fn func()) func() {
	if fn == nil {
		return nil
	}
	return func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				reportUIEventPanic(recovered)
				safeRedraw()
			}
		}()
		fn()
	}
}

func safeEvent[A any](fn func(A)) func(A) {
	if fn == nil {
		return nil
	}
	return func(value A) {
		defer func() {
			if recovered := recover(); recovered != nil {
				reportUIEventPanic(recovered)
				safeRedraw()
			}
		}()
		fn(value)
	}
}

func safeEventBool[A any](fn func(A) bool) func(A) bool {
	if fn == nil {
		return nil
	}
	return func(value A) (result bool) {
		defer func() {
			if recovered := recover(); recovered != nil {
				reportUIEventPanic(recovered)
				safeRedraw()
			}
		}()
		return fn(value)
	}
}

func safeEvent2[A, B any](fn func(A, B)) func(A, B) {
	if fn == nil {
		return nil
	}
	return func(a A, b B) {
		defer func() {
			if recovered := recover(); recovered != nil {
				reportUIEventPanic(recovered)
				safeRedraw()
			}
		}()
		fn(a, b)
	}
}

func reportUIEventPanic(recovered any) {
	defer func() { _ = recover() }()
	reportBackgroundPanic(recovered)
	if buttonSink != nil {
		buttonSink.recoverView(recovered)
	}
}

func safeRedraw() {
	defer func() {
		if recovered := recover(); recovered != nil {
			reportBackgroundPanic(recovered)
		}
	}()
	redraw()
}

// live is fn as a property binding over plain state: it runs again after every
// change. The shared widgets wrap their func parameters in it, so callers pass
// plain closures.
//
//	ui.Text(live(func() string { return a.title }))
func live[T any](fn func() T) func() T {
	return func() T {
		trackUI()
		return fn()
	}
}

// liveBool is live for an optional condition: nil is always false.
func liveBool(fn func() bool) func() bool {
	return func() bool {
		trackUI()
		return fn != nil && fn()
	}
}

// themed is a style that follows the window's theme, for what the palette's
// tokens cannot say: sizes, radii and blended colours.
func themed(attr func(theme *ui.Theme) style.Attr) style.Attr {
	// The window is taken as the view is made: a binding may run again where
	// none is current.
	window := ui.Current()
	return style.Dynamic(func() style.Attr { return attr(window.Theme()) })
}

// restyled is themed for a style that also follows the app's state.
func restyled(attr func(theme *ui.Theme) style.Attr) style.Attr {
	window := ui.Current()
	return style.Dynamic(func() style.Attr {
		trackUI()
		return attr(window.Theme())
	})
}

// bind is a signal over a plain field, for the widgets that take one. It
// follows the field after a change, and writes the user's edits back and
// redraws. Call it in a view, not in a binding or a handler.
func bind[T comparable](p *T) *ui.Signal[T] {
	var tick func()
	if size, ok := any(p).(*float32); ok {
		if signal := slideTicks[size]; signal != nil {
			tick = func() { signal.Get() }
		}
	}
	return bindFuncTicking(func() T { return *p }, func(v T) { *p = v }, tick)
}

// slideTicks are the signals that tell a pane's split that its size, kept in
// the float32 they name, moves frame by frame in a slide. They let the split
// follow without the whole window being shown again each frame.
var slideTicks = map[*float32]*ui.Signal[int]{}

// bindFunc is bind over a getter and a setter, as for a field of a value that
// is replaced, or one whose change has work of its own. set runs for the
// user's edits alone.
func bindFunc[T comparable](get func() T, set func(T)) *ui.Signal[T] {
	return bindFuncTicking(get, set, nil)
}

// bindFuncTicking is bindFunc that also follows tick, a read of a signal the
// app changes on its own, where the field moves without the window changing.
func bindFuncTicking[T comparable](get func() T, set func(T), tick func()) *ui.Signal[T] {
	signal := ui.NewSignal(ui.Untrack(get))
	// seen is what the field and the signal last agreed on, which tells the
	// user's edits from the app's own writes.
	seen := signal.Peek()
	push := func() bool {
		v := signal.Peek()
		if v == seen {
			return false
		}
		seen = v
		if get() == v {
			return false
		}
		set(v)
		return true
	}
	ui.Watch(func() T {
		trackUI()
		if tick != nil {
			tick()
		}
		return get()
	}, func(v, _ T) {
		seen = v
		signal.Set(v)
	})
	ui.Watch(signal.Get, func(T, T) {
		if push() {
			redraw()
		}
	})
	bindingCount++
	id := bindingCount
	pendingBindings[id] = push
	ui.OnCleanup(safeEvent0(func() { delete(pendingBindings, id) }))
	return signal
}

// The watches of a signal run after the input's handlers, so a handler first
// writes what the user typed into the fields it is about to read.
var (
	pendingBindings = map[int]func() bool{}
	bindingCount    int
)

func writeBindings() {
	for _, push := range pendingBindings {
		push()
	}
}

// lazyScroll is the scroll state kept in a field, made on its first use. Call
// it where the view is made: it makes signals.
func lazyScroll(p **ui.ScrollState) *ui.ScrollState {
	if *p == nil {
		*p = ui.NewScrollState()
	}
	return *p
}

// scrollToTop scrolls a state a view may not have made yet.
func scrollToTop(s *ui.ScrollState) {
	if s != nil {
		s.ScrollTo(0, 0)
	}
}

// uiServices are the window's clipboard and browser, kept for keyboard actions
// and menus that run after the view that made them. The zero value does
// nothing, as in tests of the logic.
type uiServices struct{ context *ui.Context }

// currentServices are the services of the window whose view or handler is
// running.
func currentServices() uiServices { return uiServices{ui.Current()} }

func (s uiServices) WriteClipboard(text string) {
	if s.context != nil {
		s.context.WriteClipboard(text)
	}
}

// Post runs fn on the UI thread, from any goroutine.
func (s uiServices) Post(fn func()) {
	if s.context != nil && fn != nil {
		s.context.Post(safeEvent0(fn))
	}
}

// Redraw asks the UI thread to show new state, from any goroutine.
func (s uiServices) Redraw() { s.Post(redraw) }

func (s uiServices) OpenURL(url string) {
	if s.context != nil {
		s.context.OpenURL(url)
	}
}
