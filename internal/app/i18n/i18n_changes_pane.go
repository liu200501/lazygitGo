package i18n

// Messages of the Changes page (discarding one line, a diff the whitespace
// filter leaves empty) and a Custom Patch of one file.
func changesPaneTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Discard the selected line in %s?":                           "丢弃 %s 中所选的行？",
			"Only whitespace changed, and whitespace changes are hidden": "仅有空白改动，且空白改动已隐藏",
			"Custom Patch · 1 file":                                      "自定义补丁 · 1 个文件",
		},
		"zh-Hant": {
			"Discard the selected line in %s?":                           "捨棄 %s 中所選的行？",
			"Only whitespace changed, and whitespace changes are hidden": "僅有空白變更，且空白變更已隱藏",
			"Custom Patch · 1 file":                                      "自訂修補檔 · 1 個檔案",
		},
		"ja": {
			"Discard the selected line in %s?":                           "%s の選択した行を破棄しますか？",
			"Only whitespace changed, and whitespace changes are hidden": "空白のみの変更で、空白の変更は非表示です",
			"Custom Patch · 1 file":                                      "カスタムパッチ · 1 ファイル",
		},
		"es": {
			"Discard the selected line in %s?":                           "¿Descartar la línea seleccionada en %s?",
			"Only whitespace changed, and whitespace changes are hidden": "Solo cambiaron espacios en blanco, y esos cambios están ocultos",
			"Custom Patch · 1 file":                                      "Parche personalizado · 1 archivo",
		},
		"fr": {
			"Discard the selected line in %s?":                           "Abandonner la ligne sélectionnée dans %s ?",
			"Only whitespace changed, and whitespace changes are hidden": "Seuls des espaces ont changé, et ces changements sont masqués",
			"Custom Patch · 1 file":                                      "Patch personnalisé · 1 fichier",
		},
	}
}

func addChangesPaneWords(all catalogSet) {
	for language, additions := range changesPaneTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addChangesPaneWords) }
