package i18n

// The Graph's button that gives it the whole window.
func graphFocusTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Maximize graph":                  "最大化提交图",
			"Give the graph the whole window": "让提交图占满整个窗口",
		},
		"zh-Hant": {
			"Maximize graph":                  "最大化提交圖",
			"Give the graph the whole window": "讓提交圖佔滿整個視窗",
		},
		"ja": {
			"Maximize graph":                  "グラフを最大化",
			"Give the graph the whole window": "グラフをウィンドウ全体に表示",
		},
		"es": {
			"Maximize graph":                  "Maximizar el grafo",
			"Give the graph the whole window": "Da al grafo toda la ventana",
		},
		"fr": {
			"Maximize graph":                  "Agrandir le graphe",
			"Give the graph the whole window": "Donne tout l’espace de la fenêtre au graphe",
		},
	}
}

func addGraphFocusWords(all catalogSet) {
	for language, additions := range graphFocusTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addGraphFocusWords) }
