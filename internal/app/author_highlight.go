package app

import (
	"maps"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
)

// authorHighlightColors are the accents offered for an author: those of
// accentNames that are told apart at a glance.
var authorHighlightColors = []string{"Blue", "Teal", "Green", "Yellow", "Orange", "Red", "Pink", "Violet"}

// authorHighlightIcon is the dot of a color in the menu.
var authorHighlightIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="currentColor"><circle cx="8" cy="8" r="5"/></svg>`))

// authorHighlightKey names a person across commits and repositories: the email,
// or the name of an author without one.
func authorHighlightKey(commit repository.Commit) string {
	if email := strings.ToLower(strings.TrimSpace(commit.AuthorEmail)); email != "" {
		return email
	}
	return strings.ToLower(strings.TrimSpace(commit.AuthorName))
}

// authorHighlight is the color the user gave the commit's author.
func (a *app) authorHighlight(commit repository.Commit) (s.Color, bool) {
	if len(a.settings.AuthorHighlights) == 0 {
		return s.Color{}, false
	}
	color, ok := accentChoices[a.settings.AuthorHighlights[authorHighlightKey(commit)]]
	return color, ok
}

// setAuthorHighlight gives the author one of accentNames, "" for none. The map
// is made anew: every page's settings share the old one.
func (a *app) setAuthorHighlight(commit repository.Commit, name string) {
	key := authorHighlightKey(commit)
	if key == "" {
		return
	}
	chosen := maps.Clone(a.settings.AuthorHighlights)
	if chosen == nil {
		chosen = map[string]string{}
	}
	if name == "" {
		delete(chosen, key)
	} else {
		chosen[key] = name
	}
	a.settings.AuthorHighlights = chosen
	a.saveSettings()
}

// authorHighlightMenu offers the colors for the commit's author.
func (a *app) authorHighlightMenu(m *ui.Menu, commit repository.Commit) {
	key := authorHighlightKey(commit)
	if key == "" {
		return
	}
	m.Submenu(tr("Highlight author"), func(sub *ui.Menu) {
		current := a.settings.AuthorHighlights[key]
		for _, name := range authorHighlightColors {
			sub.Item(tr(name)).Icon(headerMenuIcon(authorHighlightIcon)).IconColor(accentChoices[name]).
				Radio(current == name).OnClick(handler(func() { a.setAuthorHighlight(commit, name) }))
		}
		sub.Separator()
		sub.Item(tr("No highlight")).Disabled(current == "").OnClick(handler(func() { a.setAuthorHighlight(commit, "") }))
	})
}

// commitAuthorText is the author's name in a commit row, on the color the user
// highlights that author with. The color is painted around the text, so a row
// keeps its height and its names stay lined up.
func (a *app) commitAuthorText(commit repository.Commit, selected func() bool, style ...s.Attr) ui.Element {
	type look struct {
		color        s.Color
		on, selected bool
	}
	now := live(func() look {
		color, on := a.authorHighlight(commit)
		return look{color, on, on && selected()}
	})
	name := ui.Text(commit.AuthorName).Style(style...).Style(s.SingleLine(true), restyled(func(t *ui.Theme) s.Attr {
		if _, on := a.authorHighlight(commit); on {
			return s.TextColor(t.Text)
		}
		return s.Attr{}
	}))
	name.Draw(safeDraw(func(p *ui.Painter, r ui.Rect) {
		l := ui.Untrack(now)
		if !l.on {
			return
		}
		t := p.Theme()
		r.X, r.W = r.X-4, r.W+8
		p.Fill(r, tintOnRow(t, l.color, 0.22, l.selected), 4)
		p.Border(r, l.color, 1, 4)
	}))
	ui.Watch(now, func(_, _ look) { name.Repaint() })
	return name
}
