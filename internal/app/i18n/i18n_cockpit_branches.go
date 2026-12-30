package i18n

// Each Overview card keeps its own branch, and Working tree can be drawn as bars or a pie.
func cockpitBranchTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Branch for Commit activity":  "提交活动统计分支",
			"Branch for Collaboration":    "协作分支",
			"Branch":                      "分支",
			"Show changes as bars":        "以柱状图显示变更",
			"Show changes as a pie chart": "以饼图显示变更",
		},
		"zh-Hant": {
			"Branch for Commit activity":  "提交活動統計分支",
			"Branch for Collaboration":    "協作分支",
			"Branch":                      "分支",
			"Show changes as bars":        "以長條圖顯示變更",
			"Show changes as a pie chart": "以圓餅圖顯示變更",
		},
		"ja": {
			"Branch for Commit activity":  "コミットアクティビティの対象ブランチ",
			"Branch for Collaboration":    "コラボレーションの対象ブランチ",
			"Branch":                      "ブランチ",
			"Show changes as bars":        "変更を棒グラフで表示",
			"Show changes as a pie chart": "変更を円グラフで表示",
		},
		"es": {
			"Branch for Commit activity":  "Rama de la actividad de commits",
			"Branch for Collaboration":    "Rama de colaboración",
			"Branch":                      "Rama",
			"Show changes as bars":        "Mostrar los cambios como barras",
			"Show changes as a pie chart": "Mostrar los cambios como gráfico circular",
		},
		"fr": {
			"Branch for Commit activity":  "Branche de l'activité des commits",
			"Branch for Collaboration":    "Branche de collaboration",
			"Branch":                      "Branche",
			"Show changes as bars":        "Afficher les modifications dans un diagramme en barres",
			"Show changes as a pie chart": "Afficher les modifications dans un diagramme circulaire",
		},
	}
}

func addCockpitBranchesWords(all catalogSet) {
	for language, additions := range cockpitBranchTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addCockpitBranchesWords) }
