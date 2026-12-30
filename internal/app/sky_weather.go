package app

import (
	"math"
	"slices"
	"time"
)

// The weather goes from one kind to the next by way of a gray sky, so that it never
// leaps: before it rains or snows the sky turns gray, and it stops before the sky
// clears up. Whether rain or snow falls follows from how cold it usually is at the
// place on that day. Nothing asks a server for the real weather.

const (
	weatherClear = iota
	weatherFog
	weatherOvercast
	weatherRain
	weatherSnow
	weatherKinds
)

// skyWeathers are the ids of the kinds a user can have stay, in that order.
var skyWeathers = [weatherKinds]string{"clear", "fog", "overcast", "rain", "snow"}

// weatherLasts is how long each kind that comes by itself lasts, with the change to
// the next.
const weatherLasts = 40 * time.Minute

// skyClouds is what the weather does to the sky.
type skyClouds struct {
	// flat is how gray it is, wet how hard it rains, snow how hard it snows, fog how
	// thick the fog is, and gloom how much they take from the light.
	flat, wet, snow, fog, gloom float32
}

// weatherLooks are the kinds, each at its full.
var weatherLooks = [weatherKinds]skyClouds{
	weatherFog:      {flat: 0.55, fog: 1, gloom: 0.45},
	weatherOvercast: {flat: 1, gloom: 0.65},
	weatherRain:     {flat: 1, wet: 1, gloom: 1},
	weatherSnow:     {flat: 1, snow: 1, fog: 0.3, gloom: 0.5},
}

// weatherMix is between two kinds, on by how far to the second.
type weatherMix struct {
	from, to int
	on       float64
}

// clouds is what the weather does.
func (mix weatherMix) clouds() skyClouds {
	from, to := weatherLooks[mix.from], weatherLooks[mix.to]
	soon, late := min(mix.on/0.6, 1), max((mix.on-0.4)/0.6, 0)
	// The gray comes first and goes last, and what falls does the opposite.
	of := func(a, b float32, up, down float64) float32 {
		if b < a {
			up = down
		}
		return a + (b-a)*float32(up)
	}
	return skyClouds{
		flat: of(from.flat, to.flat, soon, late), wet: of(from.wet, to.wet, late, soon), snow: of(from.snow, to.snow, late, soon),
		fog: of(from.fog, to.fog, mix.on, mix.on), gloom: of(from.gloom, to.gloom, soon, late),
	}
}

// weatherTurn is the kind of the turn-th stretch of time at a place. Fair weather
// comes most.
func weatherTurn(place skyPlace, turn int) int {
	switch lot := rainNoise(turn, 2401); {
	case lot < 0.54:
		return weatherClear
	case lot < 0.62:
		return weatherFog
	case lot < 0.80:
		return weatherOvercast
	}
	// From 3 degrees down some of it is snow, and from -3 all of it.
	warmth := place.warmth(time.Unix(int64(turn)*int64(weatherLasts/time.Second), 0))
	if rainNoise(turn, 2402) < (3-warmth)/6 {
		return weatherSnow
	}
	return weatherRain
}

// weatherAt is the weather of a moment, which follows from the time and the place
// alone: every window has the same, and the next start goes on with it.
func weatherAt(place skyPlace, at time.Time) weatherMix {
	turn, on := math.Modf(float64(at.Unix()) / weatherLasts.Seconds())
	return weatherMix{weatherTurn(place, int(turn)), weatherTurn(place, int(turn)+1), easeIn((on - 0.55) / 0.45)}
}

// weatherNow is the weather of a choice, "" for the one that changes.
func weatherNow(choice string, place skyPlace, at time.Time) weatherMix {
	if kind := slices.Index(skyWeathers[:], choice); kind >= 0 {
		return weatherMix{kind, kind, 0}
	}
	return weatherAt(place, at)
}

// skyClimate is about how warm the coldest and the warmest month of each place are, in
// degrees Celsius. Latitude alone does not tell: London is north of Harbin.
var skyClimate = map[string][2]float64{
	"auckland": {11, 20}, "sydney": {13, 23}, "brisbane": {15, 25}, "tokyo": {5, 27}, "osaka": {6, 29}, "sapporo": {-3, 22},
	"seoul": {-2, 26}, "shanghai": {5, 29}, "beijing": {-3, 27}, "shenzhen": {15, 29}, "wuhan": {4, 29}, "xian": {0, 27},
	"chengdu": {6, 26}, "harbin": {-18, 23}, "urumqi": {-12, 24}, "hongkong": {16, 29}, "taipei": {16, 30}, "singapore": {26, 28},
	"perth": {13, 25}, "bangkok": {27, 31}, "jakarta": {27, 29}, "dhaka": {19, 29}, "delhi": {14, 34}, "bengaluru": {21, 28},
	"karachi": {18, 31}, "dubai": {19, 36}, "tehran": {4, 31}, "moscow": {-6, 19}, "istanbul": {6, 25}, "nairobi": {16, 20},
	"athens": {10, 29}, "helsinki": {-4, 18}, "johannesburg": {10, 20}, "berlin": {1, 20}, "paris": {5, 21}, "madrid": {6, 26},
	"rome": {8, 25}, "amsterdam": {4, 18}, "stockholm": {-1, 19}, "lagos": {25, 29}, "london": {5, 19}, "reykjavik": {0, 12},
	"saopaulo": {16, 23}, "buenosaires": {11, 25}, "santiago": {8, 21}, "halifax": {-4, 19}, "newyork": {1, 25}, "toronto": {-4, 22},
	"ottawa": {-10, 21}, "bogota": {13, 14}, "chicago": {-4, 24}, "mexicocity": {14, 19}, "denver": {0, 24}, "phoenix": {13, 35},
	"losangeles": {14, 23}, "vancouver": {4, 18}, "anchorage": {-9, 15}, "honolulu": {23, 28},
}

// warmth is about how warm it is at a place in that season.
func (place skyPlace) warmth(at time.Time) float64 {
	year, known := skyClimate[place.id]
	if !known {
		far := math.Abs(place.lat)
		year = [2]float64{27 - max(far-15, 0)*0.75, 28 - max(far-35, 0)*0.4}
	}
	// It is warmest some weeks after the longest day.
	season := math.Cos(2 * math.Pi * (float64(at.UTC().YearDay()) - 203) / 365.25)
	if place.lat < 0 {
		season = -season
	}
	return (year[0]+year[1])/2 + (year[1]-year[0])/2*season
}
