package app

import (
	"context"
	"log"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// A pinned agent is at the top of the agents, whatever it does, until it ends.
// The process that keeps its terminal remembers it, for the next window too; a
// terminal of this window's own is remembered here.

func pinKey(entry agentEntry) string {
	if entry.ref.ID != "" {
		return entry.ref.ID
	}
	return entry.key
}

func (st *terminalsState) pinned(entry agentEntry) bool {
	if entry.run.PID == 0 {
		return false
	}
	if pid, set := st.pins[pinKey(entry)]; set {
		return pid == entry.run.PID
	}
	info, ok := st.infoOf(entry.ref)
	return ok && info.PinnedPID == entry.run.PID
}

func (st *terminalsState) pinnedKey(key string) bool {
	entry, ok := st.agentEntry(key)
	return ok && st.pinned(entry)
}

func (st *terminalsState) togglePin(key string) {
	entry, ok := st.agentEntry(key)
	if !ok {
		return
	}
	pid := entry.run.PID
	if st.pinned(entry) {
		pid = 0
	}
	if st.pins == nil {
		st.pins = map[string]int{}
	}
	st.pins[pinKey(entry)] = pid
	a := st.shell.activeApp()
	if entry.ref.ID == "" || a == nil {
		return
	}
	store := a.terminalStore()
	go func() {
		defer safego.Recover()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := store.Pin(ctx, entry.ref, pid); err != nil {
			log.Printf("pin an agent: %v", err) // it holds for this window
		}
	}()
}

func pinLabel(pinned bool) string {
	if pinned {
		return "Unpin"
	}
	return "Pin to the top"
}

func (st *terminalsState) pinMenu(m *ui.Menu, key string) {
	toolbarMenuItem(m, pinLabel(st.pinnedKey(key)), pinIcon, func() { st.togglePin(key) })
}

// pinButton is on the row under the pointer.
func (st *terminalsState) pinButton(key string) {
	ui.DynamicOn(live(func() bool { return st.pinnedKey(key) }), func(pinned bool) {
		label, color := tr(pinLabel(pinned)), s.Palette.TextMuted
		if pinned {
			color = s.Palette.Accent
		}
		button := navButtonBase().Style(s.Padding(2, 3), s.NoShrink(true), cornerRadius(4), s.Hover(s.Background(s.Palette.SurfaceHover))).
			Label(label).Tooltip(label).OnClick(handler(func() { st.togglePin(key) }))
		button.Children(func() { ui.Icon(pinIcon).Style(s.FontSize(12), s.TextColor(color)) })
	})
}
