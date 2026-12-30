package i18n

func commandLogUpdateTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Git, hosting and custom commands run in this workspace, with what they printed.": "在此工作区运行的 Git 命令、托管平台命令和自定义命令，以及它们的输出。",
			"Stage, commit, fetch, push, or run a custom command to put it here.":             "暂存、提交、获取、推送或运行自定义命令后，相应记录会显示在这里。",
		},
		"zh-Hant": {
			"Git, hosting and custom commands run in this workspace, with what they printed.": "在此工作區執行的 Git 命令、託管平台命令和自訂命令，以及它們的輸出。",
			"Stage, commit, fetch, push, or run a custom command to put it here.":             "暫存、提交、擷取、推送或執行自訂命令後，相關記錄會顯示在這裡。",
		},
		"ja": {
			"Git, hosting and custom commands run in this workspace, with what they printed.": "このワークスペースで実行した Git、ホスティング、カスタムコマンドとその出力を一覧表示します。",
			"Stage, commit, fetch, push, or run a custom command to put it here.":             "ステージ、コミット、フェッチ、プッシュ、またはカスタムコマンドを実行すると、そのコマンドがここに表示されます。",
		},
		"es": {
			"Git, hosting and custom commands run in this workspace, with what they printed.": "Comandos de Git, de alojamiento y personalizados ejecutados en este espacio de trabajo, con su salida.",
			"Stage, commit, fetch, push, or run a custom command to put it here.":             "Prepara cambios, crea un commit, haz fetch o push, o ejecuta un comando personalizado para que aparezca aquí.",
		},
		"fr": {
			"Git, hosting and custom commands run in this workspace, with what they printed.": "Commandes Git, d’hébergement et personnalisées exécutées dans cet espace de travail, avec leur sortie.",
			"Stage, commit, fetch, push, or run a custom command to put it here.":             "Indexez, committez, récupérez, poussez ou exécutez une commande personnalisée pour l’afficher ici.",
		},
	}
}

func addCommandLogUpdateWords(all catalogSet) {
	for language, entries := range commandLogUpdateTranslations() {
		for english, translated := range entries {
			all[language][english] = translated
		}
	}
}

func init() { register(addCommandLogUpdateWords) }
