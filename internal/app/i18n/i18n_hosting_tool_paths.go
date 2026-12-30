package i18n

// The gh/glab path dialog.
func hostingToolPathTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Not found":                  "未找到",
			"The file is not executable": "文件不可执行",
			"Cannot be used":             "无法使用",
			"Pull requests are reloading with the new paths.": "正在使用新路径重新加载拉取请求。",
			"Save and reload": "保存并重新加载",
		},
		"zh-Hant": {
			"Not found":                  "找不到",
			"The file is not executable": "檔案無法執行",
			"Cannot be used":             "無法使用",
			"Pull requests are reloading with the new paths.": "正在以新路徑重新載入拉取請求。",
			"Save and reload": "儲存並重新載入",
		},
		"ja": {
			"Not found":                  "見つかりません",
			"The file is not executable": "ファイルが実行可能ではありません",
			"Cannot be used":             "使用できません",
			"Pull requests are reloading with the new paths.": "新しいパスでプルリクエストを再読み込みしています。",
			"Save and reload": "保存して再読み込み",
		},
		"es": {
			"Not found":                  "No encontrado",
			"The file is not executable": "El archivo no es ejecutable",
			"Cannot be used":             "No se puede usar",
			"Pull requests are reloading with the new paths.": "Las pull requests se están recargando con las nuevas rutas.",
			"Save and reload": "Guardar y recargar",
		},
		"fr": {
			"Not found":                  "Introuvable",
			"The file is not executable": "Le fichier n’est pas exécutable",
			"Cannot be used":             "Inutilisable",
			"Pull requests are reloading with the new paths.": "Les pull requests se rechargent avec les nouveaux chemins.",
			"Save and reload": "Enregistrer et recharger",
		},
	}
}

func addHostingToolPathsWords(all catalogSet) {
	for language, entries := range hostingToolPathTranslations() {
		for english, translated := range entries {
			all[language][english] = translated
		}
	}
}

func init() { register(addHostingToolPathsWords) }
