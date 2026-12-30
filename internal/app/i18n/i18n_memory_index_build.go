package i18n

// The part of the memory details panel that only shows while a tab is building
// its code search index.
func memoryIndexBuildTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Shown only while the index is being built. When it finishes this memory is freed and given back to the system, and this section disappears.": "仅在构建索引期间显示。构建结束后，这部分内存会被释放并归还系统，此区域随之消失。",
			"Search index build (temporary)": "搜索索引构建（临时）",
			"Held by the build":              "构建索引占用",
			"What building this tab's code search index holds on top of what the tab held before it began. Estimated from the Go heap.": "为此标签页构建代码搜索索引所额外占用的内存，根据 Go 堆的变化估算。",
			"Files processed": "已处理文件",
		},
		"zh-Hant": {
			"Shown only while the index is being built. When it finishes this memory is freed and given back to the system, and this section disappears.": "僅在建置索引期間顯示。建置結束後，這部分記憶體會被釋放並歸還系統，此區域隨之消失。",
			"Search index build (temporary)": "搜尋索引建置（暫時）",
			"Held by the build":              "建置索引佔用",
			"What building this tab's code search index holds on top of what the tab held before it began. Estimated from the Go heap.": "為此分頁建置程式碼搜尋索引所額外佔用的記憶體，依 Go 堆積的變化估算。",
			"Files processed": "已處理檔案",
		},
		"ja": {
			"Shown only while the index is being built. When it finishes this memory is freed and given back to the system, and this section disappears.": "インデックスの構築中だけ表示されます。完了するとこのメモリは解放されてシステムに返され、この欄は消えます。",
			"Search index build (temporary)": "検索インデックスの構築（一時的）",
			"Held by the build":              "インデックス作成時の使用量",
			"What building this tab's code search index holds on top of what the tab held before it began. Estimated from the Go heap.": "このタブのコード検索インデックスの構築で増えたメモリ使用量です。Go ヒープの変化から推定しています。",
			"Files processed": "処理済みファイル",
		},
		"es": {
			"Shown only while the index is being built. When it finishes this memory is freed and given back to the system, and this section disappears.": "Solo se muestra mientras se construye el índice. Al terminar, esta memoria se libera y se devuelve al sistema, y esta sección desaparece.",
			"Search index build (temporary)": "Construcción del índice de búsqueda (temporal)",
			"Held by the build":              "Memoria usada al crear el índice",
			"What building this tab's code search index holds on top of what the tab held before it began. Estimated from the Go heap.": "Memoria adicional utilizada para crear el índice de búsqueda de código de esta pestaña, estimada a partir de la variación del heap de Go.",
			"Files processed": "Archivos procesados",
		},
		"fr": {
			"Shown only while the index is being built. When it finishes this memory is freed and given back to the system, and this section disappears.": "Affichée uniquement pendant la construction de l'index. À la fin, cette mémoire est libérée et rendue au système, et cette section disparaît.",
			"Search index build (temporary)": "Construction de l'index de recherche (temporaire)",
			"Held by the build":              "Mémoire utilisée pour créer l’index",
			"What building this tab's code search index holds on top of what the tab held before it began. Estimated from the Go heap.": "Mémoire supplémentaire utilisée pour créer l’index de recherche de code de cet onglet, estimée à partir de la variation du tas Go.",
			"Files processed": "Fichiers traités",
		},
	}
}

func addMemoryIndexBuildWords(all catalogSet) {
	for language, additions := range memoryIndexBuildTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addMemoryIndexBuildWords) }
