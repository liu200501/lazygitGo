package i18n

// The notice that a repository could not be watched for outside changes.
func repositoryWatchTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Live updates are off": "实时更新已关闭",
			"Changes made in other apps appear every 10 seconds, or when you press F5.":                                                               "其他应用所做的更改会每 10 秒显示一次，按 F5 可立即显示。",
			"Changes made in other apps appear every 10 seconds, or when you press F5. Raising fs.inotify.max_user_watches may restore live updates.": "其他应用所做的更改会每 10 秒显示一次，按 F5 可立即显示。提高 fs.inotify.max_user_watches 可能恢复实时更新。",
		},
		"zh-Hant": {
			"Live updates are off": "即時更新已關閉",
			"Changes made in other apps appear every 10 seconds, or when you press F5.":                                                               "其他應用程式所做的變更會每 10 秒顯示一次，按 F5 可立即顯示。",
			"Changes made in other apps appear every 10 seconds, or when you press F5. Raising fs.inotify.max_user_watches may restore live updates.": "其他應用程式所做的變更會每 10 秒顯示一次，按 F5 可立即顯示。提高 fs.inotify.max_user_watches 可能恢復即時更新。",
		},
		"ja": {
			"Live updates are off": "リアルタイム更新はオフです",
			"Changes made in other apps appear every 10 seconds, or when you press F5.":                                                               "ほかのアプリによる変更は 10 秒ごと、または F5 キーを押すと表示されます。",
			"Changes made in other apps appear every 10 seconds, or when you press F5. Raising fs.inotify.max_user_watches may restore live updates.": "ほかのアプリによる変更は 10 秒ごと、または F5 キーを押すと表示されます。fs.inotify.max_user_watches を増やすと、リアルタイム更新が戻る可能性があります。",
		},
		"es": {
			"Live updates are off": "Las actualizaciones en vivo están desactivadas",
			"Changes made in other apps appear every 10 seconds, or when you press F5.":                                                               "Los cambios hechos en otras aplicaciones aparecen cada 10 segundos o al pulsar F5.",
			"Changes made in other apps appear every 10 seconds, or when you press F5. Raising fs.inotify.max_user_watches may restore live updates.": "Los cambios hechos en otras aplicaciones aparecen cada 10 segundos o al pulsar F5. Aumentar fs.inotify.max_user_watches puede restablecer las actualizaciones en vivo.",
		},
		"fr": {
			"Live updates are off": "Les mises à jour en direct sont désactivées",
			"Changes made in other apps appear every 10 seconds, or when you press F5.":                                                               "Les modifications faites dans d’autres applications apparaissent toutes les 10 secondes, ou quand vous appuyez sur F5.",
			"Changes made in other apps appear every 10 seconds, or when you press F5. Raising fs.inotify.max_user_watches may restore live updates.": "Les modifications faites dans d’autres applications apparaissent toutes les 10 secondes, ou quand vous appuyez sur F5. Augmenter fs.inotify.max_user_watches peut rétablir les mises à jour en direct.",
		},
	}
}

func addRepositoryWatchWords(all catalogSet) {
	for language, additions := range repositoryWatchTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addRepositoryWatchWords) }
