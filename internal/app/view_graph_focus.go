package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// graphMaximize remembers what giving the Graph the whole window folded away,
// so the same panes come back when it is restored.
type graphMaximize struct {
	on     bool
	nav    bool // the sidebar was already collapsed
	detail bool // the commit details were already collapsed
}

// toggleMaximizeGraph gives the graph the whole content area by folding away
// the sidebar and the commit details, and puts them back.
func (a *app) toggleMaximizeGraph() {
	a.commitList.keepPlace()
	if a.graphMax.on {
		a.restoreMaximizedGraph()
		return
	}
	a.restoreMaximizedPane()
	a.graphMax = graphMaximize{on: true, nav: a.navPaneCollapsed, detail: a.graphDetailCollapsed}
	a.navPaneCollapsed, a.graphDetailCollapsed = true, true
	a.workspacePaneCollapsed[sectionGraph] = false
}

func (a *app) restoreMaximizedGraph() {
	if !a.graphMax.on {
		return
	}
	a.commitList.keepPlace()
	a.navPaneCollapsed, a.graphDetailCollapsed = a.graphMax.nav, a.graphMax.detail
	a.graphMax = graphMaximize{}
	// The list was all there was to see: it does not come back shut.
	a.workspacePaneCollapsed[sectionGraph] = false
}

// maximizeGraphButton folds the sidebar and the commit details at once.
func (a *app) maximizeGraphButton() {
	on := func() bool { return a.graphMax.on }
	button := paneToggle(navButtonBase()).Label(live(func() string {
		if on() {
			return tr("Restore panel")
		}
		return tr("Maximize graph")
	})).Tooltip(live(func() string {
		if on() {
			return tr("Show the side panes again")
		}
		return tr("Give the graph the whole window")
	}))
	button.OnClick(handler(a.toggleMaximizeGraph))
	button.Children(func() {
		ui.Icon(live(func() *ui.SVG {
			if on() {
				return exitFullscreenIcon
			}
			return fullscreenIcon
		})).Style(s.FontSize(15), s.TextColor(s.Palette.TextMuted))
	})
}
