package i18n

// The memory details panel the status bar readout opens.
func memoryDetailsTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"Memory details": "内存详情", "This tab": "当前标签页", "Code files open": "已打开的代码文件", "Commits loaded": "已加载的提交", "Changed files listed": "已列出的更改文件", "Measure again": "重新测量", "Measuring…": "正在测量…", "Click for details.": "点击查看详情。"},
		"zh-Hant": {"Memory details": "記憶體詳細資料", "This tab": "目前分頁", "Code files open": "已開啟的程式碼檔案", "Commits loaded": "已載入的提交", "Changed files listed": "已列出的變更檔案", "Measure again": "重新測量", "Measuring…": "正在測量…", "Click for details.": "點擊查看詳細資料。"},
		"ja":      {"Memory details": "メモリの詳細", "This tab": "このタブ", "Code files open": "開いているコードファイル", "Commits loaded": "読み込み済みのコミット", "Changed files listed": "一覧表示した変更ファイル", "Measure again": "再計測", "Measuring…": "計測中…", "Click for details.": "クリックで詳細を表示します。"},
		"es":      {"Memory details": "Detalles de memoria", "This tab": "Esta pestaña", "Code files open": "Archivos de código abiertos", "Commits loaded": "Commits cargados", "Changed files listed": "Archivos cambiados listados", "Measure again": "Medir de nuevo", "Measuring…": "Midiendo…", "Click for details.": "Haz clic para ver los detalles."},
		"fr":      {"Memory details": "Détails de la mémoire", "This tab": "Cet onglet", "Code files open": "Fichiers de code ouverts", "Commits loaded": "Commits chargés", "Changed files listed": "Fichiers modifiés listés", "Measure again": "Mesurer à nouveau", "Measuring…": "Mesure en cours…", "Click for details.": "Cliquez pour voir les détails."},
	}
}

func addMemoryDetailsWords(all catalogSet) {
	for language, additions := range memoryDetailsTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addMemoryDetailsWords) }
