package app

import (
	"math"
	"slices"
	"sync"
	"time"
)

// The sky follows the sun of a place the user names, or of one that keeps the same
// time as this computer. All of it is worked out here: nothing asks a server, and
// nobody learns where the user is.

// skyPlace is a city. january and july are what its clocks are ahead of UTC in those
// months, in minutes, which tell a time zone and its hemisphere apart from the others.
type skyPlace struct {
	id            string
	lat, lon      float64
	january, july int
	// names are in English and then in the languages of the catalogs, "" for the
	// English one.
	names [7]string
}

// skyPlaces are listed from east to west. Of those that keep the same time the first
// is the guess, so the largest leads.
var skyPlaces = []skyPlace{
	{"auckland", -36.85, 174.76, 780, 720, [7]string{"Auckland", "奥克兰", "奧克蘭", "オークランド", "", "", "오클랜드"}},
	{"sydney", -33.87, 151.21, 660, 600, [7]string{"Sydney", "悉尼", "雪梨", "シドニー", "Sídney", "", "시드니"}},
	{"brisbane", -27.47, 153.03, 600, 600, [7]string{"Brisbane", "布里斯班", "布里斯本", "ブリスベン", "", "", "브리즈번"}},
	{"tokyo", 35.68, 139.69, 540, 540, [7]string{"Tokyo", "东京", "東京", "東京", "Tokio", "", "도쿄"}},
	{"osaka", 34.69, 135.50, 540, 540, [7]string{"Osaka", "大阪", "大阪", "大阪", "", "", "오사카"}},
	{"sapporo", 43.06, 141.35, 540, 540, [7]string{"Sapporo", "札幌", "札幌", "札幌", "", "", "삿포로"}},
	{"seoul", 37.57, 126.98, 540, 540, [7]string{"Seoul", "首尔", "首爾", "ソウル", "Seúl", "Séoul", "서울"}},
	{"shanghai", 31.23, 121.47, 480, 480, [7]string{"Shanghai", "上海", "上海", "上海", "Shanghái", "", "상하이"}},
	{"beijing", 39.90, 116.41, 480, 480, [7]string{"Beijing", "北京", "北京", "北京", "Pekín", "Pékin", "베이징"}},
	{"shenzhen", 22.54, 114.06, 480, 480, [7]string{"Shenzhen", "深圳", "深圳", "深圳", "", "", "선전"}},
	{"wuhan", 30.59, 114.31, 480, 480, [7]string{"Wuhan", "武汉", "武漢", "武漢", "", "", "우한"}},
	{"xian", 34.34, 108.94, 480, 480, [7]string{"Xi’an", "西安", "西安", "西安", "", "", "시안"}},
	{"chengdu", 30.57, 104.07, 480, 480, [7]string{"Chengdu", "成都", "成都", "成都", "", "", "청두"}},
	{"harbin", 45.80, 126.53, 480, 480, [7]string{"Harbin", "哈尔滨", "哈爾濱", "ハルビン", "", "", "하얼빈"}},
	{"urumqi", 43.83, 87.62, 480, 480, [7]string{"Ürümqi", "乌鲁木齐", "烏魯木齊", "ウルムチ", "", "", "우루무치"}},
	{"hongkong", 22.32, 114.17, 480, 480, [7]string{"Hong Kong", "香港", "香港", "香港", "", "", "홍콩"}},
	{"taipei", 25.03, 121.57, 480, 480, [7]string{"Taipei", "台北", "台北", "台北", "Taipéi", "", "타이베이"}},
	{"singapore", 1.35, 103.82, 480, 480, [7]string{"Singapore", "新加坡", "新加坡", "シンガポール", "Singapur", "Singapour", "싱가포르"}},
	{"perth", -31.95, 115.86, 480, 480, [7]string{"Perth", "珀斯", "伯斯", "パース", "", "", "퍼스"}},
	{"bangkok", 13.76, 100.50, 420, 420, [7]string{"Bangkok", "曼谷", "曼谷", "バンコク", "", "", "방콕"}},
	{"jakarta", -6.21, 106.85, 420, 420, [7]string{"Jakarta", "雅加达", "雅加達", "ジャカルタ", "Yakarta", "", "자카르타"}},
	{"dhaka", 23.81, 90.41, 360, 360, [7]string{"Dhaka", "达卡", "達卡", "ダッカ", "Daca", "Dacca", "다카"}},
	{"delhi", 28.61, 77.21, 330, 330, [7]string{"Delhi", "德里", "德里", "デリー", "", "", "델리"}},
	{"bengaluru", 12.97, 77.59, 330, 330, [7]string{"Bengaluru", "班加罗尔", "班加羅爾", "ベンガルール", "", "", "벵갈루루"}},
	{"karachi", 24.86, 67.00, 300, 300, [7]string{"Karachi", "卡拉奇", "喀拉蚩", "カラチ", "", "", "카라치"}},
	{"dubai", 25.20, 55.27, 240, 240, [7]string{"Dubai", "迪拜", "杜拜", "ドバイ", "Dubái", "Dubaï", "두바이"}},
	{"tehran", 35.69, 51.39, 210, 210, [7]string{"Tehran", "德黑兰", "德黑蘭", "テヘラン", "Teherán", "Téhéran", "테헤란"}},
	{"moscow", 55.76, 37.62, 180, 180, [7]string{"Moscow", "莫斯科", "莫斯科", "モスクワ", "Moscú", "Moscou", "모스크바"}},
	{"istanbul", 41.01, 28.98, 180, 180, [7]string{"Istanbul", "伊斯坦布尔", "伊斯坦堡", "イスタンブール", "Estambul", "", "이스탄불"}},
	{"nairobi", -1.29, 36.82, 180, 180, [7]string{"Nairobi", "内罗毕", "奈洛比", "ナイロビ", "", "", "나이로비"}},
	{"athens", 37.98, 23.73, 120, 180, [7]string{"Athens", "雅典", "雅典", "アテネ", "Atenas", "Athènes", "아테네"}},
	{"helsinki", 60.17, 24.94, 120, 180, [7]string{"Helsinki", "赫尔辛基", "赫爾辛基", "ヘルシンキ", "", "", "헬싱키"}},
	{"johannesburg", -26.20, 28.05, 120, 120, [7]string{"Johannesburg", "约翰内斯堡", "約翰尼斯堡", "ヨハネスブルグ", "Johannesburgo", "", "요하네스버그"}},
	{"berlin", 52.52, 13.41, 60, 120, [7]string{"Berlin", "柏林", "柏林", "ベルリン", "Berlín", "", "베를린"}},
	{"paris", 48.86, 2.35, 60, 120, [7]string{"Paris", "巴黎", "巴黎", "パリ", "París", "", "파리"}},
	{"madrid", 40.42, -3.70, 60, 120, [7]string{"Madrid", "马德里", "馬德里", "マドリード", "", "", "마드리드"}},
	{"rome", 41.90, 12.50, 60, 120, [7]string{"Rome", "罗马", "羅馬", "ローマ", "Roma", "", "로마"}},
	{"amsterdam", 52.37, 4.90, 60, 120, [7]string{"Amsterdam", "阿姆斯特丹", "阿姆斯特丹", "アムステルダム", "Ámsterdam", "", "암스테르담"}},
	{"stockholm", 59.33, 18.07, 60, 120, [7]string{"Stockholm", "斯德哥尔摩", "斯德哥爾摩", "ストックホルム", "Estocolmo", "", "스톡홀름"}},
	{"lagos", 6.52, 3.38, 60, 60, [7]string{"Lagos", "拉各斯", "拉哥斯", "ラゴス", "", "", "라고스"}},
	{"london", 51.51, -0.13, 0, 60, [7]string{"London", "伦敦", "倫敦", "ロンドン", "Londres", "Londres", "런던"}},
	{"reykjavik", 64.15, -21.94, 0, 0, [7]string{"Reykjavik", "雷克雅未克", "雷克雅維克", "レイキャビク", "Reikiavik", "", "레이캬비크"}},
	{"saopaulo", -23.55, -46.63, -180, -180, [7]string{"São Paulo", "圣保罗", "聖保羅", "サンパウロ", "", "", "상파울루"}},
	{"buenosaires", -34.60, -58.38, -180, -180, [7]string{"Buenos Aires", "布宜诺斯艾利斯", "布宜諾斯艾利斯", "ブエノスアイレス", "", "", "부에노스아이레스"}},
	{"santiago", -33.45, -70.67, -180, -240, [7]string{"Santiago", "圣地亚哥", "聖地牙哥（智利）", "サンティアゴ", "", "", "산티아고"}},
	{"halifax", 44.65, -63.58, -240, -180, [7]string{"Halifax", "哈利法克斯", "哈利法克斯", "ハリファックス", "", "", "핼리팩스"}},
	{"newyork", 40.71, -74.01, -300, -240, [7]string{"New York", "纽约", "紐約", "ニューヨーク", "Nueva York", "", "뉴욕"}},
	{"toronto", 43.65, -79.38, -300, -240, [7]string{"Toronto", "多伦多", "多倫多", "トロント", "", "", "토론토"}},
	{"ottawa", 45.42, -75.70, -300, -240, [7]string{"Ottawa", "渥太华", "渥太華", "オタワ", "", "", "오타와"}},
	{"bogota", 4.71, -74.07, -300, -300, [7]string{"Bogotá", "波哥大", "波哥大", "ボゴタ", "", "", "보고타"}},
	{"chicago", 41.88, -87.63, -360, -300, [7]string{"Chicago", "芝加哥", "芝加哥", "シカゴ", "", "", "시카고"}},
	{"mexicocity", 19.43, -99.13, -360, -360, [7]string{"Mexico City", "墨西哥城", "墨西哥城", "メキシコシティ", "Ciudad de México", "Mexico", "멕시코시티"}},
	{"denver", 39.74, -104.99, -420, -360, [7]string{"Denver", "丹佛", "丹佛", "デンバー", "", "", "덴버"}},
	{"phoenix", 33.45, -112.07, -420, -420, [7]string{"Phoenix", "菲尼克斯", "鳳凰城", "フェニックス", "", "", "피닉스"}},
	{"losangeles", 34.05, -118.24, -480, -420, [7]string{"Los Angeles", "洛杉矶", "洛杉磯", "ロサンゼルス", "Los Ángeles", "", "로스앤젤레스"}},
	{"vancouver", 49.28, -123.12, -480, -420, [7]string{"Vancouver", "温哥华", "溫哥華", "バンクーバー", "", "", "밴쿠버"}},
	{"anchorage", 61.22, -149.90, -540, -480, [7]string{"Anchorage", "安克雷奇", "安克拉治", "アンカレッジ", "", "", "앵커리지"}},
	{"honolulu", 21.31, -157.86, -600, -600, [7]string{"Honolulu", "檀香山", "檀香山", "ホノルル", "Honolulú", "", "호놀룰루"}},
}

