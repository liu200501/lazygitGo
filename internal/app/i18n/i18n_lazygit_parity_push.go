package i18n

// Strings of the push confirmation's note about other author addresses.
var lazygitParityPushTranslations = map[string]map[string]string{
	"zh-Hans": {"These commits are by other email addresses than the one in your Git configuration:": "这些提交使用了与你的 Git 配置不同的邮箱地址：", "and %d more": "以及另外 %d 个"},
	"zh-Hant": {"These commits are by other email addresses than the one in your Git configuration:": "這些提交使用了與你的 Git 設定不同的電子郵件位址：", "and %d more": "以及另外 %d 個"},
	"ja":      {"These commits are by other email addresses than the one in your Git configuration:": "これらのコミットは、Git の設定とは別のメールアドレスで作られています:", "and %d more": "ほか %d 件"},
	"es":      {"These commits are by other email addresses than the one in your Git configuration:": "Estos commits usan otros correos distintos del de tu configuración de Git:", "and %d more": "y %d más"},
	"fr":      {"These commits are by other email addresses than the one in your Git configuration:": "Ces commits utilisent d’autres adresses e-mail que celle de votre configuration Git :", "and %d more": "et %d autres"},
}

func init() {
	for language, additions := range lazygitParityPushTranslations {
		catalog := Translations[language]
		for english, translated := range additions {
			if _, taken := catalog[english]; !taken {
				catalog[english] = translated
			}
		}
	}
}

func init() {
	pairs := map[string][2]string{
		"zh-Hans": {"在新工作树中打开", "在单独的工作树文件夹中检出此分支"},
		"zh-Hant": {"在新工作樹中開啟", "在獨立的工作樹資料夾中檢出此分支"},
		"ja":      {"新しいワークツリーで開く", "このブランチを別のワークツリーフォルダにチェックアウトします"},
		"es":      {"Abrir en un nuevo worktree", "Activa esta rama en una carpeta de worktree aparte"},
		"fr":      {"Ouvrir dans un nouveau worktree", "Extrait cette branche dans un dossier de worktree séparé"},
	}
	for language, p := range pairs {
		Translations[language]["Open in new worktree"] = p[0]
		Translations[language]["Check this branch out in a separate worktree folder"] = p[1]
	}
}
