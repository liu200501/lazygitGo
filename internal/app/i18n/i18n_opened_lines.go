package i18n

// A commit too big to count: its lines are counted for the files opened.
func openedLinesTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"Open a file to see its lines: they are counted as you go.": "打开文件即可查看其行数：边看边统计。", "%d files opened so far: +%d −%d": "已打开 %d 个文件：+%d −%d", "Lines of the %d files opened so far": "已打开的 %d 个文件的行数"},
		"zh-Hant": {"Open a file to see its lines: they are counted as you go.": "開啟檔案即可查看其行數：邊看邊統計。", "%d files opened so far: +%d −%d": "已開啟 %d 個檔案：+%d −%d", "Lines of the %d files opened so far": "已開啟的 %d 個檔案的行數"},
		"ja":      {"Open a file to see its lines: they are counted as you go.": "ファイルを開くとその行数が分かります。開くたびに数えます。", "%d files opened so far: +%d −%d": "これまでに開いた %d 個のファイル：+%d −%d", "Lines of the %d files opened so far": "これまでに開いた %d 個のファイルの行数"},
		"es":      {"Open a file to see its lines: they are counted as you go.": "Abre un archivo para ver sus líneas: se cuentan sobre la marcha.", "%d files opened so far: +%d −%d": "%d archivos abiertos hasta ahora: +%d −%d", "Lines of the %d files opened so far": "Líneas de los %d archivos abiertos hasta ahora"},
		"fr":      {"Open a file to see its lines: they are counted as you go.": "Ouvrez un fichier pour voir ses lignes : elles sont comptées au fur et à mesure.", "%d files opened so far: +%d −%d": "%d fichiers ouverts jusqu'ici : +%d −%d", "Lines of the %d files opened so far": "Lignes des %d fichiers ouverts jusqu'ici"},
	}
}

func addOpenedLinesWords(all catalogSet) {
	for language, additions := range openedLinesTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addOpenedLinesWords) }
