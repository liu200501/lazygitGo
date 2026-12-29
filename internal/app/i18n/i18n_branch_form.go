package i18n

// The switch of the Create Branch dialog, in the order zh-Hans, zh-Hant, ja,
// ko, es, fr.
func addBranchFormWords(all catalogSet) {
	words := map[string][6]string{
		"Check out the new branch":                                      {"创建后检出新分支", "建立後簽出新分支", "作成後に新しいブランチをチェックアウトする", "만든 뒤 새 브랜치 체크아웃", "Cambiar a la nueva rama", "Basculer sur la nouvelle branche"},
		"You stay on the current branch, and your files do not change.": {"仅创建新分支，您仍留在当前分支，文件保持不变。", "僅建立新分支，您仍留在目前的分支，檔案保持不變。", "現在のブランチにとどまり、ファイルは変わりません。", "현재 브랜치에 그대로 머물며 파일은 바뀌지 않습니다.", "Sigues en la rama actual y tus archivos no cambian.", "Vous restez sur la branche actuelle et vos fichiers ne changent pas."},
	}
	for i, language := range [...]string{"zh-Hans", "zh-Hant", "ja", "ko", "es", "fr"} {
		for english, translated := range words {
			all[language][english] = translated[i]
		}
	}
}

func init() { register(addBranchFormWords) }
