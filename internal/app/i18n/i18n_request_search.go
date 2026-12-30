package i18n

// The pull request page's saved searches.
func requestSearchTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Recent searches":           "最近搜索",
			"Show your recent searches": "查看最近搜索过的记录",
			"No recent searches":        "暂无最近搜索记录",
			"Pin":                       "固定",
			"Remove search":             "移除这条搜索",
			"Clear search history":      "清除搜索记录",
			"Unpin":                     "取消固定",
		},
		"zh-Hant": {
			"Recent searches":           "最近搜尋",
			"Show your recent searches": "查看最近搜尋過的記錄",
			"No recent searches":        "尚無最近搜尋記錄",
			"Pin":                       "釘選",
			"Remove search":             "移除這筆搜尋",
			"Clear search history":      "清除搜尋記錄",
			"Unpin":                     "取消釘選",
		},
		"ja": {
			"Recent searches":           "最近の検索",
			"Show your recent searches": "最近の検索を表示",
			"No recent searches":        "最近の検索はありません",
			"Pin":                       "固定",
			"Remove search":             "この検索を削除",
			"Clear search history":      "検索履歴を消去",
			"Unpin":                     "固定を解除",
		},
		"es": {
			"Recent searches":           "Búsquedas recientes",
			"Show your recent searches": "Ver tus búsquedas recientes",
			"No recent searches":        "No hay búsquedas recientes",
			"Pin":                       "Fijar",
			"Remove search":             "Quitar búsqueda",
			"Clear search history":      "Borrar el historial de búsqueda",
			"Unpin":                     "Desfijar",
		},
		"fr": {
			"Recent searches":           "Recherches récentes",
			"Show your recent searches": "Voir vos recherches récentes",
			"No recent searches":        "Aucune recherche récente",
			"Pin":                       "Épingler",
			"Remove search":             "Retirer la recherche",
			"Clear search history":      "Effacer l’historique de recherche",
			"Unpin":                     "Désépingler",
		},
	}
}

func addRequestSearchWords(all catalogSet) {
	for language, additions := range requestSearchTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addRequestSearchWords) }
