package i18n

// The tooltip on the status bar's "Working…" says what is running.
func workingTipTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Working in the background": "正在后台处理",
			"Running for %s.":           "已运行 %s。",
			"No command is running at this moment. The app is preparing the next step or reading the result.": "此刻没有正在运行的命令。应用正在准备下一步或读取结果。",
			"Commands running now:":                           "正在运行的命令：",
			"Open the command log (Ctrl+L) for their output.": "打开命令日志（Ctrl+L）查看它们的输出。",
		},
		"zh-Hant": {
			"Working in the background": "正在背景處理",
			"Running for %s.":           "已執行 %s。",
			"No command is running at this moment. The app is preparing the next step or reading the result.": "此刻沒有正在執行的命令。應用程式正在準備下一步或讀取結果。",
			"Commands running now:":                           "正在執行的命令：",
			"Open the command log (Ctrl+L) for their output.": "開啟命令日誌（Ctrl+L）查看它們的輸出。",
		},
		"ja": {
			"Working in the background": "バックグラウンドで処理中",
			"Running for %s.":           "%s 実行中です。",
			"No command is running at this moment. The app is preparing the next step or reading the result.": "現在実行中のコマンドはありません。次の手順の準備か、結果の読み取り中です。",
			"Commands running now:":                           "実行中のコマンド：",
			"Open the command log (Ctrl+L) for their output.": "出力はコマンドログ（Ctrl+L）で確認できます。",
		},
		"es": {
			"Working in the background": "Trabajando en segundo plano",
			"Running for %s.":           "En ejecución desde hace %s.",
			"No command is running at this moment. The app is preparing the next step or reading the result.": "Ahora no se está ejecutando ningún comando. La aplicación prepara el siguiente paso o lee el resultado.",
			"Commands running now:":                           "Comandos en ejecución:",
			"Open the command log (Ctrl+L) for their output.": "Abre el registro de comandos (Ctrl+L) para ver su salida.",
		},
		"fr": {
			"Working in the background": "Travail en arrière-plan",
			"Running for %s.":           "En cours depuis %s.",
			"No command is running at this moment. The app is preparing the next step or reading the result.": "Aucune commande ne s'exécute en ce moment. L'application prépare l'étape suivante ou lit le résultat.",
			"Commands running now:":                           "Commandes en cours :",
			"Open the command log (Ctrl+L) for their output.": "Ouvrez le journal des commandes (Ctrl+L) pour voir leur sortie.",
		},
	}
}

func addWorkingTipWords(all catalogSet) {
	for language, additions := range workingTipTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addWorkingTipWords) }
