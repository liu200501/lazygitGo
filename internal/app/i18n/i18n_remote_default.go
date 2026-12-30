package i18n

// Deleting a remote's default branch.
func remoteDefaultTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Delete anyway":            "仍然删除",
			"Remove %s from the list?": "从列表中移除 %s？",
			"Only this repository's copy is removed. The branch on the server is not touched, and the next fetch lists it again.": "只删除本仓库里的副本，服务器上的分支不受影响，下次抓取会重新出现。",
			"Removed %s from the list": "已将 %s 从列表中移除",
			"%s is the default branch of %s, and the remote will refuse to delete it. Change the default branch on the server first. If you already have, delete anyway.": "%s 是 %s 的默认分支，远程会拒绝删除。请先在服务器上更换默认分支。如果已经更换，仍要删除。",
			"%s is the default branch of %s, so the remote refused to delete it. Change the default branch on the server first.":                                          "%s 是 %s 的默认分支，远程拒绝删除。请先在服务器上更换默认分支。",
		},
		"zh-Hant": {
			"Delete anyway":            "仍然刪除",
			"Remove %s from the list?": "從清單中移除 %s？",
			"Only this repository's copy is removed. The branch on the server is not touched, and the next fetch lists it again.": "只刪除本儲存庫裡的副本，伺服器上的分支不受影響，下次擷取會重新出現。",
			"Removed %s from the list": "已將 %s 從清單中移除",
			"%s is the default branch of %s, and the remote will refuse to delete it. Change the default branch on the server first. If you already have, delete anyway.": "%s 是 %s 的預設分支，遠端會拒絕刪除。請先在伺服器上更換預設分支。若已更換，仍可刪除。",
			"%s is the default branch of %s, so the remote refused to delete it. Change the default branch on the server first.":                                          "%s 是 %s 的預設分支，遠端拒絕刪除。請先在伺服器上更換預設分支。",
		},
		"ja": {
			"Delete anyway":            "それでも削除",
			"Remove %s from the list?": "%s を一覧から削除しますか？",
			"Only this repository's copy is removed. The branch on the server is not touched, and the next fetch lists it again.": "このリポジトリ内のコピーだけを削除します。サーバー上のブランチはそのままで、次のフェッチで再び表示されます。",
			"Removed %s from the list": "%s を一覧から削除しました",
			"%s is the default branch of %s, and the remote will refuse to delete it. Change the default branch on the server first. If you already have, delete anyway.": "%s は %s のデフォルトブランチのため、リモートは削除を拒否します。先にサーバー側でデフォルトブランチを変更してください。変更済みなら、そのまま削除できます。",
			"%s is the default branch of %s, so the remote refused to delete it. Change the default branch on the server first.":                                          "%s は %s のデフォルトブランチのため、リモートが削除を拒否しました。先にサーバー側でデフォルトブランチを変更してください。",
		},
		"es": {
			"Delete anyway":            "Eliminar de todos modos",
			"Remove %s from the list?": "¿Quitar %s de la lista?",
			"Only this repository's copy is removed. The branch on the server is not touched, and the next fetch lists it again.": "Solo se elimina la copia de este repositorio. La rama del servidor no se toca y el próximo fetch volverá a mostrarla.",
			"Removed %s from the list": "%s quitada de la lista",
			"%s is the default branch of %s, and the remote will refuse to delete it. Change the default branch on the server first. If you already have, delete anyway.": "%s es la rama predeterminada de %s y el remoto se negará a eliminarla. Cambia antes la rama predeterminada en el servidor. Si ya lo hiciste, elimínala de todos modos.",
			"%s is the default branch of %s, so the remote refused to delete it. Change the default branch on the server first.":                                          "%s es la rama predeterminada de %s, así que el remoto se negó a eliminarla. Cambia antes la rama predeterminada en el servidor.",
		},
		"fr": {
			"Delete anyway":            "Supprimer quand même",
			"Remove %s from the list?": "Retirer %s de la liste ?",
			"Only this repository's copy is removed. The branch on the server is not touched, and the next fetch lists it again.": "Seule la copie de ce dépôt est supprimée. La branche du serveur n’est pas touchée et la prochaine récupération la réaffichera.",
			"Removed %s from the list": "%s retirée de la liste",
			"%s is the default branch of %s, and the remote will refuse to delete it. Change the default branch on the server first. If you already have, delete anyway.": "%s est la branche par défaut de %s et le dépôt distant refusera de la supprimer. Changez d’abord la branche par défaut sur le serveur. Si c’est déjà fait, supprimez quand même.",
			"%s is the default branch of %s, so the remote refused to delete it. Change the default branch on the server first.":                                          "%s est la branche par défaut de %s : le dépôt distant a refusé de la supprimer. Changez d’abord la branche par défaut sur le serveur.",
		},
	}
}

func addRemoteDefaultWords(all catalogSet) {
	for language, additions := range remoteDefaultTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addRemoteDefaultWords) }
