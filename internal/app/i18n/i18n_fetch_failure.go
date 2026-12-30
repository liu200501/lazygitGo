package i18n

// The Fetch button's tooltip once a fetch has failed.
func fetchFailureTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"Fetch failed: %s\nClick to try again.": "获取失败：%s\n点击重试。"},
		"zh-Hant": {"Fetch failed: %s\nClick to try again.": "擷取失敗：%s\n點擊重試。"},
		"ja":      {"Fetch failed: %s\nClick to try again.": "Fetch に失敗しました：%s\nクリックして再試行します。"},
		"ko":      {"Fetch failed: %s\nClick to try again.": "Fetch 실패: %s\n클릭하면 다시 시도합니다."},
		"es":      {"Fetch failed: %s\nClick to try again.": "Falló el fetch: %s\nHaz clic para reintentar."},
		"fr":      {"Fetch failed: %s\nClick to try again.": "Échec du fetch : %s\nCliquez pour réessayer."},
	}
}

func addFetchFailureWords(all catalogSet) {
	for language, additions := range fetchFailureTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addFetchFailureWords) }
