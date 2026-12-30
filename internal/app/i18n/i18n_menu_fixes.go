package i18n

// The file menu's Blame that opens the built-in editor is told apart from the
// one that blames in place.
func menuFixTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"Blame in built-in editor": "在内置编辑器中逐行追溯"},
		"zh-Hant": {"Blame in built-in editor": "在內建編輯器中逐行追溯"},
		"ja":      {"Blame in built-in editor": "内蔵エディターで Blame を開く"},
		"es":      {"Blame in built-in editor": "Blame en el editor integrado"},
		"fr":      {"Blame in built-in editor": "Annotations dans l’éditeur intégré"},
	}
}

func addMenuFixesWords(all catalogSet) {
	for language, additions := range menuFixTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addMenuFixesWords) }
