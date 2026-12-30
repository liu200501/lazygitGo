package i18n

// languageServerStopTranslations covers the controls that start and stop language
// servers and their line in the memory details.
func languageServerStopTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Stop %s?": "要停止 %s 吗？",
			"Code intelligence (hover, go to definition, completion, diagnostics) stops until you start them again from the Language servers icon in the Code toolbar. Your files are not changed.": "代码智能功能（悬停提示、转到定义、补全、诊断）将暂停，直到你从代码工具栏的“语言服务器”图标重新启动。你的文件不会被更改。",
			"Stopped":                              "已停止",
			"Start":                                "启动",
			"Stop":                                 "停止",
			"Language servers (not counted above)": "语言服务器（不计入上方）",
			"Memory held by the language servers the app started. It belongs to them, not to the app, and is left out of the status bar. Click to stop them.": "应用启动的语言服务器所占用的内存。它属于这些服务器而非应用本身，不计入状态栏。点击即可停止它们。",
		},
		"zh-Hant": {
			"Stop %s?": "要停止 %s 嗎？",
			"Code intelligence (hover, go to definition, completion, diagnostics) stops until you start them again from the Language servers icon in the Code toolbar. Your files are not changed.": "在你從程式碼工具列的「語言伺服器」圖示重新啟動之前，程式碼智慧功能（暫留提示、前往定義、自動完成、診斷）將停止。你的檔案不會被變更。",
			"Stopped":                              "已停止",
			"Start":                                "啟動",
			"Stop":                                 "停止",
			"Language servers (not counted above)": "語言伺服器（不計入上方）",
			"Memory held by the language servers the app started. It belongs to them, not to the app, and is left out of the status bar. Click to stop them.": "應用程式啟動的語言伺服器所佔用的記憶體。它屬於這些伺服器而非應用程式本身，不計入狀態列。按一下即可停止它們。",
		},
		"ja": {
			"Stop %s?": "%s を停止しますか？",
			"Code intelligence (hover, go to definition, completion, diagnostics) stops until you start them again from the Language servers icon in the Code toolbar. Your files are not changed.": "コードツールバーの「言語サーバー」アイコンから再び起動するまで、コードインテリジェンス（ホバー、定義へ移動、補完、診断）は停止します。ファイルは変更されません。",
			"Stopped":                              "停止中",
			"Start":                                "起動",
			"Stop":                                 "停止",
			"Language servers (not counted above)": "言語サーバー（上には含まれません）",
			"Memory held by the language servers the app started. It belongs to them, not to the app, and is left out of the status bar. Click to stop them.": "アプリが起動した言語サーバーが使用しているメモリです。アプリ自体ではなくサーバーのものであり、ステータスバーには含まれません。クリックで停止します。",
		},
		"es": {
			"Stop %s?": "¿Detener %s?",
			"Code intelligence (hover, go to definition, completion, diagnostics) stops until you start them again from the Language servers icon in the Code toolbar. Your files are not changed.": "La inteligencia de código (información al pasar el cursor, ir a la definición, autocompletado, diagnósticos) se detiene hasta que vuelvas a iniciarla desde el icono Servidores de lenguaje de la barra de código. Tus archivos no cambian.",
			"Stopped":                              "Detenido",
			"Start":                                "Iniciar",
			"Stop":                                 "Detener",
			"Language servers (not counted above)": "Servidores de lenguaje (no incluidos arriba)",
			"Memory held by the language servers the app started. It belongs to them, not to the app, and is left out of the status bar. Click to stop them.": "Memoria que ocupan los servidores de lenguaje que inició la aplicación. Les pertenece a ellos, no a la aplicación, y no se cuenta en la barra de estado. Haz clic para detenerlos.",
		},
		"fr": {
			"Stop %s?": "Arrêter %s ?",
			"Code intelligence (hover, go to definition, completion, diagnostics) stops until you start them again from the Language servers icon in the Code toolbar. Your files are not changed.": "L’intelligence du code (info-bulles, aller à la définition, complétion, diagnostics) est suspendue jusqu’à ce que vous la relanciez depuis l’icône Serveurs de langage de la barre Code. Vos fichiers ne sont pas modifiés.",
			"Stopped":                              "Arrêté",
			"Start":                                "Démarrer",
			"Stop":                                 "Arrêter",
			"Language servers (not counted above)": "Serveurs de langage (non comptés ci-dessus)",
			"Memory held by the language servers the app started. It belongs to them, not to the app, and is left out of the status bar. Click to stop them.": "Mémoire utilisée par les serveurs de langage lancés par l’application. Elle leur appartient, pas à l’application, et n’est pas comptée dans la barre d’état. Cliquez pour les arrêter.",
		},
	}
}

func addLanguageServerStopWords(all catalogSet) {
	for language, additions := range languageServerStopTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			if _, exists := catalog[english]; !exists {
				catalog[english] = translated
			}
		}
	}
}

func init() { register(addLanguageServerStopWords) }
