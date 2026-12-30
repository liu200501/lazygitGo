package i18n

// The Bisect banner names the commit once the search ends.
func bisectFoundTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"First bad commit: %s": "第一个有问题的提交：%s"},
		"zh-Hant": {"First bad commit: %s": "第一個有問題的提交：%s"},
		"ja":      {"First bad commit: %s": "最初の不良コミット: %s"},
		"es":      {"First bad commit: %s": "Primer commit defectuoso: %s"},
		"fr":      {"First bad commit: %s": "Premier commit fautif : %s"},
	}
}

func addBisectFoundWords(all catalogSet) {
	for language, additions := range bisectFoundTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addBisectFoundWords) }
