package i18n

func addEditorPresetsWords(all catalogSet) {
	for language, texts := range map[string]map[string]string{
		"zh-Hans": {
			"Remove this editor": "移除此编辑器",
		},
		"zh-Hant": {
			"Remove this editor": "移除此編輯器",
		},
		"ja": {
			"Remove this editor": "このエディターを削除",
		},
		"es": {
			"Remove this editor": "Quitar este editor",
		},
		"fr": {
			"Remove this editor": "Retirer cet éditeur",
		},
		"ko": {
			"Remove this editor": "이 편집기 제거",
		},
	} {
		for source, text := range texts {
			all[language][source] = text
		}
	}
}

func init() { register(addEditorPresetsWords) }
