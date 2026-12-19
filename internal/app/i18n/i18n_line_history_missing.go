package i18n

// Why a line history on another branch has nothing to show.
var lineHistoryMissingTranslations = []struct {
	English, ZhHans, ZhHant, Japanese, Spanish, French string
}{
	{"No file %s was found on %s.", "没有找到文件 %[1]s（分支 %[2]s）。", "沒有找到檔案 %[1]s（分支 %[2]s）。",
		"%[2]s にはファイル %[1]s が見つかりませんでした。", "No se encontró el archivo %s en %s.", "Aucun fichier %s trouvé sur %s."},
	{"%s has fewer than %d lines.", "%s 不足 %d 行。", "%s 不足 %d 行。", "%s は %d 行に満たないファイルです。",
		"%s tiene menos de %d líneas.", "%s compte moins de %d lignes."},
	{"No branch or commit named %s was found.", "没有找到名为 %s 的分支或提交。", "沒有找到名為 %s 的分支或提交。",
		"%s という名前のブランチやコミットは見つかりませんでした。", "No se encontró ninguna rama ni commit llamado %s.",
		"Aucune branche ni aucun commit nommé %s."},
}

func init() {
	for _, entry := range lineHistoryMissingTranslations {
		Translations["zh-Hans"][entry.English] = entry.ZhHans
		Translations["zh-Hant"][entry.English] = entry.ZhHant
		Translations["ja"][entry.English] = entry.Japanese
		Translations["es"][entry.English] = entry.Spanish
		Translations["fr"][entry.English] = entry.French
	}
}
