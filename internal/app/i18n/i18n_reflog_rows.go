package i18n

// The reflog's name for the entry Git writes when it makes a reference.
func reflogRowTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"Created": "创建"},
		"zh-Hant": {"Created": "建立"},
		"ja":      {"Created": "作成"},
		"ko":      {"Created": "생성"},
		"es":      {"Created": "Creada"},
		"fr":      {"Created": "Créée"},
	}
}

func addReflogRowsWords(all catalogSet) {
	for language, additions := range reflogRowTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			if _, exists := catalog[english]; !exists {
				catalog[english] = translated
			}
		}
	}
}

func init() { register(addReflogRowsWords) }
