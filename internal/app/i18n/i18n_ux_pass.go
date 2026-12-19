package i18n

// Wording added with the filter indicators and the clearer bulk actions.
var uxPassTranslations = map[string]map[string]string{
	"zh-Hans": {
		"%d of %d changed files match the search or filters":                        "%d / %d 个已更改文件符合搜索或筛选",
		"Showing the commits of every branch. Filter by branch to narrow the list.": "正在显示所有分支的提交。按分支筛选可缩小列表。",
		"Stage matching changes":                                      "暂存匹配的更改",
		"Unstage matching changes":                                    "取消暂存匹配的更改",
		"Discard every change, including the files this filter hides": "丢弃所有更改，包括被当前筛选隐藏的文件",
	},
	"zh-Hant": {
		"%d of %d changed files match the search or filters":                        "%d / %d 個已變更檔案符合搜尋或篩選",
		"Showing the commits of every branch. Filter by branch to narrow the list.": "正在顯示所有分支的提交。依分支篩選可縮小清單。",
		"Stage matching changes":                                      "暫存符合的變更",
		"Unstage matching changes":                                    "取消暫存符合的變更",
		"Discard every change, including the files this filter hides": "捨棄所有變更，包括被目前篩選隱藏的檔案",
	},
	"ja": {
		"%d of %d changed files match the search or filters":                        "変更ファイル %d / %d 件が検索またはフィルターに一致",
		"Showing the commits of every branch. Filter by branch to narrow the list.": "すべてのブランチのコミットを表示中です。ブランチで絞り込めます。",
		"Stage matching changes":                                      "一致する変更をステージ",
		"Unstage matching changes":                                    "一致する変更のステージを解除",
		"Discard every change, including the files this filter hides": "フィルターで隠れているファイルも含め、すべての変更を破棄",
	},
	"es": {
		"%d of %d changed files match the search or filters":                        "%d de %d archivos modificados coinciden con la búsqueda o los filtros",
		"Showing the commits of every branch. Filter by branch to narrow the list.": "Se muestran los commits de todas las ramas. Filtra por rama para acotar la lista.",
		"Stage matching changes":                                      "Preparar los cambios coincidentes",
		"Unstage matching changes":                                    "Quitar del área de preparación los cambios que coincidan",
		"Discard every change, including the files this filter hides": "Descartar todos los cambios, incluidos los archivos que oculta este filtro",
	},
	"fr": {
		"%d of %d changed files match the search or filters":                        "%d fichiers modifiés sur %d correspondent à la recherche ou aux filtres",
		"Showing the commits of every branch. Filter by branch to narrow the list.": "Les commits de toutes les branches sont affichés. Filtrez par branche pour réduire la liste.",
		"Stage matching changes":                                      "Indexer les changements correspondants",
		"Unstage matching changes":                                    "Retirer de l'index les changements correspondants",
		"Discard every change, including the files this filter hides": "Abandonner tous les changements, y compris les fichiers masqués par ce filtre",
	},
}

func init() {
	for language, additions := range uxPassTranslations {
		catalog := Translations[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}
