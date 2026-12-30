package i18n

// The blame card lists a commit's files first and counts their lines after.
func blameCountsTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"Counting changed lines": "正在统计更改行数", "Counting changed lines…": "正在统计更改行数…", "Counting…": "统计中…"},
		"zh-Hant": {"Counting changed lines": "正在統計變更行數", "Counting changed lines…": "正在統計變更行數…", "Counting…": "統計中…"},
		"ja":      {"Counting changed lines": "変更行数を集計中", "Counting changed lines…": "変更行数を集計しています…", "Counting…": "集計中…"},
		"es":      {"Counting changed lines": "Contando líneas cambiadas", "Counting changed lines…": "Contando líneas cambiadas…", "Counting…": "Contando…"},
		"fr":      {"Counting changed lines": "Comptage des lignes modifiées", "Counting changed lines…": "Comptage des lignes modifiées…", "Counting…": "Comptage…"},
	}
}

func addBlameCountsWords(all catalogSet) {
	for language, additions := range blameCountsTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addBlameCountsWords) }
