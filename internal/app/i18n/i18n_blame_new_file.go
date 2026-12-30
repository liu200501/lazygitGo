package i18n

// The blame pane title for a file HEAD does not have yet.
func blameNewFileTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"Blame · new file, not committed yet": "追溯 · 新文件，尚未提交"},
		"zh-Hant": {"Blame · new file, not committed yet": "逐行追溯 · 新檔案，尚未提交"},
		"ja":      {"Blame · new file, not committed yet": "Blame · 新規ファイル（未コミット）"},
		"es":      {"Blame · new file, not committed yet": "Blame · archivo nuevo, aún sin confirmar"},
		"fr":      {"Blame · new file, not committed yet": "Annotations · nouveau fichier, pas encore validé"},
	}
}

func addBlameNewFileWords(all catalogSet) {
	for language, additions := range blameNewFileTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			if _, exists := catalog[english]; !exists {
				catalog[english] = translated
			}
		}
	}
}

func init() { register(addBlameNewFileWords) }
