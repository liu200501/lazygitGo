package i18n

// Home panel opacity lets a chosen Home image show through the launcher cards.
var homePanelOpacityTranslations = map[string]map[string]string{
	"zh-Hans": {
		"Hide recent repositories":                     "隐藏最近仓库",
		"Show recent repositories":                     "显示最近打开的仓库",
		"Show the recently opened list on Home":        "在主页显示最近打开的列表",
		"Hide the list to see the whole Home image":    "隐藏列表即可完整看到主页图片",
		"Panel opacity":                                "面板不透明度",
		"How solid the Home panels are over the image": "主页背景图上方面板的不透明度",
		"Home panel opacity":                           "主页面板不透明度",
		"Adjust the Home panels' opacity":              "调整主页面板的不透明度",
	},
	"zh-Hant": {
		"Hide recent repositories":                     "隱藏最近儲存庫",
		"Show recent repositories":                     "顯示最近開啟的儲存庫",
		"Show the recently opened list on Home":        "在首頁顯示最近開啟的清單",
		"Hide the list to see the whole Home image":    "隱藏清單即可完整看到首頁圖片",
		"Panel opacity":                                "面板不透明度",
		"How solid the Home panels are over the image": "首頁背景圖片上方面板的不透明度",
		"Home panel opacity":                           "首頁面板不透明度",
		"Adjust the Home panels' opacity":              "調整首頁面板的不透明度",
	},
	"ja": {
		"Hide recent repositories":                     "最近のリポジトリを隠す",
		"Show recent repositories":                     "最近のリポジトリを表示",
		"Show the recently opened list on Home":        "ホームに最近開いた一覧を表示",
		"Hide the list to see the whole Home image":    "一覧を隠すとホーム画像全体が見えます",
		"Panel opacity":                                "パネルの不透明度",
		"How solid the Home panels are over the image": "画像の上でホームのパネルがどれだけ不透明か",
		"Home panel opacity":                           "ホームパネルの不透明度",
		"Adjust the Home panels' opacity":              "ホームパネルの不透明度を調整",
	},
	"es": {
		"Hide recent repositories":                     "Ocultar repositorios recientes",
		"Show recent repositories":                     "Mostrar repositorios recientes",
		"Show the recently opened list on Home":        "Mostrar la lista de abiertos recientemente en Inicio",
		"Hide the list to see the whole Home image":    "Oculta la lista para ver toda la imagen de inicio",
		"Panel opacity":                                "Opacidad de los paneles",
		"How solid the Home panels are over the image": "Qué tan opacos son los paneles de inicio sobre la imagen",
		"Home panel opacity":                           "Opacidad de los paneles de inicio",
		"Adjust the Home panels' opacity":              "Ajustar la opacidad de los paneles de inicio",
	},
	"fr": {
		"Hide recent repositories":                     "Masquer les dépôts récents",
		"Show recent repositories":                     "Afficher les dépôts récents",
		"Show the recently opened list on Home":        "Afficher la liste des récents sur l’accueil",
		"Hide the list to see the whole Home image":    "Masquez la liste pour voir toute l’image d’accueil",
		"Panel opacity":                                "Opacité des panneaux",
		"How solid the Home panels are over the image": "Opacité des panneaux d’accueil au-dessus de l’image",
		"Home panel opacity":                           "Opacité des panneaux d’accueil",
		"Adjust the Home panels' opacity":              "Régler l’opacité des panneaux d’accueil",
	},
}

func init() {
	for language, additions := range homePanelOpacityTranslations {
		catalog := Translations[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}
