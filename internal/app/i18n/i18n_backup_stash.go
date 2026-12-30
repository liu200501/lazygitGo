package i18n

// Backing up the checked-out branch also stashes the changes left on it.
func backupStashTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"A copy of the uncommitted changes is saved to a stash too. Your working tree stays as it is.": "此分支上未提交的更改也会保存一份副本到储藏。你的工作区保持不变。",
			"Changes saved to a stash": "已储藏更改",
			"%s was backed up to %s.":  "%s 已备份到 %s。",
			"A copy of the changes on %s was saved in a stash. Your working tree is untouched. You will find the copy on the Stash page as:": "%s 上的更改副本已保存到储藏。你的工作区保持不变。你可以在“储藏”页面找到该副本，名称为：",
			"Open Stash": "打开储藏",
		},
		"zh-Hant": {
			"A copy of the uncommitted changes is saved to a stash too. Your working tree stays as it is.": "此分支上未提交的變更也會儲存一份副本到儲藏。你的工作區保持不變。",
			"Changes saved to a stash": "已儲藏變更",
			"%s was backed up to %s.":  "%s 已備份到 %s。",
			"A copy of the changes on %s was saved in a stash. Your working tree is untouched. You will find the copy on the Stash page as:": "%s 上的變更副本已儲存到儲藏。你的工作區保持不變。你可以在「儲藏」頁面找到該副本，名稱為：",
			"Open Stash": "開啟儲藏",
		},
		"ja": {
			"A copy of the uncommitted changes is saved to a stash too. Your working tree stays as it is.": "このブランチの未コミットの変更も、コピーとしてスタッシュに保存されます。作業ツリーはそのままです。",
			"Changes saved to a stash": "変更をスタッシュに保存しました",
			"%s was backed up to %s.":  "%s を %s にバックアップしました。",
			"A copy of the changes on %s was saved in a stash. Your working tree is untouched. You will find the copy on the Stash page as:": "%s の変更のコピーをスタッシュに保存しました。作業ツリーはそのままです。「スタッシュ」ページで次の名前のコピーを確認できます：",
			"Open Stash": "スタッシュを開く",
		},
		"es": {
			"A copy of the uncommitted changes is saved to a stash too. Your working tree stays as it is.": "También se guarda en un stash una copia de los cambios sin confirmar. Tu árbol de trabajo queda como está.",
			"Changes saved to a stash": "Cambios guardados en un stash",
			"%s was backed up to %s.":  "%s se respaldó en %s.",
			"A copy of the changes on %s was saved in a stash. Your working tree is untouched. You will find the copy on the Stash page as:": "Se guardó en un stash una copia de los cambios de %s. El árbol de trabajo no se modificó. Encontrarás la copia en la página Stash con el nombre siguiente:",
			"Open Stash": "Abrir Stash",
		},
		"fr": {
			"A copy of the uncommitted changes is saved to a stash too. Your working tree stays as it is.": "Une copie des modifications non validées est aussi enregistrée dans un stash. Votre arbre de travail reste tel quel.",
			"Changes saved to a stash": "Modifications enregistrées dans un stash",
			"%s was backed up to %s.":  "%s a été sauvegardée dans %s.",
			"A copy of the changes on %s was saved in a stash. Your working tree is untouched. You will find the copy on the Stash page as:": "Une copie des modifications de %s a été enregistrée dans un stash. Votre arbre de travail n'est pas touché. Vous trouverez la copie sur la page Stash sous le nom :",
			"Open Stash": "Ouvrir le stash",
		},
	}
}

func addBackupStashWords(all catalogSet) {
	for language, additions := range backupStashTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addBackupStashWords) }
