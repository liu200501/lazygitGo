package app

import (
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The settings of the sky, under the choice of the effect.

var (
	skyHourNames    = [skyHours]string{"Before dawn", "Dawn", "Sunrise", "Morning", "Noon", "Afternoon", "Sunset", "Blue hour", "Night"}
	skyWeatherNames = [len(skyWeathers)]string{"Clear sky", "Fog", "Overcast", "Rain clouds", "Snowfall"}
)

const (
	skyHourLabel, skyHourHint       = "Time of day", "Follow the real time, or have the sky stay at one hour"
	skyPlaceLabel, skyPlaceHint     = "Sunrise and sunset of", "Worked out on this computer: your place is never sent anywhere"
	skyWeatherLabel, skyWeatherHint = "Weather", "Let it change by itself, or have it stay"
	skyLightLabel, skyLightHint     = "Light on your picture", "With a picture as the background, how much the hour and the weather change it"
)

// skyChoice is one of ids by its name, first being for none of them.
func (a *app) skyChoice(label, hint, first string, ids, names []string, get func() string, set func(tune *backdropTune, id string)) {
	settingRow(label, hint, func() {
		names := append([]string{first}, names...)
		recordedInput(selectField(bindFunc(func() string {
			return names[slices.Index(ids, get())+1]
		}, func(name string) {
			id := ""
			if at := slices.Index(names, name); at > 0 {
				id = ids[at-1]
			}
			a.tuneBackdrop(func(tune *backdropTune) { set(tune, id) })
		}), names)).Label(tr(label)).Style(s.Width(220))
	})
}

func (a *app) skySettings() {
	names := func(of []string) (names []string) {
		for _, name := range of {
			names = append(names, tr(name))
		}
		return names
	}
	ui.Show(live(func() bool { return a.settings.BackdropEffect == skyEffect }), func() {
		a.skyChoice(skyHourLabel, skyHourHint, tr("Follow the real time"), skyHourIDs[:], names(skyHourNames[:]),
			func() string { return a.backdropTune().Hour }, func(tune *backdropTune, id string) { tune.Hour = id })
		ui.Show(live(func() bool { return !slices.Contains(skyHourIDs[:], a.backdropTune().Hour) }), func() {
			var ids, places []string
			for _, place := range skyPlaces {
				ids, places = append(ids, place.id), append(places, place.name())
			}
			first := tr("By this computer’s time zone")
			if here := skyPlaceHere(); here.id != "" {
				first += " (" + here.name() + ")"
			}
			a.skyChoice(skyPlaceLabel, skyPlaceHint, first, ids, places,
				func() string { return a.backdropTune().Place }, func(tune *backdropTune, id string) { tune.Place = id })
			ui.Text(live(func() string {
				up, down, ok := sunTimes(skyPlaceFor(a.backdropTune().Place), skyNow())
				if !ok {
					return tr("The sun does not rise or set there today")
				}
				return trf("Today by your clock: sunrise %s, sunset %s", up.Local().Format("15:04"), down.Local().Format("15:04"))
			})).Style(s.Width(s.Fill), s.TextColor(s.Palette.TextMuted), smallText(1))
		})
		a.skyChoice(skyWeatherLabel, skyWeatherHint, tr("Changes by itself"), skyWeathers[:], names(skyWeatherNames[:]),
			func() string { return a.backdropTune().Weather }, func(tune *backdropTune, id string) { tune.Weather = id })
		ui.Show(live(a.homePictureShows), func() {
			settingRow(skyLightLabel, skyLightHint, func() {
				light := func() float64 { return float64(a.backdropTune().sky().light) }
				ui.Text(live(func() string { return fmt.Sprintf("%.0f%%", light()*100) })).Style(s.TextColor(s.Palette.TextMuted), s.Width(42))
				recordedInput(ui.Slider(bindFunc(light, func(v float64) {
					a.tuneBackdrop(func(tune *backdropTune) { tune.Light = &v })
				}), 0, 1)).Step(0.05).Label(tr(skyLightLabel)).Style(s.Width(180))
			})
		})
	})
}

const snowAmountLabel, snowAmountHint = "Snow amount", "From a few flakes up to a blizzard"

func init() {
	for _, option := range [][2]string{{skyHourLabel, skyHourHint}, {skyPlaceLabel, skyPlaceHint}, {skyWeatherLabel, skyWeatherHint}, {skyLightLabel, skyLightHint}, {snowAmountLabel, snowAmountHint}} {
		settingsSearchCatalog = append(settingsSearchCatalog, settingsSearchOption{settingsPageAppearance, option[0], option[1]})
		settingsSections[option[0]] = "Background effect"
	}
}
