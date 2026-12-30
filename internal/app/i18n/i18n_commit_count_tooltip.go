package i18n

// The commit count tooltip: how far a commit list has loaded and how to see more.
func commitCountTooltipTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"%d commits shown.": "已显示 %d 个提交。",
			"%d commits loaded so far. Scroll down to load more, or use the filter to search the commit history.": "已加载 %d 个提交。向下滚动可加载更多，或使用筛选条件搜索提交历史。",
		},
		"zh-Hant": {
			"%d commits shown.": "已顯示 %d 個提交。",
			"%d commits loaded so far. Scroll down to load more, or use the filter to search the commit history.": "已載入 %d 個提交。向下捲動可載入更多，或使用篩選條件搜尋提交歷史。",
		},
		"ja": {
			"%d commits shown.": "%d 件のコミットを表示しています。",
			"%d commits loaded so far. Scroll down to load more, or use the filter to search the commit history.": "%d 件のコミットを読み込み済みです。下にスクロールするとさらに読み込めます。フィルターでコミット履歴を検索することもできます。",
		},
		"es": {
			"%d commits shown.": "Commits mostrados: %d.",
			"%d commits loaded so far. Scroll down to load more, or use the filter to search the commit history.": "Commits cargados hasta ahora: %d. Desplázate hacia abajo para cargar más o usa el filtro para buscar en el historial de commits.",
		},
		"fr": {
			"%d commits shown.": "Commits affichés : %d.",
			"%d commits loaded so far. Scroll down to load more, or use the filter to search the commit history.": "Commits chargés jusqu’ici : %d. Faites défiler vers le bas pour en charger d’autres, ou utilisez le filtre pour chercher dans l’historique.",
		},
	}
}

func addCommitCountTooltipWords(all catalogSet) {
	for language, additions := range commitCountTooltipTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			if _, exists := catalog[english]; !exists {
				catalog[english] = translated
			}
		}
	}
}

func init() { register(addCommitCountTooltipWords) }
