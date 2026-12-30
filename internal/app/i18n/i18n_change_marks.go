package i18n

func changeMarksTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Highlight changed files and folders": "高亮有改动的文件和文件夹",
			"Color the names of uncommitted files, and the folders that hold them, in the Code file tree": "在“代码”文件树中，用颜色标出有未提交更改的文件及其所在文件夹的名称",
		},
		"zh-Hant": {
			"Highlight changed files and folders": "醒目標示有變更的檔案和資料夾",
			"Color the names of uncommitted files, and the folders that hold them, in the Code file tree": "在「程式碼」檔案樹中，以顏色標示有未提交變更的檔案及其所在資料夾的名稱",
		},
		"ja": {
			"Highlight changed files and folders": "変更されたファイルとフォルダーを強調表示",
			"Color the names of uncommitted files, and the folders that hold them, in the Code file tree": "「コード」のファイルツリーで、未コミットの変更があるファイルとその親フォルダーの名前に色を付けます",
		},
		"es": {
			"Highlight changed files and folders": "Resaltar archivos y carpetas modificados",
			"Color the names of uncommitted files, and the folders that hold them, in the Code file tree": "Resaltar en el árbol de archivos de Código los nombres de los archivos con cambios sin confirmar y de las carpetas que los contienen",
		},
		"fr": {
			"Highlight changed files and folders": "Mettre en évidence les fichiers et dossiers modifiés",
			"Color the names of uncommitted files, and the folders that hold them, in the Code file tree": "Colore, dans l’arborescence Code, les noms des fichiers non validés et des dossiers qui les contiennent",
		},
	}
}

func addChangeMarksWords(all catalogSet) {
	for language, table := range map[string]map[string]string{
		"zh-Hans": all["zh-Hans"], "zh-Hant": all["zh-Hant"], "ja": all["ja"], "es": all["es"], "fr": all["fr"],
	} {
		for key, value := range changeMarksTranslations()[language] {
			table[key] = value
		}
	}
}

func init() { register(addChangeMarksWords) }
