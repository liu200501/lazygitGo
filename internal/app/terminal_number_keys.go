package app

import (
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The digits go to a tab, and on the Terminals page to a workspace, by its place.
// The keys are those of herdr's app. A key that the user gave to something else
// stays with that.

// terminalNumberMods are what is held with the digit, for tabs and for workspaces.
func terminalNumberMods() (tabs, workspaces ui.Modifiers) {
	if ui.Cmd != ui.Ctrl {
		return ui.Cmd, ui.Ctrl
	}
	return ui.Ctrl, ui.Alt
}

// terminalNumberKeys are they for a list of keys.
func terminalNumberKeys() []struct{ keys, label string } {
	tabs, workspaces := terminalNumberMods()
	name := func(mods ui.Modifiers) string { return boundKeyLabel(boundKey{mods, ui.Key1}) + " … 9" }
	return []struct{ keys, label string }{
		{name(tabs), "Go to a terminal tab by its number"},
		{name(workspaces), "Go to a workspace by its number"},
	}
}

// bindNumbers has the first digits do run, by the place from 0. A lone thing
// leaves the keys to the program in the terminal.
func (a *app) bindNumbers(bind keyBinder, id, label string, mods ui.Modifiers, count int, run func(at int)) {
	if count < 2 {
		return
	}
	taken := a.keyResolution().byID
	for at := range min(count, 9) {
		key := boundKey{mods, ui.Key1 + ui.Key(at)}
		owned := false
		for _, keys := range taken {
			owned = owned || slices.Contains(keys, key)
		}
		if !owned {
			bind(key.mods, key.key, shortcut(fmt.Sprintf("%s%d", id, at+1), boundKeyLabel(key), tr(label)), func() { run(at) })
		}
	}
}

func (a *app) terminalTabNumbers(bind keyBinder) {
	mods, _ := terminalNumberMods()
	groups := a.terminalGroups()
	a.bindNumbers(bind, "terminal/tab-", "Go to a terminal tab by its number", mods, len(groups), func(at int) {
		if groups := a.terminalGroups(); at < len(groups) {
			a.selectTerminalGroup(groups[at])
			a.showTerminalSession(a.activeTerminal().id)
		}
	})
}

func (a *app) workspaceNumbers(bind keyBinder, st *terminalsState, keys []string) {
	_, mods := terminalNumberMods()
	a.bindNumbers(bind, "terminal/workspace-number-", "Go to a workspace by its number", mods, len(keys), func(at int) {
		if keys := st.entryKeys(); at < len(keys) {
			st.showEntry(keys[at])
		}
	})
}

// ---- Fading --------------------------------------------------------------

// terminalVeilStrength is how much of the terminals' background lies over one
// without the keyboard. What it says stays easy to read.
const terminalVeilStrength = 0.4

// terminalVeil lies over the shells of a split but the one in front, as the
// veil of herdr's layouts does.
func (a *app) terminalVeil(id uint64) {
	ui.Show(liveBool(func() bool { return a.terminalVeiled(id) }), func() {
		ui.Box().PassThrough(true).Label(tr("Fade the splits you are not in")).Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
			s.ZIndex(1), restyled(func(t *ui.Theme) s.Attr { return s.Background(a.terminalPageColor(t).Alpha(terminalVeilStrength)) }))
	})
}

func (a *app) terminalVeiled(id uint64) bool {
	_, session := a.terminalSessionByID(id)
	return a.settings.TerminalFadeSplits && session != nil && id != a.term.peeked && a.terminalGroupSize(session.groupID) > 1 && !a.terminalFramed(id)
}
