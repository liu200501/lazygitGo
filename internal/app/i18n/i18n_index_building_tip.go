package i18n

// The tooltip of the search index button while the index is being built.
func indexBuildingTipTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Building the code search index. It is what makes searching the whole codebase possible. Until it is ready, search is unavailable.": "正在建立代码搜索索引。整个代码库的搜索全靠它。在它就绪之前，搜索不可用。",
			"Double-click to pause indexing.": "双击暂停索引。",
		},
		"zh-Hant": {
			"Building the code search index. It is what makes searching the whole codebase possible. Until it is ready, search is unavailable.": "正在建立程式碼搜尋索引。整個程式碼庫的搜尋全靠它。在它就緒之前，搜尋無法使用。",
			"Double-click to pause indexing.": "按兩下暫停索引。",
		},
		"ja": {
			"Building the code search index. It is what makes searching the whole codebase possible. Until it is ready, search is unavailable.": "コード検索インデックスを作成中です。コードベース全体の検索はこのインデックスに頼っています。完成するまで検索は利用できません。",
			"Double-click to pause indexing.": "ダブルクリックでインデックス作成を一時停止します。",
		},
		"es": {
			"Building the code search index. It is what makes searching the whole codebase possible. Until it is ready, search is unavailable.": "Creando el índice de búsqueda de código. La búsqueda en todo el código depende de él. Hasta que esté listo, la búsqueda no está disponible.",
			"Double-click to pause indexing.": "Haz doble clic para pausar la indexación.",
		},
		"fr": {
			"Building the code search index. It is what makes searching the whole codebase possible. Until it is ready, search is unavailable.": "Création de l'index de recherche de code. La recherche dans tout le code en dépend. Tant qu'il n'est pas prêt, la recherche est indisponible.",
			"Double-click to pause indexing.": "Double-cliquez pour mettre l'indexation en pause.",
		},
	}
}

func addIndexBuildingTipWords(all catalogSet) {
	for language, additions := range indexBuildingTipTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addIndexBuildingTipWords) }
