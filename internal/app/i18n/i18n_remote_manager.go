package i18n

// The Manage Remotes dialog.
func remoteManagerTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Manage Remotes":                  "管理远端",
			"Fetch, edit or remove a remote.": "抓取、编辑或移除远端。",
			"Web page":                        "网页地址",
			"Collapse remote list":            "折叠远程仓库列表",
			"Show the remote list":            "显示远程仓库列表",
			"No remotes match":                "没有匹配的远端",
		},
		"zh-Hant": {
			"Manage Remotes":                  "管理遠端",
			"Fetch, edit or remove a remote.": "擷取、編輯或移除遠端。",
			"Web page":                        "網頁位址",
			"Collapse remote list":            "收合遠端清單",
			"Show the remote list":            "顯示遠端清單",
			"No remotes match":                "沒有符合的遠端",
		},
		"ja": {
			"Manage Remotes":                  "リモートを管理",
			"Fetch, edit or remove a remote.": "リモートのフェッチ、編集、削除。",
			"Web page":                        "Web ページ",
			"Collapse remote list":            "リモート一覧を折りたたむ",
			"Show the remote list":            "リモート一覧を表示",
			"No remotes match":                "一致するリモートはありません",
		},
		"es": {
			"Manage Remotes":                  "Administrar remotos",
			"Fetch, edit or remove a remote.": "Hacer fetch, editar o eliminar un remoto.",
			"Web page":                        "Página web",
			"Collapse remote list":            "Contraer la lista de remotos",
			"Show the remote list":            "Mostrar la lista de remotos",
			"No remotes match":                "Ningún remoto coincide",
		},
		"fr": {
			"Manage Remotes":                  "Gérer les dépôts distants",
			"Fetch, edit or remove a remote.": "Récupérer, modifier ou supprimer un dépôt distant.",
			"Web page":                        "Page web",
			"Collapse remote list":            "Réduire la liste des dépôts distants",
			"Show the remote list":            "Afficher la liste des dépôts distants",
			"No remotes match":                "Aucun dépôt distant ne correspond",
		},
	}
}

func addRemoteManagerWords(all catalogSet) {
	for language, additions := range remoteManagerTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addRemoteManagerWords) }
