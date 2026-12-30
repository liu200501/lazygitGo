package i18n

// The Remote group of a repository that has none yet.
func firstRemoteTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"Add a remote to push this repository and share it.": "添加远程仓库后即可推送并分享此仓库。", "No remote branches yet. Push or fetch to see them.": "还没有远端分支。推送或抓取后显示。", "Add the first remote": "添加第一个远程仓库", "No commits yet. Make the first commit in Changes.": "还没有提交。请在“更改”中创建第一个提交。"},
		"zh-Hant": {"Add a remote to push this repository and share it.": "新增遠端後即可推送並分享此儲存庫。", "No remote branches yet. Push or fetch to see them.": "還沒有遠端分支。推送或擷取後顯示。", "Add the first remote": "新增第一個遠端", "No commits yet. Make the first commit in Changes.": "還沒有提交。請在「變更」中建立第一個提交。"},
		"ja":      {"Add a remote to push this repository and share it.": "リモートを追加すると、このリポジトリをプッシュして共有できます。", "No remote branches yet. Push or fetch to see them.": "リモートブランチはまだありません。プッシュまたはフェッチすると表示されます。", "Add the first remote": "最初のリモートを追加", "No commits yet. Make the first commit in Changes.": "コミットはまだありません。「変更」で最初のコミットを作成してください。"},
		"es":      {"Add a remote to push this repository and share it.": "Añade un remoto para enviar este repositorio y compartirlo.", "No remote branches yet. Push or fetch to see them.": "Aún no hay ramas remotas. Haz push o fetch para verlas.", "Add the first remote": "Añadir el primer remoto", "No commits yet. Make the first commit in Changes.": "Aún no hay commits. Crea el primero en Cambios."},
		"fr":      {"Add a remote to push this repository and share it.": "Ajoutez un dépôt distant pour pousser et partager ce dépôt.", "No remote branches yet. Push or fetch to see them.": "Aucune branche distante pour l’instant. Poussez ou récupérez pour les voir.", "Add the first remote": "Ajouter le premier dépôt distant", "No commits yet. Make the first commit in Changes.": "Aucun commit pour l’instant. Créez le premier dans Modifications."},
	}
}

func addFirstRemoteWords(all catalogSet) {
	for language, additions := range firstRemoteTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addFirstRemoteWords) }