// skyLanguages are the languages of the names after the English one.
var skyLanguages = []string{"zh-Hans", "zh-Hant", "ja", "es", "fr", "ko"}

func (place skyPlace) name() string {
	if at := slices.Index(skyLanguages, currentLanguage) + 1; place.names[at] != "" {
		return place.names[at]
	}
	return place.names[0]
}

// skyPlaceIn is the place that keeps the time of zone, and one in the middle of the
// zone where none does.
func skyPlaceIn(zone *time.Location) skyPlace {
	year := time.Now().Year()
	ahead := func(month time.Month) int {
		_, seconds := time.Date(year, month, 1, 12, 0, 0, 0, zone).Zone()
		return seconds / 60
	}
	january, july := ahead(time.January), ahead(time.July)
	for _, place := range skyPlaces {
		if place.january == january && place.july == july {
			return place
		}
	}
	// Clocks go forward in summer, which is in January south of the equator.
	lat := 35.0
	if january > july {
		lat = -35
	}
	return skyPlace{lat: lat, lon: float64(min(january, july)) / 4, january: january, july: july}
}

var skyPlaceHere = sync.OnceValue(func() skyPlace { return skyPlaceIn(time.Local) })

// skyPlaceFor is the place of the id, or the one guessed.
func skyPlaceFor(id string) skyPlace {
	for _, place := range skyPlaces {
		if place.id == id {
			return place
		}
	}
	return skyPlaceHere()
}

