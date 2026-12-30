package i18n

// Strings of the batch author actions and the co-author button.
func lazygitParityBatchTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {"Add a Co-authored-by line to this commit's message": "在此提交说明中添加一行 Co-authored-by", "Add co-author to selected commits…": "为所选提交添加共同作者…",
			"Change author of selected commits…": "更改所选提交的作者…", "Reset author of selected commits": "重置所选提交的作者",
			"Make you the author of %d selected commits?": "将 %d 个所选提交的作者改为你？", "Reset the author of %d commits": "已重置 %d 个提交的作者",
			"Changed the author of %d commits": "已更改 %d 个提交的作者", "Added a co-author to %d commits": "已为 %d 个提交添加共同作者", "%d selected commits": "已选 %d 个提交"},
		"zh-Hant": {"Add a Co-authored-by line to this commit's message": "在此提交說明中新增一行 Co-authored-by", "Add co-author to selected commits…": "為所選提交新增共同作者…",
			"Change author of selected commits…": "變更所選提交的作者…", "Reset author of selected commits": "重設所選提交的作者",
			"Make you the author of %d selected commits?": "將 %d 個所選提交的作者改為你？", "Reset the author of %d commits": "已重設 %d 個提交的作者",
			"Changed the author of %d commits": "已變更 %d 個提交的作者", "Added a co-author to %d commits": "已為 %d 個提交新增共同作者", "%d selected commits": "已選 %d 個提交"},
		"ja": {"Add a Co-authored-by line to this commit's message": "このコミットのメッセージに Co-authored-by の行を追加します", "Add co-author to selected commits…": "選択したコミットに共作者を追加…",
			"Change author of selected commits…": "選択したコミットの作者を変更…", "Reset author of selected commits": "選択したコミットの作者を戻す",
			"Make you the author of %d selected commits?": "選択した %d 件のコミットの作者を自分にしますか？", "Reset the author of %d commits": "%d 件のコミットの作者を戻しました",
			"Changed the author of %d commits": "%d 件のコミットの作者を変更しました", "Added a co-author to %d commits": "%d 件のコミットに共作者を追加しました", "%d selected commits": "選択中のコミット %d 件"},
		"es": {"Add a Co-authored-by line to this commit's message": "Añade una línea Co-authored-by al mensaje de este commit", "Add co-author to selected commits…": "Añadir coautor a los commits seleccionados…",
			"Change author of selected commits…": "Cambiar el autor de los commits seleccionados…", "Reset author of selected commits": "Restablecer el autor de los commits seleccionados",
			"Make you the author of %d selected commits?": "¿Hacerte autor de los %d commits seleccionados?", "Reset the author of %d commits": "Autor de %d commits restablecido",
			"Changed the author of %d commits": "Autor de %d commits cambiado", "Added a co-author to %d commits": "Coautor añadido a %d commits", "%d selected commits": "%d commits seleccionados"},
		"fr": {"Add a Co-authored-by line to this commit's message": "Ajoute une ligne Co-authored-by au message de ce commit", "Add co-author to selected commits…": "Ajouter un coauteur aux commits sélectionnés…",
			"Change author of selected commits…": "Changer l’auteur des commits sélectionnés…", "Reset author of selected commits": "Réinitialiser l’auteur des commits sélectionnés",
			"Make you the author of %d selected commits?": "Faire de vous l’auteur des %d commits sélectionnés ?", "Reset the author of %d commits": "Auteur de %d commits réinitialisé",
			"Changed the author of %d commits": "Auteur de %d commits changé", "Added a co-author to %d commits": "Coauteur ajouté à %d commits", "%d selected commits": "%d commits sélectionnés"},
	}
}

func addLazygitParityBatchWords(all catalogSet) {
	for language, additions := range lazygitParityBatchTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			if _, taken := catalog[english]; !taken {
				catalog[english] = translated
			}
		}
	}
}

func init() { register(addLazygitParityBatchWords) }

func addLazygitParityBatchWords2(all catalogSet) {
	pairs := map[string][2]string{
		"zh-Hans": {"此提交不在该分支的历史中", "只能改写已检出分支上的提交。"},
		"zh-Hant": {"此提交不在該分支的歷史中", "只能改寫已簽出分支上的提交。"},
		"ja":      {"このコミットはこのブランチの履歴にありません", "書き換えられるのはチェックアウト中のブランチのコミットだけです。"},
		"es":      {"El commit no está en el historial de esta rama", "Solo se pueden reescribir los commits de la rama activa."},
		"fr":      {"Ce commit n’est pas dans l’historique de cette branche", "Seuls les commits de la branche active peuvent être réécrits."},
	}
	for language, p := range pairs {
		all[language]["Commit not in this branch's history"] = p[0]
		all[language]["Only commits of the checked-out branch can be rewritten."] = p[1]
	}
}

func init() { register(addLazygitParityBatchWords2) }
