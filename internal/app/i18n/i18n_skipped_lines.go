package i18n

// A commit with too many files has no line counts, and says why.
func skippedLinesTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"Lines not counted": "未统计行数", "This commit changes more than %d files, so its added and deleted lines are not counted.": "此提交更改的文件超过 %d 个，因此不统计新增和删除的行数。", "The lines of %s are not counted": "未统计 %s 的行数"},
		"zh-Hant": {"Lines not counted": "未統計行數", "This commit changes more than %d files, so its added and deleted lines are not counted.": "此提交變更的檔案超過 %d 個，因此不統計新增與刪除的行數。", "The lines of %s are not counted": "未統計 %s 的行數"},
		"ja":      {"Lines not counted": "行数は計算していません", "This commit changes more than %d files, so its added and deleted lines are not counted.": "このコミットは %d 個を超えるファイルを変更しているため、追加・削除された行数は計算しません。", "The lines of %s are not counted": "%s の行数は計算していません"},
		"es":      {"Lines not counted": "Líneas sin contar", "This commit changes more than %d files, so its added and deleted lines are not counted.": "Este commit cambia más de %d archivos, por lo que no se cuentan sus líneas añadidas y eliminadas.", "The lines of %s are not counted": "No se cuentan las líneas de %s"},
		"fr":      {"Lines not counted": "Lignes non comptées", "This commit changes more than %d files, so its added and deleted lines are not counted.": "Ce commit modifie plus de %d fichiers : ses lignes ajoutées et supprimées ne sont pas comptées.", "The lines of %s are not counted": "Les lignes de %s ne sont pas comptées"},
	}
}

func addSkippedLinesWords(all catalogSet) {
	for language, additions := range skippedLinesTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addSkippedLinesWords) }
