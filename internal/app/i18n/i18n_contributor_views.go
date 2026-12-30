package i18n

// The Overview's two views of its most active contributors, and the words on
// its cards and lists.
func contributorViewTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"Show contributors as cards": "以卡片显示贡献者", "Show contributors as a list": "以列表显示贡献者", "Top %d of %d active": "活跃的前 %d 人（共 %d 人）", "Rank #%d": "第 %d 名", "commits": "次提交", "commit": "次提交", "Branch health branches": "分支健康状况中的分支"},
		"zh-Hant": {"Show contributors as cards": "以卡片顯示貢獻者", "Show contributors as a list": "以清單顯示貢獻者", "Top %d of %d active": "活躍的前 %d 人（共 %d 人）", "Rank #%d": "第 %d 名", "commits": "次提交", "commit": "次提交", "Branch health branches": "分支健康狀況中的分支"},
		"ja":      {"Show contributors as cards": "コントリビューターをカードで表示", "Show contributors as a list": "コントリビューターをリストで表示", "Top %d of %d active": "アクティブな上位 %d 人（全 %d 人）", "Rank #%d": "%d 位", "commits": "コミット", "commit": "コミット", "Branch health branches": "ブランチの状態一覧"},
		"es":      {"Show contributors as cards": "Mostrar los colaboradores como tarjetas", "Show contributors as a list": "Mostrar los colaboradores como lista", "Top %d of %d active": "Los %d más activos de %d", "Rank #%d": "Puesto n.º %d", "commits": "commits", "commit": "commit", "Branch health branches": "Ramas del estado de ramas"},
		"fr":      {"Show contributors as cards": "Afficher les contributeurs en cartes", "Show contributors as a list": "Afficher les contributeurs en liste", "Top %d of %d active": "Les %d plus actifs sur %d", "Rank #%d": "Rang n° %d", "commits": "commits", "commit": "commit", "Branch health branches": "Branches de l’état des branches"},
	}
}

func addContributorViewsWords(all catalogSet) {
	for language, additions := range contributorViewTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addContributorViewsWords) }
