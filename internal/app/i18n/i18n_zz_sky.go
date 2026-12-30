package i18n

// The words of the sky that follows the day and the weather.
func addSkyWords(all catalogSet) {
	addMissing(all, map[string][6]string{
		"Sky and weather": {"天空与天气", "天空與天氣", "空と天気", "Cielo y tiempo", "Ciel et météo", "하늘과 날씨"},
		"Time of day":     {"时段", "時段", "時間帯", "Momento del día", "Moment de la journée", "시간대"},
		"Follow the real time, or have the sky stay at one hour": {"跟着真实时间走，或固定在某个时段", "跟著真實時間走，或固定在某個時段", "実際の時刻に合わせるか、ひとつの時間帯に固定します",
			"Sigue la hora real o deja el cielo fijo en un momento", "Suit l’heure réelle, ou garde le ciel à un moment donné", "실제 시간을 따르거나 한 시간대에 고정합니다"},
		"Follow the real time": {"跟随真实时间", "跟隨真實時間", "実際の時刻に合わせる", "Seguir la hora real", "Suivre l’heure réelle", "실제 시간 따르기"},
		"Before dawn":          {"凌晨", "凌晨", "夜明け前", "Madrugada", "Avant l’aube", "새벽"},
		"Dawn":                 {"黎明", "黎明", "夜明け", "Alba", "Aube", "여명"},
		"Sunrise":              {"日出", "日出", "日の出", "Amanecer", "Lever du soleil", "일출"},
		"Morning":              {"上午", "上午", "午前", "Mañana", "Matin", "오전"},
		"Noon":                 {"正午", "正午", "正午", "Mediodía", "Midi", "정오"},
		"Afternoon":            {"下午", "下午", "午後", "Tarde", "Après-midi", "오후"},
		"Sunset":               {"傍晚", "傍晚", "夕暮れ", "Atardecer", "Coucher du soleil", "해 질 녘"},
		"Blue hour":            {"蓝调时刻", "藍調時刻", "ブルーアワー", "Hora azul", "Heure bleue", "블루 아워"},
		"Night":                {"夜晚", "夜晚", "夜", "Noche", "Nuit", "밤"},
		"Sunrise and sunset of": {"日出日落地点", "日出日落地點", "日の出と日の入りの場所", "Amanecer y atardecer de", "Lever et coucher du soleil de",
			"일출·일몰 기준 도시"},
		"Worked out on this computer: your place is never sent anywhere": {"在本机计算，不联网，也不会把你的位置发给任何人", "在本機計算，不連網，也不會把你的位置傳給任何人", "このコンピューターで計算します。場所がどこかに送られることはありません",
			"Se calcula en este equipo: tu lugar no se envía a ninguna parte", "Calculé sur cet ordinateur : votre lieu n’est envoyé nulle part", "이 컴퓨터에서 계산하며, 위치를 어디에도 보내지 않습니다"},
		"By this computer’s time zone": {"按本机时区", "按本機時區", "このコンピューターのタイムゾーン", "Según la zona horaria del equipo", "Selon le fuseau de l’ordinateur", "이 컴퓨터의 시간대"},
		"Today by your clock: sunrise %s, sunset %s": {"今天（本机时间）：日出 %s，日落 %s", "今天（本機時間）：日出 %s，日落 %s", "今日（この時計で）：日の出 %s、日の入り %s",
			"Hoy, según tu reloj: amanece a las %s y anochece a las %s", "Aujourd’hui à votre horloge : lever %s, coucher %s", "오늘(이 컴퓨터 시계 기준): 일출 %s, 일몰 %s"},
		"The sun does not rise or set there today": {"那里今天没有日出或日落", "那裡今天沒有日出或日落", "そこでは今日、日の出も日の入りもありません",
			"Hoy el sol no sale ni se pone allí", "Le soleil ne s’y lève ni ne s’y couche aujourd’hui", "오늘 그곳에서는 해가 뜨거나 지지 않습니다"},
		"Snow amount":                        {"雪量", "雪量", "雪の量", "Cantidad de nieve", "Quantité de neige", "눈의 양"},
		"From a few flakes up to a blizzard": {"从零星小雪到暴风雪", "從零星小雪到暴風雪", "小雪から猛吹雪まで", "De unos copos a una ventisca", "De quelques flocons au blizzard", "몇 송이부터 눈보라까지"},
		"Weather":                            {"天气", "天氣", "天気", "Tiempo", "Météo", "날씨"},
		"Let it change by itself, or have it stay": {"让它自己慢慢变化，或固定一种", "讓它自己慢慢變化，或固定一種", "自然に移り変わるか、ひとつに固定します",
			"Deja que cambie solo o que se quede igual", "Laissez-la changer d’elle-même, ou fixez-la", "저절로 바뀌게 하거나 하나로 고정합니다"},
		"Changes by itself":     {"自己变化", "自己變化", "自然に変わる", "Cambia solo", "Change d’elle-même", "저절로 바뀜"},
		"Clear sky":             {"晴", "晴", "快晴", "Despejado", "Dégagé", "맑음"},
		"Overcast":              {"阴", "陰", "曇り", "Cubierto", "Couvert", "흐림"},
		"Fog":                   {"雾", "霧", "霧", "Niebla", "Brouillard", "안개"},
		"Snowfall":              {"下雪", "下雪", "雪", "Nieve", "Neige", "눈"},
		"Rain clouds":           {"下雨", "下雨", "雨", "Lluvia", "Pluie", "비"},
		"Light on your picture": {"对背景图的影响", "對背景圖的影響", "背景画像への光", "Luz sobre tu imagen", "Lumière sur votre image", "배경 사진에 비치는 빛"},
		"With a picture as the background, how much the hour and the weather change it": {"用图片作背景时，时段和天气改变它多少", "用圖片作背景時，時段和天氣改變它多少", "画像を背景にしたとき、時間帯と天気がどれだけ変えるか",
			"Con una imagen de fondo, cuánto la cambian la hora y el tiempo", "Avec une image en fond, à quel point l’heure et la météo la changent", "사진을 배경으로 쓸 때 시간대와 날씨가 얼마나 바꾸는지"},
	})
}

func init() { register(addSkyWords) }
