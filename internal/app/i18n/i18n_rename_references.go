package i18n

// A file renamed in the Editor explorer lets the language servers update the
// references to it.
func renameReferencesTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"Updated references": "已更新引用"},
		"zh-Hant": {"Updated references": "已更新參照"},
		"ja":      {"Updated references": "参照を更新しました"},
		"ko":      {"Updated references": "참조를 업데이트했습니다"},
		"es":      {"Updated references": "Referencias actualizadas"},
		"fr":      {"Updated references": "Références mises à jour"},
	}
}

func addRenameReferencesWords(all catalogSet) {
	for language, additions := range renameReferencesTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addRenameReferencesWords) }
