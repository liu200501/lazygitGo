package i18n

// Strings of the push confirmation's note about other author addresses.
func lazygitParityPushTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"These commits are by other email addresses than the one in your Git configuration:": "这些提交使用了与你的 Git 配置不同的邮箱地址：", "and %d more": "以及另外 %d 个"},
		"zh-Hant": {"These commits are by other email addresses than the one in your Git configuration:": "這些提交使用了與你的 Git 設定不同的電子郵件位址：", "and %d more": "以及另外 %d 個"},
		"ja":      {"These commits are by other email addresses than the one in your Git configuration:": "これらのコミットは、Git の設定とは別のメールアドレスで作られています:", "and %d more": "ほか %d 件"},
		"es":      {"These commits are by other email addresses than the one in your Git configuration:": "Estos commits usan otros correos distintos del de tu configuración de Git:", "and %d more": "y %d más"},
		"fr":      {"These commits are by other email addresses than the one in your Git configuration:": "Ces commits utilisent d’autres adresses e-mail que celle de votre configuration Git :", "and %d more": "et %d autres"},
	}
}

func addLazygitParityPushWords(all catalogSet) {
	for language, additions := range lazygitParityPushTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			if _, taken := catalog[english]; !taken {
				catalog[english] = translated
			}
		}
	}
}

func init() { register(addLazygitParityPushWords) }

func addLazygitParityPushWords2(all catalogSet) {
	recreate := map[string][2]string{
		"zh-Hans": {"重建工作树", "此分支的工作树文件夹已不存在。将删除旧的工作树记录，并在原位置重新检出该分支。"},
		"zh-Hant": {"重建工作樹", "此分支的工作樹資料夾已不存在。將刪除舊的工作樹記錄，並在原位置重新簽出該分支。"},
		"ja":      {"ワークツリーを再作成", "このブランチのワークツリーのフォルダがありません。古いワークツリーの記録を削除し、同じ場所にブランチを再びチェックアウトします。"},
		"ko":      {"워크트리 다시 만들기", "이 브랜치의 워크트리 폴더가 없습니다. 이전 워크트리 기록을 삭제하고 같은 위치에 브랜치를 다시 체크아웃합니다."},
		"es":      {"Recrear worktree", "La carpeta del worktree de esta rama ya no existe. Se quitará el registro anterior y la rama se activará de nuevo en el mismo lugar."},
		"fr":      {"Recréer le worktree", "Le dossier du worktree de cette branche n'existe plus. L'ancien enregistrement sera supprimé et la branche sera extraite à nouveau au même endroit."},
	}
	for language, p := range recreate {
		all[language]["Recreate worktree"] = p[0]
		all[language]["The folder of this branch's worktree is gone. This removes the old worktree record and checks the branch out there again."] = p[1]
	}
}

func init() { register(addLazygitParityPushWords2) }

func addLazygitParityPushWords3(all catalogSet) {
	pairs := map[string][2]string{
		"zh-Hans": {"在新工作树中打开", "在单独的工作树文件夹中检出此分支"},
		"zh-Hant": {"在新工作樹中開啟", "在獨立的工作樹資料夾中簽出此分支"},
		"ja":      {"新しいワークツリーで開く", "このブランチを別のワークツリーフォルダにチェックアウトします"},
		"es":      {"Abrir en un nuevo worktree", "Activa esta rama en una carpeta de worktree aparte"},
		"fr":      {"Ouvrir dans un nouveau worktree", "Extrait cette branche dans un dossier de worktree séparé"},
	}
	for language, p := range pairs {
		all[language]["Open in new worktree"] = p[0]
		all[language]["Check this branch out in a separate worktree folder"] = p[1]
	}
}

func init() { register(addLazygitParityPushWords3) }
