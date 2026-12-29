package app

import (
	"math"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The parts of a tab in the card's bar, which its width is told from.
const (
	cardTabGap      float32 = 4
	cardTabPadding  float32 = 9
	cardTabInnerGap float32 = 6
	cardTabDotW     float32 = 7
	// cardTabsBeforeName is how many tabs come before the chosen one's name: a
	// bar without room for as many says it with the icon alone.
	cardTabsBeforeName = 3
)

// cardTabFit is what the card's bar has room for: the tabs in it, those of them
// with their names, and the ones behind the More button.
type cardTabFit struct{ shown, named, more []int }

// fitCardTabs is what fits in a bar room wide.
func (a *app) fitCardTabs(room float32) cardTabFit {
	tabs := a.cardTabsShown()
	if room <= 0 { // not measured yet
		return cardTabFit{shown: tabs}
	}
	return fitTabs(room, tabs, cardTabOf(a.workspaceTab), a.cardTabWidth)
}

// fitTabs fits tabs in a bar room wide. They go behind the More button one at a
// time from the last, but for the chosen one. With room to spare, the first tabs
// have their names, after the chosen one.
func fitTabs(room float32, tabs []int, chosen int, width func(tab int) (icon, name float32)) cardTabFit {
	fit := cardTabFit{shown: slices.Clone(tabs)}
	used := -cardTabGap
	for _, tab := range tabs {
		icon, _ := width(tab)
		used += icon + cardTabGap
	}
	drop := func(most float32, least int) {
		for used > most && len(fit.shown) > least {
			at := len(fit.shown) - 1
			if fit.shown[at] == chosen {
				at--
			}
			if at < 0 {
				return
			}
			if len(fit.more) == 0 {
				used += iconButtonWidth + cardTabGap
			}
			icon, _ := width(fit.shown[at])
			used -= icon + cardTabGap
			fit.more = slices.Insert(fit.more, 0, fit.shown[at])
			fit.shown = slices.Delete(fit.shown, at, at+1)
		}
	}
	drop(room, 1)
	name := func(tab int) bool {
		_, long := width(tab)
		if used+long > room {
			return false
		}
		used += long
		fit.named = append(fit.named, tab)
		return true
	}
	if slices.Contains(fit.shown, chosen) && !name(chosen) {
		_, long := width(chosen)
		before := cardTabFit{shown: slices.Clone(fit.shown), more: slices.Clone(fit.more)}
		was := used
		if drop(room-long, min(cardTabsBeforeName, len(fit.shown))); !name(chosen) {
			fit, used = before, was
		}
	}
	for _, tab := range fit.shown {
		if tab != chosen && !name(tab) {
			break
		}
	}
	return fit
}

// cardTabWidth is how wide a tab is with its icon alone, and what its name adds.
func (a *app) cardTabWidth(section int) (icon, name float32) {
	icon = 2*cardTabPadding + terminalsCardIconSize
	switch section {
	case sectionChanges:
		if count := a.sectionCount(sectionChanges); count > 0 {
			icon += cardTabInnerGap + textWidth(strconvCount(count), -1)
		}
	case sectionCode:
		if a.codeUnsaved() {
			icon += cardTabInnerGap + cardTabDotW
		}
	}
	return icon, cardTabInnerGap + textWidth(tr(a.sectionLabel(section)), 0)
}

// textWidth is how wide a line of text is in the window's font, larger by delta.
// It is a whole number, as what is laid out has.
func textWidth(text string, delta float32) float32 {
	theme := ui.Current().Theme()
	look := []s.Attr{s.FontSize(theme.FontSize + delta)}
	if theme.Font != "" {
		look = append(look, s.Font(theme.Font))
	}
	return float32(math.Ceil(float64(ui.ShapeText(text, s.Of(look...), 0).Width)))
}

// cardMoreTabs is the button for the tabs the bar has no room for. The one chosen
// from its menu is in the bar from then on, as long as it shows.
func (a *app) cardMoreTabs(c *terminalsCard, tabs func() []int) {
	button := quietButton(5).Style(s.NoShrink(true)).Label(tr("More tabs")).Tooltip(tr("More tabs"))
	button.PopoverMenuButton(safeEvent(func(m *ui.Menu) {
		for _, section := range tabs() {
			item := m.Item(tr(a.sectionLabel(section)))
			item.Icon(headerMenuIcon(sectionIcons[section]))
			item.OnClick(handler(func() { c.show(section) }))
		}
	}))
	button.Children(func() {
		ui.Icon(moreIcon).Style(s.FontSize(terminalsCardIconSize), s.TextColor(s.Palette.Text))
	})
}
