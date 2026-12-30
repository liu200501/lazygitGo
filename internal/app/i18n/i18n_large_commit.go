package i18n

// The info badge of a commit too big to count the lines of.
func largeCommitTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"This commit changes %d files. The diff is too big to calculate, so their lines are not shown.": "此提交更改了 %d 个文件。差异太大，无法计算，因此不显示行数。", "Count the lines of all %d files": "统计全部 %d 个文件的行数", "Lines are never counted for a commit of more than %d files.": "更改超过 %d 个文件的提交不会统计行数。"},
		"zh-Hant": {"This commit changes %d files. The diff is too big to calculate, so their lines are not shown.": "此提交變更了 %d 個檔案。差異太大，無法計算，因此不顯示行數。", "Count the lines of all %d files": "統計全部 %d 個檔案的行數", "Lines are never counted for a commit of more than %d files.": "變更超過 %d 個檔案的提交不會統計行數。"},
		"ja":      {"This commit changes %d files. The diff is too big to calculate, so their lines are not shown.": "このコミットは %d 個のファイルを変更しています。差分が大きすぎて計算できないため、行数は表示しません。", "Count the lines of all %d files": "全 %d ファイルの行数を集計", "Lines are never counted for a commit of more than %d files.": "%d 個を超えるファイルを変更するコミットの行数は計算しません。"},
		"es":      {"This commit changes %d files. The diff is too big to calculate, so their lines are not shown.": "Este commit cambia %d archivos. El diff es demasiado grande para calcularlo, así que no se muestran sus líneas.", "Count the lines of all %d files": "Contar las líneas de los %d archivos", "Lines are never counted for a commit of more than %d files.": "Nunca se cuentan las líneas de un commit de más de %d archivos."},
		"fr":      {"This commit changes %d files. The diff is too big to calculate, so their lines are not shown.": "Ce commit modifie %d fichiers. Le diff est trop gros pour être calculé : leurs lignes ne sont pas affichées.", "Count the lines of all %d files": "Compter les lignes des %d fichiers", "Lines are never counted for a commit of more than %d files.": "Les lignes d'un commit de plus de %d fichiers ne sont jamais comptées."},
	}
}

func addLargeCommitWords(all catalogSet) {
	for language, additions := range largeCommitTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addLargeCommitWords) }
