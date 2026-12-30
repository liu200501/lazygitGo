package i18n

// Stage All and Unstage All act on the files a search or a filter shows.
func filteredStageTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"Staged %d matching file%s": "已暂存 %d 个匹配的文件%s", "Unstaged %d matching file%s": "已取消暂存 %d 个匹配的文件%s",
			"Stage the files this filter shows": "暂存当前筛选显示的文件", "Unstage the files this filter shows": "取消暂存当前筛选显示的文件"},
		"zh-Hant": {"Staged %d matching file%s": "已暫存 %d 個符合的檔案%s", "Unstaged %d matching file%s": "已取消暫存 %d 個符合的檔案%s",
			"Stage the files this filter shows": "暫存目前篩選顯示的檔案", "Unstage the files this filter shows": "取消暫存目前篩選顯示的檔案"},
		"ja": {"Staged %d matching file%s": "一致する %d 件のファイル%sをステージしました", "Unstaged %d matching file%s": "一致する %d 件のファイル%sのステージを解除しました",
			"Stage the files this filter shows": "このフィルターで表示されているファイルをステージ", "Unstage the files this filter shows": "このフィルターで表示されているファイルのステージを解除"},
		"es": {"Staged %d matching file%s": "Preparados %d archivo%s del filtro", "Unstaged %d matching file%s": "Retirada del área de preparación completada: %d archivo%s del filtro",
			"Stage the files this filter shows": "Preparar los archivos que muestra este filtro", "Unstage the files this filter shows": "Quitar del área de preparación los archivos que muestra este filtro"},
		"fr": {"Staged %d matching file%s": "Indexé : %d fichier%s correspondant au filtre", "Unstaged %d matching file%s": "Retiré de l'index : %d fichier%s correspondant au filtre",
			"Stage the files this filter shows": "Indexer les fichiers affichés par ce filtre", "Unstage the files this filter shows": "Retirer de l'index les fichiers affichés par ce filtre"},
	}
}

func addFilteredStageWords(all catalogSet) {
	for language, additions := range filteredStageTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addFilteredStageWords) }
