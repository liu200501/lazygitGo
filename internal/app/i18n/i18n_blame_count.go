package i18n

// The blame card counts a commit's files on its own, apart from the card.
func blameCountTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"Counting files": "正在统计文件", "Counting files…": "正在统计文件…", "Too many to count": "数量太多，无法统计", "Only the first %d files are listed, and their lines are not counted.": "只列出前 %d 个文件，不计算行数。"},
		"zh-Hant": {"Counting files": "正在統計檔案", "Counting files…": "正在統計檔案…", "Too many to count": "數量太多，無法統計", "Only the first %d files are listed, and their lines are not counted.": "只列出前 %d 個檔案，不計算行數。"},
		"ja":      {"Counting files": "ファイルを数えています", "Counting files…": "ファイルを数えています…", "Too many to count": "多すぎて数えられません", "Only the first %d files are listed, and their lines are not counted.": "最初の %d 個のファイルのみ表示し、行数は計算しません。"},
		"es":      {"Counting files": "Contando archivos", "Counting files…": "Contando archivos…", "Too many to count": "Demasiados para contar", "Only the first %d files are listed, and their lines are not counted.": "Solo se muestran los primeros %d archivos, y no se cuentan sus líneas."},
		"fr":      {"Counting files": "Comptage des fichiers", "Counting files…": "Comptage des fichiers…", "Too many to count": "Trop nombreux pour être comptés", "Only the first %d files are listed, and their lines are not counted.": "Seuls les %d premiers fichiers sont listés, et leurs lignes ne sont pas comptées."},
	}
}

func addBlameCountWords(all catalogSet) {
	for language, additions := range blameCountTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addBlameCountWords) }
