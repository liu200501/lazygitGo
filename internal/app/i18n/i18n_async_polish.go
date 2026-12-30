package i18n

func asyncCommandPolishTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"The command did not stop in time; shutdown reached its wait limit.": "命令未能及时停止，关闭过程的等待时间已达上限。",
			"A command is already running":                                       "已有命令正在运行",
			"Wait for the current operation to finish, then try again.":          "请等待当前操作完成后再试。",
		},
		"zh-Hant": {
			"The command did not stop in time; shutdown reached its wait limit.": "命令未能及時停止，關閉作業的等待時間已達上限。",
			"A command is already running":                                       "已有命令正在執行",
			"Wait for the current operation to finish, then try again.":          "請等待目前操作完成後再試。",
		},
		"ja": {
			"The command did not stop in time; shutdown reached its wait limit.": "コマンドが時間内に停止しなかったため、シャットダウン処理の待機時間が上限に達しました。",
			"A command is already running":                                       "コマンドはすでに実行中です",
			"Wait for the current operation to finish, then try again.":          "現在の操作が完了してから、もう一度試してください。",
		},
		"es": {
			"The command did not stop in time; shutdown reached its wait limit.": "El comando no se detuvo a tiempo; el cierre alcanzó el tiempo máximo de espera.",
			"A command is already running":                                       "Ya hay un comando en ejecución",
			"Wait for the current operation to finish, then try again.":          "Espera a que termine la operación actual y vuelve a intentarlo.",
		},
		"fr": {
			"The command did not stop in time; shutdown reached its wait limit.": "La commande ne s’est pas arrêtée à temps ; le délai d’attente maximal de la fermeture a été atteint.",
			"A command is already running":                                       "Une commande est déjà en cours d’exécution",
			"Wait for the current operation to finish, then try again.":          "Attendez la fin de l’opération actuelle, puis réessayez.",
		},
	}
}

func addAsyncPolishWords(all catalogSet) {
	for language, entries := range asyncCommandPolishTranslations() {
		for english, translated := range entries {
			all[language][english] = translated
		}
	}
}

func init() { register(addAsyncPolishWords) }
