package app

import (
	"path/filepath"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// agentSoundSetting chooses the sound for one kind of news. Choosing one plays it.
func (a *app) agentSoundSetting(label string, news agentNews) {
	chosen := func() soundChoice { return a.settings.agentSound(news) }
	settingRow(label, "Your own sound is a WAV, MP3 or OGG file of up to 10 seconds and 5 MB. The bell is played if it cannot be.", func() {
		for _, choice := range agentSoundChoices {
			settingsOptionButton(tr(choice.label), func() bool { return chosen().name == choice.name }).
				Label(tr(label) + ": " + tr(choice.label)).
				OnClick(handler(func() {
					name, file := a.settings.agentSoundFields(news)
					if choice.name == soundOwn && *file == "" {
						a.chooseSoundFile(news)
						return
					}
					*name = choice.name
					a.settingsChanged()
					a.tryAgentSound(news)
				}))
		}
		navButton(tr("Play")).Style(s.Height(settingsControlHeight)).Label(tr("Play") + ": " + tr(label)).OnClick(handler(func() { a.tryAgentSound(news) }))
	})
	// The file that is played, and the way to another.
	ui.DynamicOn(live(func() soundChoice { return chosen() }), func(sound soundChoice) {
		if sound.name != soundOwn {
			return
		}
		settingRow("", "", func() {
			ui.Icon(fileIcon).Style(s.FontSize(13), s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
			ui.Text(filepath.Base(sound.file)).Tooltip(sound.file).Style(s.SingleLine(true), s.MinWidth(0), s.Shrink(1), s.MaxWidth(280))
			navButton(tr("Choose another file")).Label(tr(label) + ": " + tr("Choose another file")).Style(s.Height(settingsControlHeight)).
				OnClick(handler(func() { a.chooseSoundFile(news) }))
		})
	})
}
