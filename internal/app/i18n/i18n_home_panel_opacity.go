package i18n

// Home panel opacity lets a chosen Home image show through the launcher cards.
func homePanelOpacityTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Hide recent repositories":              "隐藏最近仓库",
			"Show recent repositories":              "显示最近打开的仓库",
			"Show the recently opened list on Home": "在主页显示最近打开的列表",
			"Panel opacity":                         "面板不透明度",
			"How solid the panels are over the effect, and those of Home over the image too": "面板盖在特效上时的不透明度，主页面板也包括背景图",
			"Adjust the panels' opacity": "调整面板的不透明度",
		},
		"zh-Hant": {
			"Hide recent repositories":              "隱藏最近儲存庫",
			"Show recent repositories":              "顯示最近開啟的儲存庫",
			"Show the recently opened list on Home": "在首頁顯示最近開啟的清單",
			"Panel opacity":                         "面板不透明度",
			"How solid the panels are over the effect, and those of Home over the image too": "面板蓋在特效上時的不透明度，首頁面板也包括背景圖片",
			"Adjust the panels' opacity": "調整面板的不透明度",
		},
		"ja": {
			"Hide recent repositories":              "最近のリポジトリを隠す",
			"Show recent repositories":              "最近のリポジトリを表示",
			"Show the recently opened list on Home": "ホームに最近開いた一覧を表示",
			"Panel opacity":                         "パネルの不透明度",
			"How solid the panels are over the effect, and those of Home over the image too": "エフェクトの上でパネルがどれだけ不透明か。ホームでは画像の上でも同じです",
			"Adjust the panels' opacity": "パネルの不透明度を調整",
		},
		"es": {
			"Hide recent repositories":              "Ocultar repositorios recientes",
			"Show recent repositories":              "Mostrar repositorios recientes",
			"Show the recently opened list on Home": "Mostrar la lista de abiertos recientemente en Inicio",
			"Panel opacity":                         "Opacidad de los paneles",
			"How solid the panels are over the effect, and those of Home over the image too": "Opacidad de los paneles sobre el efecto y, en Inicio, también sobre la imagen",
			"Adjust the panels' opacity": "Ajustar la opacidad de los paneles",
		},
		"fr": {
			"Hide recent repositories":              "Masquer les dépôts récents",
			"Show recent repositories":              "Afficher les dépôts récents",
			"Show the recently opened list on Home": "Afficher la liste des récents sur l’accueil",
			"Panel opacity":                         "Opacité des panneaux",
			"How solid the panels are over the effect, and those of Home over the image too": "Opacité des panneaux au-dessus de l’effet et, sur l’accueil, de l’image aussi",
			"Adjust the panels' opacity": "Régler l’opacité des panneaux",
		},
	}
}

func addHomePanelOpacityWords(all catalogSet) {
	for language, additions := range homePanelOpacityTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addHomePanelOpacityWords) }
