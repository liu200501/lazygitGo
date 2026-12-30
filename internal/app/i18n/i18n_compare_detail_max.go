package i18n

// The Compare refs commit detail's full-size view.
func compareDetailMaxTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Hide files":                         "隐藏文件",
			"Hide the list of files":             "隐藏文件列表",
			"Show files":                         "显示文件",
			"Show the list of files on the left": "在左侧显示文件列表",
			"This repository cannot list another branch's commits.": "此仓库无法列出其他分支的提交。",
			"Choose the branch whose commits are shown":             "选择要显示其提交的分支",
			"Shown in the full-size view.":                          "已在全尺寸视图中显示。",
			"Show this commit in a full-size view":                  "在全尺寸视图中显示此提交",
		},
		"zh-Hant": {
			"Hide files":                         "隱藏檔案",
			"Hide the list of files":             "隱藏檔案清單",
			"Show files":                         "顯示檔案",
			"Show the list of files on the left": "在左側顯示檔案清單",
			"This repository cannot list another branch's commits.": "此儲存庫無法列出其他分支的提交。",
			"Choose the branch whose commits are shown":             "選擇要顯示其提交的分支",
			"Shown in the full-size view.":                          "已在全尺寸檢視中顯示。",
			"Show this commit in a full-size view":                  "在全尺寸檢視中顯示此提交",
		},
		"ja": {
			"Hide files":                         "ファイルを隠す",
			"Hide the list of files":             "ファイル一覧を隠す",
			"Show files":                         "ファイルを表示",
			"Show the list of files on the left": "左側にファイル一覧を表示",
			"This repository cannot list another branch's commits.": "このリポジトリでは他のブランチのコミットを一覧できません。",
			"Choose the branch whose commits are shown":             "コミットを表示するブランチを選択",
			"Shown in the full-size view.":                          "フルサイズ表示で開いています。",
			"Show this commit in a full-size view":                  "このコミットをフルサイズで表示",
		},
		"es": {
			"Hide files":                         "Ocultar archivos",
			"Hide the list of files":             "Ocultar la lista de archivos",
			"Show files":                         "Mostrar archivos",
			"Show the list of files on the left": "Mostrar la lista de archivos a la izquierda",
			"This repository cannot list another branch's commits.": "Este repositorio no puede listar los commits de otra rama.",
			"Choose the branch whose commits are shown":             "Elegir la rama cuyos commits se muestran",
			"Shown in the full-size view.":                          "Se muestra en la vista a tamaño completo.",
			"Show this commit in a full-size view":                  "Mostrar este commit a tamaño completo",
		},
		"fr": {
			"Hide files":                         "Masquer les fichiers",
			"Hide the list of files":             "Masquer la liste des fichiers",
			"Show files":                         "Afficher les fichiers",
			"Show the list of files on the left": "Afficher la liste des fichiers à gauche",
			"This repository cannot list another branch's commits.": "Ce dépôt ne peut pas lister les commits d’une autre branche.",
			"Choose the branch whose commits are shown":             "Choisir la branche dont les commits sont affichés",
			"Shown in the full-size view.":                          "Affiché dans la vue plein format.",
			"Show this commit in a full-size view":                  "Afficher ce commit en plein format",
		},
	}
}

func addCompareDetailMaxWords(all catalogSet) {
	for language, additions := range compareDetailMaxTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			if _, exists := catalog[english]; !exists {
				catalog[english] = translated
			}
		}
	}
}

func init() { register(addCompareDetailMaxWords) }
