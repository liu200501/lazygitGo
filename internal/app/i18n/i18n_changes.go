package i18n

// Changed-file navigation strings live beside the review catalogs so every
// entry point shares one translation key.
func changeWorkflowTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Previous changed file": "上一个有更改的文件", "Next changed file": "下一个有更改的文件",
			"Go to the previous changed file (Alt+K)": "转到上一个有更改的文件 (Alt+K)",
			"Go to the next changed file (Alt+J)":     "转到下一个有更改的文件 (Alt+J)",
			"Go to the previous changed file":         "转到上一个有更改的文件", "Go to the next changed file": "转到下一个有更改的文件",
		},
		"zh-Hant": {
			"Previous changed file": "上一個有變更的檔案", "Next changed file": "下一個有變更的檔案",
			"Go to the previous changed file (Alt+K)": "前往上一個有變更的檔案 (Alt+K)",
			"Go to the next changed file (Alt+J)":     "前往下一個有變更的檔案 (Alt+J)",
			"Go to the previous changed file":         "前往上一個有變更的檔案", "Go to the next changed file": "前往下一個有變更的檔案",
		},
		"ja": {
			"Previous changed file": "変更のある前のファイル", "Next changed file": "変更のある次のファイル",
			"Go to the previous changed file (Alt+K)": "変更のある前のファイルへ移動 (Alt+K)",
			"Go to the next changed file (Alt+J)":     "変更のある次のファイルへ移動 (Alt+J)",
			"Go to the previous changed file":         "変更のある前のファイルへ移動", "Go to the next changed file": "変更のある次のファイルへ移動",
		},
		"es": {
			"Previous changed file": "Archivo anterior con cambios", "Next changed file": "Archivo siguiente con cambios",
			"Go to the previous changed file (Alt+K)": "Ir al archivo anterior con cambios (Alt+K)",
			"Go to the next changed file (Alt+J)":     "Ir al archivo siguiente con cambios (Alt+J)",
			"Go to the previous changed file":         "Ir al archivo anterior con cambios", "Go to the next changed file": "Ir al archivo siguiente con cambios",
		},
		"fr": {
			"Previous changed file": "Fichier précédent avec modifications", "Next changed file": "Fichier suivant avec modifications",
			"Go to the previous changed file (Alt+K)": "Aller au fichier précédent avec modifications (Alt+K)",
			"Go to the next changed file (Alt+J)":     "Aller au fichier suivant avec modifications (Alt+J)",
			"Go to the previous changed file":         "Aller au fichier précédent avec modifications", "Go to the next changed file": "Aller au fichier suivant avec modifications",
		},
	}
}

func addChangesWords(all catalogSet) {
	catalogs := map[string]map[string]string{"zh-Hans": all["zh-Hans"], "zh-Hant": all["zh-Hant"], "ja": all["ja"], "es": all["es"], "fr": all["fr"]}
	for language, additions := range changeWorkflowTranslations() {
		for english, translated := range additions {
			catalogs[language][english] = translated
		}
	}
}

func init() { register(addChangesWords) }
