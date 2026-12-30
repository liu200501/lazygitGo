package i18n

// The blame card waits for a click before listing the files of a commit.
func blameLargeTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"This commit changes %d files.": "此提交更改了 %d 个文件。", "Show changed files": "显示更改的文件", "Loading changed files": "正在加载更改的文件", "Loading changed files…": "正在加载更改的文件…", "Only the first %d of %d files are listed, and their lines are not counted.": "共 %[2]d 个文件，只列出前 %[1]d 个，不计算行数。", "Files are listed only when you ask.": "仅在你要求时才列出文件。"},
		"zh-Hant": {"This commit changes %d files.": "此提交變更了 %d 個檔案。", "Show changed files": "顯示變更的檔案", "Loading changed files": "正在載入變更的檔案", "Loading changed files…": "正在載入變更的檔案…", "Only the first %d of %d files are listed, and their lines are not counted.": "共 %[2]d 個檔案，只列出前 %[1]d 個，不計算行數。", "Files are listed only when you ask.": "僅在你要求時才列出檔案。"},
		"ja":      {"This commit changes %d files.": "このコミットは %d 個のファイルを変更しています。", "Show changed files": "変更されたファイルを表示", "Loading changed files": "変更されたファイルを読み込み中", "Loading changed files…": "変更されたファイルを読み込み中…", "Only the first %d of %d files are listed, and their lines are not counted.": "全 %[2]d 個のうち最初の %[1]d 個のみ表示し、行数は計算しません。", "Files are listed only when you ask.": "ファイルは要求したときだけ表示されます。"},
		"es":      {"This commit changes %d files.": "Este commit cambia %d archivos.", "Show changed files": "Mostrar archivos cambiados", "Loading changed files": "Cargando archivos cambiados", "Loading changed files…": "Cargando archivos cambiados…", "Only the first %d of %d files are listed, and their lines are not counted.": "Solo se muestran los primeros %d de %d archivos, y no se cuentan sus líneas.", "Files are listed only when you ask.": "Los archivos se muestran solo cuando lo pides."},
		"fr":      {"This commit changes %d files.": "Ce commit modifie %d fichiers.", "Show changed files": "Afficher les fichiers modifiés", "Loading changed files": "Chargement des fichiers modifiés", "Loading changed files…": "Chargement des fichiers modifiés…", "Only the first %d of %d files are listed, and their lines are not counted.": "Seuls les %d premiers fichiers sur %d sont listés, et leurs lignes ne sont pas comptées.", "Files are listed only when you ask.": "Les fichiers ne sont listés que sur demande."},
	}
}

func addBlameLargeWords(all catalogSet) {
	for language, additions := range blameLargeTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addBlameLargeWords) }