// skySun is where the sun stands at a place: its declination, and its hour angle, 0 as
// it is highest, negative before and up to pi either way. All are in radians.
type skySun struct{ lat, declination, hour float64 }

// sunOver is the sun over a place at a moment, to within a small part of a degree.
func sunOver(place skyPlace, at time.Time) skySun {
	const rad = math.Pi / 180
	days := float64(at.UnixMilli())/86400e3 - 10957.5 // since noon of the first day of 2000
	g := (357.528 + 0.9856003*days) * rad
	along := (280.460 + 0.9856474*days + 1.915*math.Sin(g) + 0.020*math.Sin(2*g)) * rad
	tilt := 23.439 * rad
	right := math.Atan2(math.Cos(tilt)*math.Sin(along), math.Cos(along))
	turned := (280.46062+360.98564737*days+place.lon)*rad - right
	return skySun{place.lat * rad, math.Asin(math.Sin(tilt) * math.Sin(along)), math.Remainder(turned, 2*math.Pi)}
}

// crosses is the hour angle at which the sun stands so many degrees high: 0 where it
// never comes up so far that day, and pi where it never goes down so far.
func (sun skySun) crosses(degrees float64) float64 {
	c := (math.Sin(degrees*math.Pi/180) - math.Sin(sun.lat)*math.Sin(sun.declination)) / (math.Cos(sun.lat) * math.Cos(sun.declination))
	return math.Acos(min(max(c, -1), 1))
}

