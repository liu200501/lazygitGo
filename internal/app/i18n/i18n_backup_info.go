package i18n

// The info badge of the backup dialog.
func backupInfoTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"About this backup": "关于此备份",
			"About this branch": "关于此分支",
			"The branch is copied where it stands. Nothing is checked out and you stay on your current branch.":          "分支会按当前状态复制。不会检出任何内容，你仍停留在当前分支。",
			"The new branch starts at the commit you chose. Nothing is checked out and you stay on your current branch.": "新分支从你选择的提交开始。不会检出任何内容，你仍停留在当前分支。",
			"The uncommitted changes on this branch are also copied to a stash. Your working tree stays as it is.":       "此分支上未提交的更改也会复制到储藏。你的工作区保持不变。",
		},
		"zh-Hant": {
			"About this backup": "關於此備份",
			"About this branch": "關於此分支",
			"The branch is copied where it stands. Nothing is checked out and you stay on your current branch.":          "分支會依目前狀態複製。不會簽出任何內容，你仍停留在目前分支。",
			"The new branch starts at the commit you chose. Nothing is checked out and you stay on your current branch.": "新分支從你選擇的提交開始。不會簽出任何內容，你仍停留在目前分支。",
			"The uncommitted changes on this branch are also copied to a stash. Your working tree stays as it is.":       "此分支上未提交的變更也會複製到儲藏。你的工作區保持不變。",
		},
		"ja": {
			"About this backup": "このバックアップについて",
			"About this branch": "このブランチについて",
			"The branch is copied where it stands. Nothing is checked out and you stay on your current branch.":          "ブランチは現在の状態のままコピーされます。何もチェックアウトされず、現在のブランチにとどまります。",
			"The new branch starts at the commit you chose. Nothing is checked out and you stay on your current branch.": "新しいブランチは選んだコミットから始まります。何もチェックアウトされず、現在のブランチにとどまります。",
			"The uncommitted changes on this branch are also copied to a stash. Your working tree stays as it is.":       "このブランチの未コミットの変更もスタッシュにコピーされます。作業ツリーはそのままです。",
		},
		"es": {
			"About this backup": "Sobre esta copia de seguridad",
			"About this branch": "Sobre esta rama",
			"The branch is copied where it stands. Nothing is checked out and you stay on your current branch.":          "La rama se copia tal como está. No se cambia de rama y sigues en la actual.",
			"The new branch starts at the commit you chose. Nothing is checked out and you stay on your current branch.": "La nueva rama empieza en el commit que elegiste. No se cambia de rama y sigues en la actual.",
			"The uncommitted changes on this branch are also copied to a stash. Your working tree stays as it is.":       "Los cambios sin confirmar de esta rama también se copian a un stash. Tu árbol de trabajo queda como está.",
		},
		"fr": {
			"About this backup": "À propos de cette sauvegarde",
			"About this branch": "À propos de cette branche",
			"The branch is copied where it stands. Nothing is checked out and you stay on your current branch.":          "La branche est copiée telle quelle. Rien n'est extrait et vous restez sur la branche actuelle.",
			"The new branch starts at the commit you chose. Nothing is checked out and you stay on your current branch.": "La nouvelle branche commence au commit choisi. Rien n'est extrait et vous restez sur la branche actuelle.",
			"The uncommitted changes on this branch are also copied to a stash. Your working tree stays as it is.":       "Les modifications non validées de cette branche sont aussi copiées dans un stash. Votre arbre de travail reste tel quel.",
		},
	}
}

func addBackupInfoWords(all catalogSet) {
	for language, additions := range backupInfoTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addBackupInfoWords) }
