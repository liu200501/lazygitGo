package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	notices "github.com/FleetingEcho/lazygitGo"
)

// licenseNotice is the work of one owner in the app, as the notices tell of it.
type licenseNotice struct{ name, license, text string }

// licenseNotices splits the notices at their headings. The first part returned
// is what they say of all of them.
func licenseNotices() (about string, works []licenseNotice) {
	parts := strings.Split(strings.ReplaceAll(notices.ThirdParty, "\r\n", "\n"), "\n## ")
	_, about, _ = strings.Cut(parts[0], "\n")
	for _, part := range parts[1:] {
		name, text, _ := strings.Cut(part, "\n")
		_, license, _ := strings.Cut(text, "\n- License: ")
		license, _, _ = strings.Cut(license, ",")
		works = append(works, licenseNotice{name, license, strings.TrimSpace(text)})
	}
	return strings.Join(strings.Fields(about), " "), works
}

func (a *app) openLicenses() {
	a.settingsUI.licensesOpen, a.settingsUI.licensesShown = true, nil
}

func (a *app) closeLicenses() { a.settingsUI.licensesOpen = false }

// licensesModal lists the work of others in the app, over Settings. The license
// of each unfolds under its name, since few come to read them all. They are not
// translated: the text of a license is what holds.
func (a *app) licensesModal() {
	a.settingsFormModal(func() bool { return a.settingsUI.licensesOpen }, func() string { return "Open source licenses" }, a.closeLicenses, func() {
		about, works := licenseNotices()
		ui.Text(about).Style(s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
		ui.Column().Style(s.Width(s.Fill), s.Gap(2), s.NoShrink(true)).Children(func() {
			for _, work := range works {
				a.licenseRow(work)
			}
		})
	})
}

func (a *app) licenseRow(work licenseNotice) {
	open := liveBool(func() bool { return a.settingsUI.licensesShown[work.name] })
	row := navButtonBase().Label(work.name).Expanded(open).OnClick(handler(func() {
		if a.settingsUI.licensesShown == nil {
			a.settingsUI.licensesShown = make(map[string]bool)
		}
		a.settingsUI.licensesShown[work.name] = !a.settingsUI.licensesShown[work.name]
	}))
	row.Style(s.Width(s.Fill), s.Height(34), s.NoShrink(true), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start),
		s.Gap(8), s.Padding(0, 10), cornerRadius(8), s.Hover(s.Background(s.Palette.SurfaceHover)))
	row.Children(func() {
		ui.DynamicOn(open, func(on bool) {
			icon := chevronRightIcon
			if on {
				icon = chevronDownIcon
			}
			ui.Icon(icon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
		})
		ui.Text(work.name).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.Grow(1))
		ui.Text(work.license).Style(smallText(1), s.SingleLine(true), s.TextColor(s.Palette.TextMuted))
	})
	ui.Show(open, func() {
		ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(4, 0, 14)).Children(func() {
			a.readMarkdownSized(work.text, issueRules{}, hostedReading{},
				ui.Untrack(ui.Current().Theme).FontSize, commitTextLineHeight)
		})
	})
}
