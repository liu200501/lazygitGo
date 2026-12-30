package i18n

// Force delete removes a local branch even when its commits are not merged.
func forceDeleteBranchTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Force delete branch":     "强制删除分支",
			"Force Delete Branch":     "强制删除分支",
			"Force delete branch %s?": "强制删除分支 %s？",
			"Force delete":            "强制删除",
			"Force deleted branch %s": "已强制删除分支 %s",
			"Commits that are not merged into HEAD or its upstream are discarded with the branch.": "尚未合并到 HEAD 或其上游的提交会随分支一起丢弃。",
		},
		"zh-Hant": {
			"Force delete branch":     "強制刪除分支",
			"Force Delete Branch":     "強制刪除分支",
			"Force delete branch %s?": "強制刪除分支 %s？",
			"Force delete":            "強制刪除",
			"Force deleted branch %s": "已強制刪除分支 %s",
			"Commits that are not merged into HEAD or its upstream are discarded with the branch.": "尚未合併到 HEAD 或其上游的提交會隨分支一起捨棄。",
		},
		"ja": {
			"Force delete branch":     "ブランチを強制削除",
			"Force Delete Branch":     "ブランチを強制削除",
			"Force delete branch %s?": "ブランチ %s を強制削除しますか？",
			"Force delete":            "強制削除",
			"Force deleted branch %s": "ブランチ %s を強制削除しました",
			"Commits that are not merged into HEAD or its upstream are discarded with the branch.": "HEAD またはその上流にマージされていないコミットは、ブランチとともに破棄されます。",
		},
		"es": {
			"Force delete branch":     "Forzar eliminación de la rama",
			"Force Delete Branch":     "Forzar eliminación de la rama",
			"Force delete branch %s?": "¿Forzar la eliminación de la rama %s?",
			"Force delete":            "Forzar eliminación",
			"Force deleted branch %s": "Se forzó la eliminación de la rama %s",
			"Commits that are not merged into HEAD or its upstream are discarded with the branch.": "Los commits que no están fusionados en HEAD ni en su upstream se descartan junto con la rama.",
		},
		"fr": {
			"Force delete branch":     "Forcer la suppression de la branche",
			"Force Delete Branch":     "Forcer la suppression de la branche",
			"Force delete branch %s?": "Forcer la suppression de la branche %s ?",
			"Force delete":            "Forcer la suppression",
			"Force deleted branch %s": "Suppression forcée de la branche %s",
			"Commits that are not merged into HEAD or its upstream are discarded with the branch.": "Les commits non fusionnés dans HEAD ou son amont sont abandonnés avec la branche.",
		},
	}
}

func addForceDeleteBranchWords(all catalogSet) {
	for language, additions := range forceDeleteBranchTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addForceDeleteBranchWords) }
