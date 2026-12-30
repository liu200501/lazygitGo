package i18n

// Auto-save of changed files in the Editor, and its Settings.
func autoSaveTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"Auto-save": "自动保存", "Saves a changed file by itself after a pause in typing. Turn it off to save only with the shortcut.": "停止输入一段时间后自动保存已修改的文件。关闭后只能用快捷键保存。",
			"Auto-save delay": "自动保存延迟", "Seconds without typing before the file is saved": "停止输入多少秒后保存文件", "Auto-save delay in seconds": "自动保存延迟（秒）", "sec": "秒"},
		"zh-Hant": {"Auto-save": "自動儲存", "Saves a changed file by itself after a pause in typing. Turn it off to save only with the shortcut.": "停止輸入一段時間後自動儲存已修改的檔案。關閉後只能用快速鍵儲存。",
			"Auto-save delay": "自動儲存延遲", "Seconds without typing before the file is saved": "停止輸入多少秒後儲存檔案", "Auto-save delay in seconds": "自動儲存延遲（秒）", "sec": "秒"},
		"ja": {"Auto-save": "自動保存", "Saves a changed file by itself after a pause in typing. Turn it off to save only with the shortcut.": "入力が止まってしばらくすると、変更したファイルを自動で保存します。オフにするとショートカットでのみ保存されます。",
			"Auto-save delay": "自動保存までの時間", "Seconds without typing before the file is saved": "入力が止まってからファイルを保存するまでの秒数", "Auto-save delay in seconds": "自動保存までの秒数", "sec": "秒"},
		"ko": {"Auto-save": "자동 저장", "Saves a changed file by itself after a pause in typing. Turn it off to save only with the shortcut.": "입력을 멈추고 잠시 후 변경된 파일을 자동으로 저장합니다. 끄면 단축키로만 저장됩니다.",
			"Auto-save delay": "자동 저장 지연 시간", "Seconds without typing before the file is saved": "입력을 멈춘 뒤 파일을 저장하기까지의 초", "Auto-save delay in seconds": "자동 저장 지연 시간(초)", "sec": "초"},
		"es": {"Auto-save": "Guardado automático", "Saves a changed file by itself after a pause in typing. Turn it off to save only with the shortcut.": "Guarda un archivo modificado por sí solo tras una pausa al escribir. Desactívalo para guardar solo con el atajo.",
			"Auto-save delay": "Retraso del guardado automático", "Seconds without typing before the file is saved": "Segundos sin escribir antes de guardar el archivo", "Auto-save delay in seconds": "Retraso del guardado automático en segundos", "sec": "s"},
		"fr": {"Auto-save": "Enregistrement automatique", "Saves a changed file by itself after a pause in typing. Turn it off to save only with the shortcut.": "Enregistre seul un fichier modifié après une pause dans la frappe. Désactivez-le pour n’enregistrer qu’avec le raccourci.",
			"Auto-save delay": "Délai d’enregistrement automatique", "Seconds without typing before the file is saved": "Secondes sans frappe avant l’enregistrement du fichier", "Auto-save delay in seconds": "Délai d’enregistrement automatique en secondes", "sec": "s"},
	}
}

func addAutoSaveWords(all catalogSet) {
	for language, additions := range autoSaveTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addAutoSaveWords) }