// sunTimes are when the sun comes up and goes down on the day of a moment, and false
// where it does not.
func sunTimes(place skyPlace, at time.Time) (up, down time.Time, ok bool) {
	sun := sunOver(place, at)
	half := sun.crosses(-0.833)
	if half == 0 || half == math.Pi {
		return at, at, false
	}
	after := func(angle float64) time.Time {
		return at.Add(time.Duration(angle / (2 * math.Pi) * float64(24*time.Hour)))
	}
	return after(-half - sun.hour), after(half - sun.hour), true
}

// The hours of the sky, in the order of a day.
const (
	skyPredawn = iota
	skyDawn
	skySunrise
	skyMorning
	skyNoon
	skyAfternoon
	skySunset
	skyBlueHour
	skyNight
	skyHours
)

// skyHourMix is between two hours, on by how far to the second.
type skyHourMix struct {
	from, to int
	on       float64
}

// skyStill is how long before and after midnight, and noon, the sky takes to turn from
// one half of the day to the other, as an hour angle. It only shows far north and
// south, where the sun may skip an hour.
const skyStill = 0.09

// hours are what the sky is between: in one half of the day, and in the other, which
// counts by share.
func (sun skySun) hours() (now, other skyHourMix, share float64) {
	rise := sun.crosses(-0.5)
	between := func(far float64, stops []float64, hours []int) skyHourMix {
		// The stops go from noon out to midnight.
		for i := 1; i < len(stops); i++ {
			if far < stops[i] {
				return skyHourMix{hours[i-1], hours[i], easeIn((far - stops[i-1]) / (stops[i] - stops[i-1]))}
			}
		}
		last := hours[len(hours)-1]
		return skyHourMix{last, last, 0}
	}
	far := math.Abs(sun.hour)
	before := between(far, []float64{0, rise * 0.5, rise, sun.crosses(-6), sun.crosses(-14)}, []int{skyNoon, skyMorning, skySunrise, skyDawn, skyPredawn})
	after := between(far, []float64{0, rise * 0.5, rise, sun.crosses(-5), sun.crosses(-13)}, []int{skyNoon, skyAfternoon, skySunset, skyBlueHour, skyNight})
	if sun.hour < 0 {
		now, other = before, after
	} else {
		now, other = after, before
	}
	turn := min(far, math.Pi-far)
	return now, other, 0.5 * (1 - easeIn(turn/skyStill))
}

// moonAge is how far the moon is on its way from new through full to new, 0 to 1.
func moonAge(at time.Time) float64 {
	const month = 29.530588853
	days := float64(at.UnixMilli())/86400e3 - 10962.76 // since a new moon of January 2000
	_, age := math.Modf(days / month)
	if age < 0 {
		age++
	}
	return age
}

// moonOver is where the moon stands over a place, in shares of the window, and how far
// it is up, 0 to 1. It rises on the left and sets on the right as the sun does, but as
// long after the sun as it is old: a full one rises at sunset, and a new one is up by
// day only.
func moonOver(place skyPlace, at time.Time) (x, y, up float64) {
	const rad = math.Pi / 180
	days := float64(at.UnixMilli())/86400e3 - 10957.5
	age := moonAge(at) * 2 * math.Pi
	// It keeps near the path of the sun, further along by its age.
	along, tilt := (280.460+0.9856474*days)*rad+age, 23.439*rad
	moon := skySun{lat: place.lat * rad, declination: math.Asin(math.Sin(tilt) * math.Sin(along)), hour: math.Remainder(sunOver(place, at).hour-age, 2*math.Pi)}
	half := moon.crosses(0)
	if half == 0 {
		return 0, 1.1, 0
	}
	way := min(max(moon.hour/half, -1), 1)
	high := math.Cos(way * math.Pi / 2)
	return 0.5 + 0.42*way, 0.92 - 0.74*high, easeIn(high / 0.2)
}
