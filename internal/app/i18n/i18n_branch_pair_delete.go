package i18n

// Deleting a branch on both sides, and from either side's row.
func branchPairDeleteTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Delete local branch":                  "删除本地分支",
			"Force delete local branch":            "强制删除本地分支",
			"Delete local and remote branch":       "删除本地和远程分支",
			"Force delete local and remote branch": "强制删除本地和远程分支",
			"Delete Local and Remote Branch":       "删除本地和远程分支",
			"Delete both":                          "同时删除",
			"Delete %s and %s?":                    "删除 %s 和 %s？",
			"The local branch must already be merged. The remote branch is deleted on the server, and anyone tracking it will lose it.": "本地分支必须已合并。远程分支将从服务器上删除，所有跟踪它的人都将无法再从该分支获取更新。",
			"Deleted %s and %s":                    "已删除 %s 和 %s",
			"Force Delete Local and Remote Branch": "强制删除本地和远程分支",
			"Force delete both":                    "同时强制删除",
			"Force delete %s and %s?":              "强制删除 %s 和 %s？",
			"Commits that are not merged into HEAD or its upstream are discarded with the local branch. The remote branch is deleted on the server, and anyone tracking it will lose it.": "删除本地分支时，尚未合并到 HEAD 或其上游的提交也会被丢弃。服务器上的远程分支也会被删除，所有跟踪它的用户都会失去该上游分支。",
			"Force deleted %s and %s": "已强制删除 %s 和 %s",
		},
		"zh-Hant": {
			"Delete local branch":                  "刪除本機分支",
			"Force delete local branch":            "強制刪除本機分支",
			"Delete local and remote branch":       "刪除本機和遠端分支",
			"Force delete local and remote branch": "強制刪除本機和遠端分支",
			"Delete Local and Remote Branch":       "刪除本機和遠端分支",
			"Delete both":                          "同時刪除",
			"Delete %s and %s?":                    "刪除 %s 和 %s？",
			"The local branch must already be merged. The remote branch is deleted on the server, and anyone tracking it will lose it.": "本機分支必須已合併。遠端分支將從伺服器上刪除，所有追蹤它的人都將無法再從該分支擷取更新。",
			"Deleted %s and %s":                    "已刪除 %s 和 %s",
			"Force Delete Local and Remote Branch": "強制刪除本機和遠端分支",
			"Force delete both":                    "同時強制刪除",
			"Force delete %s and %s?":              "強制刪除 %s 和 %s？",
			"Commits that are not merged into HEAD or its upstream are discarded with the local branch. The remote branch is deleted on the server, and anyone tracking it will lose it.": "刪除本機分支時，尚未合併到 HEAD 或其上游的提交也會被捨棄。伺服器上的遠端分支也會被刪除，所有追蹤它的使用者都會失去該上游分支。",
			"Force deleted %s and %s": "已強制刪除 %s 和 %s",
		},
		"ja": {
			"Delete local branch":                  "ローカルブランチを削除",
			"Force delete local branch":            "ローカルブランチを強制削除",
			"Delete local and remote branch":       "ローカルとリモートのブランチを削除",
			"Force delete local and remote branch": "ローカルとリモートのブランチを強制削除",
			"Delete Local and Remote Branch":       "ローカルとリモートのブランチを削除",
			"Delete both":                          "両方を削除",
			"Delete %s and %s?":                    "%s と %s を削除しますか？",
			"The local branch must already be merged. The remote branch is deleted on the server, and anyone tracking it will lose it.": "ローカルブランチはマージ済みである必要があります。リモートブランチはサーバーから削除され、追跡しているユーザーはそのブランチから更新を取得できなくなります。",
			"Deleted %s and %s":                    "%s と %s を削除しました",
			"Force Delete Local and Remote Branch": "ローカルとリモートのブランチを強制削除",
			"Force delete both":                    "両方を強制削除",
			"Force delete %s and %s?":              "%s と %s を強制削除しますか？",
			"Commits that are not merged into HEAD or its upstream are discarded with the local branch. The remote branch is deleted on the server, and anyone tracking it will lose it.": "HEAD にもその上流にもマージされていないコミットは、ローカルブランチとともに破棄されます。サーバー上のリモートブランチも削除され、それを追跡している全員が上流ブランチを失います。",
			"Force deleted %s and %s": "%s と %s を強制削除しました",
		},
		"es": {
			"Delete local branch":                  "Eliminar rama local",
			"Force delete local branch":            "Forzar eliminación de rama local",
			"Delete local and remote branch":       "Eliminar rama local y remota",
			"Force delete local and remote branch": "Forzar eliminación de rama local y remota",
			"Delete Local and Remote Branch":       "Eliminar rama local y remota",
			"Delete both":                          "Eliminar ambas",
			"Delete %s and %s?":                    "¿Eliminar %s y %s?",
			"The local branch must already be merged. The remote branch is deleted on the server, and anyone tracking it will lose it.": "La rama local debe estar ya fusionada. La rama remota se elimina en el servidor y quien la siga la perderá.",
			"Deleted %s and %s":                    "Se eliminaron %s y %s",
			"Force Delete Local and Remote Branch": "Forzar eliminación de rama local y remota",
			"Force delete both":                    "Forzar eliminación de ambas",
			"Force delete %s and %s?":              "¿Forzar la eliminación de %s y %s?",
			"Commits that are not merged into HEAD or its upstream are discarded with the local branch. The remote branch is deleted on the server, and anyone tracking it will lose it.": "Los commits que no están fusionados en HEAD ni en su upstream se descartan junto con la rama local. La rama remota se elimina en el servidor y quien la siga la perderá.",
			"Force deleted %s and %s": "Se forzó la eliminación de %s y %s",
		},
		"fr": {
			"Delete local branch":                  "Supprimer la branche locale",
			"Force delete local branch":            "Forcer la suppression de la branche locale",
			"Delete local and remote branch":       "Supprimer la branche locale et distante",
			"Force delete local and remote branch": "Forcer la suppression de la branche locale et distante",
			"Delete Local and Remote Branch":       "Supprimer la branche locale et distante",
			"Delete both":                          "Supprimer les deux",
			"Delete %s and %s?":                    "Supprimer %s et %s ?",
			"The local branch must already be merged. The remote branch is deleted on the server, and anyone tracking it will lose it.": "La branche locale doit déjà être fusionnée. La branche distante est supprimée sur le serveur et ceux qui la suivent la perdront.",
			"Deleted %s and %s":                    "%s et %s supprimées",
			"Force Delete Local and Remote Branch": "Forcer la suppression de la branche locale et distante",
			"Force delete both":                    "Forcer la suppression des deux",
			"Force delete %s and %s?":              "Forcer la suppression de %s et %s ?",
			"Commits that are not merged into HEAD or its upstream are discarded with the local branch. The remote branch is deleted on the server, and anyone tracking it will lose it.": "Les commits non fusionnés dans HEAD ou son amont sont abandonnés avec la branche locale. La branche distante est supprimée sur le serveur et ceux qui la suivent la perdront.",
			"Force deleted %s and %s": "Suppression forcée de %s et %s",
		},
	}
}

func addBranchPairDeleteWords(all catalogSet) {
	for language, additions := range branchPairDeleteTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addBranchPairDeleteWords) }
